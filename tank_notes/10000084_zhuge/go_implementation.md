# Gia Cát Lượng (`10000084`) — Triển khai Go (`ZhugeBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [zhuge.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/zhuge.go)
- Unit test: [zhuge_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/zhuge_test.go)
- Đăng ký `RegisterTankBehavior(10000084, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`ZhugeActions`) | Go (`ZhugeBehavior`) |
|---|---|---|
| Hồi MP & Kill | Spawn `100 MP`, `+5 MP/s`, `+30 MP` khi hạ địch | `OnTick` cộng `+5 MP` mỗi `1000ms`, `OnKill` cộng `+30 MP` |
| Đổi Thời tiết (R) | `(weather + 1) % 3`, đổi slot `1, 2, 10`, reset CD `1, 2` | `OnUseSkill(10)`: xoay `weather`, xóa buff cũ, gắn buff mới, `SlotSwaps` + `Cooldowns` reset `1, 2` về `0` |
| Gió E (`358501`) & Space (`358601`) | E xuyên tường/mục tiêu hất `358501` + nổ `1.73x`; Space bão `3` tick `2.5x` + kéo tâm | `FireEvent{Piercing: true, ThroughWalls: true}` + `OnBulletHit` `Delayed` `1.73x`; Space `Delayed` `500ms` + 3 tick `1000ms` (`2.5x`, tick 3 `PushTargets: true`) |
| Sét E (`358201`) & Space (`358301`) | E `300ms` → `1.81x` `120px`; Space `1250ms` → `4.62x` `96px` + 2 tick `0.9x` | `ObjectEvent` + `Delayed` `300ms` (`1.81x`); Space `1250ms` (`4.62x`) + 2 `Delayed` `0.9x` |
| Sương E (`358801`) & Space (`358901`) | E `358921` chặn skill phản `1.17x` + `30%` shield + regen; Space `1000ms` → `358902/358903` | `OnUseSkill` bật `guardUntilMS`; `OnTakeDamage(isSkill=true)` phản `1.17x` + `358922/358924/358925/358926` + `MPGain: 30`; Space `Delayed` `1000ms` cấp `358902/358903` |
