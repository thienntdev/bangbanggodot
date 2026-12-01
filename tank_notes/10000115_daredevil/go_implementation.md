# Daredevil (`10000115`) — Kế Hoạch & Triển Khai Go (`DaredevilBehavior`)

## 1. Phạm vi triển khai (`server_game/game/daredevil.go`)
- Đăng ký `RegisterTankBehavior(10000115, func() ActorBehavior { return &DaredevilBehavior{} })`.
- Toàn bộ hằng số và helper dùng tiền tố riêng `dd*` để tránh trùng tên trong package `game`.

## 2. Cơ chế hoạt động trong Go
1. **Khởi tạo (`OnSpawn`):**
   - Đặt `eCharges = 2`, `spaceCharges = 3`, `rCharges = 2`, `empowered = false`, `spreadUntil = 0`.
2. **Nạp charge (`OnTick`):**
   - Nạp lần lượt `eCharges` (`8000ms`), `spaceCharges` (`8000ms`), `rCharges` (`6000ms`).
3. **Đánh trúng (`OnBulletHit`):**
   - `391111` (đánh thường cường hóa): gắn `391122` (`500ms`) và hồi `10%` máu đã mất (`HealSelfMissingPct: 0.10`).
   - `391211` (móc E): gắn `391212` (`1000ms`), `391214` (`2000ms`), và kéo Daredevil lao tới mục tiêu (`MoveType: 3, Speed: 720`).
   - `391411` (R): gắn `391412, 391413, 391414`.
4. **Kỹ năng (`OnUseSkill`):**
   - **Slot 0 (`391100` / `391111` / `391311`):**
     - Nếu `empowered`: bắn `391111` (`1.5 * Attack`, tầm `480px`), trả slot 0 về `391100` (hoặc `391311` nếu đang trong Space).
     - Nếu đang trong Space (`spreadUntil > now`): bắn `3` tia `391311` (`0°, ±15°`, `1.0 * Attack`, `Lifesteal: 0.25`).
     - Mặc định: bắn `391100` (`1.0 * Attack`, tầm `336px`).
   - **Slot 1 (`391201`):** Kiểm tra `eCharges > 0`, trừ 1 charge, nạp `8000ms`, bật `empowered` + Sổ Nợ `391113` (`DamageReducePct: 0.25, DamageReduceMS: 1000`), bắn `391211` (`1.58 * Attack`, `ThroughWalls: true`). `CD = 4000ms`.
   - **Slot 2 (`391301`):** Kiểm tra `spaceCharges > 0`, trừ 1 charge, nạp `8000ms`, tụ lực `100ms`, nổ `192px` (`2.06 * Attack`, `391302`), bật `391303, 391305..391308` (`2000ms`), `SlotSwap` slot 0 -> `391311`. `CD = 5000ms`.
   - **Slot 10 (`391401`):** Kiểm tra `rCharges > 0`, trừ 1 charge, nạp `6000ms`, bắn `391411` (`1.87 * Attack`, `Piercing: true, ThroughWalls: true`). `CD = 3000ms`.

## 3. Kiểm thử (`server_game/game/daredevil_test.go`)
- Kiểm tra đăng ký `10000115`.
- Kiểm tra E (`2` charges, cường hóa `391111` `1.5x` + hồi `10%` máu đã mất, móc `391211` kéo lao tới).
- Kiểm tra Space (`3` charges, `100ms` nổ `192px` `2.06x`, mở khóa 3 tia `391311`).
- Kiểm tra R (`2` charges, `1.87x` `Piercing + ThroughWalls`, gắn `391413`).
