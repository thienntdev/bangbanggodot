# Phượng Hoàng Lửa (`10000059`) — Triển khai Go & Đối chiếu Parity (Gate A–D)

## 1. Thông số cấu hình & Nguồn đối chiếu (`garage.json` + XML + Python + Go)
- **Tank**: `10000059` (Phượng Hoàng Lửa — `PhoenixActions`)
- **Chỉ số Lv1 (`TankUpTemplate` / `tank_stats.go:57`)**: `HP=2450, Armor=161, Attack=107, Pierce=18, EnergyDef=173, EnergyAtk=259, EnergyPen=26, FireRateMS=1000, MoveSpeed=175, MP=100, Range=480`.
- **Skins (`garage.json` / `skin_catalog.go:417-426`)**: `424 (Phượng Hoàng II)`, `425 (Phượng Hoàng III)`, `1264 (Phượng Hoàng Băng Lửa -> 627*)`, `1265 (Hỏa Thần -> 628*)`, `10912 (Phượng Hoàng Tứ Linh)`.
- **Skill Slots (`tank_skills.go:40`)**: `{334021, 334031, 334011, 334041}` (Đánh thường `334010`).

### Full Text Mô tả Chiêu (`server/public/godot/a/l/garage.json`)
- **Bị động (`334011` — Liệt Diễm Thiêu Đốt)**:
  > Kỹ năng của Phượng Hoàng khi trúng sẽ kèm hiệu ứng Liệt Diễm Thiêu Đốt trong 2 giây: mục tiêu bị giảm 25% tốc độ đánh và mỗi giây chịu Sát Thương Năng Lượng bằng 3% máu tối đa của chính nó.
- **Chiêu E (`334021` — Phượng Vũ Cửu Thiên, CD 6000ms)**:
  > Bay nhanh về hướng chỉ định, gây #EN_138%_ER# Sát Thương Năng Lượng lên kẻ địch va phải và phun lửa dọc đường, lửa tồn tại 3 giây. Kẻ địch đi qua lửa chịu #EN_91%_ER# Sát Thương Năng Lượng; nếu va trúng kẻ địch và gây được sát thương thì kỹ năng có thể dùng lại trong 3 giây. Trong lúc bay không bị vật thể bay tác động và sát thương phải chịu giảm 50%.
- **Chiêu Space (`334031` — Niết Bàn Trùng Sinh, CD 25000ms)**:
  > Phượng Hoàng tiêu hao 50% máu tối đa của bản thân (giảm tối đa còn 1 điểm) để vào trạng thái Niết Bàn trong 2,5 giây, đồng thời nhận khiên máu hấp thụ sát thương bằng 50% máu tối đa. Nếu khiên không bị phá trong 2,5 giây, Phượng Hoàng hoàn thành Niết Bàn: hồi đầy máu, xóa hồi chiêu 【E - Phượng Vũ Cửu Thiên】 và 【R - Liệt Diễm Xung Kích】 và làm choáng kẻ địch xung quanh 2 giây. Khi vào Niết Bàn, Phượng Hoàng tỏa nhiệt cao, cứ mỗi 0,5 giây gây #EN_88%_ER# Sát Thương Năng Lượng lên mọi kẻ địch trong phạm vi và giảm 60% tốc độ di chuyển của chúng; mục tiêu chịu ảnh hưởng của nhiệt cao gây lên Phượng Hoàng ít hơn 50% sát thương. Khi Niết Bàn, giáp Vật Lý và giáp Năng Lượng của Phượng Hoàng tăng 250%.
- **Chiêu R (`334041` — Liệt Diễm Xung Kích, CD 8000ms)**:
  > Bị động: Kỹ năng của Phượng Hoàng khi trúng sẽ kèm hiệu ứng Liệt Diễm Thiêu Đốt trong 2 giây: mục tiêu bị giảm 30% tốc độ đánh và mỗi giây chịu Sát Thương Năng Lượng bằng 3% máu tối đa của chính nó.
  > Chủ động: Tung ngọn lửa mãnh liệt, gây #EN_214%_ER# Sát Thương Năng Lượng lên kẻ địch trong phạm vi, kèm giảm 35% tốc độ di chuyển và câm lặng trong 1,5 giây.

