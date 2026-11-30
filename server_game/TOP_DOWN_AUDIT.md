# 🔍 Top-Down System Audit: Go Server vs Python Reference

**Ngày rà:** 2026-11-30 13:10 → **Cập nhật:** 2026-11-30 22:28 | **Build:** ✅ PASS | **Test:** ✅ PASS

---

## Tổng quan

| Hệ thống | Go Files | Python Files | Trạng thái |
|---|---|---|---|
| Auth & Session | 3 | 3 | ✅ Đầy đủ |
| Store & Economy | 6 | 5 | ✅ Đầy đủ |
| Battle Engine | 6 + buff/skill data | 6 | ✅ Đầy đủ |
| Game Modes | 4 | 8 | ✅ Đầy đủ |
| Room & Matchmaker | 4 | 3 | ✅ Đầy đủ |
| Guild & Social | 3 | 3 | ✅ Deep audit: 8 fixes (costs, validation, officer checks) |
| PvE & Quest | 7 | 20+ | ✅ XML-derived NPC data + per-map stages/mechanics + PveBattleState |
| Protocol (WS) | 1 (156KB) | 1 (99KB) | ✅ Deep audit: 6 handler fixes (71,509,605,614,661,671) |
| Tank Config & Bot AI | 9 | 25+ | ✅ Deep audit: 5 fixes (retreat bug, aim velocity, timing) |
| Crystal & Talent | 2 | 2 | ✅ Đầy đủ |
| Mail | 1 | 2 | ✅ Đầy đủ |
| Map Objects | 2 | 3 | ✅ Đầy đủ |

---

## ✅ 3 Gap đã xử lý (Session 2026-11-30 PM)

### 1. Guild & Social ✅
- **Case 71**: Guild gift claim variant
- **Case 661**: SetAnnouncement broadcast variant
- **Case 665**: DisbandTeam — officer giải thể team rỗng
- **DisbandTeam()** method thêm vào `guild_system.go`

### 2. Protocol (WS) ✅ — 11 message IDs mới

| Msg ID | Chức năng |
|---|---|
| 71 | Guild gift claim variant |
| 72 | Legacy protocol echo |
| 215 | Pre-battle tank selection |
| 350 | Boss UI tip |
| 509 | Exit battle (solo/sandbox) |
| 510 | Battle emoji broadcast |
| 514 | Battle chat broadcast |
| 560 | Crystal/talent passthrough |
| 614 | Finish tank selection |
| 661 | Guild announcement variant |
| 665 | Guild disband team |

> [!NOTE]
> Báo cáo ban đầu ghi 21 IDs thiếu, nhưng 10 IDs đã có từ trước (320-322, 605, 663, 668-671, 778). Thực tế chỉ thiếu 11 IDs → đã implement hết.

### 3. PvE & Quest ✅ — Chapter-aware configs

**File mới:** `game/pve_chapters.go`

| Chapter | Waves | Base HP | Boss HP | Boss Archetype |
|---|---|---|---|---|
| Ch.1 | 3 | 800 | 3,500 | Default |
| Ch.2 | 4 | 1,200 | 5,000 | Heavy |
| Ch.3 | 5 | 1,600 | 7,000 | Skirmisher |
| Ch.4 | 5 | 2,200 | 9,500 | Air |
| Ch.5 | 5 | 2,800 | 12,000 | Hunter |
| Ch.6 | 5 | 3,500 | 15,000 | Heavy |
| Ch.7 | 6 | 4,200 | 20,000 | Hunter |
| Ch.8 | 6 | 5,000 | 25,000 | Siege |
| Ch.9 | 6 | 6,000 | 35,000 | Siege |

- Hard mode: 1.5x HP, 1.2x attack (from Python `pve_balance_config.json`)
- 22 per-map boss archetype overrides matching Python `pve_boss_tactics.py`
- Boss phase thresholds: phase 2 ≤70% HP, phase 3 ≤35% HP (uniform across all)

---

## ⚠️ Remaining gaps (không chặn gameplay)

| Category | Items | Priority |
|---|---|---|
| PvE data-driven | Per-map waves, quality scaling, NPC stats | ✅ Fixed |
| PvE special mechanics | Hostage/door/bridge/gun/escort/bomb stubs | ✅ Fixed |
| Guild snapshot responses | 1508 buddy + 1045 donation limits added | ✅ Fixed |
| Guild invite persistence | DB table + 24h cooldown + merit penalty | ✅ Fixed |
| MSG 215 pre-battle | 1727+1711 response, tank validation | ✅ Fixed |
| MSG 350 world boss | WorldBossState + room creation + 1705 | ✅ Fixed |
| MSG 510/514 battle actions | BattleArena dispatch vs broadcast relay | 🟢 |
| Skin effects, rank titles | Cosmetic features | 🟢 |
| Niche maps (cow, death city) | Special map modes | 🟢 |
| 88/90 tank behaviors | Individual tank AI | 🔵 Deferred |

---

## ✅ Session 2026-11-30 PM — 9 systems implemented

