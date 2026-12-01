# Transformer (`10000049`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `2600` | `2600` | Khớp |
| `Armor` | `159` | `159` | Khớp |
| `Attack` | `107` | `107` | Khớp |
| `Pierce` | `18` | `18` | Khớp |
| `EnergyDef` | `159` | `159` | Khớp |
| `EnergyAtk` | `264` | `264` | Khớp |
| `EnergyPen` | `29` | `29` | Khớp |
| `FireRateMS` | `1000` | `1000` | Khớp |
| `MoveSpeed` | `170` | `170` | Khớp |
| `Range` | `480` | `480` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{324201, 324301, 324101, 324401}` | `{324201, 324301, 324101, 324401}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `324100`: `MpCost=0`, `Range=480`, `LifeTime=850`, `1.0x energy`. Khớp.
  - `324201` (E): `CoolTime=8000`, `Range=720`, `LifeTime=700`, `Ready=100`, `Radius=144`, `2.12x energy`. Khớp.
  - `324301` (Space): `CoolTime=20000`, `Range=960`, `Ready=100`, `Radius=192`, `2.5x energy`. Khớp.
  - `324401` (R): `CoolTime=6000`, `Range=720`, `LifeTime=700`, `Ready=100`, `1.92x energy`. Khớp.
- `buff_data.go`: Đầy đủ `324101`, `324111`, `324112`, `324202`, `324203`, `324313`, `324402..324404`, `324411`, `324413`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/transformer.go`)

- **Struct `TransformerBehavior`:**
  - `spawnBuffSent bool`, `castEpoch uint64`, `readySlot uint8`: gắn `324101` ở tick đầu tiên và quản lý gồng `100ms` cho E/Space/R.
  - `rCount int`, `rNextChargeMS int64`: quản lý 2 tích trữ R (nạp `6000ms/charge`, CD `3000ms`).
  - `eMarks map[uint32]int64`, `rMarks map[uint32]int64`: theo dõi dấu ấn `324203` (`2000ms`) và `324402` (`1000ms`) để kích hoạt phản ứng E↔R (`324411` choáng `1s` + `324413` tăng `50%` sát thương Space `3s`).
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset toàn bộ state, đặt `rCount = 2`.
  - `OnUseSkill`:
    - `0` (`324100`): đạn `energy` `1.0x`, `Speed: 565`, `BypassMPCost: true`.
    - `1` (`324201` E): gồng `100ms` → bắn đạn `324201` (`Speed: 1029`).
    - `2` (`324301` Space): gồng `100ms` → đặt Object `324301` (`1000ms`) → `DelayedAction` `1000ms` nổ `AreaHitEvent` `192px` (`2.5x energy`, `MarkBuff: 324413`, `MarkBonusMult: 1.5`, `OnHitBuffs: 324313`), `OnAreaHit` cộng nội tại `324111`/`324112`.
    - `10` (`324401` R): trừ 1 tích trữ, gồng `100ms` → bắn đạn xuyên `324401` (`Speed: 1029`, `Piercing: true`, `1.92x energy`).
  - `OnBulletHit`:
    - `324201` (E): nổ `AreaHitEvent` `144px` (`2.12x energy`, `OnHitBuffs: {324202, 324203}`), kiểm tra phản ứng với `rMarks[targetID]`, cộng `324111`/`324112`.
    - `324401` (R): gắn `324402..324404`, kiểm tra phản ứng với `eMarks[targetID]`, giảm `1200ms` CD E (`CooldownPcts: 0.85`), giảm `900ms` nạp R, cộng `324111`/`324112`.
  - `OnTick`: gắn `324101` ở tick đầu tiên và nạp tích trữ R (`6000ms/charge`, tối đa 2).

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc & hệ `energy`, `MpCost=0` | **Khớp** | Đầy đủ chỉ số Lv.1 và `BypassMPCost: true` |
| Đánh thường `324100` | **Khớp** | Đạn `energy` `1.0x`, `Speed: 565`, tầm `480px` |
| Nội tại `324101` (`324111`, `324112` khi trúng chiêu) | **Khớp** | Gắn `324111` + `324112` (`5000ms`) khi trúng E, Space hoặc R |
| Chiêu E `324201` (gồng `100ms`, nổ `144px` `2.12x` + phản ứng `324411`/`324413`) | **Xấp xỉ** | Khớp gồng `100ms`, nổ `144px` `2.12x`, `324202`/`324203` và phản ứng choáng `324411` + `324413`; chưa cộng `15% MaxHP` mục tiêu ở phản ứng |
| Chiêu Space `324301` (gồng `100ms` -> `1000ms` nổ `192px` `2.5x`, x1.5 với `324413`) | **Xấp xỉ** | Khớp gồng `100ms`, Object `324301` `1000ms`, nổ `192px` `2.5x`, `MarkBuff: 324413` x1.5 và choáng `324313`; chưa cộng thêm `15% MaxHP` mục tiêu |
| Chiêu R `324401` (2 tích trữ, xuyên `1.92x`, phản ứng, giảm CD E/R) | **Khớp** | Đủ 2 tích trữ, gồng `100ms`, `Piercing: true`, `324402..324404`, phản ứng E↔R và giảm CD E/nạp R |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/6323.{json,webp}`, `c/6324.{json,webp}` | Skin External Transformer | Đã dùng | Khung & thân xe |
| Đạn & Item FX | `bullet_qingtianzhu01@6`, `si_qingtianzhu021`, `si_qingtianzhu022` (+ `_pf`) | `324100`, `324301` | Đã dùng | FX đạn và tia Space |
| Buff & Use FX | `buff_qingtian01..05`, `buff_qingtianzhu01..03`, `skill_qingtian01..04` | `324111`, `324201`, `324301`, `324401` | Đã dùng | FX buff và thi triển |
| Âm thanh | `s/f/qingtian_b.mp3` | Combat audio | Đã dùng | Audio |
| UI / Kho | `i/{b,s,s4}/*qingtian*`, `l/it/*qingtian*`, `l/pvh/g32401..03.webp`, `l/t/*qingtian*` | Icon skill/buff, thẻ tank, kho | Đã dùng | Assets UI client |
