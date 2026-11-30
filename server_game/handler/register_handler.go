package handler

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"bytes"
	"log"
	"math/big"
	mrand "math/rand"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"sync"
	"time"

	"bangbang-server/game"
)

// CaptchaEntry stores a generated captcha.
type CaptchaEntry struct {
	Code      string
	CreatedAt time.Time
}

// EmailCodeEntry stores a generated email OTP with attempt/cooldown tracking.
type EmailCodeEntry struct {
	Email     string
	Code      string
	CreatedAt time.Time
	Attempts  int
}

type quizQuestion struct {
	ID      int      `json:"-"`
	Room    string   `json:"-"`
	Subject string   `json:"s"`
	Prompt  string   `json:"q"`
	Options []string `json:"a"`
	Answer  int      `json:"-"`
}

type quizSession struct {
	Room      string
	Lv        int
	Questions []quizQuestion
	CreatedAt time.Time
}

var registerQuizBank = []quizQuestion{
	{ID: 1, Room: "tank", Subject: "Chiến Xa", Prompt: "Trong BangBang, phím mặc định để phun sơn (Spray) trong trận là gì?", Options: []string{"F", "Q", "Tab", "Shift"}, Answer: 0},
	{ID: 2, Room: "tank", Subject: "Kỹ Năng", Prompt: "Kỹ năng tối thượng (Ultimate) của Tank thường nằm ở phím nào?", Options: []string{"Space", "E", "R", "C"}, Answer: 2},
	{ID: 3, Room: "tank", Subject: "Trang Bị", Prompt: "Vật phẩm nào dùng để tăng cấp nhanh cho Tank trong kho?", Options: []string{"Sách kinh nghiệm Tank", "Thẻ đổi tên", "Bình sơn", "Loa thế giới"}, Answer: 0},
	{ID: 4, Room: "tank", Subject: "Kỹ Năng", Prompt: "Độ hiếm kỹ năng chủ động thứ 2 của Tank mặc định nằm ở phím nào?", Options: []string{"E", "Space", "R", "F"}, Answer: 1},
	{ID: 5, Room: "mode", Subject: "Chế Độ", Prompt: "Chế độ Cướp Cờ yêu cầu người chơi làm gì để ghi điểm?", Options: []string{"Chiếm giữ các điểm cờ trên bản đồ", "Phá hủy nhà chính đối phương", "Đẩy xe hàng về đích", "Sống sót qua 3 vòng"}, Answer: 0},
	{ID: 6, Room: "mode", Subject: "Kinh Tế", Prompt: "Vàng (Gold) và Bạc (Silver) trong BangBang khác nhau như thế nào?", Options: []string{"Bạc dùng nâng cấp cơ bản, Vàng dùng mua đồ quý/quay thưởng", "Cả hai hoàn toàn giống nhau", "Vàng chỉ dùng trong PvE", "Bạc không thể kiếm từ trận đấu"}, Answer: 0},
	{ID: 7, Room: "mode", Subject: "Phó Bản", Prompt: "Thẻ Quét Nhanh trong Phó Bản PvE dùng để làm gì?", Options: []string{"Nhận ngay phần thưởng ải đã vượt qua mà không cần đánh lại", "Tăng sát thương 50%", "Hồi sinh miễn phí", "Mở khóa Tank mới"}, Answer: 0},
	{ID: 8, Room: "math", Subject: "Toán Học", Prompt: "Nếu Tank có 1000 HP và nhận 25% khiên chắn, tổng lượng giáp chắn là bao nhiêu?", Options: []string{"200", "250", "300", "500"}, Answer: 1},
	{ID: 9, Room: "math", Subject: "Logic", Prompt: "Một trận đấu 5v5 cần tối đa bao nhiêu người chơi để lấp đầy 2 phe?", Options: []string{"5", "8", "10", "12"}, Answer: 2},
	{ID: 10, Room: "math", Subject: "Logic", Prompt: "Nếu thời gian hồi chiêu gốc là 20 giây và bạn có 25% giảm hồi chiêu, thời gian hồi còn lại là?", Options: []string{"15 giây", "16 giây", "12 giây", "10 giây"}, Answer: 0},
}

