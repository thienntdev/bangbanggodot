# Hikari (`10000107`) — Kế Hoạch & Triển Khai Go (`HikariBehavior`)

## 1. Phạm vi triển khai (`server_game/game/hikari.go`)
- Đăng ký `RegisterTankBehavior(10000107, func() ActorBehavior { return &HikariBehavior{} })`.
- Toàn bộ hằng số và helper dùng tiền tố riêng `hk*` để tránh trùng tên trong package `game`.

## 2. Cơ chế hoạt động trong Go
1. **Khởi tạo (`OnSpawn`):**
   - Đặt `eCharges = 2`, `eNextChargeAt = 0`.
2. **Nạp charge E (`OnTick`):**
   - Khi `eCharges < 2` và `nowMs >= eNextChargeAt`: tăng `eCharges`, nạp tiếp `6000ms` nếu vẫn `< 2`.
3. **Kỹ năng (`OnUseSkill`, `OnBulletHit`):**
   - **Slot 0 (`382100`):** Bắn đạn năng lượng `1.0 * EnergyAtk`, tầm `480px`, `Basic: true`.
   - **Slot 1 (`382201`):** Kiểm tra `eCharges > 0`, trừ 1 charge, nạp sau `6000ms`. Gắn `382122`, `382123`, bắn đạn xuyên tường `382201` (`Speed: 750`). Khi trúng (`OnBulletHit`), tạo `382201` (`380ms`) và nổ bán kính `168px` (`1.0 * EnergyAtk` + `TargetMissingPct: 0.05`), gắn `382213`, `382214`, `382111..382113`. `CD = 3000ms`.
   - **Slot 2 (`382301`):** Tụ lực `1000ms` (`Ready: 1`, `382322`), phát `3` nhịp xung tại `1000ms`, `2500ms`, `4000ms` bán kính `432px`: giải CC (`CleanseCC: true`), hồi `10% / 5% / 5% MaxHP` (`HealSelfMaxPct`), gây `10% / 5% / 5%` máu đã mất (`TargetMissingPct`) + kéo vào tâm (`PushTargets: true, PushSpeed: 360, PushMoveType: 1`), gắn `382111..382113`, `382605..382608`. `CD = 30000ms`.
   - **Slot 10 (`382401`):** Tạo `382401` (`750ms`), sau `750ms` tạo `382402` (`550ms`) và nổ bán kính `168px` gây `1.0 * EnergyAtk`, gắn `382412` và `382111..382113`. `CD = 8000ms`.

## 3. Kiểm thử (`server_game/game/hikari_test.go`)
- Kiểm tra đăng ký `10000107`.
- Kiểm tra E (`2` charges, nạp `6000ms`, `ThroughWalls: true`, `OnBulletHit` nổ `168px` + `TargetMissingPct: 0.05`).
- Kiểm tra Space (`3` nhịp xung `1000 / 2500 / 4000ms`, hồi `10% / 5% / 5%` + `CleanseCC` + kéo vào tâm).
- Kiểm tra R (`750ms` nổ `168px` + `382412`).
