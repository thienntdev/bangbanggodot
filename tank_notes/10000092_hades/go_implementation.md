# Hades (10000092) — Go Parity Implementation & Gate A–D Report

- **Go Files:**
  - Tank behavior: `server_game/game/hades.go` (`HadesBehavior`)
  - Engine dùng chung đã vá:
    - `server_game/game/actor_behavior.go` (`AreaHitEvent.MarkRequireCaster`)
    - `server_game/game/battle_aoe.go` (`MarkRequireCaster`, `367303` untargetable skip, `NPCLifesteal`, `CountNPCHitsInCallback`)
    - `server_game/game/battle_tick.go` (`367303` bullet skip, `367100` NPC `BulletHitEvent`)
    - `server_game/game/buff_system.go` (`367303` `schoolImmuneAll` / `isCCImmuneLocked` / `applyBuffLocked` enemy buff reject / `canMoveLocked` / `canCastSlotLocked`, `367402` không double-dip `AttrLifesteal`, `367603` `AttrAttackSpeed` chỉ cho `367401`, `367407` giảm 50% thời gian CC gây hại)
    - `server_game/game/bot_tank_kits.go` (`case 10000092`: né swap R khi đang `367303`, chặn Space lên `c.targetIsObj`)
- **Dual-Layer Tests (Gate C):**
  - Unit & BattleState: `server_game/game/hades_test.go` (5 tests)
  - Full Handler Dispatch: `server_game/handler/hades_dispatch_test.go` (2 tests, `-count=3`)

---

## 1. Bảng Trace 1-đối-1 Gate A (Python / XML / `garage.json` → Go)

| Trục / Cơ chế | Python (`hades_actions.py`, `bot_ai12.py`) & XML / `garage.json` | Đích danh Go (`file:line`) | Kết quả |
| :--- | :--- | :--- | :--- |
| Chỉ số Lv1 & Skins | `HP=3200, EgAtk=229, Speed=175, Skills=[367201,367301,367101,367401]`, Skin `10683` | `tank_stats.go:90`, `skin_catalog.go:869-873` | Đúng |
| `attr_bonus` (`367402`, `367603`) | `crystal_combat.py` không đọc `367402` (chỉ cộng explicit `0.3`/`1.8`); `hades_actions.py:36` trừ `+1.5` AS nếu `!self.melee` | `buff_system.go:739-744, 786-791` | Đúng |
| Guards & Move Lock | `slot in (0,1) and start==dest -> []`; `blocked`: `ready \|\| vanish`; `_speed=0`; `IsMoveLocked` | `hades.go:175-180, 267-292, 417`; `buff_system.go:500, 535`; `ws_handler.go:3495` | Đúng |
| Slot 0 Ranged (`367100`) | `school='energy'`, `speed=round(480*1000/700)=686`, `LifeMS=700`, `fixed 480`, `on_bullet_hit` (`!alive` skip R CD, tank gắn `367102`, NPC cũng `-15%` R CD) | `hades.go:240-257, 305-327`; `battle_tick.go:2696, 2865` | Đúng |
| Slot 0 Melee (`367110/130/120/140`) | `cone 168px 180°`, `area=True`, `1.0x energy`, `0.5x` công trình (`Effect 367111/115/116/126`), `lifesteal=0.3/1.8` cả NPC, `MarkRequireCaster` `367203..206` `1.5x` không tiêu hao, `367120`, luân phiên `367113/367124` + `OnTick` sync | `hades.go:214-238, 329-413`; `battle_aoe.go:291, 854-874` | Đúng |
| Giảm dmg Ranged (`367102`) | `battle_runtime.py:1263`: mục tiêu mang `367102` giảm `30%` dmg đánh vào đúng `caster` | `buff_system.go:840-861` (`AttackerDamageReductionsLocked`) | Đúng |
| Chiêu E1 (`367201`) & E2 (`367601`) | `e_banks` độc lập theo dạng (có CDR), `0.5x` công trình (`nBuildingAmend=50`); E1 cone `480px 45° 1.32x` + `367202` (`5000ms` theo XML/long desc) + `367203..206`; E2 circle `192px 1.67x`, chỉ kích `367602+367603` khi `hpLoss > 0` (cả NPC) | `hades.go:416-494`; `battle_aoe.go:591-597, 854-859`; `handler_battle.go:646` | Đúng |
| Chiêu Space (`367301 -> 367303 -> 367312`) | Check target sống + visible (`!Untargetable`) + `<=480px`, `ready 10ms` -> `367301/306/307` (`1s/5s/1.5s`), `+10ms` vanish `367303` (`CCImmune+DamageImmune+RejectEnemyBuff`) + `367302 (Kind 4)`, `+1010ms` kiểm target sống -> `ClearTankLanding` -> `MoveType=5` -> `2.23x` blast `264px` -> `367312 (4s, chạy qua hồi sinh)`; tick `250ms`: `367310` khi sống & `<=264px` (`spawnGen`), `escaped` target -> `367321`, địch khác -> `367308/309/313` + `MoveType=1` `round(MoveSpeed*1.5)` + `ClipTankMotion`; chết khi đang cast -> dọn `ready/vanish` | `hades.go:496-785` (`validateHadesSpaceTarget`, `resolveLiveTargetPos`, `buildDomainTick`, `OnTakeDamage`); `buff_system.go:63, 217, 366` | Đúng |
| Chiêu R (`367401 ↔ 367501`) & Respawn | Đổi buff form + `367405/406/407 (3s)`, `367407` giảm 50% thời gian CC gây hại, `SlotSwaps` giữ CD slot 0 + bank CD slot 1 + CDR slot 10; `OnSpawnResult` reset về dạng xa giữ `eBankEndMS[0]` | `hades.go:189-212, 623-664`; `buff_system.go:379-385` | Đúng |
| Bot AI (`bot_ai12.py`) | Ranged `480`, Melee `168`, low-HP `<0.28` rút R khi không vanish `367303`, Space chỉ vào tướng `!c.targetIsObj` | `bot_tank_profiles.go:189-192, 258-262`; `bot_tank_kits.go:335-338, 1182-1206` | Đúng |

