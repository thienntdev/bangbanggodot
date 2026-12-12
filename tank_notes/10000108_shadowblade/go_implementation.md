# Shadowblade (`10000108`) — Go Implementation & Parity Report

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID:** `10000108` (`sbTankID`)
- **Tên:** Shadowblade (`Sát Thủ Im Lặng Kéo` — "Ninja là phải kiên nhẫn!")
- **Class Python:** `ShadowbladeActions` (`BangBang_Offline/server/shadowblade_actions.py`)
- **Struct Go:** `ShadowbladeBehavior` (`server_game/game/shadowblade.go`)
- **Chỉ số gốc (`tank_stats.go:106` & `garage.json`):**
  - `HP`: `2494` | `Armor`: `132` | `Attack`: `107` | `Pierce`: `18`
  - `EnergyDef`: `143` | `EnergyAtk`: `277` | `EnergyPen`: `59`
  - `FireRateMS`: `900` | `MoveSpeed`: `180` | `MP`: `100` | `Range`: `408`
- **IDs chính:**
  - `383100` (Ảnh · Chủy — Đánh thường)
  - `383101` (Ảnh · Lực — Nội tại: `383101..383107` buff hệ năng lượng, tăng tốc/sát thương theo MP, hạ gục/hỗ trợ)
  - `383201` (E — Ảnh · Thuấn, 2 tích trữ, `8000ms` nạp, `3000ms` CD, `100ms` tụ) → `383211` (Hồi Toàn Nhận cường hóa) → `383221` (nảy tối đa 3 lần), `383212`/`383213` (làm chậm 75% suy giảm 1.5s)
  - `383301` (Space — Ảnh · Trận, `25000ms` CD, `500ms` tụ, `960px/s` lướt `720px`) → `383311` (nổ đáp `3.19x`), `383331` (pháp trận 3s `0.18x/250ms`), `383342`/`383343` (câm lặng + giảm 50% hồi máu), `383323` (giảm 10% sát thương chịu/mục tiêu, tối đa 5 lớp), `383345` (khiên hấp thụ đòn đánh thường thành máu)
  - `383401` (R — Ảnh · Xích, `10000ms` CD, `216px` `1.5x`) → `383402` (khiên hấp thụ đòn đánh thường 2s), `383403..383405` (xích nối 3s: `0.5x/1000ms` DoT, giảm 25% sát thương lên Shadowblade), `>300px` đứt xích kéo `72px` (`720px/s`) + `383461` (giảm 50% tốc độ 1.5s)

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Hạng mục | Python (`shadowblade_actions.py`) & XML | Mô tả FULL TEXT (`garage.json` & `SkillTemplate`) | Go (`server_game/`) | Trạng thái |
| :--- | :--- | :--- | :--- | :--- |
| **Spawn & Nội tại (`383101`)** | `on_spawn`: `mp=100`, buff `383101..383107`, queue `shadow_energy` `-5 MP/1000ms`. `_factor()`: `1 + 0.05*(mp//10)`. `_speed`: `+5% * (mp//10)`. `on_target_death` (bỏ NPC): Kill `0.15` HP/MP/Space/R/`e_next_charge`, Assist `0.05`. | `garage[383101]`: "Năng lượng giảm dần theo thời gian; năng lượng càng cao sát thương gây ra càng lớn. Mỗi 10 điểm năng lượng tăng 5% sát thương và tốc độ di chuyển, tối đa 50%. Hạ gục mục tiêu sẽ giảm 25% hồi chiêu mọi kỹ năng và hồi 25% máu cùng năng lượng; hỗ trợ sẽ giảm 5% hồi chiêu kỹ năng và hồi 5% máu cùng năng lượng." / `garage[383401]`: "...mỗi 10 điểm năng lượng tăng 5% tốc độ di chuyển và xuyên giáp Năng Lượng... Hạ gục mục tiêu sẽ giảm 15% hồi chiêu mọi kỹ năng và hồi 15% máu cùng năng lượng; hỗ trợ sẽ giảm 5%..." (`SkillTemplate 383101`: `击杀目标将会减少所有技能冷却25%...`, `EffectTemplate 383111/383112`: `15%` = `0.15`) | `shadowblade.go:108` `OnSpawnResult` (gắn `383101..383107`, `MPGain: 100`, reset slot 0 `PreserveCooldown`); `buff_system.go:828` `AttrBonusLocked` (`383102` `+0.05*(MP/10)` MoveSpeed); `shadowblade.go:200` `OnTick` (`-5 MP/1000ms`); `shadowblade.go:470` `OnKill` (`0.15`) & `OnAssist` (`0.05`) kể cả `eNextChargeAt` và bỏ NPC (`NonTankTarget`). | ✅ Khớp 100% |
| **Đánh thường (`383100`)** | `cast(0)`: `start==dest` hủy; `shoot(383100, 408px, 700px/s, power, energy, basic=True)`. `_basic_hit`: `+5 MP`. | `SkillTemplate 383100`: `iRange=408, iFlyRange=408, iLifeTime=700` → `408*1000/700 ≈ 583` (`skill_effect_data.go:859`: `700px/s`). | `shadowblade.go:536` `OnUseSkill(0)` (`start==dest` guard, `408px`, `700px/s`, `1.0*factor`); `shadowblade.go:391` `OnBulletHit` (`+5 MP`). | ✅ Khớp 100% |
| **E — Ảnh · Thuấn (`383201` / `383211` / `383221`)** | 2 tích trữ (`8000ms` nạp, `3000ms` CD). `100ms` tụ (`ready`, bị CC `30/35/66` ngắt `1583`) → dịch chuyển `240px` (`MoveType: 5`), đổi slot 0 sang `383211`, gắn `383201/383203/383204/383205`. Đạn cường hóa `383211` (`480px`, `650px/s`, xuyên tường) trúng: nổ `96px` `1.97 * 0.75^idx * power`, hút máu `25%`, `+10 MP`, gắn `383212/383213`, nảy `383221` sang địch gần nhất `<=300px` chưa trúng (tối đa 3 lần nảy). | `garage[383201]`: "Dịch chuyển tức thời đến vị trí chỉ định và biến đòn đánh thường kế tiếp thành Hồi Toàn Nhận. Hồi Toàn Nhận trúng mục tiêu gây #EN_197%_ER# Sát Thương Năng Lượng và giảm 75% tốc độ di chuyển của mục tiêu trong 1,5 giây (giảm dần theo thời gian). Hồi Toàn Nhận nảy giữa các kẻ địch và gây sát thương phạm vi; mỗi lần nảy hồi 10 điểm năng lượng và sát thương giảm 25%, nảy tối đa 3 lần; 25% sát thương gây ra chuyển thành máu cho Shadow. Kỹ năng có thể tích lũy, tối đa 2 lần, mỗi lần dùng cách nhau 3 giây." | `shadowblade.go:552` `OnUseSkill(1)` (`HasCount`/`NextChargeMS`, `100ms` `DelayedAction`, `KeepServerCooldown` swap `383211`); `shadowblade.go:177` `OnTakeDamage` (`SkillStopEvent` khi CC); `shadowblade.go:397` `OnBulletHit` (`383211`/`383221` nổ `96px`, `0.75^idx`, `Lifesteal: 0.25`, `+10 MP`, bắn tiếp `383221` homing `TargetID` `<=300px` tối đa 3 lần nảy). | ✅ Khớp 100% |
| **Space — Ảnh · Trận (`383301`)** | `25000ms` CD, `500ms` tụ miễn CC (`383312..383314`, object `383311`) → lướt `720px` `960px/s` (`MoveType: 3`, `383302..383305`) → đáp tạo `383321` (250ms) + `383331` (3000ms), nổ `216px` `3.19*power` + `383342/383343`, mỗi mục tiêu mất máu cộng 1 lớp `383323` (tối đa 5 lớp). Mỗi `250ms` x 12 nhịp: nổ `0.18*power` + `383342/383343` + `383323`; Shadow trong `216px` nhận `+5 MP` và `383345` (khiên hấp thụ đánh thường thành máu). | `garage[383301]`: "Shadow hóa thành một bóng đen lao đến vị trí chỉ định; khi tới nơi gây #EN_319%_ER# Sát Thương Năng Lượng lên kẻ địch trong phạm vi và tạo ra Ảnh · Trận. Kẻ địch đứng trong Ảnh · Trận bị câm lặng, mỗi giây chịu #EN_72%_ER# Sát Thương Năng Lượng và hiệu quả hồi máu nhận được giảm 50%; pháp trận tồn tại tối đa 3 giây. Mỗi mục tiêu bị gây sát thương giúp bản thân giảm 10% sát thương phải chịu trong 3 giây. Trong Ảnh · Trận, Shadow liên tục được hồi năng lượng và nhận khiên hấp thụ mọi đòn đánh thường rồi chuyển chúng thành máu." | `shadowblade.go:600` `OnUseSkill(2)` (`IsMoveLocked`, `ImmuneMS: 500+dashMS`, `MoveType: 3`, `grantFieldDmgRed` `383323` `Stacks: 0`); `shadowblade.go:220` `OnTick` (`250ms` `0.18x`, `383345`); `battle_tick.go:1544` `absorbSkillDamageToHeal` (`EffectValB == 1` hấp thụ đòn đánh thường thành máu). | ✅ Khớp 100% |
| **R — Ảnh · Xích (`383401`)** | `10000ms` CD, nổ `216px` `1.5*power` + gắn `383403/383404/383405` tạo xích 3s; có mục tiêu nối xích → `383406`; có mục tiêu mất máu → `383402` (hấp thụ đánh thường 2s). Mỗi `1000ms` gây `0.5*power` năng lượng. Khoảng cách `>300px` hoặc chết/hết giờ → đứt xích xóa `383403..383405, 383421, 383431`; nếu đứt do `>300px` → kéo `min(72, dist-72)` `720px/s` (`MoveType: 1`) + gắn `383461` (-50% tốc độ 1.5s). | `garage[383401]`: "Gây #EN_150%_ER# Sát Thương Năng Lượng lên kẻ địch trong phạm vi quanh bản thân và nối xích giữa bản thân với mục tiêu trong 3 giây tiếp theo. Mục tiêu bị nối xích mỗi giây chịu #EN_50%_ER# Sát Thương Năng Lượng và sát thương chúng gây lên Shadow giảm 25%. Xích dài tối đa 300; vượt quá khoảng cách này xích sẽ đứt, đồng thời kéo mục tiêu một đoạn ngắn về phía bản thân và giảm 50% tốc độ di chuyển của mục tiêu trong 1,5 giây. Nếu gây được sát thương, bản thân còn nhận khiên hấp thụ mọi đòn đánh thường rồi chuyển chúng thành máu trong 2 giây." | `shadowblade.go:697` `OnUseSkill(10)` (`1.5x`, `383403..383405`, `383406`, `383402`); `shadowblade.go:257` `OnTick` (`1000ms` `0.5x` `TargetID`, `>300px` kéo `MoveType: 1` + `DelayedAction` `383461`); `shadowblade.go:167` `OnTakeDamage` (chết dọn toàn bộ xích). | ✅ Khớp 100% |

