//go:build unix

package hid

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/taigrr/hidraw/v2"
)

var request = []byte{0, 1, 128, 51, 1, 0, 0, 0, 0}

// socketPair returns a stream device and the peer end standing in for the
// sensor. Sockets are pollable, like hidraw nodes.
func socketPair(t *testing.T) (*streamDevice, *os.File) {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, fd := range fds {
		if err := syscall.SetNonblock(fd, true); err != nil {
			t.Fatal(err)
		}
	}
	device := newStreamDevice(hidraw.NewDevice(os.NewFile(uintptr(fds[0]), "device")))
	peer := os.NewFile(uintptr(fds[1]), "peer")
	t.Cleanup(func() { device.Close(); peer.Close() })
	if err := peer.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return device, peer
}

func expectRequest(t *testing.T, peer *os.File) {
	t.Helper()
	got := make([]byte, len(request))
	if _, err := io.ReadFull(peer, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, request) {
		t.Fatalf("request = %v, want %v", got, request)
	}
}

func exchange(device *streamDevice, ctx context.Context) (<-chan error, []byte) {
	response := make([]byte, 8)
	results := make(chan error, 1)
	go func() { results <- device.Exchange(ctx, request, response) }()
	return results, response
}

func wait(t *testing.T, results <-chan error) error {
	t.Helper()
	select {
	case err := <-results:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("exchange did not return")
		return nil
	}
}

func TestExchangeFragmentedResponse(t *testing.T) {
	device, peer := socketPair(t)
	results, response := exchange(device, context.Background())
	expectRequest(t, peer)
	for _, fragment := range [][]byte{{0, 0, 0xff}, {0xec, 0, 0, 0, 0}} {
		if _, err := peer.Write(fragment); err != nil {
			t.Fatal(err)
		}
	}
	if err := wait(t, results); err != nil {
		t.Fatal(err)
	}
	if want := []byte{0, 0, 0xff, 0xec, 0, 0, 0, 0}; !bytes.Equal(response, want) {
		t.Fatalf("response = %v, want %v", response, want)
	}
}

func TestExchangeCancellationAndRecovery(t *testing.T) {
	device, peer := socketPair(t)
	ctx, cancel := context.WithCancel(context.Background())
	results, _ := exchange(device, ctx)
	expectRequest(t, peer)
	cancel()
	if err := wait(t, results); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled exchange = %v, want context.Canceled", err)
	}
	results, response := exchange(device, context.Background())
	expectRequest(t, peer)
	if _, err := peer.Write([]byte{0, 0, 0x08, 0x98, 0, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := wait(t, results); err != nil || response[2] != 0x08 || response[3] != 0x98 {
		t.Fatalf("recovery exchange = %v, %v", response, err)
	}
}

func TestExchangeTruncatedResponse(t *testing.T) {
	device, peer := socketPair(t)
	results, _ := exchange(device, context.Background())
	expectRequest(t, peer)
	if _, err := peer.Write([]byte{0, 0, 0x08, 0x98}); err != nil {
		t.Fatal(err)
	}
	peer.Close()
	if err := wait(t, results); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated exchange = %v, want io.ErrUnexpectedEOF", err)
	}
}

func TestCloseTwice(t *testing.T) {
	device, _ := socketPair(t)
	if err := device.Close(); err != nil {
		t.Fatal(err)
	}
	_ = device.Close()
}

func TestExchangeDrainsStaleReport(t *testing.T) {
	device, peer := socketPair(t)
	ctx, cancel := context.WithCancel(context.Background())
	results, _ := exchange(device, ctx)
	expectRequest(t, peer)
	cancel()
	if err := wait(t, results); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled exchange = %v", err)
	}
	// The late reply to the cancelled request must not answer the next one.
	if _, err := peer.Write([]byte{0, 0, 0x01, 0x01, 0, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	results, response := exchange(device, context.Background())
	expectRequest(t, peer)
	if _, err := peer.Write([]byte{0, 0, 0x08, 0x98, 0, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := wait(t, results); err != nil || response[2] != 0x08 {
		t.Fatalf("exchange = %v, %v; want fresh report", response, err)
	}
}
