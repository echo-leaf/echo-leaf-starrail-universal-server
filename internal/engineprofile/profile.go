// Package engineprofile validates declarative external-engine metadata.
// It deliberately does not install or execute profile-provided scripts.
package engineprofile

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var (
	idPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,61}[a-z0-9]$`)
	shaPattern = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)
)

type Profile struct {
	SchemaVersion int          `json:"schema_version"`
	ID            string       `json:"id"`
	Version       string       `json:"version"`
	License       string       `json:"license"`
	Runtime       Runtime      `json:"runtime"`
	Artifact      Artifact     `json:"artifact"`
	Dependencies  []Dependency `json:"dependencies,omitempty"`
	RequiredPaths []string     `json:"required_paths,omitempty"`
	DataDirs      []string     `json:"data_dirs,omitempty"`
	Launch        Launch       `json:"launch"`
	Readiness     Readiness    `json:"readiness"`
	Stop          StopPolicy   `json:"stop"`
}

type Runtime struct {
	GOOS   []string `json:"goos"`
	GOARCH []string `json:"goarch"`
}

type Artifact struct {
	URL      string `json:"url"`
	Revision string `json:"revision"`
	SHA256   string `json:"sha256"`
}

type Dependency struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type Launch struct {
	Executable string   `json:"executable"`
	Args       []string `json:"args,omitempty"`
	WorkingDir string   `json:"working_dir,omitempty"`
}

type Readiness struct {
	Kind           string `json:"kind"`
	Address        string `json:"address,omitempty"`
	Path           string `json:"path,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

type StopPolicy struct {
	TimeoutSeconds int `json:"timeout_seconds"`
}

// Validate checks profile metadata before any operator-approved engine setup.
// All launch and data paths are relative to the installed profile root.
// The validator never expands variables, evaluates a shell, or downloads files.
func (p Profile) Validate() error {
	if p.SchemaVersion != 1 {
		return fmt.Errorf("unsupported engine profile schema_version %d", p.SchemaVersion)
	}
	if !idPattern.MatchString(p.ID) {
		return errors.New("id must be 2-63 lowercase letters, digits or hyphens and start with a letter or digit")
	}
	if strings.TrimSpace(p.Version) == "" || strings.TrimSpace(p.License) == "" {
		return errors.New("version and license are required")
	}
	if len(p.Runtime.GOOS) == 0 || len(p.Runtime.GOARCH) == 0 {
		return errors.New("runtime goos and goarch must both be non-empty")
	}
	for _, value := range p.Runtime.GOOS {
		if value != "android" && value != "linux" {
			return fmt.Errorf("unsupported runtime GOOS %q", value)
		}
	}
	for _, value := range p.Runtime.GOARCH {
		if value != "arm64" && value != "arm" && value != "amd64" && value != "386" {
			return fmt.Errorf("unsupported runtime GOARCH %q", value)
		}
	}
	if p.Artifact.URL == "" || p.Artifact.Revision == "" || !shaPattern.MatchString(p.Artifact.SHA256) {
		return errors.New("artifact URL, immutable revision and 64-character SHA-256 are required")
	}
	u, err := url.ParseRequestURI(p.Artifact.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("artifact URL must be an absolute HTTPS URL")
	}
	if strings.TrimSpace(p.Launch.Executable) == "" || strings.ContainsRune(p.Launch.Executable, 0) {
		return errors.New("launch executable is required")
	}
	if path.IsAbs(p.Launch.Executable) {
		return errors.New("launch executable must be relative to the installed profile root")
	}
	if err := validateRelativePath(p.Launch.Executable); err != nil {
		return fmt.Errorf("launch executable: %w", err)
	}
	if err := validateOptionalRelativePath(p.Launch.WorkingDir); err != nil {
		return fmt.Errorf("launch working_dir: %w", err)
	}
	for _, arg := range p.Launch.Args {
		if strings.ContainsRune(arg, 0) {
			return errors.New("launch args must not contain NUL bytes")
		}
	}
	for _, item := range p.Dependencies {
		if item.Kind != "executable" && item.Kind != "directory" && item.Kind != "environment" {
			return fmt.Errorf("dependency %q has unsupported kind %q", item.Name, item.Kind)
		}
		if strings.TrimSpace(item.Name) == "" {
			return errors.New("dependency name is required")
		}
		if item.Kind == "directory" {
			if err := validateRelativePath(item.Name); err != nil {
				return fmt.Errorf("dependency directory %q: %w", item.Name, err)
			}
		}
	}
	for _, item := range append(append([]string{}, p.RequiredPaths...), p.DataDirs...) {
		if err := validateRelativePath(item); err != nil {
			return fmt.Errorf("profile path %q: %w", item, err)
		}
	}
	switch p.Readiness.Kind {
	case "process":
		if p.Readiness.Address != "" || p.Readiness.Path != "" {
			return errors.New("process readiness must not define address or path")
		}
	case "http":
		if err := validateReadinessAddress(p.Readiness.Address); err != nil {
			return fmt.Errorf("http readiness address: %w", err)
		}
		if !strings.HasPrefix(p.Readiness.Path, "/") {
			return errors.New("http readiness requires an absolute path")
		}
	case "tcp":
		if err := validateReadinessAddress(p.Readiness.Address); err != nil {
			return fmt.Errorf("tcp readiness address: %w", err)
		}
	default:
		return fmt.Errorf("unsupported readiness kind %q", p.Readiness.Kind)
	}
	if p.Readiness.TimeoutSeconds < 1 || p.Readiness.TimeoutSeconds > 300 {
		return errors.New("readiness timeout_seconds must be between 1 and 300")
	}
	if p.Stop.TimeoutSeconds < 1 || p.Stop.TimeoutSeconds > 300 {
		return errors.New("stop timeout_seconds must be between 1 and 300")
	}
	return nil
}

func validateReadinessAddress(address string) error {
	host, portText, err := net.SplitHostPort(address)
	if err != nil || strings.TrimSpace(host) == "" {
		return errors.New("must be a host:port address")
	}
	ip := net.ParseIP(host)
	if !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
		return errors.New("must target localhost or a loopback IP address")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	return nil
}

func validateOptionalRelativePath(value string) error {
	if value == "" {
		return nil
	}
	return validateRelativePath(value)
}

func validateRelativePath(value string) error {
	if value == "" || strings.ContainsRune(value, 0) || strings.Contains(value, "\\") || path.IsAbs(value) || path.Clean(value) != value || value == "." || value == ".." || strings.HasPrefix(value, "../") {
		return errors.New("must be a clean relative path without traversal")
	}
	return nil
}
