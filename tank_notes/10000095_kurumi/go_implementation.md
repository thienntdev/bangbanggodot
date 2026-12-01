# Kurumi (`10000095`) — Triển khai Go (`KurumiBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [kurumi.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/kurumi.go)
- Unit test: [kurumi_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/kurumi_test.go)
- Đăng ký `RegisterTankBehavior(10000095, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`KurumiActions`) | Go (`KurumiBehavior`) |
|---|---|---|
| Đánh thường (`370100`/`370210`/`370220`) | `370100` (`1.5x`, `1050px/s`, giảm `500ms` CD E); `370210` (`2.25x` strip + combo); `370220` (`4.5x` + hồi `2.09 * Attack`) | `OnBulletHit(370100)` giảm CD E; `370210`/`370220` dùng `AreaHitEvent{Shape: "rect", Radius: 600, HalfWidth: 48}` + `OnAreaHit` |
| E (`370201`) | Lướt `300px` (`960px/s`, `MoveType: 4`), bật `370203` hoặc `370207` (combo >= 2) | `MoveEvent{MoveType: 4, Speed: 960}`, `SlotSwap` `0 → 370210/370220` |
| Space (`370301`) | Windup `50ms` → bay tới đích → vùng `3000ms` (`192px`, `370306` + `150ms` tick `370302..308`) | `Delayed` `50ms` `FireEvent{ThroughWalls: true}`, `Delayed` tạo `370301/370307` + 20 `Delayed` `150ms` (`192px`) |
| R (`370401`) | `500ms` triệu hồi `370402` (`8000ms`), kết thúc nổ `144px` `1.035x` | `ObjectEvent` `370401/370403` → `Delayed` `500ms` `ObjectEvent{370402}` → `Delayed` `8500ms` nổ `144px` (`1.035x`) |
