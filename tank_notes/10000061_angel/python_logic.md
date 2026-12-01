# Thiên Thần (`TankID = 10000061`, `AngelActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/angel_actions.py` (`AngelActions`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000061`)
  - `server_game/game/tank_skills.go` (`10000061`: `{336201, 336301, 336401, 336101}`)
- **Hai dạng kỹ năng (`SLOTS` vs `FALLEN`):**
  - **Dạng Thánh (`SLOTS`):** `{0: 336100, 1: 336201, 2: 336301, 10: 336101}`
  - **Dạng Đọa (`FALLEN`):** `{0: 336500, 1: 336601, 2: 336701, 10: 336501}`

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `2950` |
| MP | `100` |
| Attack | `225` |
| Armor | `197` |
| Pierce | `27` |
| EnergyDef | `197` |
| EnergyAtk | `225` |
| EnergyPen | `27` |
| FireRateMS | `900` |
| MoveSpeed | `155` |
| Range | `336` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động & Chiêu R: Thánh Hóa / Đọa Lạc (`336101` <-> `336501`)
- **Dạng Thánh Thiên Thần (mặc định khi spawn):**
  - Buff `336401` (hoặc `336503`): giảm `25%` sát thương nhận vào, tầm bắn `336px`, dùng `EnergyAtk`.
- **Dạng Đọa Thiên Thần:**
  - Buff `336106`: tăng `+25%` sát thương gây ra (`1.25 * Attack`), tầm bắn `480px`, dùng `Attack` (vật lý).
- **Kích hoạt R (`8000ms` CD):**
  - Lướt `360px` theo hướng chỉ định (tốc độ `720`, `MoveType = 4`), bất tử `1000ms` (`336108`/`336507`), tăng `50%` tốc chạy trong `3000ms` (`336109`).
  - Chuyển đổi qua lại giữa 2 dạng (`SLOTS` <-> `FALLEN`) và **reset hoàn toàn hồi chiêu E (`slot 1`)**.

### Đánh thường (`336100` / `336500`)
- **Dạng Thánh (`336100`, Thần Thánh Chi Tinh):** tầm `336px`, `600ms`, gây `1.0 * EnergyAtk` sát thương năng lượng.
- **Dạng Đọa (`336500`):** tầm `480px`, `850ms`, gây `1.25 * Attack` sát thương vật lý.

### Chiêu E (`336201` / `336601`, `6000ms` CD)
- **Dạng Thánh — Thánh Quang Phổ Chiếu (`336201` -> `336211`):**
  - Hồi ngay cho bản thân `2.23 * EnergyAtk` HP.
  - Phóng tia sáng nảy tối đa `4` lần (`336211`) giữa đồng minh và kẻ địch trong bán kính `336px` (mỗi lần nảy giảm `20%` hiệu lực, gốc `1.78 * EnergyAtk`): hồi máu cho đồng minh, gây sát thương năng lượng cho kẻ địch.
- **Dạng Đọa — Linh Hồn Khiên Dẫn (`336601`):**
  - Tụ lực `500ms` (`ready=1`, đứng yên).
  - Sau `500ms` (`angel_pull`), quét hình nón phía trước (bán kính `408px`, góc `20°`): gây `1.95 * 1.25 * Attack` sát thương vật lý và kéo kẻ địch về khoảng cách `72px` quanh bản thân.

### Chiêu Space (`336301` / `336701`, `25000ms` CD)
- **Dạng Thánh — Thánh Khiết Chi Cảnh (`336301`):**
  - Trong `1000ms` đầu: bất tử (`336301`) và không thể tấn công (`336302`).
  - Sau `1000ms` (`angel_sanctuary`), tác động trong bán kính `240px`:
    - Đồng minh: bất tử `2000ms` (`336311`), hồi `2.96 * EnergyAtk` HP và giải khống chế (`cleanse`).
    - Kẻ địch: bị đẩy văng ra xa thêm `240px` (tốc độ `480`).
- **Dạng Đọa — Linh Hồn Cấm Cố (`336701`):**
  - Gây ngay sát thương diện rộng bán kính `216px`: `4.55 * 1.25 * Attack` sát thương vật lý và làm choáng `2000ms` (`336702`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5336.json`, `c/5336-0.webp`, `c/6336.json`, `c/6336-0.webp`
- **Hiệu ứng nổ (`e/blow/`):** `blow_angel12`
- **Hiệu ứng Buff (`e/buff/`):** `buff_angel01`, `buff_angel03`, `buff_angel11`, `buff_angel31`, `buff_tianshi01`, `buff_tianshi02`, `buff_tianshi_e`
- **Hiệu ứng Đạn (`e/bullet/`):** `bullet_angel01@7`, `bullet_angel02@7`, `bullet_angel03@12`
- **Avatar/Face (`e/face/`):** `tianshi_pf01`
- **Hiệu ứng Skill Use (`e/use/`):** `skill_angel01`, `skill_angel021`, `skill_angel032`, `skill_angel11`, `skill_angel13`
- **Icon/UI/Thumbnail (`i/b/`, `i/s/`, `l/it/`, `l/t/`):**
  - `i/b/buff_angel_{01,03,11,13}`
  - `i/s/skill_angel_{01,02,03}`, `skill_angel_fallen_{e_v3,r_v1,space_v1}` (và `i/s4/`)
  - `l/it/`: `angelcard`, `angelegg`, `ds_tianshi`, `gift_angel`, `tianshiegg`, `tianshi_pf_lock10`, `tianshi_syk`, `upitem_tianshi_S`
  - `l/t/`: `tianshi01`, `tianshi_pf01`
- **Âm thanh:** Chưa thấy file `.mp3` riêng mang tên `angel`/`tianshi` trong `server/public/godot/a/s/`.
