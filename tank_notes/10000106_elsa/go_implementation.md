# Elsa (`10000106`) — Báo Cáo Đối Chiếu Go vs Python (Gate A–D)

## 1. Dữ liệu gốc (`garage.json` & Buff/Skill Data)
### `server/public/godot/a/l/garage.json` (`10000106`)
- **Tên / Mô tả tổng:** `"pos": "Pháp Sư Sát Thương Nhóm Đóng Băng"`, `"desc": "Cắn nuốt thời không, tiến về phía trước."`, `"skills": [381201, 381301, 381101, 381401]`.
- **`381101` (Hàn Băng Hộ Thể):** `"Tính chất: Không Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Khi kỹ năng gây sát thương, mục tiêu nhận Ấn Hàn Băng, giảm #COLOR_00ff00_25%_END# tốc độ đánh và tốc độ di chuyển trong #COLOR_00ff00_2 giây_END#. Kỹ năng của Elsa trúng mục tiêu mang Ấn Hàn Băng gây thêm #COLOR_00ff00_50%_END# sát thương và có #COLOR_00ff00_25%_END# tỉ lệ đóng băng mục tiêu #COLOR_00ff00_1 giây_END#; trong lúc bị đóng băng, mọi sát thương mục tiêu phải chịu tăng #COLOR_00ff00_15%_END#.#ENTER#Elsa có hiệu ứng Hàn Băng Hộ Thể: mỗi lần chịu sát thương không vượt quá #COLOR_00ff00_15%_END# máu tối đa của bản thân, và mỗi lần chịu sát thương kỹ năng sẽ gắn Ấn Hàn Băng lên kẻ tấn công, đồng thời bản thân tăng #COLOR_00ff00_50%_END# tốc độ di chuyển và phòng thủ trong #COLOR_00ff00_1,5 giây_END#."` (CD `0`).
- **`381201` (Hơi Thở Băng Giá — E):** `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Sau một nhịp tụ lực ngắn, phun Hơi Thở Băng Giá, gây #EN_188%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mục tiêu địch trong vùng hình quạt phía trước và đẩy lùi chúng một đoạn; trong #COLOR_00ff00_2 giây_END# mục tiêu bị giảm thêm #COLOR_00ff00_50%_END# tốc độ di chuyển (giảm dần theo thời gian) và sát thương gây ra giảm #COLOR_00ff00_25%_END#."` (CD `6000`).
- **`381301` (Băng Thiên Tuyết Địa — Space):** `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Triệu hồi bão tuyết tại khu vực chỉ định; bão tuyết tấn công khu vực mục tiêu #COLOR_00ff00_5_END# lần, mỗi lần gây #EN_177%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END#.#ENTER#Quá trình này cần #COLOR_00ff00_niệm phép liên tục_END#; dùng lại kỹ năng có thể dừng niệm phép. Trong lúc niệm phép, sát thương bản thân phải chịu giảm #COLOR_00ff00_25%_END#.#ENTER##ENTER##COLOR_fb0404_Sát thương gây lên công trình giảm 75%._END#"` (CD `25000`).
- **`381401` (Vòng Băng Sương — R):** `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Kỹ năng gồm hiệu ứng bị động và chủ động.#ENTER##ENTER##COLOR_fff333_Bị động_END#: Khi kỹ năng gây sát thương, mục tiêu nhận Ấn Hàn Băng, giảm #COLOR_00ff00_25%_END# tốc độ đánh và tốc độ di chuyển trong #COLOR_00ff00_2 giây_END#. Kỹ năng của Elsa trúng mục tiêu mang Ấn Hàn Băng gây thêm #COLOR_00ff00_50%_END# sát thương và có #COLOR_00ff00_25%_END# tỉ lệ đóng băng mục tiêu #COLOR_00ff00_0,5 giây_END#; trong lúc bị đóng băng, mọi sát thương mục tiêu phải chịu tăng #COLOR_00ff00_10%_END#.#ENTER#Elsa có hiệu ứng Hàn Băng Hộ Thể: mỗi lần chịu sát thương không vượt quá #COLOR_00ff00_15%_END# máu tối đa của bản thân, và mỗi lần chịu sát thương kỹ năng sẽ gắn Ấn Hàn Băng lên kẻ tấn công, đồng thời bản thân tăng #COLOR_00ff00_50%_END# tốc độ di chuyển và phòng thủ trong #COLOR_00ff00_1,5 giây_END#.#ENTER##ENTER##COLOR_fff333_Chủ động_END#: Sau một nhịp ngắn, triệu hồi Vòng Băng Sương tại khu vực chỉ định, gây #EN_237%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch trong khu vực; mục tiêu địch đứng trên vòng ngoài bị đóng băng #COLOR_00ff00_1,5 giây_END#, trong lúc bị đóng băng mọi sát thương phải chịu tăng #COLOR_00ff00_10%_END#.#ENTER#Kỹ năng có thể tích lũy #COLOR_00ff00_2_END# lần, mỗi lần dùng cách nhau #COLOR_00ff00_4 giây_END#."` (CD `8000` nạp tích lũy, `4000` giữa 2 lần).