// RegisterHandler handles all /api/register/* endpoints.
type RegisterHandler struct {
	Store      *game.Store
	mu         sync.RWMutex
	captchas   map[string]*CaptchaEntry   // captchaId -> entry
	emailCodes map[string]*EmailCodeEntry // lower(email) -> entry
	quizzes    map[string]*quizSession    // quizId -> session
	quizTokens map[string]time.Time       // passToken -> createdAt
}

func NewRegisterHandler(store *game.Store) *RegisterHandler {
	h := &RegisterHandler{
		Store:      store,
		captchas:   make(map[string]*CaptchaEntry),
		emailCodes: make(map[string]*EmailCodeEntry),
		quizzes:    make(map[string]*quizSession),
		quizTokens: make(map[string]time.Time),
	}
	// Cleanup expired captchas, email codes, quizzes, and tokens every 5 minutes
	go func() {
		for {
			time.Sleep(5 * time.Minute)
			h.cleanup()
		}
	}()
	return h
}

func (h *RegisterHandler) requireEmail() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv("REGISTER_REQUIRE_EMAIL")))
	return v == "1" || v == "true" || v == "yes"
}

func (h *RegisterHandler) requireQuiz() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv("REGISTER_REQUIRE_QUIZ")))
	if v == "0" || v == "false" || v == "no" {
		return false
	}
	return true
}

func (h *RegisterHandler) cleanup() {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	for id, entry := range h.captchas {
		if now.Sub(entry.CreatedAt) > 5*time.Minute {
			delete(h.captchas, id)
		}
	}
	for email, entry := range h.emailCodes {
		if now.Sub(entry.CreatedAt) > 10*time.Minute {
			delete(h.emailCodes, email)
		}
	}
	for qid, q := range h.quizzes {
		if now.Sub(q.CreatedAt) > 10*time.Minute {
			delete(h.quizzes, qid)
		}
	}
	for tok, ts := range h.quizTokens {
		if now.Sub(ts) > 15*time.Minute {
			delete(h.quizTokens, tok)
		}
	}
}

func (h *RegisterHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/register")
	if path == "" || path == "/" {
		h.handleRegister(w, r)
		return
	}

	switch path {
	case "/captcha":
		h.handleCaptcha(w, r)
	case "/status":
		h.handleStatus(w, r)
	case "/email-code":
		h.handleEmailCode(w, r)
	case "/quiz":
		h.handleQuiz(w, r)
	case "/quiz-check":
		h.handleQuizCheck(w, r)
	case "/quiz-rooms":
		h.handleQuizRooms(w, r)
	default:
		http.NotFound(w, r)
	}
}

// --- GET /api/register/status ---
func (h *RegisterHandler) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":      true,
		"state":   "open",
		"left":    100,
		"cap":     100,
		"email":   h.requireEmail(),
		"quiz":    h.requireQuiz(),
		"regcode": false,
	})
}

// --- GET /api/register/captcha ---
func (h *RegisterHandler) handleCaptcha(w http.ResponseWriter, r *http.Request) {
	code := randomDigits(4)
	captchaID := randomHex(16)

	h.mu.Lock()
	h.captchas[captchaID] = &CaptchaEntry{
		Code:      code,
		CreatedAt: time.Now(),
	}
	h.mu.Unlock()

	img := generateCaptchaImage(code, 200, 70)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"ok": false, "error": "Lỗi tạo captcha.", "code": "SERVER",
		})
		return
	}

	pngB64 := base64.StdEncoding.EncodeToString(buf.Bytes())

	log.Printf("[register] captcha created: id=%s code=%s", captchaID, code)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":      true,
		"id":      captchaID,
		"png":     pngB64,
		"email":   h.requireEmail(),
		"quiz":    h.requireQuiz(),
		"regcode": false,
	})
}

