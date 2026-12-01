# Spider Man (`10000008`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/spiderman.go`](../../server_game/game/spiderman.go)
> **Unit Test:** [`server_game/game/spiderman_test.go`](../../server_game/game/spiderman_test.go)
> **Bot AI Kit:** [`server_game/game/bot_tank_kits.go`](../../server_game/game/bot_tank_kits.go) (`case 10000008`)
> **Đăng ký:** `RegisterTankBehavior(10000008, ...)`

---

## 1. Kiến trúc Triển khai Go (`SpiderManBehavior`)

- **Loại sát thương (`School`):** `"energy"` toàn bộ.
- **Tài nguyên (`MP`):** `100 MP`, hồi `+5 MP / 1000ms` trong `OnTick`, E tốn `25 MP` (trúng địch hồi `+25 MP`), đứng trong Space hồi `+20 MP / 1000ms`.
- **Nội tại (`303101`/`303102`) & Đòn cường hóa (`303131`):**
  - R (`303401`) gắn `303112 (Khóa đánh thường 250ms)` + `303113 (Đổi Slot 0 sang 303131 trong 3s)`.
  - Bắn `303131` (`1.5x energy`, gồng `100ms`), `OnBulletHit` cấp `ImmuneMS: 500` (`303136`), kéo bản thân về trung điểm + cộng stack `303121, 303122`.
- **E (`303201`):** Lướt `360px` tốc `720` (`ClipTankMotion`), quét `rect` `HalfWidth: 72` (`2.46x energy`, `303213, 303214, 303215`). `OnAreaHit`: hồi `+25 MP`, hồi `0.75*EgAtk`, và nếu đường lướt đi qua mạng nhện R (`<= 144px`) -> xóa mạng nhện & reset CD E.
- **Space (`303301`):** Đặt `303311` (`500ms`) -> mở `303301` (`6000ms`, `300px`), mỗi `1000ms` nổ `0.6x energy` (`303303, 303305`) + nếu ở trong vùng thì hồi `+20 MP` & giảm CD E/R.
- **R (`303401`):** Tối đa `3` lần tích trữ (nạp `6s/lần`), bắn `1.05x energy`, tạo `SceneItem 303402` (`8000ms`, `72px`) gây độc `0.5x/s` (`303403, 303404, 303405`).

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`spider_actions.py`) | Go (`spiderman.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School & MP | `energy`, `100 MP`, E tốn `25 MP` | `School: "energy"`, E tốn `25 MP`, hồi `+5 MP/s` | Khớp |
| Đánh thường & `303131` | `303100` `1.0x`; `303131` `1.5x` kéo cả 2 bên gặp nhau + `303136 (Bất tử 500ms)` | Đủ `303100`, `303131` `1.5x`, `ImmuneMS: 500`, kéo bản thân về trung điểm | **Xấp xỉ** (chưa kéo ngược mục tiêu trong `OnBulletHit` vì `MoveEvent` cho target chưa hỗ trợ trực tiếp từ `OnBulletHit`) |
| E (`303201`) | Lướt `360px`, `2.46x`, `+25 MP`, hồi `0.75*EgAtk`, qua mạng nhện R reset CD E | Đủ `ClipTankMotion`, `2.46x`, `OnAreaHit` hồi `+25 MP` & HP, reset CD E khi qua mạng nhện | Khớp |
| Space (`303301`) | Vùng `300px` `6s`, `0.6x/s`, `+20 MP/s`, giảm CD x3 liên tục mỗi `20ms` | Vùng `300px` `6s`, `0.6x/s`, `+20 MP/s`, giảm `30%` CD còn lại mỗi `1s` | **Xấp xỉ** (giảm theo tỷ lệ `CooldownPcts: 0.7` mỗi `1s` thay vì trừ ms liên tục mỗi `20ms`) |
| R (`303401`) | `3` charge nạp `6s`, `1.05x`, mạng nhện `303402` `8s` `72px` gây độc `0.5x/s` | Đủ `3` charge nạp `6s`, `1.05x`, `SceneItem 303402` `8s` `72px` tick `0.5x/s` | Khớp |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank** | `l/t/zhizhuxia03..05.webp`, `zhizhuxia_pf01..02.webp` | Ngoại hình gốc `10000008` (`nExternal=143`) & skin | **Đã dùng** | |
| **Bullet FX** | `e/bullet/spidernet`, `spidernet_1`, `fulanzhizhua` | Đạn tơ nhện `303100`/`303131`/`303401` | **Đã dùng** | |
| **Blow / Use / Buff / Death** | `e/blow/spidernet_blow`, `spidernet_changeplace`, `blow_fulanzhizhua`, `e/buff/spider_netting`, `e/use/blow_zhizhu`, `fxstart_zhizhu01..04`, `fxstart_zhizhuxuli`, `e/death/spider_death`, `zhizhu01_death` | Hiệu ứng tung chiêu, nổ, trói tơ & chết | **Đã dùng** | |
| **Shop / Bag Icons** | `l/it/upitem_zhizhuxia_S.webp` | Nguyên liệu lên bậc S | **Tài nguyên shop/bag** | |
| **Âm thanh (`a/s/f/`)** | `s/f/zhizhudan_fly.mp3` | Âm thanh bắn đạn tơ nhện | **Đã có sẵn trong `a/s/f/`** | Client tự phát theo skill |
