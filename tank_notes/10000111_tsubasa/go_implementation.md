# Tsubasa (`10000111`) — Kế Hoạch & Triển Khai Go (`TsubasaBehavior`)

## 1. Phạm vi triển khai (`server_game/game/tsubasa.go`)
- Đăng ký `RegisterTankBehavior(10000111, func() ActorBehavior { return &TsubasaBehavior{} })`.
- Toàn bộ hằng số và helper dùng tiền tố riêng `ts*` để tránh trùng tên trong package `game`.

## 2. Cơ chế hoạt động trong Go
1. **Khởi tạo (`OnSpawn`):**
   - Đặt `mp = 150`, `eCharges = 2`, `eNextChargeAt = 0`.
2. **Nạp charge E (`OnTick`):**
   - Khi `eCharges < 2` và `nowMs >= eNextChargeAt`: tăng `eCharges`, nạp tiếp `6000ms` nếu vẫn `< 2`.
3. **Đánh trúng (`OnBulletHit`):**
   - `386100`: hồi `+5 MP` (`MPGain`).
   - `386301`: hồi `+25 MP`.
   - `386401`: gắn `386402` (`1500ms`), phóng cầu `386411` (`TargetID: ctx.ActorID`, `ThroughWalls: true`, `Speed: 1250`).
   - `386411`: giảm `25%` CD còn lại của R (`CooldownPctEvent{Factor: 0.75}`), tạo khiên `1.5 * Attack`, hồi `+50 MP`, gắn `386111` (`1500ms`).
4. **Kỹ năng (`OnUseSkill`):**
   - **Slot 0 (`386100`):** Bắn đạn vật lý `1.5 * Attack`, tốc độ `1050`, tầm `552px`, `Basic: true`.
   - **Slot 1 (`386201`):** Kiểm tra `eCharges > 0` và `mp >= 50`, trừ 1 charge & `50 MP`, nạp `6000ms`, lướt `300px` tốc độ `720px/s` (`MoveType: 3`), gắn `386111`, `386232`, `386202`, `386221`. `CD = 3000ms`.
   - **Slot 2 (`386301`):** Kiểm tra `mp >= 50`, trừ `50 MP`, tụ lực `500ms` (`Ready: 1`, `386311`, `386312`), sau `500ms` bắn đạn `2.94 * Attack` (`Piercing: true, ThroughWalls: true`). `CD = 30000ms`.
   - **Slot 10 (`386401`):** Kiểm tra `mp >= 25`, trừ `25 MP`, bắn đạn xuyên tường `1.58 * Attack`. `CD = 8000ms`.

## 3. Kiểm thử (`server_game/game/tsubasa_test.go`)
- Kiểm tra đăng ký `10000111`.
- Kiểm tra đánh thường `1.5 * Attack` và hồi `+5 MP`.
- Kiểm tra E (`2` charges, tốn `50 MP`, nạp `6000ms`, lướt `300px`).
- Kiểm tra Space (`50 MP`, tụ lực `500ms`, `2.94 * Attack`, `Piercing + ThroughWalls`, hồi `+25 MP`).
- Kiểm tra R (`25 MP`, `1.58 * Attack`, phóng cầu `386411` và bắt cầu hồi `+50 MP` + khiên `1.5 * Attack` + giảm `25%` CD R).
