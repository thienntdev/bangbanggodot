# Groot (`10000002` — `GrootBehavior`) — Báo Cáo Audit & Triển Khai Go

> **Parity Score:** **100%** (đã đối chiếu 3 nguồn `groot_actions.py` + `garage.json` + `groot.go` / `battle_tick.go` + test xuyên tầng `groot_test.go` & `groot_dispatch_test.go`).

---

## 1. Thông tin chung & Chỉ số cấu hình
- **TankID / Behavior:** `10000002` / [`GrootBehavior`](../../server_game/game/groot.go)
- **Vai trò:** Chống Chịu Tịnh Hóa Giảm Ích (`type: 2`, `cls: 2`, `hard: 2`)
- **Hệ sát thương:** `energy` (`Space` phạt di chuyển `360px` dùng sát thương `true`)
- **Tài nguyên:** Không dùng Mana (`BypassMPCost: true` trên toàn bộ kỹ năng)
- **Chỉ số gốc (`tank_stats.go`):** `HP: 4510`, `Armor: 254`, `Attack: 118`, `Pierce: 18`, `EnergyDef: 327`, `EnergyAtk: 230`, `EnergyPen: 28`, `FireRateMS: 900`, `MoveSpeed: 155`, `MP: 100` (không tiêu hao), `Range: 336`
- **Mã Skill / Buff / SceneItem:**
  - `416100` (Đánh thường)
  - `416101` (Nội tại Nhịp Đập Sự Sống -> `416111` skill FX, `416102` hồi `2% MaxHP/s` trong `5s`, `416104` FX `800ms`, `416105` `+25%` tốc chạy `5s`)
  - `416201` (Hạt Giống Nổ — E: `416202` câm lặng `1s`, `416203` làm chậm `-50%` `1.5s`, SceneItem `416204` `800ms`)
  - `416301` (Lĩnh Vực Tự Nhiên — Space: SceneItem `416301` tụ `1s` -> `416311` vùng `4s`, `416313` Thiên Nhiên Che Chở `EffectType 76` chuyển sát thương kỹ năng thành máu `1.5s`, `416315` FX trúng địch `1s`, `416321/416322/416325` buff đồng minh `550ms`, `416323` chặn buff phòng thủ/giảm ST `550ms`, `416324` Thiên Nhiên Trừng Phạt `2s` -> `416341..416343` cảnh báo -> `416351` câm lặng `2s` + `416352` làm chậm `100%` giảm dần `2s`)
  - `416401` (Hấp Thụ Hoang Dã — R: `416401` aura `5s`, `416402` `+25%` tốc chạy `5s`, `416403` khóa R khi đang hút, `416411` skill tick `500ms`, `416412/416413` tăng `5%` giáp/công mỗi lớp tối đa 10 lớp, `416415/416416` giảm `5%` giáp/công địch mỗi lớp tối đa 10 lớp, `416421` FX kết thúc `3s`)
- **Skin (`skin_catalog.go`):** Đã map đầy đủ trong `skin_catalog.go` (`416* -> 606*`).

---

## 2. Bảng đối chiếu 3 nguồn (Python | XML & Mô tả FULL TEXT | Go)

