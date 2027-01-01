//go:build android || linux

// Package serverlock prevents multiple SUS processes from sharing one data directory.
package serverlock

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

var ErrAlreadyRunning = errors.New("another SUS process already holds the data-directory lock")

// Lock holds an advisory OS file lock until Close or process exit.
type Lock struct {
	file *os.File
}

// Acquire obtains a non-blocking exclusive lock. The lock file is intentionally
// retained after release: removing it could let concurrent processes lock
// different inodes at the same path.
func Acquire(path string) (*Lock, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open SUS data-directory lock: %w", err)
	}
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("secure SUS data-directory lock: %w", err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, ErrAlreadyRunning
		}
		return nil, fmt.Errorf("acquire SUS data-directory lock: %w", err)
	}
	return &Lock{file: file}, nil
}

// Close releases the OS lock and closes its descriptor.
func (l *Lock) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	file := l.file
	l.file = nil
	unlockErr := syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	closeErr := file.Close()
	if unlockErr != nil {
		return fmt.Errorf("release SUS data-directory lock: %w", unlockErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close SUS data-directory lock: %w", closeErr)
	}
	return nil
}
