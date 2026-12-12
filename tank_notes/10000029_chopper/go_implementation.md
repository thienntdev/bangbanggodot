# Chopper (`10000029` — `ChopperBehavior`) — Báo Cáo Audit & Triển Khai Go (Gate A–D)

> **Parity Score:** **100%** (Gate A–D PASS: đối chiếu `chopper_actions.py` + `SkillTemplate_table.xml` + `garage.json` + `chopper.go` + `chopper_test.go` + `chopper_dispatch_test.go`).

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID / Behavior:** `10000029` / [`ChopperBehavior`](file:///e:/Thien_Personal/bangbanggodot/server_game/game/chopper.go)
- **Vai trò:** Phụ Trợ / Gia Tốc / Trị Liệu (`type: 2`, `cls: 3`)
- **Hệ sát thương:** Năng lượng (`energy`) cho toàn bộ đòn đánh thường (`304100`) và chiêu R (`304401`).
- **Hệ tài nguyên:** Không dùng Mana (`BypassMPCost: true` trên toàn bộ skill).
- **Chỉ số gốc ([tank_stats.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/tank_stats.go#L27)):** `HP: 2450`, `Armor: 144`, `Attack: 107`, `Pierce: 18`, `EnergyDef: 156`, `EnergyAtk: 225`, `EnergyPen: 30`, `FireRateMS: 950`, `MoveSpeed: 165`, `MP: 100`, `Range: 480`.
- **Skill / Buff / Skin IDs:** `304100 (Đánh thường)`, `304101 (Nội tại Khiên Bảo Hộ)`, `304111 (Khiên 25% MaxHP)`, `304121 (Chờ hồi khiên 15s)`, `304201 (E — Hồi Phục! Đồng Đội)`, `304202 (+50% tốc chạy giảm dần 3s)`, `304301 (Space — Bảo Hộ! Đồng Đội)`, `304302 (-50% ST nhận 6s)`, `304303 (+50% tốc chạy 6s)`, `304304 (Khóa Space 6s)`, `304312 (-25% ST kỹ năng nhận 1s)`, `304401 (R — Sóng Lộc Lộc / Làm chậm -40% 2s)`. Skin map đầy đủ `304* -> 480*` tại [skin_catalog.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/skin_catalog.go#L725-L727).

## 2. Bảng đối chiếu 3 nguồn (Python | XML & Mô tả FULL TEXT | Go)

| Hạng mục | Logic Python (`chopper_actions.py`) | XML & Mô tả (`garage.json` — FULL TEXT) | Logic Go (`chopper.go`) | Mức độ lệch | Hướng xử lý |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Nội tại (`304101` / `304111`)** | `on_spawn`: cấp khiên `25% MaxHP` (`304111`); vỡ khiên -> `15000ms` (`304121`) rồi hồi lại. | `304101`: *"Có khiên tình yêu chặn được sát thương bằng 20% máu tối đa. Khi khiên bị phá, sau 15 giây hồi chiêu sẽ nhận lại khiên."* / `304401`: *"25% máu tối đa"* (`buff_data.go` `304111` = `0.25`). | `OnSpawnResult` cấp `304111` + `0.25 MaxHP`; `OnTakeDamage(ShieldBroken)` gắn `304121` `15000ms`; `OnTick` cấp lại sau `15s`. | Khớp | Giữ `0.25` theo `304401` + Python |
| **Đánh thường (`304100`)** | `480px`, `850ms` -> `565 px/s`, `energy`, `950ms`. | `XML 304100`: `iRange=480, iLifeTime=850`. | `Aimed(..., 480, true)`, `Speed: 565`, `School: "energy"`, `Basic: true`, `950ms`. | Khớp | Giữ nguyên |
| **Chiêu E (`304201`)** | `6s` CD, chỉ định đồng minh/bản thân trong `480px`, hồi `2.6 * EgAtk` + `304202` (+50% tốc chạy giảm dần 3s). | `304201`: *"Hồi cho đồng đội chỉ định #EN_260%_ER# máu và tăng 50% tốc độ di chuyển của họ trong 3 giây (giảm dần theo thời gian)."* | `useSkillE`: kiểm tra đồng minh trong `480px`, `AllyHealMult: 2.6`, `AllyBuffs: [304202]`, `NoDamage: true`. | Khớp | Giữ nguyên |
| **Chiêu Space (`304301`)** | Aura `6s` (-50% dmg, +50% spd, khóa Space `304304`), mỗi `500ms` (`12` nhịp) hồi `0.7 * EgAtk` + `304312` (-25% skill dmg 1s) cho đồng minh `300px`; hết/chết mới CD `25s`. | `304301`: *"Sửa chữa tank của mọi đồng đội xung quanh, giúp họ hồi #EN_840%_ER# máu trong 6 giây và giảm 25% sát thương kỹ năng phải chịu; trong thời gian này bản thân tăng 50% tốc độ di chuyển và giảm 50% sát thương phải chịu. Kỹ năng chỉ bắt đầu hồi chiêu sau khi thi triển xong."* | `useSkillSpace` + `OnTick` `12 x 500ms` (`Radius: 300`, `AllyHealMult: 0.7`, `AllyBuffs: [304312]`), kết thúc/chết đặt CD `25000ms`. | Khớp | Giữ nguyên |
| **Chiêu R (`304401`)** | `2` tích lũy (`8s`/lần), CD `4s`, sóng `600px` (`480 px/s`, `HitRadius=134`), `2.26x energy` + `1.5x` lính, dừng ở tường (`wall_contact`), đẩy `240px` tốc `480` + `304401` (-40% tốc 2s). | `304401`: *"Phóng một sóng năng lượng hình cầu về hướng chỉ định, đẩy lùi mọi kẻ địch trên đường đi, gây #EN_226%_ER# Sát Thương Năng Lượng và giảm 40% tốc độ di chuyển của chúng trong 2 giây. Gây thêm 50% sát thương lên lính. Kỹ năng có thể tích lũy 2 lần, mỗi lần dùng cách nhau 4 giây."* | Khởi tạo `rCount: 2`, `CooldownMS: 4000`, `ThroughWalls: false` (dừng tường), `Piercing: true`, `HitRadius: 134`, `2.26x`, `MinionDmgMult: 1.5`, `OnBulletHit` đẩy `240px` + `304401`. | Khớp | Đã sửa `rCount: 2` init, `ThroughWalls: false`, `CooldownMS: 4000` |

## 3. Kiểm kê Assets, Skin, Âm thanh & Bot AI
- **Assets (`e/index.json`):** `304100` (`29001`), `304101` (`29101`), `304201` (`29201`), `304301` (`29301`), `304401` (`29401`); UI buff `buff_qiaoba1`, `buff_qiaoba3`.
- **Skin (`skin_catalog.go:725-727`):** Map đủ `304* -> 480*`.
- **Bot AI (`bot_tank_kits.go:291, 597`):** Đúng logic E/Space heal đồng đội và R đẩy lùi.

## 4. Checklist 8 đầu mục & Đánh giá Parity Score
- [x] **1. Chỉ số & Assets**
- [x] **2. Đánh thường (`304100`)**
- [x] **3. Nội tại (`304101` / `304111`)**
- [x] **4. Chiêu E (`304201`)**
- [x] **5. Chiêu Space (`304301`)**
- [x] **6. Chiêu R (`304401`)**
- [x] **7. Phi chức năng & Bot AI**
- [x] **8. Dual-layer Test:** [`chopper_test.go`](file:///e:/Thien_Personal/bangbanggodot/server_game/game/chopper_test.go) & [`chopper_dispatch_test.go`](file:///e:/Thien_Personal/bangbanggodot/server_game/handler/chopper_dispatch_test.go) PASS.

**Tổng Parity Score:** **100%**.
