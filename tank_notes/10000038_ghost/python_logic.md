# Ghost Rider (`10000038`) — Đặc tả Logic Python & XML

## 1. Thông tin chung & Chỉ số cấu hình

- **Tank ID:** `10000038`
- **Tên:** Ghost Rider (`Ác Linh Kỵ Sĩ` / `GhostActions`)
- **Vai trò:** Pháp sư / Mở giao tranh / Khống chế đơn mục tiêu (`法师 先手 控制`)
- **Hệ sát thương:** **Năng lượng (`energy`)** là chủ đạo (Đánh thường, Nội tại, E, Space, R phần chính). Riêng thành phần thứ 2 của chiêu R (`312401`) và vụ nổ chết (`312411`) gây `15%` máu đã mất của mục tiêu dưới dạng **Sát thương chuẩn (`true`)**.
- **Hệ tài nguyên / Mana:** Không tiêu hao Mana khi dùng chiêu (`MpCost = 0` cho mọi skill `312100`, `312201`, `312301`, `312401`). `TankTemplate` Go đặt `MP: 100`.

### Chỉ số cấu hình gốc (Level 1 — `TankUpTemplate_table.xml`)

| Chỉ số | Giá trị Lv.1 | Ghi chú |
| :--- | :---: | :--- |
| HP (`iHp`) | `2800` | Khi hóa Sứ Giả Địa Ngục (`soul`), `MaxHP` tăng thành `150%` (`4200`) |
| Công Vật Lý (`iAttack`) | `107` | |
| Xuyên Vật Lý (`iCentesis`) | `18` | |
| Giáp Vật Lý (`iArmor`) | `171` | |
| Công Năng Lượng (`iEgAtk`) | `254` | Chỉ số scale chính |
| Xuyên Năng Lượng (`iEgCtsis`) | `34` | |
| Giáp Năng Lượng (`iEgArmor`) | `171` | |
| Tốc chạy (`iSpeed`) | `160` | |
| Tốc bắn (`iFireInterv`) | `950 ms` | |
| Tầm bắn (`nFireRange`) | `480 px` | |

### Bảng ID Kỹ năng (`SLOTS`) & Skin

| Slot | Skill ID | Tên / Mô tả |
| :---: | :---: | :--- |
| `0` (Đánh thường) | `312100` (Hỏa Diễm Liên) | Đạn năng lượng `1.0x` |
| `1` (E) | `312201` (Ác Linh Thiết Trảo) | Kéo địch đầu tiên + gây sát thương + câm lặng `0.5s` |
| `2` (Space) | `312301` (Đoạn Tội Chi Đồng) | Kênh `2.5s` trói/câm lặng 1 mục tiêu + đốt mỗi `0.5s` |
| `3` (Bị động) | `312101` (Địa Ngục Nghiệp Hỏa) | Hóa Sứ Giả Địa Ngục khi chịu sát thương chí tử |
| `10` (R) | `312401` (Địa Ngục Liệt Diễm) | Nổ `192px` quanh thân + làm chậm `50%` + giảm CD R `2s` nếu trúng |

- **Skin có bộ hiệu ứng riêng (`skin_catalog.go`):** External `10380` (áp dụng map skill `312xxx -> 923xxx`, buff `312xxx -> 923xxx`, scene `312411 -> 923411`), cùng các skin ngoại hình `233`, `234`, `235`, `10181`.

---

## 2. Bị động / Nội tại chính: Địa Ngục Nghiệp Hỏa (`312101`)

- **Khởi tạo (`on_spawn`):** Gắn buff `312101` (Địa Ngục Nghiệp Hỏa - kích hoạt khi chịu sát thương chí tử).
- **Kích hoạt (`commit_hp` khi `hp == 0`, chưa ở dạng `soul`, và `now >= passive_ready_at`):**
  - Đặt hồi chiêu nội tại `10000 ms`, ngắt mọi di chuyển và kênh chiêu Space (`interrupt`).
  - Xóa các hiệu ứng khống chế đang có trên bản thân (loại `30, 35, 36, 66` hoặc làm chậm).
  - Nâng `MaxHP = 150%` gốc (`4200`), hồi đầy HP (`hp = max_hp`).
  - Gắn 7 buff hình thái `FORM_BUFFS`: `312111` (Biến hình Sứ Giả Địa Ngục), `312114` (Aura đốt mỗi `500ms` trong XML / `300ms` trong Python), `312115` (Cấm tấn công), `312116` (Miễn khống chế), `312117` (Khi chết kích hoạt nổ `312411`), `312118` (Thay đổi chỉ số phụ), `312121` (+50% tốc chạy).
  - Trong dạng `soul`: **miễn khống chế (`cc_immune = True`)**, **không thể đánh thường/dùng chiêu (`blocked('attack') = True`)**.
