package handler

import (
	"fmt"
	"math/rand"
	"net/http"
)

// RegisterMiniEventRoutes registers XML endpoints for all 15 lobby mini-events
// (fw, mb, db, on, bk, pn, ta, zp, fm, nv, tp, kd, pt, fp, dr).
func RegisterMiniEventRoutes(mux *http.ServeMux) {
	writeXML := func(w http.ResponseWriter, body string) {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?>` + body))
	}

	// 1. Vòng Quay Thần Tài (fw)
	mux.HandleFunc("/fortune-wheel.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<fortune_wheel ok="1" on="1" spins="3" free="1"/>`)
	})
	mux.HandleFunc("/fortune-wheel-spin.xml", func(w http.ResponseWriter, r *http.Request) {
		slot := rand.Intn(8) + 1
		writeXML(w, fmt.Sprintf(`<fortune_wheel ok="1" slot="%d" reward="500"/>`, slot))
	})

	// 2. Sổ Sứ Mệnh (mb)
	mux.HandleFunc("/mission-book.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<mission_book ok="1" on="1" level="1" exp="0" premium="0"/>`)
	})
	for _, p := range []string{"/mission-book-claim.xml", "/mission-book-buy.xml", "/mission-book-level.xml", "/mission-book-badge.xml"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			writeXML(w, `<mission_book ok="1" done="1"/>`)
		})
	}

	// 3. Cờ Xúc Xắc (db)
	mux.HandleFunc("/dice-board.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<dice_board ok="1" on="1" pos="0" rolls="5"/>`)
	})
	mux.HandleFunc("/dice-board-roll.xml", func(w http.ResponseWriter, r *http.Request) {
		d := rand.Intn(6) + 1
		writeXML(w, fmt.Sprintf(`<dice_board ok="1" dice="%d" pos="%d"/>`, d, d))
	})
	mux.HandleFunc("/dice-board-claim.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<dice_board ok="1" claimed="1"/>`)
	})

	// 4. Nối Hình Onet (on)
	mux.HandleFunc("/onet.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<onet ok="1" on="1" lives="3" best="0"/>`)
	})
	for _, p := range []string{"/onet-start.xml", "/onet-move.xml", "/onet-end.xml"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			writeXML(w, `<onet ok="1" score="100"/>`)
		})
	}

	// 5. Ngân Hàng Tiết Kiệm (bk)
	mux.HandleFunc("/savings-bank.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<savings_bank ok="1" on="1" balance="0"/>`)
	})
	for _, p := range []string{"/savings-bank-deposit.xml", "/savings-bank-care.xml", "/savings-bank-claim.xml", "/savings-bank-break.xml"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			writeXML(w, `<savings_bank ok="1" done="1"/>`)
		})
	}

	// 6. Đêm Bí Ngô (pn)
	mux.HandleFunc("/pumpkin-night.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<pumpkin_night ok="1" on="1" score="0"/>`)
	})
	for _, p := range []string{"/pumpkin-night-buy.xml", "/pumpkin-night-claim.xml"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			writeXML(w, `<pumpkin_night ok="1" done="1"/>`)
		})
	}

	// 7. Tri Ân (ta)
	mux.HandleFunc("/tri-an.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<tri_an ok="1" on="1" points="0"/>`)
	})
	for _, p := range []string{"/tri-an-claim.xml", "/tri-an-buy.xml", "/tri-an-offer.xml", "/tri-an-quiz.xml"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			writeXML(w, `<tri_an ok="1" done="1"/>`)
		})
	}

	// 8. Gói 0 Đồng (zp)
	mux.HandleFunc("/zero-pack.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<zero_pack ok="1" on="1"/>`)
	})
	for _, p := range []string{"/zero-pack-buy.xml", "/zero-pack-claim.xml"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			writeXML(w, `<zero_pack ok="1" done="1"/>`)
		})
	}

	// 9. Nông Trại (fm)
	mux.HandleFunc("/farm.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<farm ok="1" on="1" gold="0"/>`)
	})
	mux.HandleFunc("/farm-act.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<farm ok="1" done="1"/>`)
	})

	// 10. Noel / Cây Thông (nv)
	mux.HandleFunc("/noel.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<noel ok="1" on="1" level="1"/>`)
	})
	mux.HandleFunc("/noel-act.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<noel ok="1" done="1"/>`)
	})

	// 11. Cờ Tỷ Phú (tp)
	mux.HandleFunc("/ctp.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<ctp ok="1" on="1"/>`)
	})
	mux.HandleFunc("/ctp-act.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<ctp ok="1" done="1"/>`)
	})

	// 12. Cờ Vua / Kỳ Đài (kd)
	for _, p := range []string{"/chess.xml", "/chess-queue.xml", "/chess-invite.xml", "/chess-ai.xml", "/chess-answer.xml", "/chess-act.xml", "/chess-move.xml", "/chess-chat.xml"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			writeXML(w, `<chess ok="1" on="1"/>`)
		})
	}

	// 13. Bắn Pháo (pt)
	mux.HandleFunc("/cannon.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<cannon ok="1" on="1" shots="5"/>`)
	})
	for _, p := range []string{"/cannon-start.xml", "/cannon-shot.xml", "/cannon-end.xml"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			writeXML(w, `<cannon ok="1" score="100"/>`)
		})
	}

	// 14. Phượng Hoàng Bay (fp)
	mux.HandleFunc("/phoenix-flight.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<phoenix_flight ok="1" on="1"/>`)
	})
	for _, p := range []string{"/phoenix-flight-start.xml", "/phoenix-flight-end.xml"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			writeXML(w, `<phoenix_flight ok="1" score="100"/>`)
		})
	}

	// 15. Đua Vịt (dr)
	mux.HandleFunc("/duck-race.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<duck_race ok="1" on="1" round="1"/>`)
	})
	mux.HandleFunc("/duck-race-bet.xml", func(w http.ResponseWriter, r *http.Request) {
		writeXML(w, `<duck_race ok="1" bet="1"/>`)
	})
}
