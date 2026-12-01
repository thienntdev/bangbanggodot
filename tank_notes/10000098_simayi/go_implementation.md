# Tư Mã Ý (`10000098`) — Triển khai Go (`SimayiBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [simayi.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/simayi.go)
- Unit test: [simayi_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/simayi_test.go)
- Đăng ký `RegisterTankBehavior(10000098, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`SimayiActions`) | Go (`SimayiBehavior`) |
|---|---|---|
| Bị động Cầu (`373101`) | `+1` cầu mỗi `5000ms` (tối đa 3), kill hồi `3` cầu + reset CD Space | `OnTick` cộng `orbCount` mỗi `5000ms` + `SlotSwap` `2 → 373320/330/340`; `OnKill` set `orbCount=3` + reset CD Space |
| E (`373201`) | 3 charge (`6s`), `300ms` nổ `108px` `1.83x` + Hắc Cầu `8s` nổ `1.83x` | `eCount` (max 3), `Delayed` `300ms` nổ `108px` `1.83x` + lưu `orb` & `Delayed` `8300ms` nổ `96px` `1.83x` |
| Space (`373301..340`) | Phóng `orbCount` viên + Hắc Cầu (`1500px/s`, `(1 + 0.5*n)x`, hồi `0.5 * EnergyAtk`) | Phóng `orbCount` + số Hắc Cầu đang sống (`FireEvent{ThroughWalls: true}`), `OnBulletHit` tăng `hitStacks` & hồi máu |
| R (`373401`) | 2 charge (`8s`), nón `384px/45°` `1.83x` + đẩy lùi + đẩy Hắc Cầu `480px` (`2.04x`) | `rCount` (max 2), `AreaHitEvent{Shape: "cone", Radius: 384, AngleDeg: 45, PushTargets: true}` + đẩy Hắc Cầu (`AreaHitEvent` `2.04x`) |
