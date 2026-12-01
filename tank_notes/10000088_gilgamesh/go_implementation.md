# Gilgamesh (`10000088`) — Triển khai Go (`GilgameshBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [gilgamesh.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/gilgamesh.go)
- Unit test: [gilgamesh_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/gilgamesh_test.go)
- Đăng ký `RegisterTankBehavior(10000088, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`GilgameshActions`) | Go (`GilgameshBehavior`) |
|---|---|---|
| Bị động (`362103` → `362107`) | 7 hit kỹ năng trong `2000ms` → xóa `362103` + gắn `362107` | `recordHitLocked` lọc timestamp `>= now-2000`, đủ 7 hit trả `362107` (`1500ms`) + xóa `362103` |
| E (`362201`) | Vùng `362201`, 10 tick mỗi `300ms` (`144px`, `0.6x` + `362203`) | `ObjectEvent{362201, LifeMS: 3000}` + 10 `Delayed` mỗi `300ms` (`AreaHitEvent` `144px`, `0.6x`, `362203`) |
| Space (`362301`) | `SPACE_BUFFS` + `40` vũ khí `362501` (`400ms..4300ms`, lệch `±48px`, `840px`, `0.72x`, `ThroughWalls`) | `SPACE_BUFFS` (`362302..362305`) + 40 `Delayed` mỗi `100ms` bắn `FireEvent{Template: 362501, ThroughWalls: true, DamageMult: 0.72}` |
| R (`362401`) | `362401` (+15% công) + `362403` (+40% tốc) + lá chắn `20% MaxHP` (`362402`) | `BuffEvent` `362401/362402/362403` (`4000ms`) + `ShieldEvent{MaxHPPct: 0.20}` |
