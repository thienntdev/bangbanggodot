# Black Panther (`10000100`) — Triển khai Go (`PantherBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [panther.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/panther.go)
- Unit test: [panther_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/panther_test.go)
- Đăng ký `RegisterTankBehavior(10000100, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`PantherActions`) | Go (`PantherBehavior`) |
|---|---|---|
| E 2 pha (`375201`) | Pha 1 `408px` `1.25x` → chờ `200ms` → Pha 2 `240px` `1.65x` + kéo | `MoveEvent{MoveType: 3, Speed: 840}` + `AreaHitEvent` `1.25x` (`OnAreaHit` schedule pha 2 `200ms`: `MoveType: 3, Speed: 792`, `1.65x`, `PushTargets`) |
| Space (`375301`) | Ẩn thân `4400ms`, 6 nhát `2.22x` (`72px`) + kết liễu `144px` (`3.5x` + `15%` missing HP + đẩy lùi) | `ImmuneMS: 4400`, 6 `Delayed` (`2.22x` + `375309`) + `Delayed` `4400ms` (`3.5x`, `TargetMissingPct: 0.15`, `PushTargets: true`) |
| R (`375401`) | Homing `375401` (`1.45x` + `375430`), bật ngược `336px`, `800ms` bắn 5 bom `375420` (`1.94x`, nổ `96px`) | `FireEvent{Template: 375401, ThroughWalls: true}`, `OnBulletHit(375401)` gây `1.45x` + bật ngược `MoveType: 4` + `Delayed` `800ms` 5 bom `375420` (`OnBulletHit` nổ `96px` `1.94x`) |
