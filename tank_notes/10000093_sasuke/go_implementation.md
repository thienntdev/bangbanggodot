# Sasuke (`10000093`) — Triển khai Go (`SasukeBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [sasuke.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/sasuke.go)
- Unit test: [sasuke_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/sasuke_test.go)
- Đăng ký `RegisterTankBehavior(10000093, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`SasukeActions`) | Go (`SasukeBehavior`) |
|---|---|---|
| MP & Amaterasu (`368101`) | `+2 MP/s`; Amaterasu `0.75x` x4 nhịp + lan `144px` | `OnTick` cộng `+2 MP` mỗi `1000ms`; `igniteResult` gây `0.75x` + `3` `Delayed` `1000ms` (`368102`/`368311`) |
| E (`368201`) | Windup `100ms` → lướt `432px` (`960px/s`), `2.06x` + `368204` nếu có `368305` + `+20 MP` | `Delayed` `100ms` → `MoveEvent{MoveType: 3, Speed: 960}` + `AreaHitEvent{Shape: "rect", Radius: 432, HalfWidth: 48, DamageMult: 2.06, ConditionalBuffs: [368204]}` + `OnAreaHit` `+20 MP` |
| Space (`368301` → `368320`) | Susanoo `8000ms` (`192px` `2.46x` + đổi slot `0/2`); `368320` sau `800ms` nổ `192px` `3.87x` | `AreaHitEvent` `192px` (`2.46x`), `SlotSwaps` `0→368310`, `2→368320`; `368320` `Delayed` `850ms` nổ `192px` (`3.87x`) |
| R (`368401` → `368410`) | Thế thân chặn đòn đánh thường → `368403` + `-75%` CD E + mở `368410` (`2.0x` + `+30 MP`) | `OnTakeDamage(!isSkill)` kích hoạt `368403/368404`, `CooldownPcts(1, 0.25)`, `SlotSwap(10→368410)`; `368410` `Delayed` `50ms` blink + `2.0x` + `+30 MP` |
