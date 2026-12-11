package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGodotAssetHandlerLiveEndpoints(t *testing.T) {
	tmp := t.TempDir()
	aDir := filepath.Join(tmp, "godot", "a")
	appDir := filepath.Join(tmp, "godot", "app", "lc")
	if err := os.MkdirAll(filepath.Join(aDir, "e", "bullet"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(aDir, "l"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(aDir, "index.json"), []byte(`{"maps":{},"externals":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(aDir, "e", "index.json"), []byte(`{"skills":{"1":{"s":1}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(aDir, "e", "bullet", "shot.webp"), []byte("RIFFfakewebp"), 0o644); err != nil {
		t.Fatal(err)
	}
	pckData := []byte("GDPCtestpayload123456")
	if err := os.WriteFile(filepath.Join(appDir, "version.txt"), []byte("G6b835\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "index.e.pck"), pckData, 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("BB_CDN_MIRRORS", "https://cdn1.example.com/, https://cdn2.example.com")
	t.Setenv("BB_HALL_THEME", "noel")

	h := NewGodotAssetHandler(tmp)

	// 1. /hall-theme.xml
	rec := httptest.NewRecorder()
	h.HandleHallTheme(rec, httptest.NewRequest(http.MethodGet, "/hall-theme.xml", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `theme="noel"`) {
		t.Fatalf("unexpected hall-theme response: %d %q", rec.Code, rec.Body.String())
	}

	// 2. /godot/pack_ver.json
	rec = httptest.NewRecorder()
	h.HandleGodot(rec, httptest.NewRequest(http.MethodGet, "/godot/pack_ver.json", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected pack_ver headers/status: %d cc=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	var pv packVerDoc
	if err := json.Unmarshal(rec.Body.Bytes(), &pv); err != nil {
		t.Fatalf("invalid pack_ver json: %v", err)
	}
	if pv.V != 1 || len(pv.Buckets["e/bullet"]) != 16 || len(pv.Buckets["e"]) != 16 || len(pv.Buckets[""]) != 16 {
		t.Fatalf("unexpected bucket stamps: %+v", pv.Buckets)
	}

	// 3. Versioned /godot/av/<currentStamp>/e/bullet/shot.webp -> immutable
	bulletStamp := pv.Buckets["e/bullet"]
	rec = httptest.NewRecorder()
	h.HandleGodot(rec, httptest.NewRequest(http.MethodGet, "/godot/av/"+bulletStamp+"/e/bullet/shot.webp", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("expected 200 immutable for matching stamp, got %d cc=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}

	// 4. Stale stamp -> serves fallback file with no-store so stale URL is never cached
	rec = httptest.NewRecorder()
	h.HandleGodot(rec, httptest.NewRequest(http.MethodGet, "/godot/av/deadbeef12345678/e/bullet/shot.webp", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected 200 no-store for stale stamp, got %d cc=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}

	// 5. Updating e/index.json and RefreshBuckets changes "e" stamp while keeping "e/bullet" identical
	if err := os.WriteFile(filepath.Join(aDir, "e", "index.json"), []byte(`{"skills":{"1":{"s":2}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	h.RefreshBuckets()
	if h.BucketStamp("e") == pv.Buckets["e"] {
		t.Fatalf("expected 'e' bucket stamp to change after modifying e/index.json")
	}
	if h.BucketStamp("e/bullet") != bulletStamp {
		t.Fatalf("expected 'e/bullet' bucket stamp to remain unchanged")
	}

	// 6. /godot/pcdl.json & /godot/ik3
	rec = httptest.NewRecorder()
	h.HandleGodot(rec, httptest.NewRequest(http.MethodGet, "/godot/pcdl.json", nil))
	var pcdl map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &pcdl); err != nil || !pcdl["on"].(bool) {
		t.Fatalf("expected pcdl enabled from BB_CDN_MIRRORS, got %q err=%v", rec.Body.String(), err)
	}
	rec = httptest.NewRecorder()
	h.HandleGodot(rec, httptest.NewRequest(http.MethodGet, "/godot/ik3", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"off":true`) {
		t.Fatalf("expected ik3 off response, got %d %q", rec.Code, rec.Body.String())
	}

	// 7. /godot/app/lc/version.txt & dynamic index.e.pck.sha256
	rec = httptest.NewRecorder()
	h.HandleGodot(rec, httptest.NewRequest(http.MethodGet, "/godot/app/lc/version.txt", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "G6b835" {
		t.Fatalf("expected G6b835 version.txt, got %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.HandleGodot(rec, httptest.NewRequest(http.MethodGet, "/godot/app/lc/index.e.pck.sha256", nil))
	rawSum := sha256.Sum256(pckData)
	wantSumLine := "G6b835 21 " + hex.EncodeToString(rawSum[:])
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != wantSumLine {
		t.Fatalf("expected %q, got %d %q", wantSumLine, rec.Code, rec.Body.String())
	}

	// 8. Directory listing and traversal must be rejected
	for _, bad := range []string{"/godot/a/", "/godot/a/../app/lc/version.txt", "/godot/av/badstamp/../../secret"} {
		rec = httptest.NewRecorder()
		h.HandleGodot(rec, httptest.NewRequest(http.MethodGet, bad, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for %q, got %d", bad, rec.Code)
		}
	}
}
