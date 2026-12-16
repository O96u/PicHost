package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestRotatingLogBoundsAndRetention(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pichost.log")
	l, err := newRotatingLog(path, 16, 3)
	if err != nil {
		t.Fatal(err)
	}
	for i := byte('a'); i <= 'f'; i++ {
		p := bytes.Repeat([]byte{i}, 16)
		if n, err := l.Write(p); err != nil || n != len(p) {
			t.Fatalf("write: %d %v", n, err)
		}
	}
	for i := 0; i <= 3; i++ {
		p := path
		if i > 0 {
			p = l.archive(i)
		}
		b, err := os.ReadFile(p)
		if err != nil || !bytes.Equal(b, bytes.Repeat([]byte{byte('f'-i)}, 16)) {
			t.Fatalf("archive %d: %q %v", i, b, err)
		}
	}
	if _, err := os.Stat(l.archive(4)); !os.IsNotExist(err) {
		t.Fatalf("unexpected archive: %v", err)
	}
}

func TestRotatingLogLegacyAndConcurrentWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pichost.log")
	if err := os.WriteFile(path, []byte("discard-retained"), 0644); err != nil {
		t.Fatal(err)
	}
	l, err := newRotatingLog(path, 8, 3)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "retained" {
		t.Fatalf("legacy tail: %q %v", b, err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := l.Write(bytes.Repeat([]byte("x"), 23)); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	for _, p := range []string{path, l.archive(1), l.archive(2), l.archive(3)} {
		info, err := os.Stat(p)
		if err != nil || info.Size() > 8 || info.Mode().Perm() != 0600 {
			t.Fatalf("invalid log %s: %v %v", p, info, err)
		}
	}
}

func TestRotatingLogRejectsSymlinks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pichost.log")
	target := filepath.Join(dir, "other")
	if err := os.WriteFile(target, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path+".1"); err != nil {
		t.Skip(err)
	}
	if _, err := newRotatingLog(path, 16, 3); err == nil {
		t.Fatal("accepted symlink archive")
	}
	b, err := os.ReadFile(target)
	if err != nil || string(b) != "keep" {
		t.Fatal("external target changed")
	}
}
