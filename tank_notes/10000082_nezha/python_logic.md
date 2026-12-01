# Đặc tả Logic Python: Na Tra (`10000082`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000082`
- **Tên:** Na Tra (`哪吒` / `nezha`)
- **Python class:** `NezhaActions` ([nezha_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/nezha_actions.py))
- **Vai trò:** Chiến binh / Bùng nổ / Biến hình (`战士 爆发 变身`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho toàn bộ kỹ năng (`356100`/`356601`, `356201`/`356221`, `356301`, `356401`/`356411`).
- **Hệ tài nguyên / Mana:** **Không tiêu hao Mana khi tung chiêu** (`MpCost = 0`; `MP = 100` là thông số nền).

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1)

| Thuộc tính | Giá trị Lv1 |
|---|---|
| HP | `3050` |
| Công Vật lý (`iAttack`) | `243` |
| Xuyên Vật lý (`iCentesis`) | `32` |
| Giáp Vật lý (`iArmor`) | `216` |
| Công Năng lượng (`iEgAtk`) | `107` |
| Xuyên Năng lượng (`iEgCtsis`) | `18` |
| Giáp Năng lượng (`iEgArmor`) | `189` |
| Tốc bắn (`iFireInterv`) | `850 ms` |
| Tốc chạy (`iSpeed`) | `175` |
| Tầm bắn (`nFireRange`) | `480 px` |

### Bảng kỹ năng & Skin

| Slot | Skill ID (Thường / Biến hình) | Tên / Ghi chú |
|---|---|---|
| `0` (Đánh thường) | `356100` / `356601 (Xích Diễm Thương)` | 1 tia thường; 9 tia chí mạng khi biến hình |
| `1` (E) | `356201` / `356221 (Càn Khôn Khuyên)` → `356211 (Phong Hỏa Luân)` | Ném vòng đi & về; tái kích hoạt lướt 240px |
| `2` (Space) | `356301 (Ba Đầu Sáu Tay)` | Nhảy biến mất 1s -> đáp nổ 216px, biến hình 12s |
| `3` (Passive) | `356101 (Hồng Liên Hóa Thân)` | Chịu sát thương tăng tốc & dmg (max 5 tầng); trúng CC hồi máu & giảm CD |
| `10` (R) | `356401` / `356411 (Hỗn Thiên Lăng)` | Trói chân 1s và lan truyền sau 1s |

- **External / Skin IDs:** `641` (base), `642`, `643`.

---

## 2. Bị động — `356101 (Hồng Liên Hóa Thân)`

1. **Khởi tạo (`on_spawn`):** Gắn `356101`, `356102`, `356103`.
2. **Tích lũy khi chịu đòn (`on_damage`):** Mỗi lần mất HP (`hp_loss > 0`), cộng dồn `356121 (+10% Sát thương gây ra/tầng)` và `356122 (+10% Tốc chạy/tầng)` tối đa **5 tầng** trong `3000 ms`.
3. **Phản hồi khi bị khống chế (`on_control`, ICD `3000 ms`):** Hồi `10%` HP đã mất và giảm `800 ms` CD E/R, `3000 ms` CD Space.
4. **Giảm sát thương khi dùng chiêu (`_protection`):** Mọi lần cast E, E2, Space, R đều gắn `356111 (-50% sát thương đánh thường)` và `356112 (-50% sát thương kỹ năng)` trong `1500 ms`.

---

## 3. Chi tiết từng kỹ năng

### 3.1. Đánh thường — `356100` / `356601 (Xích Diễm Thương)`
- **Thường (`356100`):** 1 tia `1.0 * Attack` (`physical`, `basic=True`, `480 px`, `686 px/s`).
- **Dạng Ba Đầu Sáu Tay (`356601`):** Bắn **9 tia** (`-160°..+160°`, cách nhau `40°`), mỗi tia `ForceCrit` (`0.5 * Attack` x 2 crit = `1.0 * Attack`).

### 3.2. Chiêu E — `356201`/`356221` → `356211 (Càn Khôn Khuyên / Phong Hỏa Luân)`
- **Hồi chiêu:** `8000 ms`, gồng `50 ms`, gắn `356205 (Đổi slot E sang 356211 trong 3000ms)` + `_protection`.
- **Ném vòng (`356201` 1 vòng / `356221` 3 vòng `0°, ±120°`):** Tầm `480 px`, `800 px/s`, xuyên tường: gây `2.12 * Attack` (`physical`, hit tiếp theo còn `20%`) + `356202 (Làm chậm -50% trong 2000ms)`.
- **Vòng bay về (`356501`):** Khi chạm đích/địch đầu, vòng bay ngược về Na Tra; nếu bắt được, đặt CD E còn `1500 ms` + `356501 (Hiệu ứng 500ms)`.
- **Tái kích hoạt E2 (`356211`):** Lướt `240 px` (`720 px/s`, `MoveType = 3`) + `_protection`, trả slot E về `356201`/`356221`.

### 3.3. Chiêu Space — `356301 (Ba Đầu Sáu Tay)`
- **Hồi chiêu:** `30000 ms`, tầm nhảy `<= 720 px`, gồng `100 ms` (đặt `356314`).
- **Biến mất (`1000 ms`):** `untargetable = True`, `damage_immune = True`, giải sạch CC, hồi `40%` HP đã mất, gắn `356302 (Biến mất 1000ms)` và dịch chuyển tới `dest`.
- **Đáp xuống & Biến hình (`12000 ms`):**
  - Nổ bán kính `216 px`: gây `2.1 * Attack` (`physical`), gắn `356322 (-50% Hồi máu 3000ms)`.
  - Đếm số tướng địch trúng chiêu (`count = min(3, ...)`): tăng `+15%` MaxHP và Công Vật lý mỗi tướng trúng.
  - Gắn `FORM_BUFFS` (`356303..356311`, `356324`, `356325`) và đổi slot `{0, 1, 10}` -> `{356601, 356221, 356411}` trong `12000 ms`.

### 3.4. Chiêu R — `356401` / `356411 (Hỗn Thiên Lăng)`
- **Hồi chiêu:** `8000 ms`, gắn `_protection`.
- **Dải lụa (`356401` 1 hướng / `356411` 3 hướng `0°, ±120°`):** `480 px`, `600 px/s`, xuyên tường, gây `1.69 * Attack` (`physical`), trói chân `356402 (Trói chân 1000ms)` + `356403 (Miễn trói lại 5000ms)`. Sau `1000 ms`, trói lan sang các địch trong bán kính `144 px` quanh mục tiêu bị trói (mỗi mục tiêu tối đa 1 lần trong lượt cast).
