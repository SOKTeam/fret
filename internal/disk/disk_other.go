//go:build !linux && !darwin && !windows

package disk

// Of is not available on this system.
func Of(string) (Space, error) { return Space{}, ErrUnsupported }
