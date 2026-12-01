# Shadowblade (`10000108` — `ShadowbladeActions`) — Phân Tích Logic Python & Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID:** `10000108`
- **Python class:** `ShadowbladeActions` (`BangBang_Offline/server/shadowblade_actions.py`)
- **Nhóm skill:** `383xxx` (`SLOTS = {0: 383100, 1: 383201, 2: 383301, 10: 383401}`)
- **Chỉ số Go (`server_game/game/tank_stats.go`):**
  - `HP`: `2494`
  - `Armor`: `132`
  - `Attack`: `107`
  - `Pierce`: `18`
  - `EnergyDef`: `143`
  - `EnergyAtk`: `277`
  - `EnergyPen`: `59`
  - `FireRateMS`: `900`
  - `MoveSpeed`: `180`
  - `MP`: `100`
  - `Range`: `408`

---

## 2. Nội tại (`383101..383107`) — Năng Lượng Ảnh & Hạ Gục
1. **Năng lượng (`MP 0..100`):**
   - Khởi tạo `MP = 100`, giảm `5 MP` mỗi giây.
   - Tăng sát thương kỹ năng & tốc chạy theo hệ số `factor = 1 + 0.05 * (MP // 10)` (tối đa `1.5x` ở `100 MP`).
   - Đánh thường trúng hồi `+5 MP`; đòn E cường hóa trúng hồi `+10 MP`; đứng trong trường Space hồi `+5 MP` mỗi `250ms`.
2. **Hạ gục / Hỗ trợ (`on_target_death`):**
   - Hạ gục: hồi `15% MaxHP`, `+15 MP`, giảm `15%` hồi chiêu còn lại của `Space`, `R` và `E` charge.
   - Hỗ trợ (`5000ms`): hồi `5% MaxHP`, `+5 MP`, giảm `5%` hồi chiêu còn lại.

---

## 3. Chi tiết từng chiêu thức

### Đánh thường (`slot 0` — `383100` / Cường hóa `383211`)
- **Hồi chiêu:** `FireRateMS` (`900ms`).
- **Dạng thường (`383100`):** Bắn đạn năng lượng `1.0 * factor * EnergyAtk`, tầm `408px`, trúng hồi `+5 MP`.
- **Dạng cường hóa (`383211`, từ E):** Bắn đạn xuyên tường tầm `480px`, trúng nổ `96px` gây `1.97 * factor * EnergyAtk` (`basic=True`, hút máu `25%`) + gắn `383212`, `383213` + hồi `+10 MP`, có thể nảy tối đa `3` lần (`383221`, tầm `300px`, sát thương nhân `0.75^index`).

### Chiêu E (`slot 1` — `383201`) — Ảnh Bộ Tích Trữ
- **Cơ chế tích trữ:** Tối đa `2` lần (`e_count = 2`), hồi 1 lần `8000ms`, hồi chiêu giữa 2 lần `3000ms`.
- **Hiệu ứng:**
  - Tụ lực `100ms` (`ready=1`), dịch chuyển tức thời (`240px`, `MoveType: 5`).
  - Nhận `383201`, `383203` (cường hóa đánh thường sang `383211`), `383204`, `383205`.

### Chiêu Space (`slot 2` — `383301`) — Ảnh Vực
- **Hồi chiêu:** `25000ms`, tầm tối đa `720px`.
- **Hiệu ứng:**
  - Tụ lực `500ms` (`ready=1`, miễn khống chế & sát thương, `383312..383314`, vật thể `383311`), sau đó lướt `960px/s` (`MoveType: 3`, `383302..383305`) tới đích.
  - Khi đáp đất: nổ `383311` bán kính `216px` gây `3.19 * factor * EnergyAtk`, tạo trường `383331` (`3000ms`), mỗi `250ms` gây `0.18 * factor * EnergyAtk` trong `216px` + gắn `383342`, `383343`, và hồi `+5 MP` + `383345` nếu Shadowblade đứng trong trường.

### Chiêu R (`slot 10` — `383401`) — Xiềng Xích Bóng Tối
- **Hồi chiêu:** `10000ms`, bán kính `216px`.
- **Hiệu ứng:**
  - Gây `1.5 * factor * EnergyAtk` sát thương năng lượng, gắn liên kết `383403..383405` (`3000ms`, mỗi `1000ms` gây `0.5 * factor * EnergyAtk`, đứt & kéo lại nếu vượt quá `300px`).
  - Nhận `383406` và `383402` (miễn đánh thường & hồi máu).

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Skin / Model (`a/c/`):** Không tìm thấy thư mục/file riêng cho Shadowblade (`10000108`) trong `server/public/godot/a/c/`.
- **Âm thanh (`a/m/`):** Không tìm thấy file `.mp3` mang tên `shadowblade` / `shadow` / `10000108` trong `server/public/godot/a/m/`.
