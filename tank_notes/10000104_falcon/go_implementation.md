# Falcon (`10000104`) — Kế Hoạch & Triển Khai Go (`FalconBehavior`)

## 1. Phạm vi triển khai (`server_game/game/falcon.go`)
- Đăng ký `RegisterTankBehavior(10000104, func() ActorBehavior { return &FalconBehavior{} })`.
- Toàn bộ hằng số và helper dùng tiền tố riêng `fl*` để tránh trùng tên trong package `game`.

## 2. Cơ chế hoạt động trong Go
1. **Khởi tạo (`OnSpawn`):**
   - Đặt `mp = 100`, `enhanced = 0`, `precisionCount = 0`, `reloading = false`, xóa toàn bộ `marks` và `radars`.
   - Gắn các buff nội tại `379101..379106`.
2. **Đạn dược & Nạp đạn (`OnUseSkill` slot 0, `OnTick`):**
   - Khi `mp < 10` và chưa nạp đạn: kích hoạt nạp đạn `1000ms` (`379114`), khi hoàn tất hồi `100 MP` (`MPGain: 100`) và xóa `379114`.
   - Bắn thường tiêu tốn `10 MP` (`MPGain: -10`). Khi `enhanced > 0`, bắn đạn `379211` với `Lifesteal: 0.5`; hết `5` phát thì xóa `379203`, `379204` và `SlotSwap` về `379100`.
3. **Đánh trúng (`OnBulletHit`):**
   - Đạn `379301` (Space): gắn `379302`, `379303` (`4000ms`) và lưu dấu ấn (`index = 0`, hạn `4000ms`) cho `targetID`.
   - Đạn thường (`Basic: true`):
     - Tăng `precisionCount` (`1..3` gắn `379111`, `379121`, `379122`; lần `4` reset về `0` và gắn `379113` trong `2000ms`).
     - Nếu là `379211`, có `25%` tỷ lệ gắn `379212` (`500ms`).
     - Nếu `targetID` đang mang dấu ấn Space còn hạn và `index < 4`: sinh `ObjectEvent` `379321+index`, đặt `DelayedAction` `400ms` nổ bán kính `192px` gây `0.75 + 0.25*index` sát thương năng lượng, cập nhật buff dấu ấn `379311..379313`.
4. **Chiêu E (`slot 1`), Space (`slot 2`), R (`slot 10`):**
   - **E (`379201`):** Lướt `336px` tốc độ `720px/s` (`MoveType: 4`), gắn `379202`, `379207`; sau `450ms` nạp đầy `100 MP`, đặt `enhanced = 5`, gắn `379203`, `379204`, `379206`, và `SlotSwap` slot 0 sang `379211`. `CD = 6000ms`.
   - **Space (`379301`):** Bắn đạn `379301` (`PierceWalls: true`, `1.57 * EnergyAtk`, `Speed: 720`). `CD = 25000ms`.
   - **R (`379401`):** Tạo radar `379402` tại điểm chỉ định trong `5000ms`, quét ngay lập tức và mỗi `250ms` trong `OnTick` bán kính `192px` gắn `379411`, `379412`. `CD = 8000ms`.

## 3. Kiểm thử (`server_game/game/falcon_test.go`)
- Kiểm tra đăng ký `10000104`.
- Kiểm tra tiêu hao `10 MP` mỗi phát bắn và tự nạp đạn `1000ms` khi `MP < 10`.
- Kiểm tra tích lũy 4 phát bắn kích hoạt `379113`.
- Kiểm tra chiêu `E` lướt + sau `450ms` nạp đầy MP và đổi slot 0 sang `379211` (5 phát).
- Kiểm tra chiêu `Space` gắn dấu ấn và kích nổ `400ms` (`0.75x`, `1.00x`, `1.25x`, `1.50x`).
- Kiểm tra chiêu `R` tạo radar `379402` và quét `192px` mỗi `250ms` trong `5000ms`.
