# Legolas (`10000041`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000041`
- **Tên:** Legolas (`Tinh Linh Vương Tử` / `LegolasActions`)
- **Vai trò:** Xạ thủ / Khống chế / Xuyên thấu (`射手 控制 穿透`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho toàn bộ đòn đánh, kỹ năng và kích nổ ấn ký.
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho mọi skill `315100`, `315201`, `315301`, `315401`). `TankTemplate` Go đặt `MP: 100`.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `2275` | |
| Công Vật Lý (`iAttack`) | `266` | Chỉ số scale chính |
| Xuyên Vật Lý (`iCentesis`) | `27` | |
| Giáp Vật Lý (`iArmor`) | `132` | |
| Công Năng Lượng (`iEgAtk`) | `107` | |
| Xuyên Năng Lượng (`iEgCtsis`) | `18` | |
| Giáp Năng Lượng (`iEgArmor`) | `108` | |
| Tốc chạy (`iSpeed`) | `175` | |
| Tốc bắn (`iFireInterv`) | `500 ms` | |
| Tầm bắn (`nFireRange`) | `552 px` | |

### Bảng ID Kỹ năng (`SLOTS`)

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `315100` (Tinh Linh Vương Tử Phổ Công) | Đạn `1.5x Attack`, tích ấn ký + tăng tốc `30%` |
| `1` (E) | `315201` (Sâm Lâm Chi Thỉ) | 3 tích trữ, xuyên mục tiêu `2.01x`, 2 lần đẩy lùi |
| `2` (Space) | `315301` (Sâm Lâm Chi Nộ) | Tên `4.37x` tạo pháp trận trói chân `2s` |
| `3` (Bị động) | `0` (Ẩn trong đánh thường & `_detonate`) | Tích 3 tầng ấn ký `315101..315103` & kích nổ |
| `10` (R) | `315401` (Mưa Tên) | Gồng `200ms`, kích nổ ấn ký + mưa tên `3s` |

---

## 2. Cơ chế Ấn Ký & Kích nổ (`MARKS = 315101..315103`)

- **Tích ấn ký (`on_bullet_hit` của `315100`):**
  - Mỗi đòn đánh thường trúng địch cộng 1 tầng **Ma Pháp Ấn Ký** (tối đa 3 tầng, tồn tại `6000 ms`): `315101` (1 tầng) → `315102` (2 tầng) → `315103` (3 tầng).
  - Đồng thời Legolas nhận buff `315121` (Tinh Linh Chi Lực: `+30%` tốc chạy trong `1500 ms`).
- **Kích nổ ấn ký (`_detonate`, kích hoạt bởi E `315201`, Space `315301`, R `315401` & mưa tên `315403`):**
  - Gỡ toàn bộ ấn ký `315101..315103` trên mục tiêu và gắn `315112` (Hiệu ứng kích nổ `200ms`).
  - **Tầng 1 (`315101`):** Gây `0.5 * Attack` (`physical`, `lifesteal = 50%`).
  - **Tầng 2 (`315102`):** Gây `1.0 * Attack` (`physical`, `lifesteal = 50%`).
  - **Tầng 3 (`315103`):** Đặt SceneItem `315104` tại vị trí mục tiêu, sau `400 ms` nổ bán kính `144 px` gây `2.0 * Attack` (`physical`, `lifesteal = 50%`).

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `315100`
- **Thông số:** `CoolTime = FireRateMS (500ms)`, `MpCost = 0`, `FlyRange = 580 px`, `LifeTime = 700 ms`, `speed_multiplier = 1.5` (`Speed ≈ 1243 px/s`), `through_walls = True`.
- **Cơ chế:** Bắn 1 mũi tên `physical`, `basic = True`, sát thương `1.5 * Attack`. Trúng địch tích ấn ký và tăng `30%` tốc chạy cho Legolas.

### Chiêu E — `315201` (Sâm Lâm Chi Thỉ)
- **Thông số:** Tối đa **3 tích trữ** (`e_count = 3`), nạp `6000 ms/tích trữ`, `CoolTime` giữa 2 lần dùng `1000 ms`, `MpCost = 0`, `FlyRange = 600 px`, `LifeTime = 600 ms` (`Speed = 1000 px/s`), `through_walls = True`, **xuyên mọi địch trên đường bay**.
- **Cơ chế:**
  - Gây `2.01 * Attack` (`physical`) + kích nổ Ấn Ký (`_detonate`).
  - Nếu mục tiêu chưa có `315203` (Ấn ký Sâm Lâm Chi Thỉ - `5000ms`) → gắn `315203`.
  - Nếu mục tiêu đã có `315203` → xóa `315203` và **đẩy lùi mục tiêu `72 px`** ra xa hướng bắn (`Speed = 720`, `MoveType = 3`, chặn tường).

### Chiêu Space — `315301` (Sâm Lâm Chi Nộ)
- **Thông số:** `CoolTime = 25000 ms`, `MpCost = 0`, `FlyRange = 600 px`, `LifeTime = 700 ms` (`Speed ≈ 857 px/s`), `through_walls = True`.
- **Cơ chế:**
  - Trúng địch đầu tiên: gây `4.37 * Attack` (`physical`) + kích nổ Ấn Ký (`_detonate`).
  - Đặt SceneItem `315303` (`200ms`) tại điểm trúng → chuyển thành pháp trận `315304` (`2000ms`): tại `0, 750, 1500ms` gắn `315305` (Trói chân không thể di chuyển, `750ms`) lên mọi địch trong bán kính `144 px`.

### Chiêu R — `315401` (Mưa Tên)
- **Thông số:** `CoolTime = 10000 ms`, `MpCost = 0`, `Range = 600 px`, `Ready = 200 ms`, bán kính `144 px`.
- **Cơ chế:**
  - Gồng `200 ms` (khóa hành động, gắn `315411`). Hết `200 ms`: kích nổ Ấn Ký mọi địch trong `144 px` quanh `dest` và đặt `315402` (`500ms`).
  - Sau `500 ms`: chuyển thành `315403` (Mưa Tên `3000ms`), mỗi `750 ms` (4 nhịp: `750, 1500, 2250, 3000 ms`) gây `0.75 * Attack` (`physical`, `periodic=True`) + gắn `315405` (Làm chậm `-50%` trong `750ms`) + kích nổ Ấn Ký trong `144 px`.
