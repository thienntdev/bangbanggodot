# Pegasus (`10000035`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/pegasus_actions.py` (248 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`
> **Loại sát thương (Damage School):** **Năng lượng (`energy`)** toàn bộ bộ kỹ năng (Đánh thường, E nổ hiện hình, Space 12 tia, R).
> **Tài nguyên (Resource/Mana):** **Không dùng Mana (`MP = 0`)** — toàn bộ E (`309201`), Space (`309301`), R (`309401`) đều có `iMpCost = 0`. *(Lưu ý: `tank_stats.go:33` đặt `MP: 100` mặc định, nhưng không có chiêu nào tiêu hao MP).*

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Pegasus (`10000035`) trong `TankUpTemplate_table.xml` (cấp 1 gốc) đối chiếu với `server_game/game/tank_stats.go:33`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:33`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000035` | `10000035` | Khớp | Thiên Mã (Pegasus) |
| `nExternal` | `203` | — | Khớp | Ngoại hình gốc `tianma` |
| `HP` | `2300` | `2300` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `131` | `131` | Khớp | |
| `Attack` (Công vật lý) | `107` | `107` | Khớp | Không dùng tính sát thương skill |
| `Pierce` (Xuyên giáp) | `18` | `18` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `138` | `138` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `263` | `263` | Khớp | Power gốc cho mọi chiêu `energy` |
| `EnergyPen` (Xuyên năng lượng) | `50` | `50` | Khớp | |
| `FireRateMS` (Tốc đánh) | `900` | `900` | Khớp | `900ms` / phát |
| `MoveSpeed` (Tốc chạy) | `165` | `165` | Khớp | |
| `MP` | *(không dùng)* | `100` | Lưu ý | Không có skill nào tốn MP (`MpCost = 0`) |
| `Range` (Tầm bắn) | `408` | `408` | Khớp | |

### Bảng Kỹ năng (`tank_skills.go:16` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `309100` | Âm Tốc Quyền | `0` | `900ms` (`FireRateMS`) | Đạn `energy` tầm `408px`, tốc `700`, `1.0x energy` |
| Passive | `309101..309105` | Nữ Thần Ý Chí | — | — | `3` lớp khiên chặn đòn (`309111` thoát giao tranh `5s` hoặc hạ địch; `309131` `5s` khi dùng skill) |
| Slot 1 (E) | `309201` / `309211` | Thánh Vực Vẫn Tinh Quyền | `0` | `8000ms` (sau khi hiện hình) | Biến mất bất tử tối đa `3000ms` (bấm `309211` hiện hình sớm sau `1000ms`), sau `200ms` nổ `144px` (`2.17x energy`) + `309222 (Choáng 1000ms)` |
| Slot 2 (Space) | `309301` | Thánh Vực Lưu Tinh Quyền | `0` | `20000ms` | Gồng `150ms` -> bắn `12` tia tỏa `360°` (xuyên tường), tầm `480px`, `2.1x energy` (giảm `5%` mỗi tia trúng thêm). Địch trúng chiêu chết trong `5s` -> reset CD E |
| Slot 10 (R) | `309401` | Thánh Vực Tuệ Tinh Quyền | `0` | `3000ms` (nạp `6000ms`/lần, max `2`) | Đạn xuyên tường & xuyên địch tầm `600px`, tốc `800`, `2.26x energy` + `309402 (Chậm 50% 2000ms)` |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`pegasus_actions.py`)

### 2.1. Nội tại (`309101..309105`, `309111`, `309131`) — Nữ Thần Ý Chí
- **Khi Spawn:** Gắn `309101..309105` và `309111 (3 lớp khiên chặn đòn)`.
- **Cơ chế 3 lớp khiên (`ward_count = 3`):**
  - Mỗi đòn đánh/kỹ năng trúng vào Pegasus (có `amount > 0`) sẽ bị **chặn hoàn toàn** và trừ `1` lớp (`ward_count -= 1`); hết `3` lớp mới gỡ buff `309111`/`309131`.
  - Khi nhận sát thương hoặc dùng đòn đánh -> kích hoạt đồng hồ giao tranh `5000ms`; hết `5000ms` thoát giao tranh (`pegasus_idle`), hồi lại `309111 (3 lớp khiên)`.
  - Khi hạ gục địch hoặc dùng E/Space/R -> làm mới `3` lớp khiên (`309111` hoặc `309131 (5000ms)`).

### 2.2. Kỹ năng E (`309201` -> `309211`) — Thánh Vực Vẫn Tinh Quyền
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `8000ms` (bắt đầu sau khi hiện hình).
- **Pha biến mất (`1000ms..3000ms`):**
  - Gắn `VANISH` (`309201..309210`): bất tử (`damage_immune`), không thể chọn (`untargetable`), miễn CC, `+15%` tốc chạy (`309204`), đổi nút E sang `309211` (`309205`), khóa hiện hình trong `1000ms` đầu (`309209`).
- **Pha hiện hình (`_appear`):**
  - Sau `1000ms` có thể bấm lại E (`309211`) hoặc tự hiện hình ở `3000ms`.
  - Gỡ `VANISH`, cấp `3` lớp khiên `309131 (5s)`, sau `200ms` (`pegasus_impact`) nổ `144px` gây `2.17 * energy_atk` (`energy`) + `309222 (Choáng 1000ms)`.

### 2.3. Kỹ năng Space (`309301`) — Thánh Vực Lưu Tinh Quyền
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `20000ms`, `iReadyTime = 150ms`.
- Sau `150ms` gồng (`pegasus_meteors`): bắn `12` tia `309301` cách nhau `30°` (`0°, 30°, ..., 330°`), tầm `480px`, tốc `600`, xuyên tường (`through_walls = True`), sát thương `2.1 * energy_atk` (`energy`, mỗi tia trúng thêm cùng 1 mục tiêu giảm còn `0.95^k`).
- **Bị động ẩn:** Địch trúng Space bị đánh dấu `assists` trong `5000ms`; nếu chết trong `5000ms` -> **reset ngay Cooldown chiêu E**.

### 2.4. Kỹ năng R (`309401`) — Thánh Vực Tuệ Tinh Quyền
- **Chi phí & Hồi chiêu:** `0 MP`, tích trữ tối đa `2` lần (`r_count = 2`), nạp 1 lần mỗi `6000ms`, CD giữa 2 lần dùng `3000ms`.
- Bắn quyền năng `309401` xuyên tường & xuyên địch, tầm `600px`, tốc `800`, gây `2.26 * energy_atk` (`energy`), gắn `309402 (Làm chậm 50% 2000ms)`.
