# Thánh Gióng (`10000043`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `2425` | `2425` | Khớp |
| `Armor` | `147` | `147` | Khớp |
| `Attack` | `261` | `261` | Khớp |
| `Pierce` | `32` | `32` | Khớp |
| `EnergyDef` | `140` | `140` | Khớp |
| `EnergyAtk` | `107` | `107` | Khớp |
| `EnergyPen` | `18` | `18` | Khớp |
| `FireRateMS` | `500` | `500` | Khớp |
| `MoveSpeed` | `155` | `155` | Khớp |
| `Range` | `552` | `552` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{317201, 317301, 317101, 317401}` | `{317201, 317301, 317101, 317401}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `317100`: `MpCost=0`, `Range=580`, `LifeTime=700`, `1.5x physical`. Khớp.
  - `317102`: `Range=552`, `LifeTime=700`, `2.5x physical`, `Radius=144`. Khớp.
  - `317201`: `CoolTime=8000`, `Range=480`, `LifeTime=1000`, `2.15x physical`. Khớp.
  - `317301`: `CoolTime=25000`, `Range=960`, `LifeTime=3000`, `Ready=1000`, `Radius=168`. Khớp.
  - `317401`: `CoolTime=6000`, `Range=552`, `LifeTime=700`, `Ready=50`. Khớp.
- `buff_data.go`: Đầy đủ `317101`, `317103`, `317211`, `317303`, `317304`, `317311`, `317401`, `317402`, `317403`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/giong.go`)

- **Struct `GiongBehavior`:**
  - `spawnBuffSent bool`, `castEpoch uint64`: gắn `317101` ở tick đầu tiên và hủy `DelayedAction` của Space/R khi bị ngắt.
  - `shotCount int`: đếm 3 phát đánh thường (`1, 2 -> 317100`; `3 -> 317102`).
  - `enhancedCount int`, `enhancedEndMS int64`: đếm 3 phát đánh thường được cường hóa tầm bắn `+25%` từ chiêu R.
  - `readySlot uint8`, `spaceTarget uint32`: theo dõi trạng thái gồng Space (`1000ms`) / R (`50ms`).
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset toàn bộ state.
  - `OnUseSkill`:
    - `0`: xoay vòng `shotCount`, tăng tầm `+25%` nếu còn `enhancedCount`, bắn `317100` hoặc `317102` (`1.5x physical`, `Speed: 1243`, `BypassMPCost: true`).
    - `1` (`317201` E): bắn đạn xuyên `2.15x physical`, `Speed: 480`, `Piercing: true`.
    - `2` (`317301` Space): gắn `317311` lên `targetID`, gồng `1000ms` (`Ready: 1`), `DelayedAction` `1000ms` bắn tên homing `317301` (`3.0x physical`, `Speed: 320`, `TargetID: targetID`).
    - `10` (`317401` R): `CleanseCC: true`, gắn `317401`, `317402`, `317403`, đặt `enhancedCount = 3`, gồng `50ms`, `DelayedAction` `50ms` bắn đạn `317401` (`Speed: 1183`, `Basic: true`).
  - `OnBulletHit`:
    - `317102` / `317401`: nổ `AreaHitEvent` `144px` (`2.5x physical`) + gắn `317103`.
    - `317201` (E): gắn `317211` (Choáng `1000ms`).
    - `317301` (Space): nổ `AreaHitEvent` `168px` (`2.0x physical` xung quanh) + gắn `317304`.
  - `OnTakeDamage`: nếu đang gồng Space (`readySlot == 2`) và bị gián đoạn → hủy gồng, gửi `SkillStops` `317301`, đặt CD `6000ms`.

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc & hệ `physical`, `MpCost=0` | **Khớp** | Đầy đủ chỉ số Lv.1 và `BypassMPCost: true` |
| Đánh thường `317100`/`317102` (phát 3 nổ `144px`) | **Xấp xỉ** | Khớp chu kỳ 3 phát và phát 3 nổ `144px`; dùng hệ số `2.5x` đồng nhất trong `144px` thay vì giảm tuyến tính theo khoảng cách |
| Chiêu E `317201` (xuyên `2.15x` + choáng `317211`) | **Khớp** | `Piercing: true`, `2.15x physical`, `Speed: 480`, gắn `317211` `1000ms` |
| Chiêu Space `317301` (gồng `1s` -> homing nổ `168px`) | **Xấp xỉ** | Khớp gồng `1s`, ngắt gồng đặt CD `6s`, đạn homing `TargetID` `3.0x` + nổ `168px` `2.0x` + `317304`; chưa cộng `20% missingHP` sát thương chuẩn của mục tiêu |
| Chiêu R `317401` (Cleanse + 3 buff + bắn nổ `2.5x`) | **Khớp** | Đủ `CleanseCC`, `317401..317403`, 3 phát cường hóa `+25%` tầm bắn, và phát nổ `50ms` `2.5x` |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/5317.{json,webp}`, `c/6317.{json,webp}` | External `284`, `285` | Đã dùng | Khung & thân xe skin Thánh Gióng |
| Buff / Skill FX | `e/buff/thanh_giong_e_air_1000_v1`, `e/use/thanh_giong_r_flash_v1` | E (`317201`) và R (`317401`) | Đã dùng | FX chiêu E và R |
| Âm thanh | `s/f/thanh_giong_r_full_v1.mp3` | Chiêu R (`317401`) | Đã dùng | Audio chiêu R |
| Map / Minimap | `m/*/npc-4317*.webp` | Minimap & các map PvE/PvP | Đã dùng | Icon minimap |