func sendOTPEmail(to, code string) error {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	if host == "" {
		log.Printf("[register] dev email OTP for %s: %s", to, code)
		return nil
	}
	port := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	if port == "" {
		port = "587"
	}
	user := strings.TrimSpace(os.Getenv("SMTP_USER"))
	pass := os.Getenv("SMTP_PASS")
	from := strings.TrimSpace(os.Getenv("SMTP_FROM"))
	if from == "" {
		from = user
	}
	var auth smtp.Auth
	if user != "" {
		auth = smtp.PlainAuth("", user, pass, host)
	}
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: BangBang Verification Code\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nMa xac nhan dang ky BangBang cua ban la: %s (hieu luc 10 phut).\r\n", from, to, code)
	return smtp.SendMail(host+":"+port, auth, from, []string{to}, []byte(msg))
}

// --- POST /api/register/email-code ---
func (h *RegisterHandler) handleEmailCode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "Dữ liệu không hợp lệ.", "code": "PARSE",
		})
		return
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(req.Email))
	if err != nil || addr.Address == "" {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok": false, "error": "Địa chỉ email không hợp lệ.", "code": "EMAIL",
		})
		return
	}
	email := strings.ToLower(addr.Address)

	h.mu.Lock()
	if prev, ok := h.emailCodes[email]; ok {
		elapsed := time.Since(prev.CreatedAt)
		if elapsed < 60*time.Second {
			waitSec := int((60*time.Second - elapsed).Seconds()) + 1
			h.mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"ok": false, "error": fmt.Sprintf("Vui lòng đợi %d giây trước khi gửi lại mã.", waitSec), "code": "COOLDOWN", "resend": waitSec,
			})
			return
		}
	}
	code := randomDigits(6)
	h.emailCodes[email] = &EmailCodeEntry{
		Email:     email,
		Code:      code,
		CreatedAt: time.Now(),
	}
	h.mu.Unlock()

	if err := sendOTPEmail(email, code); err != nil {
		log.Printf("[register] SMTP send error to %s: %v", email, err)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok": false, "error": "Không thể gửi email xác nhận, vui lòng thử lại sau.", "code": "SMTP",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":     true,
		"to":     email,
		"ttl":    600,
		"resend": 60,
	})
}

// --- GET/POST /api/register/quiz-rooms ---
func (h *RegisterHandler) handleQuizRooms(w http.ResponseWriter, r *http.Request) {
	if !h.requireQuiz() {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":    false,
			"error": "Quiz không bắt buộc.",
			"code":  "QUIZ_OFF",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":     true,
		"levels": []string{"Dễ", "Vừa", "Khó"},
		"groups": []map[string]interface{}{
			{"g": "game", "tab": "LOẠN CHIẾN", "count": 3, "pass": 2},
			{"g": "hoc", "tab": "HỌC TẬP", "count": 3, "pass": 2},
		},
		"rooms": []map[string]interface{}{
			{"id": "tank", "n": "Chiến Xa & Kỹ Năng", "g": "game", "l": []int{3, 3, 3}},
			{"id": "mode", "n": "Chế Độ & Bản Đồ", "g": "game", "l": []int{3, 3, 3}},
			{"id": "math", "n": "Kiến Thức Chung", "g": "hoc", "l": []int{3, 3, 3}},
		},
		"on":   map[string]interface{}{},
		"full": map[string]interface{}{},
	})
}

