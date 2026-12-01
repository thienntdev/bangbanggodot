# Đặc tả Logic Python: Điêu Thuyền (`10000074`)

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000074`
- **Tên:** Điêu Thuyền (`貂蝉` / `diaochan`)
- **Python class:** `DiaoChanActions` ([diaochan_actions.py](file:///e:/Thien_Personal/bangbanggodot/BangBang_Offline/server/diaochan_actions.py))
- **Vai trò:** Pháp sư / Mê hoặc / Sát thương diện rộng (`法师 魅惑 群伤`)
- **Hệ sát thương:** **Năng lượng (`energy`)** cho Đánh thường (`348100`), Hoa E (`348211`), Quạt Space (`348301`/`348311`), Tim R (`348401`); riêng nổ tích đủ 4 dấu ấn gây **Sát thương chuẩn (`true`)**.
- **Hệ tài nguyên / Mana:** **Không tiêu hao Mana khi tung chiêu** (`MpCost = 0`; `MP = 100` là thông số nền).

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1)

| Thuộc tính | Giá trị Lv1 |
|---|---|
| HP | `3125` |
| Công Vật lý (`iAttack`) | `107` |
| Xuyên Vật lý (`iCentesis`) | `18` |
| Giáp Vật lý (`iArmor`) | `162` |
| Công Năng lượng (`iEgAtk`) | `282` |
| Xuyên Năng lượng (`iEgCtsis`) | `30` |
| Giáp Năng lượng (`iEgArmor`) | `179` |
| Tốc bắn (`iFireInterv`) | `900 ms` |
| Tốc chạy (`iSpeed`) | `165` |
| Tầm bắn (`nFireRange`) | `480 px` |

### Bảng kỹ năng & Skin

| Slot | Skill ID | Tên / Ghi chú |
|---|---|---|
| `0` (Đánh thường) | `348100 (Đoạt Mệnh Hoa Biện)` | Đạn năng lượng, tích dấu ấn |
| `1` (E) | `348201 (Thiên Nữ Tán Hoa)` + `348211 (Hoa Biện)` | Lướt bất tử 1s + thả 4 hoa tự động |
| `2` (Space) | `348301` → `348311 (Kinh Hồng Phiên Vũ)` | Tích trữ 3 lượt, ném 3 quạt đi và bay về |
| `3` (Passive) | `348101 (Loạn Thế Giai Nhân)` | Dấu ấn 4 tầng + 25% hút máu phép |
| `10` (R) | `348401 (Khuynh Quốc Khuynh Thành)` | Tim xuyên tường gây mê hoặc kéo địch lại gần |

- **External / Skin IDs:** `563` (base), `564` (`2907411`), `565` (`2907412`), `10634` (`2907413`), `10635` (`2907414`), `19701` (`2907415`, bộ hiệu ứng riêng `648xxx`).

---

## 2. Bị động — `348101 (Loạn Thế Giai Nhân)`

- **Khởi tạo (`on_spawn`):** Gắn `348101 (Nội tại Loạn Thế Giai Nhân)` và `348102 (+25% Hút máu kỹ năng)`.
- **Dấu ấn Hoa (`348111..348114`, `4000 ms`):**
  - Mọi đòn đánh thường (`348100`) và chiêu (hoa E `348211`, quạt đi `348301`, quạt về `348311`, tim R `348401`) khi trúng địch đều gây `25%` hút máu và cộng 1 tầng dấu ấn:
    - Tầng 1–4: gắn lần lượt `348111 (Tầng 1)` → `348112 (Tầng 2)` → `348113 (Tầng 3)` → `348114 (Tầng 4)`.
    - Khi mục tiêu đang có **4 tầng (`348114`)** và trúng thêm 1 đòn nữa: xóa hết `348111..348114`, gắn `348122 (Hiệu ứng nổ 375ms)` và **nổ bán kính `192 px`** gây `1.0 * EnergyAtk` **sát thương chuẩn (`true`)** (`25%` hút máu) + trói chân `348123 (Trói chân 500ms)` lên toàn bộ địch trong vùng nổ.

---

## 3. Chi tiết từng kỹ năng

### 3.1. Đánh thường — `348100 (Đoạt Mệnh Hoa Biện)`
- **Slot:** `0`, **Hồi chiêu:** `fire_interval(now)` (`900 ms`)
- **Đạn:** `FlyRange = 480 px`, `LifeTime = 850 ms` (`Speed ≈ 565 px/s`), `1.0 * EnergyAtk` (`energy`, `basic=True`), tích 1 dấu ấn.

### 3.2. Chiêu E — `348201 (Thiên Nữ Tán Hoa)`
- **Hồi chiêu:** `6000 ms`, gồng `100 ms` (`ready=1`), khóa hành động trong lúc gồng và lướt.
- **Lướt:** `360 px`, tốc độ `960 px/s` (`MoveType = 3`).
- **Buff nhận được:** `348202 (Bất tử 1000ms)`, `348203`, `348204 (Xuyên vật cản 2000ms)`, `348205 (+25% Tốc chạy 2000ms)`, `348211 (Hiệu ứng lướt 1000ms)`.
- **4 Bông Hoa (`348211`, `diao_flowers`):** Sau `200 ms`, cứ mỗi `150 ms` (`200, 350, 500, 650 ms`) bắn 1 hoa tìm mục tiêu địch gần nhất trong `336 px` (hoa đầu) / `480 px` (các hoa sau): `0.5 * EnergyAtk` (`energy`, `25%` hút máu, xuyên tường), gắn `348313 (Hiệu ứng trúng 400ms)` + tích dấu ấn.

### 3.3. Chiêu Space — `348301` → `348311 (Kinh Hồng Phiên Vũ)`
- **Tích trữ:** Tối đa **3** lượt (`space_count = 3`), hồi 1 lượt mỗi `8000 ms`, giãn cách dùng `3000 ms`.
- **Gồng `100 ms`:** Gắn `348321 (Miễn khống chế 2000ms)`.
- **Ném 3 Quạt đi (`348301`):** 3 góc `-15°, 0°, +15°`, tầm `480 px`, `Speed = 600 px/s`, **xuyên tường & xuyên mục tiêu** (`Piercing = True, ThroughWalls = True`), gây `0.6 * EnergyAtk` (`energy`).
- **3 Quạt bay về (`348311`):** Khi hết tầm `480 px`, cả 3 quạt quay ngược về vị trí hiện tại của Điêu Thuyền (`Speed = 240 * (1 + SpeedBonus)`), xuyên tường & xuyên mục tiêu, gây `1.8 * EnergyAtk` (`energy`).
- **Hiệu ứng khi quạt trúng địch (cả đi và về):** Gắn `348313`, tích dấu ấn, và **giảm 30% hồi chiêu còn lại (`* 0.7`) cho cả E (slot 1) và R (slot 10)**.

### 3.4. Chiêu R — `348401 (Khuynh Quốc Khuynh Thành)`
- **Hồi chiêu:** `8000 ms`, gồng `100 ms`.
- **Đạn:** `FlyRange = 480 px`, `LifeTime = 800 ms` (`Speed = 600 px/s`), **xuyên tường**, gây `1.52 * EnergyAtk` (`energy`, `25%` hút máu) + tích dấu ấn.
- **Mê hoặc (`_charm`, `1000 ms`):** Gắn `348402 (Mê hoặc 1000ms)`, `348403 (Làm chậm 50% trong 1500ms)`, `348404` và kéo mục tiêu tiến chậm về phía Điêu Thuyền (tốc độ `50%` của mục tiêu, dừng ở khoảng cách `72 px`).
