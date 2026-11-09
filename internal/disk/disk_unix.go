//go:build linux || darwin

package disk

import "syscall"

// Of returns the space of the file system holding path.
func Of(path string) (Space, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return Space{}, err
	}
	bsize := uint64(st.Bsize)                                                            //nolint:gosec,unconvert // block size: positive, int64 or uint32 by system
	return Space{Free: uint64(st.Bavail) * bsize, Total: uint64(st.Blocks) * bsize}, nil //nolint:unconvert // uint64 on Linux, not everywhere
}
