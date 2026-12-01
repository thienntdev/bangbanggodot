# Dark Knight (`10000030`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/darkknight.go`](../../server_game/game/darkknight.go)
> **Unit Test:** [`server_game/game/darkknight_test.go`](../../server_game/game/darkknight_test.go)
> **Đăng ký:** `RegisterTankBehavior(10000030, ...)`

---

## 1. Kiến trúc Triển khai Go (`DarkKnightBehavior`)

- **Loại sát thương (`School`):** `"physical"` toàn bộ.
- **Tài nguyên (`MP`):** **Không dùng Mana** (`BypassMPCost: true` trên toàn bộ chiêu).
- **Nội tại (`305100..305102`, `305112`):** `OnBulletHit` của `305100` & `305411` tích tối đa `3` tầng độc (`305100 -> 305101 -> 305102`, `3s`) và gắn `305112 (Giảm 30% hồi máu 3s)`.
- **E (`305201`):** Tàng hình `5000ms` (`305201..305205`), phá tàng hình khi tấn công/nhận dmg hoặc hết `5s` (`breakStealthLocked`), lúc đó mới vào CD `8000ms`.
- **Space (`305301`):** Quét nón `90°` tầm `240px` gắn `305301 (Độc 0.9x/s 5s)`, `305313 (Chậm 50% 5s)`, `305314 (Giảm 50% hồi máu 5s)`, `305100`, `305112`; nhảy lùi `192px` tốc `960` (`ClearTankLanding`).
- **R (`305401` -> `305411`):** Kênh `1000ms` (`305401..305404`), bắn `5` phi tiêu `305411` (`Piercing: true` xuyên tường & địch) tại `50..850ms`.

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`darkknight_actions.py`) | Go (`darkknight.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School & MP | `physical`, không dùng MP (`0 MP`) | `School: "physical"`, `BypassMPCost: true` | Khớp |
| Đánh thường (`305100`) & Độc (`305100..305102`) | Tầm `580px`, tốc `1050`, `1.5x physical`, tích `1..3` tầng độc (`1%/2%/3% MaxHP/s`) + `305112` | Đủ `580px`, `1050`, `1.5x`, `OnBulletHit` tích `305100..305102` + `305112` | Khớp |
| E (`305201` — Tàng hình) | Tàng hình `5s`, mất khi tấn công/mất máu rồi mới CD `8s`, cảnh báo `305221` mỗi `1s` | Đủ tàng hình `5s`, phá tàng hình vào CD `8s` | Khớp |
| Space (`305301`) | Nón `90°` `240px` (`305301` `0.9x/s`, `305313`, `305314`, độc) + nhảy lùi `192px` | Đủ nón `90°` `240px` gắn `305301, 305313, 305314, 305100, 305112` + nhảy lùi `192px` | Khớp |
| R (`305401` -> `305411`) | Kênh `1s` bắn `5` phi tiêu xuyên tường/địch (`1.0x`, giảm `50%` mỗi địch sau) | Kênh `1s` bắn `5` phi tiêu `Piercing: true` (`1.0x`) | **Xấp xỉ** (`Piercing` giữ `1.0x` thay vì giảm `50%` mỗi địch sau) |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank** | `l/t/bianfuxia03..05.webp` | Ngoại hình gốc `10000030` (`nExternal=153`) | **Đã dùng** | Tank gốc |
| **Model Tank (Skin)** | `l/t/bianfuxia_pf01..03.webp`, `bianfuxia_pf11.webp`, `e/face/bianfuxia_pf11` | Ngoại hình & avatar skin | **Chỉ ngoại hình** | |
| **Bullet & Death FX** | `e/bullet/bianfu`, `bianfu02`, `bianfu12@8`, `e/death/bianfu_death` | Phi tiêu `305100`/`305411` & hiệu ứng chết | **Đã dùng** | |
| **UI Buff Icons** | `i/b/buff_heianqishi1_1..3`, `1_11..13`, `2`, `21`, `3`, `31` | Icon HUD độc 3 tầng & skill | **Đã dùng** | |
| **Shop / Bag Icons** | `l/it/ds_heianqishi.webp`, `gift_heianqishi.webp`, `heianqishicard.webp`, `heianqishieegg.webp`, `upitem_bianfuxiao_S.webp` | Mảnh, Quà, Thẻ, Trứng, Nguyên liệu S | **Tài nguyên shop/bag** | |
| **Âm thanh (`a/s/f/`)** | `s/f/bianfuxia_feibiao.mp3`, `bianfuxia_siwang.mp3`, `nightwing_r_darkknight.mp3` | Âm thanh phi tiêu, chết & chiêu | **Đã có sẵn trong `a/s/f/`** | Client tự phát theo tank/skill |
