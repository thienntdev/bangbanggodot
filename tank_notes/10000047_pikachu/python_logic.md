# Pikachu (`10000047`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000047`
- **Tên:** Pikachu (`Bỉ Tạp` / `PikachuActions`)
- **Vai trò:** Pháp sư / Sát thương diện rộng / Khống chế (`法师 群伤 控制`)
- **Hệ sát thương:** **Năng lượng (`energy`)** cho toàn bộ đòn đánh, kỹ năng và kích nổ ấn ký.
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho mọi skill `321100`, `321201`, `321301`, `321401`). `TankTemplate` Go đặt `MP: 100`.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `2950` | |
| Công Vật Lý (`iAttack`) | `107` | |
| Xuyên Vật Lý (`iCentesis`) | `18` | |
| Giáp Vật Lý (`iArmor`) | `174` | |
| Công Năng Lượng (`iEgAtk`) | `268` | Chỉ số scale chính |
| Xuyên Năng Lượng (`iEgCtsis`) | `28` | |
| Giáp Năng Lượng (`iEgArmor`) | `174` | |
| Tốc chạy (`iSpeed`) | `165` | |
| Tốc bắn (`iFireInterv`) | `1000 ms` | |
| Tầm bắn (`nFireRange`) | `480 px` | |

### Bảng ID Kỹ năng (`SLOTS`)

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `321100` (Tinh Linh Cầu) | Đạn năng lượng `1.0x`, tích 1 tầng ấn ký |
| `1` (E) | `321201` (Điện Quang Hỏa Thạch) | Gồng `150ms` lướt `360px`, chạm địch gây `1.85x` + 2 tầng ấn ký |
| `2` (Space) | `321301` (Thập Vạn Phục Đặc) | Aura `5s` (`-50%` sát thương nhận), mỗi `0.5s` giật `240px` `0.75x` + 1 tầng ấn ký |
| `3` (Bị động) | `321101` (Điện Đạo Thể Ấn Ký) | Tích 5 tầng choáng `0.75s` + `10% MaxHP` + `+25%` sát thương nhận |
| `10` (R) | `321401` (Điện Cầu) | 2 tích trữ, gồng `150ms` bắn xuyên `1.55x` + chậm + `-1s` nạp R |

---

## 2. Bị động / Nội tại chính: Điện Đạo Thể Ấn Ký (`321101`, `MARKS = 321121..321124`)

- **Cơ chế (`_mark(target, count)`):**
  - Mọi đòn đánh thường (`+1`), E (`+2`), Space mỗi nhịp (`+1`), R (`+1`) khi trúng địch đều tích ấn ký và gắn `321102` (Lộ diện / Cấm tàng hình `4000 ms`).
  - Tầng `1..4`: gắn tuần tự `321121` → `321122` → `321123` → `321124` (`4000 ms`).
  - Lần thứ **5**: gỡ `321121..321124`, gây `10% * target.MaxHP` (`energy`), gắn `321111` (Choáng `750 ms`), `321113` (Tăng `25%` sát thương nhận `2000 ms`), `321114` (Giảm `50%` hồi máu & khiên nhận `2000 ms`), `321115` (`500 ms`).

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `321100` (Tinh Linh Cầu)
- **Thông số:** `CoolTime = FireRateMS (1000ms)`, `MpCost = 0`, `FlyRange = 480 px`, `LifeTime = 850 ms` (`Speed ≈ 565 px/s`).
- **Cơ chế:** Bắn đạn `energy`, `basic = True`, `1.0 * EnergyAtk`, trúng tích `1` tầng ấn ký.

### Chiêu E — `321201` (Điện Quang Hỏa Thạch)
- **Thông số:** `CoolTime = 8000 ms`, `MpCost = 0`, `Ready = 150 ms`, tầm lướt `360 px` tốc độ `720 px/s` (`500 ms`, `MoveType = 3`).
- **Cơ chế:**
  - Gồng `150 ms` (`ready = 1`), sau đó lướt `360 px` (`720 px/s`) và gắn 5 buff tăng tốc / bỏ qua va chạm (`321202`, `321203`, `321204`, `321205`, `321221`, kéo dài `4000 ms`).
  - Trong `4000 ms` (`electric_contact`), mỗi địch tiếp xúc trong bán kính `73 px` (mỗi mục tiêu 1 lần): chịu `1.85 * EnergyAtk` (`energy`), `321213` (Giảm `50%` sát thương gây ra trong `2000 ms`), và tích **`2` tầng** ấn ký.

### Chiêu Space — `321301` (Thập Vạn Phục Đặc)
- **Thông số:** `CoolTime = 25000 ms`, `MpCost = 0`, thời lượng **`5000 ms`**, bán kính `240 px`.
- **Cơ chế:**
  - Gắn `321301..321304` trong `5000 ms`: giảm `50%` sát thương nhận (`321302`), bỏ qua va chạm (`321303`), giảm `50%` hiệu lực CC (`321304`).
  - Mỗi `500 ms` (`10` nhịp trong `5000 ms`): giật sét bán kính `240 px` gây `0.75 * EnergyAtk` (`energy`, `lifesteal = 30%`, `periodic = True`) và tích **`1` tầng** ấn ký.

### Chiêu R — `321401` (Điện Cầu)
- **Thông số:** Tối đa **2 tích trữ** (`r_count = 2`), nạp `6000 ms/tích trữ`, `CoolTime` giữa 2 lần dùng `1000 ms`, `MpCost = 0`, `Ready = 150 ms`, `FlyRange = 600 px`, `LifeTime = 850 ms` (`Speed ≈ 706 px/s`), **xuyên mọi địch trên đường bay**.
- **Cơ chế:**
  - Gồng `150 ms` (`ready = 1`), bắn cầu sét xuyên `321401` gây `1.55 * EnergyAtk` (`energy`).
  - Mỗi địch trúng đạn: dính `321402` (Làm chậm `-50%` giảm dần trong `2000 ms`), tích **`1` tầng** ấn ký, và **giảm `1000 ms` thời gian nạp tích trữ R kế tiếp**.
