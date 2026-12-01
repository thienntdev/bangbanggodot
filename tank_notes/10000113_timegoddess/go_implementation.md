# Nữ Thần Thời Gian (`10000113`) — Kế Hoạch & Triển Khai Go (`TimeGoddessBehavior`)

## 1. Phạm vi triển khai (`server_game/game/timegoddess.go`)
- Đăng ký `RegisterTankBehavior(10000113, func() ActorBehavior { return &TimeGoddessBehavior{} })`.
- Toàn bộ hằng số và helper dùng tiền tố riêng `tg*` để tránh trùng tên trong package `game`.

## 2. Cơ chế hoạt động trong Go
1. **Khởi tạo (`OnSpawn`):**
   - Đặt `mp = 100`, `combatUntil = now`, `nextRegenAt = now + 500`, `reloading = false`.
2. **Tick (`OnTick`, `OnTakeDamage`):**
   - `OnTakeDamage`: cập nhật `combatUntil = now + 4000`.
   - `OnTick`:
     - Nếu `reloading && nowMs >= reloadEndAt`: hồi `100 MP` (`MPGain: 100`), xóa `389121`.
     - Nếu `!reloading && nowMs >= combatUntil && nowMs >= nextRegenAt`: hồi `+10 MP` mỗi `500ms`.
     - Nếu Thủ Hộ Thời Gian (`389401`) đang hoạt động: mỗi `1000ms` hồi `7% MaxHP` (`HealSelfMaxPct: 0.07`) trong tối đa `12000ms`.
3. **Kỹ năng (`OnUseSkill`, `OnBulletHit`):**
   - **Slot 0 (`389100`):** Kiểm tra `mp >= 20`, trừ `20 MP`, bắn đạn xuyên tường tầm `720px` tốc độ `500`; nếu `mp == 0` kích hoạt nạp đạn `1000ms` (`389121`). Khi trúng (`OnBulletHit`), nổ `144px` gây `0.75 * EnergyAtk` sát thương năng lượng.
   - **Slot 1 (`389201`):** Bắn đạn xuyên tường tầm `720px` tốc độ `900`, `1.75 * EnergyAtk`. Khi trúng (`OnBulletHit`), gắn `389202`, `389203` (`4000ms`). `CD = 8000ms`.
   - **Slot 2 (`389301`):** Gắn `389304` (`4000ms`), `389301`, `389305` (`2000ms`), hồi `100 MP`; sau `2000ms` gắn `389302` (`850ms`) và hồi `25%` máu đã mất (`HealSelfMissingPct: 0.25`). `CD = 30000ms`.
   - **Slot 10 (`389401`):** Triệu hồi `389401` (`ObjectEvent`, `LifeMS: 12000`) tại điểm chỉ định (tối đa `480px`), kích hoạt hồi máu định kỳ mỗi `1000ms`. `CD = 8000ms`.

## 3. Kiểm thử (`server_game/game/timegoddess_test.go`)
- Kiểm tra đăng ký `10000113`.
- Kiểm tra tiêu hao `20 MP` đánh thường, tự nạp `1000ms` khi `MP == 0`, và hồi `+10 MP` mỗi `500ms` ngoài giao tranh.
- Kiểm tra E (`1.75x`, `ThroughWalls: true`, `OnBulletHit` gắn `389202, 389203`).
- Kiểm tra Space (`2000ms` rewind + `389302`) và R (triệu hồi `389401` + hồi máu mỗi `1000ms`).
