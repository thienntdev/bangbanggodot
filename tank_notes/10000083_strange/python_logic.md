# Doctor Strange (`10000083` — `StrangeActions`) — Logic Python, Thông số XML & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000083` (`STRANGE`, `cls=1`, `type=2`, `sort=58`, `hard=3`, vai trò: *Pháp Sư Bạo Phát Dịch Chuyển*)
- **Python class**: `StrangeActions`, `StrangeShadow` ([strange_actions.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/strange_actions.py)) & Bot AI ([bot_ai16.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/bot_ai16.py))
- **Slots**: `{0: 357100, 1: 357201, 2: 357301, 10: 357401}` (`skills: [357201, 357301, 357101, 357401]` trong `garage.json`)
- **Chỉ số Lv1 (`TankUpTemplate_table.xml` → `tank_stats.go:81`)**:
  - `HP: 2950`, `Armor: 152`, `Attack: 132`, `Pierce: 18`
  - `EnergyDef: 179`, `EnergyAtk: 254`, `EnergyPen: 30`
  - `FireRateMS: 1000`, `MoveSpeed: 160`, `MP: 100`, `Range: 480`
  - *(Lưu ý: `garage.json` chỉ lưu `attrs` hiển thị radar `[625, 940, 565, 315, 315, 250]`, thông số chiến đấu server dùng chuẩn từ `TankUpTemplate_table.xml`.)*

---

## 2. Nguyên văn mô tả `garage.json` (Short + Long Description)

- **`357101` (Ma Pháp Dâng Trào — Passive)**:
  - Short: `""`
  - Full: `Tính chất: Không Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Doctor Strange đặc biệt nhạy cảm với năng lượng ma pháp: mỗi lần thi triển kỹ năng có thể cảm nhận đơn vị tàng hình trong phạm vi 480 quanh bản thân, khiến chúng không thể ẩn mình trong 1 giây. Doctor Strange nhìn thấu bí ẩn của ma pháp, miễn nhiễm mọi hiệu ứng câm lặng, nhưng thời gian chịu các hiệu ứng khống chế khác tăng 25%. Kỹ năng của Doctor Strange trúng mục tiêu giúp bản thân nhận khiên hấp thụ 10% máu tối đa trong 2 giây. Khi khiên biến mất hoặc được làm mới sẽ phát nổ, gây Sát Thương Năng Lượng bằng 50% công Năng Lượng lên kẻ địch trong phạm vi.`
- **`357201` (Thời Không Vặn Xoắn / Thời Không Truyền Tống — Slot E, CD 8000ms)**:
  - Short: `Để lại một bản sao phía sau, dịch chuyển đến điểm mục tiêu và gây sát thương. Nếu bản sao sống sót, nó có thể trở lại vị trí ban đầu trong vòng 5 giây.`
  - Full: `Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER##COLOR_fff333_Thời Không Vặn Xoắn_END#: Doctor Strange mở cổng thời không dịch chuyển đến vị trí chỉ định và để lại một phân thân hư ảnh tại chỗ; khi tới nơi lập tức gây #EN_163%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch quanh bản thân, và trong #COLOR_00ff00_3 giây_END# tiếp theo Doctor Strange hút năng lượng từ không gian làm nổ tung thời không xung quanh, cứ mỗi #COLOR_00ff00_0,75 giây_END# gây #EN_50%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch trong phạm vi, đồng thời kích hoạt Thời Không Truyền Tống.#ENTER##ENTER##COLOR_fff333_Thời Không Truyền Tống_END#: Kỹ năng tồn tại #COLOR_00ff00_5 giây_END#. Nếu phân thân còn tồn tại, dùng kỹ năng sẽ quay về vị trí hiện tại của phân thân.#ENTER##ENTER#Phân thân có lượng máu bằng máu hiện tại của bản thân, bị phá sẽ biến mất và Doctor Strange không thể quay về vị trí phân thân. Phân thân có thể bị hiệu ứng kỹ năng làm di chuyển.`
