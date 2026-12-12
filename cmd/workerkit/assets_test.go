package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadAssetsSkipsHidden(t *testing.T) {
	d := t.TempDir()
	for _, f := range []string{"index.html", ".dev.vars", ".workerkit/state.db", ".git/config", ".well-known/security.txt"} {
		os.MkdirAll(filepath.Dir(filepath.Join(d, f)), 0o755)
		os.WriteFile(filepath.Join(d, f), []byte("x"), 0o644)
	}
	got, err := readAssets(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["/index.html"] == nil || got["/.well-known/security.txt"] == nil {
		t.Fatalf("assets: %v", got)
	}
}
