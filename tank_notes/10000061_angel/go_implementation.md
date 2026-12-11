# Thiên Thần (`10000061` — `AngelBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã audit 3 nguồn `angel_actions.py` + `garage.json` + `angel.go` + test xuyên tầng `angel_test.go` & `angel_dispatch_test.go`).

## 1. Thông tin chung
- **TankID / Behavior:** `10000061` / [`AngelBehavior`](../../server_game/game/angel.go)
- **Hệ sát thương:** Dạng Thánh `energy`, Dạng Đọa `physical` (`1.25x`)

## 2. Checklist 8 đầu mục & Sửa chuẩn
- [x] **1. Chỉ số & Assets:** `tank_stats.go`, `tank_skills.go` (`336201, 336301, 336401, 336101`).
- [x] **2. Đánh thường (`336100` Thánh / `336500` Đọa):** `336100` (`336px`, `1.0x` energy), `336500` (`480px`, `1.25x` physical).
- [x] **3. Nội tại (`336401`):** `OnSpawnResult` cấp `336401` + `DamageReducePct: 0.25`.
- [x] **4. Chiêu E (`336201` Thánh / `336601` Đọa):** Bổ sung `OnBulletHit` cho `336211` **nảy tối đa 4 lần trong `336px`, mỗi lần giảm `20%`** (`1.78 * 0.8^index`) chuẩn `garage.json`; Đọa E (`336601`) bổ sung `SkillEvent{Ready: 0}` sau `500ms` tụ lực.
- [x] **5. Chiêu Space (`336301` Thánh / `336701` Đọa):** Sửa vùng đẩy Thánh Space thêm **`NoDamage: true`** (tránh gây sát thương giả); Đọa Space `216px`, `4.55 * 1.25x` + choáng `336702` 2s.
- [x] **6. Chiêu R (`336101` / `336501`):** Bổ sung `Skills` (`SkillEvent`) khi đổi dạng; `SlotOnCD` guard; reset CD E; swap đủ 4 slot + đồng bộ `336401` DR.
- [x] **7. Phi chức năng:** `OnTakeDamage` (`ctx.Killed`) dọn `pullPending` (`1583`), reset về dạng Thánh và trả `SlotSwap`.
- [x] **8. Dual-layer Test:** [`angel_test.go`](../../server_game/game/angel_test.go) & [`angel_dispatch_test.go`](../../server_game/handler/angel_dispatch_test.go) PASS.
