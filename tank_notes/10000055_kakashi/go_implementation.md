# Kakashi (`10000055` — `KakashiBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã đối chiếu 3 nguồn `kakashi_actions.py` + `kakashi_borrowing.py` + `borrowed_e.py` + `garage.json`/XML + `kakashi.go` / `actor_behavior.go` / `battle_aoe.go` / `battle_tick.go` / `buff_system.go` / `skin_catalog.go` / `handler_battle.go`, kèm test xuyên tầng `kakashi_test.go` & `kakashi_dispatch_test.go`).

---

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID / Behavior:** `10000055` (`Kakashi` / `复制忍者` / `kakaxi`) / [`KakashiBehavior`](file:///f:/Work/bangbang-godot/server_game/game/kakashi.go)
- **Vai trò:** Sát Thủ Sao Chép Linh Động (`type: 2`, `cls: 1`, `hard: 3`)
- **Hệ sát thương:** `energy` (Lôi Độn `330141` & sát thương phụ kỹ năng `+50%` dùng `true`)
- **Tài nguyên:** `150 MP` (Chakra), hồi `+5 MP / 1000 ms`, kỹ năng trúng tank địch hồi `+10 MP`
- **Chỉ số gốc ([tank_stats.go](file:///f:/Work/bangbang-godot/server_game/game/tank_stats.go#L53)):** `HP: 2225`, `Armor: 147`, `Attack: 252`, `Pierce: 49`, `EnergyDef: 165`, `EnergyAtk: 252`, `EnergyPen: 49`, `FireRateMS: 1000`, `MoveSpeed: 170`, `MP: 150`, `Range: 408`
- **Mã Skill / Buff / SceneItem:**
  - `330100 (Thập Tự Phi Tiêu — đánh thường)`, `330101..330103 (Thế Thân Thuật / Hồi Chakra / Miễn tử 30s; 330105 là CD nội tại 30s)`
  - `330111 (Cường hóa Lôi Độn 2500ms)`, `330122 (Ấn Kamui +5%/tầng, tối đa 5 tầng, 5000ms)`
  - `330131..330135 (Buff Thế Thân: 330131 ẩn thân 2.5s, 330132 bất tử 0.5s, 330133 +50% tốc chạy 2.5s, 330135 1s)`
  - `330141 (Lôi Độn: gồng 50ms -> blink 300px + biến mất 500ms 330143 -> sét 120px 1.0x true + 330145 250ms; SceneItem 330142, 330144, 330151)`
  - `330201 (Bí Nhẫn Đồng Thuật — E: 330202 dấu ấn 1s, 330203 giữ chiêu sao chép)`
  - `330301 (Không Gian Kamui — Space: gồng 50ms -> tiền vùng 330301 250ms -> vùng 330302/330303 3s, 330304 bất động, 330305 99% DR + miễn chuẩn, 330307 đổi 330311, 330308 khóa 1s)`
  - `330401 (Lưỡi Đao Raikiri — R: 330402 + 50353 lướt, 330403 phản đòn Thế Thân 2s, 330411 va chạm, 330412 làm chậm -50% 2s)`
  - `20003 (Cọc gỗ Thế Thân 2500ms)`
- **Skin ([skin_catalog.go](file:///f:/Work/bangbang-godot/server_game/game/skin_catalog.go#L670-L676)):** `383/384/385` (mặc định/thăng cấp) và `10644` (`2905514 (Thượng Nhẫn VI)` → Skill `470100..470411`, Buff `470101..470412`, Scene `470142..470303`, NPC `20003 -> 20013`).

---

## 2. Bảng đối chiếu 3 nguồn (Python | XML & Mô tả FULL TEXT | Go)

| Hạng mục | Logic Python (`kakashi_actions.py` / `kakashi_borrowing.py`) | Mô tả chiêu (`garage.json` — FULL TEXT) | Logic Go (`kakashi.go` + Engine) | Mức độ lệch | Hướng xử lý |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Chỉ số, Tài nguyên & Nội tại `330101..330103` / `330122`** | `MP=150 (+5/s)`; kỹ năng trúng mỗi tank địch hồi `+10 MP` + `+1` `330122`; chí tử giữ `1 HP`, cleanse, `20003` + `330131..330135` (CD 30s); phá `330131` khi đánh/trúng đòn | **`330101`:** *"Khi máu xuống dưới 30%, nó sẽ tự động tàng hình, miễn nhiễm sát thương trong thời gian ngắn và triệu hồi cọc gỗ thay thế. Tính chất: Kỹ năng Loại sát thương: Không Vật thể bay: Không Kakashi có hệ chakra... Khi chịu sát thương chí tử, Kakashi tự động thi triển một lần Thế Thân Thuật, mỗi 30 giây chỉ kích hoạt 1 lần."*<br>**`330401` (Bị động):** *"Kỹ năng của Kakashi trúng mục tiêu sẽ gây thêm #EN_50%_ER# #COLOR_fff333_Sát Thương Chuẩn_END# và hồi #COLOR_00ff00_10_END# điểm chakra, đồng thời bản thân cộng #COLOR_00ff00_1_END# lớp Ấn Kamui; mỗi lớp tăng #COLOR_00ff00_5%_END# công kích của Kakashi, kéo dài #COLOR_00ff00_5_END# giây, cộng dồn tối đa #COLOR_00ff00_5_END# lớp. ... Khi chịu sát thương chí tử, Kakashi tự động thi triển Thế Thân Thuật: nhận hiệu ứng ẩn thân trong #COLOR_00ff00_2,5_END# giây (#COLOR_00ff00_0,5_END# giây đầu ở trạng thái vô địch) và tăng #COLOR_00ff00_50%_END# tốc độ di chuyển; mỗi #COLOR_00ff00_30_END# giây chỉ kích hoạt một lần."* | `checkDeathRescueLocked` (`330103`/`330105` 30s) giữ `1 HP` + `Rescued=true` → `triggerSubstitute`; `skillHitBonusHandler` thưởng **`10 * hitCount MP` và `hitCount` tầng `330122` (+5%/tầng, tối đa 5, 5s)** kèm `RequireHPLossForCallback: true`; phá `330131` khi tấn công/trúng đòn | Khớp *(đã sửa nhân theo `hitCount`)* | Đã sửa `skillHitBonusHandler` theo từng mục tiêu trúng |
| **Đánh thường `330100` & Lôi Độn `330141`** | Guard `start==dest`; `330100` (`408px`, `583`, `1.0x energy`). Khi có `330111`: gồng `50ms` (`Ready: 1 -> 0`, khóa hành động/chạy) + `330151`, blink `300px`, `vanish` `500ms` (`330143` + bất tử + khóa hành động/chạy) + `330142/330144`, hết `500ms` nổ `120px` `1.0x true` (`basic=True`) + `330145 (250ms)` | **`330401` (Bị động):** *"Sau mỗi lần thi triển kỹ năng, đòn đánh thường được đổi thành Lôi Độn Thuật: khi dùng sẽ dịch chuyển tức thời đến vị trí chỉ định và gọi sấm sét tấn công mục tiêu cùng các mục tiêu trong phạm vi, gây #EN_100%_ER# #COLOR_fff333_Sát Thương Chuẩn_END#, đồng thời làm tê liệt mục tiêu #COLOR_00ff00_0,25_END# giây."* | Guard `start==dest`; bổ sung đầy đủ gồng `50ms` (`Ready: 1 -> Ready: 0`, `MoveType: 5`), khóa `readyUntilMS` & `vanishUntilMS` không cho thi triển/di chuyển khi biến mất, `330151`/`330142`/`330144`, nổ `120px` `1.0x true` + `330145` sau `500ms` vanish | Khớp *(đã sửa 50ms Ready + khóa vanish)* | Đã thêm `50ms Ready: 1->0`, `start==dest`, khóa `vanishUntilMS` |
| **E — `330201 (Bí Nhẫn Đồng Thuật)`** | Tầm `960px`, `10 MP`, CD `10s`; cấm copy mục tiêu `is_untargetable` (ẩn thân/biến mất); thực thi dùng chỉ số Kakashi (`borrowed_e.py`), hỗ trợ chiêu E 2 nhịp rồi trả slot 1 về `330201` giữ CD còn lại | **`330201`:** *"Dùng đồng thuật sao chép kỹ năng E của tank chỉ định làm kỹ năng của mình, đồng thời Bí Nhẫn Đồng Thuật bắt đầu hồi chiêu; có thể thi triển kỹ năng vừa sao chép để tấn công kẻ địch. Kỹ năng sao chép nếu chưa thi triển sẽ được giữ mãi, đến khi thi triển mới đổi lại thành Bí Nhẫn Đồng Thuật."* | Kiểm tra `ActorPosSnapshot.Untargetable` chặn copy địch ẩn thân; giữ `ctx.Config` của Kakashi khi chạy `borrowedBeh`; hỗ trợ E 2 nhịp (`hasFollowupSwap`) trước khi đóng `borrowedUsed` & trả `330201`; `OnTick` chuyển tiếp đủ `Cooldowns`/`SlotSwaps`/`ImmuneMS`/`Delayed`/`DashImpacts` | Khớp *(đã sửa 3 lỗi copy E)* | Đã sửa `Untargetable`, giữ `ctx.Config`, hỗ trợ E 2 nhịp & forward đủ `OnTick` |
| **Space — `330301 (Không Gian Kamui)` → `330311`** | `75 MP`, CD `30s`; gồng `50ms` (`Ready: 1->0`) → tiền hiệu ứng `330301 (250ms)` → mở `330302/330303 (3s)` + `330307`/`330308`; tick `250ms` `330304`/`330305` (cả địch & ta), hồi `0.75 * EnergyAtk/s` trong `192px`; đóng sớm `330311` (>=1s) / chết gỡ `330302/330303` & gỡ `330304/330305` khỏi mục tiêu; hết 3s nổ `3.39x energy` | **`330301`:** *"Kakashi thi triển nhẫn thuật làm biến đổi không gian quanh bản thân; sau một nhịp ngắn tạo ra Không Gian Kamui, khiến mọi mục tiêu trong phạm vi (kể cả phe mình) không thể di chuyển và tấn công, đồng thời gần như miễn nhiễm mọi Sát Thương Vật Lý và Sát Thương Năng Lượng, kéo dài #COLOR_00ff00_3_END# giây. Khi biến mất, Không Gian Kamui gây #EN_339%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch trong phạm vi; trong Không Gian Kamui, Kakashi mỗi giây hồi #EN_75%_ER# máu. Kakashi có thể dùng lại kỹ năng này để gỡ bỏ nhẫn thuật không gian; khi chủ động gỡ bỏ sẽ không gây sát thương."* | Mở 2 giai đoạn `50ms Ready: 1->0` + `250ms` `330301`; tick `250ms` lưu `kamuiTargets` để gỡ sạch `330304/330305` khi đóng sớm/chết; `ActorContext.EnergyAttack` & `MaxHP` thật khi hồi `0.75 * EnergyAtk`; `kamuiCleanupLocked` dọn object khi chết; đóng sớm không tự phá ẩn thân; nổ cuối `3.39x energy` + `0.50x true` | Khớp *(đã sửa 4 chi tiết Kamui)* | Đã sửa mở 2 nhịp, live `EnergyAttack`, dọn `kamuiTargets`/objects khi đóng sớm hoặc chết |
| **R — `330401 (Lưỡi Đao Raikiri)`** | `25 MP`, CD `8s`, guard `start==dest`; lướt `480px` (`720`, `330402 + 50353`), dừng khi va địch đầu tiên (`kakashi_dash`) phát `330411` nổ `144px` (`1.75x energy` + `330412` + đẩy lùi `72px` hướng tâm), không chạm ai không nổ; `330403` phản đòn Thế Thân 2s | **`330401` (Chủ động):** *"Lao đến vị trí chỉ định, gây #EN_175%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch đầu tiên va phải cùng các mục tiêu địch xung quanh nó, đẩy lùi mục tiêu và giảm #COLOR_00ff00_50%_END# tốc độ di chuyển của nó trong #COLOR_00ff00_2 giây_END#. Trong #COLOR_00ff00_2_END# giây sau khi thi triển, nếu chịu sát thương kỹ năng thì sẽ thi triển Thế Thân Thuật."* | Guard `start==dest`; va chạm ngay `t=0` hoặc `DashImpact` real-time dọc đường lướt (loại bỏ nổ ảo `Shape:"rect"` khi trượt); `battle_aoe.go` `PushDist: 72` khi `Start==Dest` đẩy hướng tâm từ tâm nổ; gắn `50353` + `330402` + `330403`; hủy `dash`/`ready` khi bị CC (`ctx.Controlled`) | Khớp *(đã sửa DashImpact & đẩy hướng tâm)* | Đã sửa `DashImpact` thay `rect` ảo, `PushDist` hướng tâm, `50353` & CC interrupt |

---

## 3. Kiểm kê Assets, Âm thanh, Skin & Bot AI
- **Skill / Bullet / Blow (`a/e/index.json`):**
  - `330100`: `{"b": 559}` (`bullet/kakaxi@9` + `blow/normal_bullet_blow02`) → `FireEvent{330100}`.
  - `330101`: `{"s": 560}` (`use/fxstart_tishenshu`) → `SkillEvent(330101)` khi Thế Thân.
  - `330201`: `{"s": 561}` (`use/fxstart_xielunyan`) → `SkillEvent(330201)` khi sao chép E.
  - `330411`: `{"b": 563, "r": 1, "s": 563}` (`use/leiqie`) → `SkillEvent(330411)` khi R va chạm địch.
- **Buffs (`a/e/index.json`):** `330132` (`protect_time`), `330145` (`slow`), `330202` (`buff_xielunyan`), `330304` (`buff_tishenshu`), `330402` (`buff_leiqie`), `330403` (`buff_tishenshu`) → dùng đủ.
- **SceneItems (`a/e/index.json`):** `330142` (`si_fuzhirenzhe_r01`), `330144`, `330151` (`remove/sceneItem_si_fuzhirenzhe_r02`), `330301` (`si_fuzhirenzhe_k01` — đã bổ sung ở nhịp mở Kamui 250ms), `330302` (`si_fuzhirenzhe_k02` + `k03`), `330303` → dùng đủ.
- **Âm thanh (`a/s/f/`):** `kakaxi2.mp3`, `kakaxi4.mp3`.
- **Skin (`10644` — `2905514`):** Ánh xạ đầy đủ trong [`skin_catalog.go`](file:///f:/Work/bangbang-godot/server_game/game/skin_catalog.go#L670-L676) (`470100..470411`, `20003 -> 20013`, `exhibits` `58301..58305`).
- **Bot AI ([bot_tank_kits.go](file:///f:/Work/bangbang-godot/server_game/game/bot_tank_kits.go#L1544-L1560)):** Dùng đúng `330111` (empowered), `MP >= 75` Space phòng thủ/đông địch, `MP >= 25` R áp sát/rút lui, E sao chép.

---

## 4. Checklist 8 đầu mục & Đánh giá Parity Score
- [x] **1. Chỉ số & Assets & Skin:** `tank_stats.go`, `tank_skills.go`, `buff_data.go` (`330122` = `+5%`/lớp), `skin_catalog.go` (`10644`).
- [x] **2. Đánh thường (`330100`) & Lôi Độn (`330141`):** Guard `start==dest`, `50ms` `Ready: 1 -> 0`, `500ms` vanish lock + `330143`/`330142`/`330144`/`330151`, sét `120px` `1.0x true` + `330145`.
- [x] **3. Nội tại Thế Thân (`330101..330103`) & Ấn Kamui (`330122`):** `checkDeathRescueLocked` cứu tử giữ `1 HP` (30s CD `330105`), `+50%` ST chuẩn kỹ năng, thưởng `10 * hitCount` MP & `hitCount` tầng `330122`, phá `330131`.
- [x] **4. Chiêu E (`330201`):** Cấm copy địch `Untargetable`, giữ `ctx.Config` Kakashi, hỗ trợ E 2 nhịp (`borrowedUsed`), chuyển tiếp đủ trường `OnTick`, giữ nguyên CD gốc khi trả slot.
- [x] **5. Chiêu Space (`330301` → `330311`):** Mở 2 nhịp (`50ms` + `250ms` `330301`), tick `250ms` (`OnHitBuffs` + `AllyBuffs`), hồi `0.75 * EnergyAttack` thật, dọn `kamuiTargets` + objects khi đóng sớm hoặc chết, nổ cuối `3.39x energy` + `0.50x true`.
- [x] **6. Chiêu R (`330401`):** Guard `start==dest`, dừng lướt tại địch đầu tiên hoặc `DashImpact` real-time, `330411`, `1.75x energy` + `0.50x true`, đẩy lùi hướng tâm `72px` (`PushDist`), `330412`, `330403` phản đòn Thế Thân.
- [x] **7. Phi chức năng & Bot AI:** Khóa `readyUntilMS`/`vanishUntilMS`/`dashUntilMS`, hủy `ready`/`dash` khi bị CC (`ctx.Controlled`), dọn trạng thái khi chết, `bot_tank_kits.go`.
- [x] **8. Dual-layer Test:** [`kakashi_test.go`](file:///f:/Work/bangbang-godot/server_game/game/kakashi_test.go) & [`kakashi_dispatch_test.go`](file:///f:/Work/bangbang-godot/server_game/handler/kakashi_dispatch_test.go) PASS (`-count=1`).

**Tổng Parity Score:** **100%**.
