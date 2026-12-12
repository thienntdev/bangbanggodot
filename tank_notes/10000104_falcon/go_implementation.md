# Falcon (`10000104`) — Báo Cáo Đối Chiếu Go vs Python (Gate A–D)

## 1. Dữ liệu gốc (`garage.json` & Buff/Skill Data)
### `server/public/godot/a/l/garage.json` (`10000104`)
- **Tên / Mô tả tổng:** `"pos": "Xạ Thủ Phát Hiện Tàng Hình Bạo Phát"`, `"desc": "Cắn nuốt thời không, tiến về phía trước."`, `"skills": [379201, 379301, 379101, 379401]`.
- **`379101` (Tinh Chuẩn):** `"Tính chất: Không Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Bị động"` (CD `0`).
- **`379201` (Thuấn Tập Liệp Ảnh — E):** `"Tính chất: #COLOR_f108e3_Đánh thường_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Có_END##ENTER##ENTER#Lướt một đoạn ngắn về hướng chỉ định, lập tức nạp đạn xong và hồi đầy năng lượng; #COLOR_00ff00_5_END# đòn tấn công tiếp theo được #COLOR_00ff00_50%_END# hút máu và tăng #COLOR_00ff00_100%_END# tốc độ đánh, mỗi đòn gây #EN_100%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# và có tỉ lệ làm choáng mục tiêu #COLOR_00ff00_0,5_END# giây.#ENTER##COLOR_fb0404_Trong hiệu ứng này không thể nhận tăng ích liên xạ và tán xạ._END#"` (CD `6000`).
- **`379301` (Tập Phong Chuẩn — Space):** `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Có_END##ENTER##ENTER#Bắn mũi tên Phong Chuẩn, gây #EN_157%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch đầu tiên chạm phải, đánh dấu mục tiêu và giảm #COLOR_00ff00_60%_END# tốc độ di chuyển của nó trong #COLOR_00ff00_4 giây_END# (giảm dần theo thời gian).#ENTER#Trong thời gian này, nếu đánh thường của Falcon gây sát thương lên mục tiêu bị đánh dấu sẽ gây thêm #EN_75%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mục tiêu và kẻ địch xung quanh (càng gần tâm sát thương càng cao); mỗi lần trúng khiến sát thương thêm lần sau tăng #EN_25%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END#, kích hoạt tối đa #COLOR_00ff00_4_END# lần."` (CD `25000`).
- **`379401` (Lẫm Hàn Ngưng Thị — R):** `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Kỹ năng gồm hiệu ứng bị động và chủ động.#ENTER##ENTER##COLOR_fff333_Bị động_END#: #ENTER#Tốc độ bay của đạn đánh thường tăng #COLOR_00ff00_50%_END#, tốc độ đánh tăng #COLOR_00ff00_50%_END#; mỗi đòn đánh thường tiêu hao #COLOR_00ff00_10_END# điểm năng lượng, khi hết năng lượng cần #COLOR_00ff00_1 giây_END# để nạp đạn, trong lúc nạp không thể đánh thường.#ENTER#Nếu đánh thường của Falcon trúng kẻ địch liên tiếp #COLOR_00ff00_4_END# lần trong thời gian ngắn sẽ nhận trạng thái Tinh Chuẩn trong #COLOR_00ff00_2_END# giây: gây nhiều sát thương hơn lên mục tiêu có giáp Năng Lượng càng cao.#ENTER#Máu của Falcon càng thấp, công Năng Lượng và hút máu đánh thường càng cao, tối đa tăng #COLOR_00ff00_50%_END# công kích và hút máu đánh thường.#ENTER##ENTER##COLOR_fff333_Chủ động_END#: Ưng nhãn trinh sát khu vực chỉ định, khiến bẫy tàng hình trong khu vực mất tác dụng và kẻ tàng hình không còn chỗ ẩn nấp trong #COLOR_00ff00_3_END# giây; trong thời gian này mục tiêu bị trinh sát chịu thêm #COLOR_00ff00_25%_END# sát thương đánh thường."` (CD `8000`).

