# Aquaman (`10000110`) — Phân tích Logic Python & Đối chiếu Cấu hình

> **Nguồn:** `BangBang_Offline/server/aquaman_actions.py` (227 dòng)
> **Cấu hình:** `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`, `garagex.json`, `garage.json`
> **Loại sát thương (Damage School):** **Vật lý (`physical`)** toàn bộ bộ kỹ năng (Đánh thường, Đánh cường hóa, E1, E2, Space, R1/R2/R3).
> **Tài nguyên (Resource/Mana):** **Có dùng Mana (MP)** — khởi đầu `100/100 MP`, tự hồi `+5 MP / 3000ms` (`aqua_energy`), hồi MP khi đánh thường trúng (`+5 MP`) và R trúng (`+10/+20 MP`).

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` vs Go `tank_stats.go`)

Aquaman (`10000110`) trong `TankUpTemplate_table.xml` (5 sao max) đối chiếu với `server_game/game/tank_stats.go:108`:

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:108`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `ID` | `10000110` | `10000110` | Khớp | Hải Vương (Aquaman) |
| `HP` | `3308` | `3308` | Khớp | Máu tối đa |
| `Armor` (Giáp vật lý) | `224` | `224` | Khớp | |
| `Attack` (Công vật lý) | `232` | `232` | Khớp | Power gốc cho mọi chiêu `physical` |
| `Pierce` (Xuyên giáp) | `33` | `33` | Khớp | |
| `EnergyDef` (Kháng năng lượng) | `203` | `203` | Khớp | |
| `EnergyAtk` (Công năng lượng) | `107` | `107` | Khớp | Không dùng để tính sát thương skill |
| `EnergyPen` (Xuyên năng lượng) | `18` | `18` | Khớp | |
| `FireRateMS` (Tốc đánh) | `1000` | `1000` | Khớp | 1000ms / phát |
| `MoveSpeed` (Tốc chạy) | `165` | `165` | Khớp | |
| `MP` (Năng lượng tối đa) | `100` | `100` | Khớp | |
| `Range` (Tầm bắn) | `336` | `336` | Khớp | |
| `iMpRecover / iMpRecInterv` | `10` / `3000ms` | Python override: `+5 MP / 3000ms` | Lưu ý | Python dùng `aqua_energy` hồi `5 MP` mỗi `3000ms` thay vì `10` |

### Bảng Kỹ năng (`tank_skills.go:91` & `SkillTemplate_table.xml`)

| Slot | Skill ID | Tên / Vai trò | Mana Cost | Cooldown | Phạm vi / Ghi chú XML vs Python |
| --- | --- | --- | --- | --- | --- |
| Slot 0 (Thường) | `385100` | Đánh thường | `0` | `1000ms` | Đạn thường `physical` `1.0x`, trúng đích hồi `+5 MP` |
| Slot 0 (Cường hóa) | `385111` | Đòn đánh thứ 3 (Nội tại `385101`) | `0` | `1000ms` | Xuyên tường + xuyên mục tiêu, `1.5x physical`, range `480`, life `700ms`, trói `385112 (Trói chân 250ms)`, hồi `3% MaxHP`, `+5 MP` |
| Passive | `385101` | Nội tại đếm đòn | — | — | Mỗi phát thường tăng `shots = (shots + 1) % 3` |
| Slot 1 (E) | `385201` | Lướt & Tạo xoáy nước | `20 MP` | `8000ms` | Lướt `480px` tốc độ `960` (`~500ms`), nổ hạ cánh `168px` (`1.35x`), đặt xoáy `385212 (Vật thể xoáy nước)` sau `1000ms` nổ `168px` (`1.87x`) + hút + `385223 (Choáng 1000ms)` |
| Slot 2 (Space) | `385301` | Tụ lực Khiên & Nổ Sóng | `60 MP` | `15000ms` | Tụ lực tối đa `3000ms` (có thể thả sớm sau `>= 750ms` qua `385321`), `385315 (Khiên 100% MaxHP giảm dần 5%/250ms trong 5000ms)`, nổ `1.145 * (1+ratio)` trong bán kính `120 + 240*ratio`, `385302 (Choáng 1500ms)` |
| Slot 10 (R) | `385401` -> `385411` -> `385421` | Tam Liên Kích Đinh Ba | `30 MP` (lần 1), `0 MP` (lần 2, 3) | `8000ms` (khi kết thúc chuỗi) | 3 pha trong cửa sổ `3000ms`, cách nhau `500ms`. Bước tiến `36px`, nón `180°` (`168px`/`192px`), sát thương `1.01 * 1.25^phase`, trúng địch hồi máu thiếu (`5%/10%`), `+10/+20 MP`, giảm `10%` CD còn lại của E và Space |

