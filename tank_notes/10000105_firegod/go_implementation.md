# Hỏa Thần (`10000105`) — Báo Cáo Đối Chiếu Go vs Python (Gate A–D)

## 1. Dữ liệu gốc (`garage.json` & Buff/Skill Data)
### `server/public/godot/a/l/garage.json` (`10000105`)
- **Tên / Mô tả tổng:** `"pos": "Pháp Sư Khống Chế Nhóm Bạo Phát"`, `"desc": "Cắn nuốt thời không, tiến về phía trước."`, `"skills": [380201, 380301, 380101, 380401]`.
- **`380101` (Viêm Tức):** `"Tính chất: Không Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Bị động"` (CD `0`).
- **`380201` (Viêm Lưu Trụy Tinh — E):** `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Sau một nhịp tụ lực ngắn, nhảy tới vị trí chỉ định, gây #EN_229%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mục tiêu địch trong phạm vi (càng gần tâm điểm rơi sát thương càng cao) và hất tung #COLOR_00ff00_0,5 giây_END#, đồng thời bản thân tăng #COLOR_00ff00_100%_END# tốc độ di chuyển và bỏ qua va chạm thân trong #COLOR_00ff00_2 giây_END#; mục tiêu địch bị hất tung giảm #COLOR_00ff00_50%_END# tốc độ di chuyển trong #COLOR_00ff00_1,5 giây_END# sau khi tiếp đất."` (CD `8000`).
- **`380301` (Viêm Chi Thẩm Phán — Space):** `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Sau khi thi triển, Liêu vào trạng thái nhiệt độ cao trong #COLOR_00ff00_2_END# giây; khi trạng thái kết thúc, Liêu phóng ra dung nham nóng chảy gây #EN_725%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mục tiêu địch xung quanh và làm choáng mục tiêu ở cự ly gần #COLOR_00ff00_1,5_END# giây; mục tiêu càng gần Liêu sát thương càng cao."` (CD `20000`).
- **`380401` (Phá Ngục Viêm Nhận — R):** `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END# #COLOR_fff333_Sát Thương Chuẩn_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Kỹ năng gồm hiệu ứng bị động và chủ động.#ENTER##ENTER##COLOR_fff333_Bị động_END#: #ENTER#Sau khi thi triển kỹ năng, trong #COLOR_00ff00_2 giây_END# tiếp theo Liêu di chuyển sẽ tạo vùng dung nham trên mặt đất; mục tiêu địch đi qua vùng này chịu hiệu ứng Hỏa Diễm Chi Tức trong #COLOR_00ff00_3 giây_END#, mỗi giây chịu #EN_25%_ER# #COLOR_fff333_Sát Thương Chuẩn_END#; Hỏa Diễm Chi Tức có thể cộng dồn, khi đủ #COLOR_00ff00_5 lớp_END# khiến mục tiêu rơi vào trạng thái hỗn loạn #COLOR_00ff00_1 giây_END#.#ENTER#Mỗi mục tiêu địch chịu hiệu ứng Hỏa Diễm Chi Tức giúp Liêu tăng #COLOR_00ff00_10%_END# sát thương gây ra và giảm #COLOR_00ff00_10%_END# sát thương phải chịu.#ENTER#Mục tiêu chịu ảnh hưởng Hỏa Diễm Chi Tức khi chết sẽ phát nổ, gây #EN_100%_ER# #COLOR_fff333_Sát Thương Chuẩn_END# lên mục tiêu địch xung quanh; mỗi lớp cộng dồn thêm tăng sát thương thêm #EN_25%_ER# #COLOR_fff333_Sát Thương Chuẩn_END#.#ENTER##ENTER##COLOR_fff333_Chủ động_END#: Sau khi kích hoạt nhận trạng thái Giáp Dung Nham hấp thụ #EN_150%_ER# sát thương trong #COLOR_00ff00_3 giây_END#, trong thời gian đó sát thương đánh thường phải chịu giảm #COLOR_00ff00_50%_END#, đồng thời ba đòn đánh thường tiếp theo gây sát thương diện rộng bằng #EN_150%_ER# #COLOR_df84f3_công Năng Lượng_END# và hồi máu bằng #COLOR_00ff00_75%_END# sát thương gây ra (với đơn vị không phải tank hiệu quả giảm #COLOR_00ff00_50%_END#); nếu trúng mục tiêu sẽ giảm #COLOR_00ff00_10%_END# hồi chiêu 【E - Viêm Lưu Trụy Tinh】."` (CD `8000`).

