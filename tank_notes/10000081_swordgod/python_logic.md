# Đặc tả Logic Python: Kiếm Thần (`10000081`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000081`
- **Tên:** Kiếm Thần (`李白` / `libai`)
- **Python class:** `SwordGodActions` ([swordgod_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/swordgod_actions.py))
- **Vai trò:** Pháp sư vật lý / Cấu rỉa tầm xa / Kết liễu (`法师 消耗 收割`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho Đánh thường (`355100`), E (`355201`), Space (`355301` phần chính), R (`355401`); riêng Space (`355301`) gây thêm **15% HP đã mất** dưới dạng **Sát thương chuẩn (`true`)**.
- **Hệ tài nguyên / Kiếm Khí (`0..100`):** **Không dùng Mana hồi tự động**, dùng thanh Kiếm Khí `0..100`:
  - Di chuyển bộ tích lũy `+5` Kiếm Khí mỗi `120 px` (ICD `1000 ms`); đứng yên quá `2000 ms` thì rơi về `0`.
  - E (`355201`) tiêu hao toàn bộ Kiếm Khí để cường hóa sát thương/tốc độ đạn, và hoàn `+25` Kiếm Khí (`5 x 5`) nếu trúng địch.
  - R (`355401`) hồi ngay `+50` Kiếm Khí.

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1)

| Thuộc tính | Giá trị Lv1 |
|---|---|
| HP | `2425` |
| Công Vật lý (`iAttack`) | `245` |
| Xuyên Vật lý (`iCentesis`) | `31` |
| Giáp Vật lý (`iArmor`) | `167` |
| Công Năng lượng (`iEgAtk`) | `107` |
| Xuyên Năng lượng (`iEgCtsis`) | `18` |
| Giáp Năng lượng (`iEgArmor`) | `138` |
| Tốc bắn (`iFireInterv`) | `900 ms` |
| Tốc chạy (`iSpeed`) | `165` |
| Tầm bắn (`nFireRange`) | `480 px` |

### Bảng kỹ năng & Skin

| Slot | Skill ID | Tên / Ghi chú |
|---|---|---|
| `0` (Đánh thường) | `355100 (Phù Vân Phi Kiếm)` | Đạn vật lý, hưởng +25% theo Kiếm Khí |
| `1` (E) | `355201 (Long Tuyền Xuất Hạp)` | Tích trữ 3 lượt, đạn xuyên tường tăng sát thương theo khoảng cách |
| `2` (Space) | `355301 (Cửu Thiên Thần Kiếm)` | Khóa mục tiêu 1200px, sau 1.5s giáng kiếm (3x nếu có dấu E) + 15% HP đã mất chuẩn |
| `3` (Passive) | `355101 (Nguyệt Hạ Độc Ẩm)` | Tích Kiếm Khí khi di chuyển + tăng 25% tốc chạy khi có địch trong 360px |
| `10` (R) | `355401 (Vạn Cổ Tiêu Sầu)` | Giải CC, +50 Kiếm Khí, đẩy lùi 196px & tăng 100% tốc chạy giảm dần |

- **External / Skin IDs:** `633` (base), `634`, `635`.

---

## 2. Bị động — `355101 (Nguyệt Hạ Độc Ẩm)` & Thanh Kiếm Khí

- **Khởi tạo (`on_spawn`):** `mp = 0`, bắt đầu vòng lặp `sword_aura` (`1000 ms`).
- **Tốc chạy cận chiến (`sword_aura`):** Nếu có địch trong bán kính `360 px` (`nearby = True`), tăng `+25%` tốc chạy (không áp dụng nếu bị trói).
- **Hệ số sát thương theo Kiếm Khí (`energy`):**
  - Đánh thường, Space, R: `power = Attack * (1 + 0.25 * energy / 100)`.
  - Chiêu E: `power = Attack * (1 + 0.50 * energy / 100)`.

---

## 3. Chi tiết từng kỹ năng

### 3.1. Đánh thường — `355100 (Phù Vân Phi Kiếm)`
- **Slot:** `0`, **Hồi chiêu:** `fire_interval(now)` (`900 ms`), `FlyRange = 480 px`, `LifeTime = 700 ms` (`Speed ≈ 686 px/s`), `1.0 * power` (`physical`, `basic=True`).

### 3.2. Chiêu E — `355201 (Long Tuyền Xuất Hạp)`
- **Tích trữ:** Tối đa **3** lượt (`e_count = 3`), hồi 1 lượt mỗi `6000 ms`, giãn cách dùng `2000 ms`.
- **Chi phí & Gồng:** Tiêu hao toàn bộ Kiếm Khí (`-100`), gắn `355211 (Hiệu ứng gồng 100ms)`, chờ `50 ms`.
- **Đạn (`355201`):** `FlyRange = 840 px`, tốc độ `764 px/s * (1 + 0.5 * energy / 100)`, **xuyên tường** (`through_walls=True`), dừng ở mục tiêu đầu tiên:
  - Sát thương xuyên giáp (`ignore_armor=True`): `power * (1 + min(840, dist) / 840)` (`1x` ở gần -> `2x` ở `840 px`).
  - Gắn dấu ấn E `355202 (Dấu ấn Long Tuyền 10000ms)` lên tướng địch.
  - Nếu gây mất máu: gắn `355204 (Hoàn 5 Kiếm Khí mỗi 300ms trong 1500ms = +25 Kiếm Khí)`.

### 3.3. Chiêu Space — `355301 (Cửu Thiên Thần Kiếm)`
- **Hồi chiêu:** `25000 ms`. Gắn dấu ấn `355301 (Khóa kiếm 1500ms)` lên toàn bộ tướng địch trong `1200 px`.
- **Sau `1500 ms` (`sword_space`):**
  - Nếu mục tiêu đang có dấu ấn E `355202`: xóa `355202`, gây **`3.0 * power`** (`physical`), ngược lại gây **`1.0 * power`** (`physical`).
  - Gây thêm **`15%` HP đã mất** sát thương chuẩn (`true`) và gắn `355305 (Hiệu ứng chém 580ms)`.

### 3.4. Chiêu R — `355401 (Vạn Cổ Tiêu Sầu)`
- **Hồi chiêu:** `10000 ms`, dùng được khi đang bị Choáng (`iUseInStun = 1`).
- **Cơ chế:** Giải sạch mọi CC (`cleanse`), hồi ngay **`+50` Kiếm Khí**, gắn `355403 (+100% Tốc chạy giảm dần 10%/300ms trong 3000ms)`.
- **Vùng ảnh hưởng:** Vòng tròn `196 px` quanh Kiếm Thần: gây `1.0 * power` (`physical`), gắn `355406 (-25% Sát thương gây ra 3000ms)` và đẩy lùi thêm `240 px` (`720 px/s`, `MoveType = 1`).
