# Thạch Thần (`10000109`) — Kế Hoạch & Triển Khai Go (`StoneGodBehavior`)

## 1. Phạm vi triển khai (`server_game/game/stonegod.go`)
- Đăng ký `RegisterTankBehavior(10000109, func() ActorBehavior { return &StoneGodBehavior{} })`.
- Toàn bộ hằng số và helper dùng tiền tố riêng `sg*` để tránh trùng tên trong package `game`.

## 2. Cơ chế hoạt động trong Go
1. **Khởi tạo (`OnSpawn`):**
   - Đặt `nextShieldAt = now + 3000`, reset trạng thái `burrow` và `storm`.
2. **Tick (`OnTick`):**
   - Mỗi `3000ms`: tạo khiên `5% MaxHP` (`ShieldEvent{MaxHPPct: 0.05}`).
   - Khi đang `burrow`: mỗi `500ms` hồi `5%` máu đã mất (`HealSelfMissingPct: 0.05`); tại `1000ms` gắn `384208, 384217, 384218`; tại `3500ms` tự kích hoạt trồi lên sau `500ms` (`4000ms`).
   - Khi đang `storm`: mỗi `500ms` quét `192px` gây `0.25 * Attack` (hoặc `1.25 * Attack`), trong `OnAreaHit` tăng `stormCount`; khi `stormCount == 5` mở khóa `384421` (`SlotSwap`, reset CD `0`).
3. **Kỹ năng (`OnUseSkill`):**
   - **Slot 0 (`384100`):** Bắn đạn vật lý `1.0 * Attack`, tầm `336px`, `Basic: true`.
   - **Slot 1 (`384201` / `384211`):** Pha 1 vào độn thổ (`5% MaxHP` khiên, `SlotSwap` -> `384211`). Pha 2 (trong `1000..3000ms`) tạo `384213`, sau `500ms` dịch chuyển `480px` và nổ `168px` (`1.62 * Attack`, `384222`), `CD = 8000ms`.
   - **Slot 2 (`384301`):** Tụ lực `300ms` (`Ready: 1`), lướt `480px` tốc độ `960px/s` (`MoveType: 3`), kết thúc nổ `168px` (`2.24 * Attack`, `384342`) + khiên `20% MaxHP`. `CD = 30000ms`.
   - **Slot 10 (`384401` / `384421`):** Pha 1 bật bão `5000ms` (`CD = 5000ms`). Pha 2 (khi `stormCount == 5`) tụ lực `150ms` bắn `5` tia `384421` (`0°, ±72°, ±144°`, `2.08 * Attack`, `Piercing: true, ThroughWalls: true`), `CD = 6000ms`.

## 3. Kiểm thử (`server_game/game/stonegod_test.go`)
- Kiểm tra đăng ký `10000109`.
- Kiểm tra nội tại khiên `5% MaxHP` mỗi `3000ms`.
- Kiểm tra E độn thổ (`SlotSwap -> 384211`, hồi `5%` máu đã mất) & trồi lên (`1.62x` `168px`).
- Kiểm tra Space (`300ms` tụ lực, lướt `480px`, nổ `2.24x` + khiên `20%`).
- Kiểm tra R bão đá tích 5 stack -> `SlotSwap -> 384421` và bắn 5 phiến đá `2.08x`.