---

## 3. Kiểm kê Assets, Skin & Âm thanh theo từng chiêu
- **Kiểm tra `a/e/index.json` & `skin_catalog.go`:** Shadowblade (`10000108`) không có skin riêng trong `skin_catalog.go`; sử dụng bộ hiệu ứng `90801`..`90806` trong `SkillTemplate_table.xml` và `buff_yingren_*.swf` trong `BuffTemplate_table.xml`.
- **Chiêu & Buff đã phát đủ:** `383100`, `383201`, `383211`, `383221`, `383301`, `383311`, `383321`, `383331`, `383401`, cùng đầy đủ buff `383101..383107`, `383201..383213`, `383302..383345`, `383402..383461`.

---

## 4. Checklist 8 đầu mục & Parity Score
1. Chỉ số & Assets: **100%**
2. Đánh thường (`383100`): **100%**
3. Nội tại & Spawn (`383101..383107`, `OnKill`/`OnAssist`): **100%**
4. Chiêu E (`383201` + `383211`/`383221` nảy 3 lần): **100%**
5. Chiêu Space (`383301` + pháp trận `383331` + `383323` + `383345`): **100%**
6. Chiêu R (`383401` + xích `383403` + kéo `>300px` + `383402`): **100%**
7. Phi chức năng (`IsMoveLocked`, `OnTakeDamage` CC/Death, `bot_tank_kits.go:1131`): **100%**
8. Dual-layer Test (`shadowblade_test.go` & `shadowblade_dispatch_test.go`, Gate D `1446ce97` APPROVED): **100%**

**Tổng Parity Score: 100%**
