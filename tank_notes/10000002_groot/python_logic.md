# Groot (`10000002`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/groot_actions.py` (235 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`
> **Loại sát thương (Damage School):** **Năng lượng (`energy`)** toàn bộ kỹ năng đánh thường, E (`416201`), Space (`416314`), R (`416411`), **riêng đòn phạt di chuyển của Space (`416353`) là sát thương chuẩn (`true`, `25%` máu hiện tại)**.
> **Tài nguyên (Resource/Mana):** **Không dùng Mana (`MP = 0`)** — toàn bộ E (`416201`), Space (`416301`), R (`416401`) đều có `iMpCost = 0`. *(Lưu ý: `tank_stats.go:23` đặt `MP: 100` mặc định, nhưng không có chiêu nào tiêu hao MP).*

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Groot (`10000002`) trong `TankUpTemplate_table.xml` (cấp 1 gốc) đối chiếu với `server_game/game/tank_stats.go:23`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:23`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000002` | `10000002` | Khớp | Thụ Nhân (Groot) |
| `nExternal` | `483` | — | Khớp | Ngoại hình gốc `shuren01` |
| `HP` | `4510` | `4510` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `254` | `254` | Khớp | |
| `Attack` (Công vật lý) | `118` | `118` | Khớp | Không dùng tính sát thương skill |
| `Pierce` (Xuyên giáp) | `18` | `18` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `327` | `327` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `230` | `230` | Khớp | Power gốc cho mọi chiêu `energy` |
| `EnergyPen` (Xuyên năng lượng) | `28` | `28` | Khớp | |
| `FireRateMS` (Tốc đánh) | `900` | `900` | Khớp | `900ms` / phát |
| `MoveSpeed` (Tốc chạy) | `155` | `155` | Khớp | |
| `MP` | *(không dùng)* | `100` | Lưu ý | Không có skill nào tốn MP (`MpCost = 0`) |
| `Range` (Tầm bắn) | `336` | `336` | Khớp | |

### Bảng Kỹ năng (`tank_skills.go:6` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `416100` | Tùng Lâm Triền Nhiễu | `0` | `900ms` (`FireRateMS`) | Đạn `energy` tầm `336px`, life `600ms`, tốc `600`, `1.0x energy` |
| Passive | `416101` | Sinh Mệnh Mạch Động | — | `10000ms` (ICD) | Khi máu `< 80% MaxHP`: giải CC, hồi `5% MaxHP` ngay + `3` nhịp `2% MaxHP` mỗi `1s`, +25% phòng thủ `3s` |
| Slot 1 (E) | `416201` | Bạo Liệt Thụ Chủng | `0` | `6000ms` | Bắn hạt giống `energy` tầm `480px` tốc `800`, nổ `168px` (`1.89x energy`) + `416202 (Câm lặng 1000ms)` + `416203 (Làm chậm 50% 1500ms)` + đặt `SceneItem 416204` (`800ms`) |
| Slot 2 (Space) | `416301` | Tự Nhiên Lĩnh Vực | `0` | `30000ms` | Tầm `360px`, `1000ms` chờ mở -> vùng `264px` tồn tại `4000ms`: nổ mở màn (hồi đồng minh `1.95x`, nổ địch `2.47x`), buff đồng minh (`+25%` tốc chạy/đánh/CD), debuff địch `416324` (chạy đủ `360px` chịu `25% HP` chuẩn + câm lặng/trói) |
| Slot 10 (R) | `416401` | Dã Tính Hấp Thủ | `0` | `8000ms` (sau khi tắt aura) | Aura di động `5000ms` quanh bản thân (`192px`, `10` nhịp x `500ms`): gây `0.42x energy`, hồi `0.26 * EnergyAtk`, mượn `5%/stack` (tối đa 10 stack) Công & Giáp của địch |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`groot_actions.py`)

### 2.1. Nội tại (`416101`) — Sinh Mệnh Mạch Động
- Khi spawn (`on_spawn`): gắn `416101 (Trigger nội tại hồi phục khi thấp máu)`.
- Khi nhận sát thương (`on_damage`) mà còn sống, `hp < 0.8 * max_hp` và hết hồi nội bộ (`10000ms`):
  - Đặt `passive_ready_at = now + 10000`.
  - Giải toàn bộ khống chế (`cleanse`).
  - Hồi ngay `5% MaxHP` (`restore_hp(0.05 * max_hp)`), phát `416111`.
  - Gắn `416102 (Hồi phục định kỳ 2% MaxHP mỗi 1s trong 3s)` (timer `regrowth` tại `+1000, +2000, +3000ms`), `416104 (FX kích hoạt nội tại 800ms)`, và `416105 (Tăng 25% phòng thủ trong 3000ms)`.

