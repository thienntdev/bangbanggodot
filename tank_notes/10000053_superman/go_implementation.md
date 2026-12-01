# Superman (`TankID = 10000053`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `SupermanBehavior`

- **File triển khai:** [superman.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/superman.go)
- **File test:** [superman_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/superman_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000053, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Bị động (`328101` / `328131`):** Gắn buff `328131` khi spawn trong `OnTick`.
- **Đánh thường (`slot 0`, `328100`):** Bắn `FireEvent` vật lý `1.0 * Attack`, tầm `336px`, tốc độ `560`.
- **Chiêu E (`slot 1`, `328201`):**
  - Cooldown `6000ms`, lướt tối đa `480px` (`MoveType: 3, Speed: 600`), gắn buff `328212`.
  - Quét `AreaHitEvent` hình chữ nhật (`Shape: "rect"`, `HalfWidth: 48`) dọc đường lướt gây `1.32 * Attack` sát thương vật lý, choáng `328222` (`500ms`), đẩy lùi `72px` (`PushTargets: true`).
  - Callback `OnAreaHit(hitCount)` gắn buff giảm sát thương `328231..328234` và đặt `DamageReducePct = 0.15 * min(4, hitCount)` trong `4000ms`.
- **Chiêu Space (`slot 2`, `328301`):**
  - Cooldown `20000ms`, kiểm tra mục tiêu gần nhất (`<= 240px`), tính điểm đáp `<= 528px`.
  - Gây `1.05 * Attack` sát thương vật lý ban đầu, đặt cảnh báo `328311` (`LifeMS: 1000`), gắn `328303` (`1100ms`).
  - Sau `+1000ms` (`OnTick`): nổ `AreaHitEvent` bán kính `120px` gây `2.62 * Attack` sát thương vật lý + choáng `328306` (`1000ms`).
- **Chiêu R:** Trả về rỗng (bản gốc Superman không có kỹ năng R).

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `328100` | Nhiệt Xạ Tuyến | Đánh thường vật lý (`1.0x`) |
| `328131` | Gang Thép Chi Khu | Buff nội tại khi spawn |
| `328201` | Xung Kích Phi Hành | Chiêu E lướt & gây sát thương dọc đường |
| `328212` | Buff lướt E | Buff đánh dấu trạng thái xung kích |
| `328222` | Choáng E | Choáng `500ms` khi trúng lướt |
| `328231..328234` | Giảm sát thương E | Giảm `15%..60%` sát thương nhận vào trong `4000ms` |
| `328301` | Lực Lượng Đầu Ném | Chiêu Space ném & nổ `120px` |
| `328303` | Đánh dấu nổ Space | Buff `1100ms` kích hoạt nổ đáp đất |
| `328304`, `328307` | Hiệu ứng đáp đất | Buff hiệu ứng khi đáp đất |
| `328306` | Choáng Space | Choáng `1000ms` khi nổ đáp đất |
| `328311` | Cảnh báo đáp đất | Vật thể cảnh báo `1000ms` |
