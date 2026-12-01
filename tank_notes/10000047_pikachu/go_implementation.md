# Pikachu (`10000047`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `2950` | `2950` | Khớp |
| `Armor` | `174` | `174` | Khớp |
| `Attack` | `107` | `107` | Khớp |
| `Pierce` | `18` | `18` | Khớp |
| `EnergyDef` | `174` | `174` | Khớp |
| `EnergyAtk` | `268` | `268` | Khớp |
| `EnergyPen` | `28` | `28` | Khớp |
| `FireRateMS` | `1000` | `1000` | Khớp |
| `MoveSpeed` | `165` | `165` | Khớp |
| `Range` | `480` | `480` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{321201, 321301, 321101, 321401}` | `{321201, 321301, 321101, 321401}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `321100`: `MpCost=0`, `Range=480`, `LifeTime=850`, `1.0x energy`. Khớp.
  - `321201` (E): `CoolTime=8000`, `Range=336`, `Ready=150`, `Dash=360`; `321211`: `1.85x energy`, `Radius=73`. Khớp.
  - `321301` (Space): `CoolTime=25000`, `Radius=240`, `0.75x energy`. Khớp.
  - `321401` (R): `CoolTime=6000`, `Range=600`, `LifeTime=850`, `Ready=150`, `1.55x energy`. Khớp.
- `buff_data.go`: Đầy đủ `321102`, `321111`, `321113..321115`, `321121..321124`, `321202..321205`, `321213`, `321221`, `321301..321304`, `321402`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/pikachu.go`)

- **Struct `PikachuBehavior`:**
  - `castEpoch uint64`, `readySlot uint8`: kiểm soát gồng `150ms` cho E/R.
  - `rCount int`, `rNextChargeMS int64`: quản lý 2 tích trữ R (nạp `6000ms/charge`, CD `1000ms`).
  - `marks map[uint32]int`, `markExp map[uint32]int64`: theo dõi tầng Điện Đạo Thể (`321121..321124`) theo từng `targetID`, lần 5 nổ `321111` (choáng `750ms`) + `321113` + `321114`.
  - `dischargeActive bool`, `dischargeNextMS int64`, `dischargeTicks int`: quản lý 10 nhịp Space `321301` (`500ms/nhịp` trong `5000ms`).
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset toàn bộ state, đặt `rCount = 2`.
  - `OnUseSkill`:
    - `0` (`321100`): đạn `energy` `1.0x`, `Speed: 565`, `BypassMPCost: true`.
    - `1` (`321201` E): gồng `150ms` (`Ready: 1`), `DelayedAction` `150ms` lướt `360px` (`ClipTankMotion`, `Speed: 720`, `MoveType: 3`), gắn `321202..321205, 321221`, đánh `AreaHitEvent` `rect` `360x73` (`1.85x energy`, `OnHitBuffs: 321213`).
    - `2` (`321301` Space): `DamageReducePct: 0.5` (`5000ms`), gắn `321301..321304` (`5000ms`), kích hoạt 10 nhịp `0.75x energy` (`Lifesteal: 0.3`, `Radius: 240`) trong `OnTick`.
    - `10` (`321401` R): trừ 1 tích trữ, gồng `150ms` (`Ready: 1`), `DelayedAction` `150ms` bắn đạn xuyên `1.55x energy`, `Speed: 706`, `Piercing: true`.
  - `OnBulletHit`:
    - `321100`: tích `+1` tầng ấn ký cho `targetID`.
    - `321401` (R): gắn `321402`, tích `+1` tầng ấn ký cho `targetID`, và trừ `1000ms` khỏi `rNextChargeMS`.
  - `OnTick`: nạp tích trữ R (`6000ms/charge`) và thực thi 10 nhịp Space `240px` `0.75x energy` (`Lifesteal: 0.3`).

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc & hệ `energy`, `MpCost=0` | **Khớp** | Đầy đủ chỉ số Lv.1 và `BypassMPCost: true` |
| Đánh thường `321100` (`1.0x` + 1 tầng ấn ký) | **Khớp** | Đạn `energy`, `Speed: 565`, tích `321121..321124` |
| Nội tại `321101` (5 tầng choáng `321111` + `321113..321115`) | **Xấp xỉ** | Khớp chu kỳ 5 tầng, `321102`, `321111`, `321113`, `321114`; chưa cộng `10% MaxHP` sát thương của mục tiêu ở lần 5 |
| Chiêu E `321201` (gồng `150ms`, lướt `360px`, `1.85x` + `321213`) | **Xấp xỉ** | Khớp gồng `150ms`, `ClipTankMotion`, `321202..321205`, `1.85x` + `321213`; đánh theo đường lướt `rect` `360x73` thay vì `electric_contact` 4s |
| Chiêu Space `321301` (`5s`, DR `50%`, 10 nhịp `240px` `0.75x`, `Lifesteal 0.3`) | **Khớp** | Đủ `DamageReducePct: 0.5`, `321301..321304`, 10 nhịp `0.75x` + `Lifesteal: 0.3` |
| Chiêu R `321401` (2 tích trữ, gồng `150ms`, xuyên `1.55x`, `-1s` nạp R) | **Khớp** | Đủ 2 tích trữ, gồng `150ms`, `Piercing: true`, `321402`, tích ấn ký và giảm `1000ms` nạp R |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/6321.{json,webp}` | Skin External `325` | Đã dùng | Khung & thân xe skin Pikachu |
| Đạn & Blow FX | `bullet_bika01@6`, `bullet_bika02@6`, `bika02@6`, `blow_bika01` + `_pf01`, `_pf02` | `321100`, `321401` | Đã dùng | FX đạn thường, cầu sét R & skin |
| Buff FX | `buff_bika01..07` + `_pf01..07` | `321121..321124`, `321202`, `321301` | Đã dùng | FX 4 tầng ấn ký, E, Space |
| Âm thanh | `s/f/bika1.mp3`, `bika_r.mp3` | Đánh thường / Skill / R | Đã dùng | 2 file audio combat |
| Icon / UI | `i/{b,s,s4}/*bika*`, `l/it/*bika*`, `l/t/*bika*`, `e/face/pikachu_nian_center_v3` | UI skill/buff, kho, skin | Đã dùng | Assets UI client |
