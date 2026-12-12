# Thạch Sanh (`10000063` / Hou Yi) — Go Implementation & Gate A–D Parity Verification

> **Trạng thái Parity:** **100%** (Đã qua Gate A–D Review + Dual-layer Unit & Dispatch Tests)
> **Mã nguồn chính:**
> - Behavior: [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go)
> - Shared Engine: [buff_system.go](file:///f:/Work/bangbang-godot/server_game/game/buff_system.go), [battle_tick.go](file:///f:/Work/bangbang-godot/server_game/game/battle_tick.go), [actor_behavior.go](file:///f:/Work/bangbang-godot/server_game/game/actor_behavior.go), [battle_drops.go](file:///f:/Work/bangbang-godot/server_game/game/battle_drops.go)
> - Handler & Bot AI: [handler_battle.go](file:///f:/Work/bangbang-godot/server_game/handler/handler_battle.go), [bot_tank_profiles.go](file:///f:/Work/bangbang-godot/server_game/game/bot_tank_profiles.go), [bot_tank_kits.go](file:///f:/Work/bangbang-godot/server_game/game/bot_tank_kits.go), [skin_catalog.go](file:///f:/Work/bangbang-godot/server_game/game/skin_catalog.go)
> - Tests (Gate C): [thachsanh_test.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh_test.go), [thachsanh_dispatch_test.go](file:///f:/Work/bangbang-godot/server_game/handler/thachsanh_dispatch_test.go)

---

## 1. Bảng Trace Gate A (1-đối-1 Python/XML/JSON → Go)

| Cơ chế / Nhánh | Python / XML / `garage.json` | Go File:Line | Trạng thái |
|---|---|---|---|
| **Stats Lv1 & SkillIDs** | `TankUpTemplate` (`2336 HP, 293 Atk, 45 Pierce, 114 Armor, 135 EgArmor, 107 EgAtk, 18 EgCtsis, 500ms, 160 spd, 552 range`); `garage.json` `[338201,338301,338401,338101]` | [tank_stats.go](file:///f:/Work/bangbang-godot/server_game/game/tank_stats.go#L61), [tank_skills.go](file:///f:/Work/bangbang-godot/server_game/game/tank_skills.go#L44), [skill_effect_data.go](file:///f:/Work/bangbang-godot/server_game/game/skill_effect_data.go#L581-L585) | MATCH |
| **OnSpawn / Respawn** | Cài bị động `338411..338413`, dọn `338106/338302..306/338405/338406/338421`, trả slot `0 -> 338100`, tăng `generation` | [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L62-L96), [handler_battle.go](file:///f:/Work/bangbang-godot/server_game/handler/handler_battle.go#L1711-L1734) | MATCH |
| **Passive `338411..338421`** | `+25%` crit, `-50%` crit dmg (`1.5x` thay vì `2.0x`), kill cộng dồn `338421` (`Stacks: 0` -> `1..5` stack x `+5%` / `5s`) | [buff_data.go](file:///f:/Work/bangbang-godot/server_game/game/buff_data.go#L1109-L1112), [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L356-L371), [battle_tick.go](file:///f:/Work/bangbang-godot/server_game/game/battle_tick.go#L2966-L2972) | MATCH |
| **Basic `338100`** | Tầm cố định `580`, tốc độ `round(580*1500/700)=1243`, `1.5x` phys (`Basic: true`), `FireIntervalMS` `ExactCooldown`, chặn tường | [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L155-L209), [handler_battle.go](file:///f:/Work/bangbang-godot/server_game/handler/handler_battle.go#L303-L329) | MATCH |
| **Space Basic `338311`** | Tầm cố định `552`, tốc độ `round(552*1500/700)=1183`, `Piercing: true`, `PierceDecay: 0.75`, `StructureDmgMult: 0.25`; **xuyên tường (`ThroughWalls: true`, yêu cầu user)**, sort va chạm player+NPC theo `Frac` tăng dần | [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L162-L204), [handler_battle.go](file:///f:/Work/bangbang-godot/server_game/handler/handler_battle.go#L303), [battle_tick.go](file:///f:/Work/bangbang-godot/server_game/game/battle_tick.go#L2442-L2497) | MATCH (User Override) |
| **E `338201` + `338202`** | 5 tia `(-15,-7.5,0,+7.5,+15)`, tốc `800`, tầm `600`, `1.5x` phys (`NoCrit`), `VolleyBudget = 2.25 * live PhysAttack` trên cả player & NPC; `338202` (-50% slow suy giảm 5%/500ms trong 2s) chỉ lên tank địch | [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L211-L242), [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L345-L354), [battle_tick.go](file:///f:/Work/bangbang-godot/server_game/game/battle_tick.go#L2965), [battle_tick.go](file:///f:/Work/bangbang-godot/server_game/game/battle_tick.go#L3559-L3575) | MATCH |
| **Space `338301` + OnKill** | Hồi `25%` MaxHP, gắn `338302..338306` (10s), swap slot `0 -> 338311` giữ CD, `338302` (`EffectType 52`) chặn map ammo `105/106`; `OnKill` khi bật Space gia hạn `+5s`, thêm `338405`/`338406` (hút máu `25%` trên cả player & NPC + `25%` crit dmg), reset R (`slot 10`) | [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L121-L134), [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L244-L263), [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L372-L385), [battle_drops.go](file:///f:/Work/bangbang-godot/server_game/game/battle_drops.go#L317-L327), [battle_tick.go](file:///f:/Work/bangbang-godot/server_game/game/battle_tick.go#L3042-L3070) | MATCH |
| **R `338101` + `338103..106`** | `CanCastSlotUseInStun` cho phép cast dưới Stun (`30`) nhưng chặn `357402`/`367303`/`35`/`66`; `Cleanse` chọn lọc CC (`30,31,35,36,66`) & slow tốc chạy giữ mark khác; `ImmuneMS: 500` (dùng `max`) + `schoolImmuneAll[338103]`; reset E (`slot 1`); `ClipTankMotion` `264px @ 720` (scale dash speed); `IsMoveLocked` khóa hành động khi lộn; `RunEx` dừng tại vị trí sống `ctx.PosX, ctx.PosY`; death (`OnTakeDamage(Killed)`) & `spawnGen`/`rollGen` hủy callback cũ | [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L55-L60), [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L98-L119), [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L265-L337), [buff_system.go](file:///f:/Work/bangbang-godot/server_game/game/buff_system.go#L63), [buff_system.go](file:///f:/Work/bangbang-godot/server_game/game/buff_system.go#L566-L657), [battle_tick.go](file:///f:/Work/bangbang-godot/server_game/game/battle_tick.go#L1015-L1024), [handler_battle.go](file:///f:/Work/bangbang-godot/server_game/handler/handler_battle.go#L94-L95) | MATCH |
| **Guard `start == dest`** | Từ chối `slot 0/1/10` khi trùng điểm đứng, cho phép self-cast Space `slot 2` | [thachsanh.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh.go#L146-L149) | MATCH |
| **Bot AI01 & Skins** | `botCanAttemptSlot` chặn `338106` và kiểm tra `canCastSlotLockedEx(allowStun=true)`, Space yêu cầu `c.dist <= BotBasicRange`; Skin `2906301->10603` (`413*`), `2906302->10631` (`457*`) | [bot_tank_profiles.go](file:///f:/Work/bangbang-godot/server_game/game/bot_tank_profiles.go#L354-L358), [bot_tank_kits.go](file:///f:/Work/bangbang-godot/server_game/game/bot_tank_kits.go#L310-L321), [bot_tank_kits.go](file:///f:/Work/bangbang-godot/server_game/game/bot_tank_kits.go#L617-L636), [skin_catalog.go](file:///f:/Work/bangbang-godot/server_game/game/skin_catalog.go#L492-L496), [skin_catalog.go](file:///f:/Work/bangbang-godot/server_game/game/skin_catalog.go#L601-L605) | MATCH |

---

## 2. Những lỗi đã phát hiện và khắc phục trong Audit (kể cả tầng engine dùng chung)

1. **`338421` (`OnKill`) truyền `Stacks: 1` khiến không cộng dồn 1 -> 5 stack**: đổi sang `Stacks: 0` trong `thachsanh.go:369` để `applyBuffLocked` tăng đúng tới 5 lớp (`+25%` -> tổng `50%` crit).
2. **E (`338201`) thiếu `VolleyBudget` trên NPC & dùng attack tĩnh**: truyền `tsPhysAttack(ctx) * 2.25` vào `VolleyBudget` (`thachsanh.go:214-218`) và xử lý `consumeVolleyBudget` trong nhánh NPC (`battle_tick.go:2965, 3559-3575`).
3. **Space Basic (`338311`) thiếu `PierceDecay: 0.75`, `StructureDmgMult: 0.25`, thứ tự suy giảm `Frac` & xuyên tường theo yêu cầu user**: bật đủ `Piercing: true, ThroughWalls: true, PierceDecay: 0.75, StructureDmgMult: 0.25`; đồng thời hợp nhất duyệt `stepPlayer` + `stepNPC` tăng dần theo `Frac` trong `battle_tick.go` khi `Piercing && (PierceDecay > 0 || BlockEndsBullet)` (lưu ý Python `thachsanh_actions.py:101` chặn tường, nhưng user chọn cho `338311` xuyên tường).
4. **Sát thương & hút máu lên NPC bỏ qua `AttrCritDamage` / live ATK (`338303`) / `AttrLifesteal` (`338405`)**: hợp nhất helper `resolveBulletAttackLocked` (`battle_tick.go:3577-3607`), áp dụng `npcCritMult` (`DefaultCritMultiplier + npcCritDmgMod`) và `AttrBonusLocked(..., AttrLifesteal)` khi `bullet.Basic` ở nhánh NPC (`battle_tick.go:3042-3070`).
5. **R (`338101`) thiếu miễn sát thương 500ms (`338103`), cleanse tràn debuff không phải CC, teleport vị trí cuối & bypass cấm chiêu `35/66/stasis`**:
   - Bổ sung `ImmuneMS: 500` + `schoolImmuneAll[338103] = true` (`buff_system.go:63`) + `SetDamageImmune` giữ max (`battle_tick.go:1015-1024`).
   - Giới hạn `BattleState.Cleanse` cho `10000063` chỉ xóa `Aspect == -1` thuộc CC/slow tốc chạy (`buff_system.go:637-644`).
   - Thêm `CanCastSlotUseInStun` / `canCastSlotLockedEx(allowStun=true)` (`buff_system.go:566-624`) dùng tại `handler_battle.go:95` & `bot_tank_profiles.go:354`.
   - Áp dụng `ClipTankMotion`, `ScaleDashSpeed(720)`, `IsMoveLocked`, `RunEx` chốt vị trí sống `ctx.PosX/PosY`, và `OnTakeDamage(Killed)` / `OnSpawnResult`.

---

## 3. Bằng chứng Gate C & Gate D Verification

### Gate C Tests ([thachsanh_test.go](file:///f:/Work/bangbang-godot/server_game/game/thachsanh_test.go) & [thachsanh_dispatch_test.go](file:///f:/Work/bangbang-godot/server_game/handler/thachsanh_dispatch_test.go))
- `TestThachSanhPassivesCritStackAndBasicsBattleState`: xác minh `OnSpawnResult`, `338411`/`338412` (`25%` crit, `1.5x` crit mult), `338421` stack `1->5` (`50%` crit), guard `start==dest`, đạn `338100` (`1243 px/s`, `ExactCooldown`, mất HP thật qua `BattleState.TickAt`).
- `TestThachSanhEBudgetNPCStructureAndSlowDecayBattleState`: xác minh `VolleyBudget 2.25x live PhysAttack` trên cả tank địch (`~645 HP`) lẫn trụ NPC (`~696 HP`), cùng `338202` làm chậm `-50% -> -40%` sau 1s.
- `TestThachSanhSpacePierceDecayStructureAndKillExtendBattleState`: xác minh `25%` heal, `338302` chặn map ammo `105/106`, `PierceDecay 0.75` xuyên hợp nhất `Player -> NPC -> Player`, `StructureDmgMult 0.25`, **`ThroughWalls` xuyên tường trúng enemy `203` phía sau**, `338412` giảm crit lên NPC về `1.5x`, `338405` hút máu từ trụ NPC, `OnKill` gia hạn Space & reset R, và `Killed` trả basic về `338100`.
- `TestThachSanhRCleanseDashLiveEndAndBotAI`: xác minh R clip tường, `ImmuneMS: 500` + `schoolImmuneAll[338103]`, `CanCastSlotUseInStun` (cho phép stun `20001`, chặn `66`), `Cleanse` giữ mark `357312`, `IsMoveLocked`, `RunEx` chốt vị trí sống, `spawnGen` hủy timer khi chết, và Bot AI (`338106` guard + stun R retreat).
- Dispatch Tests (`handler`): `TestThachSanhDispatchRUnderStunMidMotionGetMemberPosAtAndResetE` (chặn `367303`/`357322`, cast dưới stun `20001`, miễn dmg bullet khi có `338103`, nội suy `GetMemberPosAt` giữa đường, dừng ở `764,500`) & `TestThachSanhDispatchSpacePierceStructureAndOnKillExtend` (`ThroughWalls` xuyên tường `[990..1020]` trúng `203`, kill `201` trong Space -> extend + `338405/338406` + reset R).

### Kết quả lệnh kiểm chứng cuối cùng
- `go build ./...` → **PASS**
- `go vet ./...` → **PASS** (exit 0)
- `go test -v -count=1 ./game -run "TestThachSanh"` → **PASS** (`4/4`)
- `go test -v -count=3 ./handler -run "TestThachSanhDispatch"` → **PASS** (`2/2` x 3 lượt)
- `go test -count=1 ./...` → **PASS** (`game`, `handler`, `protocol` exit 0)
- **Gate D Final Independent Reviewer:** **`VERDICT: PASS`**
