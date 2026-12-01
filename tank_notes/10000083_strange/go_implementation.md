# Doctor Strange (`10000083`) — Triển khai Go (`StrangeBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [strange.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/strange.go)
- Unit test: [strange_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/strange_test.go)
- Đăng ký `RegisterTankBehavior(10000083, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`StrangeActions`) | Go (`StrangeBehavior`) |
|---|---|---|
| Bị động lá chắn (`357111`) | Khi `_skill_hit`: `10% MaxHP` shield (`2000ms`), khi hết hạn/thay thế nổ `0.25 * EnergyAtk` chuẩn (`144px`) + `357132` + `357133` | Helper `grantShield()` cấp `ShieldEvent{MaxHPPct: 0.10}` + `357111`, sau `2000ms` (hoặc khi bị thay thế) kích hoạt `AreaHitEvent` `144px` `School: "true"`, `DamageMult: 0.25` + `357132` + `357133` |
| Bị động soi tàng hình (`357121`) | Tung E/E2/Space/R bật `357121` (`2000ms`), tick `250ms` áp `357141` (`360px`) | Helper `revealAction()` cấp `357121` (`2000ms`) + `AreaHitEvent` `360px` (`DamageMult: 0`, `OnHitBuffs: [357141]`) |
| Đánh thường (`357100` / `357411`) | Thường `1.0 * EnergyAtk`; có `357406` bắn `357411`, trúng mục tiêu có `357404` gây `2.0x` + hồi `1.5 * EnergyAtk` | `OnUseSkill` slot `0`: nếu `empoweredUntilMS > now` bắn `357411` (`MarkBuff: 357404, MarkBonusMult: 2.0`), xóa `357406` và hồi máu trên `OnBulletHit(357411)` nếu có dấu ấn |
| Chiêu E (`357201` → `357211`) | Windup `50ms`, dịch chuyển `600px` (`1.63x` `144px` + `357204` `96px`), 4 xung `750..3000ms` (`0.5x`, `1.0x` nếu có `357312`), E2 quay về vị trí phân thân | `Delayed` `50ms` đặt `shadowX/Y`, `MoveEvent{MoveType: 5}`, `AreaHitEvent` `144px` (`1.63x`) & `96px` (`357204`), `SlotSwapEvent` -> `357211`, 4 `Delayed` xung (`MarkBuff: 357312, MarkBonusMult: 2.0`); E2 dịch chuyển về `shadowX/Y` |
| Chiêu Space (`357301`) | Đặt `357301` (`1000ms`) -> nổ `2.03x` `144px` + `357303/357304` + vùng `357305` (`4000ms`) áp `357312`; bước vào gây `1.67x` + câm lặng `357322` | `ObjectEvent{Template: 357301}` -> `Delayed` `1000ms` xóa `357301`, nổ `144px` (`2.03x`), tạo `357305` (`4000ms`), `OnTick` mỗi `100ms` áp `357312` và kích hoạt burst bước vào vùng (`1.67x` + `357322` + `357311`/`357323`) |
| Chiêu R (`357401`) | Đạn xuyên tường `600px` (`1.44x`), lưu đày `357402` (`1000ms`) + `357405`, cấp `357406` (`3000ms`), hết lưu đày áp `357403` + `357404` | `FireEvent{Template: 357401, ThroughWalls: true, DamageMult: 1.44}`, `OnBulletHit(357401)` cấp `357402` + `357406` + `SlotSwapEvent(0 -> 357411)`, `Delayed` `1000ms` áp `357403` & `357404` |