- **`357301` (Lĩnh Vực Ma Pháp — Slot Space, CD 20000ms)**:
  - Short: `Gây sát thương và làm chậm kẻ địch trong khu vực được chỉ định. Nếu bạn vào khu vực này trong vòng 2 giây, bạn sẽ gây sát thương cho kẻ địch xung quanh.`
  - Full: `Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Kích hoạt lĩnh vực ma pháp chỉ định; sau #COLOR_00ff00_1 giây_END# gây #EN_203%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mọi kẻ địch trong lĩnh vực và giảm #COLOR_00ff00_50%_END# tốc độ di chuyển của chúng trong #COLOR_00ff00_2 giây_END#.#ENTER#Trong #COLOR_00ff00_4 giây_END# sau khi lĩnh vực được kích hoạt, nếu Doctor Strange đi vào phạm vi lĩnh vực thì có thể hút năng lượng ma pháp, gây thêm #EN_167%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch quanh bản thân và câm lặng chúng #COLOR_00ff00_2 giây_END#.#ENTER##ENTER#Mục tiêu địch trong lĩnh vực ma pháp chịu thêm #COLOR_00ff00_100%_END# sát thương từ 【Thời Không Vặn Xoắn】.`
- **`357401` (Thời Không Phóng Trục — Slot R, CD 6000ms)**:
  - Short: `Sau khi bắn trúng mục tiêu, mục tiêu sẽ bị đày sang một không gian khác.`
  - Full: `Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Có_END##ENTER##ENTER#Kỹ năng gồm hiệu ứng bị động và chủ động.#ENTER##ENTER##COLOR_fff333_Bị động_END#: Kỹ năng của Doctor Strange trúng mục tiêu giúp bản thân nhận khiên hấp thụ #COLOR_00ff00_10%_END# máu tối đa trong #COLOR_00ff00_2_END# giây. Khi khiên biến mất hoặc được làm mới sẽ phát nổ, gây #EN_25%_ER# #COLOR_fff333_Sát Thương Chuẩn_END# lên kẻ địch trong phạm vi và giảm #COLOR_00ff00_25%_END# tốc độ di chuyển của mục tiêu trong #COLOR_00ff00_1,5_END# giây, làm chậm cộng dồn tối đa #COLOR_00ff00_3_END# lần.#ENTER#Doctor Strange đặc biệt nhạy cảm với năng lượng ma pháp: mỗi lần thi triển kỹ năng có thể cảm nhận đơn vị tàng hình trong phạm vi #COLOR_00ff00_360_END# quanh bản thân, khiến chúng không thể ẩn mình trong #COLOR_00ff00_2_END# giây.#ENTER#Doctor Strange nhìn thấu bí ẩn của năng lượng ma pháp, miễn nhiễm mọi hiệu ứng câm lặng, nhưng thời gian chịu các hiệu ứng khống chế khác tăng #COLOR_fb0404_25%_END#.#ENTER##ENTER##COLOR_fff333_Chủ động_END#: Phóng một quả cầu năng lượng về hướng chỉ định; khi trúng lập tức gây #EN_144%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# và trục xuất mục tiêu vào dị không gian trong #COLOR_00ff00_1_END# giây. Trong #COLOR_00ff00_2 giây_END# sau khi mục tiêu ra khỏi dị không gian, tốc độ di chuyển của nó giảm #COLOR_00ff00_50%_END#, đồng thời đòn đánh thường kế tiếp của Doctor Strange gây thêm #COLOR_00ff00_100%_END# sát thương lên nó và hồi cho bản thân #EN_150%_ER# máu.#ENTER##ENTER##COLOR_fb0404_Mục tiêu đang ở dị không gian không chịu tác dụng của bất kỳ kỹ năng nào._END#`

---

## 3. Chi tiết Logic Python (`strange_actions.py`, `bot_ai16.py`, `battle_runtime.py`)

