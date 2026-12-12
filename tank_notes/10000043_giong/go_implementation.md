# Báo cáo Parity Audit — Thánh Gióng (`10000043`)

## 1. Thông tin chung & Chỉ số cấu hình

- **TankID:** `10000043` — **Thánh Gióng** (`GiongBehavior` / `GiongActions`)
- **Phân loại:** Xạ Thủ Khống Chế Tiếp Viện (`cls: 1`, `type: 1`, `hard: 1`)
- **Hệ sát thương:** Vật Lý (`physical`) + Sát Thương Chuẩn (`true` trên Space `317301`)
- **Danh sách SkillID & BuffID:**
  - `317100` (Đánh thường phát 1, 2 — Trúc Tử `1.5x`)
  - `317101` (Nội tại — Bạo Trúc)
  - `317102` (Đánh thường phát 3 — Bạo Trúc nổ `144px`, `2.5x -> 1.25x` theo khoảng cách)
  - `317103` (Hiệu ứng nổ Bạo Trúc — `500ms`)
  - `317201` (Chiêu E — Tre Trận / Trúc Tử Trận Pháp, xuyên tường & xuyên địch, `2.15x` physical)
  - `317211` (Choáng `1000ms`)
  - `317301` (Chiêu Space — Tre Nổ Tung / Bạo Liệt Cự Trúc, ngắm `<=960px` gồng `1s`, đạn homing bị địch khác chặn được, nổ `168px`: `3.0x` cho mục tiêu khóa / `2.0x` cho địch xung quanh + `20%` máu đã mất sát thương chuẩn)
  - `317304` (Hiệu ứng nổ Space — `500ms`)
  - `317311` (Khóa mục tiêu Space — `8s`)
  - `317401` (Chiêu R — Sức Mạnh Thánh Gióng / Thánh Dũng Lực Lượng, giải khống chế, gồng `50ms` bắn pháo tre xuyên tường, `+50%` tốc chạy `2s`, 3 phát đánh thường tăng `+25%` tầm & tốc độ bắn trong `4s`)
  - `317402` (`+25%` tầm đánh thường, `4s`), `317403` (`+25%` tốc độ bắn, `4s`)