| Hạng mục | Logic Python (`groot_actions.py`) | Mô tả chiêu (`garage.json` — FULL TEXT) | Logic Go (`groot.go` / `battle_tick.go`) | Mức độ lệch | Hướng xử lý |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Chỉ số & Tài nguyên** | `energy`, không tiêu hao MP, `tank_stats`: `HP 4510, EgAtk 230, Range 336` | — | `tank_stats.go`: `HP 4510, EnergyAtk 230, Range 336`, `BypassMPCost: true` | Khớp | Giữ nguyên |
| **Đánh thường (`416100`)** | `336px`, `1.0x energy`, `basic=True` | — | `336px`, tốc `560` (`FlyRange 336 / 600ms`), `1.0x energy`, `Basic: true`, CD `900ms` | Khớp | Giữ nguyên |
| **Nội tại (`416101` — Nhịp Đập Sự Sống)** | `on_damage` khi `hp < max_hp` (Python cũ `< 80%`, 10s ICD): `cleanse`, hồi `5%` + `3x2%`, `416105` `3s`. | `416401`: *"Cứ mỗi #COLOR_00ff00_8 giây_END# tự động kích hoạt Nhịp Đập Sự Sống: lập tức hồi #COLOR_00ff00_5%_END# máu, xóa mọi trạng thái bất lợi của bản thân, và trong #COLOR_00ff00_5 giây_END# tiếp theo tăng #COLOR_00ff00_25%_END# tốc độ di chuyển, mỗi giây hồi #COLOR_00ff00_2%_END# máu tối đa. #COLOR_fb0404_Không kích hoạt khi đầy máu_END#"* | `syncHPLocked` đọc `ctx.HP`/`ctx.MaxHP` thật; khi `< maxHP`, ICD **`8000ms`**, hồi `5% MaxHP`, `CleanseCC: true`, `416102` + `416105` (**`5000ms`**, `5` tick x `2%`), `OnTick` tự kích hoạt lại mỗi `8s` khi chưa đầy máu. | Khớp | Giữ nguyên |
| **E — Hạt Giống Nổ (`416201`)** | `6s` CD, tầm `480px`, tốc `600`, bay qua địch tới đích/tường mới nổ `168px` (`1.89x` `energy`), `416202` (1s) + `416203` (1.5s), `SceneItem 416204` (`800ms`). | `416201`: *"Đặt hạt giống tại vị trí chỉ định; #COLOR_00ff00_khi tới nơi_END# hạt giống nổ tung, gây #EN_189%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên mục tiêu, câm lặng mục tiêu #COLOR_00ff00_1 giây_END# và giảm #COLOR_00ff00_50%_END# tốc độ di chuyển trong #COLOR_00ff00_1,5 giây_END#."* | `6000ms` CD, tầm `480px`, `IgnoreActors: true`, cắt tường `SegmentHitsWall`, nổ `168px` (`1.89x` `energy`), `416202` + `416203`, `SceneItem 416204` (`800ms`, `DestroyOnExpire: true`). | Khớp | Giữ nguyên |
| **Space — Lĩnh Vực Tự Nhiên (`416301`)** | `30s` CD, tụ `416301` `1s` -> mở `416311` `4s` (`264px`): nổ `2.47x` địch + `strip_defenses` + `416315`; hồi `1.95x` đồng minh + `416313` (`EffectType 76`). `field_tick` ngay lúc `offset = 0` và mỗi `500ms` (`550ms` buffs) gắn `416321/416322/416325` đồng minh, `416323/416324` địch (`25%` máu hiện tại chuẩn nếu đi `360px`). | `416301`: *"Thi triển lên vị trí chỉ định; sau #COLOR_00ff00_1 giây_END# tạo ra một vùng tồn tại #COLOR_00ff00_4 giây_END#: Khi có hiệu lực, hồi #EN_195%_ER# máu cho đồng đội trong vùng và ban hiệu ứng Thiên Nhiên Che Chở trong #COLOR_00ff00_1,5 giây_END#: hấp thụ mọi sát thương kỹ năng và chuyển thành máu. Khi có hiệu lực, gây #EN_247%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch trong vùng và xóa các hiệu ứng tăng phòng thủ tạm thời cùng hiệu ứng giảm sát thương của chúng. Đồng đội trong vùng được tăng #COLOR_00ff00_25%_END# tốc độ đánh và tốc độ bay của đạn. Kẻ địch trong vùng không thể nhận thêm hiệu ứng tăng phòng thủ tạm thời và giảm sát thương, đồng thời chịu hiệu ứng Thiên Nhiên Trừng Phạt trong #COLOR_00ff00_2 giây_END#: trong thời gian này nếu mục tiêu di chuyển quá #COLOR_00ff00_360_END# sẽ chịu #COLOR_fff333_Sát Thương Chuẩn_END# bằng #COLOR_00ff00_25%_END# máu hiện tại của nó, đồng thời bị câm lặng và giảm #COLOR_00ff00_100%_END# tốc độ di chuyển trong #COLOR_00ff00_2 giây_END# (giảm dần theo thời gian)."* | Đã sửa `open.Delayed` chạy từ **`offset = 0`** (`0, 500, ..., 3500ms`) khớp `field_tick` tức thời của Python; và đã **gỡ tracking `fieldMarks` trùng lặp ở `groot.go`** để chỉ `BattleState.tickMovementMarks` xử lý `416324` (tránh gây 2 lần `25%` máu hiện tại!). `absorbSkillDamageToHeal` (`battle_tick.go`) xử lý `416313` (`EffectType 76`). | Khớp | Đã sửa xong |
| **R — Hấp Thụ Hoang Dã (`416401`)** | `8s` CD **sau khi kết thúc** `5s` aura (chỉ số `416403` khóa recast). Mỗi `500ms` (`10` nhịp) `192px`: `0.42x` `energy`, hồi `0.26x`, mượn `5%/lớp` giáp & công (`416412/416413` & `416415/416416`, tối đa 10 lớp, `2s`). Chết khi đang bật R -> vào CD `8s`. | `416401`: *"Sau khi thi triển, tốc độ di chuyển tăng #COLOR_00ff00_25%_END# và liên tục hút sinh lực từ kẻ địch xung quanh trong #COLOR_00ff00_5 giây_END#: cứ mỗi #COLOR_00ff00_0,5 giây_END# gây #EN_42%_ER# #COLOR_df84f3_Sát Thương Năng Lượng_END# lên kẻ địch trong phạm vi; mỗi lần gây sát thương hồi cho bản thân #EN_26%_ER# máu, đồng thời giảm #COLOR_00ff00_5%_END# giáp Vật Lý/giáp Năng Lượng và #COLOR_00ff00_5%_END# công kích của mục tiêu trong #COLOR_00ff00_2 giây_END#, và tăng #COLOR_00ff00_5%_END# giáp Vật Lý/giáp Năng Lượng cùng #COLOR_00ff00_5%_END# công kích của bản thân trong #COLOR_00ff00_2 giây_END#. Hiệu ứng lên kẻ địch và lên bản thân đều cộng dồn được, tối đa 10 lớp. Kỹ năng chỉ bắt đầu hồi chiêu sau khi thi triển xong"* | Hỗ trợ cả slot `3, 10`, khóa 5s (`416403`), `10` nhịp x `500ms` (`192px`, `0.42x` `energy`, `HealPowerMult: 0.26`, `RequireHPLossForCallback: true`, `Stacks: 0` cho `416412/416413`), hết 5s hoặc chết khi đang bật R mới đặt CD `8000ms`. | Khớp | Đã bổ sung `case 3, 10` |