### Thông số XML/Data (`skill_effect_data.go` & `buff_data.go`)
- `380100`: `Range=480, FlySpeed=700, Mult=1.0`.
- `380141..380143`: `Mult=1.5, Radius=192/192/216, Angle=180/180/0`.
- `380171..380175`: `Mult=1.0..2.0, School=true(4), Radius=168`.
- `380201`: `CD=8000, Range=480, Windup=300ms, Jump=550ms`, `2.29x` (`EdgeFalloff=0.5`, `Radius=192`).
- `380301`: `CD=20000, Delay=2000ms`, `7.25x` (`EdgeFalloff=0.5`, `Radius=192`), choáng `<=96px` (`380312` `1500ms`).
- `380401`: `CD=8000`, Khiên `1.5*EnergyAtk` (`3000ms`), giảm `50%` ST đánh thường (`380401`), `3` đòn cận chiến (`380402..380404`, `2000ms`).

## 2. Bảng đối chiếu 1-đối-1 Python (`firegod_actions.py`) → Go
| Nhánh Python (`firegod_actions.py`) | Đích danh Go | Trạng thái | Ghi chú |
|---|---|---|---|
| `on_spawn` (`380101`, `380102`, slot 0) | `firegod.go` `OnSpawnResult` | Khớp | `SlotSwap(380100)` `PreserveCooldown: true` |
| `_burn` (`380121..125`, `100ms`, 5 lớp -> `380126`->`380127`, `380146/147`) | `firegod.go` `burnTargetLocked` + `OnTick` | Khớp | DoT chuẩn `0.25*stacks` mỗi `1000ms` trong `3000ms` |
| `on_target_death` (`380160+stacks`, `300ms`, `168px`, `1+0.25*(s-1)` true) | `firegod.go` `OnKill` | Khớp | Chỉ nổ khi mục tiêu có dấu ấn cháy còn hạn |
| `interrupt` / `blocked` (`ready`/`jump` khóa di chuyển & chiêu, CC hủy) | `firegod.go` `IsMoveLocked` + `OnTakeDamage` | Khớp | `SkillStopEvent(380201)` khi ready, `MoveType: 5` khi jump |
| `slot 0` (`380100` `700px/s`; `380141..143` `NonTankLifestealHalf`, `-10%` CD E) | `firegod.go` `OnUseSkill(0)` + `OnTick` | Khớp | Hết hạn `2000ms` tự trả `380100` |
| `slot 1` (`380201` `300ms` tụ lực -> `550ms` nhảy `RunEx`, `2.29x` falloff, `500ms`->`380213`) | `firegod.go` `OnUseSkill(1)` | Khớp | Dùng vị trí sống `DelayedContext`, `ExactCenter`, `EdgeFalloff: 0.5` |
| `slot 2` (`380301` `2000ms` `RunEx`, `7.25x` falloff `192px`, choáng `<=96px`) | `firegod.go` `OnUseSkill(2)` | Khớp | Tách `AreaHit` stun `Radius=96` `NoDamage=true` + burn |
| `slot 10` (`380401` khiên `1.5*EnergyAtk`, `380401/402/411`, `PreserveCooldown`) | `firegod.go` `OnUseSkill(10)` | Khớp | Kèm vệt dung nham `380144` (`2000ms`, mỗi `300ms`) |

## 3. Kiểm thử (`go test -count=1 ./...`)
- `server_game/game/firegod_test.go`: kiểm tra `OnSpawnResult`, R+melee combo, E+lava trail, Space `RunEx`, burn 5 lớp (`380126`) + `OnKill` (`380165`, `2.0x` true) + `OnTakeDamage` ngắt E.
- `server_game/handler/firegod_dispatch_test.go`: kiểm tra `Space` gây mất HP tâm > rìa và chỉ choáng `<=96px` (`60px` choáng, `140px` không choáng) + ngắt E giữa đường.
