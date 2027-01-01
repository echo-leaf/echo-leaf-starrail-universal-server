package engineprofile

import "testing"

func validProfile() Profile {
	return Profile{
		SchemaVersion: 1,
		ID:            "demo-engine",
		Version:       "1.2.3",
		License:       "MIT",
		Runtime:       Runtime{GOOS: []string{"android"}, GOARCH: []string{"arm64"}},
		Artifact:      Artifact{URL: "https://example.org/engine.tar.gz", Revision: "v1.2.3", SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		Dependencies:  []Dependency{{Kind: "executable", Name: "java"}, {Kind: "directory", Name: "resources"}},
		RequiredPaths: []string{"config/server.json"},
		DataDirs:      []string{"data"},
		Launch:        Launch{Executable: "bin/engine", Args: []string{"--config", "config/server.json"}},
		Readiness:     Readiness{Kind: "http", Address: "127.0.0.1:8080", Path: "/health", TimeoutSeconds: 30},
		Stop:          StopPolicy{TimeoutSeconds: 10},
	}
}

func TestValidProfile(t *testing.T) {
	if err := validProfile().Validate(); err != nil {
		t.Fatalf("valid profile rejected: %v", err)
	}
}

func TestRejectsMutableOrUnhashedArtifact(t *testing.T) {
	p := validProfile()
	p.Artifact.URL = "http://example.org/engine.tar.gz"
	if err := p.Validate(); err == nil {
		t.Fatal("expected non-HTTPS artifact URL to be rejected")
	}
	p = validProfile()
	p.Artifact.SHA256 = "latest"
	if err := p.Validate(); err == nil {
		t.Fatal("expected missing SHA-256 to be rejected")
	}
}

func TestRejectsPathTraversal(t *testing.T) {
	p := validProfile()
	p.DataDirs = []string{"../../shared"}
	if err := p.Validate(); err == nil {
		t.Fatal("expected path traversal to be rejected")
	}
}

func TestRejectsUnsupportedRuntimeAndReadiness(t *testing.T) {
	p := validProfile()
	p.Runtime.GOOS = []string{"windows"}
	if err := p.Validate(); err == nil {
		t.Fatal("expected unsupported GOOS to be rejected")
	}
	p = validProfile()
	p.Readiness.Kind = "shell"
	if err := p.Validate(); err == nil {
		t.Fatal("expected arbitrary shell readiness to be rejected")
	}
}

func TestRejectsInvalidReadinessAddresses(t *testing.T) {
	for _, address := range []string{"", "127.0.0.1", "localhost:0", "localhost:65536", "8.8.8.8:53", "example.org:8080"} {
		p := validProfile()
		p.Readiness.Address = address
		if err := p.Validate(); err == nil {
			t.Errorf("expected invalid HTTP readiness address %q to be rejected", address)
		}
	}
	p := validProfile()
	p.Readiness.Kind = "tcp"
	p.Readiness.Path = ""
	p.Readiness.Address = "127.0.0.1"
	if err := p.Validate(); err == nil {
		t.Fatal("expected TCP readiness address without a port to be rejected")
	}
}


func TestAllowsLoopbackReadinessAddresses(t *testing.T) {
	for _, address := range []string{"localhost:8080", "127.0.0.1:8080", "[::1]:8080"} {
		p := validProfile()
		p.Readiness.Address = address
		if err := p.Validate(); err != nil {
			t.Errorf("loopback readiness address %q rejected: %v", address, err)
		}
	}
}

func TestRejectsNULInArguments(t *testing.T) {
	p := validProfile()
	p.Launch.Args = []string{"--flag\x00malicious"}
	if err := p.Validate(); err == nil {
		t.Fatal("expected NUL argument to be rejected")
	}
}

func TestRejectsLaunchExecutableTraversal(t *testing.T) {
	p := validProfile()
	p.Launch.Executable = "../../outside/bin/engine"
	if err := p.Validate(); err == nil {
		t.Fatal("expected launch executable path traversal to be rejected")
	}
}

func TestRejectsTrailingHyphenInID(t *testing.T) {
	p := validProfile()
	p.ID = "demo-engine-"
	if err := p.Validate(); err == nil {
		t.Fatal("expected trailing hyphen in id to be rejected")
	}
}

func TestRejectsAbsoluteLaunchExecutable(t *testing.T) {
	p := validProfile()
	p.Launch.Executable = "/usr/bin/engine"
	if err := p.Validate(); err == nil {
		t.Fatal("expected absolute launch executable path to be rejected")
	}
}
