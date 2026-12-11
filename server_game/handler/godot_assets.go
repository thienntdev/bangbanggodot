package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// GodotAssetHandler serves live versioned Godot client assets, CDN mirror config,
// live manifest patches, hall theme config, and native/web PCK auto-update endpoints.
type GodotAssetHandler struct {
	staticDir string
	godotDir  string
	aDir      string
	avDir     string
	lvDir     string
	appDir    string

	contentHash bool
	hallTheme   string
	clientBuild string

	mu          sync.RWMutex
	buckets     map[string]string
	packVerJSON []byte

	sumCache sync.Map // filepath -> cachedPckSum
}

type cachedPckSum struct {
	size    int64
	modUnix int64
	sha256  string
}

type packVerDoc struct {
	Buckets map[string]string `json:"buckets"`
	V       int               `json:"v"`
}

// NewGodotAssetHandler initializes the asset handler rooted at staticDir (containing godot/).
func NewGodotAssetHandler(staticDir string) *GodotAssetHandler {
	absStatic, err := filepath.Abs(staticDir)
	if err != nil {
		absStatic = staticDir
	}
	godotDir := filepath.Join(absStatic, "godot")
	theme := sanitizeTag(os.Getenv("BB_HALL_THEME"), "native")
	if theme == "" {
		theme = "native"
	}
	h := &GodotAssetHandler{
		staticDir:   absStatic,
		godotDir:    godotDir,
		aDir:        filepath.Join(godotDir, "a"),
		avDir:       filepath.Join(godotDir, "av"),
		lvDir:       filepath.Join(godotDir, "lv"),
		appDir:      filepath.Join(godotDir, "app", "lc"),
		contentHash: os.Getenv("BB_ASSET_CONTENT_HASH") == "1",
		hallTheme:   theme,
		clientBuild: resolveInitialClientBuild(godotDir),
		buckets:     make(map[string]string),
	}
	h.RefreshBuckets()
	return h
}

func resolveInitialClientBuild(godotDir string) string {
	if v := sanitizeTag(os.Getenv("BB_CLIENT_BUILD"), ""); v != "" {
		return v
	}
	candidates := []string{
		filepath.Join(godotDir, "app", "lc", "version.txt"),
		filepath.Join(godotDir, "..", "..", "..", "client_godot", "assets", "apk_build.txt"),
	}
	for _, p := range candidates {
		if raw, err := os.ReadFile(p); err == nil {
			if tag := sanitizeTag(string(raw), ""); tag != "" {
				return tag
			}
		}
	}
	return "dev"
}

func sanitizeTag(raw, fallback string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 32 {
		return fallback
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-'
		if !ok {
			return fallback
		}
	}
	return s
}

// BucketOf computes the asset bucket key matching client_godot/battle/asset_pack.gd:bucket_of.
func BucketOf(relPath string) string {
	clean := strings.TrimPrefix(path.Clean("/"+relPath), "/")
	parts := strings.Split(clean, "/")
	if len(parts) >= 3 {
		return parts[0] + "/" + parts[1]
	}
	if len(parts) == 2 {
		return parts[0]
	}
	return ""
}

// CleanRelPath validates and normalizes a relative URL path without leading slash or traversal.
func CleanRelPath(raw string) (string, bool) {
	if raw == "" || strings.ContainsRune(raw, 0) || strings.ContainsRune(raw, '\\') {
		return "", false
	}
	if strings.HasPrefix(raw, "/") {
		raw = strings.TrimLeft(raw, "/")
	}
	if raw == "" {
		return "", false
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", false
		}
	}
	return path.Clean(raw), true
}

