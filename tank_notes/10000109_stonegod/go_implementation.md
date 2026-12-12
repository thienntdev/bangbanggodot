# Thạch Thần (`10000109`) — Go Implementation & Parity Report

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID:** `10000109` (`stoneTankID`)
- **Tên:** Thạch Thần (`Chống chịu Độn Đất Bảo Hộ` — "Trái tim bảo hộ!")
- **Class Python:** `StoneGodActions` (`BangBang_Offline/server/stonegod_actions.py`)
- **Struct Go:** `StoneGodBehavior` (`server_game/game/stonegod.go`)
- **Chỉ số gốc (`tank_stats.go` & `garage.json`):**
  - `HP`: `4632` | `Armor`: `243` | `Attack`: `236` | `Pierce`: `23`
  - `EnergyDef`: `214` | `EnergyAtk`: `107` | `EnergyPen`: `18`
  - `FireRateMS`: `1000` | `MoveSpeed`: `155` | `Range`: `336`
- **IDs chính:**
  - `384100` (Đánh thường, `336px`, `600px/s`, `1.0x` vật lý)
  - `384101` / `384103` (Nội tại: giảm tối đa `60%` sát thương kỹ năng theo máu đã mất + mỗi `3000ms` tạo khiên `384111` `5% MaxHP`)
  - `384201` (E1 — Độn Thổ 4s, hồi `5%` máu đã mất/`500ms`, sau `1000ms` ẩn thân `384208` + `384217/384218`) → `384211` (E2 — Trồi Lên `500ms`, `168px` `1.62x` vật lý + `384222` hất tung `1000ms` → `384223` làm chậm `2000ms`, sau đó mới hồi chiêu `8000ms`)
  - `384301` (Space — Nham Hồn Nộ Khải, `30000ms` CD, `300ms` tụ → lướt `480px` `960px/s`, va chạm tướng đầu tiên đồng minh/địch sẽ bám `5000ms` miễn CC & không thể bị chọn; mỗi `500ms` đồng minh nhận khiên `384334` `10% MaxHP` + `384335/384336`, địch chịu `0.35x` vật lý + `384337/384338`; kết thúc/mục tiêu chết nổ `384341` `168px` `2.24x` + `384342` choáng `1500ms` + khiên `384343` `20% MaxHP` cho đồng minh `<=168px`)
  - `384401` (R1 — Nộ Nham Phong Bạo `5000ms`, mỗi `500ms` vòng trong `<=120px` `0.25x` (`384411/384412`), vòng ngoài `120..192px` `1.25x` (`384411`), đủ 5 tầng `384414..384418` mở `384421` R2 bắn 5 đá xuyên `2.08x` + `384422/384423`)

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Hạng mục | Python (`stonegod_actions.py`) & XML | Mô tả FULL TEXT (`garage.json` & `SkillTemplate`) | Go (`server_game/`) | Trạng thái |
| :--- | :--- | :--- | :--- | :--- |
| **Spawn & Nội tại (`384101`/`384103`)** | `on_spawn`: gắn `384101` (`FixType=18, FixParam=-0.6` giảm ST kỹ năng theo % máu mất) + `384103`, queue `stone_shield` mỗi `3000ms` tạo `384111` (`5% MaxHP`). | `garage[384401]`: "Bị động: Máu càng thấp, sát thương kỹ năng phải chịu càng thấp, giảm tối đa 60%..." (XML `BuffTemplate 384101`: `nEffectType=201, nTypeParam=20 (AttrSkillDmgTaken), nFixType=18, fFixParam=-0.6`; `384103`: `nEffectType=60, fEffectValA=384111, iCoolTime=3000`). | `stonegod.go:108` `OnSpawnResult` (`384101`, `384103`, reset slot 1/10); `buff_system.go:837,909` `AttrBonusLocked` (`384101` `-0.6 * missingFrac`); `stonegod.go:349` `OnTick` (`384111` `MaxHPPct: 0.05` mỗi `3000ms`). | ✅ Khớp 100% |
| **Đánh thường (`384100`)** | `cast(0)`: `start==dest` hủy; `shoot(384100, 336px, 600px/s, power, physical, basic=True)`. | `SkillTemplate 384100`: `iRange=336, iFlyRange=336, iLifeTime=560` → `600px/s`. | `stonegod.go:634` `OnUseSkill(0)` (`start==dest` guard, `336px`, `600px/s`, `1.0x` physical, `Basic: true`). | ✅ Khớp 100% |
| **E — Độn Thổ / Trồi Lên (`384201`/`384211`)** | E1: `burrow` 4s, khiên `384111` `5%`, mỗi `500ms` hồi `5%` máu mất, `+1000ms` gắn `384208/384217/384218`, `+3000ms` hết hạn E2, `+3500ms` tự tụ `500ms` trồi lên. E2 (`<=480px`): `500ms` tụ → nổ `168px` `1.62x` + `384222` (1s) → `stone_fall` `384223` (2s) + CD `8000ms`. | `garage[384201]`: "Nham Khải lập tức làm mới khiên của bị động, đồng thời lặn vào tầng đá, hút năng lượng từ tầng đá để hồi máu, kéo dài tối đa 4 giây; trong thời gian này, cứ mỗi 0,5 giây Nham Khải hồi 5% máu đã mất và giảm 25% sát thương phải chịu. Sau khi lặn 1 giây, Nham Khải hòa làm một với tầng đá và vào trạng thái ẩn thân, không thể bị chọn làm mục tiêu... Nham Khải có thể thi triển đoạn hai 【Trồi Lên】 trong 3 giây: Sau một nhịp tụ lực ngắn tại vị trí chỉ định, Nham Khải phá đất trồi lên, gây #PH_162%_IC# Sát Thương Vật Lý lên kẻ địch trong phạm vi và hất tung 1 giây; trong 2 giây sau khi tiếp đất, tốc độ di chuyển của mục tiêu giảm 50%. Kỹ năng chỉ bắt đầu hồi chiêu sau khi thi triển 【Trồi Lên】." | `stonegod.go:687` `OnUseSkill(1)` (E1/E2); `stonegod.go:354` `OnTick` (hồi `5%`, `384208`, tự trồi `+3500ms->+4000ms` không tắt sớm `burrowActive`); `stonegod.go:292` `emergeActionLocked` (`1.62x`, `384222`, `DelayedAction(1000)` gắn `384223`, CD `8000ms`). | ✅ Khớp 100% |
| **Space — Nham Hồn Nộ Khải (`384301`)** | `30000ms` CD, `300ms` tụ → lướt `480px` `960px/s` (`384302`). Quét `20ms` tìm mục tiêu đầu tiên (đồng minh/địch): bám `5000ms` (`ImmuneMS`, `IsMoveLocked`), mỗi `500ms` đồng minh nhận khiên `384334` (`10%`) + `384335/384336`; địch chịu `0.35x` + `384337/384338`. Hết giờ hoặc mục tiêu chết: nổ `384341` `168px` `2.24x` + `384342` + khiên `384343` `20%` đồng minh `<=168px`. | `garage[384301]`: "Nham Khải tụ lực ngắn rồi lao một đoạn về hướng chỉ định, hóa thành Nham Hồn Nộ Khải bám lên người mục tiêu. Nếu mục tiêu là đồng đội, cứ mỗi 0,5 giây đồng đội nhận khiên hấp thụ 10% máu tối đa của Nham Khải, nhận trạng thái bá thể và tăng 50% tốc độ đánh. Nếu mục tiêu là kẻ địch, cứ mỗi 0,5 giây mục tiêu chịu #PH_35%_IC# Sát Thương Vật Lý, giảm 50% tốc độ di chuyển và chịu thêm 50% sát thương đánh thường. Nộ Nham Chi Khải kéo dài 5 giây; khi kết thúc (nếu mục tiêu bị bám chết, Nham Khải sẽ sớm trở về nguyên hình), Nham Khải gây #PH_224%_IC# Sát Thương Vật Lý lên mục tiêu địch xung quanh và hất tung 1,5 giây; nếu trong phạm vi có đồng đội, còn giúp đồng đội trong phạm vi nhận khiên hấp thụ 20% máu tối đa của Nham Khải trong 1,5 giây. Trong lúc bám người, Nham Khải ở trạng thái không thể bị chọn, đồng thời cũng không thể tấn công và di chuyển." | `stonegod.go:725` `OnUseSkill(2)` (`300ms` ready, `960px/s` dash); `stonegod.go:400` `OnTick` (quét `SegmentCircleContact` `48px` cả đồng minh & địch → bám `5000ms` `ImmuneMS: 5000`, `500ms` tick `384334/384335/384336` hoặc `0.35x` + `384337/384338`); `stonegod.go:175` `endAttachLocked` (`2.24x` + `384342` + `384343` `20%`). | ✅ Khớp 100% |
| **R — Nộ Nham Phong Bạo (`384401`/`384421`)** | R1 `5000ms`: mỗi `500ms` vòng trong `<=120px` `0.25x` (`384411/384412`), vòng ngoài `120..192px` `1.25x` (`384411`). Đủ 5 hit (`384414..384418`) mở R2 `384421`: `150ms` tụ → bắn 5 đá `2.08x` xuyên tường (`0, ±72, ±144°`) + `384422/384423`, kết thúc CD `6000ms`. | `SkillTemplate 384401` / `BuffTemplate 384411..384418`: vòng trong miễn tăng sát thương (`384412`), vòng ngoài chịu `5x` (`1.25x`), 5 tầng mở `384421` (`2.08x`). | `stonegod.go:535` `OnTick` (2 `AreaHitEvent`: `Radius: 120` `0.25x` + `MinRadius: 120, Radius: 192` `1.25x`, `RequireHPLossForCallback`); `stonegod.go:760` `OnUseSkill(10)` (5 đá `2.08x` `Piercing` `ThroughWalls`). | ✅ Khớp 100% |

---

## 3. Kiểm kê Assets, Skin & Âm thanh theo từng chiêu
- Thạch Thần (`10000109`) không có skin riêng trong `skin_catalog.go`; sử dụng bộ `buff_yankai_*.swf` trong `BuffTemplate_table.xml` và `SkillTemplate` `384100..384421`.

---

## 4. Checklist 8 đầu mục & Parity Score
1. Chỉ số & Assets: **100%**
2. Đánh thường (`384100`): **100%**
3. Nội tại & Spawn (`384101`, `384103`, `384111`): **100%**
4. Chiêu E (`384201` / `384211` + `384223`): **100%**
5. Chiêu Space (`384301` dash + bám đồng minh/địch + nổ cuối): **100%**
6. Chiêu R (`384401` vòng trong/ngoài + `384421` 5 đá): **100%**
7. Phi chức năng (`IsMoveLocked`, `OnTakeDamage` CC/Death, `bot_tank_kits.go:1542`): **100%**
8. Dual-layer Test (`stonegod_test.go` & `stonegod_dispatch_test.go`, Gate D `f493a4b4` APPROVED): **100%**

**Tổng Parity Score: 100%**
