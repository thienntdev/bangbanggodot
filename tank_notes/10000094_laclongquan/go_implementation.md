# Lạc Long Quân (`10000094`) — Triển khai Go (`LacLongQuanBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [laclongquan.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/laclongquan.go)
- Unit test: [laclongquan_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/laclongquan_test.go)
- Đăng ký `RegisterTankBehavior(10000094, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`LacLongQuanActions`) | Go (`LacLongQuanBehavior`) |
|---|---|---|
| Bị động (`387101`) | Khiên `15% MaxHP`; vỡ nổ `192px` `2.31x` + `387105`, hồi sau `15s` | `OnTakeDamage` theo dõi `shieldHP`, khi vỡ nổ `192px` `2.31x` + `387105` + `Delayed` `15s` tái tạo `387101` |
| Thủy Thần (`387311`) | Đánh thường nổ `144px` `1.5x`, hồi `5%` missing HP, tích `387313` (đủ 4 mở `387331`) | `OnBulletHit(387311)` nổ `144px`, hồi `5%` missing HP, tăng `formStacks` (đủ 4 `SlotSwap` `2 → 387331`) |
| E1/E2 (`387201` → `387231`) | E1 lướt `192px` nổ `1.23x`; E2 lướt `240px` nổ `1.57x` + `387210` | `MoveEvent{MoveType: 1}` + `Delayed` nổ `168px` (`1.23x` / `1.57x` + `387210`) + `SlotSwap` E2 |
| Space (`387301` → `387321`/`387331`) | Form `8s`; sóng `1000ms` (`2.16x` / `3.68x`) + `2000ms` (`2.16x` + `387339` nếu cường hóa) | `formUntilMS = now+8000`, `SlotSwaps` `0/2`; Space 2 tạo object + 1 hoặc 2 `Delayed` `AreaHitEvent` |
| R (`387401`) | Nổ `168px` `2.04x` + `387402/387404` + lá chắn `15% MaxHP` (`387405`) | `AreaHitEvent` `168px` `2.04x` + `387402/387404` + `ShieldEvent{MaxHPPct: 0.15}` |
