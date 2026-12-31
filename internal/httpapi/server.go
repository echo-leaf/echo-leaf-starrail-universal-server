package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/engineprofile"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/instance"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/instanceruntime"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/player"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/runtimeinfo"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/supervisor"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/versioning"
)

const maxJSONBodyBytes = 1 << 20

type Server struct {
	profiles        store.Profiles
	manifest        versioning.Manifest
	engine          *supervisor.Manager
	instances       *instance.Repository
	engineProfiles  *engineprofile.Repository
	instanceRuntime *instanceruntime.Manager
	controlToken    string
	mux             *http.ServeMux
}

func New(profiles store.Profiles, manifest versioning.Manifest) http.Handler {
	return NewWithEngine(profiles, manifest, nil, "")
}

func NewWithEngine(profiles store.Profiles, manifest versioning.Manifest, engine *supervisor.Manager, token string) http.Handler {
	return NewWithInstances(profiles, manifest, engine, token, nil)
}

func NewWithInstances(profiles store.Profiles, manifest versioning.Manifest, engine *supervisor.Manager, token string, instances *instance.Repository) http.Handler {
	return NewWithRepositories(profiles, manifest, engine, token, instances, nil)
}

func NewWithRepositories(profiles store.Profiles, manifest versioning.Manifest, engine *supervisor.Manager, token string, instances *instance.Repository, engineProfiles *engineprofile.Repository) http.Handler {
	return NewWithRuntime(profiles, manifest, engine, token, instances, engineProfiles, nil)
}

func NewWithRuntime(profiles store.Profiles, manifest versioning.Manifest, engine *supervisor.Manager, token string, instances *instance.Repository, engineProfiles *engineprofile.Repository, instanceRuntime *instanceruntime.Manager) http.Handler {
	s := &Server{profiles: profiles, manifest: manifest, engine: engine, instances: instances, engineProfiles: engineProfiles, instanceRuntime: instanceRuntime, controlToken: token, mux: http.NewServeMux()}
	s.routes()
	return withRequestLogging(withPanicRecovery(withRequestID(s.mux)))
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.health)
	s.mux.HandleFunc("GET /api/runtime", s.runtime)
	s.mux.HandleFunc("GET /api/versions", s.versions)
	s.mux.HandleFunc("GET /api/versions/{version}", s.version)
	s.mux.HandleFunc("GET /api/engine/status", s.engineStatus)
	s.mux.HandleFunc("POST /api/engine/start", s.engineStart)
	s.mux.HandleFunc("POST /api/engine/stop", s.engineStop)
	s.mux.HandleFunc("POST /api/engine/restart", s.engineRestart)
	s.mux.HandleFunc("GET /api/instances", s.listInstances)
	s.mux.HandleFunc("POST /api/instances", s.createInstance)
	s.mux.HandleFunc("GET /api/instances/{id}", s.getInstance)
	s.mux.HandleFunc("PUT /api/instances/{id}/desired", s.setInstanceDesired)
	s.mux.HandleFunc("POST /api/instances/{id}/start", s.startInstance)
	s.mux.HandleFunc("POST /api/instances/{id}/stop", s.stopInstance)
	s.mux.HandleFunc("GET /api/instances/{id}/runtime", s.instanceRuntimeStatus)
	s.mux.HandleFunc("GET /api/engine-profiles", s.listEngineProfiles)
	s.mux.HandleFunc("POST /api/engine-profiles", s.createEngineProfile)
	s.mux.HandleFunc("GET /api/engine-profiles/{id}", s.getEngineProfile)
	s.mux.HandleFunc("POST /api/profiles", s.createProfile)
	s.mux.HandleFunc("GET /api/profiles/{id}", s.getProfile)
	s.mux.HandleFunc("PUT /api/player-profiles/{id}", s.putPlayerProfile)
	s.mux.HandleFunc("GET /api/player-profiles/{id}", s.getPlayerProfile)
	s.mux.HandleFunc("GET /api/player-profiles/{id}/backups", s.listPlayerBackups)
	s.mux.HandleFunc("POST /api/player-profiles/{id}/restore", s.restorePlayerBackup)
	s.mux.HandleFunc("POST /api/admin/store/restore", s.restoreProfileStore)
}

