package temper

import (
	"errors"
	"os"
	"sync"
	"testing"
)

func TestCloseReleasesDescriptorsAfterErrors(t *testing.T) {
	for _, scenario := range []struct {
		name          string
		closeReader   bool
		closeWriter   bool
		missingReader bool
		missingWriter bool
	}{
		{name: "initialized"},
		{name: "reader already closed", closeReader: true},
		{name: "writer already closed", closeWriter: true},
		{name: "both already closed", closeReader: true, closeWriter: true},
		{name: "reader only", missingWriter: true},
		{name: "writer only", missingReader: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { reader.Close(); writer.Close() })
			device := &Temper{reader: reader, writer: writer}
			if scenario.missingReader {
				device.reader = nil
			}
			if scenario.missingWriter {
				device.writer = nil
			}
			if scenario.closeReader {
				if err := reader.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if scenario.closeWriter {
				if err := writer.Close(); err != nil {
					t.Fatal(err)
				}
			}
			err = device.Close()
			if scenario.closeReader || scenario.closeWriter {
				if !errors.Is(err, os.ErrClosed) {
					t.Fatalf("Close() error = %v, want os.ErrClosed", err)
				}
				var pathErr *os.PathError
				if !errors.As(err, &pathErr) {
					t.Fatalf("Close() error = %T, want *os.PathError", err)
				}
				wantPath := writer.Name()
				if scenario.closeReader {
					wantPath = reader.Name()
				}
				if pathErr.Path != wantPath {
					t.Fatalf("Close() error path = %q, want %q", pathErr.Path, wantPath)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if device.reader != nil || device.writer != nil {
				t.Fatal("Close retained file references")
			}
			if !scenario.missingReader {
				if _, err := reader.Stat(); !errors.Is(err, os.ErrClosed) {
					t.Fatalf("reader still open: %v", err)
				}
			}
			if !scenario.missingWriter {
				if _, err := writer.Stat(); !errors.Is(err, os.ErrClosed) {
					t.Fatalf("writer still open: %v", err)
				}
			}
			if err := device.Close(); err != nil {
				t.Fatalf("second Close() = %v", err)
			}
			if _, err := device.ReadC(); !errors.Is(err, ErrUninitializedTemper) {
				t.Fatalf("ReadC after Close() = %v", err)
			}
		})
	}
}

func TestConcurrentCloseReleasesDescriptors(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close(); writer.Close() })
	device := &Temper{reader: reader, writer: writer}
	const callers = 16
	start := make(chan struct{})
	results := make(chan error, callers)
	var workers sync.WaitGroup
	for range callers {
		workers.Go(func() { <-start; results <- device.Close() })
	}
	close(start)
	workers.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Errorf("concurrent Close() = %v", err)
		}
	}
	for _, file := range []*os.File{reader, writer} {
		if _, err := file.Stat(); !errors.Is(err, os.ErrClosed) {
			t.Errorf("descriptor still open: %v", err)
		}
	}
	if device.reader != nil || device.writer != nil {
		t.Fatal("Close retained file references")
	}
}
