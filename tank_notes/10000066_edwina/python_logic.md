# Edwina Knight (`TankID = 10000066`, `EdwinaActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/edwina_actions.py` (`EdwinaActions`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000066`)
  - `server_game/game/tank_skills.go` (`10000066`: `{341201, 341301, 341101, 341401}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `341100` (Thánh Kiếm Đột Kích)
  - Slot `1` (Chiêu E): `341201` (Phong Thần Kết Giới) — khi đang bật đổi thành `341221` (Hủy kết giới)
  - Slot `2` (Chiêu Space): `341301` (Thệ Ước Thắng Lợi Chi Kiếm)
  - Slot `10` (Chiêu R): `341401` (Dao Viễn Đích Lý Tưởng Hương / Kiếm Thuẫn Thủ Hộ)
  - Bị động: `341101` (Dao Viễn Đích Lý Tưởng Hương)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `4175` |
| MP | `100` |
| Attack | `107` |
| Armor | `255` |
| Pierce | `18` |
| EnergyDef | `327` |
| EnergyAtk | `214` |
| EnergyPen | `27` |
| FireRateMS | `950` |
| MoveSpeed | `160` |
| Range | `336` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Dao Viễn Đích Lý Tưởng Hương (`341101`)
- Buff khi spawn: `341101, 341102, 341103, 341104`.
- **Hồi năng lượng khi bắn trúng:** Đòn đánh thường trúng địch hồi `5` MP.
- **Thoát giao tranh:** Sau `5000ms` không giao tranh và không bật E/Space/R (`edwina_idle`), nhận buff `341111, 341112` và mỗi `1000ms` hồi `3%` MaxHP + `5` MP.

### Đánh thường: Thánh Kiếm Đột Kích (`341100`)
- Tầm bắn `336px`, thời gian sống đạn `600ms`.
- Gây `1.0 * EnergyAtk` sát thương năng lượng (`school='energy'`, `basic=True`).

### Chiêu E: Phong Thần Kết Giới (`341201` -> `341221`)
- Hồi chiêu `1000ms` (tính khi tắt/hết năng lượng), yêu cầu tối thiểu `10` MP để kích hoạt.
- Khi bật (`self.channel`), gắn `341201` (+25% tốc chạy), `341202`, `341203` (xuyên vật thể), `341204` (đổi nút E sang `341221`).
- Mỗi `500ms` tiêu `10` MP (tự tắt nếu MP `< 10`); cứ mỗi `1000ms` (nhịp chẵn) nổ bán kính `144px` quanh Edwina:
  - Gây `1.52 * EnergyAtk` sát thương năng lượng với `30%` hút máu (`lifesteal=0.3`).
  - Làm chậm mục tiêu (`341212`, `1000ms`, cộng dồn tối đa `2` tầng tới `60%`).

### Chiêu Space: Thệ Ước Thắng Lợi Chi Kiếm (`341301`)
- Hồi chiêu `25000ms`.
- Tụ lực `500ms` trong trạng thái bất tử (`damage_immune=True`) và bá thể (`341321`).
- Sau `500ms` (`edwina_sword`):
  - Chém vùng chữ nhật `600x150px` gây `2.23 * EnergyAtk` sát thương năng lượng.
  - Để lại vùng kiếm `341302` (`600x150px`) tồn tại `6000ms` (`12` nhịp mỗi `500ms`):
    - Kẻ địch trong vùng chịu `0.82 * EnergyAtk` sát thương năng lượng, `341311` và làm chậm `75%` (`341312`).
    - Edwina đứng trong vùng nhận `341313` (giảm `30%` sát thương nhận), và mỗi `1000ms` hồi `3%` MaxHP + `15` MP.

### Chiêu R: Kiếm Thuẫn Thủ Hộ (`341401`)
- Hồi chiêu `10000ms`.
- Lướt `336px` theo hướng chỉ định tốc độ `600` (`MoveType = 3`), gắn `341401` (chặn đạn bay tới), `341402` (+25% tốc chạy), `341403, 341404` trong `2500ms`.
- Trong `2500ms` (`5` nhịp mỗi `500ms`): mỗi nhịp hồi `3%` MaxHP và `10` MP.

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/6341.json`, `c/6341-0.webp`
- **Icon/UI/Thumbnail (`l/it/`):** `ds_shouwangqishi`, `gift_shouwangqishi`, `shouwangqishicard`, `shouwangqishiegg`, `upitem_shouwangqishi_S`
- **Âm thanh (`s/f/`):** `shouwangqishi_e.mp3`, `shouwangqishi_k_01.mp3`, `shouwangqishi_k_02.mp3`, `shouwangqishi_p.mp3`, `shouwangqishi_r.mp3`