1. **Bị động (`on_spawn`, `reject_buff`, `_grant_shield`, `remove_buff`, `_reveal`)**:
   - Spawn cài `357101`, `357102`, `357103`; đồng thời phát `_cooldown(0, True)` và `_cooldown(1, True)` (`strange_actions.py:32-38`).
   - `357103`: `reject_buff` chặn buff địch có `nEffectType in ('35', '66')` (không chặn self-lock `357207` của E); `battle_runtime.py` `is_cc` kéo dài thêm `+25%` thời lượng mọi CC gây hại từ địch (kể cả slow và Exile `357402`).
   - Lá chắn `357111`: mỗi lần `_skill_hit` trúng mục tiêu còn sống (không phải `357402`), `_grant_shield` tháo `357111` cũ (kích nổ ngay nếu đang có), lưu `shield_power = power`, thêm `add_shield(357111, 0.1 * max_hp, 2000ms)`. Khi `357111` bị tháo (hết hạn, vỡ hoặc làm mới) và Strange còn sống: nổ bán kính `144px` tại vị trí live gây `0.25 * shield_power` sát thương chuẩn (`school='true'`), chồng debuff làm chậm `357132` (tối đa `3` stacks, `-25%` tốc độ/`1500ms`) và tự buff `357133` (`500ms`).
   - Soi tàng hình `357121`: kích hoạt khi cast E, E2, Space, R (`2000ms`); hàng đợi `strange_reveal` chạy ngay tại `t=0` rồi lặp mỗi `250ms` áp `357141` (`min(300, end-now)`) trong bán kính `360px` quanh vị trí live.

2. **Đánh thường (`357100` & cường hóa `357411`)**:
   - Slot 0: tầm cố định `480px`, `speed=686` (`round(480*1000/700)`), `LifeMS=700`, `school='energy'`, `basic=True`, `fire_interval(now)`.
   - Nếu đang có `357406` (`3000ms` từ R trúng đích): bắn `357411`, xóa `357406`. Khi trúng target mang đúng `r_marks[(target.id, target.generation)]` (`end > now` & `generation == flight['source_generation']` & target còn `357404`): nhân `2.0x` (`_empowered_hit`), xóa dấu ấn `357404`, hồi `round(power * 1.5)` máu cho Strange.

3. **Chiêu E (`357201` → E2 `357211`)**:
   - Windup `50ms` khóa di chuyển (`blocked` / `_speed = 0`), ngắt nhận `1583` nếu bị CC.
   - E1 (`strange_cast`): tạo `StrangeShadow` (`npc_template=357201`, kind `5`, `hp=self.hp`, `max_hp=self.max_hp`, `iAttack/iEgAtk/iArmor/iEgArmor/iCentesis/iEgCtsis` theo `combat_stat(..., now)`), sống `5000ms`, gửi `1556` kèm `m_hp`, `m_maxHp`, `m_ownerId` thực. Dịch chuyển blink tối đa `600px`, nổ `144px` gây `1.63x` `energy` (+ shield), gắn `357204` (`96px`), tự buff `357205..357208`, hẹn 4 xung `357221` tại `750/1500/2250/3000ms` (`144px` quanh vị trí live, `0.5x` — nhân đôi `1.0x` nếu địch có `357312` của chính Strange), bật `_reveal(now)` và swap slot 1 sang `357211` (`shadow['begin']+1000`, giữ nguyên `cooldowns[1] = 8s*CDR`).
   - E2 (`357211`): mở khóa sau `1000ms` nếu Shadow còn sống; windup `50ms` rồi dịch chuyển thẳng về vị trí live hiện tại của Shadow (không kẹp 600px), hủy Shadow, gỡ `357205`, bật `_reveal`, trả slot 1 về `357201` với cooldown còn lại thực tế của E1. Nếu Shadow bị phá hủy trước → `on_target_death` xóa `357205` và trả slot 1 về `357201` với cooldown còn lại.

4. **Chiêu Space (`357301` → `357305`)**:
   - Tầm `<= 600px`, đặt `SceneItem` `357301` (`1000ms`), bật `_reveal`, hẹn `strange_field_open` (chạy ngay cả khi Strange chết giữa chừng).
   - Tại `+1000ms`: xóa `357301`, nổ `144px` `2.03x` `energy` (+ shield) + gắn `357303` (`1s`) & `357304` (`-50%` tốc độ, `2s`), mở vùng `357305` (`4000ms`) + `357306`.
   - Tick mỗi `100ms` trong `4000ms`: gắn `357312` lên địch trong `144px`; nếu Strange còn sống, không mang `357402` (Exile) và bước từ ngoài vào trong `144px` (`inside and not cast['inside']`, hỗ trợ tái kích hoạt khi ra ngoài rồi vào lại trong 4s): gắn `357311`/`357323`, nổ `144px` quanh vị trí live gây `1.67x` `energy` (+ shield) và câm lặng kỹ năng địch `357322` (`EffectType=35`, `EffectValB=30`, `2000ms` — giữ đánh thường).

