# Phượng Hoàng Lửa (`TankID = 10000059`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `PhoenixBehavior`

- **File triển khai:** [phoenix.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/phoenix.go)
- **File test:** [phoenix_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/phoenix_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000059, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Bị động (`334101`):** Gắn `334101` khi spawn; các kỹ năng E, Space, R gắn kèm `334111, 334112` (thiêu đốt `2000ms` & giảm `30%` tốc đánh).
- **Đánh thường (`slot 0`, `334010`):** Bắn `FireEvent` năng lượng `1.0 * EnergyAtk`, tầm `408px`.
- **Chiêu E (`slot 1`, `334021` -> `334023`):**
  - Bay `432px`, gắn `334210, 334211/334261, 334212, 334252`, giảm `50%` sát thương nhận (`720ms`), quét `AreaHitEvent` hình chữ nhật `1.38x` năng lượng + thiêu đốt `334111, 334112`.
  - Khi lần bay 1 trúng địch (`OnAreaHit`), mở khóa lần bay 2 (`334023`) trong `3000ms` (`SlotSwaps` + `334232`).
  - Đặt vệt lửa `334241` tồn tại `3000ms`, trong `OnTick` mỗi `1000ms` thiêu đốt bán kính `72px` (`0.91x`).
- **Chiêu Space (`slot 2`, `334031`):**
  - Hóa trứng `2500ms` (`334306`, khiên `50%` MaxHP, buff `334301, 334303, 334305, 334307`).
  - Mỗi `500ms` (5 đợt) đốt `288px` (`0.88x` năng lượng + `334312, 334313`).
  - Đợt 5 kết thúc thành công: hồi đầy máu (`HealSelfMaxPct: 1.0`), reset E & R, choáng `288px` (`334332`, `2000ms`), gắn `334333`.
- **Chiêu R (`slot 3/10`, `334041`):**
  - Cooldown `8000ms`, nổ `192px` gây `2.14x` năng lượng + câm lặng `334411` (`1500ms`) + làm chậm `334412` (`1500ms`) + thiêu đốt `334111, 334112`.

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `334010` | Liệt Diễm | Đánh thường năng lượng (`1.0x`) |
| `334101`, `334111`, `334112` | Liệt Diễm Chước Thiêu | Bị động & thiêu đốt `2000ms` |
| `334021`, `334023`, `334210..334261` | Phượng Vũ Cửu Thiên | Bay `432px` (`1.38x`), tái kích hoạt lần 2, vệt lửa `334241` (`0.91x`) |
| `334031`, `334301..334333` | Niết Bàn Trọng Sinh | Hóa trứng `2500ms`, đốt `0.88x`/0.5s, hồi đầy HP & choáng `2s` |
| `334041`, `334411`, `334412` | Liệt Diễm Xung Kích | Nổ `192px` (`2.14x`), câm lặng & làm chậm `1.5s` |
