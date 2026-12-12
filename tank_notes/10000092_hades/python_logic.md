# Hades (10000092) — Python & XML/Asset Reference Logic

- **Tank ID:** `10000092` (Minh Vương / Hades — *"Vua đích thực không cần cảm xúc."*, Vai trò: *Chiến Sĩ Hút Máu Khủng Bố*)
- **Python Implementation:** `BangBang_Offline/server/hades_actions.py` (`HadesActions`), `BangBang_Offline/server/bot_ai12.py` (`_think`), `BangBang_Offline/server/battle_runtime.py` (`TankActions`, `apply_buff`, `damage`), `BangBang_Offline/server/crystal_combat.py` (`vamp`)
- **Level 1 Stats (`TankUpTemplate_table.xml` & `garage.json`):** `HP=3200`, `Armor=209`, `Attack=107`, `Pierce=18`, `EnergyDef=218`, `EnergyAtk=229`, `EnergyPen=30`, `FireRateMS=1000` (Ranged/Melee base `750ms` in slot config), `MoveSpeed=175`, `Range=336`

---

## 1. Mô tả Kỹ Năng Đầy Đủ (FULL TEXT — `garage.json` + XML)

### Slot 0 — Đánh Thường (Song Dạng)
- **Dạng Chế Tài Giả (Tầm xa — `367100` "Minh Vương Kiếm"):**
  > XML `SkillTemplate 367100`: `iRange=480, iFlyRange=480, iLifeTime=700, fEffect=367100` — *"普通子弹，造成能量伤害"*.
- **Dạng Thu Hoạch Giả (Cận chiến — `367110 / 367130 / 367120 / 367140` "Minh Vương Liêm Đao"):**
  > XML `SkillTemplate 367110/367130`: `nType=2, iRange=168, nRangeType=2 (180°), fEffect=367111` — *"半圆横扫1 / 半圆横扫2"*.
  > XML `SkillTemplate 367120/367140`: `nType=2, iRange=168, fEffect=367121` — *"吸血1 / 吸血2"*.

### Passive (`367101` — Bị Động)
- **Mô tả đầy đủ (`garage.json["367101"]`):**
  > `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Đánh thường sẽ tăng tốc độ đánh của bản thân"`

### Chiêu E (`367201` Ranged / `367601` Melee — Chế Tài Lợi Nhận / Thu Hoạch Lợi Nhận)
- **Mô tả ngắn (`garage.json["367201"]` / XML `szDesc2`):**
  > `"Gây sát thương và làm chậm khu vực hình quạt, kéo dài 2 giây. Thiệt hại do các tòa nhà bị mục nát"` *(XML `BuffTemplate 367202` thực tế có `iPersistTime=5000, iCoolTime=1000, fTimeEffectValA=0.05` khớp mô tả dài).*
- **Mô tả đầy đủ (`garage.json["367201"]`):**
  > `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Ở dạng Chế Tài Giả, 【Minh Vương Lợi Nhận】 gây #EN_132%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mục tiêu địch trong vùng hình quạt phía trước và giảm #COLOR_00ff00_50%_END# tốc độ di chuyển của chúng (giảm dần theo thời gian) trong #COLOR_00ff00_5 giây_END#; trong thời gian này mục tiêu chịu thêm #COLOR_00ff00_50%_END# sát thương đánh thường ở dạng Thu Hoạch Giả.#ENTER##ENTER#Ở dạng Thu Hoạch Giả, 【Minh Vương Lợi Nhận】 gây #EN_167%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# xung quanh bản thân; nếu gây sát thương, trong #COLOR_00ff00_5 giây_END# đánh thường dạng Thu Hoạch Giả của Minh Vương nhận thêm #COLOR_00ff00_150%_END# tốc độ đánh và hút máu.#ENTER##ENTER#Hồi chiêu 【Minh Vương Lợi Nhận】 ở hai dạng được tính riêng.#ENTER##ENTER#Sát thương lên công trình giảm #COLOR_fb0404_50%_END#."`
