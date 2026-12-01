# Cửu Vĩ Hồ (`10000086`) — Triển khai Go (`FoxBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [fox.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/fox.go)
- Unit test: [fox_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/fox_test.go)
- Đăng ký `RegisterTankBehavior(10000086, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`FoxActions`) | Go (`FoxBehavior`) |
|---|---|---|
| Bị động Hồ Hỏa (`360101`) | Đủ 5 tầng phóng 5 viên `360601` (`0.8^n`, hồi `0.5 * EnergyAtk`) | `stackFireLocked` tăng `fireCount` 1..5, đủ 5 kích hoạt `foxfireLeft=5`, `OnTick` mỗi `400ms` bắn `360601` (`TargetID` / `AreaHitEvent` `480px`) + `OnBulletHit(360601)` hồi máu |
| E (`360401`) | 3 charge (`6000ms`), 3 tia `-15°/0°/+15°` xuyên tường/mục tiêu (`1.65x`, `0.75^n`), trúng giảm `300ms` CD + tích Hồ Hỏa | 3 `FireEvent{Piercing: true, ThroughWalls: true, DamageMult: 1.65}`, `OnBulletHit(360401)` giảm `eNextChargeMS` `300ms` và gọi `stackFireLocked` |
| Space (`360701`) | 3 charge (`6000ms`), nổ đầu `168px` (`1.0x` + `360302/360311`), `50ms` dịch chuyển `336px` + nổ cuối | `ObjectEvent{360303}` + `AreaHitEvent` `168px` (`ConditionalBuffs` `360311` require `360302`), `Delayed` `50ms` `MoveEvent{MoveType: 5}` + `AreaHitEvent` |
| R (`360201`) | Homing `360201` (`1.56x`, `ThroughWalls`), trúng gắn `360202/360203` + tích Hồ Hỏa | `FireEvent{Template: 360201, TargetID: targetID, ThroughWalls: true, DamageMult: 1.56}`, `OnBulletHit(360201)` gắn `360202/360203` + `stackFireLocked` |
