# Night Wing (`10000114`) — Kế Hoạch & Triển Khai Go (`NightWingBehavior`)

## 1. Phạm vi triển khai (`server_game/game/nightwing.go`)
- Đăng ký `RegisterTankBehavior(10000114, func() ActorBehavior { return &NightWingBehavior{} })`.
- Toàn bộ hằng số và helper dùng tiền tố riêng `nw*` để tránh trùng tên trong package `game`.

## 2. Cơ chế hoạt động trong Go
1. **Khởi tạo (`OnSpawn`):**
   - Đặt `mp = 100`, `rCharges = 2`, `rNextChargeAt = 0`, `nextEnergyAt = now + 3000`, `enhanced = false`.
2. **Tick (`OnTick`):**
   - Mỗi `3000ms`: hồi `+10 MP`.
   - Nạp `rCharges` mỗi `8000ms` khi `< 2`.
   - Nếu đang kênh Space (`channelActive`): mỗi `250ms` (x12 lần) phóng `390311` (`TargetID: channelTarget`, `0.5 * Attack`, `ThroughWalls: true`).
3. **Đánh trúng (`OnBulletHit`):**
   - Tăng stack dấu ấn (`390111..390114`, đủ 5 -> `390115`, `390117`), hồi `+5 MP`.
   - `390221`: gắn `390222`, `390223` (`1500ms`), hồi `+25 MP`.
   - `390311`: hồi máu `0.25 * Attack` (`HealSelfMaxPct` tương đương `0.03`).
   - `390401`: gắn `390413`, giảm `10%` CD `E` (`CooldownPctEvent{SlotNo: 1, Factor: 0.9}`).
4. **Kỹ năng (`OnUseSkill`):**
   - **Slot 0 (`390100` / `390221`):** Nếu `enhanced`, bắn `390221` (`0.75 * Attack`, `Basic: true`) và trả slot 0 về `390100`; ngược lại bắn `390100` (`0.5 * Attack`, `Basic: true`).
   - **Slot 1 (`390201`):** Tốn `15 MP`, bật `enhanced = true`, `SlotSwap` slot 0 -> `390221`, gắn `390201..390204` (`6000ms`). `CD = 8000ms`.
   - **Slot 2 (`390301`):** Tốn `60 MP`, tụ lực `100ms` (`Ready: 1`), mở kênh `12` phi tiêu `390311` mỗi `250ms`, gắn `390301..390305`. `CD = 25000ms`.
   - **Slot 10 (`390401`):** Kiểm tra `rCharges > 0` & `mp >= 25`, trừ 1 charge & `25 MP`, tụ lực `100ms`, phóng `3` phi tiêu `390401` (`0°, ±30°`, `0.15 * Attack`, `ThroughWalls: true`). `CD = 4000ms`.

## 3. Kiểm thử (`server_game/game/nightwing_test.go`)
- Kiểm tra đăng ký `10000114`.
- Kiểm tra hồi `+10 MP` mỗi `3000ms` và dấu ấn 5 stack (`390115`).
- Kiểm tra E (`-15 MP`, `SlotSwap -> 390221`, cường hóa `0.75 * Attack`).
- Kiểm tra Space (`-60 MP`, `12` phi tiêu `390311` mỗi `250ms`).
- Kiểm tra R (`2` charges, `-25 MP`, 3 phi tiêu `390401` + giảm `10%` CD E).
