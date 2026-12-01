# Hồ Lô (`10000037`) — Triển khai Go & Kiểm kê Assets

## 1. So sánh Chỉ số cấu hình (XML/Python vs Go)

### Chỉ số Tank (`TankUpTemplate_table.xml` Lv.1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Kết quả |
| :--- | :---: | :---: | :---: |
| `HP` | `2525` | `2525` | Khớp |
| `Armor` | `150` | `150` | Khớp |
| `Attack` | `107` | `107` | Khớp |
| `Pierce` | `18` | `18` | Khớp |
| `EnergyDef` | `149` | `149` | Khớp |
| `EnergyAtk` | `227` | `227` | Khớp |
| `EnergyPen` | `31` | `31` | Khớp |
| `FireRateMS` | `950` | `950` | Khớp |
| `MoveSpeed` | `160` | `160` | Khớp |
| `Range` | `480` | `480` | Khớp |
| `MP` | `—` (không tốn MP) | `100` (`BypassMPCost: true`) | Khớp |
| `Slots {E, Space, Passive, R}` | `{311201, 311301, 311101, 311401}` | `{311201, 311301, 311101, 311401}` | Khớp |

### Cấu hình Skill & Buff (`SkillTemplate` / `BuffTemplate` vs `skill_effect_data.go` / `buff_data.go`)

- `skill_effect_data.go`:
  - `311100` (Lá Hồ Lô): `MpCost=0`, `Range=480`, `FlyRange=480`, `LifeTime=850`, `HarmType=2 (energy)`. Khớp.
  - `311201` (Cức Thứ Thủy Thuẫn): `CoolTime=6000`, `MpCost=0`, `Range=480`. Khớp.
  - `311301` (Thanh Mộc Bảo Hồ): `CoolTime=25000`, `MpCost=0`, `Range=480`, `Radius=264`. Khớp.
  - `311401` (Y Dạng Họa Hồ): `CoolTime=8000`, `MpCost=0`, `Range=336`. Khớp.
  - `311411` (Hồ Lô Kích Quang): `Range=360`, `FlyRange=360`, `HarmType=2 (energy)`, `HalfWidth/Width=24`. Khớp.
- `buff_data.go`: Đầy đủ `311101`, `311201`, `311202`, `311203`, `311204`, `311312`, `311313`, `311412`, `311413`, `311421`, `311422`, `311431` khớp XML.

---

## 2. Kiến trúc triển khai Go (`server_game/game/hulu.go`)

- **Struct `HuluBehavior`:**
  - `passiveNextMS int64`: mốc kích hoạt nội tại `311111` (mỗi `3000ms`).
  - `eShieldActive bool`, `eShieldRemain float64`, `eShieldTarget uint32`, `eNextConvertMS int64`, `eConvertTicks int`: theo dõi khiên `311201` (tối đa `2.25 * EnergyAtk`) và 5 nhịp chuyển hóa khiên thành máu (`0.45 * EnergyAtk` mỗi `1200ms`).
  - `spaceActive bool`, `spaceEndMS int64`, `spaceNextHealMS int64`, `spaceX, spaceY int16`: quản lý vùng `311301` trong `4000ms` (hồi máu + gia hạn `311312` giảm 25% sát thương & `311313` Bá Thể mỗi `500ms`).
  - `turretActive bool`, `turretEndMS int64`, `turretNextTickMS int64`, `turretTicks int`, `turretX, turretY int16`: mô phỏng trụ R (`311401`) tồn tại `10000ms`, mỗi `1000ms` bắn tia `311411` (`0.5 * EnergyAtk`, `Piercing: true`, làm chậm `311412`).
- **Tích hợp `ActorBehavior`:**
  - `OnSpawn`: reset toàn bộ state và hẹn `passiveNextMS`.
  - `OnUseSkill`: xử lý slot `0` (`311100` đạn năng lượng), `1` (E `311201` khiên + buff công + lịch chuyển hóa), `2` (Space `311301` đặt vùng + buff khởi tạo), `10` (R `311401` kiểm tra tầm `336px` & `ClearTankLanding` rồi đặt trụ).
  - `OnBulletHit`: nếu `template == 311411` (tia trụ R) → gắn `311412` (làm chậm 2s) lên mục tiêu.
  - `OnTakeDamage`: trừ `eShieldRemain` nếu `eShieldTarget == ctx.ActorID` và gỡ buff `311201` nếu khiên vỡ.
  - `OnTick`:
    1. Khởi tạo buff `311101` (Hóa Sinh Thuật) ở tick đầu tiên.
    2. Xung nội tại `311111` mỗi `3000ms` (hồi `0.5 * EnergyAtk` cho bản thân).
    3. Chuyển hóa khiên E mỗi `1200ms` (tối đa 5 lần).
    4. Nhịp vùng Space mỗi `500ms` (hồi `0.5 * EnergyAtk` + `311312` + `311313`) và dọn dẹp khi hết `4000ms`.
    5. Nhịp trụ R mỗi `1000ms` (bắn tia `311411` từ `turretX, turretY` hướng về `TargetX, TargetY` tầm `360px`) và kết thúc sau `10000ms`.

