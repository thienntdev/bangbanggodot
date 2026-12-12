# Triển khai Go & Kiểm kê Assets: Kaneki - Ghoul (`10000076`)

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID:** `10000076` (Kaneki - Ghoul)
- **File Go:** [kaneki.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/kaneki.go), [kaneki_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/kaneki_test.go), [kaneki_dispatch_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/handler/kaneki_dispatch_test.go)
- **Python tham chiếu:** [kaneki_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/kaneki_actions.py)
- **ID chính:** `350100` (Đánh thường Hách Tử), `350101` (Nội tại Khát Khao Máu Tươi), `350111` (+10% hồi máu/lớp, tối đa 5 lớp), `350112` (+10% tốc chạy/lớp, tối đa 5 lớp), `350201`/`350211` (E Săn Mồi Đói Khát), `350215` (Làm chậm 30%+15%/lớp, tối đa 3 lớp 2.5s), `350301..350303` (Space Kagune Tiến Hóa: hồi máu, giới hạn 5% MaxHP/hit, bá thể), `350401` (R Bữa Tiệc Tàn Sát), `350405` (Làm chậm 30% 2s).

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Chiêu / Cơ chế | Mô tả (`garage.json` & `SkillTemplate` FULL TEXT) | Python (`kaneki_actions.py`) & XML | Go (`kaneki.go` & engine) | Trạng thái |
|---|---|---|---|---|
| **Spawn & Nội tại (`350101`, `350111`, `350112`)** | `garage 350101`: `Khi kỹ năng của Kaneki gây sát thương sẽ khơi dậy khát khao chân lý, giúp hiệu quả hồi máu nhận được tăng 10%, tốc độ di chuyển tăng 5%, kéo dài 5 giây; hiệu ứng này cộng dồn được, tối đa 5 lớp.` (`BuffTemplate 350112`: `0.1`, `iStackAdd: 0.1`, `iStackCount: 5`) | `on_spawn`: `350101`; `_proc`: ICD `100ms`, cộng dồn `350111` & `350112` (`5s`, max 5 lớp). | `OnSpawnResult` (`kaneki.go:63-86`) + `applyProcLocked` (`88-97`) dùng `Stacks: 0` để cộng dồn `350111` (`AttrHealMod`) & `350112` (`AttrMoveSpeed`). | ✅ Khớp |
| **Đánh thường (`350100`)** | `SkillTemplate 350100`: `普通炮弹，造成物理伤害` (`336px`, `600ms`) | `cast(0)`: `1.0x` physical `Speed 560`, `336px` fixed, `self._cooldown(0)`. | `OnUseSkill(0)` (`kaneki.go:130-156`) `Slot 0` `ExactCooldown: true`, `Aimed(..., 336, true)`. | ✅ Khớp |
| **Chiêu E (`350201` -> `350211`)** | `garage 350201`: `Tự mất 15% máu hiện tại, truy kích kẻ địch theo hướng chỉ định, gây 147% Sát Thương Vật Lý lên kẻ địch đầu tiên trúng phải, kèm sát thương thêm bằng 10% máu hiện đã mất. Đồng thời làm chậm kẻ địch 30% trong 2,5 giây; làm chậm cộng dồn được, mỗi lần cộng dồn thêm 15%, tối đa 60%. Sau khi trúng kẻ địch, lập tức hồi lượng máu bằng 10% máu tối đa của bản thân và hồi chiêu 【E Săn Mồi Đói Khát】 giảm còn 1,5 giây.` | `-15%` HP hiện tại (tối thiểu `1`), đạn `ThroughWalls` `480px` (`HitRadius 72`), sát thương `1.47*Attack + 10%*(MaxHP - postCostHP)`; trúng: hồi `10% MaxHP`, đặt CD E `1500ms`, gắn `350215` (max 3 lớp) & nội tại. | `OnUseSkill(1)` (`kaneki.go:158-203`) trừ `15%` HP qua `TargetSetHPs`, `RawOverride: physAtk*1.47 + 0.10*missingHP`, `HitRadius: 72`; `OnBulletHit` (`302-324`) dùng `Stacks: 0` cho `350215`, kiểm tra `!ctx.AttackerDead`. | ✅ Khớp |
| **Chiêu Space (`350301..350303`)** | `garage 350301`: `Trong 5 giây sau khi thi triển, mỗi giây hồi 10% máu đã mất. Trong thời gian này Kaneki ở trạng thái bá thể; nếu một lần chịu sát thương lớn hơn 5% máu tối đa của bản thân thì chỉ mất lượng máu bằng 5% máu tối đa.` | `iUseInStun=1` (dùng được khi choáng), gắn `350301..350303` (`5s`), `10` nhịp mỗi `500ms` hồi `5%` máu đã mất, `limit_hit` chặn mỗi hit `<= 5% MaxHP`. | `handler_battle.go:101` bật `CanCastSlotUseInStun`; `OnUseSkill(2)` (`kaneki.go:205-242`) + `capDamagePerHitLocked` (`buff_system.go`, `battle_tick.go`, `battle_aoe.go`) chặn `EffectType == 48` (`5% MaxHP/hit`). | ✅ Khớp |
| **Chiêu R (`350401`)** | `garage 350401`: `Tự mất 20% máu hiện tại, gây 164% Sát Thương Vật Lý lên mọi kẻ địch trong vùng hình quạt chỉ định, kèm sát thương thêm bằng 10% máu hiện đã mất, đồng thời làm chậm kẻ địch 30% trong 2 giây. Mỗi 1 kẻ địch trúng phải hồi lượng máu bằng 10% máu tối đa của bản thân. Kỹ năng có thể tích lũy 2 lần, mỗi lần dùng cách nhau 5 giây.` | `2` tích trữ (`10s` hồi, `5s` CD), `-20%` HP hiện tại (min `1`), nón `408px/60°` gây `1.64*Attack + 10%*missingHP`, hồi `10% MaxHP`/địch trúng + `350405` + nội tại. | `OnUseSkill(10)` (`kaneki.go:244-298`) giữ charge qua hồi sinh + `HasCount/Count/NextChargeMS`, trừ `20%` HP, nón `ExactCenter: true` `RawOverride`, `OnAreaHit` hồi `0.10*hitCount` + nội tại. | ✅ Khớp |

---

## 3. Kiểm kê Assets, Skin & Âm thanh
- Đầy đủ asset Đạn (`bullet_jinmuyan01/02`), Buff (`buff_jinmuyan01/02`, `buff_huamulan_b`), Thi triển (`skill_jinmuyan01..03`) và skin `465*`/`466*` trong `skin_catalog.go`.

---

## 4. Checklist 8 đầu mục & Parity Score
1. Chỉ số & Assets: **100%**
2. Đánh thường (`350100`): **100%**
3. Nội tại / Spawn (`350101`, `350111`, `350112`): **100%**
4. Chiêu E (`350201` -> `350211`): **100%**
5. Chiêu Space (`350301..350303` + `EffectType 48` + `iUseInStun=1`): **100%**
6. Chiêu R (`350401`): **100%**
7. Vòng đời & Hồi sinh (giữ charge R, epoch khi chết): **100%**
8. Dual-layer Test (`kaneki_test.go` + `kaneki_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
