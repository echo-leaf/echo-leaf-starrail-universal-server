package supervisor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewRequiresExistingExecutable(t *testing.T) {
	_, err := New(Config{Executable: filepath.Join(t.TempDir(), "missing")})
	if err == nil {
		t.Fatal("expected missing executable error")
	}
}

func TestNewRejectsInvalidEnvironmentEntry(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	_, err = New(Config{Executable: path, Env: []string{"NOT_A_VALID_ENV"}})
	if err == nil {
		t.Fatal("expected invalid environment entry error")
	}
}

func TestNewRejectsInvalidEnvironmentNames(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{"BAD KEY=value", "9BAD=value", "BAD\x00KEY=value"} {
		if _, err := New(Config{Executable: path, Env: []string{item}}); err == nil {
			t.Fatalf("expected invalid environment entry %q to be rejected", item)
		}
	}
}

func TestNewRejectsNonExecutableFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-executable")
	if err := os.WriteFile(path, []byte("placeholder"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Config{Executable: path}); err == nil {
		t.Fatal("expected non-executable file to be rejected")
	}
}

func TestStartStatusLogsAndStop(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	manager, err := New(Config{
		Executable: path,
		Args:       []string{"-test.run=TestSupervisorHelperProcess"},
		Env:        []string{"SUS_SUPERVISOR_HELPER=1", "SUS_SUPERVISOR_SLEEP=1"},
		LogLimit:   4096,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	if err := manager.Start(); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second Start() error=%v, want ErrAlreadyRunning", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(manager.Snapshot().LogTail, "supervisor-helper-ready") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(manager.Snapshot().LogTail, "supervisor-helper-ready") {
		t.Fatal("helper output was not captured")
	}
	done := manager.Done()
	if done == nil {
		t.Fatal("expected process completion channel")
	}
	if err := manager.Stop(2 * time.Second); err != nil {
		t.Fatalf("Stop() error=%v", err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("process completion channel was not closed after Stop")
	}
	status := manager.Snapshot()
	if status.Running {
		t.Fatal("process is still marked running after Stop")
	}
	if status.ExitCode == nil {
		t.Fatal("expected an exit code after process stopped")
	}
}

func TestConfiguredEnvironmentOverridesParent(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUS_SUPERVISOR_OVERRIDE", "parent")
	manager, err := New(Config{
		Executable: path,
		Args:       []string{"-test.run=TestSupervisorHelperProcess"},
		Env:        []string{"SUS_SUPERVISOR_HELPER=1", "SUS_SUPERVISOR_OVERRIDE=child"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(manager.Snapshot().LogTail, "override=child") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(manager.Snapshot().LogTail, "override=child") {
		t.Fatalf("child did not receive configured override: %q", manager.Snapshot().LogTail)
	}
	if err := manager.Stop(2 * time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestSupervisorHelperProcess(t *testing.T) {
	if os.Getenv("SUS_SUPERVISOR_HELPER") != "1" {
		return
	}
	_, _ = os.Stdout.WriteString("supervisor-helper-ready\n")
	_, _ = os.Stdout.WriteString("override=" + os.Getenv("SUS_SUPERVISOR_OVERRIDE") + "\n")
	if os.Getenv("SUS_SUPERVISOR_SLEEP") == "1" {
		for {
			time.Sleep(time.Second)
		}
	}
}
