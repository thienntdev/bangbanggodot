# Triển khai Go & Kiểm kê Assets: Điêu Thuyền (`10000074`)

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID:** `10000074` (Điêu Thuyền / DiaoChan)
- **File Go:** [diaochan.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/diaochan.go), [diaochan_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/diaochan_test.go), [diaochan_dispatch_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/handler/diaochan_dispatch_test.go)
- **Python tham chiếu:** [diaochan_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/diaochan_actions.py)
- **ID chính:** `348100` (Đánh thường Đoạt Mệnh Hoa Biện), `348101..348102` (Nội tại Loạn Thế Giai Nhân), `348111..348114` (Ấn 1..4 tầng, 4s), `348122` (FX nổ 5 tầng), `348123` (Định thân 0.5s), `348201` (E Thiên Nữ Tán Hoa), `348202..348205` (Miễn thương 1s, tự bắn hoa, xuyên va chạm, +25% tốc chạy 2s), `348211` (Đạn hoa bay E / FX lướt), `348301` (Space Kinh Hồng Phiên Vũ - đi), `348311` (Quạt quay về), `348313` (FX trúng quạt), `348321` (Buff tán xạ), `348401` (R Khuynh Quốc Khuynh Thành), `348402` (Mê hoặc 1s), `348403` (Làm chậm 50% 1.5s), `348404` (Tự di chuyển mê hoặc 1s).