func (s *Server) runtime(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, runtimeinfo.Detect())
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "SUS"})
}

func (s *Server) versions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"schema_version": s.manifest.SchemaVersion,
		"versions":       s.manifest.Sorted(),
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
	raw, ok := readJSONBody(w, r)
	if !ok {
		return
	}
	var profile struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &profile); err != nil || !validRecordID(profile.ID) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "profile id is required and body must be valid JSON"})
		return
	}
	if err := s.profiles.Put(genericProfileKey(profile.ID), raw); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save profile"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": profile.ID})
}

func (s *Server) getProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	value, ok, err := s.profiles.Get(genericProfileKey(id))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read profile"})
		return
	}
	if !ok && !strings.HasPrefix(id, "player:") && !strings.HasPrefix(id, "player-backup:") {
		value, ok, err = s.profiles.Get(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read legacy profile"})
			return
		}
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "profile not found"})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(value)
}

// putPlayerProfile validates and stores a typed generic player profile.
func (s *Server) putPlayerProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validRecordID(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "profile id is required"})
		return
	}
	raw, ok := readJSONBody(w, r)
	if !ok {
		return
	}
	var profile player.Profile
	if err := decodeStrictJSON(raw, &profile); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body must be a valid player profile JSON"})
		return
	}
	if profile.ID != id {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path id must match profile id"})
		return
	}
	if err := profile.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	encoded, err := json.Marshal(profile)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not encode profile"})
		return
	}
	if err := s.profiles.Put("player:"+id, encoded); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save player profile"})
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

// getPlayerProfile validates records on read and upgrades supported v1 records.
func (s *Server) getPlayerProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	raw, ok, err := s.profiles.Get("player:" + id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read player profile"})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "player profile not found"})
		return
	}
	profile, err := player.Migrate(raw)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "profile cannot be safely migrated: " + err.Error()})
		return
	}
	encoded, err := json.Marshal(profile)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not encode migrated profile"})
		return
	}
	if string(encoded) != string(raw) {
		backupKey := "player-backup:" + id + ":schema-v1"
		if _, exists, err := s.profiles.Get(backupKey); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not check migration backup"})
			return
		} else if !exists {
			if err := s.profiles.Put(backupKey, raw); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not back up legacy profile; migration was not applied"})
				return
			}
		}
		if err := s.profiles.Put("player:"+id, encoded); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "profile backup saved but migrated profile could not be persisted"})
			return
		}
	}
	writeJSON(w, http.StatusOK, profile)
}

func (s *Server) listPlayerBackups(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	prefix := "player-backup:" + id + ":"
	keys, err := s.profiles.List(prefix)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not list player backups"})
		return
	}
	backups := make([]map[string]string, 0, len(keys))
	for _, key := range keys {
		backups = append(backups, map[string]string{
			"key":    key,
			"schema": strings.TrimPrefix(key, prefix),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "backups": backups})
}

func (s *Server) restorePlayerBackup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	key := "player-backup:" + id + ":schema-v1"
	raw, ok, err := s.profiles.Get(key)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read player backup"})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "v1 backup not found"})
		return
	}
	profile, err := player.Migrate(raw)
	if err != nil || profile.ID != id {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "backup failed validation; active profile was not changed"})
		return
	}
	if err := s.profiles.Put("player:"+id, raw); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not restore backup"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "restored": true, "source": "schema-v1"})
}

func readJSONBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Content-Type must be application/json"})
		return nil, false
	}
	body := http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	defer body.Close()
	raw, err := io.ReadAll(body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body exceeds 1 MiB"})
			return nil, false
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "could not read request body"})
		return nil, false
	}
	if !json.Valid(raw) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body must contain exactly one valid JSON value"})
		return nil, false
	}
	return raw, true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func genericProfileKey(id string) string { return "profile:" + id }

func validRecordID(id string) bool {
	if id == "" || len(id) > 128 || strings.TrimSpace(id) != id {
		return false
	}
	for _, r := range id {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func decodeStrictJSON(raw []byte, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return err
	}
	return nil
}
