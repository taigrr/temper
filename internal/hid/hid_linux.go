//go:build linux

package hid

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/taigrr/hidraw/v2"
)

const (
	devDir       = "/dev"
	sysHidrawDir = "/sys/class/hidraw"
	udevPrefix   = "temper"
	hidrawPrefix = "/dev/hidraw"
)

// Enumerate returns the device paths of hidraw interfaces matching ids.
// Interfaces also bound to the input subsystem (keyboard emulation) are
// skipped, since writing to them can produce phantom keystrokes. Legacy
// /dev/temper* udev symlinks are included as a fallback.
func Enumerate(ids []ID) ([]string, error) {
	seen := map[string]bool{}
	var paths []string
	add := func(path string) {
		if !seen[path] {
			seen[path] = true
			paths = append(paths, path)
		}
	}

	for device, err := range hidraw.Devices() {
		if err != nil {
			if device.PathName == "" {
				return nil, err
			}
			continue
		}
		if !matches(ids, uint16(device.VendorID), uint16(device.DeviceID)) || device.HasInput() {
			continue
		}
		add(device.PathName)
	}

	entries, err := os.ReadDir(devDir)
	if err != nil {
		return paths, nil
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), udevPrefix) {
			continue
		}
		link := filepath.Join(devDir, entry.Name())
		target, err := filepath.EvalSymlinks(link)
		if err != nil || !strings.HasPrefix(target, hidrawPrefix) || hasInput(filepath.Base(target)) {
			continue
		}
		add(target)
	}
	return paths, nil
}

// Open opens the hidraw device at path.
func Open(path string) (Device, error) {
	dev, err := hidraw.Open(path)
	if err != nil {
		return nil, err
	}
	return newStreamDevice(dev), nil
}

func hasInput(name string) bool {
	_, err := os.Stat(filepath.Join(sysHidrawDir, name, "device", "input"))
	return err == nil
}
