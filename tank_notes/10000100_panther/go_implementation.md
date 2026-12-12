# Black Panther (`10000100`) — Báo cáo Parity Go vs Python/XML (`PantherBehavior`)

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000100` (Black Panther — *Chiến Sĩ Biến Mất Chuyển Vị Trí*, cls `1`, type `1`)
- **Python**: `PantherActions` ([panther_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/panther_actions.py))
- **Go**: `PantherBehavior` ([panther.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/panther.go))
- **Tests**: [panther_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/panther_test.go), [panther_dispatch_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/handler/panther_dispatch_test.go)
- **Chỉ số gốc (`tank_stats.go:98`)**: `HP: 3124`, `Armor: 209`, `Attack: 251`, `Pierce: 45`, `EnergyDef: 189`, `EnergyAtk: 107`, `EnergyPen: 18`, `FireRateMS: 800`, `MoveSpeed: 160`, `MP: 100`, `Range: 336`.

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Chiêu / Cơ chế | Mô tả chiêu (`garage.json` FULL TEXT) | Python (`panther_actions.py`) & XML | Go (`server_game/`) | Trạng thái |
|---|---|---|---|---|
| **Bị động (`375101`, `375102`)** | `garage.json[375101]`: *"Tự có tăng tốc"*; `garage.json[375401]`: *"Bị động: Tốc độ di chuyển của Báo Đen tăng 30% và luôn bỏ qua va chạm thân."* | `on_spawn`: buff `375101` (`+30%` move speed), `375102` (phase/xuyên va chạm). | `OnSpawnResult`: cấp `375101`, `375102` ([panther.go:84-94](file:///e:/Thien_Personal/bangbanggodot/server_game/game/panther.go#L84-L94)) | **100%** |
| **Đánh thường (`375100`)** | `SkillTemplate[375100]`: `iRange=336`, `iFlyRange=336`, `iLifeTime=600` (`560 px/s`, `1.0x` physical, `basic`). | `shoot(375100, ..., 560px/s, basic=True)`. | `OnUseSkill(slot=0)`: `Speed: 560`, `Basic: true`, `start != dest` ([panther.go:416-433](file:///e:/Thien_Personal/bangbanggodot/server_game/game/panther.go#L416-L433)) | **100%** |
| **E — Dã Tính Huyết Tập (`375201`)** | `garage.json[375201]`: *"Lao về hướng mục tiêu, gây #PH_125%_IC# Sát Thương Vật Lý lên đơn vị đầu tiên va phải và lập tức xung phong lần hai về phía mục tiêu đó; trong lúc xung phong mang theo mọi đơn vị va phải trên đường và gây #PH_165%_IC# Sát Thương Vật Lý. (Nếu lần va chạm đầu đã hạ gục mục tiêu, sẽ xung phong lần hai về phía kẻ địch gần nhất)"* | Pha 1: `840px/s` `408px`, `20ms` `panther_dash` dừng ở mục tiêu đầu tiên (`1.25x`), chờ `200ms` → Pha 2: lao `240px` (`792px/s`) hướng mục tiêu (hoặc địch gần nhất `<=336px` nếu chết), kéo theo mọi địch va phải (`1.65x`). | `buildEFirstStepLocked` (`20ms`, dừng ở `bestFrac`, `1.25x`) → `200ms` chọn target sống hoặc gần nhất `<=336px` → `buildESecondStepLocked` (`20ms`, `1.65x` + `PushTargets` về cuối đường) ([panther.go:196-399](file:///e:/Thien_Personal/bangbanggodot/server_game/game/panther.go#L196-L399)) | **100%** |
| **Space — Vương Chi Săn Bắt (`375301`)** | `garage.json[375301]`: *"Báo Đen biến mất, bắt đầu từ vị trí mục tiêu chỉ định tấn công ngẫu nhiên đơn vị địch xung quanh liên tiếp 7 lần, gây sát thương lên mục tiêu và đơn vị xung quanh: 6 lần đầu mỗi lần gây #PH_222%_IC# Sát Thương Vật Lý, lần thứ 7 gây #PH_350%_IC# Sát Thương Vật Lý kèm Sát Thương Vật Lý bằng 15% máu đã mất của mục tiêu và hiệu ứng đẩy lùi; mục tiêu trúng Vương Chi Săn Bắt bị giảm 50% hiệu quả hồi máu và khiên nhận được. Nếu hạ gục mục tiêu giữa chừng và quanh mục tiêu không còn đối tượng tấn công được, Báo Đen xuất hiện tại chỗ và tung luôn đòn cuối."* | Guard mục tiêu địch sống `<=240px`, `Immune/Untargetable` `4400ms`, 6 đòn `600+500*i` ms dịch chuyển tới địch ngẫu nhiên `<=408px` (`72px` `2.22x` + `375309`), không còn địch thì nổ `space_final` sớm; đòn 7 (`4400ms`): `144px` `3.5x` + `15% missing HP` physical + đẩy lùi hướng tâm `144px` (`720px/s`). | Guard `<=240px`, `ImmuneMS: 4400`, 6 `RunEx` chọn ngẫu nhiên địch `<=408px` + đạn biểu diễn `375310` (`SkipDirectDamage`), hết địch gọi `spaceFinalLocked` sớm (`PushRadial: true, PushDist: 144, TargetMissingPct: 0.15`) ([panther.go:137-194, 463-606](file:///e:/Thien_Personal/bangbanggodot/server_game/game/panther.go#L463-L606)) | **100%** |
| **R — Nguyên Thủy Cuồng Nộ (`375401`, `375420`)** | `garage.json[375401]`: *"Chủ động: Lao tới mục tiêu chỉ định, gây #PH_145%_IC# Sát Thương Vật Lý và Định Thân 0,5 giây, sau đó lập tức nhảy lùi; trong lúc nhảy lùi ném 5 quả bom về hướng con trỏ chuột, mỗi quả gây #PH_194%_IC# Sát Thương Vật Lý và làm chậm 50% trong 2 giây."* (`375401`: `408px/400ms=1020px/s`; `375420`: `336px/600ms=560px/s`). | Guard `<=408px`, đạn `375401` (`1020px/s`), trúng (không bị khiên chặn) teleport tới địch gây `1.45x` + `375430` (`500ms`), nhảy lùi `336px` (`700ms`), `C514` cập nhật `aim`, `800ms` bắn 5 bom `375420` (`560px/s`) nổ `96px` tại điểm rơi (`1.94x` + `375421`). | `Speed: 1020`, `OnBulletHit(375401)` check `!ShieldBlocked` + teleport + `1.45x` + `MoveType: 4` + `UpdateChannelAim` + 5 bom `Speed: 560, ExplodeOnExpire: true`, `OnBulletHit(375420)` nổ tại `HitX/Y` `96px` `1.94x` ([panther.go:118-127, 608-750](file:///e:/Thien_Personal/bangbanggodot/server_game/game/panther.go#L608-L750)) | **100%** |

## 3. Checklist 8 đầu mục & Parity Score
1. Chỉ số & Assets: **100%**
2. Đánh thường (`375100`, `560px/s`): **100%**
3. Nội tại & Spawn (`375101`, `375102`): **100%**
4. Chiêu E (`375201`, `20ms` dash 2 pha): **100%**
5. Chiêu Space (`375301`, 6 đòn ngẫu nhiên + kết liễu sớm/đúng giờ `PushRadial`): **100%**
6. Chiêu R (`375401` `1020px/s`, `UpdateChannelAim`, 5 bom `560px/s` nổ tại `HitX/Y`): **100%**
7. Phi chức năng & Bot AI (`bot_tank_kits.go:1030`): **100%**
8. Dual-layer Test (`panther_test.go` + `panther_dispatch_test.go`, `go test -count=1 ./...` PASS): **100%**

**Tổng Parity Score: 100%**