// RefreshBuckets recomputes per-bucket version stamps from godot/a and rebuilds pack_ver.json.
func (h *GodotAssetHandler) RefreshBuckets() {
	info, err := os.Stat(h.aDir)
	if err != nil || !info.IsDir() {
		doc := packVerDoc{Buckets: map[string]string{}, V: 1}
		raw, _ := json.Marshal(doc)
		h.mu.Lock()
		h.buckets = doc.Buckets
		h.packVerJSON = raw
		h.mu.Unlock()
		return
	}

	type fileEntry struct {
		rel     string
		size    int64
		modUnix int64
		absPath string
	}
	grouped := make(map[string][]fileEntry)
	_ = filepath.WalkDir(h.aDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d == nil || d.IsDir() {
			return nil
		}
		relFS, err := filepath.Rel(h.aDir, p)
		if err != nil {
			return nil
		}
		rel := filepath.ToSlash(relFS)
		fi, err := d.Info()
		if err != nil || !fi.Mode().IsRegular() {
			return nil
		}
		b := BucketOf(rel)
		grouped[b] = append(grouped[b], fileEntry{
			rel:     rel,
			size:    fi.Size(),
			modUnix: fi.ModTime().UnixNano(),
			absPath: p,
		})
		return nil
	})

	buckets := make(map[string]string, len(grouped))
	for bucket, entries := range grouped {
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].rel < entries[j].rel
		})
		sum := sha256.New()
		for _, e := range entries {
			_, _ = io.WriteString(sum, e.rel)
			_, _ = io.WriteString(sum, ":")
			_, _ = io.WriteString(sum, strconv.FormatInt(e.size, 10))
			if h.contentHash || strings.HasSuffix(e.rel, ".json") {
				fhash := fileSHA256Hex(e.absPath)
				_, _ = io.WriteString(sum, ":")
				_, _ = io.WriteString(sum, fhash)
			} else {
				_, _ = io.WriteString(sum, ":")
				_, _ = io.WriteString(sum, strconv.FormatInt(e.modUnix, 10))
			}
			_, _ = io.WriteString(sum, "\n")
		}
		digest := hex.EncodeToString(sum.Sum(nil))
		buckets[bucket] = digest[:16]
	}

	doc := packVerDoc{Buckets: buckets, V: 1}
	raw, _ := json.Marshal(doc)
	h.mu.Lock()
	h.buckets = buckets
	h.packVerJSON = raw
	h.mu.Unlock()
	log.Printf("[assets] indexed %d buckets from %s", len(buckets), h.aDir)
}

func fileSHA256Hex(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return ""
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// BucketStamp returns the current 16-hex stamp for a bucket.
func (h *GodotAssetHandler) BucketStamp(bucket string) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.buckets[bucket]
}

