# Natsu (`10000090`) — Triển khai Go (`NatsuBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [natsu.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/natsu.go)
- Unit test: [natsu_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/natsu_test.go)
- Đăng ký `RegisterTankBehavior(10000090, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`NatsuActions`) | Go (`NatsuBehavior`) |
|---|---|---|
| Bị động (`365101`) | 3 tầng (`365102..108`), đủ 3 tầng giảm `6000ms` CD chiêu kế + `365109/110` | `passiveLocked` cộng `powerStacks` 1..3; lần 4 giảm CD slot tương ứng (`CooldownPcts` / `Cooldowns`) + `365109/110` |
| E (`365201` / `365501`) | `100ms` windup → rect `480px` (`1.28x`) hoặc cone `528px/45°` (`1.66x`, `Lifesteal: 0.30`, `365503`) | `Delayed` `100ms` → `AreaHitEvent{Shape: "rect"}` hoặc `AreaHitEvent{Shape: "cone", AngleDeg: 45, Lifesteal: 0.30}` |
| Space (`365401`) | `AURA_BUFFS` `8000ms` + 16 nhịp `500ms` (`0.75x` `120px` / `0.5x` `240px`, hồi `3%` missing HP) | `auraUntilMS = now+8000`, `SlotSwaps` E→`365501`, R→`365601`, 16 `Delayed` + `Delayed` `8000ms` trả slot |
| R (`365301` / `365601`) | Lướt `336px` (`600px/s`) → nổ `192px` `1.76x` hoặc `240px` `2.29x` (`Lifesteal: 0.30`) + `6%` missing HP true | `MoveEvent{MoveType: 3, Speed: 600}` + `Delayed(duration)` nổ `AreaHitEvent` thường / cường hóa |
