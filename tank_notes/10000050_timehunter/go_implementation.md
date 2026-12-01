# Thợ Săn Thời Gian (`10000050`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `2800` | `2800` | Khớp |
| `Armor` | `162` | `162` | Khớp |
| `Attack` | `107` | `107` | Khớp |
| `Pierce` | `18` | `18` | Khớp |
| `EnergyDef` | `162` | `162` | Khớp |
| `EnergyAtk` | `250` | `250` | Khớp |
| `EnergyPen` | `29` | `29` | Khớp |
| `FireRateMS` | `1050` | `1050` | Khớp |
| `MoveSpeed` | `160` | `160` | Khớp |
| `Range` | `480` | `480` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{325201, 325601, 325401, 325501}` | `{325201, 325601, 325401, 325501}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `325100`: `MpCost=0`, `Range=480`, `LifeTime=850`, `1.0x energy`. Khớp.
  - `325201` (E): `CoolTime=8000`, `Range=480`. Khớp.
  - `325411`: `1.5x energy`, `Radius=192`. Khớp.
  - `325501` (R): `CoolTime=8000`, `Range=480`; `325521`: `3.24x energy`, `Radius=192`; `325701`: `Range=600`, `Ready=50`. Khớp.
  - `325601` (Space): `CoolTime=30000`, `Ready=200`, `Radius=264`; `325602`: `1.26x energy`. Khớp.
- `buff_data.go`: Đầy đủ `325201`, `325202`, `325211..325213`, `325401`, `325412`, `325413`, `325502`, `325503`, `325522`, `325601`, `325603..325605`, `325607`, `325611..325613`, `325621`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/timehunter.go`)

- **Struct `TimeHunterBehavior`:**
  - `spawnBuffSent bool`, `castEpoch uint64`, `passiveReadyMS int64`: gắn `325401` ở tick đầu tiên, quản lý CD `1000ms` cho nội tại phản chấn `192px`.
  - `rewindActive bool`, `rewindX, rewindY int16`, `rewindDmg int32`: lưu vị trí đặt dấu E (`325221`) và tổng sát thương chịu trong `3500ms` để hoàn trả HP khi quay về.
  - `channelActive bool`, `channelNextMS int64`, `channelTicks int`: quản lý Space `325601` (`200ms` gồng + 10 nhịp hút `264px`).
  - `wormActive bool`, `wormUsed bool`, `wormX, wormY int16`, `wormEndMS int64`: quản lý trùng động R (`325501`, Recast `325701` trong `3500ms`, nổ `325521` ở `3800ms`).
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset toàn bộ state.
  - `OnUseSkill`:
    - `0` (`325100`): đạn `energy` `1.0x`, `Speed: 565`, `BypassMPCost: true`.
    - `1` (`325201` E): đặt Object `325221` (`3500ms`), gắn `325201, 325202, 325211, 325212`, `DelayedAction` `2000ms` gắn `325213`, `DelayedAction` `3500ms` dịch chuyển `ClearTankLanding` (`MoveType: 5`) về `rewindX, rewindY` + hồi lại phần HP đã mất (`HealSelfMaxPct`).
    - `2` (`325601` Space): đặt Object `325614` (`3200ms`), gồng `200ms` (`Ready: 1`), `DelayedAction` `200ms` bắt đầu 10 nhịp `300ms` (`AreaHitEvent` `264px` `1.26x energy` + `PushTargets` hút về tâm + `325601, 325603, 325604, 325607`), kết thúc gửi `SkillStops` `325601` + `325621`.
    - `10` (`325501` / `325701` R):
      - Lần 1 (`325501`): đặt Object `325501` (`300ms`) & `325504` (`3800ms`), gắn `325502, 325503`, `SlotSwap` slot 10 → `325701`, `DelayedAction` `3800ms` nổ `192px` (`3.24x energy` + `325522`).
      - Recast (`325701`): `BypassCooldown: true`, gồng `50ms`, `DelayedAction` `50ms` dịch chuyển `ClearTankLanding` (`MoveType: 5`) tới `wormX, wormY` và trả slot 10 về `325501`.
  - `OnTakeDamage`: cộng `rewindDmg` nếu đang trong E; nếu `!isSkill` và hết CD `1000ms` kích hoạt nội tại `325412` + `AreaHitEvent` `192px` (`1.5x energy` + `325413`).
  - `OnTick`: gắn `325401` ở tick đầu tiên, thực thi 10 nhịp Space `325601` và trả slot 10 về `325501` khi hết `3500ms`.

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc & hệ `energy`, `MpCost=0` | **Khớp** | Đầy đủ chỉ số Lv.1 và `BypassMPCost: true` |
| Đánh thường `325100` | **Khớp** | Đạn `energy` `1.0x`, `Speed: 565`, tầm `480px` |
| Nội tại `325401` (Bị đánh thường -> `192px` `1.5x` + `325413`) | **Khớp** | Đủ CD `1000ms`, `325412`, `192px` `1.5x energy` + `325413` |
| Chiêu E `325201` (Hồi ngược `3.5s` về vị trí cũ + hoàn HP) | **Xấp xỉ** | Khớp dịch chuyển về `rewindX, rewindY` sau `3.5s` và bộ buff `325201..325213`; lượng HP hồi được tính từ `rewindDmg` tích lũy thay vì snapshot `self.hp` trực tiếp |
| Chiêu Space `325601` (gồng `200ms`, 10 nhịp `264px` hút + `325605`) | **Xấp xỉ** | Khớp 10 nhịp `300ms`, hút `PushTargets`, `325605` (DR 50%) và `SkillStops`; sát thương dùng `1.26x` đồng nhất trong `264px` thay vì giảm tuyến tính theo khoảng cách |
| Chiêu R `325501` -> Recast `325701` (nổ `3.8s` `192px` `3.24x` + dịch chuyển `50ms`) | **Khớp** | Đủ Object `325501`/`325504`, Recast `SlotSwap` `325701`, dịch chuyển `50ms`, nổ `3.8s` `3.24x` + `325522` |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/5325.{json,webp}` | Skin External `354` | Đã dùng | Khung & thân xe skin Thợ Săn Thời Gian |
| Icon / UI | `i/b/buff_shijianningzhi.webp`, `l/pvh/g32501..03.webp` | Buff & thẻ tank | Đã dùng | Assets UI client |
