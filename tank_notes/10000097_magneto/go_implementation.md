# Magneto (`10000097`) — Triển khai Go (`MagnetoBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [magneto.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/magneto.go)
- Unit test: [magneto_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/magneto_test.go)
- Đăng ký `RegisterTankBehavior(10000097, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`MagnetoActions`) | Go (`MagnetoBehavior`) |
|---|---|---|
| Bị động (`372101`) | Trúng skill cấp `372102` (+50% tốc) & `372103` (`2000ms`) | `OnAreaHit(hitCount > 0)` trả `372102` & `372103` (`2000ms`) |
| E (`372201`) | `700ms` nhấc `108px` (`372202/204`) → `2200ms` đáp nổ `108px` `1.9x` + `372207` | `Delayed` `700ms` gắn `372202/204` → `Delayed` `2200ms` nổ `108px` (`1.9x` + `372206/207` + bị động) |
| Space (`372301`) | `8` nhịp `750ms` toàn bản đồ `0.25x`, gần `360px` `1.5x` | `8` `Delayed` `750ms`: `AreaHitEvent` `10000px` (`0.25x`) & `360px` (`1.25x`) |
| R (`372401`) | Windup `300ms` → `1000ms` nổ `144px` `1.24x` → `1600ms` nổ `144px` `1.83x` + `10% MaxHP` | `Delayed` `300ms` tạo object → `1000ms` (`1.24x`) → `1600ms` (`1.83x` + `MarkBonusMult`/true `10%`) |
