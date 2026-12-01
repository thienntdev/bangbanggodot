# Ghost Rider (`10000038`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `2800` | `2800` | Khớp |
| `Armor` | `171` | `171` | Khớp |
| `Attack` | `107` | `107` | Khớp |
| `Pierce` | `18` | `18` | Khớp |
| `EnergyDef` | `171` | `171` | Khớp |
| `EnergyAtk` | `254` | `254` | Khớp |
| `EnergyPen` | `34` | `34` | Khớp |
| `FireRateMS` | `950` | `950` | Khớp |
| `MoveSpeed` | `160` | `160` | Khớp |
| `Range` | `480` | `480` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{312201, 312301, 312101, 312401}` | `{312201, 312301, 312101, 312401}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `312100` (Hỏa Diễm Liên): `MpCost=0`, `Range=480`, `FlyRange=480`, `LifeTime=850`, `HarmType=2 (energy)`. Khớp.
  - `312201` (Ác Linh Thiết Trảo): `CoolTime=8000`, `MpCost=0`, `Range=720`, `FlyRange=720`, `LifeTime=1250`. Khớp.
  - `312301` (Đoạn Tội Chi Đồng): `CoolTime=25000`, `MpCost=0`, `Range=264`. Khớp.
  - `312401` (Địa Ngục Liệt Diễm): `CoolTime=6000`, `MpCost=0`, `Radius=192`. Khớp.
