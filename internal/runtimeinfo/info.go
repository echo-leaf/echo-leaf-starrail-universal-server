package runtimeinfo

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Info describes the process target without exposing environment values or paths.
type Info struct {
	GOOS        string       `json:"goos"`
	GOARCH      string       `json:"goarch"`
	Class       string       `json:"class"`
	Termux      bool         `json:"termux"`
	PRootHint   bool         `json:"proot_hint"`
	Limitations []string     `json:"limitations"`
	Storage     *StorageInfo `json:"storage,omitempty"`
}

// Detect reports conservative runtime hints. PRoot detection is heuristic;
// an unset hint does not prove that a Linux process is running natively.
func Detect() Info {
	prefix := os.Getenv("PREFIX")
	termux := strings.Contains(prefix, "/com.termux/files/usr")
	prootHint := hasAnyEnv("PROOT_TMP_DIR", "PROOT_LOADER", "PROOT_L2S_DIR", "PROOT_NO_SECCOMP")
	class := classify(runtime.GOOS, prootHint)
	limitations := []string{}
	switch class {
	case "android-native":
		limitations = append(limitations,
			"Android app sandbox and power-management policies still apply.",
			"A running process is not guaranteed to remain alive when the app is backgrounded or stopped.",
		)
	case "linux-proot-suspected":
		limitations = append(limitations,
			"PRoot is a userspace compatibility layer, not a virtual machine or real root environment.",
			"Keep the PRoot session open; do not assume child processes can detach and survive session exit.",
		)
	case "linux-runtime-unknown":
		limitations = append(limitations,
			"Linux target detected, but the process cannot reliably determine whether it is native Linux or running under PRoot.",
		)
	}
	dataDir := os.Getenv("SUS_DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	storage, _ := detectStorage(filepath.Clean(dataDir))
	return Info{
		GOOS:        runtime.GOOS,
		GOARCH:      runtime.GOARCH,
		Class:       class,
		Termux:      termux,
		PRootHint:   prootHint,
		Limitations: limitations,
		Storage:     storage,
	}
}

func hasAnyEnv(names ...string) bool {
	for _, name := range names {
		if os.Getenv(name) != "" {
			return true
		}
	}
	return false
}

func classify(goos string, prootHint bool) string {
	switch {
	case goos == "android":
		return "android-native"
	case goos == "linux" && prootHint:
		return "linux-proot-suspected"
	case goos == "linux":
		return "linux-runtime-unknown"
	default:
		return "other"
	}
}
