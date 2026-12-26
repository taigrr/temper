// Package temper reads USB TEMPer thermometers.
//
// Find discovers attached sensors and Open opens one by path. Each Temper
// returns readings as a Temperature, which converts between Celsius and
// Fahrenheit:
//
//	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
//	defer cancel()
//
//	tempers, err := temper.Find(ctx)
//	if err != nil {
//		log.Fatal(err)
//	}
//	for _, dev := range tempers {
//		defer dev.Close()
//		reading, err := dev.Read(ctx)
//		if err != nil {
//			log.Println(err)
//			continue
//		}
//		fmt.Printf("%s: %.2f°F\n", dev, reading.Fahrenheit())
//	}
//
// # Platforms
//
// On Linux, sensors are talked to through hidraw (/dev/hidraw*) and
// discovered by USB vendor and product ID via sysfs; legacy /dev/temper*
// udev symlinks are honored too. Interfaces that double as a keyboard are
// skipped, since probing them can type phantom keystrokes. Non-root users
// need a udev rule granting access to the hidraw node (see the README).
//
// On macOS, sensors are accessed through IOKit, which requires cgo. Device
// paths are IOKit registry identifiers of the form "IOService:<hex id>".
//
// On other platforms, and on macOS without cgo, Find and Open return an
// error wrapping errors.ErrUnsupported.
//
// # Concurrency
//
// A Temper serializes its reads, so it is safe for concurrent use, but each
// reading is a full request/response round trip with the device.
package temper
