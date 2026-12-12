# Chu Du (`10000112`) — Go Implementation & Parity Report

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID:** `10000112` (`cdTankID`)
- **Tên:** Chu Du (`Pháp Sư Khống Chế Nhóm Tiêu hao` — "Chu Lang Cố!")
- **Class Python:** `ChuDuActions` (`BangBang_Offline/server/chudu_actions.py`)
- **Struct Go:** `ChuDuBehavior` (`server_game/game/chudu.go`)
- **Chỉ số gốc (`tank_stats.go` & `garage.json`):**
  - `HP`: `2357` | `Armor`: `154` | `Attack`: `107` | `Pierce`: `18`
  - `EnergyDef`: `143` | `EnergyAtk`: `268` | `EnergyPen`: `28`
  - `FireRateMS`: `900` | `MoveSpeed`: `165` | `MP`: `100` | `Range`: `480`
- **IDs chính:**
  - `388100` (Chu Tước Vũ Phiến — Đánh thường, `480px`, `700px/s`, `1.0x` năng lượng, trúng gỡ `388141`)
  - `388101..388104`, `388141` (Đông Phong Hạo Đãng — Nội tại: `388141` khóa Space 10s sau hồi sinh tới khi đánh thường trúng; kỹ năng gây mất máu gắn `388113` thiêu đốt `2.5%` máu đã mất/`1000ms` + lây `120px`, `388111/388112` giảm tốc & vật công 5%/lớp; hạ gục/hỗ trợ `+15 MP`, `388121` xuyên giáp, giảm CD E `-400ms`, Space `-1500ms`, R `-300ms`)
  - `388201` (E — Yên Diệt Viêm Đạn, 3 tích trữ, `8000ms` nạp theo CDR, `2000ms` CD, `IgnoreActors` + `ExplodeOnExpire`, nổ `168px` `1.47x` + `388203` + `388202` `5x +5 MP / 400ms` + tự đẩy lùi `240px` `720px/s` nếu `<=168px` + tạo hỏa cầu `388206` 8s → nổ `168px` `1.26x` + `388212` + giảm `25%` thời gian nạp E + đất cháy `388213` 3 nhịp `0.30x`/s)
  - `388301` (Space — Phong Hỏa Liệu Nguyên, `30000ms` CD, `100ms` tụ → cảnh báo `388311` tại vị trí MỌI kẻ địch trên bản đồ → `1000ms` nổ `120px` `3.23x` + `388322` choáng 1s + kích nổ hỏa cầu `<=120px`)
  - `388401` (R — Luyện Ngục Chi Tức, `6000ms` CD sau tắt, `300ms` tụ → `channel` miễn CC `388401..388406` đổi nút sang `388431`, mỗi `400ms` `-10 MP` + `388421` tăng tốc, mỗi `300ms` phun nón `15°` trong `<=408px` `0.375x` + rìa `408..456px` `0.5625x` hút máu `25%` + `388411` + kích nổ hỏa cầu trong nón sau `1000ms`)

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Hạng mục | Python (`chudu_actions.py`) & XML | Mô tả FULL TEXT (`garage.json` & `SkillTemplate`) | Go (`server_game/`) | Trạng thái |
| :--- | :--- | :--- | :--- | :--- |
| **Spawn & Nội tại (`388101..388104`, `388141`)** | `on_spawn`: `mp=100`, `chu_regen` `+10 MP/3000ms`, gắn `388101..388104, 388141`. Đánh thường `388100` trúng gỡ `388141`. Thiêu đốt `388113` `2.5%` máu mất/`1000ms` + lây `120px`. Hạ gục/hỗ trợ: `+15 MP`, `388121`, `-400ms` E, `-1500ms` Space, `-300ms` R. | `garage[388101]`: "kỹ năng trúng mục tiêu sẽ thiêu đốt, khiến tốc độ di chuyển và Sát Thương Vật Lý gây ra của mục tiêu giảm dần, đồng thời hiệu quả hồi máu nhận được giảm 5%, giảm tối đa tới 25%, kéo dài 2 giây. Mục tiêu bị thiêu đốt mỗi giây chịu Sát Thương Năng Lượng bằng 2,5% máu đã mất; hiệu ứng thiêu đốt lây sang kẻ địch ở gần. Mỗi lần hạ gục hoặc hỗ trợ, sát thương bỏ qua 5% phòng thủ của mục tiêu và hồi 15 điểm năng lượng." / `garage[388301]`: "không thể dùng trong 10 giây sau khi hồi sinh; khi đánh thường của Chu Du gây sát thương sẽ lập tức gỡ bỏ hạn chế này." | `chudu.go:108` `OnSpawnResult`; `handler_battle.go:1267` tắt hồi MP mặc định; `chudu.go:304` `OnTick` (`+10 MP/3s`, `TargetMissingPct: 0.025`, lây `120px`); `chudu.go:554` `OnKill`/`OnAssist` (`+15 MP`, `388121` `Stacks: 0`, `ReduceMS: 1500/300`, `-400ms` E); `chudu.go:484` `OnBulletHit(388100)` gỡ `388141`. | ✅ Khớp 100% |
| **Đánh thường (`388100`)** | `cast(0)`: `480px`, `700px/s`, `1.0x` energy, `basic=True`. | `SkillTemplate 388100`: `iRange=480, iFlyRange=480, iLifeTime=700`. | `chudu.go:609` `OnUseSkill(0)` (`480px`, `700px/s`, `1.0x`, `Basic: true`). | ✅ Khớp 100% |
| **E — Yên Diệt Viêm Đạn (`388201`)** | 3 tích trữ (`8000ms` nạp theo CDR, `2000ms` CD). Bắn tới điểm đặt (`IgnoreActors`, `ExplodeOnExpire`) → nổ `168px` `1.47x` + `388203`, nếu trúng → `388202` + `5x +5 MP/400ms`; tự đẩy lùi `240px` (`720px/s`) nếu `<=168px`. Hỏa cầu `388206` 8s → nổ `168px` `1.26x` + `388212` + `e_next_charge*0.75` + đất cháy `388213` 3 nhịp `0.30x`/s. | `garage[388201]`: "Ném một quả Yên Diệt Viêm Đạn về vùng chỉ định, tới nơi lập tức phát nổ gây #EN_147%_ER# Sát Thương Năng Lượng và giảm 50% tốc độ di chuyển của mục tiêu trong 1 giây, đồng thời tạo một quả Yên Diệt Hỏa Cầu tại vị trí nổ; hỏa cầu tồn tại tối đa 8 giây (khi chịu ảnh hưởng của Luyện Ngục Chi Tức sẽ phát nổ sau 1 giây); khi hỏa cầu biến mất sẽ phát nổ gây #EN_126%_ER# Sát Thương Năng Lượng, làm choáng mục tiêu 0,5 giây và thiêu đốt vùng nổ, khiến mục tiêu địch trong vùng mỗi giây chịu #EN_30%_ER# Sát Thương Năng Lượng trong 3 giây. Khi Yên Diệt Viêm Đạn phát nổ, nếu bản thân ở trong vùng nổ sẽ bị đẩy ngược ra, và nếu gây sát thương Chu Du hồi 25 điểm năng lượng. Khi Yên Diệt Hỏa Cầu phát nổ, nếu gây sát thương còn giảm 25% hồi chiêu kỹ năng này." | `chudu.go:623` `OnUseSkill(1)` (`HasCount`/`NextChargeMS`, `IgnoreActors`, `ExplodeOnExpire`); `chudu.go:490` `OnBulletHit(388201)` (`1.47x`, `5x +5 MP/400ms`, tự đẩy `240px`); `chudu.go:191` `explodeOrbLocked` (`1.26x`, `*0.75` nạp E, `cdGroundState` 3 nhịp `0.30x`). | ✅ Khớp 100% |
| **Space — Phong Hỏa Liệu Nguyên (`388301`)** | `30000ms` CD, `100ms` tụ → gắn `388301` cho mọi địch trên map → `+100ms` đặt `388311` tại vị trí từng địch → `+1000ms` nổ `120px` `3.23x` + `388322` + kích nổ hỏa cầu `<=120px`. | `garage[388301]`: "Sau một khoảng trễ ngắn, triệu hồi Hủy Diệt Diễm Trận tại vị trí của mọi mục tiêu địch; sau 1 giây trận phát nổ, gây #EN_323%_ER# Sát Thương Năng Lượng lên mọi mục tiêu địch trong phạm vi và làm choáng 1 giây. Nếu trong phạm vi có Yên Diệt Hỏa Cầu, lập tức kích nổ mọi hỏa cầu trong phạm vi." | `chudu.go:658` `OnUseSkill(2)` (`100ms` `RunEx` quét toàn bộ địch `live.Actors` → `+100ms` `388311` → `+1000ms` `3.23x` + `388322` + kích nổ hỏa cầu `<=120px`). | ✅ Khớp 100% |
| **R — Luyện Ngục Chi Tức (`388401`)** | `300ms` tụ (CC hủy + `6000ms` CD) → `channel` miễn CC (`388401..388406`, `C514` xoay hướng), mỗi `400ms` `-10 MP` + `388421`, mỗi `300ms` nón `15°` (`<=408px` `0.375x`, `408..456px` `0.5625x`, `lifesteal=0.25`, `388411`, kích nổ hỏa cầu sau `1000ms`). Hết MP / hủy / câm lặng → `388435` + `6000ms` CD. | `SkillTemplate 388401` & `chudu_actions.py:349-374`: nón `456px` `15°`, rìa `>408px` `1.5x`, hút máu `25%`, tiêu hao `10 MP / 400ms`. | `chudu.go:740` `OnUseSkill(10)` (`300ms` `RunEx`, `ImmuneMS: 10000`, `KeepServerCooldown` `388431`); `chudu.go:404` `OnTick` (`400ms` `-10 MP` + `388421`, `300ms` nón `15°` 2 vòng `ExactCenter` + kích nổ hỏa cầu `1000ms`); `chudu.go:148` `UpdateChannelAim` (`C514`). | ✅ Khớp 100% |

