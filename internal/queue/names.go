package queue

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxNameBytes = 200 // margin below the 255-byte limit of common file systems

// windowsReserved are names forbidden on Windows, even with an extension.
var windowsReserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// SafeName turns a name suggested by a server or a URL into a safe file name:
// no directory separator, no control character, no hidden or reserved name, bounded length.
// It returns "" if nothing usable is left.
func SafeName(name string) string {
	name = strings.ToValidUTF8(name, "")
	// A server may return a full path: keep only the last part.
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		switch {
		case r < 0x20 || r == 0x7f || unicode.Is(unicode.Cf, r): // control and invisible characters (RTL…)
			return -1
		case strings.ContainsRune(`<>:"|?*`, r):
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	name = strings.TrimLeft(name, ".") // no hidden file, nor "." / ".."
	name = strings.TrimRight(name, ". ")

	if name == "" {
		return ""
	}
	base := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	if windowsReserved[base] {
		name = "_" + name
	}
	return truncateName(name, maxNameBytes)
}

// truncateName cuts name to max bytes, keeping the extension and whole UTF-8 characters.
func truncateName(name string, maxBytes int) string {
	if len(name) <= maxBytes {
		return name
	}
	ext := filepath.Ext(name)
	if len(ext) > 20 {
		ext = ""
	}
	stem := name[:len(name)-len(ext)]
	limit := maxBytes - len(ext)
	for len(stem) > limit {
		_, size := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-size]
	}
	return strings.TrimRight(stem, ". ") + ext
}

var errBadSubdir = errors.New("invalid warehouse folder")

// SafeSubdir cleans a warehouse subfolder typed by the user ("series/doc").
// Each part is cleaned like a file name; ".." and absolute paths are refused:
// a package can never leave the warehouse.
func SafeSubdir(subdir string) (string, error) {
	subdir = strings.TrimSpace(strings.ReplaceAll(subdir, `\`, "/"))
	if subdir == "" {
		return "", nil
	}
	if strings.HasPrefix(subdir, "/") {
		return "", errBadSubdir
	}
	var parts []string
	for _, p := range strings.Split(subdir, "/") {
		p = strings.TrimSpace(p)
		if p == "" || p == "." {
			continue
		}
		if p == ".." {
			return "", errBadSubdir
		}
		clean := SafeName(p)
		if clean == "" {
			return "", errBadSubdir
		}
		parts = append(parts, clean)
	}
	if len(parts) > 8 {
		return "", errBadSubdir
	}
	return strings.Join(parts, "/"), nil
}

// maxConsignmentDepth bounds the folder tree rebuilt from a consignment.
const maxConsignmentDepth = 32

// consignmentDir is where an entry of a folder goes: base (the folder parcel's own subfolder), then
// the entry's path inside the folder, then, for a subfolder entry, its name. Each part is cleaned like
// a file name; a name holding "/" stays one folder. Parts past the depth bound are dropped.
func consignmentDir(base, dir, folder string) string {
	var parts []string
	if base != "" {
		parts = strings.Split(base, "/")
	}
	for _, p := range strings.Split(strings.ReplaceAll(dir, `\`, "/"), "/") {
		if p = SafeName(p); p != "" {
			parts = append(parts, p)
		}
	}
	if p := SafeName(strings.NewReplacer("/", "_", `\`, "_").Replace(folder)); p != "" {
		parts = append(parts, p)
	}
	if len(parts) > maxConsignmentDepth {
		parts = parts[:maxConsignmentDepth]
	}
	return strings.Join(parts, "/")
}

// within checks that path is inside root (defence in depth after SafeName/SafeSubdir).
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
