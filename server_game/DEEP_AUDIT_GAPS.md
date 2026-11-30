# 🔬 Deep Audit: Go vs Python — Chi tiết gaps & fixes

**Ngày:** 2026-11-30 22:28 | **Status:** ✅ Tất cả 6 items 🟡 đã fix

---

## 📊 Tổng quan

| Hệ thống | Auditor | Gaps tìm thấy | Đã fix |
|---|---|---|---|
| Bot AI (Teamwork + Elite) | ✅ Xong | 2 bugs + 15 gaps | ✅ 5 fixes chính |
| PvE & Quest | ✅ Xong | Kiến trúc khác | ✅ Fixed (XML data-driven + PveBattleState) |
| Guild & Social | ✅ Xong | 20+ gaps | ✅ 8 fixes chính |
| Protocol (WS) | ✅ Xong | 5 major + 5 moderate | ✅ 6 fixes |

---

## ✅ Bot AI — Đã fix

### BUGS đã fix
1. **✅ `bot_elite.go` retreat offset** — `ux*144/d*d` → `ux*144` (unit vector × 144px)
2. **✅ `bot_elite.go` aim velocity** — Added `VelX, VelY` to `EnemyContact`, velocity-based lead prediction with 400 speed cap
3. **✅ `EliteTargetLockMS`** — 700 → 650 (match Python)
4. **✅ Self-exclusion** — `eliteTargetScore` now excludes `botID` from ally counts
5. **✅ Firing range** — Replaced hardcoded 500 with `math.Max(600, desiredRange*1.5)` from tank config

### Còn lại (deferred — cải thiện bot thông minh hơn)
- Cow plan (maps 20, 36)
- Cart intercept prediction
- Flag finish holder, backcap response
- Base damage alarm, recovery/repair system
- Crowding check, friend spacing, evasion variants
- Regroup distance check
- Full EnemyContact fields: shield, guarded, control_ms, projectile_guard

---

## ✅ Guild & Social — Đã fix

### Critical fixes đã áp dụng
1. **✅ UpgradeGuild** — Added `GuildUpgradeCost` table (42K→8.76M), officer check, max level 9, coin deduction
2. **✅ ResearchGuildSkill** — Replaced `500*(curLv+1)` with tier-based `GuildSkillResearchCost()` (1300/3800/9700 base × scaling), max level 9
3. **✅ LearnCharSkillWithMerit** — Replaced `100*(curLv+1)` with `GuildSkillMeritCost()`, added guild research cap (char level ≤ guild level)
4. **✅ UnlockCharSkillSlot** — Valid slots {1,5,6,7,8}, costs {0,750,3000,6750,12000}, merit deduction, already-unlocked check
5. **✅ CreateTeam** — Officer check, team count limit (`2 + g.Level`), 1000 coin deduction
6. **✅ CreateGuild** — Initial `Coin=1000`, founder `Merit=2000, AllMerit=2000`
7. **✅ Channel/Announcement** — Added `Channel` field, `SetAnnouncement()` for msg 661 vs `SetNotice()` for 662
8. **✅ LearnCharSkill persistence** — Added `saveCharSkillsLocked()` call

### Còn lại (lower priority)
- Name validation (12 byte UTF-8 limit, control chars)
- Guild invite persistence (DB table `guild_invites`)
- Daily join limit tracking
- Transfer cooldown (24h) + merit penalty (halve)
- Kick permission hierarchy + kick penalty cost
- Team capacity (10 members per team)
- Donation system (silver/cash variants, S1045 counters)
- Full guild snapshot responses (1508, 1800, 1831, 1832, 1351, 1350, 1045)
- Bot guild AI (`bot_guild_ai.py`)

---

## ✅ Protocol (WS) — Đã fix

### Fixes đã áp dụng
1. **✅ MSG 71** — Changed to reject with "Tính năng này chưa được mở." (matches Python DEFERRED)
2. **✅ MSG 509** — Exit type 1→2 (EXIT_PLAYER), added msg 1017 (NotifyBackToMain)
3. **✅ MSG 605** — Added fake 100% loaded rates for bots (delay=10, loaded=100)
4. **✅ MSG 614** — Changed from 1614 echo to msg 1728 lock frame {charID, tankID, 0}
5. **✅ MSG 661** — Wired to `SetAnnouncement` (Channel field) vs 662's `SetNotice`
6. **✅ MSG 671** — Changed to reject with "Tính năng này chưa được mở." (matches Python DEFERRED)

