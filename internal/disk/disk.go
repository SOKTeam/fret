// Package disk reports the free and total space of the file system holding a folder.
package disk

import "errors"

// ErrUnsupported: the space cannot be read on this system.
var ErrUnsupported = errors.New("disk space not available on this system")

// Space is the room on a file system, in bytes.
type Space struct {
	Free  uint64 // available to Fret (blocks reserved to root excluded)
	Total uint64
}
