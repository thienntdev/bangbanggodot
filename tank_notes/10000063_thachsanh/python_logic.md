# Thạch Sanh (`10000063` / Hou Yi) — Python, XML, JSON & Assets Reference

> **Nguồn chuẩn đối chiếu:**
> - Python Runtime: [thachsanh_actions.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/thachsanh_actions.py), [bot_ai01.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/bot_ai01.py), [bot_ai.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/bot_ai.py), [battle_runtime.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/battle_runtime.py)
> - Dữ liệu XML & JSON: `TankBaseTemplate_table.xml`, `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `EffectTemplate_table.xml`, `BuffTemplate_table.xml`, [garage.json](file:///f:/Work/bangbang-godot/server/public/godot/a/l/garage.json)

---

## 1. Chỉ số Tank Lv1 & Xếp hạng (`10000063`)

- **Class / Role (`garage.json`):** `cls: 1`, `type: 1`, `hard: 2`, `sort: 37`, `pos: "Xạ Thủ Xuyên Thấu Thu Hoạch"`, `attrs: [1065, 440, 530, 315, 250, 405]`, `skills: [338201, 338301, 338401, 338101]`
- **Chỉ số Level 1 (`TankUpTemplate_table.xml` / [tank_stats.go](file:///f:/Work/bangbang-godot/server_game/game/tank_stats.go#L61)):**
  - `HP`: `2336` | `MP`: `100`
  - `Attack`: `293` | `Pierce`: `45` | `Armor`: `114`
  - `EnergyAtk`: `107` | `EnergyPen`: `18` | `EnergyDef`: `135`
  - `FireRateMS` (`iFireInterv`): `500` | `MoveSpeed`: `160` | `Range` (`nFireRange`): `552`

---

## 2. Mô tả gốc trong `garage.json` (VERBATIM FULL TEXT)

### Đánh thường & Bị động + R — `338101`: **Súc Thế Đãi Phát** (`cooldown: 8000`)
- **Mô tả ngắn:**
  > Lăn theo hướng chỉ định để xóa EKỹ Năng Thời gian hồi chiêu phục. Bạn có thể giải phóng nó khi bạn bị làm choáng.
- **Mô tả đầy đủ:**
  > Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Kỹ năng gồm hiệu ứng bị động và chủ động.#ENTER##ENTER##COLOR_fff333_Bị động_END#: #ENTER#Tốc độ bay của đạn đánh thường tăng #COLOR_00ff00_50%_END#, sát thương đánh thường tăng #COLOR_00ff00_50%_END#.#ENTER#Chuẩn Xác: đánh thường có #COLOR_00ff00_25%_END# tỉ lệ trúng điểm yếu của mục tiêu, gây chí mạng #COLOR_00ff00_1,5_END# lần; hạ gục mục tiêu sẽ cộng dồn #COLOR_00ff00_5%_END# tỉ lệ chí mạng trong #COLOR_00ff00_5 giây_END#, tối đa #COLOR_00ff00_5_END# lớp.#ENTER##ENTER##COLOR_fff333_Chủ động_END#: Lộn một đoạn ngắn về hướng chỉ định, trong #COLOR_00ff00_2 giây_END# tăng #COLOR_00ff00_50%_END# tốc độ di chuyển và giảm #COLOR_00ff00_50%_END# sát thương kỹ năng phải chịu, đồng thời lập tức xóa hồi chiêu 【E Tiễn Vô Hư Phát】.#ENTER##ENTER#Có thể thi triển kỹ năng này khi đang bị choáng.

### Kỹ năng E — `338201`: **Tiễn Vô Hư Phát** (`cooldown: 8000`)
- **Mô tả ngắn:**
  > Bắn 5 mũi tên, mỗi mũi tên gây sát thương và làm chậm. Có giới hạn trên về lượng sát thương mà một kẻ địch có thể nhận được.
- **Mô tả đầy đủ:**
  > Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_ffae0d_Vật Lý_END##ENTER#Vật thể bay: #COLOR_1bc38e_Có_END##ENTER##ENTER#Bắn tỏa ra #COLOR_00ff00_5_END# mũi tên, mỗi mũi trúng kẻ địch gây #PH_150%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# và giảm #COLOR_00ff00_50%_END# tốc độ di chuyển của nó trong #COLOR_00ff00_2 giây_END# (giảm dần theo thời gian).#ENTER##ENTER#Gây tối đa #PH_225%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# lên cùng một kẻ địch.#ENTER##ENTER#Kỹ năng này không thể chí mạng.

### Kỹ năng Space — `338301`: **Bách Bộ Xuyên Dương** (`cooldown: 30000`)
- **Mô tả ngắn:**
  > Khôi phục sự sống và đạt được trạng thái đi qua Dương trăm bước. Tiêu diệt kẻ địch trong trạng thái này sẽ thiết lập lại Kỹ Năng RK và nhận được hiệu ứng chí mạng.
- **Mô tả đầy đủ:**
  > Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Lập tức hồi #COLOR_00ff00_25%_END# máu cho bản thân và nhận trạng thái Cuồng Nhiệt Báo Thù trong #COLOR_00ff00_10 giây_END#. Trong trạng thái này, tốc độ di chuyển của Thạch Sanh tăng #COLOR_00ff00_25%_END#, công Vật Lý tăng #COLOR_00ff00_25%_END#, sát thương phải chịu giảm #COLOR_00ff00_25%_END#, đồng thời bắn ra mũi tên mạnh hơn có thể xuyên mục tiêu; mỗi lần xuyên qua một mục tiêu, sát thương của mũi tên giảm #COLOR_fb0404_25%_END#.#ENTER##ENTER#Nếu hạ gục kẻ địch trong trạng thái Bách Bộ Xuyên Dương, lập tức xóa hồi chiêu 【R Súc Thế Đãi Phát】 và kéo dài trạng thái Bách Bộ Xuyên Dương #COLOR_00ff00_5 giây_END#, đồng thời trong #COLOR_00ff00_5 giây_END# nhận thêm #COLOR_00ff00_25%_END# sát thương chí mạng và #COLOR_00ff00_25%_END# hút máu đánh thường.#ENTER##ENTER#Trong trạng thái Bách Bộ Xuyên Dương không thể nhận hiệu ứng liên xạ hoặc tán xạ.#ENTER##ENTER##COLOR_fb0404_Sát thương gây lên công trình giảm 75%._END#

### Bị động bổ trợ — `338401`: **Bách Bộ Xuyên Dương (Bị động)** (`cooldown: 0`)
- **Mô tả ngắn:** *(rỗng)*
- **Mô tả đầy đủ:**
  > Tính chất: Không Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Ở trạng thái Bách Bộ Xuyên Dương, hạ gục kẻ địch sẽ kéo dài thời gian Bách Bộ Xuyên Dương, đồng thời trong 5 giây nhận thêm 70 tỉ lệ chí mạng và xóa hồi chiêu 【Súc Thế Đãi Phóng (Đại Nhật Kim Ô)】.

---

## 3. Phân tích Logic Python + XML (`ThachSanhActions`)

### SkillTemplate & EffectTemplate
- `338100` (Basic thường): `iLifeTime=700, iRange=580, iFlyRange=580, iWidth=48, fEffect=338100` -> `EffectTemplate`: `iEffect=2, iHarmType=1, iAddType=1, fAddVal=1.5, nBuildingAmend=100`. Python `thachsanh_actions.py:138-144` nhân `speed_multiplier=1.5` -> `round(580 * 1500 / 700) = 1243 px/s`, tầm cố định `580`, chặn tường tĩnh, gây `1.5x` sát thương vật lý (`basic=True`).
- `338311` (Basic Space): `iLifeTime=700, iRange=552, iFlyRange=552, iWidth=48, fEffect=338311` -> `EffectTemplate`: `iEffect=2, iHarmType=1, iAddType=1, fAddVal=1.5, nBuildingAmend=25, iRecursionVal=75`.
  - Tốc độ `round(552 * 1500 / 700) = 1183 px/s`, tầm cố định `552`.
  - Theo XML (`nBuildingAmend=25`, `iRecursionVal=75`) & `garage.json`: xuyên mục tiêu (`Piercing`), mỗi lần xuyên giảm `25%` (`PierceDecay = 0.75`), lên công trình giảm `75%` (`StructureDmgMult = 0.25`).
  - Python `thachsanh_actions.py:101-115`: dừng tại tường cứng (`wall_contact(start, end)`) và sắp xếp tất cả va chạm player/NPC theo `hit` tăng dần dọc đường bay.
- `338201` (E): `iCoolTime=8000, iLifeTime=750, iRange=600, iFlyRange=600, iSRangeParam=30, iMultiType=2, iMultiParam=30, iCount=5, fEffect=338201` (`nFlag=24` -> NoCrit, `iRecursionVal=34`).
  - Bắn 5 tia góc `(-15, -7.5, 0, +7.5, +15)` độ, tốc độ `800 px/s`, tầm `600`, mỗi tia `1.5x` sát thương vật lý (`NoCrit`), dùng chung `VolleyBudget` mỗi mục tiêu tối đa `2.25 * combat_stat('iAttack', now)` (lấy công Vật Lý sống lúc cast). Khi trúng tướng địch gắn `338202` (không gắn lên NPC/trụ).
- `338301` (Space): `iCoolTime=30000`, `EffectTemplate 338301`: hồi `25%` máu tối đa (`iEffect=11, fAddVal=0.25`), cài 5 buff `338302..338306` (10s), swap slot `0 -> 338311` (giữ cooldown). Buff `338302` (`EffectType 52`) chặn map ammo `105/106` (`map_objects.py:370`).
  - Khi hạ gục mục tiêu trong trạng thái Space: gia hạn `338302..338306` thêm `+5000ms` từ phần còn lại, gắn `338405` & `338406` (`5000ms`), xóa hồi chiêu R (`338101`). Hết hạn hoặc chết trả slot `0 -> 338100`.
- `338101` (R): `iCoolTime=8000, iRange=264, iUseInStun=1`.
  - Cho phép cast khi bị Stun (`EffectType 30`), nhưng vẫn bị chặn bởi stasis/exile (`357402`, `367303`) và cấm chiêu/cấm hành động (`EffectType 35, 66`) (`battle_runtime.py:880-898`).
  - Cleanse có chọn lọc: chỉ xóa debuff `iAspect == -1` thuộc nhóm CC (`30, 35, 36, 66`) hoặc làm chậm tốc chạy (`201` & `nTypeParam == 11` & `fEffectValA < 0`), giữ nguyên ấn ký/hiệu ứng không phải CC (`thachsanh_actions.py:165-172`).
  - Xóa ngay hồi chiêu E (`slot 1`), gắn `338103..338106`, lộn `264px` tốc độ `720` (`MoveType 4`, clip tường va chạm thân), khóa di chuyển/chiêu suốt thời gian lộn (`forced_until`), kết thúc chốt tại vị trí sống (`MoveType 5`) và gỡ `338106` (hủy callback nếu chết/respawn qua `generation`).

### Bảng Buff Templates (`BuffTemplate_table.xml`)
| Buff ID | EffectType | TypeParam | ValA / ValB | PersistTime | Stacks | Aspect | Mô tả chuẩn |
|---|---:|---:|---|---:|---:|---:|---|
| `338103` | `21` | `0` | `0 / 0` | `500` | `1` | `1` | Miễn mọi sát thương & miễn CC (`500ms` khi lộn R) |
| `338104` | `201` | `11` | `+0.5 / 0` | `2000` | `1` | `1` | Tăng `50%` tốc độ di chuyển trong `2s` |
| `338105` | `201` | `20` | `-0.5 / 0` | `2000` | `1` | `1` | Giảm `50%` sát thương kỹ năng phải chịu trong `2s` |
| `338106` | `49` | `0` | `0 / 0` | `1000` | `1` | `1` | Hiệu ứng cuộn lộn R (bị gỡ ngay khi dừng) |
| `338202` | `201` | `11` | `-0.5` (+`0.05`/500ms) | `2000` | `1` | `-1` | Làm chậm `50%`, suy giảm `+5%` mỗi `500ms` trong `2s` |
| `338302` | `52` | `0` | `338311` | `10000` | `1` | `1` | Tráo basic `338311`, chặn map ammo `105/106` |
| `338303` | `201` | `4` | `+0.25 / 0` | `10000` | `1` | `1` | Tăng `25%` công Vật Lý |
| `338304` | `201` | `11` | `+0.25 / 0` | `10000` | `1` | `1` | Tăng `25%` tốc độ di chuyển |
| `338305` | `200` | `1` | `338401` | `10000` | `1` | `1` | Trigger kill mở rộng Space & reset R |
| `338306` | `29` | `0` | `0.25 / 0` | `10000` | `1` | `1` | Giảm `25%` mọi sát thương phải chịu |
| `338405` | `201` | `28` | `+0.25 / 0` | `5000` | `1` | `1` | `+25%` hút máu đánh thường (cả player & NPC) |
| `338406` | `201` | `31` | `+0.25 / 0` | `5000` | `1` | `1` | `+25%` sát thương chí mạng (`1.5x -> 1.75x`) |
| `338411` | `201` | `27` | `+0.25 / 0` | `-1` | `1` | `1` | Bị động: `+25%` tỉ lệ chí mạng |
| `338412` | `201` | `31` | `-0.5 / 0` | `-1` | `1` | `1` | Bị động: `-50%` ST chí mạng (`2.0x -> 1.5x`) |
| `338413` | `200` | `1` | `338421` | `-1` | `1` | `1` | Bị động: kill gắn/cộng dồn `338421` |
| `338421` | `201` | `27` | `+0.05` (step `0.05`) | `5000` | `5` | `1` | `+5%` tỉ lệ chí mạng/stack, tối đa 5 stack (`25%`) |

### Bot AI (`bot_ai01.py:101-110` & `bot_ai.py`)
- `desired_range = 420`, bỏ qua hành động khi `roll` (`338106`) đang bật.
- R (`slot 10`): cast khi `retreat || dist < 250 || blocked('move')`, ưu tiên lộn ngược hướng địch (`dash_point`, `dist_end > dist + 48`).
- Space (`slot 2`): cast khi không bị `blocked`, `dist <= nFireRange (552)`, chưa có `338302`, và `!retreat || hpRatio < 0.75`.
- E (`slot 1`): cast trong tầm `600px`.

---

## 4. Kiểm kê Assets, Skin & Âm thanh (`10000063`)

- **Skin Mapping (`skin_catalog.go` & XML `ItemTemplate`/`TankExternal`):**
  - Default/Awakened chassis: `452..455` (`5772..5779` trên Godot).
  - Skin Item `2906301 -> TankExternal 10603`: nhóm Skill `338* -> 413*` (`9506/9507`).
  - Skin Item `2906302 -> TankExternal 10631`: nhóm Skill `338* -> 457*` (`9642/9643`).
- **VFX (`server/public/godot/a/e/index.json`):**
  - `buff/`: `buff_houyi011`, `buff_houyi011_pf`, `buff_houyi03`, `buff_houyi03_pf`, `buff_houyi103_pf`, `buff_houyi111_pf`
  - `bullet/`: `bullet_houyi01@5`, `bullet_houyi01_pf@5`, `bullet_houyi02@5`, `bullet_houyi02_pf@5`, `bullet_houyi03@5`, `bullet_houyi03_pf@5`, `bullet_houyi101_pf@4`, `bullet_houyi102_pf@4`, `bullet_houyi103_pf@6`
  - `face/`: `houyi_pf01`, `houyi_pf101`
  - `use/`: `skill_houyi03`, `skill_houyi03_pf`, `skill_houyi103_pf`
- **Icons (`server/public/godot/a/i/` & `a/l/`):**
  - Buff icons (`a/i/b/`): `buff_houyi01..03`, `buff_houyi01_pf..03_pf`, `buff_houyi101_pf..103_pf`
  - Skill icons (`a/i/s/`, `a/i/s4/`): `houyi_sun_skill01..03_v2`, `skill_houyi01..03`, `skill_houyi101..103_pf`
  - Portraits / Items (`a/l/t/`, `a/l/it/`): `houyi02/03/05`, `houyi_pf01`, `houyi_pf101`, `ds_houyi`, `gift_houyi`, `houyicard`, `houyiegg`, `houyi_pf_lock10`, `houyi_syk`, `upitem_houyi_A`
- **Âm thanh (`.mp3`/`.ogg`/`.wav`):** Quét đệ quy `server/public/godot/` và `client_godot/` không có file âm thanh riêng tên `houyi|thach|338|413|457` (dùng SFX mặc định hệ thống).
