//go:build darwin && cgo

package hid

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <stdlib.h>
#include <string.h>
#include <CoreFoundation/CoreFoundation.h>
#include <IOKit/IOKitLib.h>
#include <IOKit/hid/IOHIDDevice.h>
#include <IOKit/hid/IOHIDKeys.h>

#define TEMPER_REPORT_MAX 64

typedef struct {
	IOHIDDeviceRef device;
	uint8_t buffer[TEMPER_REPORT_MAX];
	uint8_t report[TEMPER_REPORT_MAX];
	CFIndex length;
	int received;
} temper_device;

typedef struct {
	uint64_t entry;
	int32_t vendor;
	int32_t product;
	int32_t usagePage;
} temper_entry;

static int32_t temper_int_property(io_service_t service, CFStringRef key) {
	int32_t value = 0;
	CFTypeRef ref = IORegistryEntryCreateCFProperty(service, key, kCFAllocatorDefault, 0);
	if (ref == NULL) {
		return -1;
	}
	if (CFGetTypeID(ref) == CFNumberGetTypeID()) {
		CFNumberGetValue((CFNumberRef)ref, kCFNumberSInt32Type, &value);
	} else {
		value = -1;
	}
	CFRelease(ref);
	return value;
}

static int temper_enumerate(temper_entry *entries, int max) {
	io_iterator_t iterator;
	if (IOServiceGetMatchingServices(MACH_PORT_NULL, IOServiceMatching(kIOHIDDeviceKey), &iterator) != KERN_SUCCESS) {
		return -1;
	}
	int count = 0;
	io_service_t service;
	while ((service = IOIteratorNext(iterator)) != 0) {
		if (entries != NULL && count < max) {
			uint64_t entry = 0;
			IORegistryEntryGetRegistryEntryID(service, &entry);
			entries[count].entry = entry;
			entries[count].vendor = temper_int_property(service, CFSTR(kIOHIDVendorIDKey));
			entries[count].product = temper_int_property(service, CFSTR(kIOHIDProductIDKey));
			entries[count].usagePage = temper_int_property(service, CFSTR(kIOHIDPrimaryUsagePageKey));
			count++;
		}
		IOObjectRelease(service);
	}
	IOObjectRelease(iterator);
	return count;
}

static void temper_input_callback(void *context, IOReturn result, void *sender,
		IOHIDReportType type, uint32_t reportID, uint8_t *report, CFIndex length) {
	temper_device *dev = (temper_device *)context;
	if (length > TEMPER_REPORT_MAX) {
		length = TEMPER_REPORT_MAX;
	}
	memcpy(dev->report, report, length);
	dev->length = length;
	dev->received = 1;
}

static temper_device *temper_open(uint64_t entry, IOReturn *status) {
	io_service_t service = IOServiceGetMatchingService(MACH_PORT_NULL, IORegistryEntryIDMatching(entry));
	if (service == 0) {
		*status = kIOReturnNotFound;
		return NULL;
	}
	IOHIDDeviceRef device = IOHIDDeviceCreate(kCFAllocatorDefault, service);
	IOObjectRelease(service);
	if (device == NULL) {
		*status = kIOReturnNoDevice;
		return NULL;
	}
	*status = IOHIDDeviceOpen(device, kIOHIDOptionsTypeNone);
	if (*status != kIOReturnSuccess) {
		CFRelease(device);
		return NULL;
	}
	temper_device *dev = calloc(1, sizeof(temper_device));
	if (dev == NULL) {
		IOHIDDeviceClose(device, kIOHIDOptionsTypeNone);
		CFRelease(device);
		*status = kIOReturnNoMemory;
		return NULL;
	}
	dev->device = device;
	IOHIDDeviceRegisterInputReportCallback(device, dev->buffer, TEMPER_REPORT_MAX, temper_input_callback, dev);
	return dev;
}

static void temper_schedule(temper_device *dev) {
	IOHIDDeviceScheduleWithRunLoop(dev->device, CFRunLoopGetCurrent(), kCFRunLoopDefaultMode);
	// Deliver and discard reports queued by an earlier, cancelled exchange.
	for (int i = 0; i < 64; i++) {
		if (CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0, true) != kCFRunLoopRunHandledSource) {
			break;
		}
	}
	dev->received = 0;
}

static void temper_unschedule(temper_device *dev) {
	IOHIDDeviceUnscheduleFromRunLoop(dev->device, CFRunLoopGetCurrent(), kCFRunLoopDefaultMode);
}

