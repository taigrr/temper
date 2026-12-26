package temper

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"
)

// Pipes exercise pollable descriptors without requiring a USB thermometer.
// Observe the request before cancelling, so this cannot pass by only checking
// an already-cancelled context at entry.
func TestInFlightCancellationAllowsNextRead(t *testing.T) {
	responseReader, responseWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { responseReader.Close(); responseWriter.Close() })
	requestReader, requestWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { requestReader.Close(); requestWriter.Close() })
	device := &Temper{reader: responseReader, writer: requestWriter}
	t.Cleanup(func() { device.Close() })
	const watchdog = 5 * time.Second
	if err := requestReader.SetReadDeadline(time.Now().Add(watchdog)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type result struct {
		value float32
		err   error
	}
	results := make(chan result, 1)
	go func() { value, err := device.ReadCWithContext(ctx); results <- result{value, err} }()
	// Closing the response side also releases a regressed, stuck read before
	// cleanup tries to acquire the device lock.
	defer responseWriter.Close()
	request := make([]byte, 9)
	if _, err := io.ReadFull(requestReader, request); err != nil {
		t.Fatal(err)
	}
	if want := []byte{0, 1, 128, 51, 1, 0, 0, 0, 0}; !bytes.Equal(request, want) {
		t.Fatalf("request = %v, want %v", request, want)
	}
	cancel()
	select {
	case got := <-results:
		if got.value != 0 || !errors.Is(got.err, context.Canceled) {
			t.Fatalf("cancelled read = (%v, %v), want (0, context.Canceled)", got.value, got.err)
		}
	case <-time.After(watchdog):
		responseWriter.Close()
		<-results
		t.Fatal("cancellation did not unblock the in-flight read")
	}
	// A new transaction must not inherit the cancellation watcher's deadline.
	nextCtx, nextCancel := context.WithTimeout(context.Background(), watchdog)
	defer nextCancel()
	go func() { value, err := device.ReadCWithContext(nextCtx); results <- result{value, err} }()
	if _, err := io.ReadFull(requestReader, request); err != nil {
		t.Fatal(err)
	}
	if _, err := responseWriter.Write([]byte{0, 0, 0x08, 0x98, 0, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-results:
		if got.value != 22 || got.err != nil {
			t.Fatalf("next read = (%v, %v), want (22, nil)", got.value, got.err)
		}
	case <-time.After(watchdog):
		responseWriter.Close()
		<-results
		t.Fatal("next transaction did not complete")
	}
	if err := device.Close(); err != nil {
		t.Fatalf("Close after cancellation and recovery: %v", err)
	}
}
