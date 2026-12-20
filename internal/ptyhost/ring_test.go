package ptyhost

import (
	"bytes"
	"testing"
)

func TestReplayBytes(t *testing.T) {
	for _, chunk := range [][]byte{[]byte("line\r\n"), []byte("界👋\u0301"), []byte("\x1b[?1049h\x1b[3;1Hx\x1b[?1049l")} {
		var r ring
		data := bytes.Repeat(chunk, 300)
		for _, b := range data {
			r.write([]byte{b}, 1024)
		}
		for _, offset := range []int64{0, r.start, r.end() - 1, r.end()} {
			got, start, gap := r.since(offset)
			if start != max(offset, r.start) || gap != (offset < r.start) || !bytes.Equal(got, data[start:]) {
				t.Fatal(offset, start, gap)
			}
		}
	}
}
func BenchmarkReplay(b *testing.B) {
	var r ring
	r.write(make([]byte, 1<<20), 1<<20)
	for _, tc := range []struct {
		name string
		n    int
	}{{"4K", 4096}, {"1M", 1 << 20}} {
		b.Run(tc.name, func(b *testing.B) {
			b.SetBytes(int64(tc.n))
			b.ReportAllocs()
			for b.Loop() {
				r.since(r.end() - int64(tc.n))
			}
		})
	}
}
