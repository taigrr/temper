package temper

import (
	"context"
	"fmt"
	"time"

	"github.com/taigrr/temper/v2/internal/hid"
)

// ProbeTimeout bounds the test reading Find takes from each candidate.
const ProbeTimeout = 250 * time.Millisecond

// Paths returns the paths of attached devices that look like TEMPer
// sensors, without opening them.
func Paths() ([]string, error) {
	paths, err := hid.Enumerate(supportedDevices)
	if err != nil {
		return nil, fmt.Errorf("temper: enumerating devices: %w", err)
	}
	return paths, nil
}

// Find opens every attached TEMPer sensor that answers a test reading
// within ProbeTimeout. Devices that fail to open or respond are skipped.
// If ctx is done before every candidate has been probed, any opened devices are closed
// and ctx.Err() is returned. The caller must Close the returned devices.
func Find(ctx context.Context) ([]*Temper, error) {
	paths, err := Paths()
	if err != nil {
		return nil, err
	}
	var tempers []*Temper
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			closeAll(tempers)
			return nil, err
		}
		dev, err := Open(path)
		if err != nil {
			continue
		}
		probeCtx, cancel := context.WithTimeout(ctx, ProbeTimeout)
		_, err = dev.Read(probeCtx)
		cancel()
		if err != nil {
			dev.Close()
			continue
		}
		tempers = append(tempers, dev)
	}
	return tempers, nil
}

func closeAll(tempers []*Temper) {
	for _, dev := range tempers {
		dev.Close()
	}
}
