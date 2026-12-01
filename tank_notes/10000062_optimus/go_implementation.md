# Optimus Prime (`TankID = 10000062`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `OptimusBehavior`

- **File triển khai:** [optimus.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/optimus.go)
- **File test:** [optimus_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/optimus_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000062, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Bị động (`8190101..8190107`) & Nộ (`0..200`):**
  - Gắn `8190101..8190107` khi spawn, cộng `5` MP khi trúng đòn thường hoặc chịu sát thương, `+25` MP khi trúng chiêu.
- **Đánh thường (`slot 0`):**
  - Dạng thường (`819010`): bắn `FireEvent` vật lý `1.0 * Attack`, tầm `336px`.
  - Dạng cận chiến (`819012` <-> `819013`): quét hình nón `216px` góc `180°` gây `1.0 * Attack` sát thương (`8190116`), cộng `5` MP.
- **Chiêu E (`slot 1`, `819021`):**
  - Cooldown `6000ms`, quét hình chữ nhật `480x72px` gây `1.46 * Attack` vật lý + làm chậm `8190214`.
  - Nếu có Kiếm Phán Xét (`swords`) đang hoạt động, lướt tới kiếm (`MoveType: 3, Speed: 960`) và quét va chạm `1.96 * Attack` + hất tung `8190222`.
- **Chiêu Space (`slot 2`, `819031`):**
  - Yêu cầu `mp >= 100`, tiêu `100` MP, bật dạng cận chiến `8000ms` (`8190311, 8190312, 8190315, 8190316`), nổ `216px` (`3.37 * Attack`) + `8190313, 8190317`. Hết `8000ms` (`OnTick`) đặt cooldown `25000ms` và trả slot 0 về `819010`.
- **Chiêu R (`slot 3/10`, `819041`):**
  - Cooldown `8000ms`, đặt kiếm `8190411` (`500ms`), sau `500ms` (`OnTick`) chuyển `8190412` (`2000ms`), nổ `192px` (`1.88 * Attack`) + giảm sát thương `8190421` & làm chậm `8190423`.

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `819010`, `819012`, `819013` | Hỏa Tiễn Pháo / Cận chiến | Đánh thường xa (`1.0x`) / chém nón `180°` (`1.0x`) |
| `8190101..8190107`, `8190113` | Hạch Tâm Bạo Liệt | Bộ buff bị động khi spawn & đánh dấu |
| `819021`, `8190214`, `8190215`, `8190221`, `8190222` | Bảo Vệ Tự Do | Quét `480x72` (`1.46x`), lướt tới kiếm (`1.96x`) |
| `819031`, `8190311..8190321` | Phán Xét Kỵ Sĩ | Nổ `216px` (`3.37x`), hóa cận chiến `8000ms`, CD `25s` |
| `819041`, `8190411`, `8190412`, `8190421..8190423` | Kiếm Phán Xét | Ném kiếm nổ `192px` (`1.88x`), vùng giảm sát thương & làm chậm |
