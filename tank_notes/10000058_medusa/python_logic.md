# Medusa (`TankID = 10000058`, `MedusaActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/medusa_actions.py` (`MedusaActions`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000058`)
  - `server_game/game/tank_skills.go` (`10000058`: `{333201, 333301, 333101, 333401}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `333100` (Xà Phát)
  - Slot `1` (Chiêu E): `333201` (Bí Thuật Dị Xà) — đạn nảy `333211`
  - Slot `2` (Chiêu Space): `333301` (Ma Xà Chi Xúc) — rắn xuyên `333311`
  - Slot `10` (Chiêu R): `333401` (Tử Vong Ngưng Thị)
  - Bị động: `333101` (Thạch Hóa Nguyền Rủa)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `2475` |
| MP | `150` |
| Attack | `107` |
| Armor | `147` |
| Pierce | `18` |
| EnergyDef | `171` |
| EnergyAtk | `268` |
| EnergyPen | `27` |
| FireRateMS | `1000` |
| MoveSpeed | `175` |
| Range | `480` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Thạch Hóa Nguyền Rủa (`333101`) & Hệ thống Năng lượng
- **Năng lượng:** Tối đa `150`, tự hồi `10` điểm mỗi `3000ms` (`medusa_regen`). Buff spawn: `333101`, `333102`.
- **Nguyền rủa (`_curse`):** Mỗi khi đòn đánh thường hoặc kỹ năng trúng địch:
  - Hút `5` MP của mục tiêu và hồi `5` MP cho Medusa.
  - Gắn buff giảm xuyên giáp `333112` (mỗi tầng `-10%`, tối đa `5` tầng trong `2000ms`).
  - Cộng dồn dấu ấn `333121..333124` (`2000ms`); khi đạt tầng `5`, kích hoạt hóa đá `333125` (`500ms`).

### Đánh thường: Xà Phát (`333100`)
- Tầm bắn `480px`, thời gian sống đạn `850ms`.
- Gây `1.0 * EnergyAtk` sát thương năng lượng (`school='energy'`, `basic=True`) và áp dụng Thạch Hóa Nguyền Rủa.

### Chiêu E: Bí Thuật Dị Xà (`333201` -> `333211`)
- Tích tối đa `2` lần (`e_count = 2`), thời gian nạp mỗi lần `8000ms`, giãn cách dùng `3000ms`.
- Bắn rắn `333201` đuổi theo mục tiêu chỉ định (`<= 600px`, `through_walls=True`):
  - Gây `1.51 * EnergyAtk` sát thương năng lượng, trừ thêm `10` MP của mục tiêu và giảm `800ms` thời gian nạp E kế tiếp.
  - Có thể nảy tối đa `5` lần (`333211`) sang các mục tiêu khác trong bán kính `336px`; mỗi lần nảy tăng thêm `+10%` sát thương.

### Chiêu Space: Ma Xà Chi Xúc (`333301` -> `333311`)
- Kênh duy trì tiêu hao `25` MP mỗi `500ms`, gắn bộ buff `333301..333305` (khiên phép `1000ms`, giảm `25%` tốc chạy, khóa đòn thường & Space).
- Mỗi `500ms` (`medusa_channel`) phóng `3` rắn xuyên mục tiêu `333311` theo góc `(-15, 0, +15)` độ (`600px`, `through_walls=True`), gây `1.0 * EnergyAtk` sát thương năng lượng (mỗi lần trúng trùng trên cùng mục tiêu trong 1 đợt giảm còn `75%` sát thương).
- Khi hết MP hoặc bị ngắt/câm lặng: kết thúc kênh và tính hồi chiêu `15000ms`.

### Chiêu R: Tử Vong Ngưng Thị (`333401`)
- Hồi chiêu `10000ms`, vận sức `500ms` (`ready=1`, đứng yên).
- Sau `500ms` (`medusa_gaze`), quét hình nón bán kính `480px`, góc `±30°` (`60°` toàn phần):
  - Gây `1.87 * EnergyAtk` sát thương năng lượng.
  - Hóa đá mục tiêu trong `1000ms` (`333402`) và cộng thêm 1 tầng Thạch Hóa Nguyền Rủa.

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5333.json`, `c/5333-0.webp`, `c/6333.json`, `c/6333-0.webp`
- **Hiệu ứng Buff (`e/buff/`):** `buff_meidusha_b01..05`
- **Hiệu ứng Đạn (`e/bullet/`):** `medusa_normal_v1`, `meidusha01`, `meidusha01@6`, `meidusha02@6`, `meidusha@8`
- **Icon/UI/Thumbnail (`l/it/`, `l/t/`):**
  - `l/it/`: `ds_meidusha`, `gift_meidusha`, `meidusha`, `meidushacard`, `meidushaegg`, `meidusha_syk`, `upitem_meidusha_S`
  - `l/t/`: `meidusha03`, `meidusha04`, `meidusha05`
- **Âm thanh (`s/f/`):** `meidusha_b.mp3`, `meidusha_e.mp3`, `meidusha_k_01.mp3`, `meidusha_k_02.mp3`, `meidusha_p.mp3`
