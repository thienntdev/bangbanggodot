# Captain (`10000031`) — Phân tích Logic Python, XML & Mô tả Chiêu

> **Nguồn Python:** [`BangBang_Offline/server/captain_actions.py`](../../BangBang_Offline/server/captain_actions.py) (192 dòng)
> **Cấu hình XML & Client:** `TankBaseTemplate_table.xml`, `TankUpTemplate_table.xml`, `SkillTemplate_table.xml`, `EffectTemplate_table.xml`, `BuffTemplate_table.xml`, `server/public/godot/a/l/garage.json`
> **Loại sát thương (`Damage School`):** **Vật lý (`physical`)** cho Đánh thường (`323100`) và E (`323201` / `323211`).
> **Tài nguyên (`Resource/Mana`):** **Không tốn Mana (`iMpCost = 0`)** trên toàn bộ chiêu thức (`BypassMPCost: true`). *(Trong `TankUpTemplate_table.xml` không khai báo `iMp`, cả Python và Go dùng mặc định `100` ở thanh hiển thị).*

---

## 1. Bảng đối chiếu Chỉ số Cấu hình (`TankUpTemplate` Lv1 vs Go `tank_stats.go:29`)

| Thuộc tính | XML (`TankUpTemplate_table.xml`) | Go (`tank_stats.go:29`) | Trạng thái | Ghi chú |
| --- | --- | --- | --- | --- |
| `nTankId` | `10000031` | `10000031` | Khớp | Captain (`nClassification=3`, `nPosition=3`) |
| `nExternal` | `173` | — | Khớp | Skin mặc định `173` (`meiguoduizhang`) |
| `HP` | `3025` | `3025` | Khớp | Máu tối đa Lv1 |
| `Armor` (Giáp VL) | `198` | `198` | Khớp | |
| `Attack` (Công VL) | `221` | `221` | Khớp | Chỉ số tính sát thương Đánh thường/E & Khiên Space (`7.2 * Attack`) |
| `Pierce` (Xuyên VL) | `30` | `30` | Khớp | |
| `EnergyDef` (Giáp NL) | `188` | `188` | Khớp | |
| `EnergyAtk` (Công NL) | `107` | `107` | Khớp | Không dùng tính sát thương skill |
| `EnergyPen` (Xuyên NL) | `18` | `18` | Khớp | |
| `FireRateMS` (Tốc đánh) | `1000` | `1000` | Khớp | `1000ms` / phát |
| `MoveSpeed` (Tốc chạy) | `170` | `170` | Khớp | |
| `MP` | *(omitted → default 100)* | `100` | Khớp | Không chiêu nào tiêu hao MP (`0 MP`) |
| `Range` (Tầm bắn) | `336` | `336` | Khớp | |

---

## 2. Trích dẫn Nguyên văn Mô tả Chiêu (`garage.json` & `SkillTemplate_table.xml`)

### Đánh thường — `323100 (Phi Thuẫn / 飞盾)`
- **`SkillTemplate.szDesc`:** `技能性质：#COLOR_e88f1c_普攻_END#       伤害类型：无#ENTER#飞行道具：#COLOR_1bc38e_是_END##ENTER##ENTER#(炮弹)普通炮弹，基础属性伤害。`
- **Thông số XML:** `iFlyRange=336`, `iLifeTime=600` (tốc độ `336 / 0.6 = 560 px/s`), `iVolley=1`, `Effect 323100 (iEffect=1, iHarmType=1 → 1.0x physical)`.

### Nội tại — `323101 / 323111 (Chỉ Huy Chiến Trường / 战地指挥)`
- **`garage.json` (`323101`):** `Tính chất: Không Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER##COLOR_fff333_Bị động_END#: Dưới sự chỉ huy của Captain, mọi đồng đội trong phạm vi được tăng #COLOR_00ff00_10%_END# tốc độ di chuyển, giáp Vật Lý và giáp Năng Lượng. Khi Captain dùng kỹ năng, mọi đồng đội trong phạm vi còn được cổ vũ tạm thời: tốc độ di chuyển tăng #COLOR_00ff00_25%_END#, sát thương đánh thường phải chịu giảm #COLOR_00ff00_25%_END#, kéo dài #COLOR_00ff00_2 giây_END#.`
- **`SkillTemplate.szDesc` (`323101` / `323111`):** `技能性质：无       伤害类型：无#ENTER#飞行道具：#COLOR_1bc38e_否_END##ENTER##ENTER#在上尉的指挥下，范围内所有己方队友的移动速度，物理装甲以及能量护盾提高了#COLOR_00ff00_5%_END#，当上尉释放技能时，范围内的所有己方队友还将获得临时鼓舞效果：移动速度提高#COLOR_00ff00_25%_END#，受到的普通攻击伤害降低#COLOR_00ff00_25%_END#，持续#COLOR_00ff00_2_END#秒。` *(Lưu ý: text TQ cũ ở `323101` ghi nhầm `5%`, còn `BuffTemplate 323102/103/104`, `SkillTemplate 323401 szDesc`, `garage.json` và Python đều là **`10%`**).*

