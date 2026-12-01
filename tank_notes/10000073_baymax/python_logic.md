# Đặc tả Logic Python: Baymax (`10000073`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000073`
- **Tên:** Baymax (`大白` / `dabai`)
- **Python class:** `BaymaxActions` ([baymax_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/baymax_actions.py))
- **Vai trò:** Hỗ trợ / Bảo vệ / Hồi máu / Đẩy lùi (`辅助 保护 击退`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho Đánh thường (`347100`), E (`347201`), Space (`347301` / `347321`).
- **Hệ tài nguyên / Mana:** **Dùng Mana (`MaxMP = 100`, hồi `5 MP / 1000 ms`)**:
  - Chiêu R (`347401`) tiêu hao `20 MP` khi nối dây và `10 MP / 1000 ms` khi duy trì dây.
  - Chiêu E (`347201`) hồi lại `5 MP / 200 ms` trong `1000 ms` (`+25 MP`) nếu nổ trúng địch.

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1)

| Thuộc tính | Giá trị Lv1 |
|---|---|
| HP | `3075` |
| Công Vật lý (`iAttack`) | `220` |
| Xuyên Vật lý (`iCentesis`) | `30` |
| Giáp Vật lý (`iArmor`) | `192` |
| Công Năng lượng (`iEgAtk`) | `107` |
| Xuyên Năng lượng (`iEgCtsis`) | `18` |
| Giáp Năng lượng (`iEgArmor`) | `203` |
| Tốc bắn (`iFireInterv`) | `1000 ms` |
| Tốc chạy (`iSpeed`) | `160` |
| Tầm bắn (`nFireRange`) | `336 px` |
| MP / Hồi MP | `100` / `5 MP mỗi 1000 ms` |

### Bảng kỹ năng & Skin

| Slot | Skill ID | Tên / Ghi chú |
|---|---|---|
| `0` (Đánh thường) | `347100 (Cú Đấm Tên Lửa)` | Đạn vật lý cơ bản |
| `1` (E) | `347201 (Bom Siêu Năng)` | Tích trữ 3 quả, nổ đẩy lùi & hoàn MP |
| `2` (Space) | `347301 (Chiến Binh Siêu Năng)` | Bay tới đồng minh, tạo khiên 50% MaxHP & biến hình 10s |
| `3` (Passive) | `347101 (Quét Sinh Mệnh)` | Tự động cứu đồng minh/bản thân khi HP <= 30% |
| `10` (R) | `347401 (Siêu Năng Chữa Lành)` → `347421 (Ngắt dây)` | Nối dây hồi máu liên tục theo giây |

- **External / Skin IDs:** `553` (base), `554` (`2907311`), `555` (`2907312`), `10626` (`2907313`), `10627` (`2907314`).

---

## 2. Bị động — `347101 (Quét Sinh Mệnh)`

- **Khởi tạo (`on_spawn`):** Gắn `347101 (Nội tại Quét Sinh Mệnh)` và bắt đầu hồi `5 MP / 1000 ms`.
- **Cơ chế kích hoạt (`_emergency`, ICD `30000 ms`):**
  - Quét các đồng minh (bao gồm bản thân) trong bán kính `360 px` có `HP <= 30% MaxHP`.
  - Chọn người có tỉ lệ máu thấp nhất:
    - Gắn `347103 (Đếm ngược hồi chiêu nội tại 30000ms)` lên Baymax.
    - Gắn `347102 (Hiệu ứng chữa trị 500ms)` và `347104 (Giảm 50% sát thương nhận vào trong 2000ms)` lên mục tiêu.
    - Hồi ngay `4.5 * Attack` HP cho mục tiêu.

---

## 3. Chi tiết từng kỹ năng

### 3.1. Đánh thường — `347100 (Cú Đấm Tên Lửa)`
- **Slot:** `0`, **Hồi chiêu:** `fire_interval(now)` (`1000 ms`), `FlyRange = 336 px`, `LifeTime = 600 ms` (`Speed = 560 px/s`), `1.0 * Attack` (`physical`, `basic=True`).

### 3.2. Chiêu E — `347201 (Bom Siêu Năng)`
- **Tích trữ:** Tối đa **3** quả (`e_count = 3`), hồi 1 tích trữ mỗi `6000 ms`, giãn cách sử dụng `1250 ms`. Tầm ném `<= 600 px`.
- **Cơ chế:** Đạn bay `500 ms` tới `dest`, tạo `SceneItem 347201` (`100 ms`), nổ bán kính `120 px`:
  - Gây `2.0 * Attack` (`physical`), đẩy lùi `120 px` (`360 px/s`, `MoveType=1`), gắn `347213 (Làm chậm 50% giảm dần 5%/500ms trong 2000ms)`.
  - Nếu trúng ít nhất 1 địch: gắn `347214 (Hồi 5 MP mỗi 200ms trong 1000ms = +25 MP)`.

### 3.3. Chiêu Space — `347301 (Chiến Binh Siêu Năng)`
- **Hồi chiêu:** `25000 ms`, chọn **đồng minh** (không phải bản thân) trong `<= 1200 px`.
- **Gồng `500 ms` (`bay_ready`):** Khóa di chuyển/hành động của Baymax, gắn `347303 (Giảm 50% sát thương nhận vào 5000ms)` lên đồng minh mục tiêu.
- **Bay tới đồng minh (`bay_dash`, `720 px/s`, `MoveType=3`):**
  - Gắn `347302 (Trạng thái bay)` lên Baymax.
  - Húc trúng địch dọc đường (mỗi địch 1 lần): gây `2.66 * Attack` (`physical`) + choáng `347312 (Choáng 1000ms)`.
- **Đáp xuống vị trí đồng minh (`_arrive`):**
  - Gỡ `347303` và `347302`.
  - Tạo khiên **50% MaxHP của Baymax** cho cả Baymax (`347321 (Khiên 5000ms)`) và đồng minh (`347331 (Khiên 5000ms)`), gắn `347322 (Hiệu ứng tiếp ứng 1000ms)`.
  - Đẩy lùi mọi địch trong `216 px` ra `240 px` (`480 px/s`, `MoveType=1`).
  - Kích hoạt **Dạng Siêu Chiến Binh (`10000 ms`)**: gắn `347324 (Tái tạo khiên mỗi 500ms)`, `347325 (+100% Tốc chạy 10000ms)`, `347326 (Khóa hành động 10000ms)`, `347327 (Hiệu ứng 1000ms)`; mỗi `500 ms` phát sóng `347321` bán kính `144 px` gây `0.5 * Attack` (`physical`) và đẩy lùi `72 px` (`480 px/s`).

### 3.4. Chiêu R — `347401 (Siêu Năng Chữa Lành)` / `347421 (Ngắt dây)`
- **Hồi chiêu:** `1000 ms`, **MP:** `20 MP` lúc mở dây, `10 MP / 1000 ms` khi duy trì.
- **Điều kiện:** Chọn 1 đồng minh (khác bản thân) trong `<= 336 px`.
- **Cơ chế:**
  - Gắn `347401 (Dây chữa lành)` lên đồng minh và `347402 (Đổi slot R sang 347421)` lên Baymax.
  - Mỗi `1000 ms`: trừ `10 MP`, hồi `1.0 * Attack` HP cho cả Baymax và đồng minh.
  - Dây tự ngắt khi: khoảng cách `> 360 px`, MP về `0`, Baymax hoặc đồng minh chết, hoặc nhấn R lần nữa (`347421`).
