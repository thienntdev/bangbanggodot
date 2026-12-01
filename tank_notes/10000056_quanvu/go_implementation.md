# Quan Vũ (`TankID = 10000056`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `QuanVuBehavior`

- **File triển khai:** [quanvu.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/quanvu.go)
- **File test:** [quanvu_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/quanvu_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000056, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Đánh thường (`slot 0`, `331100`):** Bắn `FireEvent` vật lý `1.0 * Attack`, tầm `336px`.
- **Chiêu E (`slot 1`, `331201` -> `331211`):**
  - **Pha 1 (`331201`):** Lướt `<= 480px` (`MoveType: 3, Speed: 960`), quét `AreaHitEvent` hình chữ nhật `2.0 * Attack` + trói `331204` (`1000ms`), gắn `331202, 331206`, đổi slot 1 sang `331211` trong `3000ms`.
  - **Pha 2 (`331211`):** Dịch chuyển tới mục tiêu (`<= 216px`), gây `AreaHitEvent` `2.0 * Attack` + choáng `331211` (`1000ms`) + chảy máu `331212` (`900ms`), trả slot 1 về `331201` và đặt cooldown `8000ms`.
- **Chiêu Space (`slot 2`, `331301`):**
  - Cooldown `25000ms`, gắn `331304` (`2000ms` tăng `60%` tốc chạy), đánh `AreaHitEvent` bán kính `168px` gây `3.6 * Attack` vật lý + đẩy lùi `72px`.
  - Khi hạ gục mục tiêu bằng Space (`OnKill` trong cửa sổ thực thi Space): kích hoạt `331101` — hồi `25%` máu đã mất (`HealSelfMissingPct: 0.25`), reset cooldown E, nạp đủ `3` lần R và đặt cooldown Space còn `1500ms`.
- **Chiêu R (`slot 3/10`, `331221`):**
  - Tích tối đa `3` lần (`rCount = 3`), nạp mỗi lần `6000ms`, giãn cách `1500ms`.
  - Quét `AreaHitEvent` `240px` gây `1.5 * Attack` vật lý + làm chậm `50%` (`331222`, `1500ms`), khi trúng địch gắn `331224` (`DamageReducePct: 0.50`, `1500ms`).

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `331100` | Thanh Long Đao Khí | Đánh thường vật lý (`1.0x`) |
| `331101` | Thanh Long Chi Hồn | Hiệu ứng hồi E/R & `25%` máu đã mất khi Space trảm sát |
| `331201`, `331202`, `331204`, `331206` | Phá Không Trảm (E1) | Lướt `2.0x`, trói `1s`, bá thể `2s` |
| `331211`, `331212` | Ngự Khí Trảm (E2) | Dịch chuyển, choáng `1s`, chảy máu `900ms` |
| `331221`, `331222`, `331224` | Thanh Long Tảo Diệp Trảm (R) | Chém `240px` (`1.5x`), làm chậm `50%`, giảm `50%` sát thương nhận |
| `331301`, `331304` | Thanh Long Yển Nguyệt Trảm (Space) | Chém `3.6x`, đẩy lùi `72px`, tăng `60%` tốc chạy `2s` |
