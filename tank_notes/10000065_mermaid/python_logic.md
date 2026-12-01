# Tiên Cá (`TankID = 10000065`, `MermaidActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/mermaid_actions.py` (`MermaidActions`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000065`)
  - `server_game/game/tank_skills.go` (`10000065`: `{340201, 340301, 340101, 340401}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `340100` (Lãng Đào / 浪涛)
  - Slot `1` (Chiêu E): `340201` (Toàn Qua Kích Lưu / 旋涡激流)
  - Slot `2` (Chiêu Space): `340301` (Hồng Đào Cự Lãng / 洪涛巨浪)
  - Slot `10` (Chiêu R): `340401` (Dương Lưu Bạo Liệt / 洋流爆裂)
  - Bị động: `340101` (Hải Dương Ý Chí / 海洋意志)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `2350` |
| MP | `100` |
| Attack | `107` |
| Armor | `165` |
| Pierce | `18` |
| EnergyDef | `138` |
| EnergyAtk | `256` |
| EnergyPen | `28` |
| FireRateMS | `900` |
| MoveSpeed | `170` |
| Range | `480` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Hải Dương Ý Chí (`340101`)
- Buff khi spawn: `340101` (Hải Dương Ý Chí).
- Mỗi khi kỹ năng (E, Space, R) gây mất máu lên mục tiêu (`_hit`):
  - Nếu mục tiêu đã có sẵn **Ấn Biển Cả (`340103`)** do Tiên Cá gắn, kích hoạt thêm sát thương chuẩn (`school='true'`) bằng `10%` MaxHP của mục tiêu.
  - Gắn (hoặc làm mới `5000ms`) bộ buff lên mục tiêu:
    - `340102`: giảm `50%` tốc chạy (giảm dần theo thời gian mỗi `500ms`).
    - `340103`: Ấn Biển Cả (`5000ms`).
    - `340104`: giảm `25%` sát thương mục tiêu gây ra (`5000ms`).

### Đánh thường: Lãng Đào (`340100`)
- Tầm bắn `480px`, thời gian sống đạn `850ms`.
- Gây `1.0 * EnergyAtk` sát thương năng lượng (`school='energy'`, `basic=True`).

### Chiêu E: Toàn Qua Kích Lưu (`340201`)
- Hồi chiêu `8000ms`, tầm đặt `<= 600px`.
- Đặt vật thể xoáy nước `340201`; sau `800ms` (`mermaid_geyser`, vẫn nổ kể cả khi Tiên Cá đã chết):
  - Xóa `340201`, tạo hiệu ứng nổ `340202`.
  - Gây `2.16 * EnergyAtk` sát thương năng lượng trong bán kính `120px`, hất tung `1500ms` (`340212`) và kích hoạt Hải Dương Ý Chí (`340102..340104`).

### Chiêu Space: Hồng Đào Cự Lãng (`340301`)
- Hồi chiêu `25000ms`, vận sức `500ms` (`ready=1`, đứng yên).
- Sau `500ms` (`mermaid_wave`), phóng sóng biển khổng lồ bay xuyên mục tiêu (`840px`, `2500ms`, bán kính chạm `156px`):
  - Gây `4.44 * EnergyAtk` sát thương năng lượng, hất tung `1500ms` (`340302`) và kích hoạt Hải Dương Ý Chí (`340102..340104`).

### Chiêu R: Dương Lưu Bạo Liệt (`340401`)
- Hồi chiêu `6000ms`, tầm bắn `720px`, `through_walls=True`.
- Khi chạm mục tiêu hoặc tới điểm cuối (`_burst`):
  - Nổ bán kính `120px` gây `2.05 * EnergyAtk` sát thương năng lượng và kích hoạt Hải Dương Ý Chí (`340102..340104`).
  - Nếu trúng ít nhất `1` kẻ địch: giảm `3000ms` hồi chiêu slot R và tạo khiên `340403` bằng `1.5 * EnergyAtk` (`3000ms`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5340.json`, `c/5340-0.webp`, `c/6340.json`, `c/6340-0.webp`
- **Hiệu ứng nổ (`e/blow/`):** `renyu_bullet_blow01[_pf01]`, `renyu_bullet_blow02[_pf01]`
- **Hiệu ứng Buff (`e/buff/`):** `buff_renyugongzhu[_pf01]`
- **Hiệu ứng Đạn (`e/bullet/`):** `bullet_renyugongzhu01@6`, `bullet_renyugongzhu01_pf01@8`, `bullet_renyugongzhu02@9`, `bullet_renyugongzhu02_pf01@8`, `bullet_renyugongzhu03@8`, `bullet_renyugongzhu03_pf01@12`
- **Face / Vật thể / Skill Use (`e/face/`, `e/item/`, `e/remove/`, `e/use/`):**
  - `e/face/300_renyu_pf01`
  - `e/item/si_renyugongzhu01[_pf01]`, `e/remove/sceneItem_si_renyugongzhu02[_pf01]`
  - `e/use/skill_renyu01[_pf01]`, `skill_renyu02`
- **Icon/UI/Thumbnail (`i/b/`, `i/s/`, `l/it/`, `l/t/`):**
  - `i/b/buff_renyugongzhu01..03[_pf01]`, `skill_renyugongzhu01`
  - `i/s/skill_renyugongzhu01..03`, `i/s4/skill_renyugongzhu01..03`
  - `l/it/`: `ds_renyugongzhu`, `gift_renyugongzhu`, `renyucard`, `renyuegg`, `renyugongzhuegg`, `renyu_pf01`, `renyu_pf_lock10`, `upitem_renyu_S`
  - `l/t/renyu_pf01`
- **Âm thanh:** Chưa thấy file `.mp3` riêng mang tên `mermaid`/`renyu` trong `server/public/godot/a/s/`.
