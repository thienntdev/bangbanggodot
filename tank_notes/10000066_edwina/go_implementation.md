# Edwina Knight (`TankID = 10000066`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `EdwinaBehavior`

- **File triển khai:** [edwina.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/edwina.go)
- **File test:** [edwina_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/edwina_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000066, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Bị động (`341101..341104`):** Gắn khi spawn, hồi `5` MP khi trúng đòn thường (`OnBulletHit`), hồi `3%` MaxHP + `5` MP mỗi giây khi thoát giao tranh (`5000ms` trong `OnTick`).
- **Đánh thường (`slot 0`, `341100`):** Bắn `FireEvent` năng lượng `1.0 * EnergyAtk`, tầm `336px`.
- **Chiêu E (`slot 1`, `341201` -> `341221`):**
  - Bật/tắt kênh di động (`341201..341204`, `SlotSwaps` sang `341221`).
  - Trong `OnTick`, mỗi `500ms` tiêu `10` MP; mỗi `1000ms` gây `AreaHitEvent` `144px` (`1.52x` năng lượng, `Lifesteal: 0.30`) + làm chậm `341212`.
- **Chiêu Space (`slot 2`, `341301`):**
  - Tụ lực `500ms` bất tử (`ImmuneMS: 500`, `341321`), sau `500ms` chém `600x150px` (`2.23x` năng lượng) + đặt vùng kiếm `341302` (`6000ms`, `12` nhịp gây `0.82x` + làm chậm `75%` `341312` + giảm `30%` sát thương nhận `341313` + hồi `3%` HP & `15` MP mỗi giây).
- **Chiêu R (`slot 3/10`, `341401`):**
  - Lướt `336px` (`MoveType: 3, Speed: 600`), gắn `341401..341404` (`2500ms`), hồi `3%` MaxHP + `10` MP mỗi `500ms` trong `2500ms`.

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `341100` | Thánh Kiếm Đột Kích | Đánh thường năng lượng (`1.0x`) |
| `341101..341112` | Dao Viễn Đích Lý Tưởng Hương | Bộ buff bị động & hồi máu ngoài giao tranh |
| `341201..341221` | Phong Thần Kết Giới | Kênh di động `144px` (`1.52x`, `30%` hút máu, làm chậm `341212`) |
| `341301..341321` | Thệ Ước Thắng Lợi Chi Kiếm | Tụ lực bất tử `500ms`, chém `2.23x`, vùng kiếm `6s` (`0.82x`/0.5s) |
| `341401..341404` | Kiếm Thuẫn Thủ Hộ | Lướt `336px`, chặn đạn & hồi `3%` HP + `10` MP/0.5s |
