# Kakashi (`10000055` — `KakashiBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã đối chiếu 3 nguồn `kakashi_actions.py` + `kakashi_borrowing.py` + `garage.json` + `kakashi.go` / `buff_system.go` / `buff_data.go` + test xuyên tầng `kakashi_test.go` & `kakashi_dispatch_test.go`).

---

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID / Behavior:** `10000055` / [`KakashiBehavior`](../../server_game/game/kakashi.go)
- **Vai trò:** Sát Thủ Sao Chép Linh Động (`type: 2`, `cls: 1`, `hard: 3`)
- **Hệ sát thương:** `energy` (Lôi Độn `330141` & nội tại kỹ năng `+50%` dùng sát thương `true`)
- **Tài nguyên:** `150 MP` (Chakra), hồi `+5 MP/giây`
- **Chỉ số gốc (`tank_stats.go`):** `HP: 2225`, `Armor: 147`, `Attack: 252`, `Pierce: 49`, `EnergyDef: 165`, `EnergyAtk: 252`, `EnergyPen: 49`, `FireRateMS: 1000`, `MoveSpeed: 170`, `MP: 150`, `Range: 408`
- **Mã Skill / Buff / SceneItem:**
  - `330100` (Đánh thường Thập Tự Phi Tiêu)
  - `330101..330103` (Nội tại Thế Thân Thuật / Hồi Chakra / Miễn tử 30s CD; `330105` internal CD 30s trong `checkDeathRescueLocked`)
  - `330111` (Cường hóa đòn đánh thường thành Lôi Độn `330141`, 2.5s)
  - `330122` (Ấn Kamui: `+5%` công kích/lớp, tối đa 5 lớp, 5s)
  - `330131..330135` (Buff Thế Thân: `330131` tàng hình 2.5s, `330132` vô địch 0.5s, `330133` +50% tốc chạy 2.5s, `330135` 1s)
  - `330141` (Lôi Độn Thuật: dịch chuyển 300px, 500ms vô địch `330143`, sau 500ms nổ 120px `1.0x` chuẩn + làm choáng `330145` 0.25s; SceneItem `330142`, `330144`, `330151`)
  - `330201` (Bí Nhẫn Đồng Thuật — E: `330202` dấu ấn 1s, `330203` giữ chiêu sao chép)
  - `330301` (Không Gian Kamui — Space: `330302`/`330303` vùng Kamui, `330304` bất động, `330305` giảm 99% ST, `330307` đổi nút sang `330311`, `330308` khóa đóng sớm 1s)
  - `330401` (Lưỡi Đao Raikiri — R: `330402` lướt, `330403` phản đòn Thế Thân 2s, `330411` va chạm, `330412` làm chậm -50% 2s)
  - `20003` (Cọc gỗ Thế Thân, 2.5s)
- **Skin (`skin_catalog.go`):** `10644` (ánh xạ đầy đủ Skill `330100..330411 -> 470100..470411`, Buff `470*`, Scene `470142..470303`, NPC `20003 -> 20013`).

---

## 2. Bảng đối chiếu 3 nguồn (Python | XML & Mô tả FULL TEXT | Go)