### Ghi chú Quy tắc Ưu tiên (`garage.json` vs Python `phoenix_actions.py` & XML)
- **Tốc độ đánh bị động (`-25%` ở `334011` ngắn vs `-30%` ở `334041` dài & XML)**:
  - Mô tả chi tiết mục Bị động của `334041` + `XML BuffTemplate 334112` (`fEffectValA = -0.3`) + Python đều là **-30% tốc độ đánh**, chi tiết hơn `334011` ngắn (`-25%`) nên giữ `-30%` (`-0.3`) theo XML + `334041`.
- **Chiêu E miễn đạn & giảm 50% sát thương (`334212` vs `schoolImmuneAll`)**:
  - Mô tả chiêu & `battle_runtime.py:751, 1143` đều chỉ miễn nhiễm **vật thể bay** (`projBlockAll 334212`) và giảm `50%` sát thương còn lại qua `334252` (`AttrDmgTaken = -0.5`). Bản Go cũ từng gán `334212` vào `schoolImmuneAll` và gán thêm `DamageReducePct: 0.50` gây miễn nhiễm toàn bộ AOE và giảm kép -> đã gỡ `334212` khỏi `schoolImmuneAll` và bỏ `DamageReducePct` dư.

## 2. Bảng Trace 1-đối-1 (Python / XML / `garage.json` -> Go)

| Nhánh / Cơ chế | Python (`phoenix_actions.py`) + XML + `garage.json` | File:Line Go (`server_game/`) | Trạng thái |
| :--- | :--- | :--- | :--- |
| Spawn & Passive `334101` | Gắn `334101`, đồng bộ slot 1 = `334021` (`PreserveCooldown`); xóa `eSecondUntilMS` khi chết/hồi sinh | `game/phoenix.go` (`OnSpawn`, `OnSpawnResult`, `OnTick`) | Match 100% |
| Đánh thường `334010` | `iRange=408, iLifeTime=700 -> Speed=583`, 1.0x Energy, `Aimed(...,408,fixed=true)`, arm slot 0 CD, **không** kích hoạt thiêu đốt `334111` | `game/phoenix.go` (`OnUseSkill` case 0, `OnBasicAttack`) | Match 100% |
| Bị động thiêu đốt `334111/334112` | Kỹ năng (`E, vệt lửa, Space, R`) gắn `334111` (2s) + `334112` (-30% AS, 2s); `334111/627111/628111` giảm `-30%` hồi máu (`WoundReductionsLocked` giống `battle_runtime.py:1073`); `one burn clock`: làm mới `ExpiresAt = now+2000` giữ nguyên `NextTickAt`, mỗi `1000ms` đốt `3% MaxHP` mục tiêu (Sát Thương Năng Lượng qua `tankConfig()` theo cấp/xuyên/giáp/miễn nhiễm Energy/`absorbSkillDamageToHeal`/khiên + emit `TakeDamageEvent` kèm `HPLoss`) | `game/buff_system.go` (`WoundReductionsLocked`, `isPhoenixBurnBuff`, `applyBuffLocked`, `tickBuffs`, `applyPeriodicBuffTickLocked`, `applyResolvedDoTDamageLocked`) | Match 100% |
| Chiêu E `334021 -> 334023` & 5 vệt lửa | Bay `432px` (`ClearTankLeapLanding`, `Speed 600`, `MoveType 3`, paced `ScaleDashDuration(720)`), `IsMoveLocked` khóa đi & cấm chiêu khác trừ Space (`slot 2`); `334212` (`projBlockAll` only) + `334252` (-50% dmg, không double); quét `DelayedAction` `40ms` theo `GetMemberPosAt` (`rect` + endpoint `circle 60px`, `ExactCenter, HitSet, CountNPCHitsInCallback`) `1.38x` Energy + `334111/112` -> mở khóa E2 `334023` + `334232` 3s (`KeepServerCooldown`, bot recast via `botHasBuff(334232)`); rải **5 vệt lửa `334241`** (`Skill 334022`, mỗi `144ms` nominal, tồn tại `3000ms`, `DestroyOnExpire`); mỗi vệt đốt cả tank & NPC `1s/2s/3s` (`72px`, `0.91x`, `Periodic`) dùng chung `trailHitUntil` (`OnAreaHitTargets` + `OnAreaHitMonsters`) không trùng quá 1 lần/1s; CC cứng & trói chân `Root 36` (`OnControl`) / Space / chết kết thúc bay (`MoveType 5`) | `game/phoenix.go` (`OnUseSkill` case 1, `nextDashStepActionLocked`, `nextTrailBurnActionLocked`, `endDashLocked`, `OnControl`, `phDashInterruptBuff`), `game/buff_system.go:67,74`, `game/bot_tank_kits.go:1171`, `game/bot_elite.go:58` | Match 100% |
| Chiêu Space `334031` Niết Bàn | Dùng được khi choáng (`iUseInStun=1` via `CanCastSlotUseInStun`); ngắt E đang bay; trừ `50% MaxHP` (`min 1 HP` via `SetSelfHP`), khiên tên `334304` (`50% MaxHP`, `2600ms`), `334303` (`+250%` giáp, `2.5s`), `334305` (tự khóa `2.5s`), trứng `334306` (`2.5s`, `DestroyOnExpire`); ngoại lực CC không phá Trứng; `5` đợt `500ms` (`288px, 0.88x` + `334312 -60% MS` + `334313 -50% dmg` + thiêu đốt); đợt 5 còn khiên `334304` (`HasNamedShield`) -> hồi `5.0x MaxHP` (`Effect 334331` / `self.max_hp*5`, thắng mọi giảm hồi máu rồi clamp 100% MaxHP), xóa `334304` & `ShieldBuckets`, reset CD `E` (`334021`) & `R` (`334041`), xung `NoDamage: true` choáng `2s` (`334332`); chỉ vỡ đúng khiên `334304` (`HasBrokenShield`) hoặc chết -> hủy Trứng sớm & gắn `334321` (không hồi máu/reset/choáng) | `game/phoenix.go` (`OnUseSkill` case 2, `nextEggWaveActionLocked`, `OnTakeDamage`, `cancelEggLocked`), `handler/handler_battle.go:111,1025`, `game/bot_tank_profiles.go:356`, `game/buff_system.go:476`, `game/battle_tick.go:1386`, `game/actor_behavior.go:355` | Match 100% |
| Chiêu R `334041` | CD `8000ms`, nổ tròn `192px` (`ExactCenter`), `2.14x` Energy (`StructureDmgMult: 0.60` theo XML `nBuildingAmend=60`), gắn `334411` (`Silence ValB=30` 1.5s) + `334412` (`-35% MS` 1.5s) + thiêu đốt `334111/334112` | `game/phoenix.go` (`OnUseSkill` case 10) | Match 100% |

