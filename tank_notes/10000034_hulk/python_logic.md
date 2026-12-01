# Hulk (`10000034`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/hulk_actions.py` (137 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`
> **Loại sát thương (Damage School):** **Vật lý (`physical`)** toàn bộ bộ kỹ năng (Đánh thường, E, R).
> **Tài nguyên (Resource/Mana):** **Không dùng Mana (`MP = 0`)** — toàn bộ E (`308501`), Space (`308601`), R (`308401`) đều có `iMpCost = 0`. *(Lưu ý: `tank_stats.go:32` đặt `MP: 100` mặc định, nhưng không có chiêu nào tiêu hao MP).*

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Hulk (`10000034`) trong `TankUpTemplate_table.xml` (cấp 1 gốc) đối chiếu với `server_game/game/tank_stats.go:32`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:32`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000034` | `10000034` | Khớp | Người Khổng Lồ Xanh (Hulk) |
| `nExternal` | `193` | — | Khớp | Ngoại hình gốc `lvjuren` |
| `HP` | `4475` | `4475` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `333` | `333` | Khớp | |
| `Attack` (Công vật lý) | `209` | `209` | Khớp | Power gốc cho mọi chiêu `physical` |
| `Pierce` (Xuyên giáp) | `26` | `26` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `249` | `249` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `107` | `107` | Khớp | Không dùng tính sát thương skill |
| `EnergyPen` (Xuyên năng lượng) | `18` | `18` | Khớp | |
| `FireRateMS` (Tốc đánh) | `950` | `950` | Khớp | `950ms` / phát |
| `MoveSpeed` (Tốc chạy) | `150` | `150` | Khớp | |
| `MP` | *(không dùng)* | `100` | Lưu ý | Không có skill nào tốn MP (`MpCost = 0`) |
| `Range` (Tầm bắn) | `336` | `336` | Khớp | |

### Bảng Kỹ năng (`tank_skills.go:15` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `308100` | Cự Nhân Chi Quyền | `0` | `950ms` (`FireRateMS`) | Đạn tầm `336px`, tốc `600`, `1.0x physical` |
| Passive | `308101` | Trọng Sinh Trị Dũ | — | — | Hồi `6% MaxHP` mỗi `3000ms`; `308102` tăng hiệu quả hồi máu tối đa `+50%` theo % máu đã mất |
| Slot 1 (E) | `308501` | Tử Vong Tiễn Đạp | `0` | `10000ms` | Tầm `408px`, gồng `100ms` (cảnh báo `308521`) -> nhảy `500ms` (`MoveType=4`), hạ cánh `SceneItem 308522 (416ms)`, nổ `168px` (`1.55x physical`) + `308512 (Choáng 500ms)` |
| Slot 2 (Space) | `308601` | Dã Man Chi Nộ | `0` | `25000ms` | Bật nộ `8000ms` (`308601..308604`): `+25%` tốc chạy, hồi `3% MaxHP` mỗi `1s`, đánh thường trúng hồi `3%` máu đã mất + giảm `10%` CD E/R + tích `308631 (+5% Công VL/stack)` & `308641 (+5% Tốc đánh/stack)` |
| Slot 10 (R) | `308401` | Chấn Không Nộ Hống | `0` | `6000ms` | Nổ quanh bản thân `192px`: `1.63x physical`, gắn `308402 (Chậm 25% 2s)` + `308403 (Giảm 25% Công VL 2s)` |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`hulk_actions.py`)

### 2.1. Nội tại (`308101`, `308102`) — Trọng Sinh Trị Dũ
- Khi spawn (`on_spawn`): gắn `308101 (Hồi 6% MaxHP mỗi 3000ms)` và `308102 (Tăng tối đa +50% hiệu quả hồi máu theo tỷ lệ máu đã mất)`.
- Timer `hulk_regen` lặp mỗi `3000ms`: hồi `6% MaxHP` khi còn sống.

### 2.2. Kỹ năng E (`308501`) — Tử Vong Tiễn Đạp
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `10000ms`, tầm nhảy tối đa `408px`.
- Đặt cảnh báo `SceneItem 308521` tại điểm đáp, gồng `100ms`.
- Sau `100ms` (`hulk_jump`): nhảy tới điểm đáp với tốc độ `2 * dist` (thời gian `~500ms`, `MoveType = 4`), gắn `308502 (Đang nhảy E 500ms)`.
- Khi hạ cánh (`hulk_land`): xóa `308521`, đặt `SceneItem 308522 (416ms)`, nổ `168px` gây `1.55 * attack` (`physical`), gắn `308512 (Choáng 500ms)`.

### 2.3. Kỹ năng Space (`308601`) — Dã Man Chi Nộ
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `25000ms`, thời lượng `8000ms`.
- Gắn bộ buff `8000ms`: `308601 (Trạng thái Nộ)`, `308602 (+25% Tốc chạy)`, `308603 (Buff hỗ trợ)`, `308604 (Hồi 3% MaxHP mỗi 1000ms — 8 lần)`.
- **Bị động khi đánh thường trúng đích trong lúc bật Nộ (`on_basic_damage`):**
  - Hồi `3%` máu đã mất (`0.03 * (max_hp - hp)`).
  - Giảm `10%` Cooldown còn lại của **E (Slot 1)** và **R (Slot 10)**.
  - Gắn `308631 (+5%/stack Công VL trong 2s, tối đa 20 tầng)` và `308641 (+5%/stack Tốc đánh trong 2s, tối đa 20 tầng)`.

### 2.4. Kỹ năng R (`308401`) — Chấn Không Nộ Hống
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `6000ms`.
- Quét tròn bán kính `192px` quanh Hulk: gây `1.63 * attack` (`physical`), gắn `308402 (Làm chậm 25% trong 2000ms)` và `308403 (Giảm 25% Công VL trong 2000ms)`.
