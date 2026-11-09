package unpack

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode/v2"
)

// Classified unpacking errors.
var (
	ErrPassword      = errors.New("missing or wrong password")
	ErrCorrupt       = errors.New("damaged archive")
	ErrMissingVolume = errors.New("missing volume")
	ErrUnsupported   = errors.New("unsupported archive")
)

// Result summarises a successful unpacking.
type Result struct {
	Files int
	Bytes int64
	Items []string // top-level names placed in the destination (renamed "name (2)" if taken)
}

// Progress receives progress in decompressed bytes (total -1 if unknown).
type Progress func(done, total int64)

// entry is an archive file, whatever the format.
type entry struct {
	name    string
	dir     bool
	symlink bool
	open    func() (io.ReadCloser, error)
}

// Extract unpacks the archive set (volumes in dir) into dest.
// Content is first written to a temporary directory inside dest, then moved: on failure,
// nothing is left half done. An existing file is never overwritten (suffix "(2)"…).
func Extract(ctx context.Context, set Set, dir, dest, password string, progress Progress) (Result, error) {
	for _, v := range set.Volumes {
		if _, err := os.Stat(filepath.Join(dir, v)); err != nil {
			return Result{}, fmt.Errorf("%w: %s", ErrMissingVolume, v)
		}
	}
	if err := os.MkdirAll(dest, 0o750); err != nil {
		return Result{}, err
	}
	tmp := filepath.Join(dest, ".fret-unpacking-"+randomSuffix())
	if err := os.Mkdir(tmp, 0o750); err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(tmp)

	first := filepath.Join(dir, set.First)
	var (
		res Result
		err error
	)
	switch set.Kind {
	case KindZIP:
		res, err = extractZIP(ctx, first, tmp, progress)
	case KindRAR:
		res, err = extractRAR(ctx, first, tmp, password, progress)
	case Kind7z:
		res, err = extract7z(ctx, first, tmp, password, progress)
	default:
		err = ErrUnsupported
	}
	if err != nil {
		return Result{}, err
	}
	items, err := moveAll(tmp, dest)
	if err != nil {
		return Result{}, err
	}
	res.Items = items
	return res, nil
}

