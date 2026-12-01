# Đặc tả Logic Python: Doraemon (`10000080`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000080`
- **Tên:** Doraemon (`蓝胖子` / `lanpangzi`)
- **Python class:** `DoraemonActions` ([doraemon_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/doraemon_actions.py))
- **Vai trò:** Hỗ trợ / Đặt bẫy / Khống chế (`Hỗ trợ · Bẫy · Khống chế`)
- **Hệ sát thương:** **Năng lượng (`energy`)** cho Đánh thường (`354100`), Bẫy E (`354201`), Máy Tạo Lốc Space (`354301`); riêng phản ứng cặp E + Space gây **10% MaxHP Sát thương chuẩn (`true`)**.
- **Hệ tài nguyên / Mana:** **Không tiêu hao Mana khi tung chiêu** (`MpCost = 0`; `MP = 100` là thông số nền).

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1)

| Thuộc tính | Giá trị Lv1 |
|---|---|
| HP | `2500` |
| Công Vật lý (`iAttack`) | `107` |
| Xuyên Vật lý (`iCentesis`) | `18` |
| Giáp Vật lý (`iArmor`) | `126` |
| Công Năng lượng (`iEgAtk`) | `241` |
| Xuyên Năng lượng (`iEgCtsis`) | `27` |
| Giáp Năng lượng (`iEgArmor`) | `146` |
| Tốc bắn (`iFireInterv`) | `950 ms` |
| Tốc chạy (`iSpeed`) | `160` |
| Tầm bắn (`nFireRange`) | `480 px` |

### Bảng kỹ năng & Skin

| Slot | Skill ID | Tên / Ghi chú |
|---|---|---|
| `0` (Đánh thường) | `354100 (Bánh Rán)` | Đạn năng lượng cơ bản |
| `1` (E) | `354201 (Bẫy Quái Đản Tự Động)` | Hồi máu/MP/giải CC đồng minh; câm lặng & đốt máu địch |
| `2` (Space) | `354301 (Máy Tạo Lốc)` | Kéo địch vào tâm lốc 168px, kích hoạt phản ứng với E |
| `3` (Passive) | `354101 (Chong Chóng Tre)` | Tăng tốc khi nhận đòn; HP < 30% bay miễn chọn 4s |
| `10` (R) | `354401 (Cánh Cửa Thần Kỳ)` | Đặt cổng dịch chuyển đồng minh tới chỗ Doraemon & hồi máu |

- **External / Skin IDs:** `623` (base), `624`, `625`.

---

## 2. Bị động — `354101 (Chong Chóng Tre)` & Phản Ứng E + Space

1. **Chong Chóng Tre (`on_damage`):**
   - Mỗi lần nhận sát thương (`hp_loss > 0`): gắn `354111 (+25% Tốc chạy trong 2000ms)`.
   - Khi HP tụt xuống dưới **30% MaxHP** (ICD `30000 ms`): kích hoạt bay `4000 ms` với `354121..354126 (Không thể chọn mục tiêu, +50% Tốc chạy, Xuyên vật cản, Khóa đánh thường, ICD 30s)`. Dùng chiêu E, Space hoặc R sẽ hủy bay sớm (`354131`).
2. **Phản ứng cặp dấu ấn E + Space (`_mark`):**
   - Địch trúng sát thương từ Bẫy E nhận `354208 (Dấu ấn E 3000ms)`; địch trúng Lốc Space nhận `354303 (Dấu ấn Space 3000ms)`.
   - Nếu mục tiêu mang đồng thời cả hai dấu ấn, kích hoạt 1 lần duy nhất cho cặp đó: gây **10% MaxHP** sát thương chuẩn (`true`) và trói chân `354304 (Trói chân 2000ms)`.

---

## 3. Chi tiết từng kỹ năng

### 3.1. Đánh thường — `354100 (Bánh Rán)`
- **Slot:** `0`, **Hồi chiêu:** `fire_interval(now)` (`950 ms`), `FlyRange = 480 px`, `LifeTime = 700 ms` (`Speed ≈ 686 px/s`), `1.0 * EnergyAtk` (`energy`, `basic=True`).

### 3.2. Chiêu E — `354201 (Bẫy Quái Đản Tự Động)`
- **Hồi chiêu:** `8000 ms`, tầm đặt `<= 480 px`.
- **Cơ chế:** Đặt `SceneItem 354201` + `354202` (cảnh báo `500 ms`), sau `500 ms` mở bẫy `354203` tồn tại `3000 ms` (bán kính `84 px`, tick `250 ms` x 12 đợt):
  - **Đồng minh / Doraemon trong vùng:** Giải CC (`cleanse`), hồi `2.09 * EnergyAtk` HP + `30 MP` (`354209`, `354210`, ICD 3.5s/người).
  - **Địch trong vùng:** Gắn `354203 (Câm lặng 1000ms)` và `354204 (-30% Tốc chạy 1000ms)`; mỗi `500 ms` gây `0.5 * EnergyAtk` (`energy`, periodic) và gắn dấu ấn E `354208`.

### 3.3. Chiêu Space — `354301 (Máy Tạo Lốc)`
- **Hồi chiêu:** `25000 ms`, gồng `50 ms` (`SceneItem 354305`), bắn quả cầu xuyên tường tới `dest` (`<= 480 px`, `800 px/s`):
  - Nổ bán kính `168 px`: gây `3.35 * EnergyAtk` (`energy`), hút địch vào tâm lốc (`dest`), gắn dấu ấn Space `354303` (và kích hoạt phản ứng nếu địch đã có `354208`).

### 3.4. Chiêu R — `354401 (Cánh Cửa Thần Kỳ)`
- **Hồi chiêu:** `8000 ms`, tầm đặt `<= 600 px`.
- **Cơ chế:** Đặt cổng `354401` tồn tại `4000 ms` (`72 px`). Khi đồng minh hoặc bản thân chạm cổng (không trong trạng thái bay Chong Chóng Tre): ẩn/bất tử `1000 ms` (`354404`), rồi dịch chuyển tới vị trí Doraemon và hồi `2.13 * EnergyAtk` HP.
