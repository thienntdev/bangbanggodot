package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bangbang-server/game"
)

// RegisterSocialExtendedRoutes wires Mục 6 HTTP endpoints:
// - 6.1: /api/chat-tts.mp3, /api/chat-media/*
// - 6.2: /api/voice/ticket, /api/voice/report
// - 6.3: /api/forum/*
// - 6.5: /api/love/*, /api/love/wed/*, /api/couples.json, /api/voice/tea
func RegisterSocialExtendedRoutes(mux *http.ServeMux, store *game.Store) {
	if mux == nil {
		return
	}
	regTTSAndMedia(mux, store)
	regVoiceRoutes(mux, store)
	regForumRoutes(mux, store)
	regLoveAndTeaRoutes(mux, store)
}

func currentCharFromReq(r *http.Request, store *game.Store) (uint32, string) {
	if store == nil {
		return 1, "Player"
	}
	uidStr := strings.TrimSpace(r.URL.Query().Get("char"))
	if uidStr == "" {
		uidStr = strings.TrimSpace(r.Header.Get("X-Char-Id"))
	}
	if uidStr == "" {
		if c, err := r.Cookie("bb_char_id"); err == nil {
			uidStr = strings.TrimSpace(c.Value)
		}
	}
	if id, err := strconv.ParseUint(uidStr, 10, 32); err == nil && id > 0 {
		if ch := store.GetCharacter(uint32(id)); ch != nil {
			return ch.CharID, ch.Name
		}
		return uint32(id), fmt.Sprintf("Player%d", id)
	}
	return 1, "Player"
}

func writeJSONStatus(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// --- 6.1 TTS & Chat Media ---

type chatMediaEntry struct {
	ID    string
	Kind  string
	Mime  string
	Data  []byte
	W     int
	H     int
	Sec   int
	Owner uint32
}

var (
	chatMediaMu     sync.RWMutex
	chatMediaFiles  = make(map[string]*chatMediaEntry)
	chatMediaAlbums = make(map[uint32][]string)
	chatMediaSeq    uint64
)

func regTTSAndMedia(mux *http.ServeMux, store *game.Store) {
	// Valid silent MPEG1 Layer3 frame (417 bytes @ 128kbps 44.1kHz)
	silentFrame := make([]byte, 417)
	silentFrame[0] = 0xFF
	silentFrame[1] = 0xFB
	silentFrame[2] = 0x90
	silentFrame[3] = 0x00

	mux.HandleFunc("/api/chat-tts.mp3", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(silentFrame)
	})

	mux.HandleFunc("/api/chat-media/upload", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONStatus(w, http.StatusMethodNotAllowed, map[string]interface{}{"ok": false, "error": "method"})
			return
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		if err != nil || len(data) == 0 {
			writeJSONStatus(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "empty"})
			return
		}
		kind := strings.TrimSpace(r.URL.Query().Get("kind"))
		if kind == "" {
			kind = "img"
		}
		sec, _ := strconv.Atoi(r.URL.Query().Get("sec"))
		if kind == "voice" && sec <= 0 {
			sec = 3
		}
		mime := r.Header.Get("Content-Type")
		if mime == "" {
			if kind == "voice" {
				mime = "audio/webm"
			} else {
				mime = "image/jpeg"
			}
		}
		cid, _ := currentCharFromReq(r, store)
		idNum := atomic.AddUint64(&chatMediaSeq, 1)
		id := fmt.Sprintf("m%d_%d", time.Now().Unix(), idNum)
		entry := &chatMediaEntry{
			ID: id, Kind: kind, Mime: mime, Data: data, W: 512, H: 512, Sec: sec, Owner: cid,
		}
		chatMediaMu.Lock()
		if len(chatMediaFiles) > 500 {
			chatMediaFiles = make(map[string]*chatMediaEntry)
		}
		chatMediaFiles[id] = entry
		chatMediaMu.Unlock()

		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":    true,
			"state": "ok",
			"media": map[string]interface{}{
				"id": id, "kind": kind, "w": entry.W, "h": entry.H, "sec": entry.Sec,
			},
		})
	})

	mux.HandleFunc("/api/chat-media/file/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/chat-media/file/")
		chatMediaMu.RLock()
		entry := chatMediaFiles[id]
		chatMediaMu.RUnlock()
		if entry == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", entry.Mime)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(entry.Data)
	})

	mux.HandleFunc("/api/chat-media/report", func(w http.ResponseWriter, r *http.Request) {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	})

	mux.HandleFunc("/api/chat-media/album", func(w http.ResponseWriter, r *http.Request) {
		cid, _ := currentCharFromReq(r, store)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok": true, "items": buildAlbumItems(cid), "max": 60, "ban": "",
		})
	})

	mux.HandleFunc("/api/chat-media/album/add", func(w http.ResponseWriter, r *http.Request) {
		cid, _ := currentCharFromReq(r, store)
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id != "" {
			chatMediaMu.Lock()
			list := chatMediaAlbums[cid]
			exists := false
			for _, x := range list {
				if x == id {
					exists = true
					break
				}
			}
			if !exists && len(list) < 60 {
				chatMediaAlbums[cid] = append(list, id)
			}
			chatMediaMu.Unlock()
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "items": buildAlbumItems(cid)})
	})

	mux.HandleFunc("/api/chat-media/album/del", func(w http.ResponseWriter, r *http.Request) {
		cid, _ := currentCharFromReq(r, store)
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		chatMediaMu.Lock()
		list := chatMediaAlbums[cid]
		out := make([]string, 0, len(list))
		for _, x := range list {
			if x != id {
				out = append(out, x)
			}
		}
		chatMediaAlbums[cid] = out
		chatMediaMu.Unlock()
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "items": buildAlbumItems(cid)})
	})
}

