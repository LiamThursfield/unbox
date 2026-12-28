package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	_ "github.com/mutecomm/go-sqlcipher/v4"
)

// testRekordboxKey is an ARBITRARY 64-hex-character passphrase invented for
// these tests. It is deliberately NOT the real rekordbox key, which is never
// committed to this repository — the actual key must be supplied by the user at
// runtime (config.json / RB_KEY). 64 hex chars is used so the test would catch
// a regression that wrongly treats such a value as a raw x'...' key.
const testRekordboxKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// makeEncryptedDB writes a SQLCipher database shaped like rekordbox's master.db,
// encrypted with key applied as a PASSPHRASE. It builds the connection string
// independently of rekordboxDSN so the writer acts as an oracle: if the
// production DSN ever changed how it applies the key (e.g. reintroduced x'...'
// raw-key wrapping), reads through rekordboxDSN would no longer match and the
// round-trip tests would fail.
func makeEncryptedDB(t *testing.T, key string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "master.db")

	params := url.Values{}
	params.Set("_pragma_key", key) // passphrase form, as rekordbox uses
	params.Set("_pragma_cipher_compatibility", "4")
	dsn := fmt.Sprintf("%s?%s", path, params.Encode())

	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		t.Fatalf("open for write: %v", err)
	}
	defer db.Close()

	stmts := []string{
		`CREATE TABLE djmdSongHistory(ID TEXT, ContentID TEXT, created_at TEXT)`,
		`CREATE TABLE djmdContent(ID TEXT, Title TEXT, Subtitle TEXT, ArtistID TEXT, LabelID TEXT, ImagePath TEXT, BPM INTEGER, KeyID TEXT)`,
		`CREATE TABLE djmdKey(ID TEXT, ScaleName TEXT)`,
		`INSERT INTO djmdKey VALUES('k1','8A')`,
		`CREATE TABLE djmdArtist(ID TEXT, Name TEXT)`,
		`CREATE TABLE djmdLabel(ID TEXT, Name TEXT)`,
		`INSERT INTO djmdArtist VALUES('a1','Bicep')`,
		`INSERT INTO djmdLabel VALUES('l1','Ninja Tune')`,
		`INSERT INTO djmdContent VALUES('c1','Glue','Club Mix','a1','l1','',12950,'k1')`,
		`INSERT INTO djmdSongHistory VALUES('h1','c1','2026-09-17 12:00:00')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("seed (%s): %v", s, err)
		}
	}
	return path
}

func TestRekordboxDSNDecryptsWithCorrectKey(t *testing.T) {
	path := makeEncryptedDB(t, testRekordboxKey)

	db, err := sql.Open("sqlite3", rekordboxDSN(path, testRekordboxKey))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		t.Fatalf("ping with correct key should succeed: %v", err)
	}

	// Exercise the exact query pollRekordbox runs.
	var createdAt, id, track, mix, label, artist, artwork, key string
	var bpm float64
	err = db.QueryRow(rekordboxHistoryQuery).Scan(&createdAt, &id, &track, &mix, &label, &artist, &artwork, &bpm, &key)
	if err != nil {
		t.Fatalf("history query: %v", err)
	}

	if artist != "Bicep" || track != "Glue" || label != "Ninja Tune" {
		t.Errorf("got %q / %q / %q, want Bicep / Glue / Ninja Tune", artist, track, label)
	}
	if id != "c1" || bpm != 129.5 || key != "8A" {
		t.Errorf("got id %q, bpm %v, key %q, want c1, 129.5, 8A", id, bpm, key)
	}
}

// A track streamed on the night can be played before rekordbox has analysed it.
func TestRekordboxHistoryQueryWithoutAnalysis(t *testing.T) {
	path := makeEncryptedDB(t, testRekordboxKey)

	params := url.Values{}
	params.Set("_pragma_key", testRekordboxKey)
	params.Set("_pragma_cipher_compatibility", "4")
	db, err := sql.Open("sqlite3", fmt.Sprintf("%s?%s", path, params.Encode()))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	if _, err := db.Exec(`UPDATE djmdContent SET BPM = NULL, KeyID = NULL`); err != nil {
		t.Fatalf("clear analysis: %v", err)
	}

	var createdAt, id, track, mix, label, artist, artwork, key string
	var bpm float64
	err = db.QueryRow(rekordboxHistoryQuery).Scan(&createdAt, &id, &track, &mix, &label, &artist, &artwork, &bpm, &key)
	if err != nil {
		t.Fatalf("history query: %v", err)
	}
	if id != "c1" || bpm != 0 || key != "" {
		t.Errorf("got id %q, bpm %v, key %q, want c1, 0 and no key", id, bpm, key)
	}
}

// lxstBodyTemplate is the template used for LXST.admin's now-playing endpoint.
const lxstBodyTemplate = `{"source_track_id":{{json .ID}},"artist":{{json .Artist}},"title":{{json .Track}},"key":{{json .Key}}{{if .BPM}},"bpm":{{.BPM}}{{end}}}`

func TestLxstBodyTemplate(t *testing.T) {
	tmpl := template.Must(template.New("lxst").Funcs(templateFuncs).Parse(lxstBodyTemplate))
	target := &webhookTarget{cfg: WebhookConfig{}.normalized(), tmpl: tmpl}

	for want, track := range map[string]TrackDetails{
		`{"source_track_id":"42","artist":"BICEP","title":"GLUE \"LIVE\"","key":"8A","bpm":129.5}`: {ID: "42", Artist: "BICEP", Track: `GLUE "LIVE"`, BPM: 129.5, Key: "8A"},
		`{"source_track_id":"42","artist":"BICEP","title":"GLUE","key":""}`:                        {ID: "42", Artist: "BICEP", Track: "GLUE"},
	} {
		body, _, err := target.buildBody(track)
		if err != nil {
			t.Fatalf("buildBody: %v", err)
		}
		if string(body) != want {
			t.Errorf("got %s, want %s", body, want)
		}
		if !json.Valid(body) {
			t.Errorf("invalid JSON: %s", body)
		}
	}
}

func TestRekordboxDSNFailsWithWrongKey(t *testing.T) {
	path := makeEncryptedDB(t, testRekordboxKey)
	wrong := "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"

	db, err := sql.Open("sqlite3", rekordboxDSN(path, wrong))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err == nil {
		t.Fatal("ping with wrong key must fail, but it succeeded")
	}
}

func TestRekordboxDSNUsesPassphraseForm(t *testing.T) {
	dsn := rekordboxDSN("/tmp/master.db", testRekordboxKey)

	// The key must be a passphrase (rekordbox's KDF form), NOT a raw x'...'
	// key — the latter skips derivation and fails to decrypt.
	if !strings.Contains(dsn, "_pragma_key="+testRekordboxKey) {
		t.Errorf("key should be passed verbatim as a passphrase, got %q", dsn)
	}
	if strings.Contains(dsn, "_pragma_key=x") {
		t.Errorf("key must not be wrapped as a raw x'...' key: %q", dsn)
	}
	if !strings.Contains(dsn, "_pragma_cipher_compatibility=4") {
		t.Errorf("DSN missing cipher compatibility: %q", dsn)
	}
	if !strings.Contains(dsn, "mode=ro") {
		t.Errorf("DSN should open read-only: %q", dsn)
	}
}

func TestResolveRekordboxKeyPriority(t *testing.T) {
	t.Setenv("RB_KEY", "envkey")

	if k, src := resolveRekordboxKey(Config{RekordboxDbKey: "cfgkey"}); k != "cfgkey" || src != "config.json" {
		t.Errorf("config.json should win: got %q from %q", k, src)
	}

	if k, src := resolveRekordboxKey(Config{}); k != "envkey" || src != "RB_KEY env" {
		t.Errorf("env should be used when config empty: got %q from %q", k, src)
	}

	// No key anywhere: unbox must not invent one.
	t.Setenv("RB_KEY", "")
	if k, src := resolveRekordboxKey(Config{}); k != embeddedRBKey || k != "" {
		t.Errorf("with nothing configured the key must be empty, got %q from %q", k, src)
	}
}