5. **Chiêu R (`357401`)**:
   - Đạn xuyên tường (`through_walls=True`), cố định `600px`, `speed=857`, `LifeMS=700`, `1.44x` `energy`, bật `_reveal`.
   - Trúng đích: gọi `_skill_hit` (vẫn cấp khiên `357111` trên NPC/robot lẫn tướng `DamageImmune` còn sống). Nếu là tướng còn sống: gắn `357406` (`3s`, swap slot 0 sang `357411`), tạo `r_marks` (`3s`), thử gắn `357402` Exile (`1000ms`, tăng thành `1250ms` nếu nạn nhân có `357103`):
     - Nếu `357402` dính: mục tiêu miễn mọi dmg/CC/đạn/AOE và bị khóa di chuyển/cast; tạo `357405` (Kind `4`) & hẹn `strange_exile_end` đúng lúc hết hạn thực tế `end`.
     - Nếu `357402` bị `CCImmune` từ chối: `end = now`, `strange_exile_end` chạy ngay và gắn đồng thời `357403` (`-50%` slow `2000ms`) + `357404` (`3000ms`).

6. **Bot AI (`bot_ai16.py`)**:
   - `desired_range`: `125` khi có Shadow (`357205`), `320` khi không có Shadow.
   - `recast`: cho phép Slot 1 recast E2 vượt CD E1 nếu `now >= shadow['begin'] + 1000`, Shadow sống, thỏa `retreat_point` (dịch `>=72px`, `closer || safer` và `near(end,300) <= near(pos,300)`) & `safe_endpoint` (`enemies(360) <= allies(360)+1`).

---

## 4. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

- **Mapping Skin (`skin_catalog.go:763-776`)**:
  - Gốc: `10000083` (`357*`)
  - Skin 1 (`10661`): `487*` (`_pf01`), Skin 2 (`10662`): `488*` (`_pf02`)
- **Spine Chassis (`a/c/`)**:
  - `5651.json` / `5651-0.webp`, `9651.json` / `9651-0..2.webp`
  - `5652.json` / `5652-0.webp`, `1009652.json` / `1009652-0.webp`
  - `5653.json` / `5653-0.webp`, `1009653.json` / `1009653-0..1.webp`
- **VFX & Scene Items (`a/e/`)**:
  - `buff/buff_boshi01*`, `buff_boshi02*`, `buff_boshi03*`, `buff_boshi05*`, `buff_boshi_b01*` (đều có bản gốc + `_pf01` + `_pf02`)
  - `bullet/bullet_boshi01@3*`, `bullet_boshi01_pf01@3*`, `bullet_boshi01_pf02@6*`, `bullet_boshi02@4*`, `_pf01@4*`, `_pf02@4*`
  - `face/boshi03*`, `boshi_pf01*`, `boshi_pf02*`
  - `item/si_boshi01*`, `si_boshi02*`, `si_boshi_r01*` (cùng `_pf01`, `_pf02`)
  - `use/skill_boshi01*`, `skill_boshi02*` (cùng `_pf01`, `_pf02`)
- **Icons & Thumbnails (`a/i/`, `a/l/`)**:
  - Icons buff/skill: `a/i/b/buff_boshi01/03*`, `a/i/s/skill_boshi01..03.webp`, `a/i/s4/skill_boshi01..03.webp`
  - Thumbs/Items: `a/l/t/boshi01..03.webp`, `boshi_pf01..02.webp`, `a/l/it/{boshiegg,boshi_pf_lock01,boshi_syk,ds_boshi,upitem_boshi_A}.webp`
- **Âm thanh riêng (`a/`)**: Không có file `.mp3`/`.ogg`/`.wav` riêng theo prefix `boshi`/`strange`/`651..653`/`357`.