// --- POST /api/register/quiz ---
func (h *RegisterHandler) handleQuiz(w http.ResponseWriter, r *http.Request) {
	if !h.requireQuiz() {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":    false,
			"error": "Quiz không bắt buộc.",
			"code":  "QUIZ_OFF",
		})
		return
	}
	var req struct {
		Room string `json:"room"`
		Lv   int    `json:"lv"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	var pool []quizQuestion
	for _, q := range registerQuizBank {
		if req.Room == "" || q.Room == req.Room {
			pool = append(pool, q)
		}
	}
	if len(pool) < 3 {
		pool = registerQuizBank
	}
	perm := mrand.Perm(len(pool))
	picked := make([]quizQuestion, 0, 3)
	for i := 0; i < 3 && i < len(perm); i++ {
		picked = append(picked, pool[perm[i]])
	}
	quizID := randomHex(16)
	h.mu.Lock()
	h.quizzes[quizID] = &quizSession{
		Room:      req.Room,
		Lv:        req.Lv,
		Questions: picked,
		CreatedAt: time.Now(),
	}
	h.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":    true,
		"id":    quizID,
		"room":  req.Room,
		"lv":    req.Lv,
		"pass":  2,
		"items": picked,
	})
}

// --- POST /api/register/quiz-check ---
func (h *RegisterHandler) handleQuizCheck(w http.ResponseWriter, r *http.Request) {
	if !h.requireQuiz() {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":    false,
			"error": "Quiz không bắt buộc.",
			"code":  "QUIZ_OFF",
		})
		return
	}
	var req struct {
		ID      string `json:"id"`
		QuizID  string `json:"quizId"`
		Answers []int  `json:"answers"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "Dữ liệu không hợp lệ.", "code": "PARSE",
		})
		return
	}
	qid := req.ID
	if qid == "" {
		qid = req.QuizID
	}

	h.mu.Lock()
	sess, ok := h.quizzes[qid]
	if ok {
		delete(h.quizzes, qid)
	}
	h.mu.Unlock()

	if !ok || time.Since(sess.CreatedAt) > 10*time.Minute {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok": false, "error": "Bài kiểm tra đã hết hạn, hãy tải lại.", "code": "QUIZ_EXPIRED", "renew": true,
		})
		return
	}

	score := 0
	for i, q := range sess.Questions {
		if i < len(req.Answers) && req.Answers[i] == q.Answer {
			score++
		}
	}

	need := 2
	if len(sess.Questions) < need {
		need = len(sess.Questions)
	}
	passed := score >= need
	token := ""
	if passed {
		token = randomHex(32)
		h.mu.Lock()
		h.quizTokens[token] = time.Now()
		h.mu.Unlock()
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":    true,
		"pass":  passed,
		"score": score,
		"need":  need,
		"total": len(sess.Questions),
		"token": token,
	})
}

