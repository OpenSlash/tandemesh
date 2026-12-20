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
	mirror := consoleQueue(writer)
	defer close(mirror.queue)
	output := &lastOutput{console: mirror}
	done := make(chan string, 1)
	go func() {
		for range cap(mirror.queue) + 2 {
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
	mirror := &consoleMirror{queue: make(chan []byte, 1)}
	queue := mirror.queue
	output := &lastOutput{console: mirror}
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

// A gap left by a plane that restarted is marked before the next plane's
// first output.
func TestPlaneOutputMarksAGapAcrossRestarts(t *testing.T) {
	mirror := &consoleMirror{queue: make(chan []byte, 1)}
	first := &lastOutput{console: mirror}
	_, _ = first.Write([]byte("fills the queue"))
	_, _ = first.Write([]byte("dropped"))
	<-mirror.queue
	restarted := &lastOutput{console: mirror}
	_, _ = restarted.Write([]byte("after restart"))
	if got := string(<-mirror.queue); !strings.Contains(got, "output skipped") || !strings.HasSuffix(got, "after restart") {
		t.Fatalf("missing gap marker after a restart: %q", got)
	}
}
