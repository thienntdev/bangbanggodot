# Dark Knight (`10000030` — `DarkKnightBehavior`) — Báo Cáo Audit & Triển Khai Go (Gate A–D)

> **Parity Score:** **100%** (Gate A–D PASS: đối chiếu `darkknight_actions.py` + `SkillTemplate_table.xml` + `garage.json` + `darkknight.go` + `buff_system.go` + `darkknight_test.go` + `darkknight_dispatch_test.go`).

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID / Behavior:** `10000030` / [`DarkKnightBehavior`](file:///e:/Thien_Personal/bangbanggodot/server_game/game/darkknight.go)
- **Hệ sát thương:** Vật lý (`physical`) toàn bộ. **Tài nguyên:** Không dùng Mana (`BypassMPCost: true`).
- **Chỉ số gốc ([tank_stats.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/tank_stats.go#L28)):** `HP: 2225`, `Armor: 158`, `Attack: 254`, `Pierce: 32`, `EnergyDef: 131`, `EnergyAtk: 107`, `EnergyPen: 18`, `FireRateMS: 500`, `MoveSpeed: 170`, `MP: 100`, `Range: 552`.
- **Skins ([skin_catalog.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/skin_catalog.go#L443-L445,L706-L708)):** Map đủ `305* -> 401*` và `305* -> 476*`.

## 2. Bảng đối chiếu 3 nguồn (Python | XML & Mô tả FULL TEXT | Go)

| Hạng mục | Logic Python (`darkknight_actions.py`) | XML & Mô tả (`garage.json` — FULL TEXT) | Logic Go (`darkknight.go` + `buff_system.go`) | Mức độ lệch | Hướng xử lý |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Nội tại (`305101`) & Đánh thường (`305100`)** | `+50%` tốc đạn (`1243 px/s`), `1.5x` ST đánh thường; trúng đích gắn độc `305100/101/102` (`1%/2%/3% MaxHP/s` vật lý trong `3s`) + `305112` (`-30%` hồi máu `3s`). | `305101`: *"Tốc độ bay của đạn đánh thường tăng 50%, sát thương đánh thường tăng 50%. Đánh thường trúng địch gây thêm sát thương liên tục bằng 1% máu tối đa của mục tiêu thành Sát Thương Vật Lý, đồng thời hồi máu và lá chắn mục tiêu nhận được giảm 10% trong 3 giây. Cộng dồn tối đa 3 lớp."* | `Speed: 1243`, `DamageMult: 1.5`, `FireIntervalMS` + `ExactCooldown: true`; `buff_system.go` tick `305100..305102` (`EffectType 60`) qua giáp vật lý + `305112`. | Khớp | Đã bật tick `305100..305102` & `FireIntervalMS` |
| **Chiêu E (`305201`)** | Tàng hình `5s` (`305201..305205`, `+25%` tốc chạy, bỏ qua giáp VL), cảnh báo `305221` mỗi `1s` trong `480px`; hết/đánh/mất máu/chết mới CD `8000ms`. | `305201`: *"Tàng hình trong 5 giây. Khi tàng hình, tốc độ di chuyển tăng 25% và đòn đánh bỏ qua 25% giáp Vật Lý của mục tiêu. Hồi chiêu chỉ bắt đầu khi tàng hình kết thúc."* | `CooldownMS: 5000, ExactCooldown: true`; `OnTick` phát `305221` (`SkipNPCs: true`); `breakStealthLocked` đặt CD `8000ms` (chịu CDR). | Khớp | Đã sửa `ExactCooldown` & `SkipNPCs` |
| **Chiêu Space (`305301`)** | Nón `240px, 90°` (`SkipStructures`), DoT `305301` (`0.9x` vật lý/s `5s`), `305313` chậm, `305314` giảm hồi máu, độc nội tại; nhảy lùi `192px` tốc `960`; CD `25s`. | `305301`: *"Gây sát thương liên tục cho kẻ địch trong khu vực hình quạt khi trượt về phía sau... Kỹ năng không có hiệu lực với công trình."* | `cone` `240px, 90°` (`SkipStructures: true, SkipNPCs: true`), nhảy lùi `192px` (`Speed: 960, MoveType: 4`), `buff_system.go` tick `305301` (`EffectType 40`, `0.9x` vật lý). | Khớp | Đã bật tick `EffectType 40` qua giáp |
| **Chiêu R (`305401` -> `305411`)** | Channel `1s`, CD `6s`, phóng `5` phi tiêu `305411` (`200ms`/viên, `857 px/s`, `Piercing`, `PierceDecay: 0.5`, `ThroughWalls`, `Basic`), `250ms` đầu miễn CC, sau `250ms` trúng CC thì ngắt R. | `305401`: *"Liên tục phóng 5 phi tiêu dơi xuyên mục tiêu theo hướng chỉ định, mỗi chiếc gây #PH_100%_IC# Sát Thương Vật Lý; sát thương giảm 50% sau mỗi mục tiêu bị xuyên qua. Trong lúc phóng, bản thân vẫn di chuyển được và tăng 50% tốc độ di chuyển..."* | `5` phi tiêu mỗi `200ms`, `Speed: 857`, `PierceDecay: 0.5`, `ThroughWalls: true`, `Basic: true`, `OnTakeDamage` kiểm tra `ctx.Controlled` sau `250ms` ngắt R + `SkillStopEvent(305401)`. | Khớp | Đã bổ sung CC ngắt R sau `250ms` |

## 3. Kiểm kê Assets, Skin & Bot AI
- **Assets (`e/index.json`):** `305100`/`305411` (`429`), `305201` (`401`), `305301` (`430`), `305401`.
- **Bot AI (`bot_tank_kits.go:377, 1097`):** Dùng đúng E tàng hình, Space nhảy lùi, R 5 phi tiêu.

## 4. Checklist 8 đầu mục & Đánh giá Parity Score
- [x] **1. Chỉ số & Assets**
- [x] **2. Đánh thường & Nội tại Độc (`305100..305102`, `305112`)**
- [x] **3. Chiêu E (`305201..305205`, `305221`)**
- [x] **4. Chiêu Space (`305301`, `305313`, `305314`)**
- [x] **5. Chiêu R (`305401` -> `305411`)**
- [x] **6. Phi chức năng, CC interrupt & Bot AI**
- [x] **7. Dual-layer Test:** [`darkknight_test.go`](file:///e:/Thien_Personal/bangbanggodot/server_game/game/darkknight_test.go) & [`darkknight_dispatch_test.go`](file:///e:/Thien_Personal/bangbanggodot/server_game/handler/darkknight_dispatch_test.go) PASS.

**Tổng Parity Score:** **100%**.
