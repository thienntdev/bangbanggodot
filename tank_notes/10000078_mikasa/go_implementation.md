# Mikasa (`10000078` — `MikasaBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã audit 3 nguồn `mikasa_actions.py` + `garage.json` + `mikasa.go` + test xuyên tầng `mikasa_test.go` & `mikasa_dispatch_test.go`).

## 1. Thông tin chung
- **TankID / Behavior:** `10000078` / [`MikasaBehavior`](../../server_game/game/mikasa.go)
- **Chỉ số gốc (`tank_stats.go:76`):** `HP: 2850`, `Armor: 167`, `Attack: 186`, `Pierce: 23`, `EnergyDef: 146`, `EnergyAtk: 107`, `EnergyPen: 18`, `FireRateMS: 900`, `MoveSpeed: 165`, `MP: 150`, `Range: 408`

## 2. Checklist 8 đầu mục & Sửa chuẩn
- [x] **1. Chỉ số & Assets:** `tank_stats.go:76`, `tank_skills.go:59` (`352201, 352301, 352101, 352401`).
- [x] **2. Đánh thường (`352100`):** `583 px/s`, `408px`, `physical`, `OnBulletHit` hồi `+5 MP`.
- [x] **3. Nội tại (`352101` — Ý Chí Hồng Liên):** `OnSpawnResult` cấp `352101` + `HasCount: 3` cho E/Space; bổ sung `InverseArmor` vào [`combat.go`](../../server_game/game/combat.go), [`battle_tick.go`](../../server_game/game/battle_tick.go) và [`battle_aoe.go`](../../server_game/game/battle_aoe.go) (`1 + armor / (K + armor)` cho đòn vật lý của Mikasa).
- [x] **4. Chiêu E (`352201` -> `352501`):** `HasCount`/`Count`/`NextChargeMS` + `OnTick` hồi stack mỗi `4000ms`; thêm `IgnoreActors: true` cho móc câu chỉ bám tường; `SlotOnCD` guard.
- [x] **5. Chiêu Space (`352301`):** `HasCount`/`Count`/`NextChargeMS` + `OnTick` hồi stack; `StructureDmgMult: 0.75` (giảm 25% sát thương lên công trình theo `garage.json`); `2.0x ForceCrit` khi đang bay; stack `352302` (+25%/tầng tối đa 3) + 50% hút máu.
- [x] **6. Chiêu R (`352401` — Nạp Đầy Cực Tốc):** Hỗ trợ slot `3, 10`; dùng được khi đang choáng (`handler_battle.go` `CanCastSlot`) + `CleanseCC`; **chỉ bắt đầu hồi chiêu `7000ms` sau khi khiên `352406` vỡ (`ShieldBroken`) hoặc hết hạn `4000ms`**; dọn `ready` + `reload` khi chết (`OnTakeDamage`).
- [x] **7. Phi chức năng & Bot AI:** `mu sync.Mutex`, `epoch` & `rReloadGen` guard.
- [x] **8. Dual-layer Test:** [`mikasa_test.go`](../../server_game/game/mikasa_test.go) & [`mikasa_dispatch_test.go`](../../server_game/handler/mikasa_dispatch_test.go) PASS.