### Phase 1: 7 Go files (13:00–14:00)
1. **`game/pve_boss_ai.go`** ✅ — 5 archetypes, Eye/Maze boss, 31 overrides, phase transitions
2. **`game/pve_npc_ai.go`** ✅ — NPC template classification, perception→attack pipeline
3. **`game/pve_scoring.go`** ✅ — 5-category grading (0-7), SSS eligibility, HP ratchet ledger
4. **`game/ranked_system.go`** ✅ — 17 rank sections, +150/-15 rating, 14-day seasons
5. **`game/pk_rules.go`** ✅ — Kill/assist/multi-kill tracking, MVP, S1708 settlement packet

### Phase 2: 2 Go files + integration (14:00–21:17)
6. **`game/bot_teamwork.go`** ✅ — Team-level strategic coordinator
   - Role classification: Support/Frontline/Artillery/Skirmisher/Fighter by tank_id
   - Mode-specific planners: PK, Flag, Base, Escort, Survival
   - Focus-fire target selection (team-wide coordination)
   - Plan cadence: 600ms, order lifetime: 1800ms
   - Formation: forward offset by role, lateral spacing 70-96px

7. **`game/bot_elite.go`** ✅ — Elite bot decision layer
   - Multi-factor target scoring (distance, HP, shield, focus, peel, stickiness, guard)
   - Pressure-based retreat with 700ms commitment
   - Combat positioning: 5-candidate ring around target
   - Bounded aim prediction with intentional error
   - Projectile evasion: risk-scored 8-directional sidestep

8. **`game/bot_ai.go`** ✅ — Integration updated
   - Team orders pre-computed per camp before bot loop
   - Elite decisions override simple nearest-enemy targeting
   - Elite evasion replaces basic perpendicular dodge
   - Retreat/shouldFire flags control skill/fire behavior

---

## ✅ Kết luận

**Tất cả gaps chính đã xử lý:**
1. ~~Guild thiếu handler~~ → ✅ 3 handlers + DisbandTeam
2. ~~PvE generic~~ → ✅ 9 chapter configs, hard mode, 22 boss overrides
3. ~~21 msg IDs thiếu~~ → ✅ 11 IDs implement (10 đã có sẵn)
4. ~~PvE boss AI~~ → ✅ 5 archetypes + Eye/Maze boss
5. ~~PvE NPC AI~~ → ✅ Template classification + perception pipeline
6. ~~PvE scoring~~ → ✅ 5-category grading system
7. ~~Ranked system~~ → ✅ 17 rank sections + seasons
8. ~~PK rules~~ → ✅ Kill tracking + settlement packets
9. ~~Bot elite/teamwork AI~~ → ✅ Team orders + elite decisions
10. ~~Pre-battle selection~~ → ✅ Tank pick framework (prebattle_selection.go)
11. ~~Cosmetic shop~~ → ✅ Buy/equip avatars & backgrounds (cosmetic_shop.go)
12. ~~Borrowed E system~~ → ✅ Kakashi framework + config tables (borrowed_e.go)

**Build & Test: ALL PASS** ✅

---

## ✅ Session 2026-11-30 PM (Phase 3) — 3 systems (21:17–21:31)

### Pre-battle Tank Selection ✅
**File:** `game/prebattle_selection.go`
- `PreBattleState` struct: tracks original tank, remaining time, confirmation
- `BeginPreBattle()` — initialises selection window, records original tank
- `SelectTank()` — validates and applies tank pick from inventory
- `RestorePrimary()` — reverts to original tank on timeout
- `UseTank()` — applies tank to character (sets JOIN_BATTLE flag)
- Handlers 215 + 614 already existed in ws_handler.go

### Cosmetic Shop ✅
**File:** `game/cosmetic_shop.go`
- Constants: `CosmeticPrice=100 silver`, `CosmeticGoodsBase=70_000_000`
- Capacity: container 4 (avatar) → 100 items, container 7 (background) → 80 items
- `Store.CosmeticBuy()` — validates price/silver/capacity/duplicates, deducts silver, adds item, persists to DB
- `Store.CosmeticEquip()` — equips avatar (AvatarID) or background (DecorateID), persists to DB
- Auto slot allocation, full DB persistence

### Borrowed E System (Kakashi) ✅
**File:** `game/borrowed_e.go`
- `BorrowedESession` struct: per-cast runtime state with memory fields
- `BorrowedEDonorConfig`: disabled passives, cooldown refund rate, custom overrides
- Config tables from Python `borrowed_e_rules.py`:
  - `BorrowedEMemoryFields`: 3 donors with persistent state (Naruto, tank 60, Kurumi)
  - `BorrowedECooldownRefund`: 11 tanks with refund scaling (1.0–2.0×)
  - `BorrowedEDisabledPassives`: 23 donors with suppressed passives
  - `BorrowedECustomOverrides`: 7 donors with custom cast/hit/deal
