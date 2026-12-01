# Minion (`TankID = 10000060`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `MinionBehavior`

- **File triển khai:** [minion.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/minion.go)
- **File test:** [minion_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/minion_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000060, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Đánh thường (`slot 0`, `335100`):** Bắn `FireEvent` vật lý `1.0 * Attack`, tầm `480px`.
- **Chiêu E (`slot 1`, `335201` -> `20006`, `335211`):**
  - Quản lý `eCount` (tối đa `2` lần), nạp mỗi lần `6000ms`, giãn cách `1000ms`.
  - Đặt pháo đài `20006` (`LifeMS: 20000`, `DestroyOnExpire: true`), bắn `335211` (`0.5x` vật lý) mỗi `1000ms` trong `OnTick` và thả linh kiện `335101` (`LifeMS: 5000`) khi kết thúc.
- **Chiêu Space (`slot 2`, `335301` -> `20007`):**
  - Cooldown `25000ms`, đặt chuẩn bị `335301, 335304` (`LifeMS: 1000`).
  - Sau `+1000ms` (`OnTick`): nổ `AreaHitEvent` `240px` gây `3.98 * Attack` vật lý, đặt thiết bị `20007` (`LifeMS: 3000`), giảm `25%` sát thương nhận (`335315`, `DamageReducePct: 0.25`, `DamageReduceMS: 3000`), gắn `335311..335314` và thả `335101` khi hết `3000ms`.
- **Chiêu R (`slot 3/10`, `335401`):**
  - Cooldown `8000ms`, vận sức `600ms` (`readyActive`), sau `600ms` (`OnTick`) quét `AreaHitEvent` hình chữ nhật `600x96px` (`1.99x` vật lý) + đóng băng `335402` (`1250ms`).

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `335100` | Banana | Đánh thường vật lý (`1.0x`) |
| `335101` | Linh kiện (Dong~Wastel!) | Vật thể rơi ra khi pháo đài/thiết bị kết thúc (`5000ms`) |
| `335201`, `335211`, `20006` | Gelu Paor! | Pháo đài hỏa tiễn (`20s`) bắn `0.5x`/s, tích 2 lần |
| `335301`, `335304`, `20007`, `335311..335315` | BEE DO BEE DO! | Nổ `240px` (`3.98x`) + thiết bị giảm tốc `75%` & giảm `25%` sát thương |
| `335401`, `335402` | Súng Đóng Băng | Tia `600x96px` (`1.99x`) + đóng băng `1250ms` |