### Thông số XML/Data (`skill_effect_data.go` & `buff_data.go`)
- `381100`: `Range=480, FlySpeed=700, Mult=1.0`.
- `381102`: `EffectType=48, RefRate=0.15` (giới hạn mỗi lần chịu ST `<= 15% MaxHP`).
- `381201`: `CD=6000, Range=360, Angle=60, Windup=200ms, Mult=1.88, Push=216`.
- `381301`: `CD=25000, Range=600, Radius=216, 5 waves @ 750ms, Mult=1.77, StructureMult=0.25`.
- `381401`: `CD=8000 (4000ms cast CD, 2 charges), Range=600, Delay=650ms, Radius=168, OuterRing >72px, Mult=2.37`.

## 2. Bảng đối chiếu 1-đối-1 Python (`elsa_actions.py`) → Go
| Nhánh Python (`elsa_actions.py`) | Đích danh Go | Trạng thái | Ghi chú |
|---|---|---|---|
| `on_spawn` (`381101..381105`, slot 2 `381301`) | `elsa.go` `OnSpawnResult` | Khớp | `PreserveCooldown: true` |
| `limit_hit` (`381102` tối đa `15% MaxHP`) | `battle_tick.go` `applyDefenseModifiersEx` | Khớp | Chặn mọi nguồn sát thương vượt `15% MaxHP` |
| `on_skill_damage` + `_hit` (`381114` `1.5x`, `25%` đóng băng `381131/132` `500ms`) | `elsa.go` `OnTakeDamage` + `onSkillHitTargets` | Khớp | Sửa `MarkBonusMult: 1.5` (`MarkRequireCaster: true`) |
| `interrupt` / `blocked` (tụ lực E / niệm Space khóa di chuyển & CC hủy) | `elsa.go` `IsMoveLocked` + `OnTakeDamage` | Khớp | `SkillStopEvent` + `PreserveCooldown: true` |
| `slot 0` (`381100` `700px/s`) | `elsa.go` `OnUseSkill(0)` | Khớp | Khớp XML `iFlySpeed=700` |
| `slot 1` (`381201` tụ lực `200ms` `RunEx`, `1.88x`, `PushRadial` `216px`) | `elsa.go` `OnUseSkill(1)` | Khớp | `ExactCenter: true`, `381203/381204` |
| `slot 2` (`381301` 5 đợt `750ms`, `1.77x`, `StructureDmgMult=0.25`, hủy `>=1000ms`) | `elsa.go` `OnUseSkill(2)` + `OnTick` | Khớp | `ExactCenter: true`, `PreserveCooldown: true` |
| `slot 10` (`381401` 2 tích lũy `8000ms`, `650ms` `2.37x`, vòng ngoài `>72px` đóng băng) | `actor_behavior.go` `MinRadius` + `battle_aoe.go` + `elsa.go` | Khớp | Tách `MinRadius: 72` cho `381412/381415` |

## 3. Kiểm thử (`go test -count=1 ./...`)
- `server_game/game/elsa_test.go`: kiểm tra `OnSpawnResult`, E `1.5x` mark & `PushRadial`, Space channel & cancel, 2 tích lũy R, `15% MaxHP` damage cap qua `applyDefenseModifiersEx`, và CC ngắt Space channel.
- `server_game/handler/elsa_dispatch_test.go`: kiểm tra R `MarkBonusMult=1.5` gây mất HP cao hơn + chỉ đóng băng vòng ngoài (`>72px`, tâm `0px` không choáng).
