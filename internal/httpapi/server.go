package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/versioning"
)

type Server struct {
	profiles store.Profiles
	manifest versioning.Manifest
	mux      *http.ServeMux
}

func New(profiles store.Profiles, manifest versioning.Manifest) http.Handler {
	s := &Server{profiles: profiles, manifest: manifest, mux: http.NewServeMux()}
	s.routes()
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.health)
	s.mux.HandleFunc("GET /api/versions", s.versions)
	s.mux.HandleFunc("GET /api/versions/{version}", s.version)
	s.mux.HandleFunc("POST /api/profiles", s.createProfile)
	s.mux.HandleFunc("GET /api/profiles/{id}", s.getProfile)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "SUS"})
}

func (s *Server) versions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"schema_version": s.manifest.SchemaVersion,
		"versions": s.manifest.Sorted(),
	})
}

func (s *Server) version(w http.ResponseWriter, r *http.Request) {
	entry, ok := s.manifest.Find(r.PathValue("version"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "version not found"})
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) createProfile(w http.ResponseWriter, r *http.Request) {
	body := http.MaxBytesReader(w, r.Body, 1<<20)
	defer body.Close()
	raw, err := io.ReadAll(body)
	if err != nil || !json.Valid(raw) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body must be valid JSON (max 1 MiB)"})
		return
	}
	var profile struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &profile); err != nil || strings.TrimSpace(profile.ID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "profile id is required"})
		return
	}
	if err := s.profiles.Put(profile.ID, raw); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save profile"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": profile.ID})
}

func (s *Server) getProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	value, ok, err := s.profiles.Get(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read profile"})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "profile not found"})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(value)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
