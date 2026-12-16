package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"sync"
)

// FPK owns the private log directory. Serialize concurrent writes and keep
// a fixed number of regular files; reject symlinks.
type rotatingLog struct {
	mu sync.Mutex
	path string
	limit int64
	backups int
}

func (l *rotatingLog) archive(i int) string {
	return l.path + "." + strconv.Itoa(i)
}

func regularLog(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid log file: %s", path)
	}
	return info, nil
}

func newRotatingLog(path string, limit int64, backups int) (*rotatingLog, error) {
	if limit <= 0 || backups < 1 {
		return nil, fmt.Errorf("invalid log rotation limits")
	}
	l := &rotatingLog{path: path, limit: limit, backups: backups}
	// Validate every destination before modifying any existing log.
	for i := 0; i <= backups; i++ {
		p := path
		if i > 0 {
			p = l.archive(i)
		}
		if _, err := regularLog(p); err != nil {
			return nil, err
		}
	}
	for i := 0; i <= backups; i++ {
		p := path
		if i > 0 {
			p = l.archive(i)
		}
		info, err := regularLog(p)
		if err != nil {
			return nil, err
		}
		if info == nil {
			continue
		}
		if err := os.Chmod(p, 0600); err != nil {
			return nil, err
		}
		// Preserve the newest bytes of an oversized pre-upgrade log.
		if info.Size() > limit {
			f, err := os.OpenFile(p, os.O_RDWR, 0600)
			if err != nil {
				return nil, err
			}
			tail := make([]byte, limit)
			_, err = f.ReadAt(tail, info.Size()-limit)
			if err == nil {
				err = f.Truncate(0)
			}
			if err == nil {
				_, err = f.WriteAt(tail, 0)
			}
			closeErr := f.Close()
			if err != nil {
				return nil, err
			}
			if closeErr != nil {
				return nil, closeErr
			}
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	return l, f.Close()
}

func (l *rotatingLog) rotate() error {
	for i := 0; i <= l.backups; i++ {
		p := l.path
		if i > 0 {
			p = l.archive(i)
		}
		if _, err := regularLog(p); err != nil {
			return err
		}
	}
	if err := os.Remove(l.archive(l.backups)); err != nil && !os.IsNotExist(err) {
		return err
	}
	for i := l.backups - 1; i >= 1; i-- {
		if err := os.Rename(l.archive(i), l.archive(i+1)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return os.Rename(l.path, l.archive(1))
}

func (l *rotatingLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	written := 0
	for len(p) > 0 {
		info, err := regularLog(l.path)
		if err != nil {
			return written, err
		}
		var size int64
		if info != nil {
			size = info.Size()
		}
		if size >= l.limit || (size > 0 && int64(len(p)) > l.limit-size && int64(len(p)) <= l.limit) {
			if err := l.rotate(); err != nil {
				return written, err
			}
			size = 0
		}
		chunk := int64(len(p))
		if chunk > l.limit-size {
			chunk = l.limit-size
		}
		f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return written, err
		}
		n, err := f.Write(p[:int(chunk)])
		closeErr := f.Close()
		written += n
		p = p[n:]
		if err != nil {
			return written, err
		}
		if closeErr != nil {
			return written, closeErr
		}
		if int64(n) != chunk {
			return written, io.ErrShortWrite
		}
	}
	return written, nil
}
