# Hades (`10000092`) — Triển khai Go (`HadesBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [hades.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/hades.go)
- Unit test: [hades_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/hades_test.go)
- Đăng ký `RegisterTankBehavior(10000092, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`HadesActions`) | Go (`HadesBehavior`) |
|---|---|---|
| Đổi dạng R (`367401` ↔ `367501`) | Đổi `melee`, tách CD E 2 dạng (`e_banks`), đổi slot `0, 1, 10` | `melee` toggle, lưu `eEndMS[2]`, `SlotSwaps` cho `0, 1, 10` + `Cooldowns` slot 1 theo bank |
| Xạ thường (`367100`) & E (`367201`) | `367100` gắn `367102` + giảm `15%` CD R; `367201` cone `480px/45°` `1.32x` + `367203..206` | `OnBulletHit(367100)` trả `367102` + `CooldownPcts` (`Factor: 0.85`); `367201` `AreaHitEvent{Shape: "cone", Radius: 480, AngleDeg: 45, DamageMult: 1.32}` |
| Cận chiến (`367110..140`) & E (`367601`) | Cone `168px/180°` (`1.5x` nếu có dấu ấn), `Lifesteal` `0.3`/`1.8`; E `192px` `1.67x` + `367602/367603` | `AreaHitEvent{Shape: "cone", Radius: 168, MarkBuff: 367203, MarkBonusMult: 1.5, Lifesteal}`; E `192px` `1.67x` + `OnAreaHit` cấp `367602/367603` |
| Space (`367301`) | Windup `10ms` → vanish `1000ms` → nổ `264px` `2.23x` + Lãnh địa `367312` (`4000ms`, `16` nhịp `250ms`) | `Delayed` `10ms` (`ImmuneMS: 1000`) → `Delayed` `1010ms` (`MoveType: 5`, `264px` `2.23x`, `ObjectEvent{367312}`) + `16` `Delayed` `250ms` đẩy địch ngoài |
