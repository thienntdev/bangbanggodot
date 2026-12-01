# Sniper (`10000101`) — Triển khai Go (`SniperBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [sniper.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/sniper.go)
- Unit test: [sniper_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/sniper_test.go)
- Đăng ký `RegisterTankBehavior(10000101, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`SniperActions`) | Go (`SniperBehavior`) |
|---|---|---|
| Bị động Ngắm & Ngụy trang | `OnTick` đứng yên `1500ms` bật `376142`, tích `376141` x10; `2000ms` ngoài giao tranh bật `376111/112` | `OnTick` theo dõi vị trí `lastX/Y` & `combatEndMS`, cấp `376142`/`376141` và `SlotSwap(0→376151)` hoặc `376111/112` |
| Dấu ấn `376410` | Kỹ năng trúng địch kích hoạt `1.0 * Attack` chuẩn nếu đã có `376410` | `markHitArea` đính kèm `OnHitBuffs: [376410]` + `rMarks` hoặc `MarkBuff: 376410` |
| Đánh thường (`376100` / `376151`) | `376151` (`960px`, `2.0x`) giảm `15%` CD Space | `OnBulletHit(376151)` trả `376321` + `CooldownPcts(2, 0.85)` |
| E (`376201`) | Xuyên tường `480px` (`1.75x`) + đẩy lùi `240px` + `376203` | `FireEvent{ThroughWalls: true}`, `OnBulletHit(376201)` đẩy `AreaHitEvent` `PushTargets: true` + `376203` |
| Space (`376301` → `376310/320/330`) | 3 phát đặc biệt tuần tự (`2.5x`, `3.0x` AOE, `3.5x` tia `960x48`) | `specialIdx` `0..2`, `SlotSwap` `0 → 376310/320/330`, `Delayed` windup + `AreaHitEvent` tia `rect 960x48` ở phát 3 |
| R (`376401`) | Đặt mìn `15s`, chạm nổ `120px` sau `1s` (`2.05x`) | `ObjectEvent{376401}` + `OnTick` kiểm tra hoặc `Delayed` kích nổ `120px` (`2.05x`) |
