# Pea Shooter (`10000033`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/pea_actions.py` (298 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`
> **Loại sát thương (Damage School):** **Năng lượng (`energy`)** toàn bộ bộ kỹ năng (Đánh thường, Gatling, Bẫy E, Bom R).
> **Tài nguyên (Resource/Mana):** **Có dùng Mana (`200 MP`)** — tự hồi theo `iMpRecInterv`, đòn đánh thường trúng `+5 MP`, Quang Hợp `+5 MP / 500ms`, Bẫy E trúng `+25 MP`, Bom R nổ trúng `+25 MP`. Chế độ Gatling (`Space`) tiêu hao **`10 MP` mỗi phát bắn `307321`** và tự tắt khi `MP == 0`.

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Pea Shooter (`10000033`) trong `TankUpTemplate_table.xml` (cấp 1 gốc) đối chiếu với `server_game/game/tank_stats.go:31`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:31`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000033` | `10000033` | Khớp | Đậu Hà Lan (Pea Shooter) |
| `nExternal` | `183` | — | Khớp | Ngoại hình gốc `wandousheshou` |
| `HP` | `2425` | `2425` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `144` | `144` | Khớp | |
| `Attack` (Công vật lý) | `107` | `107` | Khớp | Không dùng tính sát thương skill |
| `Pierce` (Xuyên giáp) | `18` | `18` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `153` | `153` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `266` | `266` | Khớp | Power gốc cho mọi chiêu `energy` |
| `EnergyPen` (Xuyên năng lượng) | `30` | `30` | Khớp | |
| `FireRateMS` (Tốc đánh) | `500` | `500` | Khớp | `500ms` / phát (giảm khi bật Gatling) |
| `MoveSpeed` (Tốc chạy) | `165` | `165` | Khớp | |
| `MP` | `200` | `200` | Khớp | Năng lượng tối đa `200` |
| `Range` (Tầm bắn) | `552` | `552` | Khớp | |

### Bảng Kỹ năng (`tank_skills.go:14` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `307100` | Đậu Hà Lan | `0` | `500ms` | Đạn `energy` tầm `550px`, tốc `1050`, `1.5x energy`, trúng `+5 MP` & tích `307121` |
| Slot 0 (Gatling) | `307321` | Súng Máy Đậu | `10 MP / phát` | Theo tốc đánh Gatling | Đạn `energy` tầm `720px`, tốc `600`, xuyên tường (`through_walls`), `1.5x energy` |
| Passive | `307101` | Thị Huyết Chủng Tử & Quang Hợp | — | — | Đứng yên `2.5s` vào Quang Hợp (`307131..307133`, tàng hình + hồi `2.5% MaxHP` & `+5 MP` mỗi `500ms`); đánh trúng cộng stack `+5%` dmg đòn thường (`307121`) |
| Slot 1 (E) | `307201` / `307211` | Cây Ăn Thịt | `0` | `1000ms` (nạp `8000ms`/lần, max `2`) | Tầm `360px`, đặt bẫy `307201` (`1s` mọc) -> `307211` (`45s`, `72px`): `1.57x energy` + `50%` hút máu + `+25 MP` + `307231 (Trói 1s)` + `307232 (Câm lặng 2s)` |
| Slot 2 (Space) | `307301` / `307311` | Súng Máy Hạt Đậu (Gatling) | Yêu cầu `>= 10 MP` | `20000ms` | Trói tại chỗ (`307301`), `+300%` tốc đánh (`307302`), giảm `50%` sát thương nhận vào (`307303`), đổi Slot 0 -> `307321`, Slot 2 -> `307311` (tắt sớm) |
| Slot 10 (R) | `307401` | Anh Đào Tạc Đạn | `0` | `10000ms` | Tầm `480px`, gắn bom `307401 (2000ms)` lên đồng minh/địch -> nổ `144px` (`2.78x energy` + `50%` hút máu + `+25 MP`) + `307403 (FX 500ms)` |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`pea_actions.py`)

### 2.1. Nội tại (`307101..307103` — Quang Hợp & Thị Huyết Chủng Tử)
- **Thị Huyết Chủng Tử (`on_bullet_hit`):**
  - Mọi đạn thường/Gatling trúng địch: hồi `+5 MP`, gắn `307121 (+5% sát thương đòn đánh thường/stack, tối đa 10 stack, 2000ms)` và `307122 (2000ms)`.
- **Quang Hợp (`_activity`):**
  - Sau khi đứng yên liên tục `2500ms` không di chuyển và không dùng skill: bật `photosynthesis = True`, gắn `307131 (Hồi 2.5% MaxHP/500ms)`, `307132 (Tàng hình / Untargetable)`, `307133 (Hồi +5 MP/500ms)`.
  - Mọi hành động di chuyển (`501`) hoặc tung chiêu đều reset bộ đếm `2500ms` và gỡ `PHOTO_BUFFS`.

### 2.2. Kỹ năng E (`307201` -> `307211`) — Cây Ăn Thịt
- `0 MP`, tích trữ tối đa `2` lần (`e_count = 2`), nạp `8000ms`/lần, CD giữa 2 lần đặt `1000ms`, tầm `360px`.
- Đặt `307201` (`1000ms` chưa kích hoạt) -> sau `1000ms` chuyển thành bẫy ẩn `307211` tồn tại `45000ms` (bán kính `72px`).
- Địch giẫm vào `72px`: xóa bẫy, gây `1.57 * energy_atk` (`energy`) + `50%` hút máu, hồi `+25 MP`, gắn `307231 (Trói chân 1000ms/1500ms)` và `307232 (Câm lặng 2000ms)`.

### 2.3. Kỹ năng Space (`307301` -> `307311`) — Súng Máy Hạt Đậu
- CD `20000ms`, cần `>= 10 MP`.
- Gắn `GATLING_BUFFS`: `307301 (Trói tại chỗ)`, `307302 (+300% tốc đánh)`, `307303 (Giảm 50% sát thương nhận vào)`, `307304 (FX Gatling)`, `307305 (Đổi Space sang 307311)`, `307306 (Đổi Slot 0 sang 307321)`.
- Khi ở chế độ Gatling, mỗi phát bắn `307321` tiêu hao `10 MP`. Bấm Space lần 2 (`307311`) hoặc hết `MP` -> tắt Gatling.

### 2.4. Kỹ năng R (`307401`) — Anh Đào Tạc Đạn
- CD `10000ms`, `0 MP`, tầm `480px`.
- Gắn `307401 (Bom hẹn giờ 2000ms)` lên mục tiêu (đồng minh hoặc địch). Sau `2000ms` (nếu mục tiêu còn sống và Pea còn sống), nổ bán kính `144px` gây `2.78 * energy_atk` (`energy`) + `50%` hút máu, hồi `+25 MP`, gắn `307403 (FX nổ 500ms)`.
