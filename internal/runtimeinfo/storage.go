package runtimeinfo

// StorageInfo reports filesystem capacity without disclosing the inspected path.
type StorageInfo struct {
	TotalBytes     uint64 `json:"total_bytes"`
	AvailableBytes uint64 `json:"available_bytes"`
	FreeBytes      uint64 `json:"free_bytes"`
}
