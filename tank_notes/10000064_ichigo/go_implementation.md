# Ichigo (`10000064` — `IchigoBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã audit 3 nguồn `ichigo_actions.py` + `garage.json` + `ichigo.go` + test xuyên tầng `ichigo_test.go` & `ichigo_dispatch_test.go`).

## 1. Thông tin chung
- **TankID / Behavior:** `10000064` / [`IchigoBehavior`](../../server_game/game/ichigo.go)
- **Hệ sát thương:** `physical` | **Tài nguyên:** `150 MP`

## 2. Checklist 8 đầu mục & Sửa chuẩn
- [x] **1. Chỉ số & Assets:** `tank_stats.go`, `tank_skills.go` (`339201, 339301, 339101, 339401`), khởi tạo `eCount: 3` trong `RegisterTankBehavior`.
- [x] **2. Đánh thường (`339100`, `339106` Bankai, `339121` Kiếm Áp):** Bổ sung vùng cuối `240..408px` của Kiếm Áp `339121` gây **`1.5x` (+50%) + hất tung `339122`**, hồi `100%` ATK máu + `15 MP`; `339106` splash `96px` có `ExcludeTargetID: targetID`.
- [x] **3. Nội tại (`339101, 339102`):** `OnSpawnResult` cấp `339101, 339102`; cộng dồn stack `339112, 339113, 339114` (`Stacks: 0`, tối đa 5, 5000ms) khi kỹ năng E/R/BkR/BkSp trúng địch.
- [x] **4. Chiêu E (`339201` Quỷ Ảnh Bộ):** Bổ sung `HasCount: true, Count, NextChargeMS` + `OnTick` hồi stack; `SlotOnCD` guard; `25%` DR 2s + `1.25x` + Ấn Tử Thần `339210`.
- [x] **5. Chiêu Space (`339301` Vạn Giải -> `339306` Hắc Lưu Đột Thứ):** Cast được khi đang bị khống chế để `CleanseCC` (`handler_battle.go` `CanCastSlot`); `339306` tự tìm địch gần nhất `600px`, sửa 4 nhát thành **`0.75x` * `2.0x` ForceCrit** + hất tung `339315` theo `garage.json`; `DestroyOnExpire: true` cho `339327`; trả `SlotSwap` khi hết 10s Bankai.
- [x] **6. Chiêu R (`339401` / `339305`):** Hỗ trợ slot `3, 10`; thêm **`ThroughWalls: true`** (`ichigo_actions.py:215`).
- [x] **7. Phi chức năng:** `OnTakeDamage` (`ctx.Killed`) dọn Bankai/Kiếm Áp/SlotSwap khi chết.
- [x] **8. Dual-layer Test:** [`ichigo_test.go`](../../server_game/game/ichigo_test.go) & [`ichigo_dispatch_test.go`](../../server_game/handler/ichigo_dispatch_test.go) PASS.