func buildAlbumItems(cid uint32) []map[string]interface{} {
	chatMediaMu.RLock()
	defer chatMediaMu.RUnlock()
	ids := chatMediaAlbums[cid]
	items := make([]map[string]interface{}, 0, len(ids))
	for _, id := range ids {
		w, h := 256, 256
		if e := chatMediaFiles[id]; e != nil {
			w, h = e.W, e.H
		}
		items = append(items, map[string]interface{}{
			"id": id, "w": w, "h": h, "state": "ok", "mine": true,
		})
	}
	return items
}

// --- 6.2 Voice Chat ---

func regVoiceRoutes(mux *http.ServeMux, store *game.Store) {
	mux.HandleFunc("/api/voice/ticket", func(w http.ResponseWriter, r *http.Request) {
		scope := strings.TrimSpace(r.URL.Query().Get("scope"))
		if scope == "" {
			scope = "room"
		}
		cid, name := currentCharFromReq(r, store)
		lkURL := strings.TrimSpace(os.Getenv("LIVEKIT_URL"))
		if lkURL == "" {
			lkURL = "wss://localhost:7880"
		}
		apiKey := strings.TrimSpace(os.Getenv("LIVEKIT_API_KEY"))
		apiSec := strings.TrimSpace(os.Getenv("LIVEKIT_API_SECRET"))
		token := buildLiveKitJWT(apiKey, apiSec, fmt.Sprintf("%d", cid), name, "bb-"+scope)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":             true,
			"url":            lkURL,
			"token":          token,
			"micLockedUntil": 0,
			"seat":           0,
		})
	})

	mux.HandleFunc("/api/voice/report", func(w http.ResponseWriter, r *http.Request) {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	})
}

func buildLiveKitJWT(apiKey, apiSecret, identity, name, room string) string {
	if apiKey == "" || apiSecret == "" {
		return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s:%d", identity, room, time.Now().Unix())))
	}
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	now := time.Now().Unix()
	claims, _ := json.Marshal(map[string]interface{}{
		"iss": apiKey,
		"sub": identity,
		"name": name,
		"iat": now,
		"nbf": now,
		"exp": now + 3600,
		"video": map[string]interface{}{
			"roomJoin": true,
			"room":     room,
		},
	})
	pay := base64.RawURLEncoding.EncodeToString(claims)
	mac := hmac.New(sha256.New, []byte(apiSecret))
	_, _ = mac.Write([]byte(hdr + "." + pay))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return hdr + "." + pay + "." + sig
}

