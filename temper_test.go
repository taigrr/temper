package temper

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"sync"
	"testing"
	"time"
)

type fakeDevice struct {
	response []byte
	err      error
	block    bool
	started  chan struct{}
	requests [][]byte
	closed   int
	closeErr error
}

func (f *fakeDevice) Exchange(ctx context.Context, request, response []byte) error {
	f.requests = append(f.requests, append([]byte(nil), request...))
	if f.block {
		close(f.started)
		<-ctx.Done()
		return errors.New("i/o timeout")
	}
	if f.err != nil {
		return f.err
	}
	if copy(response, f.response) < len(response) {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (f *fakeDevice) Close() error {
	f.closed++
	return f.closeErr
}

func approx(got, want float64) bool { return math.Abs(got-want) < 0.01 }

func TestDecode(t *testing.T) {
	tests := []struct {
		name   string
		b2, b3 byte
		want   float64
	}{
		{"room temp", 0x08, 0x98, 22},
		{"zero", 0, 0, 0},
		{"slightly negative", 0xff, 0xec, -0.2},
		{"minus forty", 0xf0, 0x60, -40},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := decode([]byte{0, 0, test.b2, test.b3, 0, 0, 0, 0})
			if err != nil || !approx(got.Celsius(), test.want) {
				t.Fatalf("decode = %v, %v; want %v", got, err, test.want)
			}
		})
	}
	if _, err := decode([]byte{0, 1}); err == nil {
		t.Fatal("decode short response: want error")
	}
}

func TestTemperature(t *testing.T) {
	tests := []struct{ celsius, fahrenheit float64 }{
		{0, 32}, {100, 212}, {37, 98.6}, {-40, -40}, {22, 71.6},
	}
	for _, test := range tests {
		if got := Temperature(test.celsius).Fahrenheit(); !approx(got, test.fahrenheit) {
			t.Errorf("Temperature(%v).Fahrenheit() = %v, want %v", test.celsius, got, test.fahrenheit)
		}
	}
	if got := Temperature(22).String(); got != "22.00°C" {
		t.Errorf("String() = %q", got)
	}
}

func TestRead(t *testing.T) {
	fake := &fakeDevice{response: []byte{0, 0, 0x08, 0x98, 0, 0, 0, 0}}
	dev := &Temper{path: "/dev/hidraw0", dev: fake}
	got, err := dev.Read(context.Background())
	if err != nil || !approx(got.Celsius(), 22) {
		t.Fatalf("Read = %v, %v", got, err)
	}
	if len(fake.requests) != 1 || !bytes.Equal(fake.requests[0], readRequest) {
		t.Fatalf("requests = %v", fake.requests)
	}
}

func TestReadErrors(t *testing.T) {
	fake := &fakeDevice{err: io.ErrUnexpectedEOF}
	dev := &Temper{path: "p", dev: fake}
	if _, err := dev.Read(context.Background()); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("Read = %v, want io.ErrUnexpectedEOF", err)
	}
}

func TestReadCancelled(t *testing.T) {
	fake := &fakeDevice{}
	dev := &Temper{dev: fake}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := dev.Read(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Read = %v", err)
	}
	if len(fake.requests) != 0 {
		t.Fatal("cancelled Read touched device")
	}
}

func TestReadInFlightCancelReturnsContextError(t *testing.T) {
	fake := &fakeDevice{block: true, started: make(chan struct{})}
	dev := &Temper{dev: fake}
	ctx, cancel := context.WithCancel(context.Background())
	results := make(chan error, 1)
	go func() { _, err := dev.Read(ctx); results <- err }()
	<-fake.started
	cancel()
	if err := <-results; !errors.Is(err, context.Canceled) {
		t.Fatalf("Read = %v, want context.Canceled", err)
	}
}

func TestClosedAndNil(t *testing.T) {
	var nilTemper *Temper
	if err := nilTemper.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := nilTemper.Read(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("nil Read = %v", err)
	}
	if nilTemper.Path() != "" {
		t.Fatal("nil Path not empty")
	}
	var zero Temper
	if _, err := zero.Read(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("zero Read = %v", err)
	}
	fake := &fakeDevice{closeErr: io.ErrClosedPipe}
	dev := &Temper{dev: fake}
	if err := dev.Close(); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("Close = %v", err)
	}
	if err := dev.Close(); err != nil || fake.closed != 1 {
		t.Fatalf("second Close = %v, closed %d times", err, fake.closed)
	}
	if _, err := dev.Read(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("Read after Close = %v", err)
	}
}

func TestConcurrentClose(t *testing.T) {
	fake := &fakeDevice{}
	dev := &Temper{dev: fake}
	var workers sync.WaitGroup
	for range 16 {
		workers.Go(func() { dev.Close() })
	}
	workers.Wait()
	if fake.closed != 1 {
		t.Fatalf("closed %d times", fake.closed)
	}
}

func TestOpenInvalidPath(t *testing.T) {
	dev, err := Open("/dev/nonexistent-temper-device-test")
	if err == nil || dev != nil {
		t.Fatalf("Open = %v, %v; want nil, error", dev, err)
	}
}

func TestStringAndPath(t *testing.T) {
	dev := &Temper{path: "/dev/hidraw3"}
	if dev.Path() != "/dev/hidraw3" || dev.String() != "/dev/hidraw3" {
		t.Fatalf("Path/String = %q/%q", dev.Path(), dev.String())
	}
}

func TestFindCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	tempers, err := Find(ctx)
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip(err)
	}
	if len(tempers) != 0 {
		t.Fatalf("Find with cancelled context returned %d devices", len(tempers))
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Find = %v", err)
	}
}

func TestFindDoesNotPanic(t *testing.T) {
	tempers, err := Find(context.Background())
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, dev := range tempers {
		dev.Close()
	}
}

func TestReadDefaultTimeout(t *testing.T) {
	fake := &fakeDevice{block: true, started: make(chan struct{})}
	dev := &Temper{dev: fake}
	results := make(chan error, 1)
	go func() { _, err := dev.Read(context.Background()); results <- err }()
	<-fake.started
	select {
	case err := <-results:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Read = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(ReadTimeout + 3*time.Second):
		t.Fatal("Read without deadline did not time out")
	}
}