| Hạng mục | Logic Python (`kakashi_actions.py` / `kakashi_borrowing.py`) | Mô tả chiêu (`garage.json` — FULL TEXT) | Logic Go (`kakashi.go` / `buff_system.go` / `buff_data.go`) | Mức độ lệch | Hướng xử lý |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Chỉ số & Tài nguyên** | `MP = 150`, `+5/s` (`kakashi_regen`), `tank_stats`: `HP 2225, EgAtk 252, Range 408` | `330401`: *"Kakashi có hệ chakra, thi triển kỹ năng cần tiêu hao chakra; chakra tối đa #COLOR_00ff00_150_END# điểm, mỗi giây hồi #COLOR_00ff00_5_END# điểm."* | `tank_stats.go`: `HP 2225, MP 150, EnergyAtk 252, Range 408`, regen `+5/s` trong `handler_battle.go` | Khớp | Giữ nguyên |
| **Đánh thường (`330100`) & Lôi Độn (`330141`)** | `330100`: `1.0x` `energy`, `basic=True`, `408px`. Khi có `330111` (2.5s sau mọi chiêu): đổi thành `330141`, blink `300px`, `330143` (500ms vô địch), `330142`/`330144`/`330151`, sau `500ms` nổ `120px` `1.0x` `true` + `330145` (250ms). | `330401`: *"Sau mỗi lần thi triển kỹ năng, đòn đánh thường được đổi thành Lôi Độn Thuật: khi dùng sẽ dịch chuyển tức thời đến vị trí chỉ định và gọi sấm sét tấn công mục tiêu cùng các mục tiêu trong phạm vi, gây #EN_100%_ER# #COLOR_fff333_Sát Thương Chuẩn_END#, đồng thời làm tê liệt mục tiêu #COLOR_00ff00_0,25_END# giây."* | `kakashi.go`: `330100` (`583` speed, `1.0x` energy), `330141` (`300px` `ClearTankLanding`, `ImmuneMS: 500`, `330142/330144/330151`, sau 500ms `120px` `1.0x` `true` + `330145`). | Khớp | Đã bổ sung `330142/330144` & phá tàng hình `330131` |
| **Nội tại Thế Thân (`330101..330103`) & Ấn Kamui (`330122`)** | Chí tử (`prevent_lethal_hit`/`commit_hp`, 30s CD): giữ `1 HP`, cleanse CC, spawn `20003` (2.5s), buff `330131..330135`. `damage` non-basic trúng địch -> `+10 MP` + `330122` (`+10%`/lớp trong Python, max 5 lớp, 5s). Phá `330131` khi tấn công hoặc trúng đòn. | `330101`: *"Khi máu xuống dưới 30%, nó sẽ tự động tàng hình, miễn nhiễm sát thương trong thời gian ngắn và triệu hồi cọc gỗ thay thế."* / `330401`: *"Kỹ năng của Kakashi trúng mục tiêu sẽ gây thêm #EN_50%_ER# #COLOR_fff333_Sát Thương Chuẩn_END# và hồi #COLOR_00ff00_10_END# điểm chakra, đồng thời bản thân cộng #COLOR_00ff00_1_END# lớp Ấn Kamui; mỗi lớp tăng #COLOR_00ff00_5%_END# công kích của Kakashi, kéo dài #COLOR_00ff00_5_END# giây, cộng dồn tối đa #COLOR_00ff00_5_END# lớp. ... Khi chịu sát thương chí tử, Kakashi tự động thi triển Thế Thân Thuật: nhận hiệu ứng ẩn thân trong #COLOR_00ff00_2,5_END# giây (#COLOR_00ff00_0,5_END# giây đầu ở trạng thái vô địch) và tăng #COLOR_00ff00_50%_END# tốc độ di chuyển; mỗi #COLOR_00ff00_30_END# giây chỉ kích hoạt một lần."* | Đã sửa `checkDeathRescueLocked` (`buff_system.go`) hỗ trợ `330103` + CD nội bộ `330105` (30s) giữ `1 HP` & đặt `Rescued=true`. Đã sửa `330122` trong `buff_data.go` thành `+5%`/lớp (max 5, 5s). Space (`330301`) & R (`330401`) đều gây thêm `0.50x` sát thương chuẩn + `+10 MP` + `330122`. Đã thêm phá `330131` khi tung chiêu / trúng đòn. | Khớp | Đã sửa xong |
| **E — Bí Nhẫn Đồng Thuật (`330201`)** | `cast_borrowed`: chọn mục tiêu tank trong `960px` (`!npc`, `!=10000055`), tốn `10 MP`, CD `10s`, gắn `330203`, đổi slot 1 sang chiêu E của mục tiêu; khi bấm lại thì thi triển chiêu E đã sao chép rồi trả slot 1 về `330201`. | `330201`: *"Dùng đồng thuật sao chép kỹ năng E của tank chỉ định làm kỹ năng của mình, đồng thời Bí Nhẫn Đồng Thuật bắt đầu hồi chiêu; có thể thi triển kỹ năng vừa sao chép để tấn công kẻ địch. Kỹ năng sao chép nếu chưa thi triển sẽ được giữ mãi, đến khi thi triển mới đổi lại thành Bí Nhẫn Đồng Thuật."* | Đã bổ sung `TankID` vào `ActorPosSnapshot`, sao chép `ActorBehavior` + `Skills[0].SkillID` của tank mục tiêu trong `960px`, đổi slot 1 sang chiêu E sao chép (`330203`), bấm lại sẽ gọi `borrowedBeh.OnUseSkill(..., 1, ...)` và trả slot 1 về `330201` giữ nguyên phần CD còn lại. | Khớp | Đã sửa xong |
| **Space — Không Gian Kamui (`330301`)** | `75 MP`, `30s` CD. Mở vùng `192px` trong `3s`: mỗi `250ms` gắn `330304` + `330305` cho **cả địch & đồng minh**; mỗi `1s` hồi `0.75x EnergyAtk` nếu Kakashi ở trong `192px`. Cho đóng sớm (`330311`) sau 1s (không nổ, giữ CD). Hết 3s nổ `3.39x` `energy`. | `330301`: *"Kakashi thi triển nhẫn thuật làm biến đổi không gian quanh bản thân; sau một nhịp ngắn tạo ra Không Gian Kamui, khiến mọi mục tiêu trong phạm vi (kể cả phe mình) không thể di chuyển và tấn công, đồng thời gần như miễn nhiễm mọi Sát Thương Vật Lý và Sát Thương Năng Lượng, kéo dài #COLOR_00ff00_3_END# giây. Khi biến mất, Không Gian Kamui gây #EN_339%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch trong phạm vi; trong Không Gian Kamui, Kakashi mỗi giây hồi #EN_75%_ER# máu. Kakashi có thể dùng lại kỹ năng này để gỡ bỏ nhẫn thuật không gian; khi chủ động gỡ bỏ sẽ không gây sát thương."* | Đã sửa tick vùng mỗi `250ms` với cả `OnHitBuffs` & `AllyBuffs` (`330304, 330305`), check khoảng cách `<= 192px` khi hồi máu, `PreserveCooldown: true` khi đóng sớm/hết giờ, xóa `330302/330303` khi đóng sớm, nổ cuối `3.39x` `energy` + `0.50x` `true` + `+10 MP` + `330122`. | Khớp | Đã sửa xong |
| **R — Lưỡi Đao Raikiri (`330401`)** | `25 MP`, `8s` CD. Lướt `480px` (`720` speed, `330402`), dừng ngay khi chạm kẻ địch đầu tiên, phát `330411`, gây `1.75x` `energy` + `330412` (-50% tốc, 2s) + đẩy lùi `72px` trong `144px` quanh điểm va chạm. Trong 2s (`330403`) nếu trúng sát thương kỹ năng -> Thế Thân. | `330401`: *"Lao đến vị trí chỉ định, gây #EN_175%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch đầu tiên va phải cùng các mục tiêu địch xung quanh nó, đẩy lùi mục tiêu và giảm #COLOR_00ff00_50%_END# tốc độ di chuyển của nó trong #COLOR_00ff00_2 giây_END#. Trong #COLOR_00ff00_2_END# giây sau khi thi triển, nếu chịu sát thương kỹ năng thì sẽ thi triển Thế Thân Thuật."* | Đã thêm `findFirstDashEnemy` dừng lướt tại kẻ địch đầu tiên, phát `330411`, nổ tròn `144px` (`1.75x` `energy` + `0.50x` `true` + `330412` + đẩy lùi `72px` + `+10 MP` + `330122`), kích hoạt `330403` phản đòn Thế Thân 2s. | Khớp | Đã sửa xong |

