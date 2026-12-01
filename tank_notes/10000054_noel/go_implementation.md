# Ông già Noel (`TankID = 10000054`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `NoelBehavior`

- **File triển khai:** [noel.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/noel.go)
- **File test:** [noel_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/noel_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000054, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Bị động (`329101`):** Gắn buff `329101` khi spawn; mỗi lần dùng chiêu E, Space hoặc R thả 1 hộp quà (`329103` / `329104` / `329105`) tồn tại `5000ms` xung quanh vị trí hiện tại.
- **Đánh thường (`slot 0`, `329100`):** Bắn `FireEvent` năng lượng `1.0 * EnergyAtk`, tầm `480px`.
- **Chiêu E (`slot 1`, `329201`):**
  - Quản lý `eCount` (tối đa `3` lần), nạp mỗi lần `6000ms`, giãn cách dùng `1500ms`.
  - Vận sức `50ms` (`readyActive`), sau đó hồi máu bản thân (`2.25 * EnergyAtk / MaxHP`) và bắn `329201` xuyên mục tiêu (`Piercing: true`, `2.25x` năng lượng).
- **Chiêu Space (`slot 2`, `329301`):**
  - Cooldown `25000ms`, tầm `960px`.
  - Khi trúng mục tiêu (`OnBulletHit` cho `329301`): gắn `329301` (`1150ms`) & `329302` (`830ms`), sau `830ms` đặt hộp `329303` (`8000ms`) và gắn khóa `329304, 329305, 329306` (`8000ms`).
- **Chiêu R (`slot 3/10`, `329401`):**
  - Quản lý `rCount` (tối đa `3` lần), nạp mỗi lần `6000ms`, giãn cách dùng `1500ms`.
  - Vận sức `50ms` (`readyActive`), bắn `329401` tới `<= 720px`; khi nổ (`OnBulletHit` cho `329401`) gây `1.65x` năng lượng trong bán kính `120px` + làm chậm `329402` (`2000ms`).

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `329100` | Cầu Tuyết | Đánh thường năng lượng (`1.0x`) |
| `329101` | Phát Quà Đại Tiệc | Buff nội tại khi spawn |
| `329103`, `329104`, `329105` | Hộp quà Tím / Xanh / Đỏ | Vật thể quà thả ra mỗi khi dùng chiêu (`5000ms`) |
| `329201` | Tuần Lộc Xung Phong | Chiêu E xuyên mục tiêu (`2.25x`), tích 3 lần |
| `329301` | Hộp Quà Noel | Chiêu Space & buff đánh dấu `1150ms` |
| `329302` | Hẹn giờ Hộp Quà | Buff `830ms` trước khi nhốt hộp |
| `329303` | Hộp Quà Noel (Vật thể) | Vật thể hộp nhốt `8000ms` |
| `329304`, `329305`, `329306` | Khóa Hộp Quà | Bộ buff khóa hành động `8000ms` |
| `329401` | Cầu Tuyết Điên Cuồng | Chiêu R nổ `120px` (`1.65x`), tích 3 lần |
| `329402` | Làm chậm Cầu Tuyết | Giảm `50%` tốc chạy trong `2000ms` |