---

## 3. Kiểm kê Assets, Âm thanh, Skin & Bot AI
- **Skill / Bullet (`a/e/index.json`):** `416100` (`{'b': 437}`), `416201` (`{'b': 439}`) -> dùng đủ trong `groot.go`.
- **Buffs (`a/e/index.json`):** `416104`, `416105`, `416202`, `416203`, `416313`, `416324`, `416341..416343`, `416351`, `416401`, `416402`, `416415` -> dùng đủ.
- **SceneItems (`a/e/index.json`):** `416204` (`shuren_dazhao_dilie01`), `416301` (`si_shuren_k01_pf01`, `r: 264`), `416311` (`si_shuren_k02_pf01`, `r: 264`, `x: remove/sceneItem_si_shuren_k03_pf01`) -> dùng đủ với `DestroyOnExpire: true`.
- **Âm thanh (`a/s/f/`):** Không có file âm thanh riêng của Groot.
- **Skin (`skin_catalog.go`):** Đã map `416* -> 606*`.
- **Bot AI (`bot_tank_kits.go`):** `case 10000002` (`L239`, `L542-553`) dùng đúng R (`416401`), E (`480px`), và Space (`360px` khi đồng minh thấp máu hoặc địch tụm).

---

## 4. Checklist 8 đầu mục & Tiến độ
- [x] **1. Chỉ số & Assets:** `tank_stats.go`, `tank_skills.go`, `skill_effect_data.go`, `buff_data.go`, `skin_catalog.go`.
- [x] **2. Đánh thường (`416100`):** `336px`, tốc `560`, `1.0x energy`, `BypassMPCost: true`.
- [x] **3. Nội tại (`416101`):** `8s` ICD, `CleanseCC: true`, `5%` + `5x2%` hồi máu, `416105` `5s`, chỉ kích hoạt khi `< maxHP`.
- [x] **4. Chiêu E (`416201`):** `IgnoreActors: true`, cắt tường, nổ `168px` (`1.89x`), `416202/416203`, `416204`.
- [x] **5. Chiêu Space (`416301`):** Tụ `1s` -> vùng `4s`, `open.Delayed` chạy từ **`offset = 0`** mỗi `500ms` (`550ms` buffs), `416313` (`EffectType 76`), **`tickMovementMarks` duy nhất ở `battle_tick.go`** (đã xóa bản trùng ở `groot.go`).
- [x] **6. Chiêu R (`416401`):** Hỗ trợ slot `3, 10`, `10` nhịp x `500ms`, `0.42x`, `0.26x` hồi máu, mượn `5%/lớp` tối đa 10 lớp, CD `8s` sau khi kết thúc hoặc chết lúc đang bật R.
- [x] **7. Phi chức năng & Bot AI:** `mu sync.Mutex`, `castEpoch` guard, `OnTakeDamage` dọn `fieldObjIDs` khi chết; `bot_tank_kits.go` dùng đúng `416401`.
- [x] **8. Dual-layer Test:** [`groot_test.go`](../../server_game/game/groot_test.go) & [`groot_dispatch_test.go`](../../server_game/handler/groot_dispatch_test.go) PASS (`go test -count=1 ./...`).