- **CD gốc:** `6000ms` (tính độc lập giữa dạng Xa và dạng Gần).

### Chiêu Space (`367301` — Minh Vương Giáng Lâm)
- **Mô tả ngắn (`garage.json["367301"]`):**
  > `"Dịch chuyển đến vị trí mục tiêu, làm chậm nó và gây sát thương cho môi trường xung quanh. Sợ hãi những kẻ địch khác trong phạm vi."`
- **Mô tả đầy đủ (`garage.json["367301"]`):**
  > `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Minh Vương phóng ra nỗi sợ hãi mạnh mẽ uy hiếp một mục tiêu địch chỉ định, đồng thời bản thân biến mất #COLOR_00ff00_1 giây_END# rồi dịch chuyển tới vị trí mục tiêu; mục tiêu bị uy hiếp sẽ bị giam cầm tại chỗ #COLOR_00ff00_1,5 giây_END# vì sợ hãi.#ENTER#Khi giáng lâm, gây #EN_223%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mục tiêu địch trong vùng và tạo Minh Vương Lĩnh Vực tồn tại #COLOR_00ff00_4 giây_END#; trong Minh Vương Lĩnh Vực, Minh Vương nhận hiệu ứng bá thể.#ENTER#Mục tiêu bị uy hiếp khóa nếu cố thoát khỏi Minh Vương Lĩnh Vực sẽ bị choáng liên tục cho tới khi lĩnh vực biến mất; các mục tiêu địch khác đi vào lĩnh vực sẽ bị sợ hãi và bỏ chạy khỏi lĩnh vực."`
- **CD gốc:** `25000ms`, Range chọn mục tiêu: `480px`, Bán kính Lĩnh Vực: `264px` (`Effect 367305/367308`).

### Chiêu R (`367401` Ranged ↔ `367501` Melee — Chuyển Đổi Hình Thái)
- **Mô tả ngắn (`garage.json["367401"]`):**
  > `"Pluto chuyển hình dạng và sử dụng lưỡi hái để chiến đấu cận chiến. Ở dạng máy gặt, tốc độ di chuyển của Pluto tăng lên và sát thương giảm đi."`
- **Mô tả đầy đủ (`garage.json["367401"]`):**
  > `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Hình thái hiện tại: #COLOR_fff333_Chế Tài Giả_END#. Sau khi dùng sẽ chuyển sang dạng #COLOR_fff333_Thu Hoạch Giả_END#.#ENTER##ENTER#Kỹ năng gồm hiệu ứng bị động và chủ động.#ENTER##ENTER##COLOR_fff333_Bị động_END#: Minh Vương có hai dạng Chế Tài Giả và Thu Hoạch Giả, mỗi dạng nhận hiệu ứng bị động khác nhau:#ENTER#Dạng Chế Tài Giả: tầm đánh thường #COLOR_00ff00_480_END#; đánh thường trúng mục tiêu giảm #COLOR_00ff00_15%_END# hồi chiêu 【R Chuyển Đổi Hình Thái】 và khiến mục tiêu gây ít hơn #COLOR_00ff00_30%_END# sát thương lên Minh Vương trong #COLOR_00ff00_3 giây_END#.#ENTER#Dạng Thu Hoạch Giả: tầm đánh thường #COLOR_00ff00_168_END#; đánh thường nhận #COLOR_00ff00_30%_END# hút máu và chuyển thành lưỡi hái cận chiến, gây #EN_100%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch trong vùng hình quạt phía trước và giảm #COLOR_00ff00_10%_END# tốc độ di chuyển của mục tiêu trong #COLOR_00ff00_1,5 giây_END#, làm chậm cộng dồn tối đa #COLOR_00ff00_5_END# lớp.#ENTER##ENTER##COLOR_fff333_Chủ động_END#: Sau khi dùng chuyển sang dạng Thu Hoạch Giả; khi chuyển thành công, tốc độ di chuyển tăng #COLOR_00ff00_100%_END# (giảm dần theo thời gian) và giảm #COLOR_00ff00_50%_END# hiệu ứng khống chế và sát thương phải chịu, kéo dài #COLOR_00ff00_3 giây_END#.#ENTER#Sát thương lưỡi hái gây lên công trình giảm #COLOR_fb0404_50%_END#."`
