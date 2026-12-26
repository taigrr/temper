package hid

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/taigrr/hidraw/v2"
)

const (
	maxReportSize   = 64
	maxDrainReports = 64
)

const drainWindow = time.Millisecond

// streamDevice exchanges reports over a hidraw character device.
type streamDevice struct {
	dev *hidraw.Device
}

func newStreamDevice(dev *hidraw.Device) *streamDevice {
	return &streamDevice{dev: dev}
}

func (s *streamDevice) Exchange(ctx context.Context, request, response []byte) error {
	if err := s.drain(); err != nil {
		return fmt.Errorf("draining stale reports: %w", err)
	}
	if _, err := s.dev.WriteContext(ctx, request); err != nil {
		return fmt.Errorf("writing report: %w", err)
	}
	for filled := 0; filled < len(response); {
		n, err := s.dev.ReadContext(ctx, response[filled:])
		filled += n
		if n == 0 && err == nil {
			err = io.ErrNoProgress
		}
		if err != nil {
			if err == io.EOF && filled > 0 {
				err = io.ErrUnexpectedEOF
			}
			return fmt.Errorf("reading report: %w", err)
		}
	}
	return nil
}

// drain discards input reports left over from an earlier, cancelled
// exchange so they are not mistaken for the response to this request.
func (s *streamDevice) drain() error {
	defer s.dev.SetReadDeadline(time.Time{})
	discard := make([]byte, maxReportSize)
	for range maxDrainReports {
		// An already-expired deadline would fail before attempting the read,
		// so allow a brief window for the nonblocking read to find data.
		if err := s.dev.SetReadDeadline(time.Now().Add(drainWindow)); err != nil {
			return err
		}
		if _, err := s.dev.Read(discard); err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				return nil
			}
			return err
		}
	}
	return nil
}

func (s *streamDevice) Close() error {
	return s.dev.Close()
}
