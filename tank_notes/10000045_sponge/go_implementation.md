# Bọt Biển (`10000045`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `4250` | `4250` | Khớp |
| `Armor` | `275` | `275` | Khớp |
| `Attack` | `107` | `107` | Khớp |
| `Pierce` | `28` | `28` | Khớp |
| `EnergyDef` | `310` | `310` | Khớp |
| `EnergyAtk` | `201` | `201` | Khớp |
| `EnergyPen` | `34` | `34` | Khớp |
| `FireRateMS` | `1000` | `1000` | Khớp |
| `MoveSpeed` | `155` | `155` | Khớp |
| `Range` | `336` | `336` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{319201, 319301, 319101, 0}` | `{319201, 319301, 319101, 0}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `319100`: `MpCost=0`, `Range=336`, `LifeTime=700`, `1.0x energy`. Khớp.
  - `319201`: `CoolTime=8000`, `Range=360`, `LifeTime=1000`, `Radius=96`, `1.7x energy`. Khớp.
  - `319301`: `CoolTime=20000`, `Radius=288`, `3.8x energy`. Khớp.
- `buff_data.go`: Đầy đủ `319101`, `319104`, `319211`, `319311`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/sponge.go`)

- **Struct `SpongeBehavior`:**
  - `spawnBuffSent bool`, `castEpoch uint64`: gắn `319101` ở tick đầu tiên và hủy `DelayedAction` của E/xà phòng khi chết.
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset state.
  - `OnUseSkill`:
    - `0` (`319100`): đạn `energy` `1.0x`, `Speed: 480`, `BypassMPCost: true`.
    - `1` (`319201` E): bắn visual `319201` tới `dest` (cắt `360px`, `1000ms`), `DelayedAction` `1000ms` nổ `AreaHitEvent` `96px` (`1.7x energy`, `OnHitBuffs: 319211`), `OnAreaHit` nếu `hitCount > 0` gọi `triggerPassiveLocked` (hồi `10% MaxHP` + ném xà phòng `319102`).
    - `2` (`319301` Space): nổ `AreaHitEvent` `288px` (`3.8x energy`, `OnHitBuffs: 319311`), `OnAreaHit` nếu `hitCount > 0` gọi `triggerPassiveLocked`.
  - `triggerPassiveLocked`: hồi `HealSelfMaxPct: 0.1`, chọn điểm `ClearTankLanding` cách bản thân `120px`, gửi `FireEvent` `319102` và `DelayedAction` `1000ms` đặt `ObjectEvent` `319102` (`8000ms`, `DestroyOnExpire: true`) + `AreaHitEvent` `36px` (`OnHitBuffs: 319104`).
  - `OnTick`: gắn `319101` ở tick đầu tiên.

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc, hệ `energy`, không có R, `MpCost=0` | **Khớp** | Đầy đủ chỉ số Lv.1, 3 slot `{319201, 319301, 319101, 0}`, `BypassMPCost: true` |
| Đánh thường `319100` | **Khớp** | Đạn `energy` `1.0x`, `Speed: 480`, tầm `336px` |
| Nội tại `319101` (hồi `10% MaxHP` + ném xà phòng `319102`) | **Xấp xỉ** | Khớp hồi `10% MaxHP` khi E/Space trúng địch và đặt Object `319102` `8000ms`; chưa có cơ chế pickup `circle_contact` liên tục mỗi `50ms` cho đồng minh/địch nên dùng 1 `AreaHitEvent` `36px` gắn `319104` khi rơi xuống |
| Chiêu E `319201` (ném `1000ms`, nổ `96px` `1.7x` + `319211`) | **Khớp** | Đủ tầm `360px`, delay `1000ms`, nổ `96px` `1.7x energy` + `319211` `1500ms` + kích hoạt nội tại |
| Chiêu Space `319301` (`288px` `3.8x` + hỗn loạn `319311`) | **Khớp** | Đủ `288px` `3.8x energy` + `319311` `3000ms` + kích hoạt nội tại |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/5319.{json,webp}`, `c/6319.{json,webp}` | External `304`, `305` | Đã dùng | Khung & thân xe skin Bọt Biển |
| Đạn & Blow FX | `bullet/chuipaopao@6`, `diufeizao@6`, `feizao@4`, `blow/paopaobaozha`, `feizaojianshe` | `319100`, `319102`, `319201` | Đã dùng | FX bong bóng & xà phòng |
| Buff & Item FX | `e/buff/buff_paopao`, `e/item/fxstart_diufeizao` | `319104`, `319211`, `319102` | Đã dùng | FX trói xà phòng & bong bóng |
| Icon & Kho | `i/{b,s,s4}/*chuipaopao*`, `l/it/ds_feizaobaobao.webp`, `l/t/feizao03..05.webp` | Skill/buff UI & kho | Đã dùng | Assets UI client |
