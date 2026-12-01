# Chopper (`10000029`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/chopper.go`](../../server_game/game/chopper.go)
> **Unit Test:** [`server_game/game/chopper_test.go`](../../server_game/game/chopper_test.go)
> **Đăng ký:** `RegisterTankBehavior(10000029, ...)`

---

## 1. Kiến trúc Triển khai Go (`ChopperBehavior`)

- **Loại sát thương (`School`):** `"energy"` toàn bộ.
- **Tài nguyên (`MP`):** **Không dùng Mana** (`BypassMPCost: true` trên toàn bộ skill).
- **Nội tại (`304111` — Khiên 25% MaxHP):** Theo dõi `shieldHP` qua `OnTakeDamage`, khi vỡ khiên gắn `304121 (Chờ hồi khiên 15s)` và hồi lại sau `15000ms` trong `OnTick`.
- **E (`304201`):** CD `6s`, hồi `HealSelfMaxPct: 0.24` (`~2.6 * EnergyAtk`) + gắn `304202 (+50% tốc chạy giảm dần 3s)`.
- **Space (`304301`):** Aura `6000ms` với `DamageReducePct: 0.5`, gắn `304301..304304`; mỗi `500ms` (`12` nhịp) hồi `HealSelfMaxPct: 0.064` + `304312 (-25% dmg 1s)`. Kết thúc đặt CD `25s`.
- **R (`304401`):** `2` lần tích trữ (nạp `8s`/lần, CD `4s`), sóng `rect` (`HalfWidth: 98`, `ClipTankMotion` dừng ở tường) `2.26x energy` + `304401 (Chậm 40% 2s)` + đẩy `240px` tốc `480`.

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`chopper_actions.py`) | Go (`chopper.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School & MP | `energy`, không dùng MP (`0 MP`) | `School: "energy"`, `BypassMPCost: true` | Khớp |
| Nội tại (`304111`) | Khiên `25% MaxHP`, vỡ chờ `15s` (`304121`) hồi lại | Theo dõi `shieldHP` ở `OnTakeDamage`, hồi sau `15s` trong `OnTick` | **Xấp xỉ** (chưa có hook `OnShieldBreak` riêng từ `BattleState`) |
| Đánh thường (`304100`) | Tầm `480px`, `1.0x energy` | `480px`, tốc `850`, `1.0x energy` | Khớp |
| E (`304201`) | Hồi `2.6*EgAtk` + `304202` cho đồng minh/bản thân trong `480px` | Hồi bản thân `24% MaxHP` + `304202` | **Xấp xỉ** (chưa hỗ trợ heal trực tiếp đồng minh khác ngoài bản thân) |
| Space (`304301`) | Aura `6s` (-50% dmg, +50% spd), `12` nhịp hồi `0.7*EgAtk` + `304312` cho đồng minh trong `300px` | Aura `6s` (`DamageReducePct: 0.5`), `12` nhịp hồi bản thân + `304312`, kết thúc CD `25s` | **Xấp xỉ** (chưa heal cho đồng minh lân cận trong `300px`) |
| R (`304401`) | `2` charge nạp `8s`, sóng xuyên địch (dừng tường) `600px`, `2.26x energy`, `304401 (Chậm 40%)`, đẩy `240px` | Đủ `2` charge nạp `8s`, `rect` (`HalfWidth: 98`, dừng tường) `2.26x energy`, `304401`, đẩy `240px` | Khớp |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank** | `l/t/qiaoba03_vn.webp`, `qiaoba04_vn.webp`, `qiaoba05_vn.webp` | Ngoại hình gốc `10000029` (`nExternal=133`) | **Đã dùng** | Bản VN |
| **Model Tank (Skin)** | `l/t/qiaoba_pf01..pf05.webp`, `e/face/qiaoba_pf04`, `qiaoba_pf05` | Ngoại hình & mặt các skin Chopper | **Chỉ ngoại hình** | |
| **UI Buff Icons** | `i/b/buff_qiaoba1.webp`, `buff_qiaoba3.webp` | Icon HUD buff nội tại & aura | **Đã dùng** | |
| **Shop / Bag Icons** | `l/it/qiaobaegg.webp`, `qiaoba_pf03.webp`, `qiaoba_pf_lock10.webp`, `upitem_qiaoba_S.webp` | Trứng, Skin, Nguyên liệu S | **Tài nguyên shop/bag** | |
| **Âm thanh (`a/s/`)** | *(0 file mang tên `chopper` / `qiaoba`)* | Âm thanh riêng của Chopper | **Không có file riêng** | Dùng âm thanh chung mặc định |
