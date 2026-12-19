package main

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestPlaneOutputKeepsDrainingWhenConsoleStalls(t *testing.T) {
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	queue := consoleQueue(writer)
	defer close(queue)
	output := &lastOutput{console: queue}
	done := make(chan string, 1)
	go func() {
		for range cap(queue) + 2 {
			_, _ = output.Write([]byte(strings.Repeat("x", 4096))) // lastOutput always accepts a whole chunk.
		}
		_, _ = output.Write([]byte("\nfailed to start\n")) // Same as above.
		done <- output.line()
	}()
	select {
	case line := <-done:
		if line != "failed to start" || len(output.tail) != 4096 {
			t.Fatalf("unexpected startup tail: %d bytes, last line %q", len(output.tail), line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a blocked console stopped the plane output pump")
	}
}

func TestPlaneOutputCopiesReusedBufferAndMarksConsoleGaps(t *testing.T) {
	queue := make(chan []byte, 1)
	output := &lastOutput{console: queue}
	b := []byte("one")
	if _, err := output.Write(b); err != nil {
		t.Fatal(err)
	}
	copy(b, "two")
	if _, err := output.Write(b); err != nil {
		t.Fatal(err)
	}
	if got := string(<-queue); got != "one" {
		t.Fatalf("copied %q", got)
	}
	if _, err := output.Write([]byte("three")); err != nil {
		t.Fatal(err)
	}
	if got := string(<-queue); !strings.Contains(got, "output skipped") || !strings.HasSuffix(got, "three") {
		t.Fatalf("missing gap marker: %q", got)
	}
}
