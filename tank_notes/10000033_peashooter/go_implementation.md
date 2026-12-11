# Pea Shooter (`10000033` — `PeaShooterBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã đối chiếu 3 nguồn `pea_actions.py` + `garage.json` + `peashooter.go` / `buff_data.go` / `handler_battle.go` + test xuyên tầng `peashooter_test.go` & `peashooter_dispatch_test.go`).

---

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID / Behavior:** `10000033` / [`PeaShooterBehavior`](../../server_game/game/peashooter.go)
- **Vai trò:** Xạ Thủ Bẫy Tự Trị Liệu (`type: 2`, `cls: 1`, `hard: 1`)
- **Hệ sát thương:** `energy`
- **Tài nguyên:** `200 MP` (`+5 MP/s` hồi tự nhiên + `+5 MP` trúng đạn thường + `+5 MP/500ms` Quang Hợp + `+25 MP` E/R trúng; Gatling tốn `10 MP/phát`)
- **Chỉ số gốc (`tank_stats.go`):** `HP: 2425`, `Armor: 144`, `Attack: 107`, `Pierce: 18`, `EnergyDef: 153`, `EnergyAtk: 266`, `EnergyPen: 30`, `FireRateMS: 500`, `MoveSpeed: 165`, `MP: 200`, `Range: 552`
- **Mã Skill / Buff / SceneItem:**
  - `307100` (Đánh thường `1.5x` energy, tốc `1050`) & `307321` (Đạn Gatling `1.5x` energy, tốc `700`, xuyên tường, giảm 75% ST công trình, `-10 MP/phát`)
  - `307101..307104` (Nội tại: `307121, 307122` Thị Huyết Chủng Tử `+5%/lớp` tối đa 10 lớp; `307131..307133` Quang Hợp sau 2.5s đứng yên: `+2.5% MaxHP` & `+5 MP` mỗi 500ms + ẩn thân `307132`)
  - `307201` (Hoa Ăn Thịt — E: tích lũy 2 lần, nạp `8s`; mọc `1s` -> `307211` `45s`, `72px`, `2.37x` energy, `50%` hút máu, `+25 MP`, trói `307231` `1.5s` + lộ diện/câm lặng `307232` `2s`)
  - `307301` / `307311` (Chế Độ Gatling — Space: `307301` khóa di chuyển, `307302` `+300%` tốc đánh, `307303` giảm `25%` sát thương nhận vào, `307304`, `307305` đổi Space -> `307311`, `307306` đổi đánh thường -> `307321`, `307303` SceneItem)
  - `307401` (Bom Anh Đào — R: gắn lên đồng minh/địch trong `480px`, sau `2s` nổ `144px` `2.78x` energy, `50%` hút máu, `+25 MP`, `307403` FX)
- **Skin (`skin_catalog.go`):** Đã map đầy đủ trong `skin_catalog.go`.

---

## 2. Bảng đối chiếu 3 nguồn (Python | XML & Mô tả FULL TEXT | Go)