// HandleHallTheme serves /hall-theme.xml cleanly without 404 errors.
func (h *GodotAssetHandler) HandleHallTheme(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	diskPath := filepath.Join(h.staticDir, "hall-theme.xml")
	if fi, err := os.Stat(diskPath); err == nil && fi.Mode().IsRegular() {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		http.ServeFile(w, r, diskPath)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = io.WriteString(w, fmt.Sprintf(`<hall theme="%s"/>`, h.hallTheme))
}

// HandleGodot serves all /godot/* routes cleanly with live caching headers.
func (h *GodotAssetHandler) HandleGodot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, "/godot/")
	switch rel {
	case "pack_ver.json":
		h.servePackVer(w)
		return
	case "pcdl.json":
		h.servePcdl(w, r)
		return
	case "ik3":
		h.serveIK3(w, r)
		return
	case "version.txt":
		h.serveVersionTxt(w, r)
		return
	}

	if strings.HasPrefix(rel, "app/lc/") {
		h.serveAppUpdate(w, r, strings.TrimPrefix(rel, "app/lc/"))
		return
	}
	if strings.HasPrefix(rel, "lv/") {
		h.serveLivePatch(w, r, strings.TrimPrefix(rel, "lv/"))
		return
	}
	if strings.HasPrefix(rel, "av/") {
		h.serveVersionedAsset(w, r, strings.TrimPrefix(rel, "av/"))
		return
	}
	if strings.HasPrefix(rel, "a/") {
		assetRel, ok := CleanRelPath(strings.TrimPrefix(rel, "a/"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		cacheCtl := "public, max-age=300"
		if strings.HasSuffix(assetRel, ".json") {
			cacheCtl = "no-cache, must-revalidate"
		}
		h.serveRegularFile(w, r, filepath.Join(h.aDir, filepath.FromSlash(assetRel)), cacheCtl)
		return
	}

	clean, ok := CleanRelPath(rel)
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.serveRegularFile(w, r, filepath.Join(h.godotDir, filepath.FromSlash(clean)), "no-cache, must-revalidate")
}

func (h *GodotAssetHandler) servePackVer(w http.ResponseWriter) {
	h.mu.RLock()
	raw := h.packVerJSON
	h.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(raw)
}

func (h *GodotAssetHandler) servePcdl(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	diskPath := filepath.Join(h.godotDir, "pcdl.json")
	if fi, err := os.Stat(diskPath); err == nil && fi.Mode().IsRegular() {
		http.ServeFile(w, r, diskPath)
		return
	}
	mirrors := make([]string, 0)
	if env := strings.TrimSpace(os.Getenv("BB_CDN_MIRRORS")); env != "" {
		for _, part := range strings.Split(env, ",") {
			m := strings.TrimRight(strings.TrimSpace(part), "/")
			if m != "" {
				mirrors = append(mirrors, m)
			}
		}
	}
	on := len(mirrors) > 0
	av := os.Getenv("BB_CDN_AV") != "0"
	a := os.Getenv("BB_CDN_A") == "1"
	doc := map[string]any{
		"v":       1,
		"on":      on,
		"av":      av,
		"a":       a,
		"mirrors": mirrors,
	}
	_ = json.NewEncoder(w).Encode(doc)
}

func (h *GodotAssetHandler) serveIK3(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if env := strings.TrimSpace(os.Getenv("BB_ASSET_K3_JSON")); env != "" {
		_, _ = io.WriteString(w, env)
		return
	}
	diskPath := filepath.Join(h.godotDir, "ik3.json")
	if fi, err := os.Stat(diskPath); err == nil && fi.Mode().IsRegular() {
		http.ServeFile(w, r, diskPath)
		return
	}
	_, _ = io.WriteString(w, `{"v":1,"off":true}`)
}

func (h *GodotAssetHandler) currentBuildTag() string {
	vPath := filepath.Join(h.appDir, "version.txt")
	if raw, err := os.ReadFile(vPath); err == nil {
		if tag := sanitizeTag(string(raw), ""); tag != "" {
			return tag
		}
	}
	return h.clientBuild
}

func (h *GodotAssetHandler) serveVersionTxt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, h.currentBuildTag())
}

func (h *GodotAssetHandler) serveAppUpdate(w http.ResponseWriter, r *http.Request, rel string) {
	clean, ok := CleanRelPath(rel)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if clean == "version.txt" {
		h.serveVersionTxt(w, r)
		return
	}
	diskPath := filepath.Join(h.appDir, filepath.FromSlash(clean))
	if strings.HasSuffix(clean, ".sha256") {
		if fi, err := os.Stat(diskPath); err == nil && fi.Mode().IsRegular() {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, diskPath)
			return
		}
		pckRel := strings.TrimSuffix(clean, ".sha256")
		if pckRel != "index.pck" && pckRel != "index.e.pck" {
			http.NotFound(w, r)
			return
		}
		pckPath := filepath.Join(h.appDir, pckRel)
		size, sumHex, ok := h.pckSum(pckPath)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, fmt.Sprintf("%s %d %s\n", h.currentBuildTag(), size, sumHex))
		return
	}

	cacheCtl := "no-cache, must-revalidate"
	if r.URL.Query().Get("v") != "" && strings.HasSuffix(clean, ".pck") {
		cacheCtl = "public, max-age=31536000, immutable"
	}
	h.serveRegularFile(w, r, diskPath, cacheCtl)
}

