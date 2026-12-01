# Tiên Cá (`TankID = 10000065`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `MermaidBehavior`

- **File triển khai:** [mermaid.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/mermaid.go)
- **File test:** [mermaid_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/mermaid_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000065, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Bị động (`340101`):** Gắn `340101` khi spawn; các chiêu E, Space, R gắn `340102, 340103, 340104` (`5000ms`) lên mục tiêu trúng đòn.
- **Đánh thường (`slot 0`, `340100`):** Bắn `FireEvent` năng lượng `1.0 * EnergyAtk`, tầm `480px`.
- **Chiêu E (`slot 1`, `340201`):** Cooldown `8000ms`, đặt xoáy nước `340201` (`LifeMS: 800`), sau `+800ms` (`OnTick`) nổ `AreaHitEvent` `120px` gây `2.16 * EnergyAtk` năng lượng + hất tung `340212` (`1500ms`) + `340102..340104`.
- **Chiêu Space (`slot 2`, `340301`):** Cooldown `25000ms`, vận sức `500ms`, sau `+500ms` (`OnTick`) bắn sóng xuyên `340301` (`Piercing: true`, `4.44 * EnergyAtk`, `840px`); khi trúng (`OnBulletHit`) gắn `340302` (`1500ms`) + `340102..340104`.
- **Chiêu R (`slot 3/10`, `340401`):** Cooldown `6000ms`, bắn thủy cầu `340401` (`720px`); khi nổ (`OnBulletHit`) gây `AreaHitEvent` `120px` (`2.05 * EnergyAtk`) + `340102..340104`, nếu trúng địch (`OnAreaHit`) tạo khiên `1.5 * EnergyAtk` (`340403`) và giảm `3000ms` hồi chiêu R.

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `340100` | Lãng Đào | Đánh thường năng lượng (`1.0x`) |
| `340101..340104` | Hải Dương Ý Chí | Bị động khi spawn & ấn giảm tốc/giảm công `5000ms` |
| `340201`, `340202`, `340212` | Toàn Qua Kích Lưu | Xoáy nước `800ms`, nổ `120px` (`2.16x`) + hất tung `1.5s` |
| `340301`, `340302` | Hồng Đào Cự Lãng | Sóng xuyên `840px` (`4.44x`) + hất tung `1.5s` |
| `340401`, `340403` | Dương Lưu Bạo Liệt | Nổ `120px` (`2.05x`), tạo khiên `1.5 * EnergyAtk` & giảm `3s` CD |
