# Chu Du (`10000112`) — Kế Hoạch & Triển Khai Go (`ChuDuBehavior`)

## 1. Phạm vi triển khai (`server_game/game/chudu.go`)
- Đăng ký `RegisterTankBehavior(10000112, func() ActorBehavior { return &ChuDuBehavior{} })`.
- Toàn bộ hằng số và helper dùng tiền tố riêng `cd*` để tránh trùng tên trong package `game`.

## 2. Cơ chế hoạt động trong Go
1. **Khởi tạo (`OnSpawn`):**
   - Đặt `mp = 100`, `eCharges = 3`, `eNextChargeAt = 0`, `nextRegenAt = now + 3000`.
2. **Tick (`OnTick`):**
   - Mỗi `3000ms`: hồi `+10 MP`.
   - Nạp `eCharges` mỗi `8000ms` khi `< 3`.
   - Nếu có quả cầu lửa (`388206`) hết hạn `8000ms`: tự nổ `168px` (`1.26 * EnergyAtk`, `388212`, Thiêu Đốt).
   - Nếu đang kênh `R`: mỗi `300ms` bắn nón `15°` dài `456px` (`0.375 * EnergyAtk`, `Lifesteal: 0.25`); mỗi `400ms` trừ `10 MP`, hết MP tự tắt kênh (`SlotSwap -> 388401`).
3. **Hạ gục (`OnKill`):**
   - Hồi `+15 MP`, gắn `388121`, giảm `1500ms` CD Space & `300ms` CD R.
4. **Kỹ năng (`OnUseSkill`, `OnBulletHit`):**
   - **Slot 0 (`388100`):** Bắn đạn năng lượng `1.0 * EnergyAtk`, tầm `480px`, `Basic: true`.
   - **Slot 1 (`388201`):** Kiểm tra `eCharges > 0`, trừ 1 charge, nạp `8000ms`, bắn đạn xuyên tường `388201` tầm `480px`; khi trúng nổ `168px` (`1.47 * EnergyAtk`) và đặt quả cầu `388206` (`8000ms`). `CD = 2000ms`.
   - **Slot 2 (`388301`):** Tụ lực `100ms` (`Ready: 1`), sau `100ms` gắn `388302`, sau `1100ms` giáng cột lửa `120px` (`3.23 * EnergyAtk`, `388322`) và kích nổ các quả cầu trong `120px`. `CD = 30000ms`.
   - **Slot 10 (`388401` / `388431`):** Nếu đang kênh -> hủy kênh (`SlotSwap -> 388401`, `CD = 6000ms`). Ngược lại kiểm tra `mp >= 10`, tụ lực `300ms` rồi mở kênh phun lửa.

## 3. Kiểm thử (`server_game/game/chudu_test.go`)
- Kiểm tra đăng ký `10000112`.
- Kiểm tra hồi `+10 MP` mỗi `3000ms` và `OnKill` (`+15 MP`, `388121`).
- Kiểm tra E (`3` charges, nạp `8000ms`, nổ `168px` `1.47x` + đặt cầu `388206`).
- Kiểm tra Space (`100ms` + `1100ms` nổ `3.23x` + kích nổ cầu).
- Kiểm tra R (kênh nón `15°` `0.375x`, tốn `10 MP` mỗi `400ms`, bấm lại để hủy).