### Thông số XML/Data (`skill_effect_data.go` & `buff_data.go`)
- `379100`: `Range=550, FlyRange=550, FlySpeed=700` (`*1.5 = 1050px/s`), `Mult=1.0`, `MP=10`.
- `379201`: `CD=6000, Range=336`.
- `379211`: `Range=600, FlyRange=600, FlySpeed=700` (`*1.5 = 1050px/s`), `Mult=1.0`, `MP=10`.
- `379301`: `CD=25000, Range=720, FlyRange=720, FlySpeed=700, Mult=1.57`.
- `379401`: `CD=8000, Range=600`.
- `379331..379334`: `Mult=0.75 / 1.00 / 1.25 / 1.50`, `Radius=192`.
- `379105` / `379106`: `AttrLifesteal (28)` / `AttrEnergyAtk (5)` tỉ lệ `0.5 * (1 - HP/MaxHP)`.
- `379113`: `EffectType 67` (`2000ms`), đảo ngược giáp mục tiêu cho đạn đánh thường.

## 2. Bảng đối chiếu 1-đối-1 Python (`falcon_actions.py`) → Go
| Nhánh Python (`falcon_actions.py`) | Đích danh Go | Trạng thái | Ghi chú |
|---|---|---|---|
| `on_spawn` (`379101..379106`, slot 0, MP=100) | `falcon.go` `OnSpawn` + `OnSpawnResult` | Khớp | Gắn `379101..379106`, `SlotSwap` `PreserveCooldown: true` |
| `attr_bonus` (`5, 28` `+0.5*(1-HP/MaxHP)`) | `buff_system.go:821` (`AttrBonusLocked` `379105/379106`) | Khớp | Áp dụng cho cả `AttrEnergyAtk` & `AttrLifesteal` |
| `damage` (`basic && has_buff(379113)` -> `inverse_armor`) | `battle_tick.go:3797` (`resolveBulletAttackLocked`) | Khớp | Đảo ngược giáp cho `bullet.Basic` khi có `379113` |
| `interrupt` (CC/chết ngắt `falcon_dash` + xóa `379202/379207`) | `falcon.go` `IsMoveLocked` + `OnTakeDamage` | Khớp | Hủy `dashActive`, trả `CancelMove: true` |
| `slot 0` (`379100`/`379211`, `1050px/s`, `-10 MP`, nạp đạn `1000ms`) | `falcon.go` `OnUseSkill(0)` + `OnTick` | Khớp | `550px`/`600px`, `5` phát cường hóa + `PreserveCooldown: true` |
| `slot 1` (`379201` lướt `336px @ 720px/s`, `450ms` -> `100 MP`, `5` phát) | `falcon.go` `OnUseSkill(1)` | Khớp | `ClearTankLanding` + `MoveType: 4` + `SlotSwap(379211)` |
| `slot 2` (`379301` `720px @ 700px/s`, `ThroughWalls`, `1.57x`) | `falcon.go` `OnUseSkill(2)` + `OnBulletHit` | Khớp | Gắn `379302/303` (`4000ms`), `4` mìn `400ms` |
| `falcon_explosion` (`0.75+0.25*idx`, falloff `1 - 0.5*dist/192`) | `actor_behavior.go` `EdgeFalloff` + `battle_aoe.go` + `falcon.go` | Khớp | `ExactCenter: true`, `EdgeFalloff: 0.5`, `Radius: 192` |
| `slot 10` (`379401` radar `5000ms`, pulse `250ms`, `192px`, `NoDamage`) | `falcon.go` `OnUseSkill(10)` + `OnTick` | Khớp | `NoDamage: true`, `ExactCenter: true`, `379411/379412` |

## 3. Kiểm thử (`go test -count=1 ./...`)
- `server_game/game/falcon_test.go`:
  - `TestFalconRegistration`, `TestFalconAmmoReloadAndPrecision`, `TestFalconSkillEAndEnhancedShots`, `TestFalconSpaceMarkExplosions`, `TestFalconSkillRRadar`
  - `TestFalconSpawnResult_LowHPPassive_And_EInterrupt`
  - `TestFalconInverseArmorAndEdgeFalloff_BattleState` (kiểm tra `InverseArmor` qua `resolveBulletAttackLocked` và mất HP thật theo khoảng cách `EdgeFalloff: 0.5`)
- `server_game/handler/falcon_dispatch_test.go`:
  - `TestFalconDispatch_SpaceMarkFalloff_And_EInterrupt` (kiểm tra R `NoDamage`, mìn Space nổ gây mất HP tâm > rìa qua `BattleState`, và CC ngắt E).
