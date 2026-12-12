# Danh Sách Audit Toàn Bộ Tank (`go-python-parity-audit`)

File theo dõi tiến độ audit từng tank theo chuẩn skill [go-python-parity-audit](../.agents/skills/go-python-parity-audit/SKILL.md).

## Quy ước trạng thái
- `[ ]` Chưa audit
- `[x]` Đã audit & sửa chuẩn + test `game` + `handler` PASS (kèm Parity Score)
- `[~]` **Tạm gác** (lệch `~50%` trở lên hoặc mâu thuẫn lớn cần xử lý riêng)
- `[!]` Chỉ có data XML/Go, chưa có Python Actions (`10000068`, `10000116`, `10000122`, `10000123`, `10000124`)

## Cách dùng nhanh với `/goal` (lô nhỏ 2–3 tank để giữ ngữ cảnh sạch)
```text
/goal Mở tank_notes/AUDIT_LIST.md, lấy 3 tank [ ] tiếp theo và chạy /audit lần lượt từng con theo đúng skill go-python-parity-audit (đủ Gate A–D: trace 1-đối-1 Python/XML/garage.json -> Go + sửa cả tầng engine dùng chung nếu lệch + test số HP thật & vị trí/thời gian thực + Reviewer research độc lập). Lệch >= 50% thì đánh dấu [~] Tạm gác (lệch ~XX%); dưới 50% thì sửa chuẩn 100%, chạy go build ./... & go test -count=1 ./... PASS rồi mới cập nhật [x] + Parity Score vào AUDIT_LIST.md và sang con tiếp theo.
```

---

## Example commands (Gate A–D)

### 1. Audit chuẩn 1 tank / phiên (khuyên dùng nhất)
```text
/audit <tên_tank>
Làm chặt theo go-python-parity-audit (bắt buộc qua đủ Gate A–D):
1. Đối chiếu đủ 4 mảnh: *_actions.py (cả class cha/mixin) + XML (Skill/Effect/BuffTemplate) + garage.json (cả mô tả ngắn lẫn dài) + Go (từ handler_battle/room/battle_tick tới file tank).
2. In bảng trace 1-đối-1 từng nhánh Python & thông số XML -> đích danh file:line bên Go; chỗ nào gộp nhịp hay chưa bám vị trí sống đều phải đánh dấu Lệch/Xấp xỉ và sửa triệt để (kể cả tầng engine dùng chung).
3. Viết đủ unit + dispatch test theo Gate C: test damage qua BattleState/CalculateDamage thật (soi số HP mất), test vị trí sống GetMemberPosAt giữa đường lướt, và test tick đầu / hủy CC giữa chừng.
4. Chạy `go build ./...` + `go test -count=1 ./...` PASS rồi mới gọi subagent `research` review ngược (Gate D) trước khi ghi Parity: 100% vào `tank_notes/`.
```

### 2. Audit theo lô nhỏ với `/goal` (2–3 tank / lô)
```text
/goal Thực hiện /audit lần lượt từng tank sau theo đúng quy trình 5 bước và Gate A–D của skill go-python-parity-audit:
1. <tank_1>
2. <tank_2>
3. <tank_3>

Yêu cầu cứng cho mỗi tank:
- Đối chiếu đủ Python + XML (`EffectTemplate`/`SkillTemplate`) + `garage.json` (mô tả ngắn & dài); nếu khác nhau thì làm theo XML/mô tả chiêu, sửa cả tầng engine (`room.go`, `handler_battle.go`, `battle_tick.go`, `battle_aoe.go`, `buff_system.go`) nếu có sai lệch.
- Nếu lệch >= 50%: đánh dấu `[~] Tạm gác (lệch ~XX%)` vào `tank_notes/README.md` + `AUDIT_LIST.md` và chuyển ngay sang tank kế tiếp.
- Nếu < 50%: viết đủ test số HP thật + test vị trí/thời gian thực (Gate C), chạy `go build ./...` + `go test -count=1 ./...` PASS, dùng subagent `research` review ngược (Gate D) rồi mới cập nhật `[x]` + `go_implementation.md` + `AUDIT_LIST.md`.
- Xong hẳn từng tank mới sang tank tiếp theo; cuối cùng báo bảng tổng kết Parity Score.
```

