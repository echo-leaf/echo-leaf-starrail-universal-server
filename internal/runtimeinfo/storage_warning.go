package runtimeinfo

// DefaultMinimumAvailableBytes is the non-fatal low-storage warning threshold.
const DefaultMinimumAvailableBytes uint64 = 512 << 20

// HasLowStorage reports whether detected available space is below threshold.
// Missing storage information is unknown, not a low-storage condition.
func HasLowStorage(info Info, threshold uint64) bool {
	return info.Storage != nil && info.Storage.AvailableBytes < threshold
}