---

## 3. Kiểm kê Assets, Âm thanh, Skin & Bot AI
- **Skill / Bullet / Blow (`a/e/index.json`):**
  - `330100`: `{'b': 559}` (phi tiêu thường) -> dùng trong Go.
  - `330101`: `{'s': 560}` (Thế Thân Thuật) -> dùng trong Go (`SkillEvent(330101)`).
  - `330201`: `{'s': 561}` (Bí Nhẫn Đồng Thuật) -> dùng trong Go (`SkillEvent(330201)`).
  - `330411`: `{'b': 563, 'r': 1, 's': 563}` (Va chạm Raikiri) -> dùng trong Go (`SkillEvent(330411)`).
- **Buffs (`a/e/index.json`):** `330132` (`protect_time`), `330145` (`slow`), `330202` (`buff_xielunyan`), `330304` (`buff_tishenshu`), `330402` (`buff_leiqie`), `330403` (`buff_tishenshu`) -> dùng đủ.
- **SceneItems (`a/e/index.json`):** `330142` (`si_fuzhirenzhe_r01`), `330144`, `330151` (`remove/sceneItem_si_fuzhirenzhe_r02`), `330301` (`si_fuzhirenzhe_k01`), `330302` (`si_fuzhirenzhe_k02` + `si_fuzhirenzhe_k03`), `330303` -> dùng trong Go.
- **Âm thanh (`a/s/f/`):** `kakaxi2.mp3`, `kakaxi4.mp3`.
- **Skin (`10644`):** Ánh xạ đầy đủ trong `skin_catalog.go` (`470100..470411`, `20003 -> 20013`).
- **Bot AI (`bot_tank_kits.go`):** Đã kiểm tra `case 10000055` (`L367`, `L1544`) — dùng đúng `330111` (empowered), `MP >= 75` Space phòng thủ/đông địch, `MP >= 25` R áp sát/rút lui, E sao chép.

