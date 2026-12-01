# Dracula (`TankID = 10000057`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `DraculaBehavior`

- **File triển khai:** [dracula.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/dracula.go)
- **File test:** [dracula_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/dracula_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000057, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Bị động (`332101..332103`) & Hút máu:**
  - Gắn `332101, 332102, 332103` khi spawn.
  - Khi đạn thường (`332100`) hoặc dơi (`332211`) trúng đích (`OnBulletHit`), gắn DOT `332111` (`3000ms`) lên mục tiêu và hồi máu `332112` (`3000ms`, `HealSelfMaxPct: 0.01`) lên Dracula.
- **Đánh thường (`slot 0`, `332100`):** Bắn `FireEvent` vật lý `1.0 * Attack`, tầm `408px`.
- **Chiêu E (`slot 1`, `332201` -> `332221`):**
  - Nổ ban đầu `120px` (`0.68x` vật lý), gắn `332202..332210` (`3000ms`), đổi slot 1 sang `332221`.
  - Trong `OnTick`, mỗi `500ms` (6 đợt) bắn `332211` (`0.66x` vật lý, hút máu `0.25`).
  - Kết thúc sau 6 đợt hoặc tái kích hoạt `332221` sau `500ms`: gỡ `332202..332210`, gắn `332221` (`500ms`), trả slot 1 về `332201`, đặt cooldown `8000ms`, nổ `120px` (`0.95x` vật lý).
- **Chiêu Space (`slot 2`, `332301`):**
  - Khóa `332311` (bản thân) & `332313` (mục tiêu) trong `1500ms`, sau `1500ms` (`OnTick`) gây `3.58x` vật lý (hút máu `0.25`) + gắn `332111, 332112`.
- **Chiêu R (`slot 3/10`, `332401`):**
  - Gắn `332401` (mục tiêu) & `332402` (bản thân) trong `5000ms`.
  - Mỗi `1000ms` (5 nhịp) gây `1.0x` vật lý + cướp `10%` công/giáp (`332413..332416`), kết thúc đặt cooldown `6000ms`.

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `332100` | Siêu Âm Ba | Đánh thường vật lý (`1.0x`) |
| `332101..332103` | Huyết Sắc Khế Ước | Bộ buff bị động khi spawn |
| `332111`, `332112` | Rút máu / Hồi máu | DOT mục tiêu & hồi `1%` MaxHP cho Dracula |
| `332201`, `332202..332210`, `332211`, `332221` | Hắc Dực Biên Bức | Hóa dơi `3000ms`, bắn `6` đợt `0.66x`, nổ đầu `0.68x` & cuối `0.95x` |
| `332301`, `332311`, `332313` | Tiên Huyết Nghi Thức | Khóa `1500ms` & gây `3.58x` vật lý |
| `332401`, `332402`, `332413..332416` | Huyết Sắc Khế Ước (R) | Liên kết `5000ms`, hút `10%` công/giáp & `1.0x`/s |
