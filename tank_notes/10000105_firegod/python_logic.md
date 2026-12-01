# Hỏa Thần (`10000105` — `FireGodActions`) — Phân Tích Logic Python & Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID:** `10000105`
- **Python class:** `FireGodActions` (`BangBang_Offline/server/firegod_actions.py`)
- **Nhóm skill:** `380xxx` (`SLOTS = {0: 380100, 1: 380201, 2: 380301, 10: 380401}`)
- **Chỉ số Go (`server_game/game/tank_stats.go`):**
  - `HP`: `3004`
  - `Armor`: `159`
  - `Attack`: `107`
  - `Pierce`: `18`
  - `EnergyDef`: `164`
  - `EnergyAtk`: `255`
  - `EnergyPen`: `32`
  - `FireRateMS`: `1000`
  - `MoveSpeed`: `170`
  - `MP`: `100`
  - `Range`: `480`

---

## 2. Nội tại (`380101`, `380102`) — Thiêu Đốt & Vệt Dung Nham
1. **Thiêu Đốt (`380121..380125`):**
   - Kẻ địch trúng sát thương năng lượng từ chiêu thức (`E`, `Space`) hoặc bước vào vệt dung nham (`380144`, bán kính `72px`) sẽ bị gắn cộng dồn Thiêu Đốt (`1 -> 5` stack, tồn tại `3000ms`, làm mới mỗi lần trúng).
   - Mỗi `1000ms` gây `0.25 * EnergyAtk * stacks` sát thương chuẩn (`true`, `periodic=True`).
   - Đạt `5` stack gây hoảng loạn `380126` (`1000ms`), sau đó `380127` (`4000ms`).
   - Kẻ địch đang bị Thiêu Đốt khi bị hạ gục (`on_target_death`) sẽ tạo vụ nổ `380160 + stacks` sau `300ms`, bán kính `168px`, gây `EnergyAtk * (1 + 0.25 * (stacks - 1))` sát thương chuẩn.
2. **Vệt Dung Nham (`380111`, `380144`):**
   - Mỗi khi tung chiêu `E`, `Space`, hoặc `R`, Hỏa Thần để lại vệt dung nham trong `2000ms` (sinh vũng dung nham `380144` mỗi `300ms` khi di chuyển, mỗi vũng tồn tại `6000ms`).

---

## 3. Chi tiết từng chiêu thức

### Đánh thường (`slot 0` — `380100` / Cận chiến `380141..380143`)
- **Hồi chiêu:** `FireRateMS` (`1000ms`).
- **Dạng xa (`380100`):** Bắn đạn năng lượng `1.0 * EnergyAtk`, tầm `480px`.
- **Dạng cận chiến 3 nhịp (khi có `380402/380403/380404` từ R):**
  - Nhịp 1 (`380141`) & Nhịp 2 (`380142`): Hình nón `180°` bán kính `192px`.
  - Nhịp 3 (`380143`): Vòng tròn `360°` bán kính `216px`.
  - Gây `1.5 * EnergyAtk` sát thương năng lượng (`basic=True`, hút máu `75%`).
  - Trúng địch giảm `10%` thời gian hồi chiêu còn lại của `E` (`slot 1`).

### Chiêu E (`slot 1` — `380201`) — Nhảy Bùng Cháy
- **Hồi chiêu:** `8000ms`, tầm tối đa `480px`.
- **Hiệu ứng:**
  - Tụ lực `300ms` (`ready=1`, vật thể `380221`), sau đó nhảy đến đích trong `550ms` (`MoveType: 4`, vật thể `380202`, buff `380203`).
  - Khi đáp đất (`850ms`): phát nổ `380211` bán kính `192px`, gây tối đa `2.29 * EnergyAtk` sát thương năng lượng, gắn Thiêu Đốt + làm chậm `380212` (`500ms`) -> `380213` (`1500ms`), và nhận `380214`, `380215` (`2000ms`).

### Chiêu Space (`slot 2` — `380301`) — Bùng Nổ Địa Ngục
- **Hồi chiêu:** `20000ms`.
- **Hiệu ứng:**
  - Nhận buff `380301` (`+50%` tốc chạy) và `380302` trong `2000ms`.
  - Sau `2000ms` (`fire_space`): phát nổ `380311` bán kính `192px`, gây tối đa `7.25 * EnergyAtk` sát thương năng lượng, gắn Thiêu Đốt và làm choáng `380312` (`1500ms`) với kẻ địch trong `96px`.

### Chiêu R (`slot 10` — `380401`) — Chiến Thần Hỏa Viêm
- **Hồi chiêu:** `8000ms`.
- **Hiệu ứng:**
  - Nhận buff giảm sát thương `380401` (`-50%`, `3000ms`), `380411`, khiên `1.5 * EnergyAtk` (`380413`), và chuyển đánh thường sang combo cận chiến 3 nhịp (`380402`, slot 0 -> `380141`).

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Skin / Model (`a/c/`):** Không tìm thấy thư mục/file riêng cho Hỏa Thần (`10000105`) trong `server/public/godot/a/c/`.
- **Âm thanh (`a/m/`):** Không tìm thấy file `.mp3` mang tên `firegod` / `hoa` / `10000105` trong `server/public/godot/a/m/`.