| Hạng mục | Logic Python (`pea_actions.py`) | Mô tả chiêu (`garage.json` — FULL TEXT) | Logic Go (`peashooter.go` / `buff_data.go` / `handler_battle.go`) | Mức độ lệch | Hướng xử lý |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Chỉ số & Tài nguyên** | `MP = 200`, `+5 MP/s`, `+5 MP` trúng đạn thường, `+25 MP` E/R trúng, Gatling `-10 MP/phát` | `307401`: *"Có hệ năng lượng, năng lượng tối đa #COLOR_00ff00_200_END# điểm; đánh thường trúng mục tiêu hồi #COLOR_00ff00_5_END# điểm năng lượng, kỹ năng gây sát thương hồi #COLOR_00ff00_25_END# điểm."* | `tank_stats.go`: `HP 2425, EnergyAtk 266, MP 200, Range 552`; `ActorContext.MP`/`HasMP` truyền MP thực tế vào hành vi. | Khớp | Đã bổ sung `MP`/`HasMP` |
| **Nội tại (`307101`, Quang Hợp & Chủng Tử)** | Đứng yên `2.5s` vào Quang Hợp (`307131..307133`), mỗi `500ms` hồi `2.5% MaxHP` + `+5 MP`, ẩn thân; di chuyển/tấn công thoát ngay. Trúng đạn gắn `307121, 307122` (`+5%/lớp`, max 10, 2s). | `307101`: *"Tốc độ bay của đạn đánh thường tăng #COLOR_00ff00_50%_END#, sát thương đánh thường tăng #COLOR_00ff00_50%_END#. Khi kỹ năng 【E Hoa Ăn Thịt】 và 【Space - Bom Anh Đào】 gây sát thương lên kẻ địch, #COLOR_00ff00_50%_END# sát thương được chuyển thành máu cho Peashooter."* + `307401`: *"Quang hợp: khi Peashooter đứng yên quá #COLOR_00ff00_2,5_END# giây sẽ bắt đầu quang hợp, mỗi giây hồi #COLOR_00ff00_5%_END# máu và năng lượng, đồng thời vào trạng thái ẩn thân; di chuyển hoặc tấn công sẽ thoát trạng thái quang hợp."* | `OnTick` check đứng yên `2500ms`, hồi `2.5% MaxHP` + `+5 MP` mỗi `500ms`, gắn `307131..307133`; hủy ngay khi di chuyển/dùng chiêu/bật Gatling. `OnBulletHit` gắn `307121, 307122` (`Stacks: 0`). | Khớp | Giữ nguyên |
| **Đánh thường (`307100`) & Gatling (`307321`)** | `307100`: `1.5x energy`, tốc `1.5x` (`1050`), `550px`. `307321`: `1.5x energy`, tốc `1x` (`700`), `720px`, `through_walls=True`, `-10 MP/phát`; nếu `mp < 10` không cho bắn & thoát Gatling khi `mp == 0`. | `307301`: *"tầm bắn tăng #COLOR_00ff00_25%_END#, tốc độ bay của đạn tăng #COLOR_00ff00_50%_END#, tốc độ đánh tăng #COLOR_00ff00_300%_END#; đánh thường có thể xuyên qua vật cản nhưng không còn được năng lượng mà tiêu hao năng lượng, mỗi phát tiêu hao #COLOR_00ff00_10_END# điểm. Hết năng lượng sẽ tự thoát chế độ... sát thương gây lên công trình giảm 75%."* | `307100` (`550px`, tốc `1050`, `1.5x`), `307321` (`720px`, tốc `700`, `1.5x`, `ThroughWalls: true`, `StructureDmgMult: 0.25`, `MPGain: -10` qua `handler_battle.go`). Nếu `ctx.HasMP && ctx.MP < 10` -> tự thoát Gatling. | Khớp | Đã bổ sung auto-exit khi hết MP |
| **E — Hoa Ăn Thịt (`307201`)** | `2` tích trữ (`8s`/lần), `HasCount/Count/NextChargeMS`, tầm `360px`, `1s` mọc -> `45s` (`72px`), `1.57x` (Python) / **`2.37x`** (`garage.json`), `50%` hút máu, `+25 MP`, `307231` (`1.5s`) + `307232` (`2s`). | `307201`: *"Trồng một cây hoa ăn thịt, cắn kẻ địch đầu tiên đi vào phạm vi, gây #EN_237%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# và giam cầm nó #COLOR_00ff00_1,5 giây_END#. Mục tiêu tàng hình hoặc ẩn thân bị cắn sẽ lộ diện #COLOR_00ff00_2 giây_END#. Hoa ăn thịt tự héo sau #COLOR_00ff00_45 giây_END#; héo ngay sau khi tấn công kẻ địch. Kỹ năng có thể tích lũy #COLOR_00ff00_2_END# lần."* | Đã bổ sung `OnSpawnResult`, `HasCount/Count/NextChargeMS` khi cast & nạp lại trong `OnTick`; sửa `307231` trong `buff_data.go` thành **`1500ms`**; giữ `2.37x` energy + `0.5` lifesteal + `+25 MP`. | Khớp | Đã sửa charge & `307231` 1500ms |
| **Space — Chế Độ Gatling (`307301` / `307311`)** | Yêu cầu `mp >= 10`, CD `20s`, bật `307301..307306`, đổi slot `0 -> 307321`, slot `2 -> 307311` (`end = 0`). Bấm lại hoặc hết MP -> `_end_gatling` giữ nguyên CD còn lại. | `307301`: *"Peashooter bật chế độ súng máy Gatling: không thể di chuyển nhưng sát thương phải chịu giảm #COLOR_00ff00_25%_END# ... Hết năng lượng sẽ tự thoát chế độ; có thể thi triển lại để thoát chế độ."* | Yêu cầu `ctx.MP >= 10`; `DamageReducePct: 0.25` và sửa `307303` trong `buff_data.go` thành **`0.25`**; `SlotOnCD` guard ngoại trừ khi đang Gatling; tắt giữ CD (`PreserveCooldown: true`) và tự thoát khi `MP <= 0` hoặc `< 10` lúc bắn. | Khớp | Đã sửa `307303` `0.25` & auto-exit |
| **R — Bom Anh Đào (`307401`)** | `10s` CD, gắn `307401` lên đồng minh/địch trong `480px`, sau `2s` nổ `144px` theo vị trí người mang (`2.78x` energy, `50%` hút máu, `+25 MP`, `307403`); hủy nếu người mang chết. | `307401`: *"Đặt một quả bom anh đào lên kẻ địch hoặc đồng đội; sau #COLOR_00ff00_2 giây_END# phát nổ, gây #EN_278%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mọi kẻ địch trong phạm vi."* | `480px`, tìm đồng minh/địch gần tâm ngắm nhất (`96px`), theo dõi tọa độ sống của `carrierID` mỗi tick trong `OnTick`, nổ `144px` `2.78x` `Lifesteal: 0.5`, `+25 MP`, hủy nếu carrier chết. | Khớp | Giữ nguyên |