### Chiêu E — `323201 (Khiên Công Lý / 正义之盾)` → `323211 (Khiên trả về / 正义之盾返回)`
- **`garage.json` (`323201`):** `Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_ffae0d_Vật Lý_END##ENTER#Vật thể bay: #COLOR_1bc38e_Có_END##ENTER##ENTER#Ném Khiên Công Lý theo hướng chỉ định, gây #PH_76%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# lên kẻ địch trên đường bay và làm choáng #COLOR_00ff00_0,5 giây_END#. Khi bay tới điểm xa nhất, khiên quay về tay Captain, gây #PH_159%_IC# #COLOR_ffae0d_Sát Thương Vật Lý_END# lên mục tiêu trên đường về và làm choáng #COLOR_00ff00_1 giây_END#. Mỗi mục tiêu trúng khiên lúc quay về giảm #COLOR_00ff00_15%_END# hồi chiêu của kỹ năng này.#ENTER##ENTER#Tích tối đa #COLOR_00ff00_2_END# lần, mỗi lần dùng cách nhau #COLOR_00ff00_4 giây_END#.`
- **`SkillTemplate.szDesc` (`323201`):** `技能性质：#COLOR_f108e3_技能_END#       伤害类型：#COLOR_ffae0d_物理_END##ENTER#飞行道具：#COLOR_1bc38e_是_END##ENTER##ENTER#向指定方向投掷出正义之盾，对路径上的敌人造成#PH_76%_IC#的#COLOR_ ffae0d _物理伤害_END#并眩晕目标#COLOR_00ff00_0.5秒_END#，正义之盾到达最远处时还会返回到上尉手中，并再次对路径上的目标#PH_159%_IC#的#COLOR_ ffae0d _物理伤害_END#并眩晕目标#COLOR_00ff00_1秒_END#，正义之盾返回时每对一个目标造成伤害将降低该技能冷却#COLOR_00ff00_15%_END#。#ENTER#该技能可积攒#COLOR_00ff00_2_END#次，使用间隔#COLOR_00ff00_4秒_END#。`
- **`szDesc2`:** `Ném một tấm khiên nảy giữa kẻ địch, gây nhiều sát thương và làm choáng chúng.` / `投掷盾牌在敌人间弹射，造成多次伤害和晕眩`

### Chiêu Space — `323301 (Khiên Dũng Khí / 勇气之盾)`
- **`garage.json` (`323301`):** `Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Sau một nhịp tụ lực ngắn, triệu hồi Khiên Dũng Khí bảo vệ đồng đội trong phạm vi: nhận lá chắn trong #COLOR_00ff00_5 giây_END#, hấp thụ tối đa #PH_720%_IC# sát thương; lá chắn yếu dần theo thời gian. Trong thời gian có lá chắn, tốc độ di chuyển tăng #COLOR_00ff00_50%_END# (giảm dần theo thời gian) và nhận hiệu ứng #COLOR_00ff00_Không Thể Cản Phá_END#.`
- **`SkillTemplate.szDesc` (`323301`):** `技能性质：#COLOR_f108e3_技能_END#       伤害类型：无#ENTER#飞行道具：#COLOR_1bc38e_否_END##ENTER##ENTER#短暂蓄力后，召唤勇气之盾保护范围内的友方目标，使其获得一个持续#COLOR_00ff00_5秒_END#的护盾，最多可吸收#PH_720%_IC#的伤害，护盾的效果值随着时间逐渐衰减，护盾存在期间移动速度提高#COLOR_00ff00_50%_END#(效果随时间衰减)且获得势不可挡的效果。`
- **`szDesc2`:** `Cấp cho đồng đội trong phạm vi một lá chắn` / `使范围内的队友获得护盾`

