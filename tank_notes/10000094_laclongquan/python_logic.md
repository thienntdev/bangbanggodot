# Lạc Long Quân (`10000094` — `LacLongQuanActions`) — Logic Python, Dữ liệu XML/JSON & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình (`TankUpTemplate_table.xml` Lv1–6 & `garage.json`)
- **TankID**: `10000094` (`cls: 1`, `hard: 2`, `sort: 70`, `type: 1`, `pos: "Chiến Sĩ Phân Thân Khống Chế"`)
- **Mô tả (`garage.json`)**: `"Giao long thổ khí, phúc vũ phiên vân!"`
- **Python class**: `LacLongQuanActions` ([laclongquan_actions.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/laclongquan_actions.py)), Bot AI `bot_ai20.py` (`LAC = 10000094`, [bot_ai20.py](file:///f:/Work/bangbang-godot/BangBang_Offline/server/bot_ai20.py))
- **Slots (`SLOTS`)**: `{0: 387100, 1: 387201, 2: 387301, 10: 387401}` | **Skills (`garage.json`)**: `[387201, 387301, 387101, 387401]`
- **Chỉ số gốc Lv1 (`TankUpTemplate_table.xml` & `tank_stats.go:92`)**:
  - `HP: 3439`, `Armor: 219`, `Attack: 236`, `Pierce: 31`
  - `EnergyDef: 195`, `EnergyAtk: 107`, `EnergyPen: 18`
  - `FireRateMS: 850`, `MoveSpeed: 170`, `MP: 100`, `Range: 336`
- **Bảng nâng cấp (`TankUpTemplate_table.xml` `nExternal="761"`)**:
  - Lv1: `HP 3439 / Attack 236 / EgAtk 107` | Lv2: `3576 / 246 / 111` | Lv3: `3783 / 260 / 118`
  - Lv4: `4058 / 279 / 126` (thưởng skin `2909411 -> 762`) | Lv5: `4402 / 302 / 137` (thưởng skin `2909412 -> 763`) | Lv6: `4814 / 331 / 150`
- **Skin Items (`garage.json` & `skin_catalog.go`)**:
  - Mặc định: External `761`
  - `2909411` → External `762` (cấp 2)
  - `2909412` → External `763` (cấp 3)
  - `2909413` → External `10689` (cấp 4, dịch toàn bộ 13 Skill / 32 Buff / 11 Scene `387xxx -> 609xxx`)

## 2. Nguyên văn mô tả kỹ năng (`garage.json` FULL TEXT + `SkillTemplate_table.xml`)

### Bị động & Chủ động R — Bá Long Chi Tức (`387101` / `387401`)
- **`garage.json["387101"]`**:
  - **Tên**: `Bị Động Nhận Khiên` | **CD**: `0`
  - **Mô tả ngắn**: *(trống)*
  - **Mô tả dài**: `Bị động nhận khiên`
- **`garage.json["387401"]`**:
  - **Tên**: `Bá Long Chi Tức` | **CD**: `6000ms`
  - **Mô tả ngắn**: `Bắn phá mặt đất, gây sát thương và làm chậm môi trường xung quanh.`
  - **Mô tả dài**: `Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_ffae0d_Vật Lý_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Kỹ năng gồm hiệu ứng bị động và chủ động.#ENTER##ENTER##COLOR_fff333_Bị động_END#: Cứ mỗi #COLOR_00ff00_15 giây_END# tự động nhận một khiên nước hấp thụ sát thương bằng #COLOR_00ff00_15%_END# máu tối đa của bản thân. Nếu khiên bị phá, gây #PH_231%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# lên kẻ địch xung quanh và làm chậm #COLOR_00ff00_50%_END#.#ENTER##ENTER##COLOR_fff333_Chủ động_END#: Dùng trọng kiếm oanh kích kẻ địch gần nhất (ưu tiên tank), gây #PH_204%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# lên kẻ địch xung quanh và giảm #COLOR_00ff00_50%_END# tốc độ di chuyển và tốc độ đánh của chúng trong #COLOR_00ff00_2_END# giây, đồng thời bản thân nhận thêm một khiên tồn tại #COLOR_00ff00_2_END# giây, hấp thụ sát thương bằng #COLOR_00ff00_15%_END# máu tối đa của bản thân.`
  - **Thông số XML/Python**: Bị động `387101` (`fFixParam="0.15"`, vĩnh viễn) vỡ khi còn sống (`self.alive`) -> ICD `15000ms` (`387102`), FX `500ms` (`387104`), AOE `192px` (`Effect 387106`, `2.31 * iAttack`, `nBuildingAmend="100"`), slow `387105` (`-50%` MoveSpeed `2000ms`), tái tạo sau `15000ms` (`lac_shield` kiểm `self.alive && generation`). Chủ động `387401` kiểm `enemies` sống visible trong `192px` ưu tiên `(bool(npc_template), dist, id)` (rỗng nếu không có mục tiêu), object `387401` xóa sau `50ms` (`destroyed=True`), AOE `168px` (`Effect 387403`, `2.04 * iAttack`, `nBuildingAmend="50"`), `387402` (`-40%` MoveSpeed `2000ms`), `387404` (`-40%` AtkSpeed `2000ms`), + khiên độc lập `387405` (`15% MaxHP`, `2000ms`).

### Đánh thường — Thâm Hải Hãi Lãng (`387100`) & Cự Hình Thủy Ba Đạn (`387311`)
- **`387100` (`SkillTemplate`)**: `iFlyRange="336"`, `iLifeTime="600"` → tốc độ `560 px/s`, `Effect 387100` `1.0 * iAttack` (`physical`, `basic=True`). Kiểm `start != dest` & `_inside(dest)`.
- **`387311` (`SkillTemplate`)**: `iFlyRange="480"`, `iLifeTime="500"` → tốc độ `960 px/s`, `iWidth="96"`, `contact_radius=48` (`piercing_step`), `Effect 387311` `1.5 * iAttack` (`nBuildingAmend="50"`), `_water_hit`: khi chạm địch, **không gây đạn trực tiếp** mà nổ `144px` (`ExactCenter`, `BlockedByDynamicWater`, `basic=True`) gồm **cả mục tiêu chính lẫn lân cận** + `387312` (`-30%` MoveSpeed `2000ms`) + `387316` (`400ms` FX). Nếu còn sống & đang Form (`self.form`): hồi `5%` máu đã mất, cộng `387313` (`+5%` **chỉ Physical ATK**, tối đa `5` tầng, `5000ms` — `attr_bonus` trừ `-0.05 * stacks` khỏi `EgAtk`) & `387314` (`-5%` dmg taken, tối đa `5` tầng, `5000ms`), hiển thị đúng 1 visual `387351..387354`, và khi đạt `>= 4` tầng (và `!form['used']`) bật `387318` + đổi slot 2 sang `387331`.

### Chiêu E — Cuồng Long Xung Phong / Du Long Xuất Kích (`387201` → `387231`)
- **`garage.json["387201"]`**:
  - **Tên**: `Cuồng Long Xung Phong / Du Long Xuất Kích` | **CD**: `8000ms` (`iStackCoolTime="500"`)
  - **Mô tả ngắn**: `Bạn có thể lao về phía trước hai lần và quét về phía trước trong khi chạy nước rút. Đánh lần quét thứ hai sẽ làm choáng kẻ địch.`
  - **Mô tả dài**: `Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_ffae0d_Vật Lý_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Kỹ năng này có hai đoạn.#ENTER##ENTER##COLOR_fff333_Cuồng Long Xung Phong_END#: Lao nhanh về phía trước và vung lưỡi kiếm gây #PH_123%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# lên kẻ địch xung quanh. Nếu va phải kẻ địch trên đường sẽ mang theo chúng một đoạn ngắn. Kích hoạt 【Du Long Xuất Kích】.#ENTER##ENTER##COLOR_fff333_Du Long Xuất Kích_END#: Kỹ năng chỉ tồn tại #COLOR_00ff00_2 giây_END#. Xung phong và chém, gây #PH_157%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END#; nếu va phải kẻ địch trên đường sẽ mang theo chúng một đoạn ngắn rồi làm choáng #COLOR_00ff00_1 giây_END#.`
  - **Thông số XML/Python**: Khi đang lướt `self.dash` khóa `blocked('attack')` (không di chuyển, không tung chiêu). Kiểm `start != dest` & `_inside(dest)`.
    - E1 (`387201`, CD `8000ms * (1-CDR)`): lướt `192px`, speed `480`, `MoveType: 1`, `move_destination` (`ClipTankMotion`), mở cửa sổ `2000ms` (`387202`) + gap `500ms`, buff dash `387201`.
    - E2 (`387231`, sau `500ms` gap trong `2000ms`, giữ nguyên CD E1): lướt `240px`, speed `600`, xóa `387202`, buff dash `387206`.
    - Sweep `lac_dash` mỗi `20ms`: kiểm `actor_contact(..., 36)` quét địch trên đường, đẩy dọc hướng cast `cast['direction']` một đoạn `192`/`240` với speed `480`/`600` (`MoveType: 1`, bỏ qua `CCImmune`, `ClipTankMotion`). Kết thúc dash: dừng tại `stop_position`, gỡ `387201`/`387206`, gắn FX `387203`/`387207` (`400ms`), nổ `168px` gây `1.23x` (E1) / `1.57x` (E2) (`nBuildingAmend="50"`), E2 gây choáng `387210` (`1000ms`). Nếu bị CC ngắt giữa chừng (`interrupt`): dừng ngay tại `stop_position`, gỡ `387201`/`387206`, **không nổ `168px` cuối đường**. Hết cửa sổ `2000ms` (`remove_buff 387202`) hoặc chết dọn về `387201`.

### Chiêu Space — Giao Long Xuất Hải / Bào Hao Nộ Đào (`387301` → `387321` / `387331`)
- **`garage.json["387301"]`**:
  - **Tên**: `Giao Long Xuất Hải / Bào Hao Nộ Đào` | **CD**: `30000ms`
  - **Mô tả ngắn**: `Thu thập bom sóng nước lớn và kích hoạt sóng ầm ầm cùng lúc. Đánh kẻ địch bằng bom sóng nước sẽ tăng sức tấn công của chính bạn. Đánh 5 lần sẽ tăng cường sức mạnh của sóng gầm.`
  - **Mô tả dài**: `Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_ffae0d_Vật Lý_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Kỹ năng này có hai đoạn.#ENTER##ENTER##COLOR_fff333_Giao Long Xuất Hải_END#: Triệu hồi thủy long hộ thân, lập tức nhận #COLOR_00ff00_25%_END# giảm sát thương, tốc độ đánh và sát thương đánh thường tăng #COLOR_00ff00_50%_END#, tầm bắn tăng lên #COLOR_00ff00_480_END#, đồng thời đạn thường được nâng cấp thành đạn sóng nước khổng lồ có hiệu ứng văng và làm chậm #COLOR_00ff00_30%_END#, kéo dài #COLOR_00ff00_8 giây_END#; mỗi lần đạn sóng nước trúng hồi #COLOR_00ff00_5%_END# máu đã mất, đồng thời bản thân nhận #COLOR_00ff00_1_END# lớp Phiên Vân Phúc Vũ, tăng #COLOR_00ff00_5%_END# sức tấn công và giảm sát thương, cộng dồn tối đa #COLOR_00ff00_5_END# lớp. Kích hoạt 【Bào Hao Nộ Đào】.#ENTER##ENTER##COLOR_fff333_Bào Hao Nộ Đào_END#: Kỹ năng tồn tại #COLOR_00ff00_8 giây_END#. Oanh kích vùng chỉ định, sau #COLOR_00ff00_1 giây_END# gây #PH_216%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# và làm chậm kẻ địch #COLOR_00ff00_40%_END#. Nếu thi triển khi có 4 lớp Phiên Vân Phúc Vũ, tăng sát thương lần oanh kích đầu và oanh kích thêm vùng mục tiêu 1 lần: lần đầu gây #PH_368%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# và làm chậm kẻ địch #COLOR_00ff00_60%_END#, lần hai gây #PH_216%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# và làm choáng kẻ địch #COLOR_00ff00_1 giây_END#.#ENTER##ENTER##COLOR_fb0404_Kỹ năng chỉ bắt đầu hồi chiêu sau khi thi triển xong_END#`
  - **Thông số XML/Python**:
    - Space 1 (`387301`): Bật form `8000ms` (`387301, 387302 (-25% dmg), 387303 (+50% atk spd), 387304`), CD server = `form_end + scaled(30000)` trong khi hiển thị Space 2 = `0` Ready. Sau `8000ms` (`lac_form_end`) hoặc khi chết trong form: xóa `387301..387304, 387318`, đặt Space về `now + scaled(30000)`.
    - Space 2 (`387321` thường / `387331` cường hóa khi `387313` còn hạn & `>= 4` tầng): kiểm `!form['used']`, `_inside(dest)`, `dist <= 600`; gỡ `387304, 387318`; tạo SceneItem chính `387321`/`387331` (expire `1000ms`), props `387322` (`300ms`) hoặc `387332` (`300ms`) + `387333` (`1300ms`). Sóng 1 (`+1000ms`): `192px` `2.16x` + `387327` (-40%) hoặc `3.68x` + `387337` (-60%); Sóng 2 nếu cường hóa (`+2000ms`): `192px` `2.16x` + choáng `387339` (`1000ms`), cả 2 đợt giữ `nBuildingAmend="100"` (không giảm 50% lên trụ).

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Chassis (`c/`)**: `6391-0.webp/.json`, `6392-0.webp/.json`, `6393-0.webp/.json` (+ `6387`, `1005387`).
- **Blow FX (`e/blow/` & `e/buff/`)**: `longtaizibaozha`, `longtaizi_pfbaozha` (skin).
- **Buff FX (`e/buff/`)**: `buff_longtaizib`, `buff_longtaizi_pf01`, `pf02`, `pf1..4`, `pfb`, `pfb2`, `pfe`, `pfk`, `pfk2`.
- **Bullets (`e/bullet/`)**: `bullet_longtaizi01@6`, `bullet_longtaizi02@8`, `bullet_longtaizi_pf01@6`, `bullet_longtaizi_pf02@8`.
- **Face / Portrait (`e/face/` & `l/t/`)**: `longtaizi03`, `longtaizi_pf01`, `longtaizi01..03.webp`, `longtaizi_pf01.webp`.
- **SceneItems & Use (`e/item/`, `e/remove/`, `e/use/`)**: `si_longtaizik`, `si_longtaizir`, `si_longtaizi_pfk`, `si_longtaizi_pfr`, `sceneItem_si_longtaizik`, `sceneItem_si_longtaizi_pfk`, `skill_longtaizik`, `skill_longtaizir`, `skill_longtaizi_pfk`, `skill_longtaizi_pfr`.
- **Icons (`i/s/`, `i/s4/`, `i/b/`, `l/it/`)**: `skill_longtaizie`, `skill_longtaizik`, `skill_longtaizikr`, `llq_ss_e2_full50_v3`, `llq_ss_space2_full50_v3`, bản `*_pf*` (skin), buff icons `buff_longtaizi*`, `ds_longtaizi.webp`, `longtaiziegg.webp`, `longtaizi_pf_lock01.webp`, `longtaizi_syk.webp`, `upitem_longtaizi_S.webp`.
- **Âm thanh (`m/`)**: Không có file `.mp3` riêng cho `laclong` / `longtaizi` / `6391..6393`.
