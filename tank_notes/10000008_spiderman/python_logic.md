# Spider Man (`10000008`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/spider_actions.py` (354 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`
> **Loại sát thương (Damage School):** **Năng lượng (`energy`)** toàn bộ bộ kỹ năng (Đánh thường, Đánh cường hóa `303131`, E, Space, R, Độc R).
> **Tài nguyên (Resource/Mana):** **Có dùng Mana (`100 MP`)** — tự hồi mỗi `1000ms`, E tốn `25 MP` (trúng địch hồi `+25 MP`), đứng trong vùng Space hồi `+20 MP / 1000ms`.

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Spider Man (`10000008`) trong `TankUpTemplate_table.xml` (cấp 1 gốc) đối chiếu với `server_game/game/tank_stats.go:25`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:25`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000008` | `10000008` | Khớp | Người Nhện (Spider Man) |
| `nExternal` | `143` | — | Khớp | Ngoại hình gốc |
| `HP` | `2350` | `2350` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `128` | `128` | Khớp | |
| `Attack` (Công vật lý) | `107` | `107` | Khớp | Không dùng tính sát thương skill |
| `Pierce` (Xuyên giáp) | `18` | `18` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `155` | `155` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `271` | `271` | Khớp | Power gốc cho mọi chiêu `energy` |
| `EnergyPen` (Xuyên năng lượng) | `55` | `55` | Khớp | |
| `FireRateMS` (Tốc đánh) | `950` | `950` | Khớp | `950ms` / phát |
| `MoveSpeed` (Tốc chạy) | `165` | `165` | Khớp | |
| `MP` | `100` | `100` | Khớp | |
| `Range` (Tầm bắn) | `408` | `408` | Khớp | |

### Bảng Kỹ năng (`tank_skills.go:8` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `303100` | Tơ Nhện | `0` | `950ms` (`FireRateMS`) | Đạn `energy` tầm `408px`, life `700ms`, `1.0x energy` |
| Slot 0 (Cường hóa) | `303131` | Máy Phóng Tơ Nhện | `0` | `950ms` | Mở khóa sau khi dùng R (`303113`), tầm `480px`, gồng `100ms`, `1.5x energy`, kéo 2 bên gặp nhau giữa đường + `303136 (Bất tử 500ms)` |
| Passive | `303101` / `303102` | Giác Quan Nhện | — | — | Dùng skill gắn `303111 (500ms)`; skill gây sát thương tích `303121 (+10% tốc chạy/stack)` & `303122 (+10% hút máu phép/stack)` tối đa `5` stack |
| Slot 1 (E) | `303201` | Tơ Nhện Xung Kích | `25 MP` | `8000ms` | Lướt `360px` tốc `720`, chạm địch gây `2.46x energy` + `303213 (Chậm 50% 2s)` + hồi `25 MP` + hồi `0.75 * EnergyAtk`. Lướt qua mạng nhện R reset CD E |
| Slot 2 (Space) | `303301` | Mạng Nhện Độc | `0` | `25000ms` | Sau `500ms` mở vùng `300px` (`6000ms`): làm chậm `303303`, tăng dmg nhận `303305`, nổ `0.6x energy/s`, đứng trong vùng hồi `+20 MP/s` và giảm CD E/R nhanh gấp 3 |
| Slot 10 (R) | `303401` | Máy Bắn Mạng Nhện | `0` | `1500ms` (nạp `6000ms`/lần, tối đa `3` lần) | Gồng `100ms`, đạn `480px` tốc `1000`, `1.05x energy`, đặt mạng nhện `303402 (8000ms, 72px)` gây độc `0.5x/s` (`303403`) + chậm `50%` (`303404`) |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`spider_actions.py`)