### Chiêu R — `323401 (Khiên Vinh Quang / 荣耀之盾)`
- **`garage.json` (`323401`):** `Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Kỹ năng gồm hiệu ứng bị động và chủ động.#ENTER##ENTER##COLOR_fff333_Bị động_END#: Dưới sự chỉ huy của Captain, mọi đồng đội trong phạm vi được tăng #COLOR_00ff00_10%_END# tốc độ di chuyển, giáp Vật Lý và giáp Năng Lượng. Khi Captain dùng kỹ năng, mọi đồng đội trong phạm vi còn được cổ vũ tạm thời: tốc độ di chuyển tăng #COLOR_00ff00_25%_END#, sát thương đánh thường phải chịu giảm #COLOR_00ff00_25%_END#, kéo dài #COLOR_00ff00_2 giây_END#.#ENTER##ENTER##COLOR_fff333_Chủ động_END#: Dùng lên một đồng đội chỉ định: đồng đội đó và bản thân nhận Khiên Vinh Quang trong #COLOR_00ff00_1,25 giây_END#, chặn mọi đạn bay; trong thời gian này, hiệu ứng khống chế lên mục tiêu giảm #COLOR_00ff00_50%_END#.`
- **`SkillTemplate.szDesc` (`323401`):** `技能性质：#COLOR_f108e3_技能_END#       伤害类型：无#ENTER#飞行道具：#COLOR_1bc38e_否_END##ENTER##ENTER#该技能包括被动效果与主动效果。#ENTER##ENTER##COLOR_fff333_被动效果_END#：在上尉的指挥下，范围内所有己方队友的移动速度，物理装甲以及能量护盾提高了#COLOR_00ff00_10%_END#，当上尉释放技能时，范围内的所有己方队友还将获得临时鼓舞效果：移动速度提高#COLOR_00ff00_25%_END#，受到的普通攻击伤害降低#COLOR_00ff00_25%_END#，持续#COLOR_00ff00_2_END#秒。#ENTER##ENTER##COLOR_fff333_主动效果_END#：对指定的友方目标使用，使目标和自身可获得一个持续#COLOR_00ff00_1.25秒_END#的荣耀之盾，荣耀之盾可吸收所有的子弹飞行道具，期间目标受到的控制效果降低#COLOR_00ff00_50%_END#。`
- **`szDesc2`:** `Cấp cho đồng đội được chỉ định một tấm khiên giúp họ miễn nhiễm với đạn` / `使指定队友获得一个可免疫子弹的护盾`

---

## 3. Chi tiết Cơ chế & Buff trong Python (`captain_actions.py`)

1. **Khởi tạo (`on_spawn`):** Gắn `323101 (Nội tại Chiến Địa Chỉ Huy)` và chạy ngay `'command_aura'` mỗi `1000ms`, đồng thời quản lý `e_count=2`, `e_next_charge=0`.
2. **Hào quang (`480px`) & Cổ vũ (`_inspire` `480px`):**
   - `command_aura` mỗi `1000ms` gắn cho toàn bộ đồng minh sống (trừ công trình/vật bản đồ) trong `480px`: `323102 (+10% giáp vật lý 1.1s)`, `323103 (+10% giáp năng lượng 1.1s)`, `323104 (+10% tốc chạy 1.1s)`.
   - Khi dùng kỹ năng `slot != 0` (`1=E, 2=Space, 10=R`), `_inspire` gắn trong `480px`: `323121 (+25% tốc chạy 2s)` và `323122 (-25% sát thương đánh thường nhận vào 2s)`.
3. **E (`323201` → `323211`):**
   - Tích `2` lần (`8000ms`/lần), khoảng cách cast `4000ms`. Gửi `1572` kèm `count` và `next_charge`.
   - Lượt đi `323201`: tầm `480px`, tốc `600 px/s` (`480/800ms`), `0.76x physical`, xuyên địch (`actor_contact` bán kính `72`), xuyên tường (`wall=None`), gắn `323202 (Choáng 500ms)`. Nếu trúng `projectile_blocked` thì bị hủy ngay và **không** nảy lượt về.
   - Lượt về `323211`: bay từ điểm cuối lượt đi bám theo vị trí hiện tại của Captain (gửi `1562`), tốc `800 px/s`, `1.59x physical`, xuyên địch & xuyên tường, gắn `323212 (Choáng 1000ms)`. Mỗi mục tiêu trúng lượt về giảm `e_next_charge` đi `1200ms` (`15%` của `8000ms`) và gửi ngay `1572`.
4. **Space (`323301`):**
   - CD `30000ms`, gồng `500ms` (`Ready: 1 → 0`), khóa di chuyển/dùng chiêu (`blocked`) trong lúc gồng; nếu bị CC lúc đang gồng thì `interrupt()` hủy `ready`, đặt CD `10000ms` (`iSkillBreakCoolTime`), gửi `1583 (323301)` + `1572`.
   - Khi gồng xong: quét đồng minh trong `360px`, cấp khiên `323301 (7.2 * Attack)`, `323302 (Không Thể Cản Phá / Miễn CC 5s)` và `323303 (+50% tốc chạy giảm -5%/500ms trong 5s)`. Mỗi `500ms` khiên giảm `0.72 * Attack` (`10%`), khi khiên vỡ hoặc giảm về `0` thì gỡ luôn `323302, 323303` (`remove_buff(323301)`).
5. **R (`323401`):**
   - CD `6000ms`, bắt buộc chọn đồng minh (hoặc bản thân) còn sống trong `<= 600px`.
   - Cấp cho `{Captain, Target}` trong `1250ms` (override theo mô tả chiêu, dù cột thô `BuffTemplate.iPersistTime = 2000`): `323401 (Chặn mọi đạn bay — chỉ projectile_blocked, KHÔNG miễn cận chiến/AoE)` và `323402 (Giảm 50% thời gian hiệu ứng khống chế nhận vào)`.
