//go:build !linux && !(darwin && cgo)

package hid

// Enumerate returns ErrUnsupported on this platform.
func Enumerate(ids []ID) ([]string, error) {
	return nil, ErrUnsupported
}

// Open returns ErrUnsupported on this platform.
func Open(path string) (Device, error) {
	return nil, ErrUnsupported
}