## 3. Các file đã sửa / thêm mới
- `server_game/game/phoenix.go` — Viết lại hoàn chỉnh `PhoenixBehavior` (`OnUseSkill`, `5.0x` Niết Bàn heal, `HasBrokenShield(334304)` only, `CountNPCHitsInCallback` + NPC trail `OnAreaHitMonsters`, `BuffEffectRoot 36` dash interrupt, `OnTakeDamage` signature chuẩn).
- `server_game/game/buff_system.go` — Gỡ `334212` khỏi `schoolImmuneAll`, thêm `-30%` Wound cho `334111/627111/628111`, DoT năng lượng `tankConfig()` theo cấp + `absorbSkillDamageToHeal` + `HPLoss`, và xóa `ShieldBuckets` khi `BuffEvent.Remove=true`.
- `server_game/game/battle_tick.go` — Thêm `HasNamedShield` & `GetMemberShield`.
- `server_game/game/actor_behavior.go` — Thêm `HasNamedShield` vào `DelayedContext`.
- `server_game/handler/handler_battle.go` — Bổ sung `10000059 slot 2` (`iUseInStun=1`), truyền `HasNamedShield` vào `DelayedContext`, và sync lại Shield cho client khi xóa buff khiên.
- `server_game/game/bot_tank_profiles.go`, `bot_tank_kits.go`, `bot_elite.go` — Cho phép Bot cast Space khi choáng (`iUseInStun=1`), bot recast E2 khi mở khóa `334232`, và sửa đạn elite `10000059 -> 334010`.
- `server_game/game/phoenix_test.go` & `server_game/handler/phoenix_dispatch_test.go` — Unit + Dispatch test Gate C đầy đủ (Wound, 5.0x heal qua -30% Wound, Root 36 interrupt, NPC trail, shield break).

## 4. Kết quả kiểm chứng (Gate C–D)
- **Unit & Dispatch (`go test -v -count=1 -run TestPhoenix ./game ./handler`)**: PASS 5/5 test (`game` 3/3, `handler` 2/2).
- **Full suite (`go build ./... && go test -count=1 ./...`)**: PASS (`game 3.976s`, `handler 158.248s`, `protocol 0.962s`).
- **Gate D (`research` subagent review)**: **APPROVED** (Round 2 — `Phoenix Gate D Reviewer`).
