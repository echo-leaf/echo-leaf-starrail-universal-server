package httpapi

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/supervisor"
)

func (s *Server) authorizeControl(w http.ResponseWriter, r *http.Request) bool {
	if s.controlToken == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "control API is disabled: SUS_CONTROL_TOKEN is not configured"})
		return false
	}
	const prefix = "Bearer "
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, prefix) || subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(header, prefix)), []byte(s.controlToken)) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "valid bearer token required"})
		return false
	}
	return true
}

func (s *Server) requireControl(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.authorizeControl(w, r) {
			return
		}
		next(w, r)
	}
}

func (s *Server) engineStatus(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) {
		return
	}
	if s.engine == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "no engine executable is configured"})
		return
	}
	writeJSON(w, http.StatusOK, s.engine.Snapshot())
}

func (s *Server) engineStart(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) {
		return
	}
	if s.engine == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "no engine executable is configured"})
		return
	}
	if err := s.engine.Start(); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, supervisor.ErrAlreadyRunning) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, s.engine.Snapshot())
}

func (s *Server) engineStop(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) {
		return
	}
	if s.engine == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "no engine executable is configured"})
		return
	}
	if err := s.engine.Stop(5 * time.Second); err != nil {
		writeJSON(w, http.StatusGatewayTimeout, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.engine.Snapshot())
}

func (s *Server) engineRestart(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) {
		return
	}
	if s.engine == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "no engine executable is configured"})
		return
	}
	if err := s.engine.Stop(5 * time.Second); err != nil {
		writeJSON(w, http.StatusGatewayTimeout, map[string]string{"error": "could not stop engine for restart: " + err.Error()})
		return
	}
	if err := s.engine.Start(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "engine stopped but restart failed: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, s.engine.Snapshot())
}