// --- POST /api/register ---
func (h *RegisterHandler) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Username  string `json:"username"`
		Password  string `json:"password"`
		Email     string `json:"email"`
		EmailCode string `json:"emailCode"`
		CaptchaID string `json:"captchaId"`
		Captcha   string `json:"captcha"`
		QuizToken string `json:"quizToken"`
		RegCode   string `json:"regCode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"ok": false, "error": "Dữ liệu không hợp lệ.", "code": "PARSE",
		})
		return
	}

	// Validate username
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 3 || len(req.Username) > 20 {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok": false, "error": "Tên đăng nhập phải từ 3-20 ký tự.", "code": "USERNAME",
		})
		return
	}

	// Validate password
	if len(req.Password) < 4 || len(req.Password) > 32 {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok": false, "error": "Mật khẩu phải từ 4-32 ký tự.", "code": "PASSWORD",
		})
		return
	}

	// Verify captcha
	h.mu.Lock()
	entry, exists := h.captchas[req.CaptchaID]
	if exists {
		delete(h.captchas, req.CaptchaID) // one-time use
	}
	h.mu.Unlock()

	if !exists || time.Since(entry.CreatedAt) > 5*time.Minute {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok": false, "error": "Captcha hết hạn, hãy tải lại.", "code": "CAPTCHA", "renew": true,
		})
		return
	}

	if !strings.EqualFold(entry.Code, strings.TrimSpace(req.Captcha)) {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok": false, "error": "Mã captcha không đúng.", "code": "CAPTCHA", "renew": true,
		})
		return
	}

	// Verify email OTP if required
	if h.requireEmail() {
		email := strings.ToLower(strings.TrimSpace(req.Email))
		code := strings.TrimSpace(req.EmailCode)
		h.mu.Lock()
		ec, ok := h.emailCodes[email]
		if !ok || time.Since(ec.CreatedAt) > 10*time.Minute {
			if ok {
				delete(h.emailCodes, email)
			}
			h.mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"ok": false, "error": "Mã xác nhận email không tồn tại hoặc đã hết hạn.", "code": "EMAIL_CODE",
			})
			return
		}
		if ec.Attempts >= 5 {
			delete(h.emailCodes, email)
			h.mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"ok": false, "error": "Nhập sai mã email quá nhiều lần, vui lòng gửi lại mã mới.", "code": "EMAIL_CODE",
			})
			return
		}
		if ec.Code != code {
			ec.Attempts++
			h.mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"ok": false, "error": "Mã xác nhận email không đúng.", "code": "EMAIL_CODE",
			})
			return
		}
		delete(h.emailCodes, email)
		h.mu.Unlock()
	}

	// Verify quiz token if required
	if h.requireQuiz() {
		tok := strings.TrimSpace(req.QuizToken)
		h.mu.Lock()
		ts, ok := h.quizTokens[tok]
		if ok {
			delete(h.quizTokens, tok)
		}
		h.mu.Unlock()
		if !ok || time.Since(ts) > 15*time.Minute {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"ok": false, "error": "Bạn cần hoàn thành bài kiểm tra kiến thức trước khi đăng ký.", "code": "QUIZ",
			})
			return
		}
	}

	// Check if username already exists
	if h.Store.GetUser(req.Username) != nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok": false, "error": "Tên đăng nhập đã tồn tại.", "code": "DUPLICATE", "renew": true,
		})
		return
	}

	// Register
	char, err := h.Store.Register(req.Username, req.Password)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok": false, "error": err.Error(), "code": "REGISTER", "renew": true,
		})
		return
	}

	log.Printf("[register] account created: user=%s charID=%d", char.Name, char.CharID)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":       true,
		"username": char.Name,
	})
}

// ========== Captcha Image Generator ==========

// Font: simple 5x7 pixel font for uppercase letters and digits.
var pixelFont = map[rune][]string{
	'0': {"01110", "10011", "10101", "10101", "10101", "11001", "01110"},
	'1': {"00100", "01100", "10100", "00100", "00100", "00100", "11111"},
	'2': {"01110", "10001", "00001", "00110", "01000", "10000", "11111"},
	'3': {"01110", "10001", "00001", "00110", "00001", "10001", "01110"},
	'4': {"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	'5': {"11111", "10000", "11110", "00001", "00001", "10001", "01110"},
	'6': {"01110", "10000", "10000", "11110", "10001", "10001", "01110"},
	'7': {"11111", "00001", "00010", "00100", "01000", "01000", "01000"},
	'8': {"01110", "10001", "10001", "01110", "10001", "10001", "01110"},
	'9': {"01110", "10001", "10001", "01111", "00001", "00001", "01110"},
}

func generateCaptchaImage(code string, width, height int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	// Background: dark gradient
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r := uint8(25 + mrand.Intn(15))
			g := uint8(30 + mrand.Intn(15))
			b := uint8(45 + mrand.Intn(15))
			img.Set(x, y, color.RGBA{r, g, b, 255})
		}
	}

	// Noise dots
	for i := 0; i < width*height/8; i++ {
		x := mrand.Intn(width)
		y := mrand.Intn(height)
		c := uint8(60 + mrand.Intn(80))
		img.Set(x, y, color.RGBA{c, c, c, 255})
	}

	// Noise lines
	for i := 0; i < 4; i++ {
		x1 := mrand.Intn(width)
		y1 := mrand.Intn(height)
		x2 := mrand.Intn(width)
		y2 := mrand.Intn(height)
		lineColor := color.RGBA{
			uint8(40 + mrand.Intn(60)),
			uint8(50 + mrand.Intn(60)),
			uint8(70 + mrand.Intn(60)),
			255,
		}
		drawLine(img, x1, y1, x2, y2, lineColor)
	}

	// Draw each character with scale and random offset
	scale := 4
	charWidth := 5 * scale
	totalWidth := len(code) * (charWidth + scale)
	startX := (width - totalWidth) / 2
	startY := (height - 7*scale) / 2

	colors := []color.RGBA{
		{255, 120, 80, 255},   // orange
		{80, 220, 120, 255},   // green
		{100, 180, 255, 255},  // blue
		{255, 220, 80, 255},   // yellow
		{220, 130, 255, 255},  // purple
		{255, 100, 150, 255},  // pink
		{80, 255, 220, 255},   // cyan
	}

	for i, ch := range code {
		glyph, ok := pixelFont[ch]
		if !ok {
			continue
		}

		charColor := colors[i%len(colors)]
		offsetY := mrand.Intn(10) - 5
		offsetX := mrand.Intn(6) - 3

		for row := 0; row < 7; row++ {
			for col := 0; col < 5; col++ {
				if glyph[row][col] == '1' {
					px := startX + i*(charWidth+scale) + col*scale + offsetX
					py := startY + row*scale + offsetY
					// Draw scaled pixel with slight variation
					for dy := 0; dy < scale; dy++ {
						for dx := 0; dx < scale; dx++ {
							if px+dx >= 0 && px+dx < width && py+dy >= 0 && py+dy < height {
								// Add slight color variation for anti-alias look
								cr := clampU8(int(charColor.R) + mrand.Intn(30) - 15)
								cg := clampU8(int(charColor.G) + mrand.Intn(30) - 15)
								cb := clampU8(int(charColor.B) + mrand.Intn(30) - 15)
								img.Set(px+dx, py+dy, color.RGBA{cr, cg, cb, 255})
							}
						}
					}
				}
			}
		}
	}

	// More noise on top
	for i := 0; i < width*height/12; i++ {
		x := mrand.Intn(width)
		y := mrand.Intn(height)
		c := uint8(50 + mrand.Intn(60))
		img.Set(x, y, color.RGBA{c, c, c, 120})
	}

	return img
}

func drawLine(img *image.RGBA, x1, y1, x2, y2 int, c color.RGBA) {
	dx := abs(x2 - x1)
	dy := abs(y2 - y1)
	sx, sy := 1, 1
	if x1 > x2 { sx = -1 }
	if y1 > y2 { sy = -1 }
	err := dx - dy

	for {
		if x1 >= 0 && x1 < img.Rect.Max.X && y1 >= 0 && y1 < img.Rect.Max.Y {
			img.Set(x1, y1, c)
			// Thicker line
			if x1+1 < img.Rect.Max.X {
				img.Set(x1+1, y1, c)
			}
		}
		if x1 == x2 && y1 == y2 { break }
		e2 := 2 * err
		if e2 > -dy { err -= dy; x1 += sx }
		if e2 < dx { err += dx; y1 += sy }
	}
}

func abs(x int) int {
	if x < 0 { return -x }
	return x
}

func clampU8(v int) uint8 {
	if v < 0 { return 0 }
	if v > 255 { return 255 }
	return uint8(v)
}

// randomDigits generates a random numeric string of given length.
func randomDigits(length int) string {
	result := make([]byte, length)
	for i := range result {
		n, _ := rand.Int(rand.Reader, big.NewInt(10))
		result[i] = '0' + byte(n.Int64())
	}
	return string(result)
}

func randomHex(length int) string {
	b := make([]byte, length/2)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}