### 2.2. Đánh thường (`416100`)
- Bắn đạn `416100`, tầm `336px`, tốc độ `600`, gây `1.0 * energy_atk` (`energy`).

### 2.3. Kỹ năng E (`416201`) — Bạo Liệt Thụ Chủng
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `6000ms`, tầm chọn tối đa `480px`.
- **Cơ chế bay & nổ (`_flight`):**
  - Bắn hạt giống `416201` về điểm đích `dest` (tốc độ `600 * (1 + speed_bonus)`, `800` trong `skill_effect_data.go`).
  - Nếu trúng địch có khiên chặn đạn (`projectile_blocked`) hoặc tường (`wall_contact`) hoặc đến đích: phát nổ bán kính `168px`.
  - Gây `1.89 * energy_atk` (`energy`) cho mọi địch trong `168px`.
  - Gắn `416202 (Khóa chiêu/Câm lặng 1000ms)` và `416203 (Làm chậm 50% 1500ms)`.
  - Đặt `SceneItem` `416204 (Vùng nổ hạt giống 800ms)` tại điểm nổ.

### 2.4. Kỹ năng Space (`416301`) — Tự Nhiên Lĩnh Vực
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown `30000ms`, tầm chọn tối đa `360px`.
- **Pha 1 — Chờ mở (`1000ms`):** Đặt `SceneItem 416301 (Vùng tụ lực lĩnh vực 1000ms)` tại `dest`.
- **Pha 2 — Mở lĩnh vực (`field_open` tại `+1000ms`):**
  - Xóa `416301` (`destroyed=True`), đặt `SceneItem 416311 (Lĩnh vực tự nhiên 4000ms)`.
  - Quét bán kính `264px`:
    - **Đồng minh (gồm bản thân):** hồi `1.95 * energy_atk`, gắn `416313 (Buff miễn nhiễm/giảm sát thương 1500ms)`.
    - **Địch:** gây `2.47 * energy_atk` (`energy`), **xóa buff phòng thủ (`strip_defenses`)**, gắn `416315 (FX nổ lĩnh vực 1000ms)`.
- **Pha 3 — Duy trì (`field_tick` mỗi `500ms` trong `4000ms`, bán kính `264px`):**
  - **Đồng minh:** gắn `416321 (+25% tốc chạy 550ms)`, `416322 (+25% tốc đánh 550ms)`, `416325 (+25% tốc đạn/giảm CD 550ms)`.
  - **Địch:** xóa buff phòng thủ, gắn `416323 (FX debuff lĩnh vực 550ms)` và `416324 (Đánh dấu theo dõi quãng đường di chuyển 2000ms)`.
  - **Cơ chế phạt di chuyển (`movement_mark`):** Trong `2000ms`, mỗi `90px` địch chạy sẽ tăng 1 tầng cảnh báo (`416341 -> 416342 -> 416343`). Khi tổng quãng đường đạt `360px`: gắn `416351 (Câm lặng/Khóa 2000ms)` + `416352 (Làm chậm 100% 2000ms)` và gây **sát thương chuẩn (`true`) = `25%` máu hiện tại của mục tiêu**.

### 2.5. Kỹ năng R (`416401`) — Dã Tính Hấp Thủ
- **Chi phí & Hồi chiêu:** `0 MP`, Cooldown ban đầu `5000ms` (khi bật) và `8000ms` (khi kết thúc aura sau `5000ms`).
- **Cơ chế Aura di động (`5000ms`):**
  - Không bị ngắt bởi CC khi còn sống (`interrupt` chỉ xử lý khi chết).
  - Gắn `416401 (Aura hút sinh lực 5000ms)`, `416402 (+25% tốc chạy 5000ms)`, `416403 (Khóa kích hoạt lại R trong lúc đang bật)`.
  - Mỗi `500ms` (`10` nhịp, `drain_tick`): phát `416411` quanh vị trí hiện tại của Groot, bán kính `192px`:
    - Gây `0.42 * energy_atk` (`energy`) lên địch trong `192px`.
    - Nếu gây mất máu: hồi cho Groot `0.26 * energy_atk` và **mượn chỉ số (`_borrow`, tối đa `10` stack, `2000ms`)**:
      - Groot nhận `416412 (+5%/stack Giáp VL & Giáp NL)` và `416413 (+5%/stack Công VL & Công NL)`.
      - Địch bị gắn `416415 (-5%/stack Giáp VL & Giáp NL)` và `416416 (-5%/stack Công VL & Công NL)`.
  - Ở nhịp cuối (`5000ms`): gỡ `416403 (Khóa R)`, gắn `416421 (FX kết thúc R 3000ms)`, đặt Cooldown `8000ms` cho Slot 10.
