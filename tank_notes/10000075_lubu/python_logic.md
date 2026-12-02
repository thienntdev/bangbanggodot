# Lữ Bố (`10000075` — `LuBuActions`) — Đặc Tả Logic Python & Dữ Liệu Gốc

## 1. Thông tin chung & Chỉ số cấu hình

| Thuộc tính | Giá trị | Nguồn |
| :--- | :--- | :--- |
| **TankID** | `10000075` | `garage.json`, `tank_stats.go` |
| **Tên / Vai trò** | **Lữ Bố** (`Lu Bu`) — *Chiến Sĩ Bạo Phát Bạo Kích* | `garage.json` (`tanks.10000075`) |
| **Class Python** | `LuBuActions` | [`BangBang_Offline/server/lubu_actions.py`](../../BangBang_Offline/server/lubu_actions.py) |
| **Hệ sát thương** | **Vật lý (`physical`)** — dùng `Attack` & `Pierce` trên toàn bộ đòn đánh thường và 3 chiêu E / Space / R | `lubu_actions.py`, `garage.json` |
| **Hệ tài nguyên / Mana** | **MP = 100**, hồi thụ động **`+10 MP` mỗi `5000ms`** (`lubu_regen`); đánh thường trúng `+5 MP` (Python cường hóa `+15 MP`, mô tả & Go `+10 MP`), R trúng mỗi mục tiêu `+20 MP` | `lubu_actions.py`, `garage.json` |
| **Danh sách Skin (`looks.10000075`)** | Base (`573` — `lvbu03..05`), `574` (`Lữ Bố II` — `2907511`), `575` (`Lữ Bố III` — `2907512`), `10637` (`Thiên Ma Lữ Bố` — `2907513`, `_pf01`), `10638` (`Kẻ Diệt Thần` — `2907514`, `_pf02`), `10791` (`Cơ Giáp Lữ Bố`), `10723` (`2907515` trong `skin_catalog.go`) | `garage.json`, `skin_catalog.go` |

### Bảng chỉ số gốc (Cấp 1 — `garage.json` `levels.10000075["1"]` & `tank_stats.go:73`)

| HP | Công VL (`Attack`) | Công NL (`EnergyAtk`) | Xuyên VL (`Pierce`) | Xuyên NL (`EnergyPen`) | Giáp VL (`Armor`) | Giáp NL (`EnergyDef`) | Tốc bắn (`FireRateMS`) | Tốc chạy (`MoveSpeed`) | Tầm bắn (`Range`) | MP |
| :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `3325` | `243` | `107` | `33` | `18` | `227` | `206` | `900ms` | `160` | `336px` | `100` |

### Bảng mã ID Kỹ năng, Buff & SceneItem

- **Slot kỹ năng (`SLOTS`):** `0: 349100` (Đánh thường), `1: 349201` (E), `2: 349301` (Space), `10: 349401` (R), `349101` (Nội tại).
- **SkillID phụ / pha 2:** `349121` (Đánh thường cường hóa), `349211` (E lần 2 — *Hoành Tảo Thiên Quân*).
- **BuffID:**
  - `349101`: Buff gốc nội tại (*Nhất Kỵ Đương Thiên*, gắn sẵn trên Lữ Bố).
  - `349111`: Buff cường hóa đòn đánh thường kế tiếp (đổi slot 0 sang `349121`, `buff/buff_sjed` trên bản thân).
  - `349112`: Buff khiên hấp thụ sát thương `15% MaxHP` trong `1500ms` (`buff/buff_lvbu01` trên bản thân).
  - `349113`: Buff ẩn đi kèm cường hóa đòn đánh thường (mở rộng phạm vi/hiệu ứng).
  - `349114`: Buff ẩn đi kèm cường hóa đòn đánh thường (chỉ số cộng thêm).
  - `349203`: Làm chậm `50%` trong `2500ms` (`0,5s` hất tung + `2s` sau tiếp đất, `buff/slow01` trên địch trúng E1).
  - `349204`: Buff kích hoạt recast E2 (`349211` — *Hoành Tảo Thiên Quân*, thời hạn `3000ms` trong `buff_data.go`).
  - `349205`: Hất tung `500ms` trên địch trúng E1 (`show[349205] = [1, 500]`).
  - `349302`: Trạng thái không thể bị chọn làm mục tiêu (`EffectType=56`) trong `1000ms` tụ lực Space trên bản thân.
  - `349322`: Hất tung `1000ms` trên địch trúng Space (`show[349322] = [1, 1000]`).
  - `349323`: Làm chậm `50%` trong `3000ms` (`1s` hất tung + `2s` sau tiếp đất, `buff/slow01` trên địch trúng Space).
  - `349402`: Định thân `1000ms` (`buff/buff_lvbu02` trên địch trúng R).