func randomSuffix() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// safeJoin attaches an archive path to the root directory, or returns false if it tries to escape
// ("zip slip": absolute path, "..", Windows drive).
func safeJoin(root, name string) (string, bool) {
	name = strings.ReplaceAll(name, `\`, "/")
	if name == "" || strings.HasPrefix(name, "/") || filepath.VolumeName(name) != "" || strings.Contains(name, ":") {
		return "", false
	}
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || filepath.IsAbs(clean) {
		return "", false
	}
	for _, part := range strings.Split(clean, string(filepath.Separator)) {
		for _, r := range part {
			if r < 0x20 || r == 0x7f {
				return "", false
			}
		}
	}
	return filepath.Join(root, clean), true
}

// writeEntries writes the entries into root, checking paths, links and cancellation.
func writeEntries(ctx context.Context, root string, entries func(yield func(entry) error) error, total int64, progress Progress) (Result, error) {
	var res Result
	var done int64
	buf := make([]byte, 256<<10)
	err := entries(func(e entry) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if e.symlink {
			return nil // never a symbolic link: it could point outside the warehouse
		}
		path, ok := safeJoin(root, e.name)
		if !ok {
			return fmt.Errorf("%w: dangerous path in the archive (%q)", ErrCorrupt, e.name)
		}
		if e.dir {
			return os.MkdirAll(path, 0o750)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return err
		}
		rc, err := e.open()
		if err != nil {
			return err
		}
		defer rc.Close()
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640) //nolint:gosec // path checked by safeJoin
		if err != nil {
			return err
		}
		for {
			if err := ctx.Err(); err != nil {
				_ = f.Close()
				return err
			}
			n, rerr := rc.Read(buf)
			if n > 0 {
				if _, werr := f.Write(buf[:n]); werr != nil {
					_ = f.Close()
					return werr
				}
				done += int64(n)
				res.Bytes += int64(n)
				if progress != nil {
					progress(done, total)
				}
			}
			if errors.Is(rerr, io.EOF) {
				break
			}
			if rerr != nil {
				_ = f.Close()
				return rerr
			}
		}
		res.Files++
		return f.Close()
	})
	return res, err
}

// ---------- ZIP ----------

func extractZIP(ctx context.Context, path, root string, progress Progress) (Result, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	defer r.Close()
	var total int64
	for _, f := range r.File {
		if f.Flags&0x1 != 0 {
			return Result{}, fmt.Errorf("%w: encrypted ZIP (use 7z or RAR for protected archives)", ErrUnsupported)
		}
		total += int64(f.UncompressedSize64) //nolint:gosec // announced size, only for progress
	}
	res, err := writeEntries(ctx, root, func(yield func(entry) error) error {
		for _, f := range r.File {
			if err := yield(entry{
				name: f.Name, dir: f.FileInfo().IsDir(), symlink: f.Mode()&fs.ModeSymlink != 0,
				open: f.Open,
			}); err != nil {
				return err
			}
		}
		return nil
	}, total, progress)
	if errors.Is(err, zip.ErrChecksum) || errors.Is(err, zip.ErrFormat) {
		return Result{}, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	return res, err
}

// ---------- RAR ----------

func extractRAR(ctx context.Context, path, root, password string, progress Progress) (Result, error) {
	opts := []rardecode.Option{}
	if password != "" {
		opts = append(opts, rardecode.Password(password))
	}
	r, err := rardecode.OpenReader(path, opts...)
	if err != nil {
		return Result{}, rarError(err)
	}
	defer r.Close()
	res, err := writeEntries(ctx, root, func(yield func(entry) error) error {
		for {
			h, err := r.Next()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			if err := yield(entry{
				name: h.Name, dir: h.IsDir, symlink: h.LinkType != 0 || h.Mode()&fs.ModeSymlink != 0,
				open: func() (io.ReadCloser, error) { return io.NopCloser(r), nil },
			}); err != nil {
				return err
			}
		}
	}, -1, progress)
	if err != nil {
		return Result{}, rarError(err)
	}
	return res, nil
}

func rarError(err error) error {
	switch {
	case errors.Is(err, rardecode.ErrBadPassword), errors.Is(err, rardecode.ErrArchiveEncrypted),
		errors.Is(err, rardecode.ErrArchivedFileEncrypted):
		return ErrPassword
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, rardecode.ErrMultiVolume), errors.Is(err, rardecode.ErrBadVolumeNumber):
		return fmt.Errorf("%w: %w", ErrMissingVolume, err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case strings.HasPrefix(err.Error(), "rardecode:"):
		return fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	return err
}

// ---------- 7z ----------

func extract7z(ctx context.Context, path, root, password string, progress Progress) (Result, error) {
	r, err := sevenzip.OpenReaderWithPassword(path, password)
	if err != nil {
		return Result{}, sevenError(err, password)
	}
	defer r.Close()
	var total int64
	for _, f := range r.File {
		total += int64(f.UncompressedSize) //nolint:gosec // announced size, only for progress
	}
	res, err := writeEntries(ctx, root, func(yield func(entry) error) error {
		for _, f := range r.File {
			mode := f.Mode()
			if err := yield(entry{
				name: f.Name, dir: mode.IsDir(), symlink: mode&fs.ModeSymlink != 0,
				open: f.Open,
			}); err != nil {
				return err
			}
		}
		return nil
	}, total, progress)
	if err != nil {
		return Result{}, sevenError(err, password)
	}
	return res, nil
}

func sevenError(err error, password string) error {
	var re sevenzip.ReadError
	switch {
	case errors.As(err, &re) && re.Encrypted:
		return ErrPassword
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: %w", ErrMissingVolume, err)
	case strings.Contains(err.Error(), "sevenzip:"):
		// A wrong password yields inconsistent data, and encrypted headers read without a password
		// fail at opening ("error initialising") without mentioning encryption. Since the archive
		// passed the size check on arrival, the password is the most likely explanation.
		if password != "" || strings.Contains(err.Error(), "initialising") {
			return ErrPassword
		}
		return fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	return err
}

// ---------- Final move ----------

// moveAll moves the content of tmp into dest without overwriting: a taken name becomes "name (2).ext".
func moveAll(tmp, dest string) ([]string, error) {
	items, err := os.ReadDir(tmp)
	if err != nil {
		return nil, err
	}
	placed := make([]string, 0, len(items))
	for _, it := range items {
		target := freeName(dest, it.Name())
		if err := os.Rename(filepath.Join(tmp, it.Name()), target); err != nil {
			return placed, err
		}
		placed = append(placed, filepath.Base(target))
	}
	return placed, nil
}

func freeName(dir, name string) string {
	p := filepath.Join(dir, name)
	if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
		return p
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
			return p
		}
	}
}
