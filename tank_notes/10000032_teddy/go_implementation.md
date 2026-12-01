# Teddy Bear (`10000032`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/teddy.go`](../../server_game/game/teddy.go)
> **Unit Test:** [`server_game/game/teddy_test.go`](../../server_game/game/teddy_test.go)
> **Đăng ký:** `RegisterTankBehavior(10000032, ...)`

---

## 1. Kiến trúc Triển khai Go (`TeddyBehavior`)

- **Loại sát thương (`School`):** `"energy"` toàn bộ.
- **Tài nguyên (`MP`):** **Không dùng Mana** (`BypassMPCost: true` trên toàn bộ skill; không có chiêu R).
- **Nội tại (`306101`) & Đánh thường (`306100`):** `OnBulletHit` gắn `306101 (-20% Giáp VL)`, `306102 (-20% Kháng NL)`, `306103 (-20% Tốc chạy)` trong `4s`.
- **E (`306201`):** `CleanseCC: true` + `HealSelfMaxPct: 0.20` (`20% MaxHP`), CD `8s`.
- **Space (`306301`):** Phóng đạn xuyên tường/địch tới điểm chọn (`528px`) trong `1000ms`, nổ vòng ngoài `216px` (`3.79x energy`) và vòng trong `144px` (`306311`, `306321`, `306331`, `306341` trong `3s`).

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`teddy_actions.py`) | Go (`teddy.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School & MP | `energy`, không dùng MP (`0 MP`), không có R | `School: "energy"`, `BypassMPCost: true`, không có R | Khớp |
| Đánh thường (`306100`) & Nội tại | `408px`, `1.0x energy`, trúng gắn `306101..306103` (4s) | `408px`, `1.0x energy`, `OnBulletHit` gắn `306101..306103` (4s) | Khớp |
| E (`306201`) | Dùng trong stun (`iUseInStun=1`), giải debuff, hồi `20% MaxHP` cho bản thân + 2 đồng minh gần nhất | `CleanseCC: true`, `HealSelfMaxPct: 0.20`, CD `8s` | **Xấp xỉ** (chưa hồi `20% MaxHP` cho 2 đồng minh gần nhất và cần mở `iUseInStun` ở `CanCastSlot`) |
| Space (`306301`) | Bay `1000ms` tới `dest` (`528px`), nổ `216px` (`3.79x`) + vòng trong `144px` gắn `306311/321/331/341` (3s) | Bay `1000ms` (`Piercing: true`), nổ `216px` (`3.79x`) + vòng trong `144px` gắn `306311/321/331/341` (3s) | Khớp |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank** | `l/t/taidixiong01.webp`, `03.webp`, `04.webp`, `taidixiong_pf01.webp`, `e/name/teddy_t` | Ngoại hình gốc `10000032` (`nExternal=163`) & skin | **Đã dùng** | |
| **UI Buff Icons** | `i/b/buff_taidixiong1.webp`, `buff_taidixiong3.webp` | Icon HUD buff E/Space | **Đã dùng** | |
| **Shop / Bag Icons** | `l/it/ds_taidixiong.webp`, `taidixiongcard.webp`, `taidixiongegg.webp`, `upitem_taidixiong_S.webp` | Mảnh, Thẻ, Trứng, Nguyên liệu S | **Tài nguyên shop/bag** | |
| **Âm thanh (`a/s/f/`)** | `s/f/taidixiong_chixiangjiao.mp3`, `taidixiong_wanju.mp3` | Âm thanh E (ăn chuối) & Space (đồ chơi) | **Đã có sẵn trong `a/s/f/`** | Client tự phát theo skill |
