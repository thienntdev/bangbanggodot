# Báo cáo Parity Audit — Bọt Biển (`10000045`)

## 1. Thông tin chung & Chỉ số cấu hình

- **TankID:** `10000045` — **Bọt Biển** (`SpongeBehavior` / `SpongeActions`)
- **Phân loại:** Chống Chịu Hỗn Loạn ST Nhóm (`cls: 2`, `type: 2`, `hard: 1`)
- **Hệ sát thương:** Năng Lượng (`energy`)
- **Danh sách SkillID & BuffID:**
  - `319100` (Đánh thường — `336px`, `Speed=480`, `1.0x` energy)
  - `319101` (Nội tại — Nhặt Xà Phòng)
  - `319102` (Cục xà phòng — ném `1000ms` đáp đất, tồn tại `8000ms`, đồng minh/bản thân nhặt hồi `10% MaxHP`, địch nhặt trói `1s`)
  - `319104` (Nhặt xà phòng — trói chân `1000ms`)
  - `319201` (Chiêu E — Thổi Bong Bóng, tầm `360px`, bay `1000ms` nổ `96px` `1.7x` energy)
  - `319211` (Lơ lửng bong bóng — choáng `1500ms`)
  - `319301` (Chiêu Space — Phát Bằng Lái, nổ `288px` `3.8x` energy)
  - `319311` (Hỗn loạn hướng di chuyển — `3000ms`)

| Chỉ số | XML / `garage.json` | Go (`tank_stats.go:43`) | Trạng thái |
|---|---:|---:|---|
| HP | 4250 | 4250 | Khớp |
| EnergyAtk / EnergyPen | 201 / 34 | 201 / 34 | Khớp |
| Armor / EnergyDef | 275 / 310 | 275 / 310 | Khớp |

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Hạng mục / Nhánh | Mô tả chiêu FULL TEXT (`garage.json` & `SkillTemplate`) | Python (`sponge_actions.py`) & XML | Go (`server_game/game/sponge.go`) | Trạng thái |
|---|---|---|---|---|
| **Đánh thường (`319100`)** | XML `319100`: `iRange=336`, `iLifeTime=700` | `shoot(319100, power, school='energy', basic=True)` (`Speed=480`) | `sponge.go:130-143` (`336px`, `Speed: 480`, `1.0x`, `energy`, `Basic: true`) | **Khớp 100%** |
| **Nội tại (`319101` & `319102`)** | **garage.json `319101`:** `["Nhặt Xà Phòng", ..., "Khi 【E Thổi Bong Bóng】 và 【Space - Phát Bằng Lái】 gây sát thương, bản thân hồi lượng máu bằng 10% máu tối đa và tạo ra một bánh xà phòng. Bản thân và đồng đội nhặt xà phòng được hồi lượng máu bằng 10% máu tối đa. Kẻ địch nhặt xà phòng sẽ trượt ngã, không thể di chuyển trong 1 giây.", 0]` | Khi E hoặc Space gây mất HP (`lost`): hồi `10% MaxHP`, ném `319102` (`1000ms`, `ThroughWalls`, `IgnoreActors`) tới điểm hợp lệ cách `72/120/168px` -> tạo `Object 319102` (`8000ms`). Mỗi `50ms` check trong `36px`: đồng minh/bản thân hồi `10% MaxHP`, địch dính `319104` (1s), xóa ngay `Object 319102`. | `sponge.go:57-121` (`pickSoapLanding`, `triggerPassive`, `ThroughWalls`, `IgnoreActors`, `OnEnd` spawn `319102`), `sponge.go:234-289` (`OnTick` mỗi `50ms` check `36px`, xóa `ObjectEvent{Remove: true}`, hồi `AllyHealMaxPct: 0.10` hoặc gắn `319104`). | **Khớp 100%** |
| **Chiêu E (`319201`)** | **garage.json `319201`:** `["Thổi Bong Bóng", ..., "Thổi một quả bong bóng lớn về vị trí chỉ định; sau 1 giây bong bóng rơi xuống, gây 170% Sát Thương Năng Lượng lên kẻ địch trong phạm vi. Kẻ địch trúng phải bị nhốt trong bong bóng lơ lửng trên không, không thể di chuyển trong 1,5 giây.", 8000]` | Clamp `<=360px`, `_lob` `1000ms` (`IgnoreActors`, `ThroughWalls`, chỉ chặn bởi `projectile_blocked`) -> `OnEnd` nổ `96px` (`ExactCenter`) `1.7x` energy + `319211` (1.5s), kích `_passive` nếu `lost`. | `sponge.go:145-190` (`<=360px`, `IgnoreActors`, `ThroughWalls`, `SkipDirectDamage`, `OnEnd` `ExactCenter: true` `96px` `1.7x` + `319211`, `RequireHPLossForCallback: true`). | **Khớp 100%** |
| **Chiêu Space (`319301`)** | **garage.json `319301`:** `["Phát Bằng Lái", ..., "Bé Xà Phòng phát bằng lái cho mọi kẻ địch trong phạm vi, khiến chúng chịu 380% Sát Thương Năng Lượng và rơi vào trạng thái hỗn loạn trong 3 giây.", 20000]` | `SkillEvent(319301, target=self)`, nổ `288px` (`ExactCenter`) `3.8x` energy + `319311` (3s), kích `_passive` nếu `lost`. | `sponge.go:192-222` (`ExactCenter: true`, `288px`, `3.8x`, `319311`, `RequireHPLossForCallback: true`). | **Khớp 100%** |

---

## 3. Bảng kiểm kê Assets, Skin & Âm thanh

| Asset / ID | Thời điểm phát | Hiển thị trên ai | Trạng thái trong Go |
|---|---|---|---|
| `319100` | Đánh thường | Đạn bay | Đã map đầy đủ |
| `319101` / `319102` / `319104` | Spawn / Xà phòng / Trói | Bản thân / SceneItem / Địch | Đã map đầy đủ |
| `319201` / `319211` | Chiêu E | Đạn cầu / Địch choáng | Đã map đầy đủ |
| `319301` / `319311` | Chiêu Space | Bản thân / Địch hỗn loạn | Đã map đầy đủ |

---

## 4. Checklist 8 đầu mục & Parity Score

1. Chỉ số & Assets: **100%**
2. Đánh thường (`319100`, `336px`, `Speed: 480`, `1.0x` energy): **100%**
3. Nội tại (`319101`, `10% MaxHP` heal, xà phòng `319102` `50ms` pickup suốt 8s cho cả đồng minh & địch + xóa object): **100%**
4. Chiêu E (`IgnoreActors`/`ThroughWalls` lob `1000ms` -> `OnEnd` `96px` `ExactCenter` `1.7x` + `319211` + `RequireHPLossForCallback`): **100%**
5. Chiêu Space (`288px` `ExactCenter` `3.8x` + `319311` + `RequireHPLossForCallback`): **100%**
6. Chiêu R: *Không có (đúng với `garage.json` `skills[3]=0`)*
7. Phi chức năng & Bot AI: **100%**
8. Dual-layer Test (`sponge_test.go` + `sponge_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
