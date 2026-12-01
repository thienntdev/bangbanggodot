# Elsa (`10000106`) — Kế Hoạch & Triển Khai Go (`ElsaBehavior`)

## 1. Phạm vi triển khai (`server_game/game/elsa.go`)
- Đăng ký `RegisterTankBehavior(10000106, func() ActorBehavior { return &ElsaBehavior{} })`.
- Toàn bộ hằng số và helper dùng tiền tố riêng `el*` để tránh trùng tên trong package `game`.

## 2. Cơ chế hoạt động trong Go
1. **Khởi tạo (`OnSpawn`):**
   - Đặt `rCharges = 2`, `rNextChargeAt = 0`, `channelActive = false`.
2. **Nội tại (`OnTakeDamage`, `OnTick`):**
   - `OnTakeDamage`: Nếu `isSkill && damage > 0` và `attackerID != 0`, gắn dấu ấn `381111..381116` (`2000ms`) lên `attackerID` và `381121`, `381122` (`1500ms`) lên bản thân.
   - `OnTick`: Nạp lại `rCharges` mỗi `8000ms` khi `< 2`; phát sóng Space mỗi `750ms` (tổng 5 đợt) khi đang niệm.
3. **Kỹ năng (`OnUseSkill`):**
   - **Slot 0 (`381100`):** Bắn đạn năng lượng `1.0 * EnergyAtk`, tầm `480px`, `Basic: true`.
   - **Slot 1 (`381201`):** Tụ lực `200ms` (`Ready: 1`), sau đó phóng nón `60°` bán kính `360px` gây `1.88 * EnergyAtk` (`MarkBuff: 381114, MarkBonusMult: 0.5`), đẩy lùi `216px` (`PushSpeed: 480, PushMoveType: 1`), gắn `381203`, `381204` và dấu ấn `381111..381116`. `CD = 6000ms`.
   - **Slot 2 (`381301` / `381501`):** Nếu đang niệm và đã qua `>= 1000ms`, hủy niệm (`SlotSwap` về `381301`, xóa `381303, 381305..381308`). Ngược lại bắt đầu niệm `5` đợt sóng mỗi `750ms` bán kính `216px`, `1.77 * EnergyAtk` (`MarkBuff: 381114, MarkBonusMult: 0.5`). `CD = 25000ms`.
   - **Slot 10 (`381401`):** Kiểm tra `rCharges > 0`, trừ 1 charge, nạp sau `8000ms`. Tạo `381401`, sau `650ms` nổ `381403` bán kính `168px` gây `2.37 * EnergyAtk` (`MarkBuff: 381114, MarkBonusMult: 0.5`), gắn dấu ấn và `381412`, `381415`. `CD = 4000ms`.

## 3. Kiểm thử (`server_game/game/elsa_test.go`)
- Kiểm tra đăng ký `10000106`.
- Kiểm tra nội tại đánh dấu khi nhận sát thương kỹ năng.
- Kiểm tra E (tụ lực `200ms`, nón `360px / 60°`, `1.88x`, `MarkBonusMult: 0.5`).
- Kiểm tra Space (niệm 5 đợt mỗi `750ms`, hủy sau `>= 1000ms`).
- Kiểm tra R (`2` charges, nạp `8000ms`, nổ `650ms` `2.37x` `168px`).