- **SceneItem ID:**
  - `349311`: Vòng cảnh báo tụ lực Space tại điểm đáp (`item/si_lvbu01`, bán kính `192px`, nổ `remove/sceneItem_si_lvbu02` khi hết hạn `1000ms`).

---

## 2. Mô tả chiêu thức FULL TEXT (`garage.json`) & Logic Python (`lubu_actions.py`)

### 2.1. Nội tại (`349101` — *Nhất Kỵ Đương Thiên*) & Đánh thường (`349100` / `349121`)

> **Mô tả FULL TEXT (`garage.json` `skills.349101`):**
> *"Nhất Kỵ Đương Thiên — Phạm vi phán đoán của viên đạn lớn hơn, gây sát thương diện tích. Mỗi lần Kỹ Năng được tung ra, Đánh thường tiếp theo sẽ chí mạng.*
> *Tính chất: Không | Loại sát thương: Vật Lý | Vật thể bay: Không*
> *Phạm vi trúng của đạn đánh thường của Lữ Bố được mở rộng; khi trúng mục tiêu, gây 100% Sát Thương Vật Lý lên mục tiêu và kẻ địch xung quanh.*
> *Khi kỹ năng của Lữ Bố gây sát thương, bản thân nhận khiên hấp thụ sát thương bằng 15% máu tối đa trong 1,5 giây, đồng thời đòn đánh thường kế tiếp có tầm xa hơn, gây chí mạng 1,5 lần và hồi 10 điểm năng lượng.*
> *Mỗi 5 giây hồi 10 điểm năng lượng; đánh thường gây sát thương hồi 5 điểm năng lượng.*
> *Sát thương chí mạng gây lên công trình giảm 50%."*

- **Logic Python (`lubu_actions.py`):**
  - `_empower` được gọi **ngay khi tung bất kỳ kỹ năng nào** (E1, E2, Space, R):
    - Tạo khiên `349112 (Khiên 15% MaxHP)`, gắn `349111 (Đổi slot 0 -> 349121)`, `349113`, `349114`.
  - **Đánh thường (`349100`):** tầm `336px`, tốc đạn chuẩn (`FlyRange=336`, `LifeTime=600ms`), `1.0 * Attack` (`school='physical', basic=True`). Khi đạn trúng: splash vòng tròn `96px` quanh điểm trúng và hồi `+5 MP`.
  - **Đánh thường cường hóa (`349121`):** tầm `480px` (`LifeTime=750ms`), Python tính **`2.0 * Attack`** (`power*(2 if enhanced else 1)`, không ép crit — trong khi `garage.json` & `skill_effect_data.go` là `1.5x` chí mạng), splash vòng tròn `120px`, hồi **`+15 MP`** (mô tả ghi `+10 MP`), và nếu đánh trúng (`if landed`) thì giảm thẳng **`cooldowns[slot] -= 1000ms`** cho các slot `[1, 2, 10]`.

### 2.2. Chiêu E (`349201` / `349211` — *Bạo Nộ Đả Kích* / *Hoành Tảo Thiên Quân*)

> **Mô tả FULL TEXT (`garage.json` `skills.349201`):**
> *"Bạo Nộ Đả Kích — Dịch chuyển đến vị trí được chỉ định, gây sát thương cho kẻ địch trong phạm vi và kích hoạt Sweep Annihilation.*
> *Tính chất: Kỹ năng | Loại sát thương: Vật Lý | Vật thể bay: Không*
> *Dịch chuyển tức thời tới vị trí chỉ định trong phạm vi, gây 155% Sát Thương Vật Lý lên kẻ địch xung quanh và hất tung mục tiêu 0,5 giây; trong 2 giây sau khi tiếp đất, mục tiêu bị làm chậm 50%.*
> *Khi Bạo Nộ Đả Kích gây sát thương thành công, kích hoạt kỹ năng 【Hoành Tảo Thiên Quân】.*
> *Hoành Tảo Thiên Quân: Gây 158% Sát Thương Vật Lý lên mọi kẻ địch trong vùng bán nguyệt chỉ định; mỗi mục tiêu địch trúng phải hồi máu bằng 15% máu đã mất.*
> *Sát thương gây lên công trình giảm 75%."*

