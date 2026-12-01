# Ngưu Ma Vương (`10000103` — `OxActions`) — Phân Tích Logic Python & Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **Tank ID:** `10000103`
- **Python class:** `OxActions` (`BangBang_Offline/server/ox_actions.py`)
- **Nhóm skill:** `378xxx` (`SLOTS = {0: 378100, 1: 378201, 2: 378301, 10: 378401}`)
- **Chỉ số Go (`server_game/game/tank_stats.go`):**
  - `HP`: `4358`
  - `Armor`: `260`
  - `Attack`: `222`
  - `Pierce`: `29`
  - `EnergyDef`: `329`
  - `EnergyAtk`: `107`
  - `EnergyPen`: `18`
  - `FireRateMS`: `900`
  - `MoveSpeed`: `155`
  - `MP`: `100`
  - `Range`: `336`

---

## 2. Nội tại (`378111`, `378112`, `378113`) — Tiếng Gầm Cuồng Nộ (`_cry`)
- **Điều kiện kích hoạt `_cry(now)`:**
  1. Định kỳ mỗi `3000ms` (`ox_periodic`).
  2. Khi nhận sát thương vào **HP thật** (không tính sát thương hấp thụ bởi khiên): cộng dồn `received`, mỗi khi `received >= 10% MaxHP` sẽ trừ đi `0.1 * MaxHP` (hoặc kích hoạt mỗi lần vượt ngưỡng) và gọi `_cry(now)`.
  3. Khi tung chiêu `E` (slot 1), `Space` (slot 2), hoặc `R` (slot 10).
- **Hiệu ứng `_cry(now)` (`378501`):**
  - Bản thân nhận buff `378131` (tối đa `10` cộng dồn, `5000ms`, mỗi stack `-5%` giáp vật lý & `+10%` giáp năng lượng) và `378502` (`3000ms`).
  - Gây sát thương vật lý diện rộng bán kính `240px` quanh bản thân: `0.5 * Attack * (1 + 0.15 * stacks)` (tính theo số stack `378131` hiện có).
  - Áp dụng lên kẻ địch trúng đòn: `378503` (tối đa `10` stack, `5000ms`) và `378505` (`-5%` tốc chạy mỗi stack, `5000ms`).

---

## 3. Chi tiết từng chiêu thức

### Đánh thường (`slot 0` — `378100`)
- **Hồi chiêu:** `FireRateMS` (`900ms`, theo `fire_interval(now)`).
- **Tầm bắn:** `336px`, tốc độ đạn `600px/s`.
- **Sát thương:** `1.0 * Attack` (Vật lý, `basic=True`).

### Chiêu E (`slot 1` — `378201`) — Xung Phong Bọc Giáp
- **Hồi chiêu:** `8000ms`.
- **Giai đoạn tụ lực (`ready`):** `300ms` (`ox_ready`). Trước khi tụ lực kích hoạt `_cry(now)`.
- **Hiệu ứng khi lướt:**
  - Lướt tối đa `408px` với tốc độ `360px/s` (`MoveType: 3`).
  - Nhận khiên `378202` giá trị `25% MaxHP` (`4000ms`) và buff `378203` (`4000ms`).
  - Mỗi `800ms` (tối đa `5` lần, `ox_convert`), chuyển hóa tối đa `5% MaxHP` từ lượng khiên `378202` còn lại thành hồi máu (`HP`).
  - Kẻ địch trên đường lướt nhận `1.62 * Attack` sát thương vật lý, bị hất/kéo theo (`360px/s`, `MoveType: 1`), và dính `378213` (`-75%` tốc chạy, `4000ms`).

### Chiêu Space (`slot 2` — `378301`) — Búa Tạ Chấn Địa
- **Hồi chiêu:** `25000ms` (hoàn lại còn `5000ms` nếu bị ngắt khi đang tụ lực).
- **Giai đoạn tụ lực (`ready`):** `1000ms` (`ox_ready`). Trước khi tụ lực kích hoạt `_cry(now)`.
- **Hiệu ứng khi giải phóng:**
  - Đòn đánh hình chữ nhật dài `720px`, rộng `192px` (`HalfWidth: 96`).
  - Gây `3.57 * Attack` sát thương vật lý và làm choáng `378304` trong `1500ms`.
  - Sau khi hết choáng (`ox_after_cc`), áp dụng `378302` và `378303` (`-50%` tốc chạy/chí mạng trong `2500ms`).

### Chiêu R (`slot 10` — `378401`) — Giậm Đất Hất Tung
- **Cơ chế tích trữ:** Tối đa `2` lần (`r_count = 2`), thời gian hồi 1 lần `6000ms`, hồi chiêu giữa 2 lần tung `3000ms`.
- **Giai đoạn tụ lực (`ready`):** `300ms` (`ox_ready`). Trước khi tụ lực kích hoạt `_cry(now)`.
- **Hiệu ứng khi giải phóng:**
  - Đòn đánh vòng tròn bán kính `240px` quanh bản thân.
  - Gây `1.0 * Attack` sát thương vật lý (`ox_actions.py` dùng `1.0` cho slot 10; `skill_effect_data` có hệ số `1.25`), làm choáng `378402` (`500ms`) và đẩy lùi ra ngoài `72px` (`360px/s`, `MoveType: 1`).
  - Sau khi hết choáng (`ox_after_cc`), áp dụng `378411`, `378412`, `378413` trong `2000ms`.

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Skin / Model (`a/c/`):** `6418` (Mặc định), `6419`, `6420`.
- **Âm thanh (`a/m/`):** Không tìm thấy file `.mp3` riêng theo từ khóa `ox` / `niumowang` / `nguu` / `6418..6420` trong `a/m/`.
