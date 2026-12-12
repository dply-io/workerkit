package host

import (
	"io"
	"os"
	"time"
)

// LogHalfLife is how often a worker.log rolls to worker.log.1. A line lives at most two of these
// (one in worker.log, one in .1): under the 30 days the privacy policy promises.
const LogHalfLife = 15 * 24 * time.Hour

// TrimLog rolls path to path.1 every `every`, so nothing in either is older than 2×every. The time
// of the last roll is path.1's mtime. With no path.1 the log's age is unknown, so the first call
// empties it rather than keep lines that may already be too old. Copy-then-truncate, because a
// running process holds path open with O_APPEND and keeps writing to the emptied file.
// ponytail: a line written between the copy and the truncate is lost; fine for a log.
func TrimLog(path string, every time.Duration, now time.Time) error {
	old := path + ".1"
	st, err := os.Stat(old)
	if err == nil && now.Sub(st.ModTime()) < every {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		return nil // nothing logged yet
	}
	if os.IsNotExist(err) {
		if err := os.WriteFile(old, nil, 0o600); err != nil {
			return err
		}
		os.Chtimes(old, now, now)
		return os.Truncate(path, 0)
	}
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(old, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	os.Chtimes(old, now, now)
	return os.Truncate(path, 0)
}
