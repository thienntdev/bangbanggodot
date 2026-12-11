# Superman (`10000053` — `SupermanBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã audit 3 nguồn `superman_actions.py` + `garage.json` + `superman.go` + test xuyên tầng `superman_test.go` & `superman_dispatch_test.go`).

## 1. Thông tin chung
- **TankID / Behavior:** `10000053` / [`SupermanBehavior`](../../server_game/game/superman.go)
- **Hệ sát thương:** `physical` | **Tài nguyên:** Không dùng MP | **R:** Không có chiêu R ở bộ gốc.

## 2. Checklist 8 đầu mục & Sửa chuẩn
- [x] **1. Chỉ số & Assets:** `tank_stats.go`, `tank_skills.go` (`328201, 328301, 328101, 328401`).
- [x] **2. Đánh thường (`328100`):** `336px`, `560 px/s`, `1.0x` physical.
- [x] **3. Nội tại (`328101` — Thân Thể Thép):** `OnSpawnResult` cấp `328131`; `OnTick` mỗi `1000ms` đếm tướng địch trong `408px` (tối đa 5) để cấp/gỡ bộ buff động `328101..328105`, `328111..328115`, `328121..328125` (`3..15%` ATK, `10..150%` Armor/EnergyDef).
- [x] **4. Chiêu E (`328201`):** `SlotOnCD` guard; `1.32x` + choáng `328222` + đẩy `72px`; xóa buff DR `328231..328234` cũ trước khi gắn cấp mới (`15%*c`, tối đa 60%).
- [x] **5. Chiêu Space (`328301`):** Khóa **kẻ địch gần nhất trong `240px`** (`ctx.NearestEnemy`) ném tới điểm đáp `528px` (`1.05x`), `DestroyOnExpire: true` cho `328311`, nổ `120px` `2.62x` + choáng `328306` sau `1000ms`.
- [x] **6. Chiêu R:** Không có chiêu R (`superman_actions.py:1`).
- [x] **7. Phi chức năng:** `mu sync.Mutex`, `SlotOnCD` guard, dọn sạch buff DR khi đổi cấp.
- [x] **8. Dual-layer Test:** [`superman_test.go`](../../server_game/game/superman_test.go) & [`superman_dispatch_test.go`](../../server_game/handler/superman_dispatch_test.go) PASS.
