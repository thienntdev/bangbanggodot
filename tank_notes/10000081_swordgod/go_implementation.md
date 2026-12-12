# Triển khai Go & Kiểm kê Assets: Kiếm Thần (`10000081`)

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID:** `10000081` (Kiếm Thần / SwordGod)
- **File Go:** [swordgod.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/swordgod.go), [swordgod_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/swordgod_test.go), [swordgod_dispatch_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/handler/swordgod_dispatch_test.go)
- **Python tham chiếu:** [swordgod_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/swordgod_actions.py)
- **ID chính:** `355100` (Đánh thường), `355101` (Nội tại Nguyệt Hạ Độc Ẩm), `355103` (Aura +25% tốc chạy khi có địch <=360px), `355201` (E Long Tuyền Xuất Hạp), `355202` (Ấn E 10s), `355204` (Hoàn +25 năng lượng trong 1.5s), `355211` (FX tiêu hao năng lượng), `355301` (Space Cửu Thiên Thần Kiếm), `355305` (FX chém Space), `355401` (R Vạn Cổ Tiêu Sầu), `355403` (+100% MS giảm dần 3s), `355406` (-25% sát thương địch 3s).

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Chiêu / Cơ chế | Mô tả (`garage.json` & `SkillTemplate` FULL TEXT) | Python (`swordgod_actions.py`) & XML | Go (`swordgod.go` & engine) | Trạng thái |
|---|---|---|---|---|
| **Spawn & Năng lượng (`0..100`, `355103`)** | `garage 355101`: `Nếu trong phạm vi 360 xuất hiện mục tiêu địch, tốc độ di chuyển của Kiếm Thần tăng 25%. Kiếm Thần có hệ năng lượng, năng lượng tối đa 100 điểm, khởi đầu 0 điểm; Kiếm Thần tích năng lượng khi di chuyển, năng lượng càng cao sát thương gây ra càng lớn, tối đa tăng 25%... Nếu đứng yên quá 2 giây sẽ mất toàn bộ năng lượng.` | `on_spawn`: `mp=0`; mỗi `120px` đi `+5` năng lượng (ICD `1s`), đứng yên `2s` reset `0`; `sword_aura` `<=360px` bật `+25%` MS. | `handler_battle.go:1283` tắt hồi `+5 MP/s` mặc định; `swordgod.go` `OnSpawnResult` đặt `MP=0` + giữ charge E; `OnTick` tích `+5/120px`, reset sau `2s`, bật/tắt `355103` theo `360px`. | ✅ Khớp |
| **Đánh thường (`355100`)** | `SkillTemplate 355100`: `480px`, `900ms`, `physical` | `cast(0)`: `1.0 + 0.25*eRatio`, `480px` fixed, `self._cooldown(0)`. | `OnUseSkill(0)` (`swordgod.go:132-160`) `ExactCooldown: true`, `Aimed(..., 480, true)`, `DamageMult: baseMult`. | ✅ Khớp |
| **Chiêu E (`355201`)** | `garage 355201`: `Ngự kiếm tấn công hướng chỉ định, bỏ qua địa hình vật cản, gây 100% Sát Thương Vật Lý lên kẻ địch đầu tiên trúng phải; mục tiêu càng xa Kiếm Thần sát thương càng cao, tối đa bỏ qua giảm sát thương và gây 200% Sát Thương Vật Lý. Thi triển 【E - Long Tuyền Xuất Hạp】 tiêu hao toàn bộ năng lượng hiện có... nếu gây sát thương, hoàn lại 25 điểm năng lượng trong 1,5 giây. Tối đa 3 lần, mỗi lần cách nhau 2 giây. Kỹ năng không gây sát thương lên công trình.` | `3` tích trữ (`6s*CDR`), `2s` CD, tiêu hao toàn bộ năng lượng (`1+0.5*eRatio`), gồng `50ms` -> đạn xuyên tường, trúng: `castPower*(1+dist/840)` **IgnoreArmor**, gắn `355202` (player), `355204` (+25 MP 1.5s). | `OnUseSkill(1)` (`162-227`) `ExactCooldown` `2s` + `6000*(1-CDRPct)`, `SkipDirectDamage`, `SkipStructures`; `OnBulletHit` (`398-437`) `IgnoreArmor: true`, `RawOverride: castPower*(1+dist/840)`, `355202` + `355204` (`EffectType 82` trong `buff_system.go`). | ✅ Khớp |
| **Chiêu Space (`355301`)** | `garage 355301`: `Triệu hồi phi kiếm khóa mọi kẻ địch trong phạm vi quanh bản thân; sau 1,5 giây phi kiếm chém xuống, gây 100% Sát Thương Vật Lý lên mục tiêu bị khóa, kèm Sát Thương Chuẩn bằng 15% máu đã mất của mục tiêu... mục tiêu đang chịu ảnh hưởng của 【E】 còn chịu thêm 200% Sát Thương Vật Lý. Kỹ năng không có tác dụng lên mục tiêu không phải người chơi.` | Khóa player trong `1200px` (`355301`), sau `1500ms` chỉ đánh các mục tiêu còn sống & còn `355301`, xóa `355301` & `355202`, gây `1x`/`3x` vật lý + `15% missingHP` chuẩn + `355305`. | `OnUseSkill(2)` (`229-348`) `1200px ExactCenter SkipNPCs NoDamage`, `RunEx` sau `1500ms` kiểm tra `IsTargetAlive` & `HasBuffFrom(355301)` + `HasBuffFrom(355202)`, xóa buff & gây đúng `1x`/`3x` + `15% missingHP` chuẩn. | ✅ Khớp |
| **Chiêu R (`355401`)** | `garage 355401`: `Chủ động: xóa trạng thái bất lợi, lập tức hồi 50 năng lượng, gây 100% Sát Thương Vật Lý lên kẻ địch trong 196px xung quanh và đẩy lùi 240px, tăng 100% tốc chạy giảm dần 3s.` | `slot==10` dùng được khi bị CC (`cleanse`), `+50` năng lượng, `196px` `1x` + đẩy radial `+240px` (`720px/s`) + `355403` + `355406`. | `handler_battle.go:101` cho phép cast R khi CC; `OnUseSkill(10)` (`350-396`) `CleanseCC`, `+50 MP`, `196px ExactCenter`, `PushDist: 240, PushRadial: true`. | ✅ Khớp |

---

## 3. Kiểm kê Assets, Skin & Âm thanh
- Đầy đủ asset Đạn (`libai01`), Buff (`buff_libai01..04`), Thi triển (`skill_libai01..03`) trong `a/e/` và `skin_catalog.go`.

---

## 4. Checklist 8 đầu mục & Parity Score
1. Chỉ số & Assets: **100%**
2. Đánh thường (`355100`): **100%**
3. Nội tại / Năng lượng / Aura `355103`: **100%**
4. Chiêu E (`355201`): **100%**
5. Chiêu Space (`355301`): **100%**
6. Chiêu R (`355401`): **100%**
7. Hồi sinh & Giữ charge E: **100%**
8. Dual-layer Test (`swordgod_test.go` + `swordgod_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
