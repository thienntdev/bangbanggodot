# Kakashi (`TankID = 10000055`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `KakashiBehavior`

- **File triển khai:** [kakashi.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/kakashi.go)
- **File test:** [kakashi_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/kakashi_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000055, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Bị động (`330101..330103`) & Thế Thân:**
  - Khi spawn gắn `330101, 330102, 330103`.
  - Khi nhận sát thương chí tử (`HP <= 0` và hết hồi `30000ms`) hoặc nhận sát thương kỹ năng trong `2000ms` sau chiêu R (`330403`): kích hoạt Thế Thân (`330131, 330132, 330133, 330135`, `ImmuneMS: 500`, `CleanseCC: true`) và đặt khúc gỗ `20003` (`LifeMS: 2500`).
- **Đánh thường (`slot 0`):**
  - Bình thường bắn `330100` (`1.0x` năng lượng, tầm `408px`).
  - Khi có cường hóa `330111`: thi triển `330141` (Lôi Độn) — dịch chuyển `<= 300px`, ẩn thân `500ms` (`330143`), sau `500ms` (`OnTick`) giáng sét `120px` gây `1.0x` sát thương + tê liệt `250ms` (`330145`).
- **Chiêu E (`slot 1`, `330201`):** Gắn `330202` lên mục tiêu, kích hoạt `330111`, cooldown `10000ms`.
- **Chiêu Space (`slot 2`, `330301` -> `330311`):**
  - Mở Thần Uy Không Gian (`330302, 330303`) trong `3000ms`, tái kích hoạt sau `1000ms` để đóng sớm không nổ, hết `3000ms` tự nhiên nổ `192px` gây `3.39x` năng lượng (`MPGain`/heal `0.75 * EnergyAtk` mỗi giây).
- **Chiêu R (`slot 3/10`, `330401`):**
  - Lướt `<= 480px`, quét `AreaHitEvent` hình chữ nhật `1.75x` năng lượng + làm chậm `330412` (`2000ms`) + đẩy lùi `72px`, đồng thời gắn `330402`, `330403` và `330111`.

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `330100` | Thập Tự Phi Tiêu | Đánh thường năng lượng (`1.0x`) |
| `330101..330103` | Thế Thân Thuật | Bộ buff bị động khi spawn |
| `330111` | Thần Uy (Cường hóa) | Chuyển đòn đánh thường kế tiếp sang `330141` (`2500ms`) |
| `330122` | Ấn Thần Uy | Buff tích tầng tăng sát thương khi trúng chiêu |
| `330131..330135` | Thế Thân | Ẩn thân `2500ms`, bất tử `500ms`, tăng `50%` tốc chạy |
| `330141`, `330143`, `330145` | Lôi Độn | Dịch chuyển `300px` & giáng sét `120px` |
| `330201`, `330202` | Bí Nhẫn Đồng Thuật | Chiêu E đánh dấu mục tiêu & kích hoạt `330111` |
| `330301..330308`, `330311` | Thần Uy Không Gian | Chiêu Space vùng bất tử/khống chế `192px`, nổ `3.39x` |
| `330401..330403`, `330412` | Lôi Thiết Chi Nhẫn | Chiêu R lướt `1.75x`, làm chậm `50%`, phản đòn Thế Thân |
