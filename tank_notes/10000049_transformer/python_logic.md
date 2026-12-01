# Transformer (`10000049`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000049`
- **Tên:** Transformer (`Đại Hoàng Phong` / `TransformerActions`)
- **Vai trò:** Pháp sư / Sát thương diện rộng / Phản ứng kỹ năng (`法师 新手 群伤`)
- **Hệ sát thương:** **Năng lượng (`energy`)** cho toàn bộ đòn đánh, kỹ năng và phản ứng.
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho mọi skill `324100`, `324201`, `324301`, `324401`). `TankTemplate` Go đặt `MP: 100`.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `2600` | |
| Công Vật Lý (`iAttack`) | `107` | |
| Xuyên Vật Lý (`iCentesis`) | `18` | |
| Giáp Vật Lý (`iArmor`) | `159` | |
| Công Năng Lượng (`iEgAtk`) | `264` | Chỉ số scale chính |
| Xuyên Năng Lượng (`iEgCtsis`) | `29` | |
| Giáp Năng Lượng (`iEgArmor`) | `159` | |
| Tốc chạy (`iSpeed`) | `170` | |
| Tốc bắn (`iFireInterv`) | `1000 ms` | |
| Tầm bắn (`nFireRange`) | `480 px` | |

### Bảng ID Kỹ năng (`SLOTS`)

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `324100` (Cơ Quan Pháo) | Đạn năng lượng `1.0x` |
| `1` (E) | `324201` (Điện Từ Xung Kích Đạn) | Gồng `100ms`, nổ `144px` `2.12x` + chậm `50%` + dấu ấn `324203` |
| `2` (Space) | `324301` (Tụ Năng Quang Thúc Pháo) | Gồng `100ms`, đặt tia `1s` -> nổ `192px` `2.5x + 15% MaxHP` + choáng `0.5s` |
| `3` (Bị động) | `324101` (Thương Pháo Chuyên Gia) | Chiêu trúng địch tăng xuyên giáp NL & tốc chạy (3 tầng) |
| `10` (R) | `324401` (Hấp Năng Kích Quang Pháo) | 2 tích trữ, gồng `100ms`, bắn xuyên `1.92x` + dấu ấn `324402` + giảm CD E/R |

---

## 2. Bị động / Nội tại chính & Cơ chế Phản ứng E↔R

### Nội tại: Thương Pháo Chuyên Gia (`324101`)
- **Khởi tạo (`on_spawn`):** Gắn `324101`.
- **Cơ chế (`_passive`):** Mỗi khi kỹ năng (`E`, `Space`, `R`) trúng địch, bản thân nhận `324111` (Xuyên `10%` EnergyDef/tầng, tối đa 3 tầng, `5000 ms`) và `324112` (`+10%` tốc chạy/tầng, tối đa 3 tầng, `5000 ms`).

### Phản ứng E↔R (`_reaction`)
- Nếu **E (`324201`)** trúng địch đang có dấu ấn R `324402` (`1000ms`), hoặc **R (`324401`)** trúng địch đang có dấu ấn E `324203` (`2000ms`):
  - Gỡ dấu ấn cũ (`324402` hoặc `324203`).
  - Gây thêm **`15% * target.MaxHP`** (`energy`).
  - Gắn **`324411` (Choáng `1000 ms`)** và **`324413` (Tăng `50%` sát thương từ Space `324301` trong `3000 ms`)**.

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `324100`
- **Thông số:** `CoolTime = FireRateMS (1000ms)`, `MpCost = 0`, `FlyRange = 480 px`, `LifeTime = 850 ms` (`Speed ≈ 565 px/s`).
- **Cơ chế:** Bắn đạn `energy`, `basic = True`, `1.0 * EnergyAtk`.

### Chiêu E — `324201` (Điện Từ Xung Kích Đạn)
- **Thông số:** `CoolTime = 8000 ms`, `MpCost = 0`, `Ready = 100 ms`, `FlyRange = 720 px`, `LifeTime = 700 ms` (`Speed ≈ 1029 px/s`), `through_walls = True`.
- **Cơ chế:** Gồng `100 ms` (đứng yên), bắn đạn `324201`. Khi trúng địch đầu tiên → nổ bán kính `144 px` gây `2.12 * EnergyAtk` (`energy`), gắn `324202` (-50% tốc chạy `2000ms`) + `324203` (Dấu ấn Điện Từ `2000ms`), kích hoạt phản ứng E↔R nếu có `324402`, và cộng tầng nội tại `324111/324112`.

### Chiêu Space — `324301` (Tụ Năng Quang Thúc Pháo)
- **Thông số:** `CoolTime = 20000 ms`, `MpCost = 0`, `Range = 960 px`, `Ready = 100 ms`, `Delay = 1000 ms`, bán kính `192 px`.
- **Cơ chế:**
  - Gồng `100 ms` (đứng yên), sau đó đặt SceneItem `324301` tại `dest` trong `1000 ms`.
  - Sau `1000 ms` (`transformer_beam`): xóa `324301`, nổ bán kính `192 px` gây `2.5 * EnergyAtk + 15% * target.MaxHP` (`energy`; nhân **`1.5x`** nếu mục tiêu đang có `324413`), gắn `324313` (Choáng `500 ms`) và cộng tầng nội tại `324111/324112`.

### Chiêu R — `324401` (Hấp Năng Kích Quang Pháo)
- **Thông số:** Tối đa **2 tích trữ** (`r_count = 2`), nạp `6000 ms/tích trữ`, `CoolTime` giữa 2 lần dùng `3000 ms`, `MpCost = 0`, `Ready = 100 ms`, `FlyRange = 720 px`, `LifeTime = 700 ms` (`Speed ≈ 1029 px/s`), `through_walls = True`, **xuyên mục tiêu**.
- **Cơ chế:**
  - Gồng `100 ms` (đứng yên), bắn tia xuyên rộng `84 px` gây `1.92 * EnergyAtk` (`energy`).
  - Mỗi địch trúng tia: gắn `324402` (`1000ms`), `324403` (`400ms`), `324404` (-50% tốc chạy `2000ms`), kích hoạt phản ứng E↔R nếu có `324203`, **giảm `1200 ms` hồi chiêu E**, **giảm `900 ms` thời gian nạp R**, và cộng tầng nội tại `324111/324112`.
