# Thor (`10000039`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000039`
- **Tên:** Thor (`Lôi Thần` / `ThorActions`)
- **Vai trò:** Pháp sư / Sát thương diện rộng / Nảy chuỗi (`法师 群伤 弹射`)
- **Hệ sát thương:** **Năng lượng (`energy`)** cho toàn bộ đòn đánh và chiêu thức; kèm **Sát thương chuẩn (`true`)** `3% MaxHP` của mục tiêu từ nội tại `313101`.
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho mọi skill `313100`, `313201`, `313301`, `313401`). `TankTemplate` Go đặt `MP: 100`.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `2375` | |
| Công Vật Lý (`iAttack`) | `107` | |
| Xuyên Vật Lý (`iCentesis`) | `18` | |
| Giáp Vật Lý (`iArmor`) | `153` | |
| Công Năng Lượng (`iEgAtk`) | `241` | Chỉ số scale chính |
| Xuyên Năng Lượng (`iEgCtsis`) | `34` | |
| Giáp Năng Lượng (`iEgArmor`) | `176` | |
| Tốc chạy (`iSpeed`) | `170` | |
| Tốc bắn (`iFireInterv`) | `1000 ms` | |
| Tầm bắn (`nFireRange`) | `480 px` | |

### Bảng ID Kỹ năng (`SLOTS`) & Skin

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `313100` (Điện Năng Chấn Đãng) | Đạn năng lượng `1.0x` |
| `1` (E) | `313201` (Thiểm Điện Đạn Xạ) | 2 tích trữ, cầu sét nảy tối đa 5 mục tiêu |
| `2` (Space) | `313301` (Lôi Thần Chi Chùy) | Ném búa `1.7x` + tạo vùng sét `313302` 4 giây |
| `3` (Bị động) | `313101` (Siêu Năng Điện Hà) | Gây thêm `3% MaxHP` chuẩn + tích 3 tầng choáng `1.5s` |
| `10` (R) | `313401` (Lôi Điện Đả Kích) | Triệu hồi sét trễ `600ms` nổ `120px` + choáng `1s` |

---

## 2. Bị động / Nội tại chính: Siêu Năng Điện Hà (`313101`)

- **Khởi tạo (`on_spawn`):** Gắn buff `313101` (Tĩnh Điện Quá Tải).
- **Cơ chế (`_hit`):** Mỗi khi **kỹ năng** (E `313201`/`313211`, búa Space `313301`, vùng sét `313302`, sét R `313401` — không tính đánh thường `313100`) gây mất máu lên mục tiêu còn sống:
  1. Gây thêm **sát thương chuẩn (`true`)** bằng `3% * target.MaxHP`.
  2. Nếu mục tiêu không đang có buff `313121` (Miễn nhiễm đánh dấu 3 giây):
     - Tầng 0 → gắn `313131` (Siêu Năng Điện Hà tầng 1 - `4000ms`).
     - Tầng 1 → gỡ `313131`, gắn `313132` (Siêu Năng Điện Hà tầng 2 - `4000ms`).
     - Tầng 2 → gỡ `313132`, gắn `313133` (Choáng `1500ms`) và `313121` (Miễn nhiễm đánh dấu `3000ms`).

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `313100` (Điện Năng Chấn Đãng)
- **Thông số:** `CoolTime = FireRateMS (1000ms)`, `MpCost = 0`, `FlyRange = 480 px`, `LifeTime = 850 ms` (~`565 px/s`).
- **Cơ chế:** Bắn 1 viên đạn `energy`, `basic = True`, sát thương `1.0 * EnergyAtk`.

### Chiêu E — `313201` (Thiểm Điện Đạn Xạ)
- **Thông số:** Tối đa **2 tích trữ** (`e_count = 2`), thời gian nạp `6000 ms`, `CoolTime` giữa 2 lần dùng `3000 ms`, `MpCost = 0`, tầm chọn mục tiêu `<= 600 px` (hướng dẫn/homing, không untargetable).
- **Cơ chế:**
  - Bắn cầu sét `313201` đuổi theo `target`, trúng gây `1.93 * EnergyAtk` (`energy`) và kích hoạt nội tại `_hit`.
  - Sau khi trúng, cầu sét tìm mục tiêu địch kế tiếp gần nhất chưa từng trúng trong bán kính `336 px`, bắn `313211` với sát thương bằng `75%` lần trước (`1.93 * 0.75^k`), tối đa **5 lần trúng** (`len(visited) < 5`).

### Chiêu Space — `313301` (Lôi Thần Chi Chùy)
- **Thông số:** `CoolTime = 25000 ms`, `MpCost = 0`, `Ready = 150 ms`, `FlyRange = 720 px`, `LifeTime = 800 ms` (`Speed = 900 px/s`).
- **Cơ chế:**
  - Gồng `150 ms` (`ready=1`, khóa hành động trong lúc gồng; nếu bị ngắt thì gửi `1583` và đặt CD `10000 ms`).
  - Hết `150 ms` bắn búa `313301` tới `dest`. Khi trúng địch đầu tiên hoặc bay hết tầm:
    - Nổ bán kính `192 px`, gây `1.7 * EnergyAtk` (`energy`) + kích hoạt nội tại `_hit`.
    - Đặt SceneItem `313302` (Vùng sét Lôi Thần) tồn tại `4000 ms` tại điểm nổ (vùng vẫn tồn tại nếu Thor chết).
    - Tại các mốc `+900, +1800, +2700, +3600 ms` (4 nhịp): giật sét bán kính `192 px` gây `0.85 * EnergyAtk` (`energy`, `periodic=True`) + kích hoạt `_hit` + gắn `313312` (Làm chậm `-50%` trong `2000ms`). Hết `4000 ms` xóa `313302`.

### Chiêu R — `313401` (Lôi Điện Đả Kích)
- **Thông số:** `CoolTime = 8000 ms`, `MpCost = 0`, `Range = 600 px`, bán kính nổ `120 px`.
- **Cơ chế:**
  - Đặt 2 SceneItem tại `dest`: `313401` (cảnh báo sét, tự hủy sau `500 ms` để phát hiệu ứng `ITEM_REMOVE`) và `313402` (điểm giáng sét, tồn tại `600 ms`).
  - Sau `600 ms` (nếu Thor còn sống và cùng `generation`): xóa `313402`, nổ bán kính `120 px` gây `2.29 * EnergyAtk` (`energy`) + kích hoạt nội tại `_hit` + gắn `313412` (Choáng `1000ms`).
