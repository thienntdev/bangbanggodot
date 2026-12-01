# Thor (`10000039`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `2375` | `2375` | Khớp |
| `Armor` | `153` | `153` | Khớp |
| `Attack` | `107` | `107` | Khớp |
| `Pierce` | `18` | `18` | Khớp |
| `EnergyDef` | `176` | `176` | Khớp |
| `EnergyAtk` | `241` | `241` | Khớp |
| `EnergyPen` | `34` | `34` | Khớp |
| `FireRateMS` | `1000` | `1000` | Khớp |
| `MoveSpeed` | `170` | `170` | Khớp |
| `Range` | `480` | `480` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{313201, 313301, 313101, 313401}` | `{313201, 313301, 313101, 313401}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `313100`: `MpCost=0`, `Range=480`, `FlyRange=480`, `LifeTime=850`, `HarmType=2 (energy)`. Khớp.
  - `313201` / `313211`: `CoolTime=6000`, `Range=600` / `336`, `LifeTime=1000`. Khớp.
  - `313301`: `CoolTime=25000`, `FlyRange=720`, `LifeTime=800`, `Ready=150`, `Radius=192`. Khớp.
  - `313401`: `CoolTime=8000`, `Range=600`, `Radius=120`. Khớp.
- `buff_data.go`: Đầy đủ `313101`, `313121`, `313131`, `313132`, `313133`, `313312`, `313412`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/thor.go`)

- **Struct `ThorBehavior`:**
  - `spawnBuffSent bool`, `castEpoch uint64`: đồng bộ buff nội tại `313101` và hủy gồng `Space` / `R` khi chết hoặc ngắt.
  - `eCount int`, `eNextChargeMS int64`: quản lý 2 tích trữ chiêu E (nạp `6000ms`, dùng cách nhau `3000ms`).
  - `chargeStacks map[uint32]int`, `chargeExpiry map[uint32]int64`, `immuneUntil map[uint32]int64`: theo dõi tầng Siêu Năng Điện Hà (`313131` → `313132` → `313133` choáng `1500ms` + `313121` miễn nhiễm `3000ms`) theo từng mục tiêu.
  - `spaceReady bool`: trạng thái gồng `150ms` của Space.
  - `fieldActive bool`, `fieldX, fieldY int16`, `fieldEndMS int64`, `fieldNextMS int64`, `fieldTicks int`: quản lý vùng sét `313302` (`4000ms`, 4 nhịp mỗi `900ms`).
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset state, đặt `eCount = 2`.
  - `OnUseSkill`:
    - `0` (`313100`): đạn `energy` `1.0x`, `Speed: 565`, `BypassMPCost: true`.
    - `1` (`313201` E): trừ 1 tích trữ (`eCount`), bắn cầu sét homing `TargetID` (`1.93x energy`, `Speed: 600`).
    - `2` (`313301` Space): gồng `150ms` (`Ready: 1`), `DelayedAction` (check `castEpoch`) bắn búa `313301` (`1.7x energy`, `Speed: 900`) và sau `800ms` (hoặc trúng) kích nổ `192px` + đặt vùng `313302` `4000ms`.
    - `10` (`313401` R): đặt Object `313401` (`500ms`) & `313402` (`600ms`), `DelayedAction` `600ms` nổ `120px` (`2.29x energy` + choáng `313412`).
  - `OnBulletHit`:
    - Nếu `template == 313201` (E): cộng tầng nội tại cho `targetID` và phát `AreaHitEvent` `336px` (`1.4475x energy` mô phỏng chuỗi nảy `75%`).
    - Nếu `template == 313301` (búa Space): cộng tầng nội tại cho `targetID`.
  - `OnTick`:
    1. Gắn buff nội tại `313101` ở tick đầu tiên.
    2. Nạp tích trữ E (`6000ms/charge`, tối đa 2).
    3. Vùng sét Space `313302`: 4 nhịp mỗi `900ms` đánh `AreaHitEvent` `192px` (`0.85x energy`, `OnHitBuffs: 313312`).

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc & hệ `energy`, `MpCost=0` | **Khớp** | Đầy đủ chỉ số Lv.1 và `BypassMPCost: true` |
| Đánh thường `313100` | **Khớp** | Đạn năng lượng `1.0x`, `Speed: 565`, tầm `480px` |
| Nội tại `313101` (3 tầng choáng `313131..313133` + `313121`) | **Xấp xỉ** | Khớp logic tích 3 tầng choáng `1.5s` và miễn nhiễm `3s` trên từng `targetID`; chưa cộng thêm `3% MaxHP` chuẩn riêng của mục tiêu do `AreaHitEvent`/`ActionResult` chưa có `TargetMaxHPPct` |
| Chiêu E `313201` (2 tích trữ, `1.93x`, nảy) | **Xấp xỉ** | Khớp 2 tích trữ (`6000ms` nạp, `3000ms` CD) và sát thương chính `1.93x`; chuỗi nảy 4 lần kế tiếp (`336px`) được xấp xỉ bằng `AreaHitEvent` `336px` (`1.4475x`) khi đạn đầu trúng |
| Chiêu Space `313301` (gồng `150ms`, búa `1.7x`, vùng `313302` 4 nhịp `0.85x`) | **Khớp** | Đủ gồng `150ms`, búa `1.7x`, đặt `313302` `4000ms`, 4 nhịp `900ms` gây `0.85x` + `313312` |
| Chiêu R `313401` (delay `600ms`, nổ `120px` `2.29x` + choáng `313412`) | **Khớp** | Đủ 2 Object `313401`/`313402`, delay `600ms`, nổ `120px` `2.29x energy` + `313412` |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/4313.{json,webp}`, `c/5313.{json,webp}`, `c/6313.{json,webp}` | External `253`, `254`, `255` | Đã dùng | Khung xe & thân xe Thor và skin |
| Đạn & Skill FX | `bullet_leishen01@6`, `bullet_leishene@4`, `bullet_leishenk@5`, `leishen03@3` | `313100`, `313201`, `313301` | Đã dùng | Đầy đủ FX đạn, cầu sét, búa |
| Buff FX | `e/buff/buff_leishenb1.{json,webp}`, `buff_leishenb2.{json,webp}` | Buff `313131`, `313132` | Đã dùng | Dấu ấn Siêu Năng Điện Hà tầng 1-2 |
| SceneItem & Remove | `e/item/{leishen01,si_leishenk,si_leishenr}`, `e/remove/sceneItem_{leishen02,si_leishenr}` | `313302`, `313401`, `313402` | Đã dùng | Vùng sét Space & cảnh báo/nổ R |
| Âm thanh | `s/f/leishen1.mp3`, `leishen2.mp3` | Skill / Đánh thường Thor | Đã dùng | 2 file audio combat |
| UI / Skin / Garage | `i/b/*`, `i/s/*`, `i/s4/*`, `l/t/*leishen*`, `e/face/leishen_pf03*` | Kho, icon skill/buff, skin | Đã dùng | Assets UI client |
