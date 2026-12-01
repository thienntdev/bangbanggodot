# Hikari (`10000107` — `HikariActions`) — Phân Tích Logic Python & Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID:** `10000107`
- **Python class:** `HikariActions` (`BangBang_Offline/server/hikari_actions.py`)
- **Nhóm skill:** `382xxx` (`SLOTS = {0: 382100, 1: 382201, 2: 382301, 10: 382401}`)
- **Chỉ số Go (`server_game/game/tank_stats.go`):**
  - `HP`: `2600`
  - `Armor`: `173`
  - `Attack`: `107`
  - `Pierce`: `18`
  - `EnergyDef`: `161`
  - `EnergyAtk`: `234`
  - `EnergyPen`: `31`
  - `FireRateMS`: `950`
  - `MoveSpeed`: `170`
  - `MP`: `100`
  - `Range`: `480`

---

## 2. Nội tại (`382101`, `382102`) — Dấu Ấn Gió & Cổ Vũ
1. **Dấu Ấn Gió (`382111`, `382112`, `382113` — `2000ms`, tối đa `3` stack):**
   - Mỗi lần kỹ năng của Hikari (`E`, `Space`, `R`) gây sát thương lên kẻ địch đều gắn/tăng cộng dồn `382111..382113` (`-10%` mỗi stack).
2. **Cổ Vũ (`_inspire` — `382121`, `382122`, `382123`):**
   - Khi tung `E`, `Space`, hoặc `R`: bản thân nhận `382122` (`830ms`) & `382123` (`+50%` tốc chạy `2000ms`), đồng minh trong bán kính `432px` nhận `382121` (`500ms`).

---

## 3. Chi tiết từng chiêu thức

### Đánh thường (`slot 0` — `382100`)
- **Hồi chiêu:** `FireRateMS` (`950ms`).
- **Hiệu ứng:** Bắn đạn năng lượng `1.0 * EnergyAtk`, tầm `480px`, `basic=True`.

### Chiêu E (`slot 1` — `382201`) — Bùa Gió Tích Trữ
- **Cơ chế tích trữ:** Tối đa `2` lần (`e_count = 2`), hồi 1 lần `6000ms`, hồi chiêu giữa 2 lần `3000ms`.
- **Hiệu ứng:**
  - Bắn đạn xuyên tường (`through_walls=True`) tầm `600px`.
  - Khi trúng mục tiêu: tạo vật thể `382201` (`380ms`), nổ bán kính `168px` gây `1.0 * EnergyAtk` sát thương năng lượng + `5%` máu đã mất sát thương chuẩn, gắn `382213`, `382214` (`1500ms`) và dấu ấn `382111..382113`.

### Chiêu Space (`slot 2` — `382301`) — Thánh Điện 3 Nhịp
- **Hồi chiêu:** `30000ms`, tụ lực `1000ms` (`ready=1`, gắn `382321` lên địch trong `432px`, `382322` lên bản thân).
- **Hiệu ứng:**
  - Sau `1000ms` mở Thánh Điện (`382301..382304`), phát `3` nhịp xung (`1000ms`, `2500ms`, `4000ms`) trong bán kính `432px`:
    - **Đồng minh:** Giải khống chế (`cleanse`) + `382121` + hồi `10% MaxHP` (nhịp 1) / `5% MaxHP` (nhịp 2, 3).
    - **Kẻ địch:** Gây `10%` (nhịp 1) / `5%` (nhịp 2, 3) máu đã mất sát thương chuẩn, kéo vào tâm `120px` (`360px/s`, `MoveType: 1`), gắn `382111..382113` và `382605..382608`.
  - Kết thúc ở nhịp 3 nhận `382331` (`550ms`).

### Chiêu R (`slot 10` — `382401`) — Con Mắt Phán Xét
- **Hồi chiêu:** `8000ms`, tầm tối đa `600px`.
- **Hiệu ứng:**
  - Đặt `382401` (`750ms`) tại điểm chỉ định; sau `750ms` nổ `382402` (`550ms`) bán kính `168px` gây `1.0 * EnergyAtk` sát thương năng lượng + gắn `382412` (`4600ms`) và dấu ấn `382111..382113`.
  - `382412` kích hoạt định kỳ mỗi `1500ms` (x3 lần) gây `5%` máu đã mất + làm chậm `382422`.

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Skin / Model (`a/c/`):** Không tìm thấy thư mục/file riêng cho Hikari (`10000107`) trong `server/public/godot/a/c/`.
- **Âm thanh (`a/m/`):** Không tìm thấy file `.mp3` mang tên `hikari` hoặc `10000107` trong `server/public/godot/a/m/`.