### 2.1. Nội tại (`303101`, `303102`) & Đòn cường hóa (`303131`)
- **Khi Spawn (`on_spawn`):** Gắn `303101 (Trigger khi dùng skill)`, `303102 (Trigger khi skill gây sát thương)`, khởi tạo `r_count = 3`, bắt đầu `spider_regen` hồi MP mỗi `1000ms`.
- **Khi dùng skill (`cast` slot 1, 2, 10):** Gắn `303111 (Hiệu ứng giác quan nhện 500ms)`.
- **Khi skill gây sát thương (`damage` với `not basic`):** Gắn `303121 (+10% tốc chạy/stack, max 5 stack, 3000ms)` và `303122 (+10% hút máu phép/stack, max 5 stack, 3000ms)`.
- **Đòn cường hóa (`303131`):**
  - Sau khi dùng R (`303401`), nhận `303112 (Khóa bắn thường 250ms)` và `303113 (Đổi Slot 0 sang 303131 trong 3000ms)`.
  - Bắn `303131` (gồng `100ms`, tầm `480px`, `1.5x energy`): khi trúng địch (`on_bullet_hit`), Spider Man nhận `303136 (Bất tử 500ms)`; nếu khoảng cách `> 72px` và địch không miễn CC, kéo cả Spider Man và địch lại điểm giữa cách nhau `72px` (`MoveType = 3`, tốc `720`), gắn `303132, 303133, 303134, 303135` lên địch. Nếu đường kéo đi qua mạng nhện R (`72px`) -> gắn thêm `303141 (Trói chân 1000ms)`.

### 2.2. Kỹ năng E (`303201`) — Tơ Nhện Xung Kích
- **Chi phí & Hồi chiêu:** `25 MP`, Cooldown `8000ms`.
- Lướt `360px` tốc độ `720` (`MoveType = 3`, cắt tường `_clipped`). Gắn `303202, 303203` trong thời gian lướt.
- **Va chạm địch dọc đường (`spider_dash`):** Gây `2.46 * energy_atk` (`energy`), gắn `303213 (Làm chậm 50% 2000ms)`, `303214, 303215 (FX 350ms)`, hồi `+25 MP` và hồi `0.75 * energy_atk` máu.
- **Tương tác mạng nhện R:** Nếu lướt qua mạng nhện `303402` (`144px`), phá hủy mạng nhện đó và **reset ngay Cooldown chiêu E**.

### 2.3. Kỹ năng Space (`303301`) — Mạng Nhện Độc
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `25000ms`.
- Đặt `SceneItem 303311 (500ms)` tại vị trí hiện tại -> sau `500ms` mở `SceneItem 303301 (6000ms)` bán kính `300px`.
- **Mỗi `500ms`:** Gắn `303303 (Làm chậm 50% 2000ms)` và `303305 (Tăng 30% sát thương nhận vào 1000ms)` cho địch trong `300px`.
- **Mỗi `1000ms` (`6` đợt):** Gây `0.6 * energy_atk` (`energy`) cho địch trong `300px`; nếu Spider Man đứng trong `300px` -> hồi `+20 MP`.
- **Bị động ẩn của vùng Space:** Khi Spider Man đứng trong vùng `300px`, mỗi `1ms` trôi qua sẽ trừ thêm `2ms` vào Cooldown của E và thời gian nạp đạn R (tổng tốc độ hồi nhanh gấp 3).

### 2.4. Kỹ năng R (`303401`) — Máy Bắn Mạng Nhện
- **Chi phí & Hồi chiêu:** `0 MP`, tích trữ tối đa `3` lần (`r_count = 3`), hồi 1 lần mỗi `6000ms`, CD giữa 2 lần bắn là `1500ms`.
- Gồng `100ms`, bắn đạn `303401` tầm `480px` tốc `1000`, gây `1.05 * energy_atk` (`energy`).
- Tại điểm trúng địch hoặc hết tầm/chạm tường, tạo `SceneItem 303402 (Mạng nhện 8000ms)` bán kính `72px`.
- Địch đứng trong `72px` nhận `303403 (Độc 0.5x energy/1s trong 2000ms)`, `303404 (Làm chậm 50% 1000ms)`, `303405 (FX 1000ms)`; Spider Man nhận `303406 (FX 1000ms)`.
