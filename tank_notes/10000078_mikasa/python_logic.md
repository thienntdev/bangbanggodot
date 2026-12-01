# Đặc tả Logic Python: Mikasa (`10000078`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000078`
- **Tên:** Mikasa (`三笠` / `sanli`)
- **Python class:** `MikasaActions` ([mikasa_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/mikasa_actions.py))
- **Vai trò:** Sát thủ / Cơ động / Bùng nổ (`刺客 位移 爆发`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho toàn bộ kỹ năng (`352100`, `352501`/`352601`, `352301`).
- **Hệ tài nguyên / Khí Ga (Mana):** **Dùng Mana (`MaxMP = 150`, hồi `5 MP / 1000 ms`)**:
  - Đánh thường (`352100`) trúng địch hồi **`+5 MP`**.
  - Chiêu E (`352201`) tiêu hao **`50 MP`**.
  - Chiêu R (`352401`) hồi ngay **`+75 MP`**.

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1)

| Thuộc tính | Giá trị Lv1 |
|---|---|
| HP | `2850` |
| Công Vật lý (`iAttack`) | `186` |
| Xuyên Vật lý (`iCentesis`) | `23` |
| Giáp Vật lý (`iArmor`) | `167` |
| Công Năng lượng (`iEgAtk`) | `107` |
| Xuyên Năng lượng (`iEgCtsis`) | `18` |
| Giáp Năng lượng (`iEgArmor`) | `146` |
| Tốc bắn (`iFireInterv`) | `900 ms` |
| Tốc chạy (`iSpeed`) | `165` |
| Tầm bắn (`nFireRange`) | `408 px` |
| MP / Hồi MP | `150` / `5 MP mỗi 1000 ms` |

### Bảng kỹ năng & Skin

| Slot | Skill ID | Tên / Ghi chú |
|---|---|---|
| `0` (Đánh thường) | `352100 (Tiến Kích Chi Nhẫn)` | Đạn vật lý, trúng địch hồi +5 MP |
| `1` (E) | `352201` → `352501 (Móc Cáp Đạn Đạo)` | Tích trữ 3 lượt, tốn 50 MP, móc vào tường để lao tới |
| `2` (Space) | `352301 (Hồi Toàn Trảm)` | Tích trữ 3 lượt, chém 144px (chí mạng 2x khi đang bay E) |
| `3` (Passive) | `352101 (Ý Chí Hồng Liên)` | Nghịch đảo giáp (`inverse_armor`) |
| `10` (R) | `352401 (Nạp Ga Siêu Tốc)` | Giải CC, lướt 336px, hồi +75 MP, tạo khiên 25% MaxHP |

- **External / Skin IDs:** `603` (base), `604`, `605`.

---

## 2. Bị động — `352101 (Ý Chí Hồng Liên)`

- **Khởi tạo (`on_spawn`):** Gắn `352101 (Nội tại Ý Chí Hồng Liên)` và bắt đầu hồi `5 MP / 1000 ms`.
- **Hiệu ứng:** Mọi đòn sát thương vật lý (`school == 'physical'`) của Mikasa áp dụng cờ `inverse_armor = True` (giáp vật lý của địch càng cao thì sát thương nhận vào càng lớn).

---

## 3. Chi tiết từng kỹ năng

### 3.1. Đánh thường — `352100 (Tiến Kích Chi Nhẫn)`
- **Slot:** `0`, **Hồi chiêu:** `fire_interval(now)` (`900 ms`), `FlyRange = 408 px`, `LifeTime = 700 ms` (`Speed ≈ 583 px/s`), `1.0 * Attack` (`physical`, `basic=True`).
- Trúng địch hồi **`+5 MP`**.

### 3.2. Chiêu E — `352201` → `352501 (Móc Cáp Đạn Đạo)`
- **Tích trữ:** Tối đa **3** lượt (`e_count = 3`), hồi 1 lượt mỗi `4000 ms`, giãn cách dùng `1500 ms`, chi phí **`50 MP`**.
- **Móc cáp (`352501`):** Tầm `720 px`, thời gian bay `400 ms` (`Speed = 1800 px/s`).
  - Nếu móc chạm tường hoặc mặt nước (`wall_contact` / `rect_contact`):
    - Kéo Mikasa lao tới trước bề mặt tường (`720 px/s`, `MoveType = 3`, miễn khống chế khi đang lao).
    - Gắn `352502 (Trạng thái đang bay — cường hóa Space 1000ms)`, `352504 (-50% Sát thương kỹ năng nhận vào 2000ms)`, `352601 (Va chạm khi bay)`.
    - Địch va chạm dọc đường lao nhận `1.0 * Attack` (`physical`) và `352602 (Làm chậm 50% trong 2000ms)`.
  - Nếu móc không chạm tường sau `400 ms`, hủy trạng thái móc (`352201 (Khóa di chuyển khi phóng móc)`).

### 3.3. Chiêu Space — `352301 (Hồi Toàn Trảm)`
- **Tích trữ:** Tối đa **3** lượt (`space_count = 3`), hồi 1 lượt mỗi `4000 ms`, giãn cách dùng `1500 ms`.
- **Vùng ảnh hưởng:** Vòng tròn bán kính `144 px` quanh Mikasa.
- **Sát thương & Hiệu ứng:**
  - Sát thương cơ bản `1.0 * Attack` (`physical`), **gấp đôi (`2.0 * Attack`, hiển thị chí mạng)** nếu Mikasa đang có `352502 (Trạng thái đang bay)`.
  - Cộng dồn `352302 (Dấu ấn Hồi Toàn Trảm, tối đa 3 tầng, 4000ms)` lên địch: mỗi tầng tăng thêm `25%` sát thương từ Space (`1 + 0.25 * stacks`).
  - Hút máu **50%** (`lifesteal = 0.50`).

### 3.4. Chiêu R — `352401 (Nạp Ga Siêu Tốc)`
- **Hồi chiêu:** `7000 ms` (bắt đầu tính khi hết khiên `352406` hoặc kết thúc `reload`), dùng được khi đang bị CC (`iUseInStun = 1`).
- **Cơ chế:** Giải sạch mọi CC (`cleanse`), hủy móc/lao E nếu đang thực hiện, gồng `150 ms`:
  - Lướt `336 px` (`Speed = 960 px/s`, `MoveType = 3`).
  - Hồi **`+75 MP`**.
  - Tạo khiên **`25% MaxHP`** (`352406 (Khiên 4000ms)`).
  - Gắn `352404 (Miễn khống chế 4000ms)`, `352405 (+25% Tốc chạy 4000ms)`, `352407 (Khóa R trong lúc nạp)`.
