# Ichigo (`TankID = 10000064`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `IchigoBehavior`

- **File triển khai:** [ichigo.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/ichigo.go)
- **File test:** [ichigo_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/ichigo_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000064, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Đánh thường (`slot 0`):**
  - Cường hóa Kiếm Áp (`339121` khi `empoweredUntilMS > now`): quét vùng chữ nhật `408x72px` (`1.0x` vật lý), hồi máu `1.0 * Attack` + `15` MP nếu trúng.
  - Dạng Bankai (`339106` khi `bankaiUntilMS > now`): bắn đạn `1.0x` vật lý, nổ lan `96px` khi trúng (`OnBulletHit`).
  - Dạng thường (`339100`): bắn `1.0x` vật lý, tầm `408px`.
- **Chiêu E (`slot 1`, `339201`):** Tích tối đa `3` lần (`6000ms`/lần, giãn cách `1500ms`), vận sức `50ms`, sau `50ms` (`OnTick`) dịch chuyển `<= 432px` gây `1.25x` vật lý, giảm `25%` sát thương nhận (`339204`, `2000ms`), mở khóa Kiếm Áp `339111`.
- **Chiêu Space (`slot 2`, `339301` -> `339306`):**
  - Vạn Giải (`339301`, `25000ms` CD): giải CC (`CleanseCC: true`), hồi `75` MP, reset R, bật Bankai `10000ms` (`339301..339309`), đổi R sang `339305` & Space sang `339306`.
  - Hắc Lưu Đột Thứ (`339306`): ẩn thân & bất tử `1500ms` (`ImmuneMS: 1500`), chém `4` nhát mỗi `375ms` (`1.5x` vật lý, `ForceCrit: true`).
- **Chiêu R (`slot 3/10`, `339401` / `339305`):** Bắn sóng kiếm xuyên mục tiêu `1.65x` vật lý (`Piercing: true`), làm chậm `339402` hoặc hất tung `339315`, mở khóa Kiếm Áp `339111`.

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `339100`, `339106`, `339121` | Trảm Nguyệt / Thiên Tỏa / Kiếm Áp | Đánh thường thường / Bankai (`96px` splash) / Kiếm Áp (`408x72`) |
| `339101`, `339102`, `339111` | Trảm Phách Đao | Bị động khi spawn & buff cường hóa Kiếm Áp (`3000ms`) |
| `339201`, `339204..339206`, `339210` | Quỷ Ảnh Bộ | Dịch chuyển `1.25x`, giảm `25%` sát thương, tích 3 lần |
| `339301..339309`, `339336`, `339346` | Vạn Giải & Hắc Lưu Đột Thứ | Hóa Bankai `10s`, tái kích hoạt chém 4 nhát `1.5x` crit |
| `339401`, `339305`, `339402`, `339315` | Nguyệt Nha Thiên Xung / Tàn Nhẫn | Sóng xuyên `1.65x`, làm chậm `50%` hoặc hất tung `1.5s` |