// --- 6.3 Forum ---

type forumComment struct {
	ID        int64  `json:"id"`
	PostID    int64  `json:"postId"`
	AuthorID  uint32 `json:"authorId"`
	Author    string `json:"author"`
	Text      string `json:"text"`
	CreatedAt int64  `json:"createdAt"`
}

type forumPost struct {
	ID        int64           `json:"id"`
	AuthorID  uint32          `json:"authorId"`
	Author    string          `json:"author"`
	Text      string          `json:"text"`
	Images    []string        `json:"images"`
	Likes     int             `json:"likes"`
	LikedBy   map[uint32]bool `json:"-"`
	Comments  []forumComment  `json:"comments"`
	CreatedAt int64           `json:"createdAt"`
}

var (
	forumMu      sync.RWMutex
	forumPosts   []*forumPost
	forumImages  = make(map[string][]byte)
	forumFollows = make(map[uint32]map[uint32]bool)
	forumSeq     int64
	forumImgSeq  uint64
)

func regForumRoutes(mux *http.ServeMux, store *game.Store) {
	mux.HandleFunc("/api/forum/feed", func(w http.ResponseWriter, r *http.Request) {
		cid, _ := currentCharFromReq(r, store)
		forumMu.RLock()
		rows := make([]map[string]interface{}, 0, len(forumPosts))
		for i := len(forumPosts) - 1; i >= 0; i-- {
			rows = append(rows, serializeForumPost(forumPosts[i], cid))
		}
		forumMu.RUnlock()
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok": true, "posts": rows, "next": "", "hasMore": false,
		})
	})

	mux.HandleFunc("/api/forum/post", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		cid, _ := currentCharFromReq(r, store)
		forumMu.RLock()
		defer forumMu.RUnlock()
		for _, p := range forumPosts {
			if p.ID == id {
				writeJSONStatus(w, http.StatusOK, map[string]interface{}{
					"ok": true, "post": serializeForumPost(p, cid), "comments": p.Comments,
				})
				return
			}
		}
		writeJSONStatus(w, http.StatusNotFound, map[string]interface{}{"ok": false, "error": "not_found"})
	})

	mux.HandleFunc("/api/forum/tags", func(w http.ResponseWriter, r *http.Request) {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":   true,
			"tags": []string{"Thảo luận", "Tìm đồng đội", "Khoảnh khắc", "Hỏi đáp"},
		})
	})

	mux.HandleFunc("/api/forum/bell", func(w http.ResponseWriter, r *http.Request) {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "count": 0})
	})

	mux.HandleFunc("/api/forum/notices", func(w http.ResponseWriter, r *http.Request) {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "notices": []interface{}{}})
	})

	mux.HandleFunc("/api/forum/seen", func(w http.ResponseWriter, r *http.Request) {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	})

	mux.HandleFunc("/api/forum/upload", func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		if err != nil || len(data) == 0 {
			writeJSONStatus(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "empty"})
			return
		}
		id := fmt.Sprintf("f%d_%d", time.Now().Unix(), atomic.AddUint64(&forumImgSeq, 1))
		forumMu.Lock()
		forumImages[id] = data
		forumMu.Unlock()
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "image": id})
	})

	mux.HandleFunc("/api/forum/image/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/forum/image/")
		forumMu.RLock()
		data := forumImages[id]
		forumMu.RUnlock()
		if len(data) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/api/forum/create", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text   string   `json:"text"`
			Images []string `json:"images"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		cid, name := currentCharFromReq(r, store)
		id := atomic.AddInt64(&forumSeq, 1)
		p := &forumPost{
			ID: id, AuthorID: cid, Author: name, Text: strings.TrimSpace(body.Text),
			Images: body.Images, LikedBy: make(map[uint32]bool), CreatedAt: time.Now().Unix(),
		}
		forumMu.Lock()
		forumPosts = append(forumPosts, p)
		forumMu.Unlock()
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "post": serializeForumPost(p, cid)})
	})

	mux.HandleFunc("/api/forum/like", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		on := r.URL.Query().Get("on") != "0"
		cid, _ := currentCharFromReq(r, store)
		forumMu.Lock()
		defer forumMu.Unlock()
		for _, p := range forumPosts {
			if p.ID == id {
				if on {
					p.LikedBy[cid] = true
				} else {
					delete(p.LikedBy, cid)
				}
				p.Likes = len(p.LikedBy)
				writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "likes": p.Likes, "liked": on})
				return
			}
		}
		writeJSONStatus(w, http.StatusNotFound, map[string]interface{}{"ok": false})
	})

	mux.HandleFunc("/api/forum/comment", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		var body struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		cid, name := currentCharFromReq(r, store)
		cmt := forumComment{
			ID: atomic.AddInt64(&forumSeq, 1), PostID: id, AuthorID: cid, Author: name,
			Text: strings.TrimSpace(body.Text), CreatedAt: time.Now().Unix(),
		}
		forumMu.Lock()
		defer forumMu.Unlock()
		for _, p := range forumPosts {
			if p.ID == id {
				p.Comments = append(p.Comments, cmt)
				writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "comment": cmt})
				return
			}
		}
		writeJSONStatus(w, http.StatusNotFound, map[string]interface{}{"ok": false})
	})

	mux.HandleFunc("/api/forum/uncomment", func(w http.ResponseWriter, r *http.Request) {
		cmtID, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		forumMu.Lock()
		for _, p := range forumPosts {
			out := make([]forumComment, 0, len(p.Comments))
			for _, c := range p.Comments {
				if c.ID != cmtID {
					out = append(out, c)
				}
			}
			p.Comments = out
		}
		forumMu.Unlock()
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	})

	mux.HandleFunc("/api/forum/follow", func(w http.ResponseWriter, r *http.Request) {
		targetID, _ := strconv.ParseUint(r.URL.Query().Get("id"), 10, 32)
		on := r.URL.Query().Get("on") != "0"
		cid, _ := currentCharFromReq(r, store)
		forumMu.Lock()
		if forumFollows[cid] == nil {
			forumFollows[cid] = make(map[uint32]bool)
		}
		if on {
			forumFollows[cid][uint32(targetID)] = true
		} else {
			delete(forumFollows[cid], uint32(targetID))
		}
		forumMu.Unlock()
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	})

	mux.HandleFunc("/api/forum/delete", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		forumMu.Lock()
		out := make([]*forumPost, 0, len(forumPosts))
		for _, p := range forumPosts {
			if p.ID != id {
				out = append(out, p)
			}
		}
		forumPosts = out
		forumMu.Unlock()
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	})

	mux.HandleFunc("/api/forum/report", func(w http.ResponseWriter, r *http.Request) {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	})
}

func serializeForumPost(p *forumPost, viewer uint32) map[string]interface{} {
	return map[string]interface{}{
		"id":           p.ID,
		"authorId":     p.AuthorID,
		"author":       p.Author,
		"text":         p.Text,
		"images":       p.Images,
		"likes":        len(p.LikedBy),
		"liked":        p.LikedBy[viewer],
		"commentCount": len(p.Comments),
		"createdAt":    p.CreatedAt,
	}
}

// --- 6.5 Love / Wedding & Tea Room ---

type loveProfile struct {
	PartnerID    uint32
	PartnerName  string
	Married      bool
	RingTier     int
	HallName     string
	BlockInvites bool
	BookedAt     int64
	Guests       []string
}

type teaRoomState struct {
	ID    int64
	Name  string
	Host  uint32
	HostName string
	Pin   string
	Seats []map[string]interface{}
	Lines []map[string]interface{}
	Rev   int64
}

var (
	loveMu       sync.RWMutex
	loveProfiles = make(map[uint32]*loveProfile)
	teaMu        sync.RWMutex
	teaRooms     = make(map[int64]*teaRoomState)
	teaSeq       int64
)

func getLoveProfileLocked(cid uint32) *loveProfile {
	p := loveProfiles[cid]
	if p == nil {
		p = &loveProfile{HallName: "Lễ Đường Hạnh Phúc"}
		loveProfiles[cid] = p
	}
	return p
}

func regLoveAndTeaRoutes(mux *http.ServeMux, store *game.Store) {
	mux.HandleFunc("/api/couples.json", func(w http.ResponseWriter, r *http.Request) {
		loveMu.RLock()
		pairs := make([]map[string]interface{}, 0)
		seen := make(map[uint32]bool)
		for cid, lp := range loveProfiles {
			if lp.PartnerID == 0 || seen[cid] || seen[lp.PartnerID] {
				continue
			}
			seen[cid] = true
			seen[lp.PartnerID] = true
			n1 := fmt.Sprintf("Player%d", cid)
			if store != nil {
				if ch := store.GetCharacter(cid); ch != nil {
					n1 = ch.Name
				}
			}
			pairs = append(pairs, map[string]interface{}{
				"a": cid, "aName": n1, "b": lp.PartnerID, "bName": lp.PartnerName, "married": lp.Married,
			})
		}
		loveMu.RUnlock()
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok": true, "on": true, "battleHeart": true, "pairs": pairs,
		})
	})

	mux.HandleFunc("/api/love/", func(w http.ResponseWriter, r *http.Request) {
		cid, name := currentCharFromReq(r, store)
		sub := strings.TrimPrefix(r.URL.Path, "/api/love/")
		loveMu.Lock()
		defer loveMu.Unlock()
		lp := getLoveProfileLocked(cid)

		switch {
		case sub == "state":
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok": true, "on": true, "partnerId": lp.PartnerID, "partnerName": lp.PartnerName,
				"married": lp.Married, "ringTier": lp.RingTier, "blockInvites": lp.BlockInvites,
			})
		case sub == "peek":
			id, _ := strconv.ParseUint(r.URL.Query().Get("id"), 10, 32)
			tp := getLoveProfileLocked(uint32(id))
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok": true, "partnerId": tp.PartnerID, "partnerName": tp.PartnerName, "married": tp.Married,
			})
		case sub == "invite" || sub == "accept":
			id, _ := strconv.ParseUint(r.URL.Query().Get("id"), 10, 32)
			if id == 0 {
				id = uint64(cid + 1)
			}
			pName := strings.TrimSpace(r.URL.Query().Get("name"))
			if pName == "" && store != nil {
				if ch := store.GetCharacter(uint32(id)); ch != nil {
					pName = ch.Name
				}
			}
			if pName == "" {
				pName = fmt.Sprintf("Player%d", id)
			}
			lp.PartnerID = uint32(id)
			lp.PartnerName = pName
			tp := getLoveProfileLocked(uint32(id))
			tp.PartnerID = cid
			tp.PartnerName = name
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok": true, "partnerId": lp.PartnerID, "partnerName": lp.PartnerName,
			})
		case sub == "reject" || sub == "cancel":
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
		case sub == "breakup":
			if lp.PartnerID > 0 {
				tp := getLoveProfileLocked(lp.PartnerID)
				tp.PartnerID, tp.PartnerName, tp.Married = 0, "", false
			}
			lp.PartnerID, lp.PartnerName, lp.Married = 0, "", false
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
		case sub == "block":
			lp.BlockInvites = r.URL.Query().Get("on") == "1"
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "blockInvites": lp.BlockInvites})
		case sub == "wed/state":
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok": true, "on": true, "married": lp.Married, "ringTier": lp.RingTier,
				"hall": map[string]interface{}{"id": cid, "hallName": lp.HallName, "bookedAt": lp.BookedAt, "guests": lp.Guests},
			})
		case sub == "wed/slots":
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "slots": []int64{}})
		case sub == "wed/hall":
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok": true, "role": "couple", "hallName": lp.HallName, "name": name,
			})
		case sub == "wed/ring/buy" || sub == "wed/ring/upgrade":
			tier, _ := strconv.Atoi(r.URL.Query().Get("tier"))
			if tier <= lp.RingTier {
				tier = lp.RingTier + 1
			}
			lp.RingTier = tier
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "ringTier": tier, "name": fmt.Sprintf("Nhẫn Cấp %d", tier)})
		case sub == "wed/propose" || sub == "wed/answer":
			lp.Married = true
			if lp.PartnerID > 0 {
				getLoveProfileLocked(lp.PartnerID).Married = true
			}
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "married": true, "partnerName": lp.PartnerName})
		case sub == "wed/withdraw" || sub == "wed/unbook":
			lp.BookedAt = 0
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
		case sub == "wed/book":
			at, _ := strconv.ParseInt(r.URL.Query().Get("at"), 10, 64)
			lp.BookedAt = at
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "at": at})
		case sub == "wed/guests":
			raw := strings.TrimSpace(r.URL.Query().Get("guests"))
			if raw != "" {
				lp.Guests = strings.Split(raw, ",")
			}
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "guests": len(lp.Guests)})
		case sub == "wed/join":
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "hall": map[string]interface{}{"id": cid}})
		case sub == "wed/theme":
			theme := ""
			if lp.Married {
				if _, err := os.Stat("server/public/godot/a/l/island/cuoi/d_bk.webp"); err == nil {
					theme = "cuoi"
				}
			}
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "theme": theme})
		case sub == "wed/name":
			hn := strings.TrimSpace(r.URL.Query().Get("name"))
			if hn != "" {
				lp.HallName = hn
			}
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "hallName": lp.HallName})
		case sub == "wed/bless":
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "gain": 100})
		default:
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
		}
	})

	mux.HandleFunc("/api/voice/tea", func(w http.ResponseWriter, r *http.Request) {
		op := strings.TrimSpace(r.URL.Query().Get("op"))
		cid, name := currentCharFromReq(r, store)
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)

		teaMu.Lock()
		defer teaMu.Unlock()

		switch op {
		case "list":
			rooms := make([]map[string]interface{}, 0, len(teaRooms))
			for _, rm := range teaRooms {
				rooms = append(rooms, map[string]interface{}{
					"id": rm.ID, "name": rm.Name, "host": rm.HostName, "locked": rm.Pin != "", "seats": len(rm.Seats),
				})
			}
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok": true, "rooms": rooms, "total": len(rooms), "people": len(rooms), "pages": 1, "page": 1,
				"counts": map[string]interface{}{},
			})
		case "create":
			id := atomic.AddInt64(&teaSeq, 1)
			rName := "Phòng Trà"
			if v, ok := body["name"].(string); ok && strings.TrimSpace(v) != "" {
				rName = strings.TrimSpace(v)
			}
			rm := &teaRoomState{
				ID: id, Name: rName, Host: cid, HostName: name,
				Seats: []map[string]interface{}{{"i": 0, "id": cid, "name": name}},
				Lines: []map[string]interface{}{}, Rev: 1,
			}
			teaRooms[id] = rm
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "tea": id, "state": serializeTeaRoom(rm, cid)})
		case "state", "join", "seat", "host":
			var target *teaRoomState
			for _, rm := range teaRooms {
				target = rm
				break
			}
			if target == nil {
				writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "same": 1})
				return
			}
			target.Rev++
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "state": serializeTeaRoom(target, cid)})
		case "leave":
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
		default:
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
		}
	})
}

func serializeTeaRoom(rm *teaRoomState, viewer uint32) map[string]interface{} {
	return map[string]interface{}{
		"room":   map[string]interface{}{"id": rm.ID, "name": rm.Name, "host": rm.Host, "hostName": rm.HostName},
		"seat":   rm.Seats,
		"listen": map[string]interface{}{"n": len(rm.Seats), "top": []interface{}{}},
		"you":    map[string]interface{}{"id": viewer, "host": rm.Host == viewer},
		"lines":  rm.Lines,
		"asks":   []interface{}{},
		"rev":    rm.Rev,
	}
}
