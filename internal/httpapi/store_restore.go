package httpapi

import (
	"errors"
	"net/http"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
)

func (s *Server) restoreProfileStore(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeControl(w, r) {
		return
	}
	body, ok := readJSONBody(w, r)
	if !ok {
		return
	}
	var request struct {
		Confirm string `json:"confirm"`
	}
	if err := decodeStrictJSON(body, &request); err != nil || request.Confirm != "RESTORE_LAST_KNOWN_GOOD" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "explicit confirmation required: confirm must equal RESTORE_LAST_KNOWN_GOOD",
		})
		return
	}
	restorer, ok := s.profiles.(interface {
		RestoreLastKnownGood() (store.RestoreResult, error)
	})
	if !ok {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "profile store does not support recovery"})
		return
	}
	result, err := restorer.RestoreLastKnownGood()
	if err != nil {
		if errors.Is(err, store.ErrCommitUncertain) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error": "restore may have been applied, but directory durability is uncertain; inspect the restored data and pre-restore snapshot before retrying",
			})
			return
		}
		writeJSON(w, http.StatusConflict, map[string]string{"error": "profile store restore failed: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"restored":                     true,
		"source":                       "profiles.json.bak",
		"pre_restore_snapshot_created": result.SnapshotCreated,
	})
}