---

## 2. Chi tiết từng Kỹ năng & Bị động trong Python (`aquaman_actions.py`)

### 2.1. Tài nguyên & Hồi Năng lượng (`aqua_energy`)
- Khi spawn (`on_spawn`):
  - `self.shots = 0`, `self.ready = 0`, `self.r_phase = 0`, `self.r_window = 0`, `self.r_next = 0`, `self.whirl = None`.
  - Bắt đầu timer `aqua_energy` lặp mỗi `3000ms`: nếu còn sống thì hồi `+5 MP` (không vượt quá `max_mp = 100`).
  - **Lưu ý đối chiếu:** XML `TankUpTemplate` ghi `iMpRecover=10, iMpRecInterv=3000`, nhưng Python hardcode `gain_mp(5)` trong `aqua_energy`. Triển khai Go theo đúng logic chiến đấu Python (`+5 MP / 3000ms`).

### 2.2. Nội tại (`385101`) & Đánh thường (`385100` / `385111`)
- **Đánh thường (`385100`):**
  - Bắn đạn thường `385100` về hướng mục tiêu, sát thương `1.0 * attack` (`physical`).
  - Khi trúng địch (`on_hit`): hồi `+5 MP`.
  - Bộ đếm `shots`: tăng `shots = (shots + 1) % 3`.
  - Khi `shots == 2` (tức đã bắn 2 phát thường, phát kế tiếp là phát thứ 3): gắn buff `385121 (Đổi Slot 0 sang 385111)` lên bản thân (`SlotSwap` 1579/1572).
- **Đòn đánh thứ 3 cường hóa (`385111`):**
  - Bắn đạn cường hóa `385111`:
    - `through_walls = True` (xuyên tường)
    - `pierce = True` (xuyên qua nhiều mục tiêu, không vỡ khi trúng địch đầu tiên)
    - `range = 480`, `life = 700ms`
    - Sát thương `1.5 * attack` (`physical`).
  - Khi bắn phát cường hóa: gỡ buff `385121 (Đổi Slot 0 sang 385111)`, `385122 (Buff hỗ trợ đòn thứ 3)`, trả Slot 0 về `385100`, reset `shots = 0`.
  - Khi trúng địch (`on_hit` của `385111`):
    - Gắn buff `385112 (Trói chân 250ms)` lên mục tiêu trúng đòn.
    - Hồi máu bản thân `+3% MaxHP` (trên mỗi lần trúng đạn, hoặc theo hit).
    - Hồi `+5 MP`.

### 2.3. Kỹ năng E (`385201`) — Lướt Sóng & Xoáy Nước
- **Chi phí & Hồi chiêu:** `20 MP`, Cooldown `8000ms`.
- **Pha 1 — Lướt (`385201`):**
  - Tính điểm đích cố định `dest = aimed(start, target, 480, fixed=True)` (luôn lướt đủ 480px theo hướng chỉ định, có cắt va chạm tường).
  - Di chuyển với tốc độ `960` (`MoveType = 3`), thời gian `duration = dist * 1000 / 960` (tối đa `500ms`).
  - Gắn buff `385202 (Trạng thái đang lướt E)` trong thời gian `duration`.
  - Nếu bị CC cắt ngang khi đang lướt -> hủy timer `aqua_land`.
