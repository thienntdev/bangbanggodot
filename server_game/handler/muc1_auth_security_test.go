package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bangbang-server/game"
)

func TestAuthHandler_LoginAndResumeToken(t *testing.T) {
	store := game.NewStore()
	h := &AuthHandler{Store: store}

	// 1. Normal login issues a 48-char resumeToken (client resume_shape requires 40..64)
	loginBody := []byte(`{"username":"test_resume_u1","password":"secret123"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/auth", bytes.NewReader(loginBody))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200", rec.Code)
	}
	var loginResp authResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &loginResp); err != nil {
		t.Fatalf("unmarshal login resp: %v", err)
	}
	if !loginResp.OK || loginResp.AuthToken == "" {
		t.Fatalf("expected OK login response, got %+v", loginResp)
	}
	if len(loginResp.ResumeToken) < 40 || len(loginResp.ResumeToken) > 64 {
		t.Fatalf("resumeToken len = %d, want [40..64]", len(loginResp.ResumeToken))
	}

	// 2. Resume with issued token succeeds
	resumeBody, _ := json.Marshal(map[string]string{"resume": loginResp.ResumeToken})
	req2 := httptest.NewRequest(http.MethodPost, "/api/auth", bytes.NewReader(resumeBody))
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("resume status = %d, want 200", rec2.Code)
	}
	var resumeResp authResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &resumeResp); err != nil {
		t.Fatalf("unmarshal resume resp: %v", err)
	}
	if !resumeResp.OK || resumeResp.AuthToken == "" || len(resumeResp.ResumeToken) < 40 {
		t.Fatalf("expected valid resume response, got %+v", resumeResp)
	}

	// 3. Invalid resume token returns 401 RESUME
	badBody := []byte(`{"resume":"invalid_ticket_token_1234567890123456789012345"}`)
	req3 := httptest.NewRequest(http.MethodPost, "/api/auth", bytes.NewReader(badBody))
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)

	if rec3.Code != http.StatusUnauthorized {
		t.Fatalf("bad resume status = %d, want 401", rec3.Code)
	}
	var badResp authResponse
	_ = json.Unmarshal(rec3.Body.Bytes(), &badResp)
	if badResp.OK || badResp.Code != "RESUME" {
		t.Fatalf("expected RESUME error, got %+v", badResp)
	}

	// 4. Resume token survives simulated server restart (fresh AuthHandler backed by Store)
	hRestarted := &AuthHandler{Store: store}
	restartBody, _ := json.Marshal(map[string]string{"resume": resumeResp.ResumeToken})
	req4 := httptest.NewRequest(http.MethodPost, "/api/auth", bytes.NewReader(restartBody))
	rec4 := httptest.NewRecorder()
	hRestarted.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusOK {
		t.Fatalf("restarted resume status = %d, want 200", rec4.Code)
	}
}

func TestStore_ProtectPwdAndGMCommands(t *testing.T) {
	store := game.NewStore()
	gmChar, err := store.Register("gm_tester", "pass123")
	if err != nil {
		t.Fatalf("register gm: %v", err)
	}
	targetChar, err := store.Register("target_player", "pass123")
	if err != nil {
		t.Fatalf("register target: %v", err)
	}

	// ProtectPwd lifecycle
	if has, _ := store.GetProtectPwdInfo(targetChar.CharID); has != 0 {
		t.Fatalf("expected no protect pwd initially")
	}
	if !store.SetProtectPwd(targetChar.CharID, "123456") {
		t.Fatalf("SetProtectPwd failed")
	}
	if !store.VerifyProtectPwd(targetChar.CharID, "123456") || store.VerifyProtectPwd(targetChar.CharID, "wrong") {
		t.Fatalf("VerifyProtectPwd mismatch")
	}
	if !store.ChangeProtectPwd(targetChar.CharID, "123456", "654321") {
		t.Fatalf("ChangeProtectPwd failed")
	}
	if !store.VerifyProtectPwd(targetChar.CharID, "654321") {
		t.Fatalf("VerifyProtectPwd after change failed")
	}
	ticket, ok := store.RequestDeleteProtectPwd(targetChar.CharID)
	if !ok || ticket == 0 {
		t.Fatalf("RequestDeleteProtectPwd failed")
	}
	if !store.CancelDeleteProtectPwd(targetChar.CharID) {
		t.Fatalf("CancelDeleteProtectPwd failed")
	}
	if has, delT := store.GetProtectPwdInfo(targetChar.CharID); has != 1 || delT != 0 {
		t.Fatalf("expected has=1, delT=0, got %d, %d", has, delT)
	}

	// Non-GM rejected
	if _, ok := store.ApplyGMCommand(gmChar.CharID, "banchat -n target_player -t 1"); ok {
		t.Fatalf("expected non-GM command to be rejected")
	}

	// Grant GM level & test banchat / banaccount
	gmChar.GmLevel = 1
	if _, ok := store.ApplyGMCommand(gmChar.CharID, "banchat -n target_player -t 3"); !ok {
		t.Fatalf("GM banchat failed")
	}
	if !store.IsMuted(targetChar.CharID) {
		t.Fatalf("expected target to be muted")
	}
	if _, ok := store.ApplyGMCommand(gmChar.CharID, "banaccount -n target_player -t 7"); !ok {
		t.Fatalf("GM banaccount failed")
	}
	if u := store.GetUser("target_player"); u == nil || u.Status != 1 {
		t.Fatalf("expected target account status=1")
	}
}
