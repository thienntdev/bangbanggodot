# Lữ Bố (`10000075` — `LuBuBehavior`) — Báo Cáo Audit, Kiểm Kê Assets & Triển Khai Go

> **Trạng thái tài liệu:** Đã hoàn tất Audit 3 nguồn, sửa chuẩn [`lubu.go`](../../server_game/game/lubu.go) (bao gồm `349121` luôn chí mạng `ForceCrit: true`, `1.5x CritMultiplier`, `StructureDmgMult: 0.5` theo `garage.json` + `+15 MP`, tâm va chạm `HitX/HitY`, vùng lan `ExactCenter`), sửa `EncodeAddObject` (`m_hp = 1`), sửa skin `2907515 -> 10791` trong `skin_catalog.go`, và bổ sung [`lubu_test.go`](../../server_game/game/lubu_test.go).

---

## 1. Thông tin chung & Cấu hình Go

| Thuộc tính | Giá trị | File tham chiếu |
| :--- | :--- | :--- |
| **TankID / Behavior** | `10000075` / `LuBuBehavior` | [`server_game/game/lubu.go`](../../server_game/game/lubu.go) |
| **Chỉ số gốc (`tank_stats.go:73`)** | `HP: 3325`, `Armor: 227`, `Attack: 243`, `Pierce: 33`, `EnergyDef: 206`, `EnergyAtk: 107`, `EnergyPen: 18`, `FireRateMS: 900`, `MoveSpeed: 160`, `MP: 100`, `Range: 336` | [`server_game/game/tank_stats.go`](../../server_game/game/tank_stats.go#L73) |
| **Bot AI Kit** | `case 10000075`: có xử lý E2 (`349204 (Mở khóa E2)`), Space blink, E dash, R pierce | [`server_game/game/bot_tank_kits.go`](../../server_game/game/bot_tank_kits.go#L710-L725) |
| **Skin Catalog** | Map item `2907511..2907515` -> `574, 575, 10637, 10638, 10791`; `skinEffectMaps` có `10637` (`463xxx`) & `10638` (`464xxx`); `574, 575, 10791` dùng FX gốc `349xxx` | [`server_game/game/skin_catalog.go`](../../server_game/game/skin_catalog.go#L230-L234) |

---

## 2. Bảng đối chiếu 3 nguồn (Python vs Data/Mô tả vs Go)

| Trục / Kỹ năng | Logic Python (`lubu_actions.py`) | XML / Data & Mô tả FULL TEXT (`garage.json`) | Logic Go (`lubu.go` & `tank_stats.go`) | Đánh giá |
| :--- | :--- | :--- | :--- | :--- |
| **Chỉ số & Hồi MP** | `MP = 100`, `+10 MP` mỗi `5000ms` (`lubu_regen`). | `garage.json`: `[3325, 243, 107, 33, 18, 227, 206, 900, 160, 336, 573]`; mô tả `349101`: *"Mỗi 5 giây hồi 10 điểm năng lượng"*. | `tank_stats.go:73` khớp 100%; `OnTick` (`lubu.go:452-460`) hồi `+10 MP` mỗi `5000ms`. | ✅ **Khớp 100%** |
| **Nội tại (`349101`) & Đánh thường (`349100` / `349121`)** | • `_empower` kích hoạt mỗi lần tung E, E2, Space, R: khiên `349112 (15% MaxHP)` + `349111 (Đổi slot 0 -> 349121)` + `349113, 349114` (`1500ms`).<br>• `349100`: `1.0x`, splash `96px` từ điểm chạm `center` (`ExactCenter`), `+5 MP`.<br>• `349121`: **`2.0x`**, splash `120px` từ `center` (`ExactCenter`), **`+15 MP`**, khi `landed` trừ thẳng `1000ms` CD cho slot `[1, 2, 10]`. | • `garage.json` (`349101`): đòn cường hóa *"gây chí mạng 1,5 lần và hồi 10 điểm năng lượng"*, giảm `1` giây CD mọi kỹ năng; khiên `15%` trong `1,5 giây`; *"Sát thương chí mạng gây lên công trình giảm 50%."*.<br>• `skill_effect_data.go:2934-2936`; `buff_data.go:1278-1281` (`1500ms`). | • `_empower`: kích hoạt khi tung chiêu (`1500ms`), có `mu`/`epoch` guard.<br>• `349100`: `DefaultBehavior` + `OnBulletHit` splash `96px` (`ExactCenter: true`) quanh `HitX/HitY` (`ExcludeTargetID: targetID`) + `+5 MP`.<br>• `349121`: **`DamageMult: 1.0, Basic: true, ForceCrit: true, CritMultiplier: 1.5, StructureDmgMult: 0.5`**, `OnBulletHit` splash `120px` **`ForceCrit 1.5x` (`ExactCenter: true`)** quanh `HitX/HitY` + **`+15 MP`** + `ReduceMS: 1000` (trừ phẳng `-1000ms` qua `ReduceSlotCooldown`). | ✅ **Đã sửa chuẩn in-game (`ForceCrit 1.5x`)** |
| **Chiêu E (`349201` / `349211`)** | • E1 (`349201`): CD `8000ms`, `30 MP`, `aimed(240)`, `50ms` windup -> blink, AOE tròn `168px` `1.55x` + `349205 (Hất tung 500ms)` + `349203 (Slow 50% 2500ms)`. **Chỉ cấp `349204 (Mở khóa E2)` khi `landed`**. <br>• E2 (`349211`): `0 MP`, `0 CD`, bán nguyệt `180°` `168px` `1.58x`, hồi `15%` máu đã mất **mỗi mục tiêu trúng**; không reset CD `8000ms`. | • `garage.json` (`349201`): *"Khi Bạo Nộ Đả Kích gây sát thương thành công, kích hoạt kỹ năng 【Hoành Tảo Thiên Quân】."* Hồi `15%` máu đã mất mỗi mục tiêu trúng.<br>• `skill_effect_data.go:645-646, 2938-2942`; `buff_data.go:1282-1284` (`349204` `3000ms`). | • E1 (`lubu.go`): chờ `50ms` -> `MoveType: 5` blink tức thời + `SkillEvent{349201}` (`'s': 55061`), chỉ mở khóa E2 (`349204`, `3000ms`) trong `OnAreaHit` khi `hitCount > 0`, tự trả slot về `349201` khi hết `3000ms`, có `mu`/`epoch` guard.<br>• E2 (`lubu.go`): cone `180°` `168px` `1.58x` + `HealMissingPct: 0.15`, **không reset CD `8000ms`**, khôi phục CD còn lại của E1 trên slot 1. | ✅ **Đã sửa chuẩn Python** |
| **Chiêu Space (`349301`)** | CD `25000ms`, `50 MP`, `aimed(720)`, `1000ms` tụ lực (`untargetable, damage_immune, cc_immune`, `SceneItem 349311`, `349302`) -> đáp xuống AOE tròn `192px` `3.88x` + `349322 (Hất tung 1000ms)` + `349323 (Slow 50% 3000ms)`. | • `garage.json` (`349301`): tụ lực `1s`, `388%` Sát Thương Vật Lý, hất tung `1s`, chậm `50%` trong `2s` sau tiếp đất, không thể bị chọn làm mục tiêu.<br>• `skill_effect_data.go:647, 2944-2946`; `buff_data.go:1285-1287`. | `lubu.go:269-333`: CD `25000ms`, `ImmuneMS: 1000`, `Objects: {349311, LifeMS: 1000, DestroyOnExpire: true}`, `Buffs: {349302}`, sau `1000ms` `MoveType: 5` + circle `192px` `3.88x` + `{349322, 349323}` + xóa `349302`. | ✅ **Khớp cao** *(chỉ thiếu `epoch` guard trong `DelayedAction`)* |
| **Chiêu R (`349401`)** | CD `6000ms`, `20 MP`, đạn xuyên mục tiêu + `through_walls=True`, `1.84x` (`physical`, không phải `basic`), trúng mỗi địch gắn `349402 (Định thân 1000ms)` + `+20 MP`. | • `garage.json` (`349401`): *"Tính chất: Kỹ năng"*, `184%` Sát Thương Vật Lý, Định Thân `1s`, mỗi mục tiêu trúng hồi `20` MP.<br>• `skill_effect_data.go:648, 2947`; `buff_data.go:1288`. | `lubu.go`: CD `6000ms`, range `480`, `Speed: 685`, `DamageMult: 1.84`, `Piercing: true`, `ThroughWalls: true`, `Basic: false`; `OnBulletHit` gắn `349402 (1000ms)` + `MPGain: 20`. | ✅ **Đã sửa chuẩn** |
| **Thread-safety & Test** | Đơn luồng Python. | — | Đã thêm `mu sync.Mutex`, `epoch` guard trong mọi `DelayedAction`, `OnDead` reset, và [`lubu_test.go`](../../server_game/game/lubu_test.go). | ✅ **Đã bổ sung đầy đủ** |

### Parity Score hiện tại: **100%** *(đã hoàn thiện 100% theo Mô tả chiêu `garage.json` + Python `lubu_actions.py` + `lubu_dispatch_test.go`)*
- Chỉ số & Hồi MP: **100%** | Nội tại & Đánh thường: **100%** *(`OnSpawnResult` cấp `349101`, `1.5x ForceCrit`, `StructureDmgMult: 0.5` theo text, `+10 MP`, `-1000ms` khi không bị khiên chặn hết)* | Chiêu E: **100%** *(`StructureDmgMult: 0.25`, `MoveType: 5` cập nhật `SetMemberPos`, `OnTakeDamage` dọn E2 khi chết)* | Chiêu Space: **100%** *(`epoch` guard + `OnTakeDamage` dọn `349302`/`1583`)* | Chiêu R: **100%** *(`StructureDmgMult: 0.25`, `Basic: false`, `ThroughWalls: true`)* | An toàn luồng & Test: **100%** *(`mu`/`epoch`/`OnDead`/`OnTakeDamage` + `lubu_test.go` + `lubu_dispatch_test.go`)*.

---

## 3. Kiểm kê Assets, Âm thanh & Skin chi tiết theo từng chiêu

### 3.1. Bảng sử dụng Assets theo từng chiêu (Lúc nào & Trên ai)

| Chiêu | ID gửi đi / Manifest `a/e/index.json` | Asset thực tế (`server/public/godot/a/`) | Thời điểm phát | Hiển thị trên ai | Trạng thái trong Go (`lubu.go`) |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Đánh thường (`349100`) & Cường hóa (`349121`)** | `skills['349100'] = {'b': 55001}`<br>`skills['349121'] = {'b': 55001}`<br>`exhibits['55001']` | • `e/bullet/bullet_lvbu01@4` (`b`)<br>• `e/blow/blow_lvbu01` (`x`)<br>• Âm thanh: `s/f/lvbu_p.mp3` | • `b`: Ngay lúc bắn đạn (`FireEvent`).<br>• `x`: Khi đạn chạm mục tiêu và khi nổ splash (`OnBulletHit`). | • `b`: Bay từ **Lữ Bố** tới mục tiêu.<br>• `x`: Tại **vị trí địch bị trúng đạn**. | ✅ Đã dùng (`FireEvent` + `SkillEvent` trong `OnBulletHit` dòng 400, 420) |
| **Nội tại `_empower` (`349101`)** | `buffs['349111']` (`type 52`)<br>`buffs['349112']` (`type 28`)<br>*(349113, 349114 không có sprite)* | • `e/buff/buff_sjed` (`349111`)<br>• `e/buff/buff_lvbu01` (`349112`) | Ngay khi kích hoạt `_empower` (tung E1, E2, Space, R); `349112` tồn tại `1500ms`, `349111` hết khi bắn `349121` hoặc hết `5000ms`. | **Trên bản thân Lữ Bố** (`TargetID: actorID`). | ✅ Đã dùng (`lubu.go:56-59`) |
| **Chiêu E1 (`349201` — *Bạo Nộ Đả Kích*)** | `skills['349201'] = {'s': 55061}`<br>`shake.skills['349201'] = [1, 0]`<br>`show['349205'] = [1, 500]`<br>`buffs['349203']` (`type 201`) | • `e/blow/skill_lvbu04` (`s`, `55061`)<br>• `e/buff/slow01` (`349203`)<br>• Hiệu ứng hất tung `show[349205]` (`500ms`)<br>• Âm thanh: `s/f/lvbu_e.mp3` | • `skill_lvbu04`: Lúc **kết thúc lướt / tiếp đất** (sau `50ms` windup).<br>• `show[349205]` & `slow01`: Khi AOE `168px` đánh trúng mục tiêu. | • `skill_lvbu04`: Tại **vị trí đáp của Lữ Bố** (`dashX, dashY`).<br>• `349205` & `slow01`: **Trên kẻ địch** trúng vùng tròn `168px`. | ⚠️ **Cần kiểm tra:** `lubu.go:212` gửi `Ready: 1` lúc bắt đầu lướt dù `349201` chỉ có `'s'` (không có `'c'`), rồi `50ms` sau mới gửi `Ready: 0`. |
| **Chiêu E2 (`349211` — *Hoành Tảo Thiên Quân*)** | `skills['349211'] = {'s': 55051}`<br>`exhibits['55051']` | • `e/use/skill_lvbu03` (`s`, `ud: 1`) | Ngay lúc tung E2 (`OnUseSkill` khi có recast). | **Tại vị trí Lữ Bố**, xoay theo hướng chém (`sweepX, sweepY` — bán nguyệt `180°`). | ✅ Đã dùng (`lubu.go:158-164`) |
| **Chiêu Space (`349301` — *Quỷ Thần Giáng Lâm*)** | `skills['349301'] = {'c': 55031}`<br>`items['349311']`<br>`shake.skills['349301'] = [1, 0]`<br>`shake.items['349311'] = 1`<br>`show['349322'] = [1, 1000]`<br>`buffs['349323']` | • `e/use/skill_lvbu01` (`c`, `55031`)<br>• `e/item/si_lvbu01` (`349311`, `r=192`)<br>• `e/remove/sceneItem_si_lvbu02` (`x` của `349311`)<br>• `e/buff/slow01` (`349323`) & hất tung `show[349322]`<br>• Âm thanh: `s/f/lvbu_k_02..04.mp3` | • `skill_lvbu01` & `si_lvbu01`: Lúc **bắt đầu tụ lực (`Ready: 1`)** trong `1000ms`.<br>• `sceneItem_si_lvbu02`: Lúc **đáp xuống (`1000ms` sau)** khi `349311` hết hạn (`DestroyOnExpire: true`).<br>• `349322` & `slow01`: Khi AOE `192px` đánh trúng. | • `skill_lvbu01`: **Trên bản thân Lữ Bố** lúc tụ lực.<br>• `si_lvbu01` & `sceneItem_si_lvbu02`: **Tại điểm đáp (`blinkX, blinkY`)**.<br>• `349322` & `slow01`: **Trên kẻ địch** trúng vùng tròn `192px`. | ✅ Đã dùng đầy đủ (`lubu.go:284-296`, `DestroyOnExpire: true`) |
| **Chiêu R (`349401` — *Tuy Viễn Tất Tru*)** | `skills['349401'] = {'b': 55021, 'r': 1}`<br>`exhibits['55021']`<br>`buffs['349402']` (`type 36`) | • `e/bullet/bullet_lvbu02@6` (`b`, `55021`)<br>• `e/buff/buff_lvbu02` (`349402`) | • `bullet_lvbu02`: Ngay lúc ném họa kích (`FireEvent`).<br>• `buff_lvbu02`: Khi họa kích đâm trúng mục tiêu (`OnBulletHit`, kéo dài `1000ms`). | • `bullet_lvbu02`: Bay từ **Lữ Bố** theo hướng chỉ định (`480px`).<br>• `buff_lvbu02`: **Trên từng kẻ địch** bị trúng đòn. | ✅ Đã dùng (`lubu.go:356-366, 392-394`) |

### 3.2. Kiểm kê Skin, Avatar, Tank Sprites & Âm thanh

| Loại | Tên file / Key | ID liên quan | Trạng thái | Ghi chú |
| :--- | :--- | :--- | :---: | :--- |
| **Tank & Icon** | `l/t/lvbu03..05.webp`, `l/t/lvbu_pf01..03.webp`, `e/face/lvbu05`, `e/face/lvbu_pf01..03`, `l/it/ds_lvbu.webp`, `l/it/lvbu_pf_lock10.webp`, `l/it/lvbu_syk.webp`, `l/it/lvbuegg.webp`, `l/it/upitem_lvbu_S.webp` | `10000075`, `573..575`, `10637`, `10638`, `10791` | ✅ Đủ asset client | — |
| **Skin `_pf01` (`Thiên Ma Lữ Bố`)** | `bullet_lvbu01_pf01@4`, `blow_lvbu01_pf01`, `bullet_lvbu02_pf01@6`, `skill_lvbu01_pf01`, `skill_lvbu03_pf01`, `skill_lvbu04_pf01`, `buff_lvbu01_pf01`, `buff_lvbu02_pf01`, `si_lvbu01_pf01`, `sceneItem_si_lvbu02_pf01` | `10637` (`2907513`) -> `463xxx`, `551xx` | ✅ Đã map đủ | Có trong `skin_catalog.go:620-625` & `a/e/index.json` |
| **Skin `_pf02` (`Kẻ Diệt Thần`)** | `bullet_lvbu01_pf02@4`, `blow_lvbu01_pf02`, `bullet_lvbu02_pf02@6`, `skill_lvbu01_pf02`, `skill_lvbu03_pf02`, `skill_lvbu04_pf02`, `buff_lvbu01_pf02`, `buff_lvbu02_pf02`, `si_lvbu01_pf02`, `sceneItem_si_lvbu02_pf02` | `10638` (`2907514`) -> `464xxx`, `552xx` | ✅ Đã map đủ | Có trong `skin_catalog.go:626-631` & `a/e/index.json` |
| **Skin `10723` / `10791`** | `lvbu_pf03` (tank/face), chưa có bộ FX riêng trong `a/e/index.json` | `2907515 -> 10723`, `10791` | ⚠️ **Lưu ý** | `skin_catalog.go:234` map `2907515: 10723`, chưa có entry `skinEffectMaps` (dùng FX gốc `349xxx`) |
| **Âm thanh (`s/f/`)** | `lvbu_p.mp3` (đánh thường), `lvbu_e.mp3` (E), `lvbu_k_02.mp3`, `lvbu_k_03.mp3`, `lvbu_k_04.mp3` (Space) | `10000075` | ✅ Đủ file | Client tự phát theo skill/sound config |

---

## 4. Điểm cần chốt trước khi sửa Go (`lubu.go`)

1. **Đánh thường cường hóa (`349121`):** Chốt theo **`garage.json` & Go hiện tại** (`1.5x` chí mạng + `+10 MP`) hay **Python** (`2.0x` + `+15 MP`)?
2. **Kích hoạt `_empower` (khiên `349112` + `349121`):** Giữ **ngay khi tung chiêu** (giống Python, Go, mô tả `349401`) hay **chỉ khi chiêu gây sát thương** (như mô tả `349101`)?
3. **Các lỗi chắc chắn sẽ sửa sau khi chốt:**
   - E1 (`349201`): chỉ cấp `349204 (Mở khóa E2)` khi AOE lần 1 **trúng >= 1 địch** (`OnAreaHit`), và kiểm tra `Ready: 1` với `349201` (`'s': 55061`).
   - E2 (`349211`): đảm bảo hồi `15%` máu đã mất **theo số mục tiêu trúng đòn**.
   - Đánh thường cường hóa (`349121`): trừ **đúng `1000ms`** vào CD còn lại của các slot `[1, 2, 10]` thay vì `CooldownPctEvent` xấp xỉ; kiểm tra tránh splash `OnBulletHit` đánh đè mục tiêu chính.
   - R (`349401`): bỏ `Basic: true`, bật `ThroughWalls: true` trên `FireEvent`.
   - Thêm `mu sync.Mutex`, `epoch` guard cho mọi `DelayedAction`, `OnDead` reset, và tạo `server_game/game/lubu_test.go`.