- **Vòng lặp đốt (`hellfire` mỗi `300 ms`):**
  - Đốt tất cả địch trong bán kính `168 px`: gây `0.75 * EnergyAtk` (`energy`, `periodic=True`) và gắn `312122` (Làm chậm `-50%` trong `550ms`).
  - Nếu địch thực sự mất máu (`lost`):
    - Gắn lên địch `312124` (Dấu ấn tăng `10%` sát thương nổ chết `312411`, cộng dồn tối đa 10 tầng, `1000ms`).
    - Tích 1 tầng **Địa Ngục Dư Tẫn** (`312151`..`312159`, tối đa 9 tầng, mỗi tầng `4000ms`).
    - Khi đang ở tầng 9 (`312159`) và gây mất máu lần thứ 10 → **Hồi sinh tại chỗ**: xóa `soul`, gỡ toàn bộ `FORM_BUFFS` và `EMBERS`, trả `MaxHP` về gốc (`2800`), giữ `HP = min(MaxHP, currentHP + 50% MaxHP gốc)`, gắn `312161` (Hồi sinh - `1000ms`).
- **Chết trong dạng `soul` (`commit_hp` khi `hp == 0` và đang `soul`):**
  - Gỡ form `soul`, cho chết thật, đặt SceneItem `312411` (Địa Ngục Liệt Diễm khi chết) tại vị trí chết.
  - Sau `410 ms`: xóa SceneItem `312411` và kích nổ `192 px` (`death=True`): gây `2.21 * EnergyAtk * (1 + 0.1 * stacks_312124)` (`energy`) + `15% * missingHP * (1 + 0.1 * stacks_312124)` (`true`) + gắn `312403` (Làm chậm `-50%` trong `2000ms`).

---

## 3. Chi tiết từng kỹ năng

### Đánh thường — `312100` (Hỏa Diễm Liên)
- **Thông số:** `CoolTime = FireRateMS (950ms)`, `MpCost = 0`, `FlyRange = 480 px`, `LifeTime = 850 ms` (~`565 px/s`).
- **Cơ chế:** Bắn 1 viên đạn `energy`, `basic = True`, sát thương `1.0 * EnergyAtk`.

### Chiêu E — `312201` (Ác Linh Thiết Trảo)
- **Thông số:** `CoolTime = 8000 ms`, `MpCost = 0`, `FlyRange = 720 px`, `LifeTime = 1250 ms` (`Speed ≈ 576 px/s`), bán kính va chạm `54 px`.
- **Cơ chế:**
  - Bắn móc câu thẳng tới `dest`. Khi chạm địch đầu tiên (và không bị chặn đạn):
  - Nếu Ghost Rider còn sống, khoảng cách `> 72 px` và mục tiêu không `cc_immune`: ngắt chiêu mục tiêu và **kéo mục tiêu về điểm cách Ghost Rider `72 px`** (`move_destination`, `MoveType = 5`).
  - Gây `2.35 * EnergyAtk` (`energy`) và gắn `312212` (Câu Hồn Trường Liên - cấm đánh `500ms`).

### Chiêu Space — `312301` (Đoạn Tội Chi Đồng)
- **Thông số:** `CoolTime = 25000 ms`, `MpCost = 0`, `Range = 264 px`, `SelectLimit = 1` (địch trong tầm nhìn, không untargetable).
- **Cơ chế:**
  - Kênh chiêu trong `2500 ms`: Ghost Rider đứng yên (`Speed = 0`, `MoveType = 5`), **miễn khống chế (`cc_immune`)**, nhận `312331` (+200% Giáp VL) và `312341` (+200% Giáp NL).
  - Mục tiêu bị khóa bởi `312311` (Trói chân + cấm đánh) và `312321` (Câm lặng).
  - Mỗi `500 ms` (5 lần: `500, 1000, 1500, 2000, 2500 ms`): nếu mục tiêu còn sống và trong `264 px` → gây `1.5 * EnergyAtk` (`energy`, `periodic = True`).
  - Khi hết `2500 ms`, mục tiêu chết, ra khỏi tầm `264 px`, hoặc bị ngắt: gửi `1583` (`SkillStops` `312301`), gỡ `312331/312341` trên bản thân và `312311/312321` trên mục tiêu, khôi phục tốc độ chạy.

### Chiêu R — `312401` (Địa Ngục Liệt Diễm)
- **Thông số:** `CoolTime = 6000 ms`, `MpCost = 0`, `Radius = 192 px`.
- **Cơ chế:**
  - Nổ tức thì quanh bản thân bán kính `192 px`:
    - Sát thương 1: `2.21 * EnergyAtk` (`energy`).
    - Sát thương 2: `15% * (target.MaxHP - target.HP)` (`true`).
    - Gắn `312403` (Làm chậm `-50%` trong `2000ms`).
  - **Bị động kèm chiêu:** Nếu nổ trúng ít nhất 1 địch (`lost_any`), **giảm hồi chiêu R đi `2000 ms`**.
