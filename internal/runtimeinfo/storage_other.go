//go:build !android && !linux

package runtimeinfo

import "errors"

func detectStorage(string) (*StorageInfo, error) {
	return nil, errors.New("filesystem capacity reporting is not supported on this platform")
}