### 3. Chia 2 pha cho tank phức tạp (cấm vừa đọc vừa sửa vội)
```text
/plan Chỉ chạy phần ĐỐI CHIẾU cho <tên_tank> theo Gate A–B của `go-python-parity-audit`. CẤM sửa code và CẤM chấm 100%. Xuất bảng trace 1-đối-1 Python/XML/garage.json <-> Go (kèm handler_battle/room/battle_tick) và liệt kê mọi điểm Lệch/Xấp xỉ.
```

## Danh Sách 91 Tank Có Behavior (Python ↔ Go)

- [x] `10000001` | **Iron Man** | `ironman.go` | `IronManActions` | Parity: 100% (`ctx.ShieldBroken` chuẩn `BattleState` + R splash `144px`)
- [x] `10000002` | **Groot** | `groot.go` | `GrootActions` | Parity: 100% (`ctx.HP` truyền từ `BattleState` + Space `360px` movement mark)
- [x] `10000003` | **Panda** | `panda.go` | `PandaActions` | Parity: 100% (CC interrupt Space/R + phản đòn Space pre-shield `damage > 0`)
- [x] `10000008` | **Spider Man** | `spiderman.go` | `SpiderActions` | Parity: 100% (`rCount: 3`, `303131` `1.05x`, E `+25 MP` 1 lần, Space `0.30x` + `+10 MP/s` + `-1000ms` CDR theo `garage.json`, `spiderman_dispatch_test.go`)
- [x] `10000019` | **Gundam** | `gundam.go` | `GundamActions` | Parity: Đã Audit + Test
- [ ] `10000029` | **Chopper** | `chopper.go` | `ChopperActions` | Parity: —
- [ ] `10000030` | **Dark Knight** | `darkknight.go` | `DarkKnightActions` | Parity: —
- [ ] `10000031` | **Captain** | `captain.go` | `CaptainActions` | Parity: —
- [x] `10000032` | **Teddy Bear** | `teddy.go` | `TeddyActions` | Parity: 100% (Aim, `IgnoreActors`+`ThroughWalls`, `StripEnemyDefenses`, `iUseInStun` E + `teddy_dispatch_test.go`)
- [x] `10000033` | **Pea Shooter** | `peashooter.go` | `PeaActions` | Parity: 100% (Aim, `Stacks: 0` BloodSeed, Gatling `0.25`/`ThroughWalls`/`StructureDmgMult: 0.25`/`0 MP`, E `2.37x` + xóa `ObjectID`, R carrier bom bám mục tiêu)
- [ ] `10000034` | **Hulk** | `hulk.go` | `HulkActions` | Parity: —
- [ ] `10000035` | **Pegasus** | `pegasus.go` | `PegasusActions` | Parity: —
- [ ] `10000036` | **Ngộ Không** | `wukong.go` | `WukongActions` | Parity: —
- [ ] `10000037` | **Hồ Lô** | `hulu.go` | `HuluActions` | Parity: —
- [ ] `10000038` | **Ghost Rider** | `ghost.go` | `GhostActions` | Parity: —
- [ ] `10000039` | **Thor** | `thor.go` | `ThorActions` | Parity: —
- [ ] `10000040` | **Người Sói** | `wolf.go` | `WolfActions` | Parity: —
- [ ] `10000041` | **Legolas** | `legolas.go` | `LegolasActions` | Parity: —
- [~] `10000042` | **Songoku** | `songoku.go` | `SongokuActions` | Parity: Tạm gác (lệch ~85% — `garage.json` rework E/Space/R khác hoàn toàn Python/Go)
- [ ] `10000043` | **Thánh Gióng** | `giong.go` | `GiongActions` | Parity: —
- [ ] `10000044` | **Naruto** | `naruto.go` | `NarutoActions` | Parity: —
- [ ] `10000045` | **Bọt Biển** | `sponge.go` | `SpongeActions` | Parity: —
- [ ] `10000046` | **Luffy** | `luffy.go` | `LuffyActions` | Parity: —
- [ ] `10000047` | **Pikachu** | `pikachu.go` | `PikachuActions` | Parity: —
- [ ] `10000048` | **Sát thủ** | `assassin.go` | `AssassinActions` | Parity: —
- [ ] `10000049` | **Transformer** | `transformer.go` | `TransformerActions` | Parity: —
- [ ] `10000050` | **Thợ Săn Thời Gian** | `timehunter.go` | `TimeHunterActions` | Parity: —
- [ ] `10000051` | **Sơn Tinh** | `sontinh.go` | `SonTinhActions` | Parity: —
- [ ] `10000052` | **Bí Ngô Vương** | `pumpkin.go` | `PumpkinActions` | Parity: —
- [x] `10000053` | **Superman** | `superman.go` | `SupermanActions` | Parity: 100% (`OnSpawnResult` `328131`, Aura động `328101..328125`, Space `NearestEnemy` `240px` + `DestroyOnExpire`, `superman_dispatch_test.go`)
- [ ] `10000054` | **Ông già Noel** | `noel.go` | `NoelActions` | Parity: —
- [x] `10000055` | **Kakashi** | `kakashi.go` | `KakashiActions` | Parity: 100% (Lôi Độn `50ms Ready: 1->0` + vanish lock, Space `50ms+250ms` `330301` + dọn `kamuiTargets` + `EnergyAttack` thật, R `DashImpact` + đẩy hướng tâm `72px` + `50353`, E cấm copy `Untargetable` + E 2 nhịp + `hitCount * 10 MP`, `kakashi_dispatch_test.go`)
- [ ] `10000056` | **Quan Vũ** | `quanvu.go` | `QuanVuActions` | Parity: —
- [ ] `10000057` | **Dracula** | `dracula.go` | `DraculaActions` | Parity: —
- [ ] `10000058` | **Medusa** | `medusa.go` | `MedusaActions` | Parity: —
- [ ] `10000059` | **Phượng Hoàng Lửa** | `phoenix.go` | `PhoenixActions` | Parity: —
- [ ] `10000060` | **Minion** | `minion.go` | `MinionActions` | Parity: —
- [x] `10000061` | **Thiên Thần** | `angel.go` | `AngelActions` | Parity: 100% (`OnSpawnResult` `336401`, Holy E nảy 4 lần `-20%`, Holy Space `NoDamage: true`, Fallen E `Ready: 0`, R `SkillEvent` + `OnTakeDamage` cleanup, `angel_dispatch_test.go`)
- [ ] `10000062` | **Optimus Prime** | `optimus.go` | `OptimusActions` | Parity: —
- [x] `10000063` | **Thạch Sanh** | `thachsanh.go` | `ThachSanhActions` | Parity: 100% (`OnSpawnResult` `338411..413`, `338421` `Stacks:0` stack 1..5, `338311` `ThroughWalls`+`PierceDecay:0.75`+`StructureDmgMult:0.25`+sorted Frac, E `VolleyBudget` live PhysAtk player/NPC + `338202` slow, Space `25%` heal/`338302` chặn map ammo/`OnKill` extend+`338405` NPC lifesteal+`338406`/reset R, R `CanCastSlotUseInStun`+`338103` `500ms` immune+selective `Cleanse`+`IsMoveLocked`+`RunEx` live pos, `thachsanh_dispatch_test.go`, Gate D PASS)
- [x] `10000064` | **Ichigo** | `ichigo.go` | `IchigoActions` | Parity: 100% (`eCount: 3`, `OnSpawnResult`, Kiếm Áp `1.5x` tip + `339122`, stack `339112..339114`, BkSp `0.75x` ForceCrit, R `ThroughWalls`, `ichigo_dispatch_test.go`)
- [ ] `10000065` | **Tiên Cá** | `mermaid.go` | `MermaidActions` | Parity: —
- [ ] `10000066` | **Edwina Knight** | `edwina.go` | `EdwinaActions` | Parity: —
- [x] `10000067` | **Triệu Vân** | `zhaoyun.go` | `ZhaoYunActions` | Parity: 100%
- [ ] `10000069` | **Bò Cạp Độc** | `scorpion.go` | `ScorpionActions` | Parity: —
- [x] `10000070` | **Deadpool** | `deadpool.go` | `DeadpoolActions` | Parity: 100% (E2 `600px` live pos + `PreserveCooldown`, Space va chạm thứ cấp `2.32x` + `NearestEnemy`, `OnTakeDamage` cleanup, `deadpool_dispatch_test.go`)
- [ ] `10000071` | **Joker** | `joker.go` | `JokerActions` | Parity: —
- [ ] `10000072` | **Apocalypse** | `apocalypse.go` | `ApocalypseActions` | Parity: —
- [ ] `10000073` | **Baymax** | `baymax.go` | `BaymaxActions` | Parity: —
- [ ] `10000074` | **Điêu Thuyền** | `diaochan.go` | `DiaoChanActions` | Parity: —
- [x] `10000075` | **Lữ Bố** | `lubu.go` | `LuBuActions` | Parity: 100% (`StructureDmgMult` công trình theo text, `OnSpawnResult` `349101`, `OnTakeDamage` dọn E2/Space, `MoveType: 5` `SetMemberPos`, `lubu_dispatch_test.go`)
- [ ] `10000076` | **Kaneki - Ghoul** | `kaneki.go` | `KanekiActions` | Parity: —
- [x] `10000077` | **Zoro** | `zoro.go` | `ZoroActions` | Parity: 100% (Gate A–D PASS: `PreMissingPct=0.05` pre-hit & respect `true` immune, `PreHitBuffs` trên `DamageImmune` + `z.marks` E không trùng `1558`, `351113` `-25%` theo `CasterID`, E `MoveType:5` + `IsMoveLocked` + `RunEx` live `DashWalls`/`Controlled` + `dist==0` skip, Slot 0 `FireIntervalMS` `351205` `+50% AS` + `ExactCooldown`, Space `fixed=480` + `StructureDmgMult=0.5` + `10s*CDR` giữ charge khi respawn + `1.5s` exact, R `S1590`/`C510` wire + `GetMemberPosAt` + `RawFixed` snapshot + `BlockEndsBullet` + DoT/`!IsAlive` guard, `-count=10` & Reviewer `c3a9f1b5` PASS)
- [x] `10000078` | **Mikasa** | `mikasa.go` | `MikasaActions` | Parity: 100% (`InverseArmor` `352101` cả player lẫn NPC/công trình, E `Dest=latch` + `GetGamePace` + `expireHookLocked` + `OnTick` CC interrupt trước bám tường + `runDashStep` 20ms quét dame/slow dọc đường bay + `GetMemberPosAt` nội suy vị trí sống khi đang lướt + `474601`/`475601` CC immune, Space `DamageMult: 1.0` + `ForceCrit: flying` = `2.0x` chuẩn + `NPCLifesteal` + `StructureDmgMult: 0.75`, R lùi ngược hướng con trỏ `336px` theo `garage.json`/`nEffectValD=4` + root 150ms + Cleanse `Aspect=1` CC + CC interrupt `1583` + giữ `352502` + dọn khiên 4s + skin `10648` `474*`, `mikasa_dispatch_test.go`)
- [ ] `10000079` | **Thủy Tinh** | `thuytinh.go` | `ThuyTinhActions` | Parity: —
- [ ] `10000080` | **Doraemon** | `doraemon.go` | `DoraemonActions` | Parity: —
- [ ] `10000081` | **Kiếm Thần** | `swordgod.go` | `SwordGodActions` | Parity: —
- [ ] `10000082` | **Na Tra** | `nezha.go` | `NezhaActions` | Parity: —
- [x] `10000083` | **Doctor Strange** | `strange.go` | `StrangeActions` | Parity: 100% (Gate A–D PASS: `EncodeAddOwnedNpc` `1556` đủ `HP/MaxHP/OwnerID` lúc spawn & `DynamicMapSpawnNPCs` rejoin, `357103` chặn `31/35/66` & `+25%` CC + `PreviewBuffDuration` đồng bộ `357405`/`Delayed`, shield `357111` `RawOverride=0.25*EgAtk` + `shieldUntilMS>0` chống jitter race, `357402` exile `SchoolImmune`/`CCImmune`/bullet&AOE skip/`MoveType 5` & `CCImmune` gắn đủ `357403+357404` + R `BulletHits` trên `DamageImmune`/PvP NPC, E1 `ShouldSpawn`/`orphanShadowIDs` + `Armor/EgArmor` + xung pos live + E2 `PreserveCooldown&&KeepServerCooldown` giữ Guild `5113` CD & swap trả `357201` khi chết, Space `RunEvenDead` + `SelfExiled` + re-entry `1.67x`/`357322`/`357312` `2.0x`, `bot_ai16` `tryStrangeShadowReturn` bypass CD E1 không kẹp `600px` + `safe_endpoint`, `-count=3` & Reviewer `9cbccf6e` PASS)
- [ ] `10000084` | **Gia Cát Lượng** | `zhuge.go` | `ZhugeActions` | Parity: —
- [ ] `10000085` | **Athena** | `athena.go` | `AthenaActions` | Parity: —
- [ ] `10000086` | **Cửu Vĩ Hồ** | `fox.go` | `FoxActions` | Parity: —
- [ ] `10000087` | **Dương Tiễn** | `erlang.go` | `ErlangActions` | Parity: —
- [ ] `10000088` | **Gilgamesh** | `gilgamesh.go` | `GilgameshActions` | Parity: —
- [ ] `10000089` | **Star Lord** | `starlord.go` | `StarLordActions` | Parity: —
- [ ] `10000090` | **Natsu** | `natsu.go` | `NatsuActions` | Parity: —
- [ ] `10000091` | **Tào Tháo** | `caocao.go` | `CaoCaoActions` | Parity: —
- [x] `10000092` | **Hades** | `hades.go` | `HadesActions` | Parity: 100% (Gate A–D PASS: `367100` `686px/s`/`700ms`/fixed `480`/`energy` + NPC `-15%` R CD + `367102` `-30%` caster-only, `367402` không double-dip + `0.5x` công trình, Melee AA `1.0x` + `MarkRequireCaster` `367203..206` không tiêu hao + `367603` AS chỉ trong `367401` + `OnTick` sync `367113/367124/367602`, `e_banks` CDR độc lập + `367601` `OnAreaHitHPLoss`/`CountNPCHitsInCallback`, Space `480px` target-lock + `sync.Mutex` `IsMoveLocked` + `367303` CC/Buff/DmgImmune/BotLock + `ClearTankLanding` live + `367312` `spawnGen` 4s qua hồi sinh + `367321` stun/`367308` đẩy `ClipTankMotion`, `367407` giảm 50% CC, `-count=3` & Reviewer `e889ec78` PASS)
- [x] `10000093` | **Sasuke** | `sasuke.go` | `SasukeActions` | Parity: 100% (Gate A–D PASS: Slot `0` `FireIntervalMS` `950ms` + `ExactCooldown` + `SlotOnCD`, `IsMoveLocked` + `s.dead`, E `runDashStep` `20ms` live `RunEx` & CC `MoveType:5` tại vị trí sống + `ExactCenter=false`, Space 2 `arrow.launched` tách `readyEpoch` + `BypassMPCost`/`PreserveCooldown`, R1/R2 slot `3/10` + `VolleyBudget` ward `368414` + `RunEx` live target/Untargetable, Amaterasu `IsTargetAlive` + 2 chiều `Player↔NPC` `ctx.NPCs` + `OnBulletHit` `EnergyAttack` & `Type 3/4` `368310`, `-count=3` & Reviewer `9f834f5e` PASS)
- [x] `10000094` | **Lạc Long Quân** | `laclongquan.go` | `LacLongQuanActions` | Parity: 100% (Gate A–D PASS: `ShieldBucket` độc lập `387101`/`387405` & guard `ctx.Killed`, `387100`/`387311` `560/960` `SkipDirectDamage` `HitRadius=48` + `387313` AP-only & visual `387351..387354`, E `20ms` sweep `_push` + `SlotOnCD` + CC interrupt, Space `ServerOnly`/`Single-CDR`/`GetEffectiveCDRPct` Base Mode + `ObjectKind=4` wave 1/2, R `192px` player-first + Bot AI `387301`/`tryMobilityEx` E2, `-count=3` & Reviewer `87f284bb` PASS)
- [ ] `10000095` | **Kurumi** | `kurumi.go` | `KurumiActions` | Parity: —
- [x] `10000096` | **Kirito** | `kirito.go` | `KiritoActions` | Parity: 100% (Gate A–D PASS: `OnSpawnResult` `371101`/`371102` + `KiritoRescueNextAt` bền qua respawn, `tryKiritoPreLethalRescueLocked` bảo toàn khiên/HP & không lifesteal/Death Mode + `371111->371114` `30s` + reset E/R, Slot `0` `583`/`800` `ExactCooldown` `PreserveCooldown` + `371132` 10 tầng kể cả NPC, E `20ms` `ClipTankMotion(DashWalls)` + carry `RunEvenDead` `1.45x` + self-heal `1.0x` + chặn kéo target chết, Space `SplitByHitCount` + `ExtraTrueMissingPct` xuyên `332205` + `C514` `UpdateChannelAim` + khóa di chuyển Bot/User & bullet pass-through, R `<=360px` + `50ms` CC `SkillStop` + `RunEx` `DashWalls`, `-count=3` & Reviewer `dbe318a9` PASS)
- [ ] `10000097` | **Magneto** | `magneto.go` | `MagnetoActions` | Parity: —
- [ ] `10000098` | **Tư Mã Ý** | `simayi.go` | `SimayiActions` | Parity: —
- [ ] `10000099` | **Hoa Mộc Lan** | `mulan.go` | `MulanActions` | Parity: —
- [ ] `10000100` | **Black Panther** | `panther.go` | `PantherActions` | Parity: —
- [ ] `10000101` | **Sniper** | `sniper.go` | `SniperActions` | Parity: —
- [ ] `10000102` | **Saitama** | `saitama.go` | `SaitamaActions` | Parity: —
- [ ] `10000103` | **Ngưu Ma Vương** | `ox.go` | `OxActions` | Parity: —
- [ ] `10000104` | **Falcon** | `falcon.go` | `FalconActions` | Parity: —
- [ ] `10000105` | **Hỏa Thần** | `firegod.go` | `FireGodActions` | Parity: —
- [ ] `10000106` | **Elsa** | `elsa.go` | `ElsaActions` | Parity: —
- [ ] `10000107` | **Hikari** | `hikari.go` | `HikariActions` | Parity: —
- [ ] `10000108` | **Shadowblade** | `shadowblade.go` | `ShadowbladeActions` | Parity: —
- [ ] `10000109` | **Thạch Thần** | `stonegod.go` | `StoneGodActions` | Parity: —
- [ ] `10000110` | **Aquaman** | `aquaman.go` | `AquamanActions` | Parity: —
- [ ] `10000111` | **Tsubasa** | `tsubasa.go` | `TsubasaActions` | Parity: —
- [ ] `10000112` | **Chu Du** | `chudu.go` | `ChuDuActions` | Parity: —
- [ ] `10000113` | **Nữ Thần Thời Gian** | `timegoddess.go` | `TimeGoddessActions` | Parity: —
- [ ] `10000114` | **Night Wing** | `nightwing.go` | `NightWingActions` | Parity: —
- [ ] `10000115` | **Daredevil** | `daredevil.go` | `DaredevilActions` | Parity: —

---

## Tank chỉ có Data XML/Go (Chưa có Python Actions)
- [!] `10000068` | *(chưa rõ tên)* | `DefaultBehavior`
- [!] `10000116` | *(chưa rõ tên)* | `DefaultBehavior`
- [!] `10000122` | *(chưa rõ tên)* | `DefaultBehavior`
- [!] `10000123` | *(chưa rõ tên)* | `DefaultBehavior`
- [!] `10000124` | *(chưa rõ tên)* | `DefaultBehavior`
