# Dương Tiễn (`10000087`) — Triển khai Go (`ErlangBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [erlang.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/erlang.go)
- Unit test: [erlang_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/erlang_test.go)
- Đăng ký `RegisterTankBehavior(10000087, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`ErlangActions`) | Go (`ErlangBehavior`) |
|---|---|---|
| Bị động (`361101/361102`) & Dấu ấn R (`361403`) | `_hit` gắn `361111/361112` + `361113/361114`; nếu có `361403` gây `+0.45x`, hồi `1.5% MaxHP`, giảm `10%` CD E | `OnHitBuffs` `[361111, 361112]`, `ConditionalBuffs` `361901` require `361403`, `MarkBuff: 361403`, `CooldownPcts` `Factor: 0.9` trên E |
| E (`361201` → `361801`) | Phóng `361501` (`720px`, `1000px/s`, `1.12x`), E2 dịch chuyển tới vị trí khuyển nổ `192px` `2.29x` | `FireEvent{Template: 361501, Piercing: true, ThroughWalls: true}`, `SlotSwap` → `361801`; E2 nội suy vị trí khuyển theo thời gian bay + `MoveType: 5` + `AreaHitEvent` `192px` (`2.29x`) |
| Space 3 pha (`361301/361601/361701`) | Pha 1/2 nón `192px/180°` `2.0x` + hồi `15%` missing HP; Pha 3 bắn 3 kiếm khí `600px` | State `phase` `1..3` + `phaseEndMS` (`5000ms`), `AreaHitEvent{Shape: "cone", Radius: 192, AngleDeg: 180, HealMissingPct: 0.15}`; Pha 3 bắn 3 `FireEvent` `-15°/0°/+15°` |
| R (`361401`) | Vòng `192px` `1.36x` + `361402` (`1000ms`) + `361403` (`5000ms`) + `Delayed` `1000ms` `361406` | `AreaHitEvent{Shape: "circle", Radius: 192, DamageMult: 1.36, OnHitBuffs: [361402, 361403]}` + `Delayed` `1000ms` gắn `361406` |
