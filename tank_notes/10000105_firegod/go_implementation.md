# Hỏa Thần (`10000105`) — Kế Hoạch & Triển Khai Go (`FireGodBehavior`)

## 1. Phạm vi triển khai (`server_game/game/firegod.go`)
- Đăng ký `RegisterTankBehavior(10000105, func() ActorBehavior { return &FireGodBehavior{} })`.
- Toàn bộ hằng số và helper dùng tiền tố riêng `fg*` để tránh trùng tên trong package `game`.

## 2. Cơ chế hoạt động trong Go
1. **Khởi tạo (`OnSpawn`):**
   - Reset `meleeStage = -1` (dạng bắn xa), `trailEndAt = 0`, `lavaPools = nil`.
2. **Vệt dung nham (`OnTick`):**
   - Khi tung `E`, `Space`, hoặc `R`: bật `trailEndAt = now + 2000` và gắn `380111`.
   - Trong `OnTick`: mỗi `300ms` khi đang có vệt dung nham và vị trí thay đổi sẽ tạo vũng dung nham `380144` (`6000ms`); mỗi `1000ms` các vũng dung nham quét `72px` gắn Thiêu Đốt `380121` lên kẻ địch.
3. **Đánh thường (`slot 0`):**
   - `meleeStage < 0`: bắn đạn năng lượng `380100`, tầm `480px`, `1.0 * EnergyAtk`.
   - `meleeStage` trong `0..2`: tung đòn cận chiến `380141 + meleeStage` (`cone 180° / 192px` cho nhịp 0, 1; `circle / 216px` cho nhịp 2), `1.5 * EnergyAtk`, `Lifesteal: 0.75`, `Basic: true`, giảm `10%` CD còn lại của `E` (`CooldownPctEvent`), chuyển sang nhịp tiếp theo và `SlotSwap` tương ứng.
4. **Chiêu E (`slot 1`), Space (`slot 2`), R (`slot 10`):**
   - **E (`380201`):** Tụ lực `300ms` (`Ready: 1`, `380221`), nhảy `550ms` (`MoveType: 4`, `380202`, `380203`), đáp đất tại `850ms` nổ `380211` bán kính `192px` (`2.29 * EnergyAtk`, `380212`, `380121`) + buff `380214`, `380215`. `CD = 8000ms`.
   - **Space (`380301`):** Gắn `380301`, `380302` (`2000ms`), sau `2000ms` nổ `380311` bán kính `192px` (`7.25 * EnergyAtk`, `380312`, `380121`). `CD = 20000ms`.
   - **R (`380401`):** Gắn `380401`, `380402`, `380411`, khiên `1.5 * EnergyAtk`, `meleeStage = 0`, `SlotSwap` slot 0 sang `380141`. `CD = 8000ms`.
5. **Hạ gục (`OnKill`):**
   - Khi hạ gục mục tiêu, tạo vụ nổ `380161` tại vị trí mục tiêu sau `300ms`, bán kính `168px`, `1.0 * EnergyAtk`.

## 3. Kiểm thử (`server_game/game/firegod_test.go`)
- Kiểm tra đăng ký `10000105`.
- Kiểm tra R cấp khiên `1.5 * EnergyAtk` và combo cận chiến 3 nhịp (`380141 -> 380142 -> 380143 -> 380100`) kèm `Lifesteal: 0.75` và giảm `10%` CD E.
- Kiểm tra E (`300ms` + `550ms` = `850ms` nổ `2.29x` `192px`).
- Kiểm tra Space (`2000ms` nổ `7.25x` `192px`).
- Kiểm tra vệt dung nham `380144` sinh trong `OnTick`.
