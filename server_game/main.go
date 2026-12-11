package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"database/sql"

	"bangbang-server/game"
	"bangbang-server/handler"

	"github.com/gorilla/websocket"
)

const defaultDatabaseURL = "postgresql://bangbang_wy6y_user:0ANTGQ2sbtBOMn5e0HGcwjRhWyfxXp4I@dpg-dc43nrt9el5s73a4tl70-a.singapore-postgres.render.com/bangbang_wy6y"

var (
	addr      = flag.String("addr", ":8080", "HTTP listen address")
	staticDir = flag.String("static", "../server/public", "Path to server/public directory for static files")
	dbURL     = flag.String("db", "", "PostgreSQL database connection URL (or set DATABASE_URL env var)")
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  65536,
	WriteBufferSize: 65536,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

func loadDotEnv(paths ...string) {
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, rawLine := range strings.Split(string(data), "\n") {
			line := strings.TrimSpace(rawLine)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			eq := strings.IndexByte(line, '=')
			if eq <= 0 {
				continue
			}
			key := strings.TrimSpace(line[:eq])
			val := strings.TrimSpace(line[eq+1:])
			if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
				val = val[1 : len(val)-1]
			}
			if os.Getenv(key) == "" {
				_ = os.Setenv(key, val)
			}
		}
		log.Printf("[env] loaded %s", p)
		return
	}
}

