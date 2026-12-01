# Ngưu Ma Vương (`10000103`) — Kế Hoạch & Triển Khai Go (`OxBehavior`)

## 1. Phạm vi triển khai (`server_game/game/ox.go`)
- Đăng ký `RegisterTankBehavior(10000103, func() ActorBehavior { return &OxBehavior{} })`.
- Toàn bộ hằng số và helper dùng tiền tố riêng `ox*` để không trùng tên trong package `game`.

## 2. Cơ chế hoạt động trong Go
1. **Khởi tạo (`OnSpawn`):**
   - Khởi tạo `rCharges = 2`, đặt `periodicCryAt = nowMs + 3000`.
2. **Nội tại & Tick (`OnTick`, `OnTakeDamage`):**
   - `OnTakeDamage`: Nếu `!ctx.IsShieldAbsorbed` (hoặc sát thương HP > 0), tích lũy `dmgAccum += damage`; mỗi khi đạt `>= 10% MaxHP` sẽ trừ ngưỡng và kích hoạt `oxTriggerCry`.
   - `OnTick`:
     - Định kỳ mỗi `3000ms` kích hoạt `oxTriggerCry`.
     - Nạp lại `rCharges` mỗi `6000ms` nếu `< 2`.
     - Khi hết `ready` (`300ms` cho E/R, `1000ms` cho Space), thực thi pha giải phóng chiêu.
     - Khi hết choáng Space (`1500ms`) hoặc R (`500ms`), áp dụng debuff hậu choáng lên mục tiêu.
     - Chuyển hóa khiên E (`oxConvertShieldTicks`, mỗi `800ms` x 5 lần): hồi tối đa `5% MaxHP` nếu vẫn còn khiên `378202`.
3. **Kỹ năng (`OnUseSkill`):**
   - **Slot 0 (`378100`):** Bắn đạn vật lý `1.0 * Attack`, tốc độ `600`, tầm `336`, `CD = FireRateMS`.
   - **Slot 1 (`378201`):** Gọi `oxTriggerCry`, tụ lực `300ms`, sau đó lướt `408px` (`360px/s`, `MoveType: 3`), tạo khiên `25% MaxHP` (`378202`, `4000ms`) + `378203`, gây `1.62 * Attack` + kéo địch + `378213` (`4000ms`), đặt lịch 5 lần chuyển hóa khiên thành HP. `CD = 8000ms`.
   - **Slot 2 (`378301`):** Gọi `oxTriggerCry`, tụ lực `1000ms`, gây `3.57 * Attack` hình chữ nhật `720x192` (`HalfWidth: 96`) + choáng `378304` (`1500ms`), sau đó gắn `378302`/`378303` (`2500ms`). `CD = 25000ms` (giảm còn `5000ms` nếu bị ngắt khi tụ lực).
   - **Slot 10 (`378401`):** Kiểm tra `rCharges > 0`, trừ 1 charge, nạp lại sau `6000ms`, gọi `oxTriggerCry`, tụ lực `300ms`, gây `1.0 * Attack` bán kính `240px` + choáng `378402` (`500ms`) + đẩy lùi `72px` (`360px/s`, `MoveType: 1`), sau choáng gắn `378411..378413` (`2000ms`). `CD = 3000ms`.

## 3. Kiểm thử (`server_game/game/ox_test.go`)
- Kiểm tra đăng ký `10000103`.
- Kiểm tra nội tại `_cry` theo chu kỳ `3000ms`, nhận sát thương `>= 10% MaxHP`, và tăng stack `378131`.
- Kiểm tra E (tụ lực `300ms`, khiên `25% MaxHP`, chuyển hóa HP `800ms`, sát thương `1.62 * Attack` + debuff `378213`).
- Kiểm tra Space (tụ lực `1000ms`, sát thương `3.57 * Attack` hình chữ nhật, choáng `1500ms`, debuff hậu choáng).
- Kiểm tra R (`2` charges, hồi `6000ms`, tụ lực `300ms`, sát thương `1.0 * Attack` + đẩy lùi + choáng `500ms` + debuff hậu choáng).
