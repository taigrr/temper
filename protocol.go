package temper

import (
	"fmt"

	"github.com/taigrr/temper/v2/internal/hid"
)

const responseSize = 8

// readRequest asks the sensor for its internal temperature. The leading
// zero is the report ID for these devices, which use unnumbered reports.
var readRequest = []byte{0x00, 0x01, 0x80, 0x33, 0x01, 0x00, 0x00, 0x00, 0x00}

// supportedDevices lists the USB IDs of known TEMPer models.
var supportedDevices = []hid.ID{
	{Vendor: 0x0c45, Product: 0x7401},
	{Vendor: 0x0c45, Product: 0x7402},
	{Vendor: 0x1130, Product: 0x660c},
	{Vendor: 0x1a86, Product: 0xe025},
}

// decode extracts the temperature from a response. Bytes 2-3 hold a signed
// big-endian value in hundredths of a degree Celsius.
func decode(response []byte) (Temperature, error) {
	if len(response) < 4 {
		return 0, fmt.Errorf("temper: response too short: %d bytes", len(response))
	}
	raw := int16(uint16(response[2])<<8 | uint16(response[3]))
	return Temperature(raw) / 100, nil
}