- Framework: `NewBorrowedESession()`, `GetDonorConfig()`, `IsKakashi()`, `GetCooldownRefund()`
- Note: Individual tank executors deferred per user request

---

## ✅ Session 2026-11-30 PM (Phase 4) — Deep Audit Fixes (21:45–22:00)

### Bot AI Deep Audit ✅ (5 fixes)
- **Retreat offset BUG** — `ux*144/d*d` → `ux*144` (unit vector already normalized)
- **Aim velocity** — Added `VelX,VelY` to `EnemyContact`, velocity-based lead with 400 speed cap
- **Target lock** — `EliteTargetLockMS` 700→650 (match Python)
- **Self-exclusion** — `eliteTargetScore` now excludes `botID` from ally counts
- **Firing range** — Replaced hardcoded 500 with `max(600, desiredRange*1.5)` from tank config

### Guild System Deep Audit ✅ (8 fixes)
- **UpgradeGuild** — `GuildUpgradeCost` table (42K→8.76M), officer check, max level 9, coin deduction
- **ResearchGuildSkill** — Tier-based `GuildSkillResearchCost()` replacing `500*(curLv+1)`
- **LearnCharSkillWithMerit** — `GuildSkillMeritCost()` + guild research cap
- **UnlockCharSkillSlot** — Valid slots {1,5,6,7,8}, costs {0,750,3000,6750,12000}
- **CreateTeam** — Officer check, team limit `2+level`, 1000 coin deduction
- **CreateGuild** — Initial `Coin=1000`, founder `Merit=2000`
- **Channel/Announcement** — `Channel` field + `SetAnnouncement()` for msg 661
- **LearnCharSkill** — Added missing `saveCharSkillsLocked()` call

### Protocol Handler Deep Audit ✅ (6 fixes)
- **MSG 71** — Reject with tip (Python DEFERRED)
- **MSG 509** — Exit type 2 + msg 1017 (NotifyBackToMain)
- **MSG 605** — Bot fake 100% loaded rates (delay=10)
- **MSG 614** — msg 1728 lock frame {charID, tankID, 0} instead of 1614 echo
- **MSG 661** — Wired to `SetAnnouncement` (Channel) vs 662 `SetNotice`
- **MSG 671** — Reject with tip (Python DEFERRED)

---

## ✅ Session 2026-11-30 PM (Phase 5) — Remaining 🟡 Items (22:05–22:28)

### PvE Data-Driven + Special Mechanics ✅
- **Per-map wave counts** — `PveMapWaveCount` table (30+ maps)
- **NPC quality scaling** — `PveMapQuality` multipliers, `GetNPCStats()` function
- **Per-map target seconds** — `PveMapTargetSeconds` for scoring
- **`game/pve_mechanics.go`** — Mechanic handler: hostage rescue, doors, bridge, gun claim, escort, bombs

### Guild Snapshot + Invite Persistence ✅
- **1508** buddy list + **1045** donation limits added to `sendFullGuildState`
- **Transfer cooldown** — 24h via `TransferredAt` field + merit halving
- **Guild invites** — `guild_invites` DB table, `CreateInvite()`/`ConsumeInvite()`

### MSG 215 Pre-battle ✅
- Tank ownership + container validation
- `ChangeBattleTankByID` + response 1727 + 1711
- Room member brief update on change

### MSG 350 World Boss ✅
- `game/world_boss.go` — `WorldBossState` with thread-safe API
- Creates boss room (type=7, map=40002) + `EncodeNotifyStartGame`

---

## ✅ Phase 6 — PvE XML Data-Driven & Per-Map Architecture

1. **`game/pve_npc_data.go`** ✅ — 3-table XML-derived NPC stat pipeline (`GetNPCStatsXML`, `GetBossStatsForMap`, `GetBossTemplateForMap`, `GetWinConditionForMap`, `GetGoalKillsForMap`)
   - Role × Quality level tables (`npcLevelTable` 5 roles × breakpoints 1..100 with interpolation)
   - Arms coefficients (`npcArmsTable`, `fHpCoef <= 0` invulnerable handling)
   - Balance multipliers (`PveHPMultiplier=2.0`, `PveEnemyHPMultiplier=1.5`, `PveEnemyDmgMultiplier=1.2`)
   - 38 boss template mappings + per-map win conditions
2. **`game/pve_map_config.go`** ✅ — Per-map stage sequences (`PveStageConfig`), door switches (`PveSwitchConfig`), Ch7-9 crossing zones (`PveCrossingConfig`), escorts (`PveEscortConfig`), bomb puzzles (`PveBombConfig`), hazards (`PveHazardConfig`)
3. **`game/pve_battle_state.go`** ✅ — Full `PveBattleState` runtime state (stage advancement, zone triggers, escort prerequisite tracking, bomb puzzles, hazard cooldowns, scoring integration, win condition checks)
4. **`game/battle_modes.go`** ✅ — Wired `PveBattleState`, per-map stages, `GetNPCStatsXML`, and `GetBossStatsForMap` into `InitModeAndMapFeatures` and `tickModesLocked`
