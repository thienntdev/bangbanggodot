# Tào Tháo (`10000091`) — Triển khai Go (`CaoCaoBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [caocao.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/caocao.go)
- Unit test: [caocao_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/caocao_test.go)
- Đăng ký `RegisterTankBehavior(10000091, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`CaoCaoActions`) | Go (`CaoCaoBehavior`) |
|---|---|---|
| Bị động (`366101/366102`) | Nhận đủ `30% MaxHP` (ICD `15s`) → `366103` (`3s`, hồi `3% MaxHP`/skill hit); Kill → hào quang | `OnTakeDamage` tích lũy `passiveDmg`, kích hoạt `366103/366104` và hồi `3% MaxHP` khi `isSkill`; `OnKill` gọi `startAuraLocked` |
| E (`366201`) | Đạn xuyên tường `480px` (`800ms`) → nổ `144px` `1.83x` + `366202` + kéo `72px` | `Delayed` `800ms` nổ `AreaHitEvent` `144px` (`1.83x`, `366202`, `PushTargets: true, PushSpeed: 300, PushMoveType: 1`) |
| Space (`366301`) | Hào quang + lướt `960px/s` → giữ chân `3s` (`366801..366811`) + `12` nhịp `0.2x` (`250ms`) | `startAuraLocked` + `MoveEvent{MoveType: 3, Speed: 960}` + gắn `366801..366811` + 12 `Delayed` `250ms` (`0.2x`) + `366901` |
| R (`366401`) | Hào quang `5000ms` (`366401..366404`), 10 nhịp `500ms` (`240px`, `0.5x`, hồi `2% MaxHP`) | `startAuraLocked` cấp `366401..366404` + 10 `Delayed` `500ms` (`AreaHitEvent` `240px`, `0.5x`, hồi `2% MaxHP` qua `OnAreaHit`) |
