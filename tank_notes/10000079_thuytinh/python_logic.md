# Đặc tả Logic Python: Thủy Tinh (`10000079`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000079`
- **Tên:** Thủy Tinh (`海妖` / `haiyao`)
- **Python class:** `ThuyTinhActions` ([thuytinh_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/thuytinh_actions.py))
- **Vai trò:** Pháp sư / Đóng băng / Chia cắt đội hình (`法师 冰冻 分割`)
- **Hệ sát thương:** **Năng lượng (`energy`)** cho toàn bộ kỹ năng (`353100`, `353201`, `353301`, `353101`).
- **Hệ tài nguyên / Mana:** **Không tiêu hao Mana khi tung chiêu** (`MpCost = 0`; `MP = 100` là thông số nền).

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1)

| Thuộc tính | Giá trị Lv1 |
|---|---|
| HP | `2639` |
| Công Vật lý (`iAttack`) | `107` |
| Xuyên Vật lý (`iCentesis`) | `18` |
| Giáp Vật lý (`iArmor`) | `156` |
| Công Năng lượng (`iEgAtk`) | `249` |
| Xuyên Năng lượng (`iEgCtsis`) | `30` |
| Giáp Năng lượng (`iEgArmor`) | `158` |
| Tốc bắn (`iFireInterv`) | `800 ms` |
| Tốc chạy (`iSpeed`) | `160` |
| Tầm bắn (`nFireRange`) | `480 px` |

### Bảng kỹ năng & Skin

| Slot | Skill ID | Tên / Ghi chú |
|---|---|---|
| `0` (Đánh thường) | `353100 (Thủy Lưu Kích Xạ)` | Đạn năng lượng, cộng 1 tầng dấu ấn Hải Yêu |
| `1` (E) | `353201 (Thủy Mạc Bình Chướng)` → `353501 (Hủy tường)` | Tạo tường nước chặn đường 4s, có thể hủy sớm |
| `2` (Space) | `353301 (Cuồng Lan Thúc Phược)` | Tạo xoáy nước 288px trong 4s, gây sát thương + hồi máu |
| `3` (Passive) | `353111 (Băng Phong Chi Tâm)` | Khi sắp chết tự đóng băng 2s (bất tử + hồi 15% MaxHP) |
| `10` (R) | `353101 (Băng Lãnh Trí Tuệ)` | Nổ 192px, kích nổ mục tiêu đang đóng băng gây 2.25x + 15% HP đã mất & reset CD R |

- **External / Skin IDs:** `613` (base), `614`, `615`, `10651` (bộ skill/buff/scene `477xxx`), `10652`.

---

## 2. Bị động — `353111 (Băng Phong Chi Tâm)` & Hệ Dấu Ấn Đóng Băng

1. **Tự đóng băng cứu nguy (`commit_hp`, ICD `15000 ms`):**
   - Khi chịu sát thương chí tử (`hp == 0`) mà chưa ở trạng thái `ice` và hết hồi chiêu `15000 ms`:
     - Giữ lại `1 HP`, ngắt chiêu đang gồng và giải sạch khống chế (`cleanse`).
     - Đóng băng bản thân trong `2000 ms` (miễn khống chế, không nhận debuff từ địch, khóa di chuyển): gắn `353121 (Bất tử)`, `353122 (Trói chân)`, `353123 (Hồi máu)`, `353125 (Khóa hành động)` và `353124 (Đếm ngược hồi chiêu nội tại 15000ms)`.
     - Mỗi `500 ms` x 4 đợt hồi `3.75% MaxHP` (tổng `15% MaxHP`). Hết `2000 ms` hoặc khi chủ động dùng E/Space/R/Hủy tường -> tan băng và gắn `353131 (Hiệu ứng tan băng 500ms)`.
2. **Dấu ấn Hải Yêu (`353200, 353201, 353202, 353204`, `4000 ms`) → Đóng băng (`353205`):**
   - Đánh thường (`+1`), E (`+2`), mỗi đợt Space (`+1`), R (`+1`) cộng tầng dấu ấn lên địch (giảm tốc đánh `-10% / -20% / -30% / -40%`).
   - Khi đạt **5 tầng**: xóa hết dấu ấn, gắn `353205 (Đóng băng/Choáng 2000ms)`, `353401 (Hiệu ứng 2000ms)`, và `353403 (Miễn đóng băng lại trong 4000ms)`.

---

## 3. Chi tiết từng kỹ năng

### 3.1. Đánh thường — `353100 (Thủy Lưu Kích Xạ)`
- **Slot:** `0`, **Hồi chiêu:** `fire_interval(now)` (`800 ms`), `FlyRange = 480 px`, `LifeTime = 700 ms` (`Speed ≈ 686 px/s`), `1.0 * EnergyAtk` (`energy`, `basic=True`), cộng `1` tầng dấu ấn.

### 3.2. Chiêu E — `353201 (Thủy Mạc Bình Chướng)` → `353501 (Hủy tường)`
- **Hồi chiêu:** `10000 ms`, tầm đặt `<= 600 px`.
- **Sát thương:** Hình chữ nhật quanh tâm tường (`±108 px` dọc trục tường x `±36 px` pháp tuyến): `2.21 * EnergyAtk` (`energy`) + cộng `2` tầng dấu ấn.
- **Tường nước (`4000 ms`):** Tạo vật cản tường nước `353201` (9 block x 72px = `648 px`) + `SceneItem 353205`, đồng thời gắn `353501 (Đổi slot E sang 353501 - Hủy tường)`. Nhấn E lần nữa hủy tường sớm và trả slot về `353201`.

### 3.3. Chiêu Space — `353301 (Cuồng Lan Thúc Phược)`
- **Hồi chiêu:** `25000 ms`, tầm ném `<= 600 px`, gồng `50 ms` (`SceneItem 353801`).
- **Xoáy nước (`353301`, bán kính `288 px`, `4000 ms` — 8 đợt mỗi `500 ms`):**
  - Mỗi đợt gây `0.81 * EnergyAtk` (`energy`, periodic), cộng `1` tầng dấu ấn, gắn `353304 (Làm chậm -50%, cộng dồn 8 tầng -5%/tầng, 550ms)`.
  - Nếu Thủy Tinh đứng trong vùng `288 px`: hồi `0.5 * EnergyAtk` HP mỗi đợt.

### 3.4. Chiêu R — `353101 (Băng Lãnh Trí Tuệ)`
- **Hồi chiêu:** `6000 ms`, tầm chọn `<= 600 px`, bán kính nổ `192 px`.
- **Hiệu ứng:** Gắn `353300`, cộng `1` tầng dấu ấn, gây `1.75 * EnergyAtk` (`energy`).
- **Kích nổ Đóng băng:** Nếu mục tiêu đang có `353205 (Đóng băng 2000ms)` (mỗi lần đóng băng chỉ kích nổ 1 lần):
  - Gây thêm `2.25 * EnergyAtk + 15% HP đã mất` (`energy`), gắn `353601 (Hiệu ứng 400ms)` và **reset hồi chiêu R về `0`**.
