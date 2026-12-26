package temper

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/taigrr/temper/v2/internal/hid"
)

// ReadTimeout bounds a Read whose context has no deadline, so an
// unresponsive device cannot block forever.
const ReadTimeout = 2 * time.Second

// ErrClosed is returned when reading from a closed or zero-value Temper.
var ErrClosed = errors.New("temper: device closed")

// Temper is an open TEMPer thermometer. Close must be called when it is no
// longer needed.
type Temper struct {
	path string
	mu   sync.Mutex
	dev  hid.Device
}

// Open opens the TEMPer device at path. Paths come from Find or, on Linux,
// may name a hidraw node such as /dev/hidraw0 or a /dev/temper0 symlink.
func Open(path string) (*Temper, error) {
	dev, err := hid.Open(path)
	if err != nil {
		return nil, fmt.Errorf("temper: opening %s: %w", path, err)
	}
	return &Temper{path: path, dev: dev}, nil
}

// Path returns the platform path the device was opened with.
func (t *Temper) Path() string {
	if t == nil {
		return ""
	}
	return t.path
}

// String returns the device path.
func (t *Temper) String() string {
	return t.Path()
}

// Read requests a reading from the sensor. Cancelling ctx aborts an
// in-flight request; if ctx has no deadline, ReadTimeout applies.
func (t *Temper) Read(ctx context.Context) (Temperature, error) {
	if t == nil {
		return 0, ErrClosed
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.dev == nil {
		return 0, ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, ReadTimeout)
		defer cancel()
	}
	response := make([]byte, responseSize)
	if err := t.dev.Exchange(ctx, readRequest, response); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, ctxErr
		}
		return 0, fmt.Errorf("temper: reading %s: %w", t.path, err)
	}
	return decode(response)
}

// Close releases the device. It is safe to call on a nil Temper and more
// than once.
func (t *Temper) Close() error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.dev == nil {
		return nil
	}
	err := t.dev.Close()
	t.dev = nil
	return err
}
