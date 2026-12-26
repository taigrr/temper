# temper

[![Latest Release](https://img.shields.io/github/release/taigrr/temper.svg?style=for-the-badge)](https://github.com/taigrr/temper/releases)
[![Software License](https://img.shields.io/badge/license-0BSD-blue.svg?style=for-the-badge)](/LICENSE)
[![Go ReportCard](https://goreportcard.com/badge/github.com/taigrr/temper?style=for-the-badge)](https://goreportcard.com/report/taigrr/temper)
[![Go Doc](https://img.shields.io/badge/godoc-reference-blue.svg?style=for-the-badge)](https://pkg.go.dev/github.com/taigrr/temper/v2)

A library to read USB TEMPer thermometers on Linux and macOS.

```sh
go get github.com/taigrr/temper/v2
```

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

tempers, err := temper.Find(ctx)
if err != nil {
	log.Fatal(err)
}
for _, dev := range tempers {
	defer dev.Close()
	reading, err := dev.Read(ctx)
	if err != nil {
		log.Println(err)
		continue
	}
	fmt.Printf("%s: %v (%.2f°F)\n", dev, reading, reading.Fahrenheit())
}
```

## Platform support

| Platform | Backend                     | Notes                                   |
| -------- | --------------------------- | --------------------------------------- |
| Linux    | hidraw (`/dev/hidraw*`)     | Needs a udev rule for non-root access   |
| macOS    | IOKit                       | Requires cgo (`CGO_ENABLED=1`)          |
| Other    | none                        | Errors wrap `errors.ErrUnsupported`     |

Devices are discovered by USB vendor and product ID. Interfaces that double
as a keyboard are skipped so probing never types phantom keystrokes.

## Linux configuration

On Linux you need udev rules to access the device as a non-root user.
The `SYMLINK` is optional in v2, since devices are found by USB ID, but
`/dev/temper*` links are still honored.
Edit `/etc/udev/rules.d/99-temper.rules` and add these lines:

```
SUBSYSTEM=="hidraw", ATTRS{idVendor}=="1a86", ATTRS{idProduct}=="e025", GROUP="plugdev", SYMLINK+="temper%n"
SUBSYSTEM=="hidraw", ATTRS{idVendor}=="0c45", ATTRS{idProduct}=="7401", GROUP="plugdev", SYMLINK+="temper%n"
SUBSYSTEM=="hidraw", ATTRS{idVendor}=="0c45", ATTRS{idProduct}=="7402", GROUP="plugdev", SYMLINK+="temper%n"
SUBSYSTEM=="hidraw", ATTRS{idVendor}=="1130", ATTRS{idProduct}=="660c", GROUP="plugdev", SYMLINK+="temper%n"
```
Note that there are many versions of the TEMPer USB and your
`idVendor` and `idProduct` ATTRs may differ.

Make sure your user is part of the `plugdev` group and reload the rules with
`sudo udevadm control --reload-rules`.
Unplug and replug the device.

## Migrating from v1

| v1                                        | v2                                  |
| ----------------------------------------- | ----------------------------------- |
| `github.com/taigrr/temper`                | `github.com/taigrr/temper/v2`       |
| `FindTempers()`, `FindTempersWithTimeout` | `Find(ctx)`                         |
| `New(path)`                               | `Open(path)` (nil on error)         |
| `ReadC`, `ReadCWithContext`               | `Read(ctx)` then `.Celsius()`       |
| `ReadF`, `ReadFWithContext`               | `Read(ctx)` then `.Fahrenheit()`    |
| `Descriptor()`                            | `Path()`                            |
| `ErrUninitializedTemper`                  | `ErrClosed`                         |

## Example Code

See [examples/read/main.go](/examples/read/main.go).

Additionally, there is a cli-tool available at [temper-cli](https://github.com/taigrr/temper-cli)


## Acknowledgement
During my development I tested my code against the shell script found in [this article](https://funprojects.blog/2021/05/02/temper-usb-temperature-sensor/).

As I only have one TEMPer device, I have sourced the product and vendor IDs for
other TEMPer devices for the sample `.rules` file (above) from [this repo](https://github.com/edorfaus/TEMPered/blob/master/libtempered/temper_type.c).