func (h *GodotAssetHandler) pckSum(pckPath string) (int64, string, bool) {
	fi, err := os.Stat(pckPath)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() <= 0 {
		return 0, "", false
	}
	modUnix := fi.ModTime().UnixNano()
	if cached, ok := h.sumCache.Load(pckPath); ok {
		if cs, ok := cached.(cachedPckSum); ok && cs.size == fi.Size() && cs.modUnix == modUnix && cs.sha256 != "" {
			return cs.size, cs.sha256, true
		}
	}
	sumHex := fileSHA256Hex(pckPath)
	if len(sumHex) != 64 {
		return 0, "", false
	}
	h.sumCache.Store(pckPath, cachedPckSum{size: fi.Size(), modUnix: modUnix, sha256: sumHex})
	return fi.Size(), sumHex, true
}

func (h *GodotAssetHandler) serveLivePatch(w http.ResponseWriter, r *http.Request, rel string) {
	clean, ok := CleanRelPath(rel)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if clean == "live.json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		diskPath := filepath.Join(h.lvDir, "live.json")
		if fi, err := os.Stat(diskPath); err == nil && fi.Mode().IsRegular() {
			http.ServeFile(w, r, diskPath)
			return
		}
		_, _ = io.WriteString(w, `{"v":1,"rev":"000000000000","files":[]}`)
		return
	}

	diskPath := filepath.Join(h.lvDir, filepath.FromSlash(clean))
	if fi, err := os.Stat(diskPath); err == nil && fi.Mode().IsRegular() {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFile(w, r, diskPath)
		return
	}
	// Strip <rev>/ prefix and fall back to godot/a/<subpath> with no-store
	if idx := strings.IndexByte(clean, '/'); idx > 0 {
		sub := clean[idx+1:]
		if subClean, subOK := CleanRelPath(sub); subOK {
			h.serveRegularFile(w, r, filepath.Join(h.aDir, filepath.FromSlash(subClean)), "no-store")
			return
		}
	}
	http.NotFound(w, r)
}

func (h *GodotAssetHandler) serveVersionedAsset(w http.ResponseWriter, r *http.Request, rel string) {
	idx := strings.IndexByte(rel, '/')
	if idx <= 0 {
		http.NotFound(w, r)
		return
	}
	stamp := rel[:idx]
	if sanitizeTag(stamp, "") == "" {
		http.NotFound(w, r)
		return
	}
	assetRel, ok := CleanRelPath(rel[idx+1:])
	if !ok {
		http.NotFound(w, r)
		return
	}

	// 1. Check explicit versioned file under godot/av/<stamp>/<assetRel>
	explicitPath := filepath.Join(h.avDir, stamp, filepath.FromSlash(assetRel))
	if fi, err := os.Stat(explicitPath); err == nil && fi.Mode().IsRegular() {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("ETag", `"`+stamp+`"`)
		http.ServeFile(w, r, explicitPath)
		return
	}

	// 2. Fall back to live godot/a/<assetRel>, setting immutable only if stamp matches current bucket hash
	fallbackPath := filepath.Join(h.aDir, filepath.FromSlash(assetRel))
	fi, err := os.Stat(fallbackPath)
	if err != nil || !fi.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	currentStamp := h.BucketStamp(BucketOf(assetRel))
	if currentStamp != "" && stamp == currentStamp {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("ETag", `"`+currentStamp+`"`)
	} else {
		w.Header().Set("Cache-Control", "no-store")
	}
	http.ServeFile(w, r, fallbackPath)
}

func (h *GodotAssetHandler) serveRegularFile(w http.ResponseWriter, r *http.Request, absPath, cacheControl string) {
	fi, err := os.Stat(absPath)
	if err != nil || !fi.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	if cacheControl != "" {
		w.Header().Set("Cache-Control", cacheControl)
	}
	http.ServeFile(w, r, absPath)
}
