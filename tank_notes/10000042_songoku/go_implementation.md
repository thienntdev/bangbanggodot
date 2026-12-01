# Songoku (`10000042`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `3203` | `3203` | Khớp |
| `Armor` | `194` | `194` | Khớp |
| `Attack` | `107` | `107` | Khớp |
| `Pierce` | `18` | `18` | Khớp |
| `EnergyDef` | `194` | `194` | Khớp |
| `EnergyAtk` | `247` | `247` | Khớp |
| `EnergyPen` | `38` | `38` | Khớp |
| `FireRateMS` | `900` | `900` | Khớp |
| `MoveSpeed` | `165` | `165` | Khớp |
| `Range` | `336` | `336` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{316201, 316301, 316101, 0}` | `{316201, 316301, 316101, 0}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `316100`: `MpCost=0`, `Range=336`, `FlyRange=336`, `LifeTime=600`, `HarmType=2 (energy)`. Khớp.
  - `316201`: `CoolTime=6000`, `Range=432`, `2.0x energy`. Khớp.
  - `316301`: `CoolTime=20000`, `Radius=144`, `2.0x energy`. Khớp.
- `buff_data.go`: Đầy đủ `316131..316133`, `316141`, `316201`, `316213`, `316302`, `316311..316314`, `316321..316324`, `316331..316334`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/songoku.go`)

- **Struct `SongokuBehavior`:**
  - `spawnBuffSent bool`, `castEpoch uint64`: gắn `316141` ở tick đầu tiên và hủy `DelayedAction` E khi chết.
  - `formActive bool`, `formLevel int`, `formEndMS int64`: lưu cấp biến hình Siêu Saiyan (`0..3`, kéo dài `12000ms`) và nhân hệ số sát thương `(2.0, 2.1, 2.3, 2.5)` vào đòn đánh/chiêu thức.
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset state.
  - `OnUseSkill`:
    - `0` (`316100`): đạn `energy` `1.0 * formMult`, `Speed: 560`, `BypassMPCost: true`.
    - `1` (`316201` E): gắn `316201` (`1000ms`), `DelayedAction` `1000ms` (kiểm tra `castEpoch`) dịch chuyển `ClearTankLanding` (`MoveType: 5`) tới mục tiêu và gây `AreaHitEvent` `72px` (`2.0 * formMult` `energy` + choáng `316213` `1000ms`).
    - `2` (`316301` Space): nổ `AreaHitEvent` `144px` (`2.0 * formMult` `energy`, `OnHitBuffs: 316302`, `PushTargets: true` đẩy lùi `144px`), đồng thời qua `OnAreaHit` xác định cấp biến hình (`min(3, hitCount)`), gắn bộ 3 buff Siêu Saiyan (`316311+lvl`, `316321+lvl`, `316331+lvl`) + `DamageReducePct` (`0.1 / 0.2 / 0.4 / 0.6`) trong `12000ms`.
  - `OnTick`: gắn `316141` ở tick đầu tiên và tự tắt `formActive` khi hết `12000ms`.

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc, hệ `energy`, không có R, `MpCost=0` | **Khớp** | Đầy đủ chỉ số Lv.1, 3 slot `{316201, 316301, 316101, 0}`, `BypassMPCost: true` |
| Đánh thường `316100` | **Khớp** | Đạn `energy`, `Speed: 560`, nhân hệ số Siêu Saiyan khi biến hình |
| Nội tại `316101` (`316131..316133`) | **Xấp xỉ** | Đã gắn `316141` và cấp `316131` (+20% tốc bắn) khi chưa biến hình; chưa quét đếm số tướng địch trong `432px` vì `ActorContext` chưa có danh sách địch lân cận |
| Chiêu E `316201` (trễ `1s` dịch chuyển + `2.0x` + choáng `316213`) | **Xấp xỉ** | Khớp trễ `1000ms`, `ClearTankLanding`, `2.0x energy` + `316213`; đánh tại điểm đến bằng `AreaHitEvent` `72px` quanh đích (vì `ActorContext` không cập nhật vị trí `targetID` theo thời gian thực sau 1s) |
| Chiêu Space `316301` (`144px` `2.0x` + đẩy lùi + Siêu Saiyan `12s`) | **Xấp xỉ** | Khớp nổ `144px`, đẩy lùi, `316302`, bộ 3 buff `31631x`/`31632x`/`31633x` + `DamageReducePct` `12s`; cấp biến hình tính theo `min(3, hitCount)` trong `144px` thay vì đếm trong `432px` |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/5316.{json,webp}`, `c/6316.{json,webp}` | External `274`, `275` | Đã dùng | Khung & thân xe skin Songoku |
| Đạn & Buff FX | `e/bullet/saiyaren`, `e/buff/goku_aura`, `goku_charge` | `316100`, `316141`, `316311..316314` | Đã dùng | Đạn Kame, aura và gồng biến hình |
| Skill FX | `e/use/goku_kame.{json,webp}`, `goku_punch_eff.{json,webp}` | `316100`, `316201`, `316301` | Đã dùng | FX Kamehameha & đấm Space |
| Âm thanh | `s/f/goku_aura_sfx.mp3`, `goku_e_sfx.mp3`, `goku_kame_sfx.mp3`, `goku_punch_sfx.mp3`, `saiyarenbianshen.mp3` | Aura, E, đánh thường, Space, biến hình | Đã dùng | 5 file audio combat |
| UI / Kho | `i/{b,s,s4}/*`, `l/it/*saiya*`, `l/pvh/g31601..02.webp`, `l/t/saiya03..05.webp` | Icon skill/buff, thẻ tank, kho | Đã dùng | Assets UI client |