### Còn lại (lower priority)
- MSG 215: Response msg ID (1215 vs 1727+1711), validation, state update
- MSG 350: World boss enter vs cosmetic tip
- MSG 510/514: BattleArena.handle() vs broadcast relay
- MSG 320/321/322: Full guild snapshot responses
- MSG 669: 1830 payload format (senderName vs senderCharUUID)

---

## ✅ PvE — Đã fix (XML Data-Driven + Per-Map Mechanics)

### ✅ Những gì Go làm ĐÚNG
- Boss archetype bindings (31 entries) — perfect match
- Boss preferred ranges, timing constants — exact match
- Scoring grade tables — perfect match
- Phase thresholds in UpdatePhase() — 70%/35% match

### ✅ Kiến trúc XML & Per-Map đã implement (Phase 6)
- **Wave/Stage per-map**: `game/pve_map_config.go` (`PveStageConfig` per map + `PveCrossingConfig` cho Ch7-9 zone-based)
- **NPC stats**: `game/pve_npc_data.go` (`GetNPCStatsXML()` — 3-table Role×Quality × ArmsCoef × Balance multipliers)
- **Boss stats**: `GetBossStatsForMap()` + `PveMapBossTemplate` (38 boss mappings + invulnerable hostage sentinel `fHpCoef <= 0`)
- **Special mechanics**: `game/pve_battle_state.go` (`PveBattleState` — stage/zone triggers, escort prereqs, bomb puzzles, hazard cooldowns, win conditions, scoring)
- **Battle integration**: `game/battle_modes.go` wired `PveBattleState`, `GetNPCStatsXML`, `GetBossStatsForMap`
- **Còn lại (AI pathfinding)**: A* grid pathfinding & full patrol graph (AI hiện dùng 16-candidate / perception→plan pipeline)

---

## 📋 Build & Test Status

```
go build ./...  → ✅ PASS (exit 0)
go test ./...   → ✅ PASS (exit 0)
  bangbang-server/game    ok  2.940s
  bangbang-server/handler ok  2.234s
```

---

## ✅ Phase 5 — 6 Items 🟡 Đã Fix (22:28)

### Guild Snapshot Responses ✅
- **1508**: Guild buddy list (all members as BuddyBrief) added to `sendFullGuildState`
- **1045**: Donation limit counters (joinedToday, silverDonation, cashDonation) added
- Transfer cooldown: 24h check (`TransferredAt` field) + merit halving on transfer
- Guild invite persistence: `guild_invites` DB table + `CreateInvite()`/`ConsumeInvite()`
- `GuildMember.TransferredAt` and `JoinedDay` tracking fields added

### MSG 215 — Pre-battle Tank Selection ✅
- Tank ownership validation (reject unowned tanks)
- Container type validation (reject non-zero)
- `ChangeBattleTankByID` for switching active battle tank
- Response: 1727 (`EncodeNotifyTankSelected`) + 1711 (`EncodeNotifyRoomCharChange`)
- Room member brief update on tank change

### MSG 350 — World Boss Enter ✅
- `game/world_boss.go`: `WorldBossState` with thread-safe `IsActive()`, `MapID()`, `BossHP()`
- Empty payload validation (Python requires empty body)
- In-battle/in-room rejection check
- Creates World Boss PK room (type=7, map=40002) with `EncodeNotifyStartGame`
- Fallback tip when boss inactive: "Boss đang nghỉ..."

### PvE Data-Driven ✅
- **Per-map wave counts**: `PveMapWaveCount` table (30+ maps with specific wave counts)
- **NPC quality scaling**: `PveMapQuality` multipliers per map
- **`GetNPCStats()`**: HP/ATK = base × wave × quality × hard_mult
- **Per-map target seconds**: `PveMapTargetSeconds` for scoring
- **`game/pve_mechanics.go`**: Special mechanic handler stubs
  - Hostage rescue (Ch1), Door switches (Ch2), Bridge trigger (Ch1)
  - Gun claim (Ch3), Escort progress (Ch5+), Bomb puzzle (Ch6+)
  - `OnZoneTrigger()`, `OnEscortTick()`, `OnBombInteract()`, `IsComplete()`