---

## 3. Kiểm kê Assets, Skin & Âm thanh theo từng chiêu
- Chu Du (`10000112`) dùng bộ `buff_zhouyu_*.swf`, `bullet/zhouyu_r01.mp3` trong `BuffTemplate_table.xml` và `SkillTemplate` `388100..388431`.

---

## 4. Checklist 8 đầu mục & Parity Score
1. Chỉ số & Assets: **100%**
2. Đánh thường (`388100` gỡ `388141`): **100%**
3. Nội tại & Spawn (`388101..388104`, `388141`, thiêu đốt `2.5%` + lây `120px`, `OnKill`/`OnAssist`): **100%**
4. Chiêu E (`388201` tích trữ + tự đẩy + `5x +5 MP` + hỏa cầu `388206` + đất cháy `388213`): **100%**
5. Chiêu Space (`388301` đa mục tiêu toàn map + kích nổ hỏa cầu): **100%**
6. Chiêu R (`388401` `channel` `C514` + nón `15°` 2 vòng + kích nổ hỏa cầu): **100%**
7. Phi chức năng (`IsMoveLocked`, `OnTakeDamage` CC/Silence/Death, `bot_tank_kits.go:974`): **100%**
8. Dual-layer Test (`chudu_test.go` & `chudu_dispatch_test.go`, Gate D APPROVED): **100%**

**Tổng Parity Score: 100%**