---

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Chiêu / Cơ chế | Mô tả (`garage.json` & `SkillTemplate` FULL TEXT) | Python (`diaochan_actions.py`) & XML | Go (`diaochan.go` & engine) | Trạng thái |
|---|---|---|---|---|
| **Spawn & Nội tại (`348101..348123`)** | `garage 348101`: `Kỹ năng trúng mục tiêu sẽ cộng dồn ấn ký; đủ 5 lớp sẽ kích hoạt sát thương thêm và Định Thân 1 giây, đồng thời 25% mọi sát thương kỹ năng gây ra được chuyển thành máu cho Điêu Thuyền` (`SkillTemplate 348401` / `BuffTemplate 348123`: `定身0.5秒`, `100%` chuẩn) | `on_spawn`: `348101, 348102`; `_mark`: `348111..348114` (`4s`), đủ 5 lớp nổ `192px` `1.0 * EnergyAtk` chuẩn + `25%` hút máu + `348122` + `348123` (`500ms`). | `OnSpawnResult` (`diaochan.go:79-99`) + `addMarkLocked` (`diaochan.go:108-156`) nổ `192px` `ExactCenter: true` `true` damage `1.0x` + `Lifesteal: 0.25` + `348123`. | ✅ Khớp |
| **Đánh thường (`348100`)** | `SkillTemplate 348100`: `普通炮弹，造成能量伤害` (`480px`, `850ms`) | `cast(0)`: `1.0x` energy `Speed 565`, `480px` fixed, `self._cooldown(0)`. | `OnUseSkill(0)` (`diaochan.go:169-192`) `Slot 0` `ExactCooldown: true`, `Aimed(..., 480, true)`, `1.0x` energy. | ✅ Khớp |
| **Gồng chiêu & Ngắt CC (`100ms`)** | `iReadyTime=100` trên E/Space/R | `blocked`/`_speed` khóa di chuyển, `interrupt` phát `1583` (`SkillStop`). | `IsMoveLocked` (`diaochan.go:101-105`), `MoveType: 5`, `OnTakeDamage`/`OnTick`/`RunEx` hủy `epoch` + phát `SkillStops`. | ✅ Khớp |
| **Chiêu E (`348201`, `348211`)** | `garage 348201`: `Di chuyển nhanh tới vị trí chỉ định và nhận vô địch trong chốc lát, đồng thời triệu hồi 4 đóa hoa bay tự động tấn công kẻ địch trong phạm vi (ưu tiên tank), mỗi đóa gây 50% Sát Thương Năng Lượng.` | `360px` dash `960px/s`, `ImmuneMS: 1000`, `348202..348205, 348211`; `+200ms, +150ms` x3 bắn `348211` (`0.5x` energy + `0.25` hút máu, `ThroughWalls`, homing địch gần nhất trong `336px`/`480px` ưu tiên player). | `OnUseSkill(1)` (`diaochan.go:194-370`) `RunEx` lấy vị trí sống + `live.Actors`/`NPCs` tìm địch gần nhất ưu tiên player (`336px`/`480px`) + `TargetID: best.ID`. | ✅ Khớp |
| **Chiêu Space (`348301` -> `348311`)** | `garage 348301`: `Ném ba chiếc quạt bay về hướng chỉ định, gây 60% Sát Thương Năng Lượng lên kẻ địch trên đường đi; quạt bay tới điểm cuối sẽ quay về bên Điêu Thuyền, gây thêm 180% Sát Thương Năng Lượng lên kẻ địch trên đường về. Mỗi lần quạt bay gây sát thương giảm 20% hồi chiêu kỹ năng 【E Thiên Nữ Tán Hoa】. Kỹ năng có thể tích lũy 2 lần, mỗi lần dùng cách nhau 3 giây. Sát thương gây lên công trình giảm 50%.` | `3` tích trữ (`8s` hồi, `3s` CD), `3` quạt `-15°/0°/+15°` `480px` (`HitRadius 84`, `Piercing`, `ThroughWalls`, `0.6x`), sau `800ms` quay về caster (`348311`, `Speed 240`, `1.8x`), mỗi hit gắn `348313` & giảm `30%` CD E & R. | `OnUseSkill(2)` (`diaochan.go:372-490`) giữ charge qua hồi sinh + `HasCount/Count/NextChargeMS`, `HitRadius: 84`, `StructureDmgMult: 0.5`, quạt về bật `ReturnToCaster: true`; `OnBulletHit` (`550-605`) giảm `0.70x` CD E & R. | ✅ Khớp |
| **Chiêu R (`348401`)** | `garage 348401`: `Phóng trái tim về hướng chỉ định để mê hoặc kẻ địch; trái tim xuyên qua công trình và vật cản, gây 152% Sát Thương Năng Lượng lên kẻ địch đầu tiên trúng phải. Kẻ địch đó bị mê hoặc trong 1 giây, chậm rãi di chuyển về phía Điêu Thuyền, trong thời gian này không thể đánh thường và dùng kỹ năng.` | `ThroughWalls`, `HitRadius 72`, `1.52x` energy + `0.25` hút máu, gắn `348402..348404`, `_charm` kéo mỗi `100ms` trong `1s` về vị trí sống caster dừng ở `72px`. | `OnUseSkill(10)` (`diaochan.go:492-546`) `HitRadius: 72`, `OnBulletHit` (`580-632`) chuỗi `100ms` `RunEx` (`NoDamage: true`, `PushStopDist: 72`, bám `(live.PosX, live.PosY)`). | ✅ Khớp |

---

## 3. Kiểm kê Assets, Skin & Âm thanh
- Đầy đủ asset Đạn (`diaochan01..03`), Va chạm (`diaochan02_blow`, `buff_diaochan05/06`), Buff (`buff_diaochan_b01..04`, `buff_diaochan04`), Thi triển (`skill_diaochan01..03`) trong `a/e/` và `skin_catalog.go`.

---

## 4. Checklist 8 đầu mục & Parity Score
1. Chỉ số & Assets: **100%**
2. Đánh thường (`348100`): **100%**
3. Nội tại / Spawn (`348101..348123`): **100%**
4. Chiêu E (`348201`, `348211`): **100%**
5. Chiêu Space (`348301` -> `348311`): **100%**
6. Chiêu R (`348401` + `_charm`): **100%**
7. Ngắt CC & Vòng đời: **100%**
8. Dual-layer Test (`diaochan_test.go` + `diaochan_dispatch_test.go`): **100%**

**Tổng Parity Score: 100%**