---

## 2. Xác minh Build, Test (Gate C) & Review (Gate D)

- **Build & Full Suite:**
  - `go build ./...` — **PASS**
  - `go test -v -count=1 ./game -run "TestHades"` — **5/5 PASS**:
    - `TestHadesRegistrationAndRangedMeleeForms`
    - `TestHadesLifestealAndAttackSpeedAndCasterMarkBattleState`
    - `TestHadesSpaceTargetLockVanishDomainAndDeathCleanup`
    - `TestHadesBotLowHPSwitchToRanged`
    - `TestHadesDebuff367102DR367406CCResist367407AndRespawn`
  - `go test -v -count=3 ./handler -run "TestHadesDispatch"` — **2/2 PASS (x3)**:
    - `TestHadesDispatchIndependentEBanksHPLossAndNPCReduce`
    - `TestHadesDispatchSpaceLiveArrivePushAndEscapeStun`
  - `go test -count=1 ./...` (`game`, `handler`, `protocol`) — **PASS 100%**
- **Gate D Independent Review:**
  - Vòng 1 (`5783bd50`): phát hiện 4 lỗ hổng (`IsMoveLocked` thiếu mutex, `readyEpoch` ngắt nhầm Domain khi hồi sinh nhanh, `367407` chưa giảm 50% CC ở engine, thiếu test `367102`/`367406`/`367407`/respawn/Melee E NPC + `targetIsObj` bot guard). Đã sửa triệt để toàn bộ.
  - Vòng 2 Fresh Re-Review (`e889ec78`): đối chiếu độc lập toàn bộ Python, XML, `garage.json`, Go và chạy test trực tiếp -> **`VERDICT: PASS`**.
- **Parity Score cuối cùng:** **100%**
