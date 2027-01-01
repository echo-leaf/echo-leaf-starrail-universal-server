package httpapi

import (
	"errors"
	"net/http"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/engineprofile"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/instance"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/instanceruntime"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
)

func (s *Server) instanceRepositoryAvailable(w http.ResponseWriter) bool {
	if s.instances == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "instance repository is not configured"})
		return false
	}
	return true
}

func (s *Server) listInstances(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) {
		return
	}
	if !s.instanceRepositoryAvailable(w) {
		return
	}
	records, err := s.instances.List()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not list instances"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"instances": records})
}

func (s *Server) getInstance(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) {
		return
	}
	if !s.instanceRepositoryAvailable(w) {
		return
	}
	record, err := s.instances.Get(r.PathValue("id"))
	if err != nil {
		writeInstanceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func (s *Server) createInstance(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) {
		return
	}
	if !s.instanceRepositoryAvailable(w) {
		return
	}
	raw, ok := readJSONBody(w, r)
	if !ok {
		return
	}
	var request struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		ProfileID string `json:"profile_id"`
	}
	if err := decodeStrictJSON(raw, &request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body must contain only id, name, and profile_id"})
		return
	}
	if s.engineProfiles != nil {
		if _, err := s.engineProfiles.Get(request.ProfileID); err != nil {
			if errors.Is(err, engineprofile.ErrNotFound) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "profile_id must reference an existing engine profile"})
			} else {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not validate engine profile"})
			}
			return
		}
	}
	record, err := s.instances.Create(request.ID, request.Name, request.ProfileID)
	if err != nil {
		writeInstanceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, record)
}

func (s *Server) setInstanceDesired(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) {
		return
	}
	if !s.instanceRepositoryAvailable(w) {
		return
	}
	raw, ok := readJSONBody(w, r)
	if !ok {
		return
	}
	var request struct {
		Desired instance.DesiredState `json:"desired_state"`
	}
	if err := decodeStrictJSON(raw, &request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body must contain only desired_state"})
		return
	}
	record, err := s.instances.SetDesired(r.PathValue("id"), request.Desired)
	if err != nil {
		writeInstanceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func writeInstanceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrCommitUncertain):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "commit durability is uncertain; query this instance by ID before retrying"})
	case errors.Is(err, instance.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "instance not found"})
	case errors.Is(err, instance.ErrAlreadyExists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "instance already exists"})
	case errors.Is(err, instance.ErrInvalidID),
		errors.Is(err, instance.ErrInvalidArgument),
		errors.Is(err, instance.ErrInvalidState):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "instance operation failed"})
	}
}

func (s *Server) instanceRuntimeAvailable(w http.ResponseWriter) bool {
	if s.instanceRuntime == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "per-instance runtime is not configured; set SUS_ENGINE_ROOT"})
		return false
	}
	return true
}

func (s *Server) startInstance(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) || !s.instanceRepositoryAvailable(w) || !s.instanceRuntimeAvailable(w) {
		return
	}
	id := r.PathValue("id")
	if err := s.instanceRuntime.Start(id); err != nil {
		writeInstanceRuntimeError(w, err)
		return
	}
	record, err := s.instances.Get(id)
	if err != nil {
		writeInstanceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"instance": record, "started": true})
}

func (s *Server) stopInstance(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) || !s.instanceRepositoryAvailable(w) || !s.instanceRuntimeAvailable(w) {
		return
	}
	id := r.PathValue("id")
	if err := s.instanceRuntime.Stop(id); err != nil {
		writeInstanceRuntimeError(w, err)
		return
	}
	record, err := s.instances.Get(id)
	if err != nil {
		writeInstanceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"instance": record, "stopped": true})
}

func (s *Server) instanceRuntimeStatus(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) || !s.instanceRepositoryAvailable(w) || !s.instanceRuntimeAvailable(w) {
		return
	}
	id := r.PathValue("id")
	snapshot, err := s.instanceRuntime.Snapshot(id)
	if err != nil {
		writeInstanceRuntimeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func writeInstanceRuntimeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrCommitUncertain):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "runtime state commit durability is uncertain; query this instance by ID before retrying"})
	case errors.Is(err, instance.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "instance not found"})
	case errors.Is(err, instanceruntime.ErrAlreadyManaged):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "instance process is already managed"})
	case errors.Is(err, instanceruntime.ErrNotManaged):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "instance has no process managed by this SUS process"})
	case errors.Is(err, instanceruntime.ErrUnsafePath):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "engine executable or working directory is missing or escapes its installation root"})
	case errors.Is(err, instanceruntime.ErrUnsupportedRuntime):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "engine profile does not support this device runtime"})
	default:
		// Runtime start failures often originate from operator-controlled engine
		// installation details (missing binary, execute permission, failed
		// readiness probe). Keep the server-error status for unexpected failures,
		// but return the underlying detail to authenticated callers so they can
		// diagnose the cause without scraping server logs.
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":  "instance runtime operation failed",
			"detail": err.Error(),
		})
	}
}
