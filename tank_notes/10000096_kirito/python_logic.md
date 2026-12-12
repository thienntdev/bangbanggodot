# Kirito (`10000096` — `KiritoActions`) — Logic Python, Dữ liệu XML/JSON & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID**: `10000096` (`kiTankID`)
- **Python class**: `KiritoActions` ([kirito_actions.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/kirito_actions.py#L14))
- **Slots**: `{0: 371100, 1: 371201, 2: 371301, 10: 371401}` ([kirito_actions.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/kirito_actions.py#L11), `TankSkillsMap[10000096] = {371201, 371301, 371101, 371401}`)
- **Chỉ số Level 1 (`TankUpTemplate_table.xml` / `tank_stats.go:94`)**:
  - `HP: 2651`, `Armor: 164`, `Attack: 258`, `Pierce: 34`
  - `EnergyDef: 137`, `EnergyAtk: 107`, `EnergyPen: 18`
  - `FireRateMS: 1357`, `MoveSpeed: 175`, `MP: 100`, `Range: 336`
- **Mô tả tank (`garage.json`)**: `desc`: `"Kiếm sĩ thần vực."`, `pos`: `"Sát Thủ Bạo Phát Cấm Trị Liệu"`, `attrs`: `[750, 875, 750, 190, 250, 190]`

## 2. Toàn văn Mô tả Kỹ năng (`garage.json` + XML)

### Bị động `371101` — **Tứ Phương Trảm / Bất Khuất (`不屈意志`)**
- **`garage.json` (`371101`)**: `["Tứ Phương Trảm", "ý chí kiên cường", "Tính chất: Kỹ năng | Loại sát thương: Không | Vật thể bay: Không — Ý chí bất khuất", 30000]`
- **Mô tả bị động đầy đủ nằm trong `garage.json` (`371401`)**:
  > `Bị động: Tứ Phương Trảm: trong 2 giây sau khi kỹ năng trúng mục tiêu, tốc độ di chuyển tăng 50% và bỏ qua va chạm thân, đồng thời đòn đánh thường kế tiếp phóng thêm bốn đạo kiếm khí, trúng kẻ địch gây 75% Sát Thương Vật Lý và chuyển 25% sát thương gây ra thành máu; mỗi lần kiếm khí gây sát thương cộng dồn cho Kirito 10% xuyên giáp Vật Lý trong 5 giây, tối đa 10 lớp.`
  > `Khi chịu sát thương chí mạng, miễn nhiễm lần sát thương đó, lập tức làm mới hồi chiêu 【Xung Kích Âm Tốc】 và 【Lôi Đình Thiên Giáng】, đồng thời miễn nhiễm mọi sát thương trong 1,5 giây; mỗi 30 giây kích hoạt được một lần.`
- **Python & XML**:
  - Spawn cấp `371101` (vĩnh viễn, ICD `30000ms` lưu ở `passive_ready_at`, không reset khi hồi sinh) & `371102` (vĩnh viễn).
  - `prevent_lethal_hit` / `commit_hp` ([kirito_actions.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/kirito_actions.py#L28-L41)): khi nhận hit có `hp_after == 0` và `now >= passive_ready_at`: giữ nguyên HP & Shield trước đòn chí tử (hủy hit), đặt ICD `+30000ms`, reset CD E (`1`) và R (`10`) về `0`, cấp `371111` (`1500ms` miễn mọi sát thương kể cả `true` & `periodic`, `battle_runtime.py:1162`) + `371113` (`900ms`), và khi `371111` hết hạn tự nhiên lúc còn sống -> cấp `371114` (`28500ms`).
  - `_empower(now)` ([kirito_actions.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/kirito_actions.py#L43-L59)): khi kỹ năng gây mất HP (`lost == True`), cấp `371121` (`3000ms`, đổi slot 0 -> `371131` giữ CD hiện tại), `371122` (`1500ms`, `+300%` tốc đánh -> `AttrAttackSpeed=3`), `371123` (`2000ms`, `+50%` tốc chạy), `371124` (`2000ms`, bỏ qua va chạm thân `EffectType=33`). Khi `371121` hết hạn `3000ms` hoặc bị tiêu hao bởi đòn đánh thường, gỡ luôn `371122` và đổi slot 0 về `371100` (giữ CD slot 0).

### Đánh thường `371100` / `371131` (`羁绊之剑`)
- **`SkillTemplate`**:
  - `371100`: `iFlyRange=408`, `iLifeTime=700` → tốc độ `round(408*1000/700) = 583 px/s`, `1.0 * Attack` (`physical`, `basic=True`), không pierces, CD = `fire_interval(now)` (không ăn skill CDR). Cấm dùng nếu `start == dest`.
  - `371131` (khi có `371121`): bắn `371100` kèm `4` đạo kiếm khí `371131` lệch `-144°, -72°, +72°, +144°` (`iFlyRange=480`, `iLifeTime=600` → tốc độ `800 px/s`, `0.75 * Attack` physical `basic=True`, `lifesteal=0.25`, mỗi lần gây mất HP cộng dồn `371132` `+10%` xuyên giáp Vật Lý trong `5000ms`, tối đa `10` tầng = `+100%`), rồi tiêu hao `371121`.

### Chiêu E `371201` — **Xung Kích Âm Tốc (`音速冲击`)**
- **`garage.json` (`371201`)**: `["Xung Kích Âm Tốc", "Lao về phía trước, gây sát thương cho các đơn vị địch trên đường đi. Va chạm với các khối sẽ gây thêm choáng.", "Đâm tới phía trước, mang theo đơn vị địch trên đường, gây 100% Sát Thương Vật Lý; nếu va phải vật cản sẽ gây thêm 145% Sát Thương Vật Lý và làm choáng 1,5 giây, đồng thời bản thân hồi 100% máu.", 6000]`
- **Python & XML**: CD `6000ms`, cấm dùng nếu `start == dest` hoặc đang `ready`/`vanish`/`dash`. Lướt `aimed(start, dest, 336, fixed=True)`, clip tường theo `wall_contact(..., 36)`, `MoveType: 3` tốc độ `1200 px/s`. Tick `kirito_dash` mỗi `20ms` (`actor_contact` bán kính `36px`):
  - Trúng địch (kể cả PvP NPC): gây `1.0 * Attack` physical (`lost` → `_empower`). Nếu địch chưa chết và không `cc_immune`, kéo theo tới đích (`MoveType: 1`, `1200 px/s`, buff `371221`), kiểm tra `kirito_wall` mỗi `20ms`.
  - Khi địch tới điểm cuối mà không bị ngắt quãng: gỡ `371221`; nếu bản thân lướt hoặc đường kéo va tường/nước/biên (`cast['wall']`), gây `1.45 * Attack` physical (`371231`), choáng `371232` (`1500ms`), và nếu Kirito còn sống cùng kiếp thì hồi `1.0 * Attack` HP (`371233`) + `_empower(now)`. CC ngắt giữa chừng hủy dash & dừng xe tại vị trí sống.

### Chiêu Space `371301` / `371321` — **Tinh Bạo Khí Lưu Trảm (`星爆气流斩`)**
- **`garage.json` (`371301`)**: `["Tinh Bạo Khí Lưu Trảm", "Nó biến mất, gây sát thương cho môi trường xung quanh 15 lần. Khi kết thúc, nó vung đòn cuối cùng về phía vị trí chuột đang lơ lửng, gây sát thương tiêu diệt và làm chậm.", "Bản thân biến mất, chém 15 nhát ra xung quanh, mỗi nhát gây 40% Sát Thương Vật Lý, giảm 50% tốc độ di chuyển và 100% hiệu quả hồi máu mục tiêu nhận được; sau 1,5 giây xuất hiện, tung đòn cuối về hướng con trỏ chuột, gây 175% Sát Thương Vật Lý, kèm sát thương thêm bằng 20% máu đã mất của mục tiêu (bỏ qua giảm sát thương Vật Lý) và hất tung 1 giây. Sát thương của Tinh Bạo Khí Lưu Trảm được chia đều cho mọi mục tiêu địch trong phạm vi.", 25000]`
- **Python & XML**: CD `25000ms`, vanish `1500ms` (`371306` untargetable, `371302`, `damage_immune=True`, `untargetable=True`, `cc_immune=True` kể cả slow, `reject_buff` chặn toàn bộ buff địch, `_speed=0`, không bị ngắt bởi CC khi còn sống). Tạo SceneItem `371301`.
  - `15` nhát (`0, 100, ..., 1400ms`), bán kính tâm-tâm `216px` (`ExactCenter`): gây `(0.4 * Attack) / len(targets)` physical + `371312` (`400ms`), `371313` (`1500ms`, `-50%` MS), `371314` (`1500ms`, `-100%` HealMod `EffectValA=-1, TypeParam=21`). Nhát thứ 15 (`1400ms`) gửi `371321 Ready=1`.
  - Đích chuột cập nhật liên tục trong khi vanish qua gói `C514` (`UpdateChannelAim`); fallback nếu `dest == start || dest == (0,0)` → `(start.x + 224, start.y)`.
  - `1500ms` (`kirito_final`): kết thúc vanish, quét dải `224 x 300px` (`HalfWidth=150`, `ExactCenter`): gây `(1.75 * Attack) / len(targets)` physical + `(0.20 * pre_hit_missing_HP) / len(targets)` `true` + hất tung `371305` (`1000ms`) + `371307` (`400ms`) + SceneItem `371308` (`100ms`).

### Chiêu R `371401` — **Lôi Đình Thiên Giáng (`雷霆天降`)**
- **`garage.json` (`371401`)**: phần Chủ động: `"Biến mất trong chốc lát rồi di chuyển tới vùng mục tiêu, gây 127% Sát Thương Vật Lý và Định Thân mục tiêu địch trong vùng 1 giây."`, CD `8000ms`.
- **Python & XML**: `iRange=360`, `iReadyTime=50`, `iSelectRange=120`, `Effect 371406` `iRange1=144, fAddVal=1.27`.
  - Từ chối nếu `not inside(dest)` hoặc `dist(start, dest) > 360` hoặc đang bận.
  - `t=0`: vào `ready` (`50ms`, `_speed=0`, bị ngắt bởi stun/silence phát `S1583` `SkillStop(371401)` & expire `371411`), tạo SceneItem `371411` (`450ms`).
  - `t=50ms` (`kirito_blink`): giải phóng `ready`, tính `blink_destination(live_start, dest)` (tránh tường & nước `DashWalls`), dịch chuyển `MoveType: 5`, vào `vanish` `500ms` (`371401` untargetable/immune/reject_buff/cc_immune/`_speed=0`), tạo `371402` tại điểm xuất phát (`700ms`) và `371404` tại đích (`500ms`).
  - `t=550ms` (`kirito_land`): kết thúc vanish, gây `1.27 * Attack` physical + định thân `371405` (`1000ms`, `EffectType=36`) trong vòng tròn `144px` (`ExactCenter`).

## 3. Kiểm kê Assets, Skin & Âm thanh (`server/public/godot/a/` & XML)
- **Chassis / Skin (`TankExternalTemplate_table.xml` & `garage.json` `skin_items`)**:
  - `781` (Mặc định: body `6293`, crenel `6294`)
  - `2909611 -> 782` (Kirito II: body `6295`, crenel `6296`)
  - `2909612 -> 783` (Kirito III: body `6297`, crenel `6298`)
  - `2909613 -> 10692` (Kirito SSS: body `9763`, crenel `9762`; map đầy đủ Skill/Buff/Scene `371* -> 612*` tại [skin_catalog.go](file:///f:/Work/bangbang-godot/server_game/game/skin_catalog.go#L916-L921))
  - `2950022 -> 10929` (đã có entry khung chassis `1092900.json`, `1092901.json` và mapping `2950022: 10929` trong `skin_catalog.go:371`; không có entry XML skill/effect riêng).
  - Ngoài ra trong `a/c/` có `6120..6129`, `6397..6399`, `4781..4782` phục vụ visual skin.
- **Effects (`a/e/`)**: Đủ 72 asset gồm `buff_kirito_sss_*`, `buff_tongren*`, `bullet_kirito_sss`, `bullet_tongren*`, `face/kirito_sss01_t`, `face/tongren*`, `si_kirito_sss_*`, `si_tongren*`.
- **Âm thanh (`a/m/`)**: Không có file `.mp3` riêng tên `kirito`/`tongren` (XML dùng chung `deadtank2.mp3`).