| Chỉ số | XML / `garage.json` | Go (`tank_stats.go:41`) | Trạng thái |
|---|---:|---:|---|
| HP | 2425 (base `nAttr1=815` scaled) | 2425 | Khớp |
| Attack | 261 | 261 | Khớp |
| Pierce | 32 | 32 | Khớp |
| Armor / EnergyDef | 147 / 140 | 147 / 140 | Khớp |

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Hạng mục / Nhánh | Mô tả chiêu FULL TEXT (`garage.json` & `SkillTemplate`) | Python (`giong_actions.py`) & XML | Go (`server_game/game/giong.go`) | Trạng thái |
|---|---|---|---|---|
| **Đánh thường (`317100`/`317102`) & Nội tại (`317101`)** | **garage.json `317101`:** `["Pháo Tre", "Đòn đánh thứ ba của Đánh thường sẽ phát nổ gây sát thương diện tích.", "Tính chất: Không Loại sát thương: #COLOR_ffae0d_Vật Lý_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER##COLOR_fff333_Bị động_END#:#ENTER#Tốc độ bay của đạn đánh thường tăng #COLOR_00ff00_50%_END#, sát thương đánh thường tăng #COLOR_00ff00_50%_END#.#ENTER#Cứ mỗi #COLOR_00ff00_3_END# đòn đánh thường, đòn thứ #COLOR_00ff00_3_END# sẽ phát nổ sau khi trúng kẻ địch, kẻ địch càng gần tâm nổ chịu sát thương càng cao. Gây tối đa #PH_250%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END#.", 0]` | Chu kỳ 3 phát (`shot_count`): phát 1/2 `317100` (`580px`, `Speed=1243`, `1.5x`), phát 3 `317102` (`552px`, `Speed=1183`, dừng ở tường, không gây direct dmg mà chỉ nổ `_bamboo`: `ratio = 2.5 - 1.25 * d / 144` trong `144px` `ExactCenter`, `basic=True`, + `317103` `500ms`). | `giong.go:75-120` (`Speed: 1183`, `SkipDirectDamage: true` cho `317102`), `giong.go:229-289` (`_bamboo` giảm tuyến tính `2.5 - 1.25*d/144`, `ExactCenter: true`). | **Khớp 100%** |
| **Chiêu E (`317201`)** | **garage.json `317201`:** `["Tre Trận", "Gây sát thương cho tất cả kẻ địch trong khu vực hình chữ nhật phía trước và đẩy chúng đi", "Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_ffae0d_Vật Lý_END##ENTER#Vật thể bay: #COLOR_1bc38e_Có_END##ENTER##ENTER#Tung trận tre vào vùng chữ nhật phía trước; kẻ địch bị trúng chịu #PH_215%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# và bị hất tung #COLOR_00ff00_1 giây_END#.", 8000]` | CD `8000ms`, `Piercing=True`, `through_walls=True`, `HitRadius=72`, `Speed=480`, `2.15x` physical + gắn choáng `317211` (`1000ms`). | `giong.go:121-137` (`ThroughWalls: true`, `HitRadius: 72`, `Piercing: true`, `2.15x`), `giong.go:291-296` (`317211` `1000ms`). | **Khớp 100%** |
| **Chiêu Space (`317301`)** | **garage.json `317301`:** `["Tre Nổ Tung", "Khi viên đạn theo dõi được thả ra chắc chắn sẽ trúng đích. HP của kẻ địch càng thấp thì sát thương hắn nhận được càng cao.", ..., "Ngắm vào kẻ địch chỉ định; sau #COLOR_00ff00_1 giây_END# phóng ra một cây tre khổng lồ truy đuổi kẻ địch đó, gây #PH_200%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# lên mục tiêu và kẻ địch trong phạm vi quanh nó, kèm #COLOR_fff333_Sát Thương Chuẩn_END# bằng #COLOR_00ff00_20%_END# máu đã mất của mục tiêu.#ENTER##ENTER#Sát thương tre khổng lồ gây lên kẻ địch bị ngắm tăng #COLOR_00ff00_50%_END#, nhưng tre có thể bị các mục tiêu địch khác chặn lại.", 25000]` | Target địch sống `!Untargetable`, `<=960px`, gắn `317311` (8s), cancel motion + khóa hành động `1000ms`. Bị CC/chết/target chết -> `SkillStop` + hoàn CD `6000ms`. Bắn `317301` `homing` (`through_walls=True`, `Speed=320`, địch khác chặn được). Nổ `168px` (`ExactCenter`): `3.0x` cho target khóa / `2.0x` địch khác + `20%` máu đã mất sát thương chuẩn + `317304`. | `giong.go:146-197` (`<=960px`, `MoveType: 5`, `Ready: 1`, `317311`), `giong.go:365-437` (`OnTick` check CC/target death -> `6000ms` CD, bắn `HomingInterceptable: true`, `SkipDirectDamage: true`, `ThroughWalls: true`), `giong.go:298-362` (`3.0x`/`2.0x` + `ExtraTrueMissingPct: 0.20` + `317304`). | **Khớp 100%** |
| **Chiêu R (`317401`)** | **garage.json `317401`:** `["Sức Mạnh Thánh Gióng", ..., "#COLOR_fff333_Chủ động_END#: Lập tức phóng pháo tre về hướng chỉ định; pháo phát nổ sau khi trúng kẻ địch, kẻ địch càng gần tâm nổ chịu sát thương càng cao. Gây tối đa #PH_250%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END#.#ENTER#Khi thi triển sẽ xóa mọi trạng thái bất lợi, tăng #COLOR_00ff00_50%_END# tốc độ di chuyển trong #COLOR_00ff00_2 giây_END#, đồng thời #COLOR_00ff00_3_END# đòn đánh thường tiếp theo được tăng #COLOR_00ff00_25%_END# tầm bắn và tốc độ bắn.", 6000]` | `cleanse`, buff `317401` (2s) + `317402` (4s) + `317403` (4s), `enhanced_count=3`, `50ms` windup (`MoveType: 5`, `Ready: 1`) -> bắn `317401` `through_walls=True` `Speed=1183` nổ `_bamboo`. | `giong.go:199-227` (`CleanseCC`, `MoveType: 5`, 3 buffs, `enhancedCount=3`), `giong.go:438-456` (`50ms` -> `ThroughWalls: true`, `SkipDirectDamage: true`, nổ `_bamboo`). | **Khớp 100%** |

---

## 3. Bảng kiểm kê Assets, Skin & Âm thanh

| Asset / ID | Thời điểm phát | Hiển thị trên ai | Trạng thái trong Go |
|---|---|---|---|
| `317100` / `317102` | Đánh thường 1,2 / phát 3 | Đạn bay | Đã map đầy đủ |
| `317101` / `317103` | Spawn / Nổ Bạo Trúc | Bản thân / Mục tiêu | Đã map đầy đủ |
| `317201` / `317211` | Chiêu E | Đạn / Địch choáng | Đã map đầy đủ |
| `317301` / `317311` / `317304` | Chiêu Space | Đạn homing / Mục tiêu khóa / Nổ | Đã map đầy đủ |
| `317401..317403` | Chiêu R | Bản thân & Pháo tre R | Đã map đầy đủ |

---

## 4. Checklist 8 đầu mục & Parity Score

1. Chỉ số & Assets: **100%**
2. Đánh thường (`317100`/`317102`, `Speed=1183`, `SkipDirectDamage`, `_bamboo` giảm tuyến tính `2.5->1.25`): **100%**
3. Nội tại & Spawn (`OnSpawnResult` `317101`): **100%**
4. Chiêu E (`ThroughWalls`, `HitRadius=72`, `Piercing`, `2.15x`, stun `317211`): **100%**
5. Chiêu Space (`<=960px`, `1000ms` windup, CC/target death hoàn CD `6000ms`, `HomingInterceptable`, `3.0x/2.0x` + `20%` missing HP true): **100%**
6. Chiêu R (`CleanseCC`, `ThroughWalls`, `SkipDirectDamage`, 3 phát cường hóa `+25%` tầm/tốc bắn): **100%**
7. Phi chức năng & Bot AI: **100%**
8. Dual-layer Test (`giong_test.go` + `giong_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
