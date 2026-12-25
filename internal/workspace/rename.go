package workspace

import (
	"errors"
	"os"
	"runtime"
	"time"
)

// rename moves a folder. On Windows that fails while another program, such as
// a virus scanner looking at new files, has one of them open for a moment.
func rename(from, to string) error {
	err := os.Rename(from, to)
	for end := time.Now().Add(3 * time.Second); runtime.GOOS == "windows" && err != nil && !errors.Is(err, os.ErrNotExist) && time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
		err = os.Rename(from, to)
	}
	return err
}