- **Pha 2 — Hạ cánh (`aqua_land` tại `t + duration`):**
  - Thi triển kỹ năng vùng `385211`: hình tròn bán kính `168px` quanh vị trí hạ cánh, gây `1.35 * attack` (`physical`).
  - Triệu hồi vật thể xoáy nước `SceneItem` ID `385212 (Vật thể xoáy nước)` tại vị trí hạ cánh, gắn buff `385213 (Hiệu ứng xoáy nước)`.
  - Đặt timer `aqua_whirl` sau `1000ms`.
- **Pha 3 — Xoáy nước nổ & Hút (`aqua_whirl` tại `t + duration + 1000ms`):**
  - Hủy vật thể `385212 (Vật thể xoáy nước)` (`destroyed = True` -> phát hiệu ứng `sceneItem_si_haiwang_e02`).
  - Gây sát thương vòng tròn bán kính `168px`: `1.87 * attack` (`physical`).
  - **Hút địch:** Tất cả địch còn sống trong bán kính `168px` (không miễn nhiễm khống chế) bị kéo về tâm xoáy nước (`MoveType = 5`, `ClipTankMotion` tới vị trí xoáy).
  - Gắn buff `385223 (Choáng 1000ms)` lên các địch trúng chiêu.

### 2.4. Kỹ năng Space (`385301` / `385321`) — Tụ lực Khiên & Sóng Xung Kích
- **Chi phí & Hồi chiêu:** `60 MP`, Cooldown `15000ms`.
- **Pha tụ lực (khi kích hoạt `385301`):**
  - Ghi nhận thời điểm bắt đầu tụ lực `ready = now_ms`.
  - Khóa di chuyển (`speed = 0`) và cấm đánh thường (`blocked('attack') = True`) thông qua bộ buff `CHARGE`:
    - `385311 (Miễn nhiễm khống chế khi tụ lực)`
    - `385312 (Hiệu ứng hình ảnh tụ lực Space)`
    - `385313 (Đổi nút Space Slot 2 sang 385321 để thả sớm)`
    - `385314 (Khóa di chuyển và đánh thường khi đang tụ lực)`
    - `385316 (Khóa thả sớm trong 750ms đầu tụ lực)`
  - Cấp **Khiên `385315 (Khiên 100% MaxHP giảm dần 5%/250ms trong 5000ms)`** (lưu ý: khiên vẫn tiếp tục tồn tại đến hết 5s ngay cả sau khi đã thả sóng!).
  - Sau `750ms` tụ lực: cho phép người chơi bấm Space (`385321`) lần 2 để thả sớm (`BypassMPCost`, `BypassCooldown`).
  - Nếu không bấm thả, tự động thả ở `3000ms`.
- **Pha giải phóng (`_release`):**
  - Gỡ toàn bộ buff `CHARGE`: `385311 (Miễn CC)`, `385312 (FX tụ lực)`, `385313 (Đổi nút Space)`, `385314 (Khóa di chuyển/đánh)`, `385316 (Khóa 750ms đầu)`.
  - Trả nút Space về `385301`.
  - Tính tỷ lệ tụ lực `ratio = min(1.0, elapsed / 3000.0)`.
  - Bán kính nổ: `radius = 120 + 240 * ratio` (từ `120px` đến `360px`).
  - Sát thương: `1.145 * (1.0 + ratio) * attack` (`physical`, từ `1.145x` ở 0s đến `2.29x` ở 3s).
  - Gắn buff `385302 (Choáng 1500ms)` và `385303 (Hiệu ứng nổ Space 900ms)` lên địch trúng chiêu.

