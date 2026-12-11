# Deadpool (`10000070` — `DeadpoolBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã audit 3 nguồn `deadpool_actions.py` + `garage.json` + `deadpool.go` + test xuyên tầng `deadpool_test.go` & `deadpool_dispatch_test.go`).

## 1. Thông tin chung
- **TankID / Behavior:** `10000070` / [`DeadpoolBehavior`](../../server_game/game/deadpool.go)
- **Hệ sát thương:** `physical` (E2 `25%` máu đã mất sát thương `true`) | **Tài nguyên:** Không dùng MP

## 2. Checklist 8 đầu mục & Sửa chuẩn
- [x] **1. Chỉ số & Assets:** `tank_stats.go`, `tank_skills.go` (`344201, 344301, 0, 344101`).
- [x] **2. Đánh thường (`344100`):** `336px`, `560 px/s`, `1.0x` physical.
- [x] **3. Nội tại & R (`344101` — Nhân Tố Tự Lành):** Hỗ trợ slot `3, 10`; cửa sổ `2000ms` cứu tử (`ctx.Rescued`) -> ẩn thân/bất tử `1000ms`, hồi `50%` MaxHP, cộng tầng `344111..344113` (tối đa 3), `DestroyOnExpire: true` cho `344107`; reset stack khi chết thật.
- [x] **4. Chiêu E (`344201` / `344202`):** E1 xuyên tường `1.85x` gắn dấu `344211` (`6s`); E2 kiểm tra mục tiêu mang dấu trong `600px` theo tọa độ live của `ctx.Actors`, `25%` máu đã mất sát thương `true` + giảm `50%` ST gây ra (`344207`), bảo toàn CD E1 (`PreserveCooldown: true`).
- [x] **5. Chiêu Space (`344301` — Song Nhận Đỏ Thẫm):** Khóa mục tiêu gần nhất `168px` nếu `targetID == 0`; `3.58x` + đẩy `480px`, sửa va chạm kẻ địch thứ cấp thành **`2.32x`** chuẩn `garage.json` (`344301`), va tường giữ `2.5x`.
- [x] **6. Phi chức năng:** `SlotOnCD` guard, `OnTakeDamage` (`ctx.Killed && !ctx.Rescued`) dọn dấu E2 + `SkillStopEvent` (`1583`).
- [x] **7. Bot AI:** `bot_tank_kits.go` dùng đúng bộ chiêu Deadpool.
- [x] **8. Dual-layer Test:** [`deadpool_test.go`](../../server_game/game/deadpool_test.go) & [`deadpool_dispatch_test.go`](../../server_game/handler/deadpool_dispatch_test.go) PASS.
