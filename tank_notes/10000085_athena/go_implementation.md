# Athena (`10000085`) — Triển khai Go (`AthenaBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [athena.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/athena.go)
- Unit test: [athena_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/athena_test.go)
- Đăng ký `RegisterTankBehavior(10000085, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`AthenaActions`) | Go (`AthenaBehavior`) |
|---|---|---|
| Hồi MP & Tích trữ R | `+10 MP / 3000ms`; R tối đa `3` charge, hồi `6000ms` | `OnTick` cộng `+10 MP` mỗi `3000ms` và hồi `rCount` mỗi `6000ms` |
| Bị động (`359101`) | Tung E/Space/R hồi đồng minh `1.5x` (`300px`) + self HoT `0.3x` x5 (`400ms`) | `passiveResult` cấp `359112`/`359113` + `HealSelfMaxPct` / 5 `Delayed` HoT ticks |
| E (`359201`) | Windup `50ms` → `cleanse` + lá chắn `30% MaxHP` + `_passive` | `Delayed` `50ms` → `CleanseCC: true`, `ShieldEvent{MaxHPPct: 0.30}`, `359201` + `_passive` |
| Space (`359301`) | `359301/359302` (`3000ms`) → sau `3000ms` hồi `30% MaxHP` + `_passive` | `BuffEvent` `359301/359302` (`3000ms`), `Delayed` `3000ms` hồi `HealSelfMaxPct: 0.30` + `_passive` |
| R (`359401`) | Tốn `50 MP`, trừ `rCount`, đánh dấu `359401` (`1000ms`) → nổ `96px`: `1.76x` energy + `15%` missing HP true | Kiểm tra `rCount > 0`, `BypassCooldown` nếu còn charge, `Delayed` `1000ms` tạo `359701` + 2 `AreaHitEvent` (`1.76` energy & `TargetMissingPct: 0.15` true) |