func main() {
	loadDotEnv(".env", "../.env")
	flag.Parse()

	// Determine DB connection string
	activeDBURL := strings.TrimSpace(*dbURL)
	if activeDBURL == "" {
		activeDBURL = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	}
	if activeDBURL == "" {
		activeDBURL = defaultDatabaseURL
	}

	var store *game.Store
	var err error

	log.Println("╔══════════════════════════════════════════╗")
	log.Println("║      🎮 BangBang Game Server v0.2       ║")
	log.Println("║                                         ║")
	log.Printf("║  HTTP + WebSocket on %s           ║\n", padRight(*addr, 12))
	log.Println("║  Auto-register: login = create account  ║")
	log.Println("║  Database: PostgreSQL (Render 30 days)  ║")
	log.Println("╚══════════════════════════════════════════╝")

	if activeDBURL != "" {
		log.Printf("[db] 🔌 Connecting to PostgreSQL...")
		store, err = game.NewStoreWithDB(activeDBURL)
		if err != nil {
			log.Printf("[db] ⚠️ Warning: DB connection failed: %v", err)
			log.Println("[db] ⚠️ Falling back to in-memory store.")
			store = game.NewStore()
		} else {
			defer store.Close()
			log.Println("[db] 🚀 Connected to PostgreSQL successfully!")
		}
	} else {
		store = game.NewStore()
		log.Println("[db] Running in-memory store only.")
	}

	mux := http.NewServeMux()

	// --- HTTP Auth API ---
	roomMgr := game.NewRoomManager()
	roomMgr.StaticDir, _ = filepath.Abs(*staticDir)
	game.LoadBuildCatalog(roomMgr.StaticDir)
	onlineMgr := game.NewOnlineTracker()
	broadcast := game.NewBroadcaster()
	questMgr := game.NewQuestManager()
	signMgr := game.NewSignInManager()
	signMgr.SetDB(store.DB())
	talentMgr := game.NewTalentManager()
	talentMgr.SetDB(store.DB())
	crystalMgr := game.NewCrystalManager()
	crystalMgr.SetDB(store.DB())
	mailMgr := game.NewMailManager()
	mailMgr.SetDB(store.DB())
	pveMgr := game.NewPveManager()
	pveMgr.SetDB(store.DB())

	// --- Shop Catalog path ---
	catalogPath := "normal_shop_catalog.json"
	if _, err := os.Stat(catalogPath); err != nil {
		catalogPath = filepath.Join("..", "BangBang_Offline", "server", "normal_shop_catalog.json")
	}

	// --- Item Catalog (gift box, presents & sign-in definitions) ---
	absStatic, _ := filepath.Abs(*staticDir)
	game.LoadBuildCatalog(absStatic)
	itemCatalog := game.NewItemCatalog()
	if err := itemCatalog.LoadCatalog(catalogPath); err != nil {
		log.Printf("[catalog] ⚠️ Could not load catalog: %v (gift boxes will not work)", err)
	}
	if err := itemCatalog.LoadBagJSON(filepath.Join(absStatic, "godot", "a", "l", "bag.json")); err != nil {
		log.Printf("[catalog] ⚠️ Could not load bag.json: %v", err)
	}
	if err := itemCatalog.LoadHelperJSON(filepath.Join(absStatic, "godot", "a", "l", "helper.json")); err != nil {
		log.Printf("[catalog] ⚠️ Could not load helper.json: %v", err)
	}
	if err := itemCatalog.LoadFairJSON(filepath.Join(absStatic, "godot", "a", "l", "fair.json")); err != nil {
		log.Printf("[catalog] ⚠️ Could not load fair.json: %v", err)
	}
	if err := itemCatalog.LoadEventsJSON(filepath.Join(absStatic, "godot", "a", "l", "events.json")); err != nil {
		log.Printf("[catalog] ⚠️ Could not load events.json: %v", err)
	}
	if err := itemCatalog.LoadConvertXML(filepath.Join(absStatic, "xml", "ItemConvertTemplate_table.xml")); err != nil {
		log.Printf("[catalog] ⚠️ Could not load ItemConvertTemplate_table.xml: %v", err)
	}

	// --- Quest Catalog (load quest.json template data) ---
	questCatalog := game.NewQuestCatalog()
	questJSONPath := filepath.Join(absStatic, "godot", "a", "l", "quest.json")
	if err := questCatalog.LoadJSON(questJSONPath); err != nil {
		log.Printf("[quest] ⚠️ Could not load quest.json: %v (quests will use legacy hardcoded data)", err)
	} else {
		// Upgrade quest manager with catalog + DB
		var questDB *sql.DB
		if store != nil {
			questDB = store.GetDB()
		}
		questMgr.SetCatalogAndDB(questCatalog, questDB)
	}

	authHandler := &handler.AuthHandler{Store: store}
	mux.Handle("/api/auth", authHandler)

	// --- Lobby Hall Theme XML ---
	mux.HandleFunc("/hall-theme.xml", func(w http.ResponseWriter, r *http.Request) {
		theme := strings.TrimSpace(os.Getenv("HALL_THEME"))
		if theme == "" {
			theme = "native"
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="utf-8"?><hall theme="%s"/>`, theme)
	})

	// --- Client Crash / Error Report API ---
	mux.HandleFunc("/api/client-error", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 64*1024))
		if err != nil {
			http.Error(w, "read failed", http.StatusBadRequest)
			return
		}
		if len(body) > 0 {
			log.Printf("[client-error] %s", strings.TrimSpace(string(body)))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	// --- Registration API (with captcha) ---
	regHandler := handler.NewRegisterHandler(store)
	mux.Handle("/api/register/", regHandler)
	mux.Handle("/api/register", regHandler)

	// --- Shop Catalog API ---
	shopHandler := handler.NewShopHandler(catalogPath)
	mux.Handle("/goodsshopquery.php", shopHandler)
	mux.Handle("/goodsshopquickquery.php", shopHandler)
	mux.Handle("/cshopquery.php", shopHandler)
	mux.Handle("/cTankRelateGoods.php", shopHandler)

	// --- Award / Giftcode API ---
	awardHandler := handler.GetGlobalAwardManager()
	awardHandler.SetItemCatalog(itemCatalog)
	if store != nil {
		awardHandler.SetDB(store.GetDB())
		game.GetGlobalSocialManager().SetDB(store.GetDB())
		game.GetGlobalGuildManager().SetDB(store.GetDB())
		game.GetGlobalLeagueManager().SetDB(store.GetDB())
		game.GetGlobalWorldBoss().SetDB(store.GetDB())
	}
	mux.Handle("/awardquery.php", awardHandler)
	mux.Handle("/getuseraward.php", awardHandler)

	// --- Observe Character Profile & Rank API ---
	observeHandler := handler.NewObserveHandler(store)
	mux.Handle("/observechar.php", observeHandler)
	handler.RegisterExtraPhpRoutes(mux, store)

	// --- WebSocket endpoints ---
	mux.HandleFunc("/ws/login", func(w http.ResponseWriter, r *http.Request) {
		wsHandle(w, r, store, roomMgr, onlineMgr, broadcast, questMgr, signMgr, talentMgr, crystalMgr, mailMgr, pveMgr, itemCatalog, "login")
	})
	mux.HandleFunc("/ws/gate", func(w http.ResponseWriter, r *http.Request) {
		wsHandle(w, r, store, roomMgr, onlineMgr, broadcast, questMgr, signMgr, talentMgr, crystalMgr, mailMgr, pveMgr, itemCatalog, "gate")
	})
	mux.HandleFunc("/ws/comm", func(w http.ResponseWriter, r *http.Request) {
		wsHandle(w, r, store, roomMgr, onlineMgr, broadcast, questMgr, signMgr, talentMgr, crystalMgr, mailMgr, pveMgr, itemCatalog, "gate") // comm uses same handler
	})

	// --- Static file server for game assets ---
	log.Printf("[static] serving %s", absStatic)
	game.InitTankConfigs(absStatic)
	godotDir := filepath.Join(absStatic, "godot")
	godotFS := http.FileServer(http.Dir(godotDir))
	mux.HandleFunc("/godot/", func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/godot/")
		// Versioned bucket requests (/godot/av/<hash>/<rel>) fall back to /godot/a/<rel>
		// if the versioned file is not present on disk.
		if strings.HasPrefix(rel, "av/") {
			if _, err := os.Stat(filepath.Join(godotDir, filepath.FromSlash(rel))); os.IsNotExist(err) {
				rest := strings.TrimPrefix(rel, "av/")
				if idx := strings.IndexByte(rest, '/'); idx >= 0 {
					fallbackRel := "a/" + rest[idx+1:]
					r2 := r.Clone(r.Context())
					r2.URL.Path = "/" + fallbackRel
					godotFS.ServeHTTP(w, r2)
					return
				}
			}
		}
		http.StripPrefix("/godot/", godotFS).ServeHTTP(w, r)
	})
	mux.Handle("/", http.FileServer(http.Dir(absStatic)))

	// --- CORS middleware ---
	corsHandler := corsMiddleware(mux)

	srv := &http.Server{
		Addr:    *addr,
		Handler: corsHandler,
	}

	sigCtx, stopSig := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSig()

	handler.StartMatchmakerLoop(sigCtx, store, roomMgr, broadcast, questMgr, signMgr, talentMgr, crystalMgr, mailMgr, pveMgr, itemCatalog)

	// Periodic session cleanup to prevent unbounded memory growth under high load
	go func() {
		t := time.NewTicker(5 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-sigCtx.Done():
				return
			case <-t.C:
				if removed := store.CleanExpiredSessions(); removed > 0 {
					log.Printf("[session] Cleaned %d expired sessions", removed)
				}
			}
		}
	}()

	go func() {
		log.Printf("🚀 Server starting on %s", *addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-sigCtx.Done()
	log.Println("[shutdown] Signal received, saving all player progress before exit...")
	store.SaveAll()
	shutCtx, cancelShut := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShut()
	if err := srv.Shutdown(shutCtx); err != nil {
		log.Printf("[shutdown] HTTP shutdown error: %v", err)
	}
	log.Println("[shutdown] Server stopped cleanly.")
}

func wsHandle(w http.ResponseWriter, r *http.Request, store *game.Store, roomMgr *game.RoomManager, onlineMgr *game.OnlineTracker, broadcast *game.Broadcaster, questMgr *game.QuestManager, signMgr *game.SignInManager, talentMgr *game.TalentManager, crystalMgr *game.CrystalManager, mailMgr *game.MailManager, pveMgr *game.PveManager, itemCatalog *game.ItemCatalog, role string) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[%s] upgrade error: %v", role, err)
		return
	}

	log.Printf("[%s] new connection from %s", role, r.RemoteAddr)

	wsConn := handler.NewWSConn(conn, store, roomMgr, onlineMgr, broadcast, role, questMgr, signMgr, talentMgr, crystalMgr, mailMgr, pveMgr, itemCatalog)
	go wsConn.HandleLoop()
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Client-Instance")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// Set cookie from auth responses
		if strings.HasPrefix(r.URL.Path, "/api/auth") {
			w.Header().Set("Vary", "Origin")
		}
		next.ServeHTTP(w, r)
	})
}

func padRight(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + fmt.Sprintf("%*s", n-len(s), "")
}