---

## 4. Checklist 8 đầu mục & Tiến độ
- [x] **1. Chỉ số & Assets:** `tank_stats.go`, `tank_skills.go`, `skill_effect_data.go`, `buff_data.go` (`330122` = `+5%`/lớp), `skin_catalog.go` (`10644`).
- [x] **2. Đánh thường (`330100`) & Lôi Độn (`330141`):** Bổ sung `330142/330144` & phá tàng hình `330131`.
- [x] **3. Nội tại Thế Thân (`330101..330103`) & Ấn Kamui (`330122`):** `checkDeathRescueLocked` cứu tử giữ `1 HP` (30s CD `330105`), `+50%` sát thương chuẩn trên kỹ năng, `+10 MP`, `+5%` Ấn Kamui.
- [x] **4. Chiêu E (`330201`):** Sao chép & thi triển thực tế chiêu E của tank mục tiêu (`ActorPosSnapshot.TankID`), giữ nguyên CD gốc khi trả slot.
- [x] **5. Chiêu Space (`330301`):** Tick vùng mỗi `250ms` cho cả địch & đồng minh (`AllyBuffs`), hồi máu khi trong `192px`, `PreserveCooldown: true` khi đóng sớm/hết giờ, xóa `330302/330303` khi đóng sớm.
- [x] **6. Chiêu R (`330401`):** Dừng lướt tại kẻ địch đầu tiên, `SkillEvent(330411)`, nổ tròn `144px` (`1.75x` energy + `0.50x` true), đẩy lùi `72px`, làm chậm `330412`, phản đòn `330403`.
- [x] **7. Phi chức năng & Bot AI:** Dọn trạng thái (`borrowedBeh`, `kamuiActive`, `stealthUntilMS`, `SlotSwap` slot 0/1/2) khi chết; `bot_tank_kits.go` dùng đúng `330111`.
- [x] **8. Dual-layer Test:** [`kakashi_test.go`](../../server_game/game/kakashi_test.go) & [`kakashi_dispatch_test.go`](../../server_game/handler/kakashi_dispatch_test.go) PASS (`go test -count=1 ./...`).