- **XML `SkillTemplate 367501`:** `szDesc` ghi 4 giây cho mô tả chữ nhưng cả Python (`_switch`) và `BuffTemplate 367405/367406/367407` đều có `iPersistTime=3000`. CD gốc R: `6000ms` (trên bản Godot `garage.json`: `1000ms` trong file XML gốc `SkillTemplate`: `6000ms`).

---

## 2. Kiểm kê Buff / Effect / SceneItem / Skin Assets (`367*`, `10683`)

| Loại | ID | Thông số chuẩn XML / Python |
| :--- | :--- | :--- |
| Đánh thường xa | `367100` | Energy, `speed=round(480*1000/700)=686`, `LifeMS=700`, `Range=480`, `1.0x`, `on_bullet_hit` gắn `367102` + `scale_cooldown(R, 0.85)` |
| Đánh thường gần | `367110/130/120/140` | Energy, cone `168px` `180°`, `1.0x`, `nBuildingAmend=50` (`0.5x`), luân phiên `367113/367124 (2000ms)`, gắn `367120`, không tiêu hao dấu ấn `367203..367206` |
| Giảm sát thương lên Hades | `367102` | `EffectType=1, ValA=-0.3, 3000ms` (chỉ giảm sát thương mục tiêu gây lên chính Hades `casterID`) |
| Làm chậm lưỡi hái | `367120` | `EffectType=201, TypeParam=11, ValA=-0.1, StackCount=5, StackAdd=-0.1, 1500ms` |
| Làm chậm E xa + Dấu ấn | `367202` + `367203..367206` | `367202`: `-50%` MS (+5%/1s), XML/long desc `5000ms` (Python/short desc `2000ms`); `367203..367206`: `+50%` melee AA damage trong `5000ms` (check `casterID`) |
| Biến mất Space & Object | `367303`, `367302`, `367312` | `367303`: `EffectType=56`, `1000ms`, Untargetable + DamageImmune + CCImmune + Reject enemy buff; `367302`: SceneItem biến mất `1000ms`; `367312`: Minh Vương Lĩnh Vực `4000ms` (`ObjectKind=4`) |
| Target Lock & Lĩnh Vực | `367301/306/307/311/321/308/309/313/310` | `367307`: Root `1500ms`; `367321`: Stun `300ms` liên tục khi mục tiêu khóa từng rời `>264px`; `367308/309/313`: Fear đẩy lùi kẻ địch khác trong `264px`; `367310`: Bá thể khi Hades sống và đứng `<=264px` |
| Dạng Thu Hoạch & Buff R | `367401..407`, `367501/504` | `367402`: `+0.30` lifesteal hiển thị (Python chỉ tính explicit khi melee AA, không double-dip từ `crystal`); `367405`: `+100%` MS (-10%/600ms, `3s`); `367406`: `50%` DR (`3s`); `367407`: `-50%` CC duration (`3s`) |
| Cường hóa Melee E | `367602`, `367603` | `5000ms`: nâng hút máu melee AA từ `30% -> 180%`, `367603`: `+150%` AS (chỉ có hiệu lực ở dạng Cận Chiến `367401`) |
| Skin Catalog & Assets | `10683` (`741/742/743`, `4741..9741`) | Model `741/742/743`, effects `skill_mingwang01..06`, `buff_mingwang01..05`, `bullet_mingwang01@6`, `si_mingwang01`, icon `skill_mingwang01..05`, skin `10683 -> 607*` (`skin_catalog.go:869-873`) |
