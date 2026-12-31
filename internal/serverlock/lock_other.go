//go:build !android && !linux

package serverlock

import (
	"errors"
)

var ErrAlreadyRunning = errors.New("another SUS process already holds the data-directory lock")

type Lock struct{}

func Acquire(string) (*Lock, error) {
	return nil, errors.New("SUS data-directory process locking is supported only on Android and Linux")
}

func (*Lock) Close() error { return nil }
