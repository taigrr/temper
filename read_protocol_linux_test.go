package temper

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Regular files let us exercise the public transaction without USB hardware.
func TestReadTemperatureTransaction(t *testing.T) {
	tests := []struct {
		name       string
		response   []byte
		fahrenheit bool
		want       float32
		wantErr    error
	}{
		{name: "negative celsius", response: []byte{0, 0, 0xff, 0xec, 0, 0, 0, 0}, want: -0.2},
		{name: "fahrenheit", response: []byte{0, 0, 0x08, 0x98, 0, 0, 0, 0}, fahrenheit: true, want: 71.6},
		{name: "empty response", wantErr: io.EOF},
		{name: "truncated celsius", response: []byte{0, 0, 0x08, 0x98}, wantErr: io.ErrUnexpectedEOF},
		{name: "truncated fahrenheit", response: []byte{0, 0, 0x08, 0x98}, fahrenheit: true, wantErr: io.ErrUnexpectedEOF},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			device, requestPath := protocolDevice(t, test.response)
			var got float32
			var err error
			if test.fahrenheit {
				got, err = device.ReadFWithContext(context.Background())
			} else {
				got, err = device.ReadCWithContext(context.Background())
			}
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("read error = %v, want %v", err, test.wantErr)
			}
			if diff := got - test.want; diff > 0.01 || diff < -0.01 {
				t.Fatalf("temperature = %v, want %v", got, test.want)
			}
			request, err := os.ReadFile(requestPath)
			if err != nil {
				t.Fatal(err)
			}
			if want := []byte{0, 1, 128, 51, 1, 0, 0, 0, 0}; !bytes.Equal(request, want) {
				t.Fatalf("request = %v, want %v", request, want)
			}
		})
	}
}

func TestCancelledReadDoesNotTouchDevice(t *testing.T) {
	device, requestPath := protocolDevice(t, []byte{0, 0, 0x08, 0x98, 0, 0, 0, 0})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := device.ReadCWithContext(ctx); got != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled read = (%v, %v)", got, err)
	}
	request, err := os.ReadFile(requestPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(request) != 0 {
		t.Fatalf("cancelled read wrote %v", request)
	}
	// A subsequent read also proves the cancelled call didn't consume a response.
	if got, err := device.ReadC(); err != nil || got != 22 {
		t.Fatalf("subsequent read = (%v, %v), want (22, nil)", got, err)
	}
}

func protocolDevice(t *testing.T, response []byte) (*Temper, string) {
	t.Helper()
	directory := t.TempDir()
	responsePath := filepath.Join(directory, "response")
	if err := os.WriteFile(responsePath, response, 0600); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(responsePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	requestPath := filepath.Join(directory, "request")
	writer, err := os.Create(requestPath)
	if err != nil {
		t.Fatal(err)
	}
	device := &Temper{reader: reader, writer: writer}
	t.Cleanup(func() { device.Close() })
	return device, requestPath
}
