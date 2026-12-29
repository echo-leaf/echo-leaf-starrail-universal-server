package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/versioning"
)

func playerPutRequest(path, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestPlayerProfileRoundTrip(t *testing.T) {
	h := testHandler(t)
	body := `{"schema_version":2,"id":"p-100","display_name":"Tester","level":15,"characters":[{"id":"unit-1","level":40}],"equipment":[{"id":"gear-1","owner_id":"unit-1","level":5}],"inventory":[{"item_id":"mat-1","quantity":12}]}`
	put := httptest.NewRecorder()
	h.ServeHTTP(put, playerPutRequest("/api/player-profiles/p-100", body))
	if put.Code != http.StatusOK {
		t.Fatalf("put status=%d body=%s", put.Code, put.Body.String())
	}
	get := httptest.NewRecorder()
	h.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/api/player-profiles/p-100", nil))
	if get.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", get.Code, get.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(get.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["id"] != "p-100" || got["schema_version"] != float64(2) {
		t.Fatalf("unexpected profile: %#v", got)
	}
}

func TestPlayerProfileRejectsUnknownFields(t *testing.T) {
	h := testHandler(t)
	body := `{"schema_version":2,"id":"p-100","level":1,"characters":[],"equipment":[],"inventory":[],"future_field":"keep-me"}`
	r := httptest.NewRecorder()
	h.ServeHTTP(r, playerPutRequest("/api/player-profiles/p-100", body))
	if r.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", r.Code, r.Body.String())
	}
}

func TestPlayerProfileRejectsPathIDMismatch(t *testing.T) {
	h := testHandler(t)
	body := `{"schema_version":2,"id":"other","level":1,"characters":[],"equipment":[],"inventory":[]}`
	r := httptest.NewRecorder()
	h.ServeHTTP(r, playerPutRequest("/api/player-profiles/p-100", body))
	if r.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", r.Code, r.Body.String())
	}
}

func TestPlayerProfileRejectsInvalidSchema(t *testing.T) {
	h := testHandler(t)
	body := `{"schema_version":99,"id":"p-100","level":1,"characters":[],"equipment":[],"inventory":[]}`
	r := httptest.NewRecorder()
	h.ServeHTTP(r, playerPutRequest("/api/player-profiles/p-100", body))
	if r.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", r.Code, r.Body.String())
	}
}

func TestPlayerProfileGetMigratesV1(t *testing.T) {
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	legacy := []byte(`{"schema_version":1,"id":"old-save","display_name":"Old","level":8,"characters":[{"id":"hero","level":12}]}`)
	if err := profiles.Put("player:old-save", legacy); err != nil {
		t.Fatal(err)
	}
	manifest := versioning.Manifest{SchemaVersion: 1, Versions: []versioning.Entry{}}
	h := New(profiles, manifest)
	r := httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/player-profiles/old-save", nil))
	if r.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", r.Code, r.Body.String())
	}
	saved, ok, err := profiles.Get("player:old-save")
	if err != nil || !ok {
		t.Fatalf("stored migrated profile: ok=%v err=%v", ok, err)
	}
	var got playerProfileTestView
	if err := json.Unmarshal(saved, &got); err != nil {
		t.Fatal(err)
	}
	if got.SchemaVersion != 2 {
		t.Fatalf("stored schema version=%d", got.SchemaVersion)
	}
}

type playerProfileTestView struct {
	SchemaVersion int `json:"schema_version"`
}

func TestPlayerProfileMigrationCreatesBackup(t *testing.T) {
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	legacy := []byte(`{"schema_version":1,"id":"backup-check","level":3,"characters":[]}`)
	if err := profiles.Put("player:backup-check", legacy); err != nil {
		t.Fatal(err)
	}
	manifest := versioning.Manifest{SchemaVersion: 1, Versions: []versioning.Entry{}}
	h := New(profiles, manifest)
	r := httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/player-profiles/backup-check", nil))
	if r.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", r.Code, r.Body.String())
	}
	backup, ok, err := profiles.Get("player-backup:backup-check:schema-v1")
	if err != nil || !ok {
		t.Fatalf("backup: ok=%v err=%v", ok, err)
	}
	if string(backup) != string(legacy) {
		t.Fatalf("backup bytes changed: %s", backup)
	}
}

func TestPlayerBackupListAndRestore(t *testing.T) {
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	legacy := []byte(`{"schema_version":1,"id":"restore-me","level":4,"characters":[]}`)
	if err := profiles.Put("player:restore-me", legacy); err != nil {
		t.Fatal(err)
	}
	h := New(profiles, versioning.Manifest{SchemaVersion: 1, Versions: []versioning.Entry{}})
	migrated := httptest.NewRecorder()
	h.ServeHTTP(migrated, httptest.NewRequest(http.MethodGet, "/api/player-profiles/restore-me", nil))
	if migrated.Code != http.StatusOK {
		t.Fatalf("migration status=%d body=%s", migrated.Code, migrated.Body.String())
	}
	list := httptest.NewRecorder()
	h.ServeHTTP(list, httptest.NewRequest(http.MethodGet, "/api/player-profiles/restore-me/backups", nil))
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), "schema-v1") {
		t.Fatalf("backup list status=%d body=%s", list.Code, list.Body.String())
	}
	restore := httptest.NewRecorder()
	h.ServeHTTP(restore, httptest.NewRequest(http.MethodPost, "/api/player-profiles/restore-me/restore", nil))
	if restore.Code != http.StatusOK {
		t.Fatalf("restore status=%d body=%s", restore.Code, restore.Body.String())
	}
	current, ok, err := profiles.Get("player:restore-me")
	if err != nil || !ok || string(current) != string(legacy) {
		t.Fatalf("restored bytes mismatch: ok=%v err=%v value=%s", ok, err, current)
	}
}