### Bảng đối chiếu Python vs Go

| Cơ chế | Trạng thái | Ghi chú chi tiết |
| :--- | :---: | :--- |
| Chỉ số gốc & hệ `energy`, `MpCost=0` | **Khớp** | Dùng `EnergyAtk`, `BypassMPCost: true` cho mọi slot |
| Đánh thường `311100` | **Khớp** | Đạn năng lượng `1.0x`, `Speed: 565`, tầm `480px` |
| Nội tại `311101`/`311111` | **Xấp xỉ** | Đúng chu kỳ `3000ms` và công thức `0.5 * EnergyAtk`, nhưng Go `ActionResult` mới hỗ trợ `HealSelfMaxPct` cho bản thân (chưa có `HealAllies` cho đồng minh quanh `360px`) |
| Chiêu E `311201` (khiên + buff + chuyển hóa) | **Xấp xỉ** | Đúng khiên `2.25 * EnergyAtk`, buff `311202`/`311203`/`311204` và 5 nhịp chuyển hóa `0.45 * EnergyAtk` mỗi `1200ms`; khiên/hồi máu áp dụng cho mục tiêu chỉ định (`targetID` nếu khác 0, mặc định bản thân) |
| Chiêu Space `311301` | **Xấp xỉ** | Đặt SceneItem `311301` `4000ms` (`DestroyOnExpire: true`), mỗi `500ms` hồi `0.5 * EnergyAtk` + gắn `311312` & `311313` cho bản thân khi đứng trong bán kính `264px` (chưa heal/buff đồng minh khác vì thiếu `AreaAllyHeal`) |
| Chiêu R `311401` (trụ `20017`) | **Xấp xỉ** | Kiểm tra tầm `336px` & địa hình, đặt Object `311401` `10000ms`, mỗi `1000ms` bắn tia `311411` (`0.5 * EnergyAtk`, gắn `311412` làm chậm). Chưa spawn entity NPC `20017` có thanh HP riêng/tự rã 2% HP & quét tàng hình `311422` như Python |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| Model / Skin | `c/4311.{json,webp}`, `c/5311.{json,webp}`, `c/6311.{json,webp}` | External `223`, `224`, `225` | Đã dùng | Khung xe & thân xe Hồ Lô và 2 skin |
| Đạn thường | `e/bullet/bullet_hulu01@6.{json,webp}` | Skill `311100` (Lá Hồ Lô) | Đã dùng | FX đạn đánh thường |
| Buff FX | `e/buff/buff_hulu01.{json,webp}` | Buff `311101` (Hóa Sinh Thuật) | Đã dùng | Vòng nội tại quanh xe |
| Buff FX | `e/buff/buff_hulu_e.{json,webp}` | Buff `311201` (Cức Thứ Thủy Thuẫn) | Đã dùng | Hiệu ứng khiên E |
| Cast FX | `e/use/fxstart_hulu_b.{json,webp}` | Skill `311111` (Hóa Sinh Thuật) | Đã dùng | Hiệu ứng xung hồi máu |
| Cast FX | `e/use/fxstart_hulu_e.{json,webp}` | Skill `311201` (E) | Đã dùng | Hiệu ứng thi triển E |
| Cast FX | `e/use/fxstart_hulu_z.{json,webp}` | Skill `311401` (R) | Đã dùng | Hiệu ứng thi triển R |
| SceneItem FX | `e/item/si_hulu_k.{json,webp}` | Object `311301` (Space) | Đã dùng | Vòng hồi máu Thanh Mộc Bảo Hồ |
| Icon Buff | `i/b/buff_hulue.webp`, `i/b/buff_huluk.webp`, `i/b/buff_hulu2.webp` | Buff `311201`, `311312`, `311412`/`311422` | Đã dùng | Icon buff hiển thị UI |
| Icon Skill | `i/{s,s4}/skill_hulue.webp`, `skill_huluk.webp`, `skill_hulur.webp` | Skill `311201`, `311301`, `311401` | Đã dùng | Icon 3 chiêu E/Space/R |
| Âm thanh | `s/f/huluwa_attack.mp3`, `huluwa_buxue.mp3`, `huluwa_hudun.mp3` | Đánh thường, hồi máu, khiên E | Đã dùng | 3 file audio combat |
| UI / Shop / Card | `l/t/huluwa03..05.webp`, `l/pvh/g31101..03.webp`, `l/it/*hulu*`, `l/gda/hint/hulu.webp` | Kho, thẻ tank, skin lock, hướng dẫn | Đã dùng | Assets UI client |

- **Skin catalog (`skin_catalog.go`):** Đã ánh xạ `2903711 -> 224`, `2903712 -> 225` (cả 2 skin chỉ thay đổi ngoại hình xe, dùng chung hiệu ứng skill/buff với bản gốc).
