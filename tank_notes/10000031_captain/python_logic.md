# Captain (`10000031`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/captain_actions.py` (192 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`
> **Loại sát thương (Damage School):** **Vật lý (`physical`)** toàn bộ bộ kỹ năng (Đánh thường, E lượt đi & về).
> **Tài nguyên (Resource/Mana):** **Không dùng Mana (`MP = 0`)** — toàn bộ E (`323201`), Space (`323301`), R (`323401`) đều có `iMpCost = 0`. *(Lưu ý: `tank_stats.go:29` đặt `MP: 100` mặc định, nhưng không có chiêu nào tiêu hao MP).*

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Captain (`10000031`) trong `TankUpTemplate_table.xml` (cấp 1 gốc) đối chiếu với `server_game/game/tank_stats.go:29`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:29`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000031` | `10000031` | Khớp | Đội Trưởng Mỹ (Captain) |
| `nExternal` | `173` | — | Khớp | Ngoại hình gốc `meiguoduizhang` |
| `HP` | `3025` | `3025` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `198` | `198` | Khớp | |
| `Attack` (Công vật lý) | `221` | `221` | Khớp | Power gốc cho skill `physical` & khiên Space |
| `Pierce` (Xuyên giáp) | `30` | `30` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `188` | `188` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `107` | `107` | Khớp | Không dùng tính sát thương skill |
| `EnergyPen` (Xuyên năng lượng) | `18` | `18` | Khớp | |
| `FireRateMS` (Tốc đánh) | `1000` | `1000` | Khớp | `1000ms` / phát |
| `MoveSpeed` (Tốc chạy) | `170` | `170` | Khớp | |
| `MP` | *(không dùng)* | `100` | Lưu ý | Không có skill nào tốn MP (`MpCost = 0`) |
| `Range` (Tầm bắn) | `336` | `336` | Khớp | |

### Bảng Kỹ năng (`tank_skills.go:12` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `323100` | Phi Thuẫn | `0` | `1000ms` (`FireRateMS`) | Đạn `physical` tầm `336px`, tốc `600`, `1.0x physical` |
| Passive | `323101` | Chiến Địa Chỉ Huy | — | — | Hào quang `480px` mỗi `1s` buff `+10%` chỉ số (`323102..323104`); dùng chiêu kích hoạt `_inspire` (`323121`, `323122`) |
| Slot 1 (E) | `323201` / `323211` | Chính Nghĩa Chi Thuẫn | `0` | `4000ms` (nạp `8000ms`/lần, tối đa `2` lần) | Ném khiên xuyên tường & xuyên địch `480px`: đi `0.76x` + `323202 (Choáng 500ms)`, về `1.59x` + `323212 (Choáng 1000ms)` & giảm `1.2s` nạp E |
| Slot 2 (Space) | `323301` | Dũng Khí Chi Thuẫn | `0` | `30000ms` | Gồng `500ms`, cấp khiên `323301 (7.2 * Attack)` giảm dần trong `5s` + `323302 (Miễn CC 5s)` + `323303 (+50% tốc chạy giảm dần 5s)` cho đồng minh trong `360px` |
| Slot 10 (R) | `323401` | Vinh Diệu Chi Thuẫn | `0` | `6000ms` | Tầm `600px`, cấp `323401 (Bất tử 1250ms)` + `323402 (-50% sát thương/hiệu ứng 1250ms)` cho bản thân và 1 đồng minh |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`captain_actions.py`)

### 2.1. Nội tại (`323101` — Chiến Địa Chỉ Huy & Cổ Vũ `_inspire`)
- **Hào quang định kỳ (`command_aura` mỗi `1000ms`, bán kính `480px`):**
  - Gắn cho đồng minh & bản thân: `323102 (+10% Giáp/Công)`, `323103 (+10% Kháng)`, `323104 (+10% Tốc chạy)` (thời hạn `1100ms`, làm mới liên tục).
- **Cổ vũ khi dùng chiêu (`_inspire` khi dùng E/Space/R, bán kính `480px`):**
  - Gắn `323121 (+25% Tốc chạy trong 2000ms)` và `323122 (-25% Cooldown / Tốc hồi chiêu trong 2000ms)`.

### 2.2. Đánh thường (`323100`)
- Bắn khiên `323100` tầm `336px`, tốc `600`, gây `1.0 * attack` (`physical`).

### 2.3. Kỹ năng E (`323201` -> `323211`) — Chính Nghĩa Chi Thuẫn
- **Chi phí & Hồi chiêu:** `0 MP`, tích trữ tối đa `2` lần (`e_count = 2`), nạp 1 lần mỗi `8000ms`, CD giữa 2 lần ném `4000ms`.
- **Lượt đi (`323201`):** Bay `480px` tốc `800`, **xuyên tường & xuyên địch**, gây `0.76 * attack` (`physical`) + gắn `323202 (Choáng 500ms)`.
- **Lượt về (`323211`):** Khi đến đích, bay ngược về vị trí Captain với tốc độ `800` (cũng **xuyên tường & xuyên địch**), gây `1.59 * attack` (`physical`) + gắn `323212 (Choáng 1000ms)`. Mỗi mục tiêu trúng lượt về giảm `1200ms` thời gian nạp lần E kế tiếp.

### 2.4. Kỹ năng Space (`323301`) — Dũng Khí Chi Thuẫn
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `30000ms`, `iReadyTime = 500ms`.
- Sau `500ms` gồng (`courage`): quét đồng minh & bản thân trong `360px`:
  - Cấp **Khiên `323301 (7.2 * attack ≈ 1591 HP, giảm 10% mỗi 500ms trong 5000ms)`**.
  - Gắn `323302 (Miễn nhiễm khống chế 5000ms)` và `323303 (+50% tốc chạy giảm dần 5%/500ms trong 5000ms)`.

### 2.5. Kỹ năng R (`323401`) — Vinh Diệu Chi Thuẫn
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `6000ms`, tầm chọn đồng minh `600px`.
- Gắn cho **bản thân và 1 đồng minh** được chọn: `323401 (Bất tử / Vô địch 1250ms)` và `323402 (Hiệu ứng R 1250ms)`.
