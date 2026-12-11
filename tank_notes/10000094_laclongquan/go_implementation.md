# Lạc Long Quân (`10000094` — `LacLongQuanBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã audit 3 nguồn `laclongquan_actions.py` + `garage.json` + `laclongquan.go` + test xuyên tầng `laclongquan_test.go` & `laclongquan_dispatch_test.go`).

## 1. Thông tin chung
- **TankID / Behavior:** `10000094` / [`LacLongQuanBehavior`](../../server_game/game/laclongquan.go)
- **Hệ sát thương:** `physical` | **Tài nguyên:** Không dùng MP

## 2. Checklist 8 đầu mục & Sửa chuẩn
- [x] **1. Chỉ số & Assets:** `tank_stats.go`, `tank_skills.go` (`387201, 387301, 387101, 387401`), khởi tạo `shieldActive: true`.
- [x] **2. Đánh thường (`387100` & `387311` Thủy Long):** Sửa splash `387311` ở `OnBulletHit` từ tâm `ctx.PosX/Y` `DamageMult: 0` -> **tâm mục tiêu `ctx.TargetX/Y` `144px` `1.5x` `ExcludeTargetID: targetID` `StructureDmgMult: 0.5`** + hồi 5% máu đã mất + tích tầng `387313/387314`.
- [x] **3. Nội tại (`387101` — Khiên nước):** Bổ sung `OnSpawnResult` cấp khiên `15% MaxHP` + buff `387101`; nổ khi vỡ (`2.31x` + `387105`) và tự tái tạo sau `15000ms`.
- [x] **4. Chiêu E (`387201` / `387231`):** Sửa E2 bảo toàn phần CD còn lại của E1 (`remCD` thay vì `0`), `PreserveCooldown: true` khi hết cửa sổ 2s, `StructureDmgMult: 0.5`.
- [x] **5. Chiêu Space (`387301` -> `387321` / `387331`):** Sửa CD Space 2 dùng phần còn lại `formUntilMS - now + 30000` (và `PreserveCooldown: true` lúc `lac_form_end` nếu đã dùng Space 2), sóng 1 (`2.16x` / `3.68x`) & sóng 2 (`2.16x` + hất tung `387339`).
- [x] **6. Chiêu R (`387401`):** Hỗ trợ slot `3, 10`; tự khóa mục tiêu gần nhất trong `192px` (`ctx.NearestEnemy`) hoặc `Aimed(192)`, `2.04x`, `StructureDmgMult: 0.5`, khiên `15% MaxHP` (`2000ms`).
- [x] **7. Phi chức năng:** `OnTakeDamage` (`ctx.Killed`) dọn E2 (`SlotSwap` + `remE1`) và Thủy Long (`SlotSwap` slot 0/2 + gỡ buff `387301..387304, 387318`).
- [x] **8. Dual-layer Test:** [`laclongquan_test.go`](../../server_game/game/laclongquan_test.go) & [`laclongquan_dispatch_test.go`](../../server_game/handler/laclongquan_dispatch_test.go) PASS.