static IOReturn temper_send(temper_device *dev, uint8_t reportID, const uint8_t *data, CFIndex length) {
	dev->received = 0;
	return IOHIDDeviceSetReport(dev->device, kIOHIDReportTypeOutput, reportID, data, length);
}

static int temper_pump(temper_device *dev, double seconds) {
	if (!dev->received) {
		CFRunLoopRunInMode(kCFRunLoopDefaultMode, seconds, true);
	}
	return dev->received;
}

static void temper_close(temper_device *dev) {
	IOHIDDeviceRegisterInputReportCallback(dev->device, dev->buffer, TEMPER_REPORT_MAX, NULL, NULL);
	IOHIDDeviceClose(dev->device, kIOHIDOptionsTypeNone);
	CFRelease(dev->device);
	free(dev);
}
*/
import "C"

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"unsafe"
)

const (
	pathPrefix       = "IOService:"
	enumerateSlack   = 16
	pumpInterval     = 0.01
	vendorUsagePage  = 0xff00
	reportBufferSize = C.TEMPER_REPORT_MAX
)

// Enumerate returns IOKit paths of HID interfaces matching ids. Only
// vendor-defined interfaces are returned, which skips the keyboard
// emulation interface some TEMPer models expose.
func Enumerate(ids []ID) ([]string, error) {
	total := int(C.temper_enumerate(nil, 0))
	if total < 0 {
		return nil, fmt.Errorf("hid: enumerating IOKit HID devices failed")
	}
	entries := make([]C.temper_entry, total+enumerateSlack)
	count := int(C.temper_enumerate(&entries[0], C.int(len(entries))))
	if count < 0 {
		return nil, fmt.Errorf("hid: enumerating IOKit HID devices failed")
	}
	count = min(count, len(entries))
	var paths []string
	for _, entry := range entries[:count] {
		if entry.vendor < 0 || entry.product < 0 || int(entry.usagePage) < vendorUsagePage {
			continue
		}
		if !matches(ids, uint16(entry.vendor), uint16(entry.product)) {
			continue
		}
		paths = append(paths, pathPrefix+strconv.FormatUint(uint64(entry.entry), 16))
	}
	return paths, nil
}

// Open opens the IOKit HID device identified by path, as returned by
// Enumerate.
func Open(path string) (Device, error) {
	hexID, ok := strings.CutPrefix(path, pathPrefix)
	if !ok {
		return nil, fmt.Errorf("hid: invalid device path %q", path)
	}
	entry, err := strconv.ParseUint(hexID, 16, 64)
	if err != nil {
		return nil, fmt.Errorf("hid: invalid device path %q: %w", path, err)
	}
	var status C.IOReturn
	dev := C.temper_open(C.uint64_t(entry), &status)
	if dev == nil {
		return nil, fmt.Errorf("hid: opening %s: IOReturn 0x%x", path, uint32(status))
	}
	return &iokitDevice{dev: dev}, nil
}

type iokitDevice struct {
	mu  sync.Mutex
	dev *C.temper_device
}

func (d *iokitDevice) Exchange(ctx context.Context, request, response []byte) error {
	if len(request) == 0 || len(request) > reportBufferSize {
		return fmt.Errorf("hid: invalid request length %d", len(request))
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dev == nil {
		return fmt.Errorf("hid: device closed")
	}

	// The input callback is delivered on the run loop of the thread that
	// scheduled the device, so the whole exchange stays on one OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	C.temper_schedule(d.dev)
	defer C.temper_unschedule(d.dev)

	payload := C.CBytes(request[1:])
	defer C.free(payload)
	if status := C.temper_send(d.dev, C.uint8_t(request[0]), (*C.uint8_t)(payload), C.CFIndex(len(request)-1)); status != C.kIOReturnSuccess {
		return fmt.Errorf("writing report: IOReturn 0x%x", uint32(status))
	}

	for C.temper_pump(d.dev, pumpInterval) == 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	report := C.GoBytes(unsafe.Pointer(&d.dev.report[0]), C.int(d.dev.length))
	if copied := copy(response, report); copied < len(response) {
		return fmt.Errorf("reading report: got %d of %d bytes: %w", copied, len(response), io.ErrUnexpectedEOF)
	}
	return nil
}

func (d *iokitDevice) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dev != nil {
		C.temper_close(d.dev)
		d.dev = nil
	}
	return nil
}
