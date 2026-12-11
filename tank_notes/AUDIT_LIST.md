# Danh Sách Audit Toàn Bộ Tank (`go-python-parity-audit`)

File theo dõi tiến độ audit từng tank theo chuẩn skill [go-python-parity-audit](../.agents/skills/go-python-parity-audit/SKILL.md).

## Quy ước trạng thái
- `[ ]` Chưa audit
- `[x]` Đã audit & sửa chuẩn + test `game` + `handler` PASS (kèm Parity Score)
- `[~]` **Tạm gác** (lệch `~50%` trở lên hoặc mâu thuẫn lớn cần xử lý riêng)
- `[!]` Chỉ có data XML/Go, chưa có Python Actions (`10000068`, `10000116`, `10000122`, `10000123`, `10000124`)

## Cách dùng nhanh với `/goal`
```text
/goal Mở tank_notes/AUDIT_LIST.md, lấy 5 tank [ ] tiếp theo và chạy /audit lần lượt từng con theo đúng skill go-python-parity-audit. Xong con nào cập nhật [x] (hoặc [~] Tạm gác nếu lệch >= 50%) + Parity Score vào AUDIT_LIST.md ngay con đó.
```

---

## Example command
```
/goal Thực hiện /audit lần lượt từng tank sau theo đúng quy trình 5 bước của skill go-python-parity-audit:
1. ironman
2. groot
3. panda
4. teddy
5. peashooter

Yêu cầu cho mỗi tank:
- Bắt buộc xong hẳn tank này (note vào tank_notes/, test -count=1 pass) rồi mới sang tank tiếp theo.
- Nếu tank nào lệch >= 50% thì đánh dấu "Tạm gác (lệch ~XX%)" vào tank_notes/README.md và chuyển ngay sang tank kế tiếp.
- Cuối cùng báo cáo bảng tổng kết Parity Score của cả 5 tank.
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
- [x] `10000055` | **Kakashi** | `kakashi.go` | `KakashiActions` | Parity: 100% (Sửa Thế Thân `ctx.Killed`, Lôi Độn `School: "true"` + `SlotSwap`, Kamui `NoDamage: true`, `330122` `Stacks: 0`, `kakashi_dispatch_test.go`)
- [ ] `10000056` | **Quan Vũ** | `quanvu.go` | `QuanVuActions` | Parity: —
- [ ] `10000057` | **Dracula** | `dracula.go` | `DraculaActions` | Parity: —
- [ ] `10000058` | **Medusa** | `medusa.go` | `MedusaActions` | Parity: —
- [ ] `10000059` | **Phượng Hoàng Lửa** | `phoenix.go` | `PhoenixActions` | Parity: —
- [ ] `10000060` | **Minion** | `minion.go` | `MinionActions` | Parity: —
- [x] `10000061` | **Thiên Thần** | `angel.go` | `AngelActions` | Parity: 100% (`OnSpawnResult` `336401`, Holy E nảy 4 lần `-20%`, Holy Space `NoDamage: true`, Fallen E `Ready: 0`, R `SkillEvent` + `OnTakeDamage` cleanup, `angel_dispatch_test.go`)
- [ ] `10000062` | **Optimus Prime** | `optimus.go` | `OptimusActions` | Parity: —
- [ ] `10000063` | **Thạch Sanh** | `thachsanh.go` | `ThachSanhActions` | Parity: —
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
- [ ] `10000077` | **Zoro** | `zoro.go` | `ZoroActions` | Parity: —
- [x] `10000078` | **Mikasa** | `mikasa.go` | `MikasaActions` | Parity: 100% (`InverseArmor` `352101`, E/Space `HasCount`+`OnTick`, `IgnoreActors` móc, Space `StructureDmgMult: 0.75`, R CD 7s sau khiên vỡ/hết + cast khi choáng + `mikasa_dispatch_test.go`)
- [ ] `10000079` | **Thủy Tinh** | `thuytinh.go` | `ThuyTinhActions` | Parity: —
- [ ] `10000080` | **Doraemon** | `doraemon.go` | `DoraemonActions` | Parity: —
- [ ] `10000081` | **Kiếm Thần** | `swordgod.go` | `SwordGodActions` | Parity: —
- [ ] `10000082` | **Na Tra** | `nezha.go` | `NezhaActions` | Parity: —
- [ ] `10000083` | **Doctor Strange** | `strange.go` | `StrangeActions` | Parity: —
- [ ] `10000084` | **Gia Cát Lượng** | `zhuge.go` | `ZhugeActions` | Parity: —
- [ ] `10000085` | **Athena** | `athena.go` | `AthenaActions` | Parity: —
- [ ] `10000086` | **Cửu Vĩ Hồ** | `fox.go` | `FoxActions` | Parity: —
- [ ] `10000087` | **Dương Tiễn** | `erlang.go` | `ErlangActions` | Parity: —
- [ ] `10000088` | **Gilgamesh** | `gilgamesh.go` | `GilgameshActions` | Parity: —
- [ ] `10000089` | **Star Lord** | `starlord.go` | `StarLordActions` | Parity: —
- [ ] `10000090` | **Natsu** | `natsu.go` | `NatsuActions` | Parity: —
- [ ] `10000091` | **Tào Tháo** | `caocao.go` | `CaoCaoActions` | Parity: —
- [ ] `10000092` | **Hades** | `hades.go` | `HadesActions` | Parity: —
- [ ] `10000093` | **Sasuke** | `sasuke.go` | `SasukeActions` | Parity: —
- [x] `10000094` | **Lạc Long Quân** | `laclongquan.go` | `LacLongQuanActions` | Parity: 100% (`OnSpawnResult` khiên, `387311` splash tâm địch `1.5x` + `ExcludeTargetID`, E2/Space CD bảo toàn, R `NearestEnemy` + `StructureDmgMult: 0.5`, `OnTakeDamage` dọn form/E2, `laclongquan_dispatch_test.go`)
- [ ] `10000095` | **Kurumi** | `kurumi.go` | `KurumiActions` | Parity: —
- [ ] `10000096` | **Kirito** | `kirito.go` | `KiritoActions` | Parity: —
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
