# Optimus Prime (`TankID = 10000062`, `OptimusActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/optimus_actions.py` (`OptimusActions`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000062`)
  - `server_game/game/tank_skills.go` (`10000062`: `{819021, 819031, 819011, 819041}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `819010` (Hỏa Tiễn Pháo) — khi ở dạng Phán Xét Kỵ Sĩ luân phiên `819012` / `819013`
  - Slot `1` (Chiêu E): `819021` (Bảo Vệ Tự Do / 捍卫自由)
  - Slot `2` (Chiêu Space): `819031` (Phán Xét Kỵ Sĩ / 审判骑士)
  - Slot `10` (Chiêu R): `819041` (Kiếm Phán Xét / 审判之剑)
  - Bị động: `819011` (Hạch Tâm Bạo Liệt / 核心爆裂)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `3264` |
| MP (Nộ) | `200` |
| Attack | `211` |
| Armor | `206` |
| Pierce | `28` |
| EnergyDef | `206` |
| EnergyAtk | `107` |
| EnergyPen | `18` |
| FireRateMS | `950` |
| MoveSpeed | `155` |
| Range | `336` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Hạch Tâm Bạo Liệt (`819011`) & Hệ thống Nộ (`0..200`)
- Buff khi spawn: `8190101..8190107`.
- **Nộ (`0..200`):** Khởi đầu `0`, tự giảm `5` mỗi `600ms`. Nhận `+5` Nộ khi đánh thường trúng hoặc khi bị mất máu, `+25` Nộ khi kỹ năng trúng địch. Nộ càng cao thì tốc đánh & tốc chạy tăng tối đa `+50%` (tỉ lệ `mp / 200`).
- **Hạch Tâm Bạo Liệt (`_hit`):** Đòn đánh thường trúng mục tiêu gây thêm `10%` máu hiện tại của mục tiêu thành **sát thương chuẩn (`school='true'`)** và gắn `8190113` (hồi `6000ms` cho mỗi mục tiêu riêng biệt).

### Đánh thường (`819010` / `819012` / `819013`)
- **Dạng thường (`819010`, Hỏa Tiễn Pháo):** tầm `336px`, `600ms`, gây `1.0 * Attack` sát thương vật lý (`basic=True`).
- **Dạng Phán Xét Kỵ Sĩ (`819012` <-> `819013`):** chém hình nón bán kính `216px`, góc `180°`, gây `1.0 * Attack` sát thương chuẩn (`school='true'`, `basic=True`) và gắn `8190116`.

### Chiêu E: Bảo Vệ Tự Do (`819021`)
- Hồi chiêu `6000ms`.
- Quét vùng chữ nhật phía trước (`480x72px`): gây `1.46 * Attack` sát thương vật lý, gắn `8190214` (giảm `50%` tốc chạy) và gắn `8190215` cho bản thân.
- Nếu có **Kiếm Phán Xét (`8190412`)** nằm trong vùng chữ nhật `480x72px`: Optimus lướt thẳng tới thanh kiếm gần nhất (tốc độ `960`, `MoveType = 3`, gắn `8190221`), gây thêm `1.96 * Attack` sát thương vật lý và hất tung `8190222` mọi kẻ địch trên đường lướt.

### Chiêu Space: Phán Xét Kỵ Sĩ (`819031`)
- Yêu cầu `>= 100` Nộ (tiêu hao `100` Nộ khi kích hoạt).
- Hóa thân cận chiến trong `8000ms` (gắn `8190311, 8190312` +25% tốc chạy, `8190315` +25% tốc đánh, `8190316` khóa Space), đòn đánh thường chuyển sang `819012`/`819013`.
- Ngay khi kích hoạt, nổ bán kính `216px` gây sát thương vật lý theo khoảng cách (`3.37x` ở tâm giảm dần còn `1.685x` ở rìa `216px`) và gắn `8190313, 8190317` (-50% tốc chạy & năng lượng công trong `3000ms`).
- Khi hết `8000ms` (`_end_form`): gỡ buff biến hình, gắn `8190321` và tính hồi chiêu `25000ms`.

### Chiêu R: Kiếm Phán Xét (`819041`)
- Hồi chiêu `8000ms`, tầm ném `<= 480px`.
- Đặt vật thể kiếm `8190411` (`500ms`), sau `500ms` (`optimus_sword_land`) chuyển thành `8190412` tồn tại `2000ms` và nổ bán kính `192px` gây `1.88 * Attack` sát thương vật lý.
- Trong `2000ms`, vòng kiếm `192px` liên tục cấp `8190421` (giảm `50%` sát thương cho Optimus), `8190422` (giảm `25%` sát thương cho đồng minh) và `8190423` (giảm `50%` tốc chạy cho kẻ địch).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5337.json`, `c/5337-0.webp`, `c/6337.json`, `c/6337-0.webp`
- **Hiệu ứng Buff (`e/buff/`):** `buff_qingtianzhu01[_pf]`, `buff_qingtianzhu03[_pf]`
- **Hiệu ứng Đạn (`e/bullet/`):** `bullet_qingtianzhu01@6`
- **Vật thể cảnh (`e/item/`):** `si_qingtianzhu021[_pf]`, `si_qingtianzhu022[_pf]`
- **Hiệu ứng Skill Use (`e/use/`):** `skill_qingtianzhu01`
- **Icon/UI/Thumbnail (`i/b/`, `l/it/`, `l/t/`):**
  - `i/b/buff_qingtianzhu01[_pf]`, `02[_pf]`, `03[_pf]`, `04`
  - `l/it/`: `ds_qingtianzhu`, `gift_qingtianzhu`, `qingtianzhucard`, `qingtianzhuegg`, `upitem_qingtianzhu_{A,S}`
  - `l/t/`: `qingtianzhu01..03`
- **Âm thanh:** Chưa thấy file `.mp3` riêng mang tên `optimus`/`qingtianzhu` trong `server/public/godot/a/s/`.
