package ptyhost

// ring is a shell's recent output, addressed by offset since the shell
// started: it holds [start, start+len(data)).
type ring struct {
	data  []byte
	start int64
}

func (r *ring) end() int64 { return r.start + int64(len(r.data)) }

// write appends p and drops the oldest bytes past max. It returns how many
// bytes it dropped.
func (r *ring) write(p []byte, max int) int {
	r.data = append(r.data, p...)
	return r.trim(len(r.data) - max)
}

// trim drops up to n of the oldest bytes and returns how many it dropped.
func (r *ring) trim(n int) int {
	if n <= 0 {
		return 0
	}
	n = min(n, len(r.data))
	// Copy rather than reslice, so the dropped bytes are freed.
	r.data = append([]byte(nil), r.data[n:]...)
	r.start += int64(n)
	return n
}

// since returns the output from offset on and whether some of it is gone.
func (r *ring) since(offset int64) ([]byte, int64, bool) {
	if offset < r.start {
		return append([]byte(nil), r.data...), r.start, true
	}
	if offset >= r.end() {
		return nil, r.end(), false
	}
	return append([]byte(nil), r.data[offset-r.start:]...), offset, false
}
