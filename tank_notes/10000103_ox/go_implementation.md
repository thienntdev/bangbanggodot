# Ngưu Ma Vương (`10000103`) — Báo cáo Parity Go vs Python/XML (`OxBehavior`)

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000103` (Ngưu Ma Vương — *Chống Chịu Khiên Đánh Bay*, cls `2`, type `1`)
- **Python**: `OxActions` ([ox_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/ox_actions.py))
- **Go**: `OxBehavior` ([ox.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/ox.go))
- **Tests**: [ox_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/ox_test.go), [ox_dispatch_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/handler/ox_dispatch_test.go)
- **Chỉ số gốc (`tank_stats.go:101`)**: `HP: 4358`, `Armor: 260`, `Attack: 222`, `Pierce: 29`, `EnergyDef: 329`, `EnergyAtk: 107`, `EnergyPen: 18`, `FireRateMS: 900`, `MoveSpeed: 155`, `MP: 100`, `Range: 336`.

## 2. Bảng đối chiếu 3 nguồn + Gate A Trace

| Chiêu / Cơ chế | Mô tả chiêu (`garage.json` FULL TEXT) | Python (`ox_actions.py`) & XML | Go (`server_game/`) | Trạng thái |
|---|---|---|---|---|
| **Bị động Chiến Hống (`378501`, `378131`, `378111..113`)** | `garage.json[378401]`: *"Mỗi lần dùng kỹ năng và mỗi khi chịu sát thương bằng 10% máu tối đa, tự động tung Chiến Hống lên kẻ địch xung quanh, gây #PH_50%_IC# Sát Thương Vật Lý; bản thân và kẻ địch nhận 1 lớp hiệu ứng Chiến Hống trong 5 giây. Mỗi lớp khiến mục tiêu giảm 5% tốc độ di chuyển và chịu thêm 15% sát thương từ lần 【Chiến Hống】 kế tiếp; mỗi lớp giúp bản thân tăng 10% giáp Năng Lượng trong 5 giây. Chiến Hống cộng dồn tối đa 10 lớp. Cứ mỗi 3 giây tự động tung một lần 【Chiến Hống】."* | `on_spawn`: `378111..113`. `attr_bonus`: `378131` `+10%` EnergyArmor/stack. `_cry`: `240px` `0.5x * (1 + 0.15 * victim_378503_stacks)`, gắn `378503`/`378505` lên địch (`Stacks: 0`). `on_damage` loop `while received >= 10% MaxHP` (HP mất thực, không tính khiên). `ox_periodic`: `3000ms`. | `OnSpawnResult`, `buff_data.go:1890` (`378131` `TypeParam: 7` `+10%`), `triggerCryLocked`: `MarkBuff: 378503, MarkBonusPerStack: 0.15` + `OnAreaHitTargets` cộng stack `378503/378505`, `OnTakeDamage` `for o.dmgAccum >= threshold` ([ox.go:100-220](file:///e:/Thien_Personal/bangbanggodot/server_game/game/ox.go#L100-L220)) | **100%** |
| **Đánh thường (`378100`)** | `SkillTemplate[378100]`: `336px/600ms = 560 px/s`, `1.0x` physical. | `shoot(378100, ..., 560px/s, basic=True)`. | `OnUseSkill(slot=0)`: `Speed: 560` ([ox.go:346-363](file:///e:/Thien_Personal/bangbanggodot/server_game/game/ox.go#L346-L363)) | **100%** |
| **E — Cú Húc Điên Cuồng (`378201`)** | `garage.json[378201]`: *"Sau một nhịp tụ lực ngắn, lao về hướng chỉ định, cuốn theo kẻ địch trên đường đi và gây #PH_162%_IC# Sát Thương Vật Lý, khiến mục tiêu bị giảm 75% tốc độ di chuyển trong 4 giây tiếp theo (giảm dần theo thời gian); đồng thời bản thân nhận khiên bằng 25% máu tối đa (khiên dần chuyển thành máu), khiên tồn tại 4 giây."* | `300ms` gồng (`IsMoveLocked`, ngắt CC). Sau `300ms`: lướt `408px` (`360px/s`), cấp khiên `378202` (`25% MaxHP`, `4s`) + `378203`, `ox_dash` `20ms` kéo theo địch (`1.62x` + `378213`). Mỗi `800ms` (`5` lần) chuyển `min(shield.remaining, 5% MaxHP)` thành máu. | `300ms` `RunEx` vị trí sống + `ConvertNamedShieldToHP` (`battle_tick.go:1269`, `handler_battle.go:665`) + `buildEDashStepLocked` `20ms` kéo & `1.62x` ([ox.go:258-334, 365-434](file:///e:/Thien_Personal/bangbanggodot/server_game/game/ox.go#L365-L434)) | **100%** |
| **Space — Tàn Phong Đoạn Dã (`378301`)** | `garage.json[378301]`: *"Sau một nhịp tụ lực ngắn, gây #PH_357%_IC# Sát Thương Vật Lý lên kẻ địch trong vùng chữ nhật phía trước và hất tung mục tiêu 1,5 giây; trong 2,5 giây sau khi rơi xuống, sát thương kỹ năng gây ra và tốc độ di chuyển của mục tiêu bị hất tung giảm 50%."* | `1000ms` gồng (nếu bị CC/chết ngắt đặt CD `5000ms`), vùng chữ nhật `720x192` (`HalfWidth: 96`, `ExactCenter`), `3.57x` + `378304` (`1.5s`), sau `1.5s` gắn `378302/378303` (`2.5s`). | `1000ms` `RunEx` (CC/chết -> `5000ms` CD) + `1500ms` `DelayedAction` gắn `378302/378303` ([ox.go:436-508](file:///e:/Thien_Personal/bangbanggodot/server_game/game/ox.go#L436-L508)) | **100%** |
| **R — Giẫm Đạp Bạo Ngược (`378401`)** | `garage.json[378401]`: *"Sau một nhịp tụ lực ngắn, đẩy lùi kẻ địch xung quanh, gây #PH_100%_IC# Sát Thương Vật Lý và choáng 0,5 giây; trong 2 giây sau khi hết choáng, tốc độ di chuyển và công kích của mục tiêu giảm 25%. Kỹ năng có thể tích lũy 2 lần, mỗi lần dùng cách nhau 3 giây."* | 2 charge (`6000ms` theo CDR), CD `3000ms`, `300ms` gồng → `240px` (`ExactCenter`), `1.0x` + `378402` (`500ms`) + đẩy lùi hướng tâm `72px` (`360px/s`), sau `500ms` gắn `378411/412/413` (`2s`). | `HasCount: true`, `oxScaleCD(6000)`, `300ms` `RunEx`, `PushRadial: true, PushDist: 72`, `500ms` `DelayedAction` gắn `378411..413` ([ox.go:228-246, 510-586](file:///e:/Thien_Personal/bangbanggodot/server_game/game/ox.go#L510-L586)) | **100%** |

## 3. Checklist 8 đầu mục & Parity Score
1. Chỉ số & Assets: **100%**
2. Đánh thường (`378100`, `560px/s`): **100%**
3. Nội tại Chiến Hống (`378131` `+10%` EnergyArmor, `MarkBonusPerStack=0.15` theo stack địch, `while` ngưỡng 10%): **100%**
4. Chiêu E (`378201`, `20ms` dash kéo + `ConvertNamedShieldToHP` theo lượng khiên còn lại): **100%**
5. Chiêu Space (`378301`, `5000ms` CD khi ngắt, `378302/303` sau `1500ms`): **100%**
6. Chiêu R (`378401`, `PushRadial=72`, `378411..413` sau `500ms`, `HasCount` + CDR): **100%**
7. Phi chức năng, `IsMoveLocked`, `OnTakeDamage`, Bot AI (`bot_tank_kits.go`): **100%**
8. Dual-layer Test (`ox_test.go` + `ox_dispatch_test.go`, `go test -count=1 ./...` PASS): **100%**

**Tổng Parity Score: 100%**
