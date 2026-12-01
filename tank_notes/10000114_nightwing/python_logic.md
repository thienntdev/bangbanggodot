# Night Wing (`10000114` — `NightWingActions`) — Phân Tích Logic Python & Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID:** `10000114`
- **Python class:** `NightWingActions` (`BangBang_Offline/server/nightwing_actions.py`)
- **Nhóm skill:** `390xxx` (`SLOTS = {0: 390100, 1: 390201, 2: 390301, 10: 390401}`)
- **Chỉ số Go (`server_game/game/tank_stats.go`):**
  - `HP`: `2258`
  - `Armor`: `153`
  - `Attack`: `245`
  - `Pierce`: `47`
  - `EnergyDef`: `158`
  - `EnergyAtk`: `112`
  - `EnergyPen`: `18`
  - `FireRateMS`: `800`
  - `MoveSpeed`: `170`
  - `MP`: `100`
  - `Range`: `408`

---

## 2. Nội tại (`390101..390104`) — Năng Lượng, Sát Thương Gần & Vết Thương
1. **Năng lượng (`MP 0..100`):**
   - Khởi tạo `100 MP`, hồi `+10 MP` mỗi `3000ms`.
2. **Sát thương theo cự ly (`_hit`):**
   - Nhân hệ số `1 + max(0, 1 - dist / 408)` (tối đa `2x` ở cự ly gần).
3. **Dấu ấn & Vết Thương (`390111..390117`):**
   - Tích lũy `1..4` stack (`390111..390114`) khi đánh trúng (+`5 MP`). Đủ `5` stack kích hoạt Vết Thương `390115`, `390117` (`3000ms`), gây sát thương theo thời gian (`0.5 * Attack`/s) và sát thương chuẩn khi mục tiêu di chuyển.
4. **Né đòn (`block_hit`):**
   - `25%` xác suất né đòn (cooldown nội tại `500ms`), kích hoạt `390131`.

---

## 3. Chi tiết từng chiêu thức

### Đánh thường (`slot 0` — `390100` / Cường hóa `390221`)
- **Hồi chiêu:** `FireRateMS` (`800ms`), `0 MP`.
- **Dạng thường (`390100`):** Bắn đạn vật lý `0.5 * Attack * factor`, tầm `408px`, `basic=True`.
- **Dạng cường hóa (`390221`, từ E):** Bắn đạn vật lý `0.75 * Attack * factor`, gắn `390222` (câm lặng `1500ms`) & `390223` (`-50%` tốc chạy `1500ms`), hồi `+25 MP`.

### Chiêu E (`slot 1` — `390201`) — Ẩn Thân Tốc Độ
- **Hồi chiêu:** `8000ms`, tiêu hao `15 MP`.
- **Hiệu ứng:**
  - Vào tàng hình `390201` (`6000ms`), tăng tốc `390202` (`+50%`, `6000ms`), `390203`, và cường hóa đánh thường `390204` (`390221`).

### Chiêu Space (`slot 2` — `390301`) — Bóng Ma Truy Kích
- **Hồi chiêu:** `25000ms`, tiêu hao `60 MP`, tầm `480px`.
- **Hiệu ứng:**
  - Tụ lực `100ms` (`ready=1`), gắn `390305` lên mục tiêu, nhận `390301..390304` (`3000ms`).
  - Phóng `12` phi tiêu tầm nhiệt `390311` mỗi `250ms` (trong `3000ms`), mỗi phi tiêu gây `0.5 * Attack * factor` và hồi `0.25 * Attack` máu.

### Chiêu R (`slot 10` — `390401`) — 3 Phi Tiêu Quay Về
- **Cơ chế tích trữ:** Tối đa `2` lần (`r_count = 2`), hồi 1 lần `8000ms`, hồi chiêu giữa 2 lần `4000ms`, tiêu hao `25 MP`.
- **Hiệu ứng:**
  - Tụ lực `100ms` (`ready=1`), phóng `3` phi tiêu (`0°, ±30°`) tầm `408px` xuyên tường gây `0.15 * Attack * factor` (`390401`), gắn `390413`, sau đó bay quay về `390411` (`0.3 * Attack * factor`, giảm `10%` hồi chiêu còn lại của E nếu trúng).

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Skin / Model (`a/c/`):** Không tìm thấy thư mục/file riêng cho Night Wing (`10000114`) trong `server/public/godot/a/c/`.
- **Âm thanh (`a/m/`):** Không tìm thấy file `.mp3` mang tên `nightwing` / `night` / `10000114` trong `server/public/godot/a/m/`.
