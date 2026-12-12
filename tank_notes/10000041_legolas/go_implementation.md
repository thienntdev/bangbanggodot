# Báo cáo Parity Audit — Legolas (`10000041`)

## 1. Thông tin chung & Chỉ số cấu hình

- **TankID:** `10000041` — **Legolas** (`LegolasBehavior` / `LegolasActions`)
- **Phân loại:** Xạ Thủ Khống Chế Xuyên Thấu (`cls: 1`, `type: 1`, `hard: 2`)
- **Hệ sát thương:** Vật Lý (`physical`)
- **Danh sách SkillID & BuffID & ObjectID chính:**
  - `315100` (Đánh thường — Tinh Linh Vương Tử Phổ Công)
  - `315101` / `315102` / `315103` (1/2/3 tầng Ma Pháp Ấn Ký — 6s)
  - `315104` (Vụ nổ Ấn Ký tầng 3 — SceneItem `400ms`, bán kính `144px`, `2.0x` physical, `50%` hút máu)
  - `315112` (Hiệu ứng kích nổ Ấn Ký trên mục tiêu — `200ms`)
  - `315121` (Tinh Linh Chi Lực — `+30%` tốc chạy `1.5s`)
  - `315201` (Chiêu E — Sâm Lâm Chi Thỉ / Mũi Tên Rừng Xanh, 3 tích trữ `6s`, CD dùng `1s`, xuyên mục tiêu & xuyên tường, `2.01x` physical)
  - `315203` (Ấn ký Sâm Lâm Chi Thỉ — `5s`, trúng lần 2 đẩy lùi `72px` tốc độ `720px/s`)
  - `315301` (Chiêu Space — Cơn Thịnh Nộ Của Rừng / Sâm Lâm Chi Nộ, CD `25s`, xuyên tường, `4.37x` physical)
  - `315303` (Pháp trận khởi tạo — `200ms`) -> `315304` (Pháp trận trói chân — `2000ms`) -> `315305` (Trói chân — `750ms`/nhịp)
  - `315401` (Chiêu R — Mưa Tên Rừng Xanh, CD `10s`, tầm `600px`, gồng `200ms` + `315411`)
  - `315402` (Mở màn mưa tên — `500ms`) -> `315403` (Vùng mưa tên — `3000ms`, 4 nhịp mỗi `750ms`, `0.75x` physical + kích nổ ấn ký)
  - `315405` (Làm chậm `-50%` tốc chạy — `750ms`)
- **Skin hỗ trợ (`skin_catalog.go`):** `10251` (`405*`) và `10703` (`525*`).

