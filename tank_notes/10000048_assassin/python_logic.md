# Sát Thủ (`10000048`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000048`
- **Tên:** Sát Thủ (`Ám Ảnh Thứ Khách` / `AssassinActions`)
- **Vai trò:** Sát thủ / Ẩn thân / Đột kích (`刺客 隐身 突袭`)
- **Hệ sát thương:** **Vật lý (`physical`)** cho toàn bộ đòn đánh, Space2 và R; riêng vụ nổ kết thúc dấu ấn R sau `3s` gây `20%` máu đã mất của mục tiêu dưới dạng **Sát thương chuẩn (`true`)**.
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho mọi skill `322100`, `322201`, `322301`, `322401`). `TankTemplate` Go đặt `MP: 100`.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `2175` | |
| Công Vật Lý (`iAttack`) | `273` | Chỉ số scale chính |
| Xuyên Vật Lý (`iCentesis`) | `49` | |
| Giáp Vật Lý (`iArmor`) | `161` | |
| Công Năng Lượng (`iEgAtk`) | `107` | |
| Xuyên Năng Lượng (`iEgCtsis`) | `18` | |
| Giáp Năng Lượng (`iEgArmor`) | `161` | |
| Tốc chạy (`iSpeed`) | `170` | |
| Tốc bắn (`iFireInterv`) | `1000 ms` | |
| Tầm bắn (`nFireRange`) | `408 px` | |

### Bảng ID Kỹ năng (`SLOTS`)

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `322100` (Phi Đao) | Đạn vật lý `1.0x`, chí mạng `1.5x` sau khi rời tàng hình E |
| `1` (E) | `322201` (Tứ Cơ Nhi Động) | Tàng hình `12s` + `+25%` tốc chạy; rời tàng hình nhận buff bạo kích `1.5x` & giảm `25%` sát thương |
| `2` (Space) | `322301` -> Recast `322311` | 3 tích trữ, lộn `240px` + tàng hình `0.5s` -> Recast đâm xuyên `1.8x` |
| `3` (Bị động) | `322101` (Ám Ảnh Đấu Bồng) | Cô lập `+25%` sát thương; hạ gục reset CD E & R + `+200%` tốc chạy `2s` |
| `10` (R) | `322401` (Ám Sát Thủ Nỗ) | Gồng `100ms`, bắn xuyên `1.25x` + gắn dấu ấn `3s` |

---

## 2. Bị động / Nội tại chính: Ám Ảnh Đấu Bồng (`322101`..`322103`)

- **Khởi tạo (`on_spawn`):** Gắn `322102`, `322103`.
- **Cô lập (`322101`):** Khi không có đồng minh còn sống trong bán kính `300 px` → nhận `322101`, tăng **`+25%`** sát thương gây ra (`multiplier = 1.25`).
- **Hạ gục tướng địch (`_deal` khi `target` chết):**
  - **Làm mới ngay hồi chiêu E (`slot 1`) và R (`slot 10`)**.
  - Nhận `322113` (**`+200%`** tốc chạy trong `2000 ms`).

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `322100` (Phi Đao)
- **Thông số:** `CoolTime = FireRateMS (1000ms)`, `MpCost = 0`, `FlyRange = 408 px`, `LifeTime = 700 ms` (`Speed ≈ 583 px/s`).
- **Cơ chế:**
  - Phá tàng hình E/Space (`_reveal`).
  - Sát thương cơ bản `1.0 * Attack` (`physical`). Nếu có `322212` (rời tàng hình E) → nhân **`1.5x`** (`critical = True`).
  - Nếu mục tiêu đang có dấu ấn R (`322404`): sát thương tăng `+25%`; đòn kích hoạt đầu tiên hồi `1.5 * Attack` máu (`322422`) và làm choáng mục tiêu `322431` (`1000 ms`).

### Chiêu E — `322201` (Tứ Cơ Nhi Động)
- **Thông số:** `CoolTime = 10000 ms`, `MpCost = 0`, thời lượng tàng hình `12000 ms`.
- **Cơ chế:**
  - Gắn `322201` (Tàng hình `12s`), `322202` (`750ms`), `322203` (`+25%` tốc chạy `12s`), `322204` (mỗi `1000ms` cảnh báo `305221` cho địch trong `600 px`).
  - Khi kết thúc hoặc phá tàng hình (bởi đánh thường, Space2 hoặc R): gắn `322211` (+50% tốc đánh `3s`), `322212` (đánh thường & Space2 chí mạng `1.5x` trong `5s`), `322213` (`5s`), `322214` (giảm `25%` sát thương nhận trong `3s`).

### Chiêu Space — `322301` -> Recast `322311`
- **Thông số:** Tối đa **3 tích trữ** (`space_count = 3`), nạp `6000 ms/tích trữ`, `CoolTime = 1000 ms`, `MpCost = 0`.
- **Space 1 (`322301`):** Lộn `240 px` (`Speed = 720`, `MoveType = 4`), tàng hình `500 ms` (`322303`), gắn `322304..322307` (`1000ms`) và `322302` (`3000 ms` — mở Recast `322311` qua `1579`).
- **Space 2 (`322311` — Recast):** Phá tàng hình, lao tới mục tiêu trong `300 px` rồi đâm xuyên thêm `240 px` (`Speed = 720`, `MoveType = 3 -> 4`), gây `1.8 * Attack` (`physical`, `+25%` mỗi stack `322322` tối đa 2 stack, và `1.5x` nếu có `322212`), gắn `322322` + `322323` (`3000ms`).

### Chiêu R — `322401` (Ám Sát Thủ Nỗ)
- **Thông số:** `CoolTime = 8000 ms`, `MpCost = 0`, `Ready = 100 ms`, `FlyRange = 480 px`, `LifeTime = 500 ms` (`Speed = 960 px/s`), `through_walls = True`, **xuyên mục tiêu**.
- **Cơ chế:**
  - Phá tàng hình, gồng `100 ms` (`ready = 1`), bắn phi tiêu xuyên gây `1.25 * Attack` (`physical`) và gắn `322402..322409` (`3000 ms`: làm chậm `-50%`, giảm `50%` hồi máu, tăng `+25%` sát thương đánh thường/Space2).
  - Sau `3000 ms` (`assassin_mark_end`): nổ dấu ấn `322412` gây `20% * (MaxHP - HP)` sát thương chuẩn (`true`).
