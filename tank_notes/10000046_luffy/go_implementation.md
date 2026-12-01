# Luffy (`10000046`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `3328` | `3328` | Khớp |
| `Armor` | `194` | `194` | Khớp |
| `Attack` | `274` | `274` | Khớp |
| `Pierce` | `29` | `29` | Khớp |
| `EnergyDef` | `165` | `165` | Khớp |
| `EnergyAtk` | `107` | `107` | Khớp |
| `EnergyPen` | `18` | `18` | Khớp |
| `FireRateMS` | `900` | `900` | Khớp |
| `MoveSpeed` | `165` | `165` | Khớp |
| `Range` | `408` | `408` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{320301, 320201, 320101, 0}` | `{320301, 320201, 320101, 0}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `320100`: `MpCost=0`, `Range=408`, `LifeTime=700`, `1.0x physical`. Khớp.
  - `320201` (Space): `CoolTime=25000`, `Radius=360`, `Angle=60`, `0.91x physical`. Khớp.
  - `320301` (E): `CoolTime=8000`, `Radius=360`, `HalfWidth=72`, `1.24x physical`, đẩy `240px`. Khớp.
- `buff_data.go`: Đầy đủ `320101`, `320102`, `320211`, `320311`, `320321`, `320411`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/luffy.go`)

- **Struct `LuffyBehavior`:**
  - `spawnBuffSent bool`, `passiveReadyMS int64`, `accumulatedDmg int32`: theo dõi ngưỡng kích hoạt nội tại `320101` (CD `30000ms`).
  - `channelActive bool`, `channelX, channelY int16`, `channelNextMS int64`, `channelTicks int`: quản lý 5 nhịp Space `320201` (mỗi `200ms` trong `1000ms`).
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset toàn bộ state.
  - `OnUseSkill`:
    - `0` (`320100`): đạn `physical` `1.0x`, `Speed: 583`, `BypassMPCost: true`.
    - `1` (`320301` E): `AreaHitEvent` `rect` `360x72` (`1.24x physical`), `PushTargets: true` (`240px`, `Speed: 480`, `MoveType: 1`), `OnHitBuffs: {320311, 320321}`, `WallSlamBuff: 320411`, `WallSlamMissingPct: 0.05`.
    - `2` (`320201` Space): đứng yên (`MoveType: 5`), đánh dấu `channelActive`, 5 nhịp mỗi `200ms` trong `OnTick` phát `AreaHitEvent` `cone` (`Radius: 360`, `AngleDeg: 60`, `DamageMult: 0.91`, `OnHitBuffs: 320211`); kết thúc gửi `SkillStops` `320201`.
  - `OnTakeDamage`: cộng dồn sát thương nhận; khi vượt ngưỡng (`>= 60% MaxHP` hoặc đơn đòn lớn khi chưa hết CD `30000ms`) kích hoạt `ImmuneMS: 3000` + buff `320101`; nếu đang kênh Space và bị gián đoạn → gửi `SkillStops` `320201`.
  - `OnTick`: gắn `320102` ở tick đầu tiên và thực thi 5 nhịp Space `320201`.

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc, hệ `physical`, không có R, `MpCost=0` | **Khớp** | Đầy đủ chỉ số Lv.1, slot `{320301, 320201, 320101, 0}`, `BypassMPCost: true` |
| Đánh thường `320100` | **Khớp** | Đạn `physical` `1.0x`, `Speed: 583`, tầm `408px` |
| Nội tại `320101` (miễn nhiễm `3s` khi HP `< 40%`, CD `30s`) | **Xấp xỉ** | Đủ `ImmuneMS: 3000`, buff `320101`, CD `30000ms`; kích hoạt dựa trên tổng sát thương tích lũy `>= 60% MaxHP` vì `OnTakeDamage` chưa truyền `currentHP` của actor |
| Chiêu E `320301` (`360x72`, `1.24x`, đẩy `240px` + đập tường choáng `320411`) | **Xấp xỉ** | Khớp vùng `360x72`, `1.24x`, đẩy `240px` (`480 px/s`) và đập tường `WallSlamBuff: 320411`; đập tường dùng `WallSlamMissingPct: 0.05` và chưa kiểm tra va chạm giữa 2 tướng khi đẩy |
| Chiêu Space `320201` (5 nhịp `200ms` hình nón `360px 60°`, `0.91x`) | **Khớp** | Đủ 5 nhịp `0.91x physical`, `320211`, đứng yên `MoveType: 5` và `SkillStops` `320201` |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/3203`, `c/3204`, `c/5320`, `c/6320`, `c/1093200..1093201` | External `313`, `314`, `315` & skin | Đã dùng | Khung & thân xe Luffy và skin |
| Đạn FX | `e/bullet/lufei.{json,webp}` | Skill `320100` | Đã dùng | FX đạn thường Luffy |
| UI / Kho / Map | `l/it/*lufei*`, `l/t/lufei03..05_vn.webp`, `m/333/npc-33320001..04.webp` | Thẻ tank, kho, map | Đã dùng | Assets UI client |
