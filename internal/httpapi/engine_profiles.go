package httpapi

import (
	"errors"
	"net/http"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/engineprofile"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
)

func (s *Server) engineProfileRepositoryAvailable(w http.ResponseWriter) bool {
	if s.engineProfiles == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "engine profile repository is not configured"})
		return false
	}
	return true
}

func (s *Server) listEngineProfiles(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) || !s.engineProfileRepositoryAvailable(w) {
		return
	}
	profiles, err := s.engineProfiles.List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not list engine profiles"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"engine_profiles": profiles})
}

func (s *Server) getEngineProfile(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) || !s.engineProfileRepositoryAvailable(w) {
		return
	}
	profile, err := s.engineProfiles.Get(r.PathValue("id"))
	if err != nil {
		writeEngineProfileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func (s *Server) createEngineProfile(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) || !s.engineProfileRepositoryAvailable(w) {
		return
	}
	raw, ok := readJSONBody(w, r)
	if !ok {
		return
	}
	var profile engineprofile.Profile
	if err := decodeStrictJSON(raw, &profile); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body must be a valid engine profile with no unknown fields"})
		return
	}
	created, err := s.engineProfiles.Create(profile)
	if err != nil {
		writeEngineProfileError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func writeEngineProfileError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrCommitUncertain):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "commit durability is uncertain; query this engine profile by ID before retrying"})
	case errors.Is(err, engineprofile.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "engine profile not found"})
	case errors.Is(err, engineprofile.ErrAlreadyExists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "engine profile already exists"})
	case errors.Is(err, engineprofile.ErrInvalidRecord):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "engine profile operation failed"})
	}
}
