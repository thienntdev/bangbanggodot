# Thiên Thần (`TankID = 10000061`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `AngelBehavior`

- **File triển khai:** [angel.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/angel.go)
- **File test:** [angel_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/angel_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000061, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Hai dạng Thánh (`!fallen`) / Đọa (`fallen`):**
  - Khi spawn: mặc định ở dạng Thánh, gắn buff `336401` (`DamageReducePct: 0.25`).
  - Chiêu R (`slot 3/10`, `336101` <-> `336501`): lướt `360px`, bất tử `1000ms`, tăng `50%` tốc chạy (`336109`, `3000ms`), hoán đổi toàn bộ 4 slot (`SlotSwaps`) và reset cooldown E (`SlotNo: 1, CooldownMS: 0`).
- **Đánh thường (`slot 0`):**
  - Thánh (`336100`): `1.0 * EnergyAtk` năng lượng, tầm `336px`.
  - Đọa (`336500`): `1.25 * Attack` vật lý, tầm `480px`.
- **Chiêu E (`slot 1`, `6000ms` CD):**
  - Thánh (`336201`): hồi máu bản thân `2.23 * EnergyAtk` và phóng tia sáng nảy `336211` (`1.78 * EnergyAtk` năng lượng).
  - Đọa (`336601`): tụ lực `500ms` (`readyActive`), sau `500ms` (`OnTick`) quét hình nón `408px` (`20°`) gây `1.95 * 1.25 = 2.4375 * Attack` vật lý và kéo mục tiêu lại gần (`PushTargets: true`).
- **Chiêu Space (`slot 2`, `25000ms` CD):**
  - Thánh (`336301`): bất tử `1000ms`, sau `1000ms` (`OnTick`) nổ `240px` đẩy lùi `240px`, giải khống chế + hồi `2.96 * EnergyAtk` + bất tử `2000ms` (`336311`).
  - Đọa (`336701`): nổ ngay `216px` gây `4.55 * 1.25 = 5.6875 * Attack` vật lý + choáng `2000ms` (`336702`).

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `336100`, `336500` | Đánh thường Thánh / Đọa | `1.0x` năng lượng (`336px`) / `1.25x` vật lý (`480px`) |
| `336101`, `336501`, `336106`, `336109`, `336401` | Thánh Hóa / Đọa Lạc | Chuyển dạng, lướt `360px`, reset E, `+50%` tốc chạy |
| `336201`, `336211` | Thánh Quang Phổ Chiếu | Hồi `2.23x` HP bản thân & phóng `1.78x` năng lượng |
| `336601` | Linh Hồn Khiên Dẫn | Tụ lực `500ms`, quét nón `408px` kéo địch (`2.4375x`) |
| `336301`, `336302`, `336311`, `336314` | Thánh Khiết Chi Cảnh | Bất tử `1s`, sau `1s` hồi `2.96x`, giải CC, đẩy lùi `240px` |
| `336701`, `336702` | Linh Hồn Cấm Cố | Nổ `216px` (`5.6875x`) + choáng `2000ms` |
