# Kirito (`10000096`) — Triển khai Go (`KiritoBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [kirito.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/kirito.go)
- Unit test: [kirito_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/kirito_test.go)
- Đăng ký `RegisterTankBehavior(10000096, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`KiritoActions`) | Go (`KiritoBehavior`) |
|---|---|---|
| Bị động (`371101/371102`) | Miễn chết (`371111`) reset CD E/R; trúng skill bật `371121..124` | `empowerResult` cấp `371121..124` + `SlotSwap(0→371131)`; `OnTakeDamage` reset CD E/R khi `ctx.Rescued` |
| Đánh thường (`371100`/`371131`) | Thường `1.0x`; cường hóa thêm 4 tia `371131` (`±72°/±144°`, `0.75x`, `Lifesteal: 0.25`) | `FireEvent` `371100` + 4 `FireEvent` `371131`, `OnBulletHit(371131)` cấp `371132` |
| E (`371201`) | Lướt `336px` (`1200px/s`), `1.0x` + kéo ép tường (`1.45x` + `371232`) | `MoveEvent{MoveType: 3, Speed: 1200}`, `AreaHitEvent{Shape: "rect", Radius: 336, PushTargets: true, WallSlamMissingPct: 0.2, WallSlamBuff: 371232}` |
| Space (`371301`) | Ẩn thân `1500ms`, 15 nhát `0.4x` (`216px`) + kết liễu `1.75x` + `20%` missing HP true | `ImmuneMS: 1500`, 15 `Delayed` `100ms` (`0.4x`) + `Delayed` `1500ms` (`1.75x` + `TargetMissingPct: 0.20`) |
| R (`371401`) | Windup `50ms` → ẩn thân `500ms` blink → nổ `144px` `1.27x` | `Delayed` `50ms` (`ImmuneMS: 500`, `MoveType: 5`) → `Delayed` `550ms` (`1.27x`, `371405`) |