| Chỉ số | XML / `garage.json` | Go (`tank_stats.go:39`) | Trạng thái |
|---|---:|---:|---|
| HP | 2275 (base `nAttr1=940` scaled) | 2275 | Khớp |
| Attack | 266 | 266 | Khớp |
| Pierce | 27 | 27 | Khớp |
| Armor | 132 | 132 | Khớp |
| EnergyAtk / EnergyDef | 0 / 108 | 0 / 108 | Khớp |

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Hạng mục / Nhánh | Mô tả chiêu FULL TEXT (`garage.json` & `SkillTemplate`) | Python (`legolas_actions.py`) & XML | Go (`server_game/game/legolas.go`) | Trạng thái |
|---|---|---|---|---|
| **Đánh thường (`315100`) & Bị động (`315401`)** | **SkillTemplate `315401`:** `普攻的子弹飞行速度提升#COLOR_00ff00_50%_END#，普通攻击造成的伤害提高#COLOR_00ff00_50%_END#。精灵王子普通攻击可穿透阻挡且命中将会给目标上#COLOR_00ff00_1_END#层魔法印记并使自身在#COLOR_00ff00_1.5_END#秒内移动速度增加#COLOR_00ff00_30%_END#...` <br> **garage.json `315401`:** `Bị động: Tốc độ bay của đạn đánh thường tăng 50%, sát thương đánh thường tăng 50%. Đánh thường của Legolas xuyên qua vật cản; khi trúng sẽ gắn 1 lớp Ấn Ma Pháp lên mục tiêu và giúp bản thân tăng 30% tốc độ di chuyển trong 1,5 giây. Dùng kỹ năng trúng mục tiêu mang Ấn Ma Pháp sẽ gây thêm sát thương; cộng dồn tối đa 3 lớp. 1 lớp Ấn Ma Pháp: gây thêm 50% Sát Thương Vật Lý. 2 lớp Ấn Ma Pháp: gây thêm 100% Sát Thương Vật Lý. 3 lớp Ấn Ma Pháp: gây thêm 200% Sát Thương Vật Lý lên mục tiêu và kẻ địch xung quanh; 50% sát thương do Ấn Ma Pháp gây ra chuyển thành máu cho Legolas.` | `shoot(315100, speed_multiplier=1.5, through_walls=True)`, `1.5x` physical, `HitRadius=36`; `on_bullet_hit`: stack `315101..315103` (6s) + self `315121` (1.5s). `_detonate`: tầng 1 `0.5x`, tầng 2 `1.0x` (đơn mục tiêu, `0.5` lifesteal), tầng 3 spawn `315104` (400ms) -> nổ `144px` `2.0x` (`0.5` lifesteal khi còn sống). | `legolas.go:180-198` (`ThroughWalls: true`, `Speed: 1243`, `DamageMult: 1.5`, `HitRadius: 36`), `legolas.go:275-299` (`315101..315103`, `315121`), `legolas.go:123-173` (`detonateAtLocked`: `TargetID: targetID` cho tầng 1/2, `markBlasts` 400ms `ExactCenter: true` `Radius: 144` `2.0x` cho tầng 3). | **Khớp 100%** |
| **Chiêu E (`315201`)** | **garage.json `315201`:** `["Mũi Tên Rừng Xanh", "Phóng mũi tên để tấn công kẻ địch theo đường thẳng", "Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_ffae0d_Vật Lý_END##ENTER#Vật thể bay: #COLOR_1bc38e_Có_END##ENTER##ENTER#Bắn một mũi tên xuyên qua kẻ địch, gây #PH_201%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END#. Trúng cùng một mục tiêu #COLOR_00ff00_2_END# lần liên tiếp trong #COLOR_00ff00_5 giây_END# sẽ đẩy lùi mục tiêu một đoạn ngắn.#ENTER##ENTER#Tích tối đa #COLOR_00ff00_3_END# lần, mỗi lần dùng cách nhau #COLOR_00ff00_1 giây_END#.", 6000]` | 3 tích trữ (`6000ms * CDR`), CD giữa các lần `1000ms`, `Piercing=True`, `through_walls=True`, `HitRadius=84` (`36+48`), `2.01x` physical. Trúng lần 1 gắn `315203` (5s); trúng lần 2 xóa `315203` và đẩy riêng `target` `72px` tốc độ `720px/s` theo hướng `flight['start'] -> target`. | `legolas.go:99-121` (`OnSpawnResult` gửi 3 charge), `legolas.go:200-228` (`HasCount/Count/NextChargeMS`, `Piercing`, `ThroughWalls`, `HitRadius: 84`, lưu `eStartX/Y`), `legolas.go:301-334` (`TargetID: targetID`, `PushDist: 72`, `PushSpeed: 720`, `PushMoveType: 3`), `legolas.go:365-391` (`OnTick` nạp charge + gửi `1572`). | **Khớp 100%** |
| **Chiêu Space (`315301`)** | **garage.json `315301`:** `["Cơn Thịnh Nộ Của Rừng", "Phóng mũi tên, gây sát thương cho đơn vị địch đầu tiên nó chạm vào và trói buộc các đơn vị địch gần đó.", "Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_ffae0d_Vật Lý_END##ENTER#Vật thể bay: #COLOR_1bc38e_Có_END##ENTER##ENTER#Bắn một mũi tên, gây #PH_437%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# lên kẻ địch đầu tiên trúng phải.#ENTER#Mũi tên trúng địch sẽ tạo ra vòng phép, trói mọi kẻ địch xung quanh, khiến chúng không thể di chuyển trong #COLOR_00ff00_2 giây_END#.", 25000]` | CD `25000ms`, `through_walls=True`, `HitRadius=84`, `4.37x` physical, kích nổ ấn ký. Tạo `315303` (`200ms`), sau `200ms` tạo `315304` (`2000ms`) và trói `315305` mỗi `750ms` (`750/750/500ms`) trong `144px` (`ExactCenter`). | `legolas.go:229-245` (`ThroughWalls`, `HitRadius: 84`, `4.37x`), `legolas.go:336-352` (`legRootStart` 200ms + `rootFields`), `legolas.go:433-485` (`legRootField` 2000ms sau 200ms, `ExactCenter: true` `Radius: 144` `NoDamage: true` gắn `315305` `min(750, rem)`). | **Khớp 100%** |
| **Chiêu R (`315401`)** | **garage.json `315401`:** `["Mưa Tên Rừng Xanh", "Gây sát thương và làm chậm trong khu vực được chỉ định", ..., "#COLOR_fff333_Chủ động_END#: Sau một nhịp ngắn, mưa tên trút xuống khu vực chỉ định, tấn công #COLOR_00ff00_4_END# lần, mỗi lần gây #PH_75%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END#, đồng thời giảm #COLOR_00ff00_50%_END# tốc độ di chuyển của kẻ địch trong khu vực.", 10000]` | CD `10000ms`, tầm `<=600px` (vượt `600px` reject), cancel motion (`MoveType: 5`), gồng `200ms` (`Ready: 1`, `315411`, khóa hành động). Bị CC hoặc chết lúc gồng -> `SkillStop 1583`. Hết `200ms`: kích nổ ấn ký địch trong `144px` + spawn `315402` (`500ms`). Hết `500ms`: spawn `315403` (`3000ms`), mỗi `750ms` x 4 lần gây `0.75x` (`periodic=True`) + slow `315405` + kích nổ ấn ký. | `legolas.go:246-283` (`<=600px` guard, `MoveType: 5`, `Ready: 1`, `315411`), `legolas.go:92-96` (`IsMoveLocked`), `legolas.go:356-370` & `393-402` (hủy khi CC/chết, không hủy bởi dmg thường), `legolas.go:487-557` (kích nổ tại `200ms`, `315402` `500ms`, `315403` `3000ms`, 4 tick `0.75x` `Periodic: true` + `315405` + kích nổ ấn ký). | **Khớp 100%** |

