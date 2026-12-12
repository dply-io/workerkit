package host

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTrimLogKeepsUnderTwoHalfLives(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "worker.log")
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	write := func(s string) {
		f, _ := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		f.WriteString(s)
		f.Close()
	}
	day := 24 * time.Hour
	t0 := time.Now()

	write("unknown age\n")
	if err := TrimLog(p, 15*day, t0); err != nil {
		t.Fatal(err)
	}
	if read("worker.log") != "" || read("worker.log.1") != "" {
		t.Fatalf("first trim must drop lines of unknown age: %q / %q", read("worker.log"), read("worker.log.1"))
	}

	write("day 1\n")
	TrimLog(p, 15*day, t0.Add(10*day)) // too soon: nothing moves
	if read("worker.log") != "day 1\n" {
		t.Fatalf("rolled too early: %q", read("worker.log"))
	}

	TrimLog(p, 15*day, t0.Add(16*day))
	if read("worker.log") != "" || read("worker.log.1") != "day 1\n" {
		t.Fatalf("roll: %q / %q", read("worker.log"), read("worker.log.1"))
	}

	write("day 20\n")
	TrimLog(p, 15*day, t0.Add(32*day))
	if read("worker.log.1") != "day 20\n" {
		t.Fatalf("day 1 should be gone by day 32: %q", read("worker.log.1"))
	}
}

func TestTrimLogWithoutALogIsANoop(t *testing.T) {
	dir := t.TempDir()
	if err := TrimLog(filepath.Join(dir, "worker.log"), time.Hour, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "worker.log.1")); !os.IsNotExist(err) {
		t.Fatal("made a .1 for a worker that never logged")
	}
}
