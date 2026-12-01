# Star Lord (`10000089`) — Triển khai Go (`StarLordBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [starlord.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/starlord.go)
- Unit test: [starlord_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/starlord_test.go)
- Đăng ký `RegisterTankBehavior(10000089, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`StarLordActions`) | Go (`StarLordBehavior`) |
|---|---|---|
| Bị động Thiêu đốt (`364101`) | 4 tầng (`364102/105/106/107`), `0.1x * stacks` ngay + sau `1000ms` | `burnHit` cộng `burnStacks` (1..4, ICD `500ms`), gắn `BURNS[stacks-1]` + `364103`, gây `0.1 * stacks` ngay & `Delayed` `1000ms` |
| Đánh thường (`364100`) | `1.5 * EnergyAtk` (`1050px/s`), cấp `364109` + thiêu đốt | `FireEvent{Speed: 1050, DamageMult: 1.5, Basic: true}`, `OnBulletHit(364100)` cấp `364109` + `burnHit` |
| E (`364201`) | Nổ `144px` (`1.93x`) + giảm `1000ms` CD `1, 2, 10` mỗi mục tiêu | `FireEvent{Speed: 550, DamageMult: 0}`, `OnBulletHit(364201)` nổ `AreaHitEvent` `144px` (`1.93x`) + `OnAreaHit` giảm CD |
| Space (`364301`) | 12 nhịp `250ms` (`288px`, `1.0x`), hạ địch hồi `10% MaxHP` | 12 `Delayed` `250ms` (`AreaHitEvent` `288px`, `1.0x`) + `OnKill` hồi `10% MaxHP` + `364307` khi đang sweep |
| R (`364401`) | Windup `50ms` → nhảy `408px` (`ImmuneMS: 500`), nổ đầu `1.39x` đẩy lùi + nổ đáp `1.68x` | `Delayed` `50ms` `MoveType: 4` + `ImmuneMS: 500` + `AreaHitEvent` `144px` (`1.39x`, `PushTargets: true`), `Delayed` `550ms` nổ `1.68x` |
