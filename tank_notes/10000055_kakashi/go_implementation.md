# Kakashi (`10000055` — `KakashiBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã audit 3 nguồn `kakashi_actions.py` + `garage.json` + `kakashi.go` + test xuyên tầng `kakashi_test.go` & `kakashi_dispatch_test.go`).

## 1. Thông tin chung
- **TankID / Behavior:** `10000055` / [`KakashiBehavior`](../../server_game/game/kakashi.go)
- **Hệ sát thương:** `energy` (Lôi Độn `330141` `true`) | **Tài nguyên:** `150 MP`

## 2. Checklist 8 đầu mục & Sửa chuẩn
- [x] **1. Chỉ số & Assets:** `tank_stats.go`, `tank_skills.go` (`330201, 330301, 330101, 330401`).
- [x] **2. Đánh thường (`330100` & `330141` Lôi Độn):** Sửa `330141` từ `energy` -> **`School: "true"`** (`100%` Sát Thương Chuẩn theo `garage.json`), `MoveType: 5`, `DestroyOnExpire: true` cho `330151`, đồng bộ `SlotSwap` slot 0 <-> `330141`.
- [x] **3. Nội tại (`330101..330103` — Thế Thân Thuật):** `OnSpawnResult` cấp `330101..330103`; sửa lỗi kiểm tra chí tử từ `ctx.Config.HP <= 0` (luôn false!) -> **`ctx.Killed || ctx.Rescued`**; `330122` dùng `Stacks: 0` để cộng dồn tối đa 5 lớp.
- [x] **4. Chiêu E (`330201`):** Gắn dấu `330202` + kích hoạt `330111` (`SlotSwap` sang `330141`).
- [x] **5. Chiêu Space (`330301` — Không Gian Kamui):** Thêm **`NoDamage: true`** cho vùng tick Kamui (`330304, 330305`), `DestroyOnExpire: true` cho `330303`, `SlotOnCD` guard ngoại trừ đóng Kamui sớm (`330311`), nổ cuối `3.39x` energy.
- [x] **6. Chiêu R (`330401`):** `1.75x` energy, đẩy lùi `72px`, phản đòn `330403` kích hoạt Thế Thân khi trúng sát thương kỹ năng, `Stacks: 0` cho `330122`.
- [x] **7. Phi chức năng:** `OnTakeDamage` (`ctx.Killed`) dọn `kamuiActive`, `thunderPending`, `SlotSwap` slot 0 & 2.
- [x] **8. Dual-layer Test:** [`kakashi_test.go`](../../server_game/game/kakashi_test.go) & [`kakashi_dispatch_test.go`](../../server_game/handler/kakashi_dispatch_test.go) PASS.
