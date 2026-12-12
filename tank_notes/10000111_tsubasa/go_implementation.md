# Tsubasa (`10000111`) — Go Implementation & Parity Report

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID:** `10000111` (`tsbTankID`)
- **Tên:** Tsubasa (`Xạ thủ Đánh Lui Bắn Đạn` — "Cắn nuốt thời không, tiến về phía trước.")
- **Class Python:** `TsubasaActions` (`BangBang_Offline/server/tsubasa_actions.py`)
- **Struct Go:** `TsubasaBehavior` (`server_game/game/tsubasa.go`)
- **Chỉ số gốc (`tank_stats.go` & `garage.json`):**
  - `HP`: `2357` | `Armor`: `154` | `Attack`: `274` | `Pierce`: `26`
  - `EnergyDef`: `143` | `EnergyAtk`: `107` | `EnergyPen`: `18`
  - `FireRateMS`: `900` | `MoveSpeed`: `170` | `MP`: `150` | `Range`: `552`
- **IDs chính:**
  - `386100` (Đánh thường, `552px`, `1050px/s`, `1.5x` vật lý, `+5 MP`) → `386110` (nảy tối đa 3 lần `<=300px`, giảm `50%` mỗi lần nảy, `1275px/s`)
  - `386101` (Nội tại: `386111` khiên phản đạn dùng 1 lần `1500ms` → `386121` bắn trả `100% Attack` kẻ tấn công + đẩy lùi `72px` `240px/s`)
  - `386201` (E — Tốc Độ Vượt Người, 2 tích trữ, `6000ms` nạp, `3000ms` CD, `50 MP`, lướt `300px` `720px/s`, va chạm tướng địch/đồng minh nảy tiếp `300px` + định thân địch `386211` `1000ms`, gắn `386111` & `386232` `+50%` tốc đánh 2s)
  - `386301` (Space — Vô Lê Trên Không, `30000ms` CD, `50 MP`, `500ms` tụ → sút `2.94x` xuyên thấu `HitRadius: 132`, `+25 MP` + đẩy lùi `240px` `720px/s`)
  - `386401` (R — Hồi Toàn Xung Kích, `8000ms` CD, `25 MP`, `1.58x`, gắn `386402` chậm `75%` 1.5s + đẩy lùi `120px` `480px/s` + gắn `386403` `+100%` tốc chạy bản thân → `386411` bay về (`ReturnToCaster`), bắt bóng nhận `0.75x` CD R, khiên `386413` `1.5*Attack` 2s, `+50 MP`, `386111` 1.5s)

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Hạng mục | Python (`tsubasa_actions.py`) & XML | Mô tả FULL TEXT (`garage.json` & `SkillTemplate`) | Go (`server_game/`) | Trạng thái |
| :--- | :--- | :--- | :--- | :--- |
| **Spawn & Phản đạn (`386101`/`386111`/`386121`)** | `on_spawn`: `mp=150`, buff `386101`. `reflect_projectile`: tiêu thụ `386111` (1 lần/version), bắn `386121` (`power=attacker_ap, reflected=True, through_walls=True`) đẩy lùi `72px` (`240px/s`). | `garage[386201]`: "...trong 1,5 giây có thể hấp thụ vật thể bay của kẻ địch và bật lại một quả bóng mạnh mẽ... gây Sát Thương Vật Lý bằng (công kẻ tấn công × 100%) lên mục tiêu địch va phải và đẩy lùi mục tiêu." | `tsubasa.go:88` `OnSpawnResult`; `buff_system.go:68-70` (`386111` chuyển sang `projBlockAll`); `battle_tick.go:1727` (`AttackerAttack`); `tsubasa.go:142` `OnProjectileBlocked` (gỡ `386111`, bắn `386121` `RawOverride/RawFixed`, `OnBulletHit` đẩy `72px`). | ✅ Khớp 100% |
| **Đánh thường (`386100` → `386110`)** | `cast(0)`: `1.5x` (`1050px/s`), trúng `+5 MP`, nảy `386110` (`0.5x` mỗi lần, `1275px/s`) sang địch `<=300px` chưa trúng, tối đa 3 lần nảy. | `garage[386401]`: "Tốc độ bay của đạn đánh thường tăng 50%, sát thương đánh thường tăng 50%... đánh thường trúng mục tiêu hồi 5 điểm năng lượng. Đánh thường trúng mục tiêu nếu gần đó có mục tiêu địch khác sẽ nảy giữa các mục tiêu, mỗi lần nảy sát thương giảm 50%, nảy tối đa 3 lần." | `tsubasa.go:336` `OnUseSkill(0)` (`1.5x`, `1050px/s`); `tsubasa.go:254` `OnBulletHit` (`+5 MP`, bắn `386110` `TargetID`, `1275px/s`, `0.5x` mỗi lần, tối đa 3 lần). | ✅ Khớp 100% |
| **E — Tốc Độ Vượt Người (`386201`)** | 2 tích trữ (`6000ms` nạp, `3000ms` CD), `50 MP`, lướt `300px` `720px/s` (`386111`, `386232`, `386202`, `386221`). Va chạm tướng → nảy tiếp `300px` (`386231`), địch bị định thân `386211` (1s). CC/Chết hủy lướt. | `garage[386201]`: "Lao cực nhanh về hướng chỉ định và tăng 50% tốc độ đánh trong 2 giây tiếp theo; nếu va phải mục tiêu địch hoặc đồng đội, bản thân lao thêm một đoạn theo hướng chuột; nếu mục tiêu là kẻ địch còn Định Thân nó 1 giây. Kỹ năng có thể tích lũy, tối đa 2 lần, mỗi lần dùng cách nhau 3 giây." | `tsubasa.go:355` `OnUseSkill(1)` (`HasCount`/`NextChargeMS`, `ScaleDashSpeed(720)`, không trừ trùng MP); `tsubasa.go:189` `OnTick` (quét `36px` va chạm nảy `300px` + `386211`); `tsubasa.go:114` `OnTakeDamage`. | ✅ Khớp 100% |
| **Space — Vô Lê Trên Không (`386301`)** | `30000ms` CD, `50 MP`, `500ms` tụ (`386311/386312`, bị CC ngắt `1583`) → bắn `386301` (`2.94x`, `contact_radius=132`, xuyên tường/địch), trúng `+25 MP` + đẩy lùi `240px` (`720px/s`). | `garage[386301]`: "Cậu Bé Bóng Đá nhảy lên không và sút mạnh một quả bóng khổng lồ, gây #PH_294%_IC# Sát Thương Vật Lý lên mục tiêu địch trên đường và đẩy lùi một đoạn; mỗi mục tiêu địch trúng phải hồi cho Cậu Bé Bóng Đá 25 điểm năng lượng..." | `tsubasa.go:400` `OnUseSkill(2)` (`RunEx` vị trí sống, `HitRadius: 132`, `2.94x`, `Piercing`, `ThroughWalls`); `tsubasa.go:291` `OnBulletHit` (`+25 MP` + đẩy `240px` `720px/s`); `tsubasa.go:114` `OnTakeDamage`. | ✅ Khớp 100% |
| **R — Hồi Toàn Xung Kích (`386401`/`386411`)** | `8000ms` CD, `25 MP`, bắn `386401` (`1.58x`, xuyên tường) → `386402` (chậm 75% 1.5s) + đẩy `120px` (`480px/s`) + `386403` (+100% tốc chạy bản thân) + bắn bóng `386411` quay về; bắt bóng giảm `25%` CD R + khiên `386413` (`1.5*Attack` 2s) + `+50 MP` + `386111`. | `garage[386401]`: "Sút một quả bóng về hướng chỉ định, trúng mục tiêu gây #PH_158%_IC# Sát Thương Vật Lý, đẩy lùi mục tiêu và giảm 75% tốc độ di chuyển của mục tiêu trong 1,5 giây (giảm dần theo thời gian); nếu gây sát thương, Cậu Bé Bóng Đá còn được tăng 100% tốc độ di chuyển trong 1,5 giây; bóng trúng mục tiêu sẽ nảy ngược về, nếu bắt được bóng nảy về sẽ giảm 25% hồi chiêu kỹ năng này và nhận khiên hấp thụ #PH_150%_IC# sát thương cùng 50 điểm năng lượng." | `tsubasa.go:300` `OnBulletHit(386401)` (`386402`, đẩy `120px`, `386403`, bắn `386411` `ReturnToCaster: true, IgnoreActors: true`); `tsubasa.go:236` `ballCatchResultLocked` (`0.75` CD R, `386413`, `+50 MP`, `386111`). | ✅ Khớp 100% |

---

## 3. Kiểm kê Assets, Skin & Âm thanh theo từng chiêu
- Tsubasa (`10000111`) dùng bộ `buff_zuqiuxiaozi_*.swf` trong `BuffTemplate_table.xml` và `SkillTemplate` `386100..386411`.

---

## 4. Checklist 8 đầu mục & Parity Score
1. Chỉ số & Assets: **100%**
2. Đánh thường (`386100` + `386110` nảy 3 lần): **100%**
3. Nội tại phản đạn (`386111` -> `386121` 1 lần): **100%**
4. Chiêu E (`386201` tích trữ + va chạm nảy `300px` + `386211`): **100%**
5. Chiêu Space (`386301` `HitRadius: 132` + đẩy `240px`): **100%**
6. Chiêu R (`386401` đẩy `120px` + `386403` + `386411` `ReturnToCaster`): **100%**
7. Phi chức năng (`IsMoveLocked`, `OnTakeDamage`, không trừ trùng MP, `bot_tank_kits.go`): **100%**
8. Dual-layer Test (`tsubasa_test.go` & `tsubasa_dispatch_test.go`, Gate D APPROVED): **100%**

**Tổng Parity Score: 100%**
