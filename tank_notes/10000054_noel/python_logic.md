# Ông già Noel (`TankID = 10000054`, `NoelActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/noel_actions.py` (`NoelActions`, `NoelBox`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000054`)
  - `server_game/game/tank_skills.go` (`10000054`: `{329201, 329301, 329101, 329401}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `329100` (Cầu Tuyết)
  - Slot `1` (Chiêu E): `329201` (Tuần Lộc Xung Phong)
  - Slot `2` (Chiêu Space): `329301` (Hộp Quà Noel)
  - Slot `10` (Chiêu R): `329401` (Cầu Tuyết Điên Cuồng)
  - Bị động: `329101` (Phát Quà Đại Tiệc)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `2575` |
| MP | `100` |
| Attack | `107` |
| Armor | `143` |
| Pierce | `18` |
| EnergyAtk | `238` |
| EnergyDef | `153` |
| EnergyPen | `29` |
| FireRateMS | `1000` |
| MoveSpeed | `160` |
| Range | `480` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Phát Quà Đại Tiệc (`329101`)
- Buff khi spawn: `329101` (Phát Quà Đại Tiệc).
- Mỗi khi dùng chiêu (E, Space, R), ném ngẫu nhiên 1 hộp quà (`329103` Tím, `329104` Xanh lá, `329105` Đỏ) ra xung quanh bán kính `72 / 120 / 168px` (tồn tại `5000ms`).
- Khi bản thân hoặc đồng đội nhặt (bán kính `72px`):
  - Giảm `500ms` hồi chiêu các kỹ năng đang hồi của Ông già Noel.
  - **Hộp Tím (`329103`):** gắn buff `329113` (Quà Tím - tăng `60%` tốc chạy trong `2000ms`).
  - **Hộp Xanh lá (`329104`):** tạo khiên `329114` (Quà Xanh lá - bằng `20%` MaxHP trong `3000ms`).
  - **Hộp Đỏ (`329105`):** giảm thêm `20%` thời gian hồi chiêu còn lại của các kỹ năng.

### Đánh thường: Cầu Tuyết (`329100`)
- Tầm bắn `480px`, thời gian sống đạn `850ms`.
- Gây `1.0 * EnergyAtk` sát thương năng lượng (`school='energy'`, `basic=True`).

### Chiêu E: Tuần Lộc Xung Phong (`329201`)
- Tích tối đa `3` lần (`e_count = 3`), hồi mỗi lần `6000ms`, giãn cách giữa các lần dùng `1500ms`.
- Vận sức `50ms` (`ready=1`), sau đó hồi cho bản thân `2.25 * EnergyAtk` HP và phóng tuần lộc bay xuyên mục tiêu (`through_walls=True`, bán kính chạm `84px`):
  - Đồng minh chạm phải: hồi `2.25 * EnergyAtk` HP.
  - Kẻ địch chạm phải: chịu `2.25 * EnergyAtk` sát thương năng lượng.

### Chiêu Space: Hộp Quà Noel (`329301`)
- Hồi chiêu `25000ms`, tầm bắn `960px` (`through_walls=True`, bán kính chạm `72px`).
- Trúng tướng địch (không phải NPC, không miễn khống chế):
  - Gắn `329301` (`1150ms`) và `329302` (`830ms`).
  - Sau `830ms` (`noel_box`): nhốt mục tiêu vào **Hộp Quà Noel (`NoelBox`, `329303`, 6000 HP)** trong `8000ms` cùng các buff khóa `329304, 329305, 329306`, lưu toàn bộ cooldown kỹ năng trước khi bị nhốt và khôi phục lại khi hộp vỡ hoặc hết giờ.

### Chiêu R: Cầu Tuyết Điên Cuồng (`329401`)
- Tích tối đa `3` lần (`r_count = 3`), hồi mỗi lần `6000ms`, giãn cách giữa các lần dùng `1500ms`.
- Vận sức `50ms` (`ready=1`), ném cầu tuyết tới điểm chỉ định (`<= 720px`), nổ bán kính `120px`:
  - Đồng minh trong vùng nổ: hồi `1.65 * EnergyAtk` HP.
  - Kẻ địch trong vùng nổ: chịu `1.65 * EnergyAtk` sát thương năng lượng và bị làm chậm `50%` trong `2000ms` (`329402`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5329.json`, `c/5329-0.webp`
- **Hiệu ứng nổ (`e/blow/`):** `shengdanr_blow`, `shengdan_bullet_blow02`
- **Hiệu ứng Buff (`e/buff/`):** `buff_shengdane`, `buff_shengdane_pf`, `buff_shengdanhudun`, `buff_shengdanhudun_pf`, `buff_shengdank`, `buff_shengdank2`, `buff_shengdan_pfk`, `buff_shengdan_pfk2`
- **Hiệu ứng Đạn (`e/bullet/`):** `bullet_shengdan@4`, `bullet_shengdanr@6`, `bullet_shengdan_k`
- **Hiệu ứng Tử vong & Thoại & Face:** `e/death/shengdanlaoren_death_t`, `e/dlg/shengdanlaoren`, `e/face/shengdan_pf03`
- **Icon Hộp quà (`e/icon/`):** `shengdanlihe01..04`, `shengdanlihe06`
- **Vật thể cảnh (`e/item/`, `e/remove/`):** `si_shengdanhong`, `si_shengdanlan`, `si_shengdanlaoren01..04`, `si_shengdan_pflv`, `sceneItem_si_shengdan`, `sceneItem_si_shengdanb`, `sceneItem_si_shengdan_pfb`
- **Icon/UI/Thumbnail (`i/b/`, `i/s/`, `l/it/`, `l/t/`, `l/island/noel/`):**
  - `i/b/buff_shengdan{b,k,r}`, `buff_shengdan_pf{b,k,r}`
  - `i/s/skill_shengdan{e,k,r}`, `skill_shengdan_pfe`
  - `l/it/`: `ds_shengdanlaoren`, `gift_shengdan`, `shengdanegg`, `shengdanlaoren`, `shengdanlaoren_pf_lock10`, `shengdan_syk`, `upitem_shengdanlaoren_{A,S}`
  - `l/t/`: `shengdan_pf01`, `shengdan_pf03`
- **Âm thanh (`s/f/`):** `shengdan2.mp3`
