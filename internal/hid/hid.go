// Package hid provides the platform-specific HID transport used by temper.
package hid

import (
	"context"
	"errors"
	"fmt"
)

// ErrUnsupported is returned on platforms without a HID backend.
var ErrUnsupported = fmt.Errorf("hid: platform not supported: %w", errors.ErrUnsupported)

// ID identifies a USB device by vendor and product.
type ID struct {
	Vendor  uint16
	Product uint16
}

// Device is an open HID interface.
type Device interface {
	// Exchange sends request as an output report and fills response from
	// the next input report(s). The first request byte is the report ID
	// (0 for devices without numbered reports).
	Exchange(ctx context.Context, request, response []byte) error
	// Close releases the device. It must be safe to call more than once.
	Close() error
}

func matches(ids []ID, vendor, product uint16) bool {
	for _, id := range ids {
		if id.Vendor == vendor && id.Product == product {
			return true
		}
	}
	return false
}
