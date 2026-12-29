package supervisor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	ErrAlreadyRunning = errors.New("managed process is already running")
	ErrStopTimeout    = errors.New("managed process did not stop before timeout and was killed")
)

const defaultLogLimit = 64 << 10

type Config struct {
	Executable string
	Args       []string
	Dir        string
	Env        []string
	LogLimit   int
}

type Snapshot struct {
	Configured  bool       `json:"configured"`
	Running     bool       `json:"running"`
	PID         int        `json:"pid,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	ExitCode    *int       `json:"exit_code,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
	LogTail     string     `json:"log_tail,omitempty"`
}

type Manager struct {
	mu        sync.Mutex
	config    Config
	cmd       *exec.Cmd
	done      chan struct{}
	running   bool
	startedAt *time.Time
	exitCode  *int
	lastError string
	logs      *tailBuffer
}

func New(config Config) (*Manager, error) {
	if strings.TrimSpace(config.Executable) == "" {
		return nil, errors.New("engine executable path is required")
	}
	executable, err := filepath.Abs(config.Executable)
	if err != nil {
		return nil, fmt.Errorf("resolve engine executable: %w", err)
	}
	info, err := os.Stat(executable)
	if err != nil {
		return nil, fmt.Errorf("stat engine executable: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("engine executable must be a regular file")
	}
	config.Executable = executable
	if config.Dir != "" {
		dir, err := filepath.Abs(config.Dir)
		if err != nil {
			return nil, fmt.Errorf("resolve engine working directory: %w", err)
		}
		info, err := os.Stat(dir)
		if err != nil {
			return nil, fmt.Errorf("stat engine working directory: %w", err)
		}
		if !info.IsDir() {
			return nil, errors.New("engine working directory must be a directory")
		}
		config.Dir = dir
	}
	for _, item := range config.Env {
		key, _, ok := strings.Cut(item, "=")
		if !ok || key == "" || strings.ContainsAny(key, " \t\r\n") {
			return nil, fmt.Errorf("invalid engine environment entry %q", item)
		}
	}
	if config.LogLimit <= 0 {
		config.LogLimit = defaultLogLimit
	}
	return &Manager{config: config, logs: newTailBuffer(config.LogLimit)}, nil
}

func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		return ErrAlreadyRunning
	}
	cmd := exec.Command(m.config.Executable, m.config.Args...)
	cmd.Dir = m.config.Dir
	if len(m.config.Env) > 0 {
		cmd.Env = append(os.Environ(), m.config.Env...)
	}
	m.logs.Reset()
	cmd.Stdout = m.logs
	cmd.Stderr = m.logs
	if err := cmd.Start(); err != nil {
		m.lastError = err.Error()
		return fmt.Errorf("start managed engine: %w", err)
	}
	now := time.Now().UTC()
	done := make(chan struct{})
	m.cmd = cmd
	m.done = done
	m.running = true
	m.startedAt = &now
	m.exitCode = nil
	m.lastError = ""
	go m.wait(cmd, done)
	return nil
}

func (m *Manager) wait(cmd *exec.Cmd, done chan struct{}) {
	err := cmd.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.running = false
	if cmd.ProcessState != nil {
		code := cmd.ProcessState.ExitCode()
		m.exitCode = &code
	}
	if err != nil {
		m.lastError = err.Error()
	}
	close(done)
}

func (m *Manager) Stop(timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	m.mu.Lock()
	if !m.running || m.cmd == nil || m.cmd.Process == nil {
		m.mu.Unlock()
		return nil
	}
	cmd, done := m.cmd, m.done
	m.mu.Unlock()

	if err := cmd.Process.Signal(os.Interrupt); err != nil && !errors.Is(err, os.ErrProcessDone) {
		_ = cmd.Process.Kill()
		<-done
		return fmt.Errorf("signal managed engine: %w", err)
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return nil
	case <-timer.C:
		_ = cmd.Process.Kill()
		<-done
		return ErrStopTimeout
	}
}

func (m *Manager) Snapshot() Snapshot {
	m.mu.Lock()
	snapshot := Snapshot{
		Configured: m.config.Executable != "",
		Running:    m.running,
		LastError:  m.lastError,
	}
	if m.running && m.cmd != nil && m.cmd.Process != nil {
		snapshot.PID = m.cmd.Process.Pid
	}
	if m.startedAt != nil {
		value := *m.startedAt
		snapshot.StartedAt = &value
	}
	if m.exitCode != nil {
		value := *m.exitCode
		snapshot.ExitCode = &value
	}
	m.mu.Unlock()
	snapshot.LogTail = m.logs.String()
	return snapshot
}

func (m *Manager) Close() error {
	return m.Stop(5 * time.Second)
}

type tailBuffer struct {
	mu    sync.Mutex
	data  []byte
	limit int
}

func newTailBuffer(limit int) *tailBuffer {
	return &tailBuffer{limit: limit}
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, p...)
	if excess := len(b.data) - b.limit; excess > 0 {
		copy(b.data, b.data[excess:])
		b.data = b.data[:len(b.data)-excess]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(append([]byte(nil), b.data...))
}

func (b *tailBuffer) Reset() {
	b.mu.Lock()
	b.data = b.data[:0]
	b.mu.Unlock()
}