### 2.5. Kỹ năng R (`385401` -> `385411` -> `385421`) — Đinh Ba Liên Kích
- **Chi phí & Hồi chiêu:** Lần đầu `385401` tốn `30 MP`; các lần nối chiêu (`385411`, `385421`) tốn `0 MP` (`BypassMPCost`, `BypassCooldown`). Cửa sổ combo `3000ms`, delay nội bộ giữa 2 lần chém `500ms`. Khi kết thúc chuỗi (hết cửa sổ `3000ms` hoặc dùng xong lần 3) mới bắt đầu hồi chiêu `8000ms` cho Slot 10.
- **Cơ chế mỗi pha (`phase = 0, 1, 2`):**
  - Bước lướt ngắn `36px` về hướng chỉ định với tốc độ `240` (`MoveType = 3`).
  - Quét hình nón `180°` phía trước:
    - Pha 0 (`385401`): bán kính `168px`, sát thương `1.01 * attack` (`physical`).
    - Pha 1 (`385411`): bán kính `168px`, sát thương `1.01 * 1.25 * attack = 1.2625 * attack` (`physical`).
    - Pha 2 (`385421`): bán kính `192px`, sát thương `1.01 * 1.25^2 * attack = 1.578125 * attack` (`physical`).
  - **Hiệu ứng khi trúng ít nhất 1 địch:**
    - **Hồi máu theo % máu đã mất (missing HP):** `5% * (max_hp - hp)` ở pha 0/1; `10% * (max_hp - hp)` ở pha 2.
    - **Hồi MP:** `+10 MP` ở pha 0/1; `+20 MP` ở pha 2.
    - **Giảm hồi chiêu (Bị động ẩn của R):** Giảm `10%` thời gian hồi chiêu còn lại của **E (Slot 1)** và **Space (Slot 2)** (`remaining * 0.9`) cho mỗi mục tiêu/lần trúng.
    - **Khống chế:**
      - Pha 0, 1: đẩy lùi địch (không miễn nhiễm CC) `36px` theo hướng chém (`speed = 240, MoveType = 1`).
      - Pha 2: làm choáng địch bằng buff `385423 (Choáng 500ms)`.
  - **Chuyển pha:**
    - Nếu pha `< 2` và trúng địch (hoặc mở khóa combo theo Python `if hit and phase < 2`): mở cửa sổ `r_window = 3000ms`, gắn buff `385402 (Đổi Slot 10 sang R2 - 385411)` hoặc `385412 (Đổi Slot 10 sang R3 - 385421)` + `385408 (Delay nội bộ 500ms giữa 2 lần chém)`.
    - Nếu pha `== 2` hoặc hết `r_window` mà chưa dùng tiếp: gỡ buff combo, trả R về `385401`, đặt cooldown `8000ms` cho Slot 10.

---

## 3. Các Trường hợp Biên & Ràng buộc Bắt buộc khi Port sang Go
1. **CC / Tử vong giữa chừng:**
   - Đang lướt E (`385201`) mà chết hoặc bị choáng -> hủy `aqua_land`, xóa state lướt.
   - Đang tụ lực Space (`385301`) mà chết -> gỡ toàn bộ `CHARGE` buffs, trả nút Space về `385301`, đặt cooldown `15000ms`. (Lưu ý: đang tụ lực có `385311` miễn nhiễm CC nên không bị CC ngắt, nhưng vẫn có thể bị chết).
   - Khiên `385315` suy giảm định kỳ `5% MaxHP / 250ms`: nếu khiên vỡ trước hoặc actor chết -> dừng timer suy giảm.
2. **Xuyên tường & Xuyên mục tiêu đạn `385111`:**
   - Phải kiểm tra engine Go (`battle_tick.go`) có hỗ trợ `ThroughWalls` và `Pierce` cho đạn không; nếu chưa có thì bổ sung sạch sẽ vào `FireEvent` / `BulletFlight`.
3. **Nút Space thả sớm (`385321`) & R combo (`385411`/`385421`):**
   - Trong `handler_battle.go`, lần bấm Space thứ 2 hoặc bấm R2/R3 khi đang trong cửa sổ hợp lệ cần `BypassCooldown` & `BypassMPCost` để không bị server chặn bởi CD/MP của skill gốc.
4. **Cắt va chạm tường (`ClipTankMotion`) & `ClearTankLanding`:**
   - Lướt E (`480px`), bước lướt R (`36px`), đẩy lùi R (`36px`), và kéo xoáy nước E2 phải dùng `ClipTankMotion` / `ClearTankLanding` để không kẹt vào tường hoặc xuyên ra ngoài bản đồ.
