# Pea Shooter (`10000033`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/peashooter.go`](../../server_game/game/peashooter.go)
> **Unit Test:** [`server_game/game/peashooter_test.go`](../../server_game/game/peashooter_test.go)
> **Đăng ký:** `RegisterTankBehavior(10000033, ...)`

---

## 1. Kiến trúc Triển khai Go (`PeaShooterBehavior`)

- **Loại sát thương (`School`):** `"energy"` toàn bộ.
- **Tài nguyên (`MP`):** `200 MP`, hồi `+5 MP/s` trong `OnTick`, `+5 MP` khi trúng đạn, `+5 MP / 500ms` khi Quang Hợp, `+25 MP` khi E/R trúng đích; đạn Gatling (`307321`) tốn `10 MP / phát`.
- **Nội tại (`307101..307103`):**
  - **Quang Hợp (`307131..307133`):** Đứng yên `2500ms` -> hồi `2.5% MaxHP` & `+5 MP` mỗi `500ms`. Di chuyển hoặc dùng skill lập tức hủy Quang Hợp.
  - **Thị Huyết Chủng Tử (`307121`, `307122`):** `OnBulletHit` gắn stack tăng sát thương & hồi `+5 MP`.
- **E (`307201` -> `307211`):** Tích trữ `2` lần (nạp `8s`), đặt `SceneItem 307201 (1s)` -> `307211 (45s, 72px)` nổ `1.57x energy` + `50%` hút máu + `OnAreaHit` hồi `+25 MP` + `307231 (Trói 1.5s)` + `307232 (Câm lặng 2s)`.
- **Space (`307301` -> `307311`):** Bật Gatling (`DamageReducePct: 0.5`, `GATLING_BUFFS`, đổi Slot 0 -> `307321`, Slot 2 -> `307311`), bắn đạn `Piercing: true` tốn `10 MP/phát`, bấm lại hoặc hết MP sẽ tắt và `ClearDamageReduce: true`.
- **R (`307401`):** Sau `2000ms` nổ `144px` (`2.78x energy` + `50%` hút máu + `+25 MP`).

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`pea_actions.py`) | Go (`peashooter.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School & MP | `energy`, `200 MP`, Gatling tốn `10 MP/phát` | `School: "energy"`, `200 MP`, `307321` tốn `10 MP/phát` | Khớp |
| Nội tại Quang Hợp & Chủng Tử | Đứng yên `2.5s` vào Quang Hợp; trúng đạn `+5 MP` & `307121` | Đủ `OnTick` check đứng yên `2.5s`, hồi `2.5% HP + 5 MP`, `OnBulletHit` `+5 MP` & `307121` | Khớp |
| E (`307201` -> `307211`) | `2` charge, bẫy `1s` mọc -> `45s` (`72px`), `1.57x` + `50%` hút máu + `+25 MP` + `307231/307232` | Đủ `2` charge, `OnTick` check `72px`, `1.57x` + `0.5` hút máu + `OnAreaHit` `+25 MP` + `307231/307232` | Khớp |
| Space (`307301`/`307311`) | Gatling `307301..307306`, đổi Slot 0 -> `307321` (xuyên tường), bấm `307311` để tắt | Đủ `GATLING_BUFFS`, `DamageReducePct: 0.5`, `307321` `Piercing: true`, tắt `ClearDamageReduce` | Khớp |
| R (`307401`) | Gắn bom `2s` lên đồng minh/địch, nổ `144px` theo vị trí người mang bom (`2.78x`, `+25 MP`) | Sau `2s` nổ `144px` tại điểm chọn (`2.78x`, `0.5` hút máu, `+25 MP`) | **Xấp xỉ** (nổ tại điểm chọn thay vì di chuyển theo mục tiêu mang bom) |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank** | `l/t/wandousheshou03..05.webp`, `wandou_pf01..03.webp` | Ngoại hình gốc `10000033` (`nExternal=183`) & skin | **Đã dùng** | |
| **Bullet / Buff / Item FX** | `e/bullet/wandou`, `e/buff/buff_wandou01/02`, `e/item/si_wandou01`, `i/b/buff_wandousheshou2.webp`, `i/s/skill_wandoulianzhu.webp` | Đạn đậu, buff Quang Hợp/Gatling, bẫy E | **Đã dùng** | |
| **Shop / Bag Icons** | `l/it/wandousheshoucard.webp`, `wandousheshouegg.webp`, `wandou_pf02.webp`, `wandou_syk.webp`, `upitem_wandousheshou_A/S.webp` | Thẻ, Trứng, Skin, Nguyên liệu A/S | **Tài nguyên shop/bag** | |
| **Âm thanh (`a/s/f/`)** | `s/f/wandou2_1.mp3`, `wandou2_2.mp3`, `wandou_fly.mp3` | Âm thanh bắn đậu & Gatling | **Đã có sẵn trong `a/s/f/`** | Client tự phát theo skill |
