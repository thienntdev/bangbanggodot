# Bí Ngô Vương (`TankID = 10000052`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `PumpkinBehavior`

- **File triển khai:** [pumpkin.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/pumpkin.go)
- **File test:** [pumpkin_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/pumpkin_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000052, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Đánh thường (`slot 0`, `327100`):** Bắn `FireEvent` năng lượng `1.0 * EnergyAtk`, tầm `480px`.
- **Chiêu E (`slot 1`, `327201`):** Quản lý `eCount` (tối đa `2` lần tích trữ), thời gian hồi mỗi điểm `8000ms` (`eNextChargeMS`), khoảng cách dùng `4000ms`. Khi dùng tạo `ObjectEvent` bẫy `327201` (`LifeMS: 45000`) tại điểm chỉ định (`<= 480px`).
- **Chiêu Space (`slot 2`, `327301`):**
  - Pha tụ lực `500ms` (`readyActive`, `MoveType: 5` đứng yên, `SkillEvent` `Ready: 1`), đặt cooldown `30000ms`.
  - Sau `500ms` (`OnTick`): bắn `327301` (`960px`, `School: "energy"`).
  - Khi trúng mục tiêu (`OnBulletHit` cho `327301`): nổ `AreaHitEvent` bán kính `192px`, tính hệ số sát thương theo khoảng cách bay (`1.11 + 6.66 * min(960, dist) / 960`), choáng `327302` (`1500ms`) và đặt cổng `327303` (`LifeMS: 6000`).
- **Chiêu R (`slot 3/10`, `327401`):**
  - Kích hoạt `volleyActive` trong `5000ms`, gắn `327401` & `327402`.
  - Trong `OnTick`, mỗi `500ms` (10 lần) phóng đạn `327411` (`0.65 * EnergyAtk`, `School: "energy"`).
  - Khi `327411` trúng mục tiêu (`OnBulletHit`): hồi `5%` máu đã mất (`HealSelfMissingPct: 0.05`).
  - Hết 10 đợt: gỡ `327401`, `327402` và đặt cooldown `10000ms`.

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `327100` | Đầu Bí Ngô | Đánh thường năng lượng (`1.0x`) |
| `327102` | Tà Linh Nhập Thể | Buff nội tại khi spawn |
| `327201` | Quỷ Hỏa Bí Ngô | Chiêu E & vật thể bẫy `45000ms` |
| `327301` | U Linh Chi Vương | Chiêu Space & đạn nổ `192px` (`1.11x..7.77x`) |
| `327302` | Choáng U Linh Chi Vương | Choáng `1500ms` khi nổ Space |
| `327303` | Cổng U Linh | Vật thể cổng truyền tống `6000ms` |
| `327401` | U Linh Đại Quân | Chiêu R & buff duy trì `5000ms` |
| `327402` | Khóa R | Buff khóa nút R trong `5000ms` |
| `327411` | Đạn U Linh | Đạn đuổi `0.65x`, hồi `5%` máu đã mất khi trúng |
