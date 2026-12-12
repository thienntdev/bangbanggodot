# Triển khai Go & Kiểm kê Assets: Thủy Tinh (`10000079`)

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID:** `10000079` (Thủy Tinh / ThuyTinh)
- **File Go:** [thuytinh.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/thuytinh.go), [thuytinh_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/thuytinh_test.go), [thuytinh_dispatch_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/handler/thuytinh_dispatch_test.go)
- **Python tham chiếu:** [thuytinh_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/thuytinh_actions.py)
- **ID chính:** `353100` (Đánh thường), `353111` (Nội tại Trái Tim Băng Phong), `353121..353125` (Băng phong 2s + CD 15s), `353131` (Hết băng), `353200/353201/353202/353204` (Ấn Nộ Hải Yêu 1..4), `353205` (Đóng băng 2s / Object tường nước E), `353401/353403` (FX + miễn ấn 4s), `353201 <-> 353501` (E Bình Phong Màn Nước / Thu hồi), `353301` (Space Cuồng Lan Trói Buộc), `353801` (FX gồng Space 50ms), `353304` (Làm chậm cộng dồn 8 lớp), `353101` (R Trí Tuệ Băng Giá), `353300` (FX R), `353601` (FX phá băng R).

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Chiêu / Cơ chế | Mô tả (`garage.json` & `SkillTemplate` FULL TEXT) | Python (`thuytinh_actions.py`) & XML | Go (`thuytinh.go` & engine) | Trạng thái |
|---|---|---|---|---|
| **Spawn & Nội tại (`353111`, `353121..353131`)** | `garage 353111`: `Bị động: khi chịu sát thương chí mạng sẽ kích hoạt Trái Tim Băng Phong, dùng hàn băng phong ấn bản thân, miễn nhiễm mọi sát thương và khống chế nhưng cũng không thể tấn công, đồng thời hồi 15% máu trong 2 giây; hiệu ứng này chỉ kích hoạt được một lần trong 15 giây.` | `on_spawn`: `353111`; `commit_hp(0)`: giữ `HP=1`, `interrupt` + `cleanse`, `ice` `2s` (`353121..353125`, `353124` 15s), `4x 3.75% MaxHP` mỗi `500ms`, giải băng khi dùng chiêu. | `buff_system.go:1981` cứu tử `353111` (`HP=1`) & loại `353123` khỏi double-HoT (`481`); `thuytinh.go` `OnSpawnResult` + `OnTakeDamage` (`CleanseCC`, `ImmuneMS: 2000`, `4x 0.0375`, `IsMoveLocked`, `endIceLocked`). | ✅ Khớp |
| **Đánh thường (`353100`) & Ấn (`353200..353205`)** | `garage 353101`: `Mỗi lần đánh thường trúng, kẻ địch nhận Ấn Nộ Hải Yêu khiến tốc độ đánh giảm 10% trong 4 giây, cộng dồn tối đa 5 lớp. Khi mục tiêu có 5 lớp Ấn Nộ Hải Yêu sẽ bị đóng băng tại chỗ 2 giây. Mục tiêu đã bị đóng băng không thể nhận Ấn Nộ Hải Yêu trong 4 giây.` | `cast(0)`: `1.0x` energy `480px` fixed; `_mark`: cộng `1` (hoặc `2` từ E), đủ `5` gắn `353401, 353403 (4s), 353205 (2s)`. | `OnUseSkill(0)` `ExactCooldown`, `Aimed(..., 480, true)`; `addMarksLocked` (`thuytinh.go:126-168`) gọi từ Basic (`+1`), E (`+2`), Space (`+1`), R (`+1`). | ✅ Khớp |
| **Chiêu E (`353201` <-> `353501`)** | `garage 353201`: `Triệu hồi tường nước tại vị trí chỉ định; khi hình thành, tường nước gây 221% Sát Thương Năng Lượng lên mọi kẻ địch xung quanh và gắn 2 lớp Ấn Nộ Hải Yêu; tường nước tồn tại 4 giây rồi biến mất. Tường nước là vùng chắn: đạn không thể bay qua, mọi đơn vị chiến đấu đều không thể đi qua. Trong 4 giây sau khi tạo tường nước, nếu Hải Yêu dùng lại 【E Bình Phong Màn Nước】 có thể thu hồi tường nước để hủy vùng chắn.` | Hình chữ nhật `216x72` tại `dest` (`2.21x` energy + `2` ấn), `9` khối `353201` (`72x72`) + prop `353205` (`4s`), hủy qua `353501` hoặc chết/hết giờ. | `OnUseSkill(1)` (`thuytinh.go:240-360`) rect `ExactCenter` `216x72` + `OnAreaHitTargets` `+2` ấn + `9` object `353201` nối `AddDynamicWaterWallOwned`/`ClearDynamicWaterWalls` + `SlotSwap` `KeepServerCooldown`/`PreserveCooldown`. | ✅ Khớp |
| **Chiêu Space (`353301`)** | `garage 353301`: `Ném cầu nước năng lượng tới vị trí chỉ định; khi chạm đất tạo thành xoáy nước khổng lồ tồn tại 4 giây. Kẻ địch trong phạm vi xoáy nước bị làm chậm 50%, hiệu ứng làm chậm cộng dồn theo thời gian; cứ mỗi 0,5 giây chịu 81% Sát Thương Năng Lượng và nhận 1 lớp Ấn Nộ Hải Yêu. Hải Yêu đứng trong xoáy nước sẽ hấp thụ năng lượng băng, cứ mỗi 0,5 giây hồi 50% máu.` | Gồng `50ms` (`353801`), phóng cầu `ThroughWalls` `700ms` tới `dest`, tạo xoáy `353301` (`4s`), `8` nhịp `500ms` (`288px` `0.81x` energy + `+1` ấn + `353304` cộng dồn + hồi `0.5x EnergyAtk` nếu đứng trong `288px`). | `OnUseSkill(2)` (`362-435`) `MoveType: 5`, `IsMoveLocked`, `SkipDirectDamage` + `ExplodeOnExpire` (`LifeMS: 700`); `OnBulletHit` (`521-604`) xoáy `4000ms` + `8` nhịp `RunEx` bám vị trí sống + `ExactCenter` `288px` + `353304` `Stacks: 0` + `addMarksLocked`. | ✅ Khớp |
| **Chiêu R (`353101`)** | `garage 353101`: `Khi thi triển gây 175% Sát Thương Năng Lượng lên kẻ địch trong phạm vi và gắn 1 lớp Ấn Nộ Hải Yêu; nếu kẻ địch trúng phải đang bị đóng băng, gây thêm 225% Sát Thương Năng Lượng kèm Sát Thương Năng Lượng bằng 15% máu đã mất của mục tiêu, đồng thời xóa hồi chiêu 【R Trí Tuệ Băng Giá】. Mỗi lần đóng băng chỉ gây được một lần sát thương thêm và xóa hồi chiêu.` | `192px` quanh `dest` (`1.75x` + `353300` + `+1` ấn), nếu mục tiêu trong `192px` đang đóng băng chưa tiêu thụ -> `+2.25x` + `15% missingHP` + `353601` + reset R CD `0`. | `OnUseSkill(10)` (`437-505`) `192px ExactCenter`, `OnAreaHitTargets` chỉ xét `hitIDs` trong vùng nổ, cộng `+1` ấn & phá băng (`RawOverride: energyAtk*2.25`, `TargetMissingPct: 0.15`, `ExactCooldown: true` `0`). | ✅ Khớp |

---

## 3. Kiểm kê Assets, Skin & Âm thanh
- Đầy đủ asset Đạn (`haiyao01`), Va chạm/Buff (`buff_haiyao01..06`, `buff_aisha_b04`), SceneItem (`353205`, `353301`, `353801`), NPC tường nước (`353201`) và skin `477*`/`478*` trong `skin_catalog.go`.

---

## 4. Checklist 8 đầu mục & Parity Score
1. Chỉ số & Assets: **100%**
2. Đánh thường (`353100`) & Ấn đóng băng: **100%**
3. Nội tại / Cứu tử (`353111`, `353121..353131`): **100%**
4. Chiêu E (`353201` <-> `353501` + Tường nước động): **100%**
5. Chiêu Space (`353301` + 8 nhịp xoáy nước): **100%**
6. Chiêu R (`353101` + Phá băng): **100%**
7. Ngắt CC & Vòng đời: **100%**
8. Dual-layer Test (`thuytinh_test.go` + `thuytinh_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