---

## 3. Bảng kiểm kê Assets, Skin & Âm thanh

| Asset / ID | Thời điểm phát | Hiển thị trên ai | Trạng thái trong Go |
|---|---|---|---|
| `315100` (`iBulletEffectId=487`) | Đánh thường | Đạn bay | Đã map (`405100`, `525100` theo skin) |
| `315101..315103` | Đánh thường trúng | Mục tiêu địch | Đã map (`405101..405103`, `525101..525103`) |
| `315104` / `315112` | Kích nổ ấn ký | Mục tiêu / SceneItem `144px` | Đã map (`405104/112`, `525104/112`) |
| `315121` | Đánh thường trúng | Bản thân Legolas | Đã map (`405121`, `525121`) |
| `315201` / `315203` | Chiêu E bay / trúng lần 1 | Đạn / Địch | Đã map (`405201/203`, `525201/203`) |
| `315301` / `315303` / `315304` / `315305` | Chiêu Space | Đạn / SceneItem / Địch | Đã map (`4053*`, `5253*`) |
| `315401` / `315411` / `315402` / `315403` / `315405` | Chiêu R | Bản thân / SceneItem / Địch | Đã map (`4054*`, `5254*`) |

---

## 4. Checklist 8 đầu mục & Parity Score

1. Chỉ số & Assets: **100%**
2. Đánh thường & Ấn ký bị động (`ThroughWalls`, `HitRadius=36`, `1.5x`, `315101..103`, `315121`, `_detonate` 1/2/3): **100%**
3. Nội tại & Spawn (`OnSpawnResult` 3 charge E): **100%**
4. Chiêu E (`ThroughWalls`, `HitRadius=84`, `Piercing`, CDR 6s/charge, đẩy riêng `targetID` `72px` từ `flight.Start`): **100%**
5. Chiêu Space (`ThroughWalls`, `HitRadius=84`, `4.37x`, `root_start` 200ms -> `root_field` 2000ms): **100%**
6. Chiêu R (`<=600px`, `MoveType: 5`, `200ms` windup bị CC/chết ngắt, kích nổ ấn ký tại `200ms` & `rain_tick`, `Periodic: true`): **100%**
7. Phi chức năng, Skin & Bot AI: **100%**
8. Dual-layer Test (`legolas_test.go` + `legolas_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
