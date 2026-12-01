# Shadowblade (`10000108`) — Kế Hoạch & Triển Khai Go (`ShadowbladeBehavior`)

## 1. Phạm vi triển khai (`server_game/game/shadowblade.go`)
- Đăng ký `RegisterTankBehavior(10000108, func() ActorBehavior { return &ShadowbladeBehavior{} })`.
- Toàn bộ hằng số và helper dùng tiền tố riêng `sb*` để tránh trùng tên trong package `game`.

## 2. Cơ chế hoạt động trong Go
1. **Khởi tạo (`OnSpawn`):**
   - Đặt `mp = 100`, `eCharges = 2`, `eNextChargeAt = 0`, `nextEnergyDrainAt = now + 1000`.
2. **Năng lượng & Trường Space (`OnTick`, `OnBulletHit`, `OnKill`):**
   - `OnTick`: Giảm `5 MP` mỗi `1000ms`; nạp `eCharges` mỗi `8000ms`; phát xung trường Space mỗi `250ms` (x12 lần) bán kính `216px` (`0.18 * factor * EnergyAtk`, `+5 MP`, `383345`).
   - `OnBulletHit`: `383100` hồi `+5 MP`; `383211` nổ `96px` (`1.97 * factor * EnergyAtk`, `Basic: true`, `Lifesteal: 0.25`) + gắn `383212, 383213` + hồi `+10 MP`.
   - `OnKill`: Hồi `15% MaxHP` (`HealSelfMaxPct: 0.15`), `+15 MP`, giảm `15%` CD `Space` & `R` (`CooldownPctEvent`).
3. **Kỹ năng (`OnUseSkill`):**
   - **Slot 0 (`383100` / `383211`):** Nếu đang có buff E cường hóa (`enhanced`), bắn `383211` (`ThroughWalls: true`, tầm `480px`) và trả slot 0 về `383100`; ngược lại bắn `383100` (`1.0 * factor * EnergyAtk`, tầm `408px`).
   - **Slot 1 (`383201`):** Kiểm tra `eCharges > 0`, trừ 1 charge, nạp `8000ms`. Tụ lực `100ms` (`Ready: 1`), dịch chuyển `240px` (`MoveType: 5`), bật `enhanced = true`, `SlotSwap` slot 0 -> `383211`, gắn `383201, 383203..383205`. `CD = 3000ms`.
   - **Slot 2 (`383301`):** Tụ lực `500ms` (`ImmuneMS: 500`, `383311` object, `383312..383314`), lướt `960px/s` (`MoveType: 3`), đáp đất nổ `216px` (`3.19 * factor * EnergyAtk`) + tạo trường `383331` (`3000ms`). `CD = 25000ms`.
   - **Slot 10 (`383401`):** Nổ `216px` (`1.5 * factor * EnergyAtk`), gắn `383403..383405`, bản thân nhận `383406, 383402`. `CD = 10000ms`.

## 3. Kiểm thử (`server_game/game/shadowblade_test.go`)
- Kiểm tra đăng ký `10000108`.
- Kiểm tra hệ số MP (`100 MP -> 1.5x`), tiêu hao `5 MP/s` và hồi `+5 MP` khi đánh trúng.
- Kiểm tra E (`2` charges, dịch chuyển `100ms`, `SlotSwap` sang `383211`, nổ `96px` `1.97x` * factor).
- Kiểm tra Space (tụ lực `500ms`, lướt `960px/s`, nổ `216px` `3.19x` * factor + trường `250ms`).
- Kiểm tra R (`216px` `1.5x` * factor) và `OnKill` (`15% MaxHP`, `+15 MP`, giảm `15%` CD).