---

## 3. Kiểm kê Assets, Âm thanh, Skin & Bot AI
- **Skill / Bullet (`a/e/index.json`):** `307100` (`{'b': 440}`), `307201` (`{'s': 441}`), `307321` (`{'b': 440}`) -> dùng đủ.
- **Buffs (`a/e/index.json`):** `307231`, `307232`, `307301`, `307305`, `307306`, `307401`, `307403` -> dùng đủ.
- **SceneItems (`a/e/index.json`):** `307201` (`shirenhua_blow1`), `307211` (`icon/shirenhua`, `remove/sceneItem_shirenhua_blow`), `307303` (`si_wandou01`) -> dùng đủ.
- **Âm thanh (`a/s/f/`):** `wandou2_1.mp3`, `wandou2_2.mp3`, `wandou_fly.mp3`.
- **Bot AI (`bot_tank_kits.go`):** `case 10000033` (`L1306-1325`) bật/tắt Gatling đúng theo buff `307301` & mức MP.

---

## 4. Checklist 8 đầu mục & Tiến độ
- [x] **1. Chỉ số & Assets:** `tank_stats.go`, `tank_skills.go`, `skill_effect_data.go`, `buff_data.go` (`307231 = 1500ms`, `307303 = 0.25`), `skin_catalog.go`.
- [x] **2. Đánh thường (`307100` & `307321`):** `1.5x` energy, `307321` tốc `700`, `ThroughWalls: true`, `StructureDmgMult: 0.25`, `-10 MP`, auto-exit khi `< 10 MP`.
- [x] **3. Nội tại Quang Hợp & Chủng Tử:** Đứng yên `2.5s` hồi `2.5% HP + 5 MP / 500ms`, hủy khi di chuyển/bắn/Gatling; `307121/307122` `+5%/lớp` tối đa 10 lớp.
- [x] **4. Chiêu E (`307201` -> `307211`):** `OnSpawnResult` + `HasCount/Count/NextChargeMS` khi dùng & nạp lại; `2.37x` energy, `0.5` lifesteal, `+25 MP`, `307231` `1.5s`, `307232` `2s`.
- [x] **5. Chiêu Space (`307301` -> `307311`):** Check `MP >= 10`, `25%` DR, `PreserveCooldown: true` khi tắt, auto-exit khi `MP <= 0` hoặc `< 10` lúc bắn.
- [x] **6. Chiêu R (`307401`):** Tracking vị trí carrier sống, nổ `144px` `2.78x` energy, `0.5` lifesteal, `+25 MP`.
- [x] **7. Phi chức năng & Bot AI:** `OnTakeDamage` (`ctx.Killed`) dọn bẫy/bom/Gatling/Quang Hợp; `bot_tank_kits.go` dùng đúng `307301`.
- [x] **8. Dual-layer Test:** [`peashooter_test.go`](../../server_game/game/peashooter_test.go) & [`peashooter_dispatch_test.go`](../../server_game/handler/peashooter_dispatch_test.go) PASS (`go test -count=1 ./...`).
