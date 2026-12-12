# Sasuke (`10000093` — `SasukeActions`) — Logic Python, Mô tả XML & Kiểm kê Assets

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID:** `10000093` (`Sasuke` / `左助` — Sát thủ / Bùng nổ / Dịch chuyển)
- **Hệ sát thương:** Năng Lượng (`energy` — `EnergyAtk` / `EnergyPen` / `EnergyDef`)
- **Tài nguyên:** Chakra (`MP: 100`, hồi `+2 MP / 1000ms` theo `TankUpTemplate` `iMpRecover: 2`)
- **Python class:** [`SasukeActions`](file:///f:/Work/bangbang-godot/BangBang_Offline/server/sasuke_actions.py) & `SasukeShadow`
- **Slots:** `{0: 368100 (Đánh thường), 1: 368201 (E), 2: 368301 (Space), 10: 368401 (R)}` (nội tại `368101 (Amaterasu)` ở ô bị động)

### Bảng chỉ số gốc (`TankUpTemplate_table.xml` Lv1–Lv6 vs Go `tank_stats.go:91`)
| Level | HP | Armor | Attack | Pierce | EnergyDef | EnergyAtk | EnergyPen | FireInterv | Speed | Range | MP / Rec |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| Lv1 (XML & Go) | `2599` | `149` | `107` | `30` | `159` | `288` | `52` | `950ms` | `170` | `408` | `100` / `+2 MP/s` |
| Lv2 (XML) | `2703` | `149` | `111` | `30` | `159` | `299` | `52` | `950ms` | `170` | `408` | `100` / `+2 MP/s` |
| Lv3 (XML) | `2859` | `149` | `118` | `30` | `159` | `316` | `52` | `950ms` | `170` | `408` | `100` / `+2 MP/s` |
| Lv4 (XML) | `3067` | `149` | `126` | `30` | `159` | `339` | `52` | `950ms` | `170` | `408` | `100` / `+2 MP/s` |
| Lv5 (XML) | `3326` | `149` | `137` | `30` | `159` | `368` | `52` | `950ms` | `170` | `408` | `100` / `+2 MP/s` |
| Lv6 (XML) | `3638` | `149` | `150` | `30` | `159` | `402` | `52` | `950ms` | `170` | `408` | `100` / `+2 MP/s` |

### Bảng mã ID (`SkillID`, `BuffID`, `SceneItemID`, `AINpcID`)
- **SkillID:**
  - `368100` (`Lá múa bóng` — Đánh thường, `408px`, `LifeTime 700ms` → `583 px/s`)
  - `368101` (`Amaterasu` — Bị động đánh dấu & thiêu đốt khi kỹ năng trúng địch)
  - `368201` (`Lôi Độn · Chidori` — E, CD `6000ms`, `Ready 100ms`, lướt `432px` tốc độ `960 px/s`)
  - `368301` (`Susanoo` — Space 1, CD `20000ms`, `100 MP`, nổ `192px`, vào dạng `8000ms`)
  - `368310` (`Đạn Amaterasu` — Đánh thường trạng thái Susanoo, `408px`, `LifeTime 600ms` → `680 px/s`)
  - `368320` (`Mũi Tên Indra` — Space 2, tầm `600px`, `Ready 50ms`, nổ `192px` sau `800ms`)
  - `368401` (`Thuấn Thân Thuật` — R1, CD `8000ms`, chặn 1 đòn đánh thường trong `4000ms`)
  - `368410` (`Thuấn Thân Thuật · Phản Công` — R2, tầm `720px`, `Ready 50ms`, dịch chuyển sau lưng `72px`)
  - `368421` (`Hiệu ứng biến mất phân thân` — phát lúc kết thúc phân thân R1)
- **BuffID:**
  - `368101` (`Amaterasu bị động` — vĩnh viễn `-1` khi spawn)
  - `368102` (`Thiêu đốt Amaterasu thường` — `EffectType 41`, `4000ms`, `0.75 * EnergyAtk` mỗi `1000ms`, giảm `-30%` hồi phục)
  - `368103` (`Lây lan Amaterasu thường` — `EffectType 38`, `4000ms`, kiểm tra lây mỗi `900ms` từ `250ms`)
  - `368311` (`Thiêu đốt Amaterasu Susanoo` — `EffectType 41`, `4000ms`, đốt cả lính/NPC, giảm `-30%` hồi phục)
  - `368312` (`Lây lan Amaterasu Susanoo` — `EffectType 38`, `4000ms`)
  - `368201` (`Lướt Chidori` — `EffectType 46`, hiệu ứng lướt E)
  - `368203` (`Chidori chạm mục tiêu` — `500ms`)
  - `368204` (`Tê liệt Chidori` — `EffectType 36` Root `1000ms` khi mục tiêu có `368305`)
  - `368301` (`Trạng thái Susanoo` — `EffectType 52`, `8000ms`, đổi slot `0 → 368310`)
  - `368302` (`Giảm sát thương Susanoo` — `EffectType 201 TypeParam 19`, `-25%` ST nhận trong `8000ms`)
  - `368304` (`Sẵn sàng Mũi Tên Indra` — `EffectType 52`, `8000ms`, đổi slot `2 → 368320`)
  - `368305` (`Dấu ấn Susanoo` — `3000ms`, có thể bị Cleanse gỡ)
  - `368306` (`Làm chậm Susanoo` — `-50%` tốc chạy `3000ms`, giảm dần `+5%` mỗi `600ms`)
  - `368401` (`Thế thân R1` — `4000ms`, chặn 1 đòn đánh thường kế tiếp)
  - `368403` (`Tàng hình R1` — `EffectType 26` Stealth `3000ms`, miễn chọn mục tiêu `Untargetable`)
  - `368404` (`Sẵn sàng R2` — `EffectType 52`, `3000ms`, đổi slot `10 → 368410`)
  - `368405` (`Ký hiệu Thuật Ẩn Thân trên kẻ tấn công` — `3000ms`, có thể bị Cleanse gỡ)
  - `368406` (`Miễn đánh thường R1` — `4000ms`)
  - `368408` (`Hiệu ứng biến mất Thế thân` — `700ms` khi `368401` gỡ/hết hạn)
  - `368412` (`Choáng R2` — `EffectType 30` Stun `1000ms`)
  - `368413` (`Tăng tốc R2` — `+50%` tốc chạy `3000ms`)
  - `368414` (`Khiên 3 lần R` — `EffectType 22`, `3000ms`, chặn `3` đòn sát thương trực tiếp không định kỳ)
  - `368415` (`Phản ứng R2` — `500ms`)
- **SceneItemID & AINpcID:**
  - `368320`, `368323` (vùng báo hiệu Mũi Tên Indra, `ObjectKind: 4`, `500ms` / `800ms`)
  - `368321`, `368322` (hiệu ứng & rung Mũi Tên Indra `shake: 4`, `ObjectKind: 4`, `1000ms` / `300ms`)
  - `368402` (`Phân Thân Sasuke` — `AINpc` `ObjectKind: 5`, `3000ms`)

### Danh sách Skin (`garagex.json`, `ItemTemplate`, `skin_catalog.go`)
- `2909311` → External `752` (`Sasuke II`, cấp 4)
- `2909312` → External `753` (`Sasuke III`, cấp 5)
- `2909313` → External `10686` (`Himitsu (Sasuke)` / `Áo Choàng Akatsuki`, bộ skill `608*` & clone `608402`)

---

## 2. Chi tiết Bị động, Kỹ năng & Mô tả FULL TEXT

| Mục | Mô tả nguyên văn (`garage.json` / `SkillTemplate_table.xml`) | Logic Python (`sasuke_actions.py`) |
| :--- | :--- | :--- |
| **MP & Amaterasu (`368101`)** | `garage.json` (`368101`): `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: Không#ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Kỹ năng trúng mục tiêu sẽ kích hoạt hiệu ứng Amaterasu."`<br>`SkillTemplate` (`368101`): `"技能性质：#COLOR_f108e3_技能_END#       伤害类型：无#ENTER#飞行道具：#COLOR_1bc38e_否_END##ENTER##ENTER#技能命中目标后触发天照效果#ENTER#Thiêu đốt/Độc làm giảm 30% hiệu quả hồi phục khi hiệu ứng còn tồn tại; không cộng dồn trên cùng một tank.#ENTER#Mỗi lần gây sát thương sẽ làm mới Thiêu Đốt: gây 4 nhịp sát thương: ngay lập tức, rồi sau 1, 2 và 3 giây (hiệu ứng tồn tại 4 giây)."`<br>`garage.json` (`368401` - Bị động): `"#COLOR_fff333_Bị động_END#:#ENTER#Mọi kỹ năng khi gây sát thương lên kẻ địch đều kèm hiệu ứng #COLOR_fff333_Amaterasu_END#: mỗi giây chịu #EN_75%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END#, kéo dài #COLOR_00ff00_4 giây_END#; kẻ địch đến gần mục tiêu đang bị Amaterasu thiêu đốt sẽ bị lây, một lần Amaterasu lây tối đa #COLOR_00ff00_12 giây_END#"` | `on_spawn`: cấp `368101`, `self.mp=100`, `+2 MP` mỗi `1000ms`. `_ignite`: gắn `(368102, 368103)` (skill) hoặc `(368311, 368312)` (đạn Susanoo), `duration = min(4000, chain['end']-now)` với chuỗi lây tối đa `12000ms` + tập `visited`. Gây 4 nhịp `0.75 * EnergyAtk` (`school='energy', periodic=True`) tại `0, 1000, 2000, 3000ms`. Sau `250ms` và mỗi `900ms` lan sang kẻ địch sống trong `144px` (`ExactCenter`); `form=False` bỏ qua NPC, `form=True` đốt & lây cả lính/NPC. `restore_hp` áp dụng `-30%` wound cho `368102`/`368311`. |
| **Đánh thường (`368100` / `368310`)** | `SkillTemplate` (`368100`): `"技能性质：#COLOR_e88f1c_普攻_END#       伤害类型：#COLOR_df84f3_能量_END##ENTER#飞行道具：#COLOR_1bc38e_是_END##ENTER##ENTER#普通子弹，造成能量伤害"`<br>`SkillTemplate` (`368310`): `"技能性质：#COLOR_e88f1c_普攻_END#       伤害类型：无#ENTER#飞行道具：#COLOR_1bc38e_是_END##ENTER##ENTER#天照子弹"` | Chặn nếu `start == dest`. Phá tàng hình `368403` (cấp `368414`). Thường `368100`: `408px`, `583 px/s` (`700ms`). Susanoo `368310`: `408px`, `680 px/s` (`600ms`), `on_bullet_hit` gọi `_ignite(..., form=True)`. |
| **Chiêu E (`368201`)** | `garage.json` (`368201`): `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER#Sau một nhịp tụ lực ngắn, lao về phía trước, gây #EN_206%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch va phải trên đường đi, đồng thời hồi cho bản thân #EN_100%_ER# máu và #COLOR_00ff00_20_END# điểm chakra.#ENTER##ENTER#Nếu kẻ địch đang chịu ảnh hưởng của 【Space - Susanoo】 thì sẽ bị tê liệt #COLOR_00ff00_1 giây_END#, không thể di chuyển."` | Chặn nếu `start == dest` hoặc đang `ready`/`dash`. Windup `100ms` (`Ready: 1 → 0`, bị CC/chết hủy + `1583`), lướt `432px` tốc độ `960 px/s` (`MoveType: 3`), va chạm dọc đường gây `2.06 * EnergyAtk` (`energy`) + Amaterasu + `368203`, tê liệt `368204` (`1000ms`) nếu địch có `368305`, hồi `1.0 * EnergyAtk` máu + `+20 MP` mỗi địch trúng. |
| **Chiêu Space (`368301` → `368320`)** | `garage.json` (`368301`): `"Tính chất: #COLOR_f108e3_Kỹ năng_END# Loại sát thương: #COLOR_df84f3_Năng Lượng_END##ENTER#Vật thể bay: #COLOR_1bc38e_Không_END##ENTER##ENTER##COLOR_fff333_Susanoo_END#:#ENTER#Tiêu hao #COLOR_00ff00_100_END# điểm chakra để vào trạng thái Susanoo trong #COLOR_00ff00_8 giây_END#; ở trạng thái này sát thương phải chịu giảm #COLOR_00ff00_25%_END# và mọi đòn đánh thường đều kèm hiệu ứng Amaterasu (đạn ở trạng thái Susanoo có thể đốt cháy lính). Khi kích hoạt, gây #EN_246%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch quanh bản thân và giảm #COLOR_00ff00_50%_END# tốc độ di chuyển (giảm dần theo thời gian), đồng thời đánh dấu kẻ địch #COLOR_00ff00_3 giây_END#; trong thời gian bị đánh dấu nếu trúng 【Lôi Độn · Chidori】 sẽ bị tê liệt #COLOR_00ff00_1 giây_END#, không thể di chuyển.#ENTER##ENTER##COLOR_fff333_Mũi Tên Indra_END#:#ENTER#Bắn Mũi Tên Indra; sau một nhịp ngắn oanh tạc khu vực mục tiêu, gây #EN_387%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mọi kẻ địch trong phạm vi."` | **Space 1 (`368301`):** Tốn `100 MP`, CD `20000ms`. Gắn `368301/368302 (-25% ST)/368304` `8000ms`; đổi slot `0 → 368310`, `2 → 368320` (giữ CD server). Nổ `192px` gây `2.46 * EnergyAtk` + Amaterasu + `368305 (3s)` + `368306 (-50% slow)`.<br>**Space 2 (`368320`):** Tầm `<=600px` trong map, `0 MP`, `Ready: 1` `50ms` → trả slot `2 → 368301` giữ nguyên CD → đặt `368320 (500ms)`, `368323 (800ms)` → `+500ms` đặt `368321 (1000ms)`, `368322 (300ms)` → `+800ms` nổ `192px` gây `3.87 * EnergyAtk` + Amaterasu. |
| **Chiêu R (`368401` → `368410`)** | `garage.json` (`368401` - Chủ động): `"#COLOR_fff333_Chủ động_END#:#ENTER#Trong #COLOR_00ff00_4 giây_END# sau khi thi triển, miễn nhiễm đòn đánh thường kế tiếp; sau khi chịu sát thương đánh thường sẽ để lại phân thân tại chỗ và vào trạng thái tàng hình, giảm #COLOR_00ff00_75%_END# hồi chiêu 【E - Lôi Độn · Chidori】, đồng thời đánh dấu kẻ tấn công.#ENTER##ENTER#Lúc này dùng lại kỹ năng sẽ hủy tàng hình và dịch chuyển tức thời ra sau lưng kẻ tấn công bị đánh dấu, gây #EN_200%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên nó và làm choáng mục tiêu #COLOR_00ff00_1 giây_END#; đồng thời trong #COLOR_00ff00_3 giây_END# bản thân nhận khiên chặn được #COLOR_00ff00_3_END# lần sát thương trực tiếp, được tăng tốc #COLOR_00ff00_50%_END# và lập tức hồi #COLOR_00ff00_30_END# điểm chakra."` | **R1 (`368401`):** CD `8000ms`, gắn `368401/368406 (4000ms)`. Nếu hết `4s` tự nhiên → gắn `368408 (700ms)`. Khi nhận đòn đánh thường (`basic=True`) → **chặn hoàn toàn sát thương (0 HP/Shield mất)**, gắn `368408`, tàng hình `368403 (3s, Untargetable)`, `368404 (3s)`, đánh dấu `368405` lên địch, giảm `75%` CD còn lại của E, để lại phân thân `368402 (AINpc 3s → nổ FX 368421)`.<br>**R2 (`368410`):** Yêu cầu mục tiêu sống, nhìn thấy (`!Untargetable`), còn `368405`, cách `<=720px`. Phá tàng hình `368403` (cấp ngay `368414` chặn `3` lần sát thương trực tiếp trong `3s`), windup `50ms` → dịch chuyển sau lưng mục tiêu `72px` (`ClearTankLanding`), gây `2.0 * EnergyAtk` + Amaterasu + `368412 (choáng 1s)` + `368415`, tăng `50%` tốc chạy `368413 (3s)` + `+30 MP`. |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)
- **Body / Chassis (`c/`):** Thường `6388..6390` (`751/752/753`); Skin SSS `10686` (`9750/9751`).
- **Đạn & Nổ đạn (`e/bullet/`, `e/blow/`):** `bullet_zuozhu01@4` (`368100`), `bullet_zuozhu02@6` (`368310`), skin `_pf01@4` / `_pf02@6`; nổ đạn `normal_bullet_blow02`, nổ tụ E `blow/skill_zuozhu03` (`skill_zuozhu_pf03`).
- **Hiệu ứng chiêu (`e/use/`, `e/item/`):** `use/skill_zuozhu01` (E `368201`), `use/skill_zuozhu02` (Space 2 `368320`), `use/skill_zuozhu05` (phân thân hết hạn `368421`), `use/skill_zuozhu06` (Space 1 `368301`), `item/si_zuozhu01` (`368321` Mũi tên Indra), cùng bộ skin `*_pf*`.
- **Buff FX (`e/buff/`):** `buff_zuozhu` (`368414`), `buff_zuozhu01` (`368401`), `buff_zuozhu02` (`368408`), `buff_zuozhu03` (`368201`), `buff_zuozhu04` (`368204`), `buff_zuozhu05` (`368405`), `buff_zuozhu06` (`368415`), `buff_zuozhu5` (`368301`), `buff_zuozhu6` (`368102`/`368311`), cùng đầy đủ bộ `_pf*` cho skin `10686`.
- **UI & Avatar (`i/`, `l/`, `e/face/`):** `skill_zuozhu01/02/04`, `skill_zuozhu_himitsu_e/r/space_v1`, `buff_zuozhu02..05`, `zuozhu01..03`, `zuozhu_pf01`, `zuozhu03` (`face`), `tblow/zuozhu_blow` (skin `6082`/`9122`).
- **Âm thanh (`a/s/d/`):** Không có SFX riêng theo tên Sasuke; dùng `deadtank2.mp3` trong `TankExternalTemplate_table.xml`.