- **Logic Python (`lubu_actions.py`):**
  - **Lần 1 (`349201`):** `CoolTime = 8000ms`, `MpCost = 30`. Gọi `_empower`. Tính `aimed(start, dest, 240)` (`fixed=False`), sau `50ms` windup (`ready=1`) dịch chuyển tới `blink_destination`, gây AOE tròn `168px` `1.55 * Attack` + `349205 (Hất tung 500ms)` + `349203 (Làm chậm 50% 2500ms)`. **Chỉ khi `landed` (trúng >= 1 địch)** mới cấp buff `349204 (Mở khóa E2)`.
  - **Lần 2 (`349211`, khi có `349204`):** `0 MP`, `0 CD`. Gọi `_empower`. Quét bán nguyệt `180°` bán kính `168px` gây `1.58 * Attack`; **với mỗi mục tiêu trúng đòn**, hồi `15% * (max_hp - hp)`.

### 2.3. Chiêu Space (`349301` — *Quỷ Thần Giáng Lâm*)

> **Mô tả FULL TEXT (`garage.json` `skills.349301`):**
> *"Quỷ Thần Giáng Lâm — Sau khi nạp năng lượng, hãy nhảy đến vị trí mục tiêu và hạ gục kẻ địch xung quanh vị trí mục tiêu.*
> *Tính chất: Kỹ năng | Loại sát thương: Vật Lý | Vật thể bay: Không*
> *Tụ lực 1 giây rồi nhảy tới vị trí chỉ định, gây 388% Sát Thương Vật Lý lên kẻ địch trong phạm vi và hất tung chúng 1 giây; trong 2 giây sau khi tiếp đất, tốc độ di chuyển của kẻ địch giảm 50%.*
> *Trong lúc thi triển kỹ năng không thể bị chọn làm mục tiêu."*

- **Logic Python (`lubu_actions.py`):**
  - `CoolTime = 25000ms`, `MpCost = 50`. Gọi `_empower`.
  - Tính `aimed(start, dest, 720)` (`fixed=False`). Trong `1000ms` tụ lực: `untargetable=True, damage_immune=True, cc_immune`, tạo SceneItem `349311 (Vòng cảnh báo 192px)` tại điểm đáp và gắn `349302 (Không thể bị chọn làm mục tiêu)` lên bản thân.
  - Sau `1000ms`: đáp xuống điểm đích, gây AOE tròn `192px` `3.88 * Attack` + `349322 (Hất tung 1000ms)` + `349323 (Làm chậm 50% 3000ms)`.

### 2.4. Chiêu R (`349401` — *Tuy Viễn Tất Tru*)

> **Mô tả FULL TEXT (`garage.json` `skills.349401`):**
> *"Tuy Viễn Tất Tru — Ném cây kích, gây sát thương lên kẻ địch trên đường đi và khiến chúng bất động. Mỗi kẻ địch trúng đòn sẽ nhận được một lá chắn.*
> *Tính chất: Kỹ năng | Loại sát thương: Vật Lý | Vật thể bay: Có*
> *Kỹ năng gồm hiệu ứng bị động và chủ động.*
> *Bị động: Phạm vi trúng của đạn đánh thường của Lữ Bố được mở rộng; khi trúng mục tiêu, gây 100% Sát Thương Vật Lý lên mục tiêu và kẻ địch xung quanh. Sau khi thi triển kỹ năng, Lữ Bố nhận khiên hấp thụ sát thương bằng 15% máu tối đa trong 1,5 giây, đồng thời đòn đánh thường kế tiếp có tầm xa hơn, gây chí mạng 1,5 lần và hồi 10 điểm năng lượng; nếu đòn đánh thường đó gây sát thương còn giảm 1 giây hồi chiêu mọi kỹ năng. Mỗi 5 giây hồi 10 điểm năng lượng; đánh thường trúng mục tiêu hồi 5 điểm năng lượng.*
> *Chủ động: Ném họa kích về hướng chỉ định, gây 184% Sát Thương Vật Lý lên mọi kẻ địch trên đường đi và Định Thân chúng 1 giây. Mỗi mục tiêu trúng phải hồi 20 điểm năng lượng.*
> *Sát thương gây lên công trình giảm 75%."*

- **Logic Python (`lubu_actions.py`):**
  - `CoolTime = 6000ms`, `MpCost = 20`, tầm `480px` (`LifeTime=700ms`). Gọi `_empower`.
  - Bắn đạn xuyên mục tiêu & **xuyên tường (`through_walls=True`)**, gây `1.84 * Attack` (`school='physical'`, không phải `basic`).
  - Trúng mỗi mục tiêu: gắn `349402 (Định thân 1000ms)` và hồi `+20 MP` cho Lữ Bố.