- `buff_data.go`: Đầy đủ `312101`, `FORM_BUFFS` (`312111..312121`), `EMBERS` (`312151..312159`), `312161`, `312212`, `312311..312341`, `312403`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/ghost.go`)

- **Struct `GhostBehavior`:**
  - `spawnBuffSent bool`, `passiveReadyMS int64`: trạng thái nội tại `312101` (CD `10000ms`).
  - `soulActive bool`, `soulNextTickMS int64`, `emberStage int`: trạng thái Sứ Giả Địa Ngục (aura đốt `300ms` + đếm tầng `312151..312159` tới lần 10 hồi sinh `312161`).
  - `channelActive bool`, `channelTarget uint32`, `channelEndMS int64`, `channelNextMS int64`, `channelTicks int`: quản lý kênh chiêu Space `312301` (`2500ms`, 5 nhịp mỗi `500ms`).
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset toàn bộ state.
  - `OnUseSkill`:
    - `0` (`312100`): bắn đạn `energy` `1.0x`, `Speed: 565`, `BypassMPCost: true`. (Nếu đang trong form `soul` thì trả rỗng).
    - `1` (`312201` E): bắn móc câu `2.35x energy`, `Speed: 576`, CD `8000ms`.
    - `2` (`312301` Space): dừng di chuyển (`MoveType: 5`), gắn `312331, 312341` lên bản thân (và `312311, 312321` lên `targetID`), đặt lịch 5 nhịp mỗi `500ms` trong `OnTick`.
    - `10` (`312401` R): nổ `AreaHitEvent` `192px` (`2.21x energy`, `OnHitBuffs: 312403`), callback `OnAreaHit` nếu `hitCount > 0` trừ `2000ms` CD (`CooldownPcts` / `Cooldowns`).
  - `OnBulletHit`: nếu `template == 312201` (E) → gắn `312212` (câm lặng `500ms`) lên mục tiêu.
  - `OnTakeDamage`:
    - Nếu đang bị sát thương khi chưa ở dạng `soul` và hết CD `10000ms` và nhận đòn nặng (hoặc chết/kích hoạt nội tại khi `damage >= 900` làm xấp xỉ ngưỡng chí tử vì engine chưa có hook pre-death): kích hoạt `soulActive`, giải CC (`CleanseCC: true`), hồi `100% MaxHP` + khiên `50% MaxHP`, gắn `FORM_BUFFS`, bắt đầu aura đốt `300ms`.
    - Nếu đang kênh Space và bị gián đoạn nặng → dọn `channelActive` + gửi `SkillStops` `312301`.
  - `OnTick`:
    1. Gắn buff nội tại `312101` ở tick đầu tiên.
    2. Kênh Space `312301`: mỗi `500ms` (5 nhịp) đánh `AreaHitEvent` `264px` (`1.5x energy`, `OnHitBuffs: 312311, 312321`); khi đủ `2500ms` thì gửi `SkillStops` `312301` và gỡ buff.
    3. Aura Sứ Giả Địa Ngục (`soulActive`): mỗi `300ms` đánh `AreaHitEvent` `168px` (`0.75x energy`, `OnHitBuffs: 312122, 312124`), qua `OnAreaHit` tăng `emberStage`; đủ 10 lần trúng → hồi sinh `312161` (+50% MaxHP) và thoát `soul`.

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc & hệ `energy`, `MpCost=0` | **Khớp** | Đầy đủ chỉ số Lv.1 và `BypassMPCost: true` |
| Đánh thường `312100` | **Khớp** | Đạn năng lượng `1.0x`, `Speed: 565`, tầm `480px` |
| Chiêu E `312201` (sát thương + câm lặng `312212`) | **Xấp xỉ** | Khớp `2.35x energy` và `312212 (500ms)` khi trúng đạn; chưa kéo mục tiêu về `72px` quanh caster vì `OnBulletHit` chưa có tọa độ/hướng kéo mục tiêu riêng |
| Chiêu Space `312301` (kênh 2.5s, 5 nhịp 1.5x, giáp +200%) | **Xấp xỉ** | Khớp kênh `2500ms`, giáp `312331`/`312341`, 5 nhịp `1.5x energy` mỗi `500ms`, `SkillStops` `312301`; đánh theo `AreaHitEvent` `264px` quanh thân (thay vì khóa cứng 1 `targetID` duy nhất) |
| Chiêu R `312401` (`2.21x` + giảm CD 2s khi trúng) | **Xấp xỉ** | Khớp `192px`, `2.21x energy`, `312403` và giảm CD khi `hitCount > 0`; chưa cộng thêm `15% missingHP` sát thương chuẩn vì `AreaHitEvent` chưa có `TargetMissingPct` |
| Nội tại `312101` (Dạng Sứ Giả Địa Ngục + 10 tầng hồi sinh) | **Xấp xỉ** | Đã triển khai aura đốt `300ms` `168px` (`0.75x`), đếm `EMBERS` `312151..312159` đến lần 10 hồi sinh `312161`; chưa có hook pre-death (`HP == 0` thay bằng hồi sinh trước khi chết ở tầng engine) và nổ chết `death_flame` `312411` |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/4312.{json,webp}`, `c/5312.{json,webp}`, `c/6312.{json,webp}` | External `233`, `234`, `235` | Đã dùng | Khung xe & thân xe Ghost Rider và skin |
| Impact FX | `e/blow/blow_eling_e.{json,webp}`, `_pf01_e`, `_sss_e`, `_sss_n` | Skill `312201` (E) & bản skin `pf01`/`sss` | Đã dùng | Hiệu ứng nổ trúng đích |
| Buff FX | `e/buff/buff_eling_b`, `b01`, `b02`, `b11..b19`, `k` + bản `_pf01_` | `312111`, `312151..312159`, `312161`, `312311`, `312331` | Đã dùng | Đủ 9 tầng Địa Ngục Dư Tẫn + hồi sinh + trói Space |
| Âm thanh | `s/f/elingqishi_attack.mp3`, `elingqishi_eyefire.mp3`, `elingtiezhua_tiezhua.mp3` | Đánh thường, Space/R, E Thiết Trảo | Đã dùng | 3 file audio combat |
| Minimap / NPC icons | `m/*/npc-4312*.webp` | Icon hiển thị trên map | Đã dùng | Assets map |

- **Skin catalog (`skin_catalog.go`):** Đã có `10380` ánh xạ đầy đủ bộ skill/buff/scene `312xxx -> 923xxx`.
