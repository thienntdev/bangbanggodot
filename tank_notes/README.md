# Tank Logic & Assets Porting Notes

Thư mục lưu trữ đặc tả chi tiết logic từ Python (`BangBang_Offline`) và tài liệu triển khai + kiểm kê assets/âm thanh/skin bên Go (`server_game`) theo skill `tank-porting-notes`.

## Tổng quan Tiến độ Chuyển đổi (Python vs Go)

- **Tổng số Tank ID ghi nhận:** `96`
- **Python (`battle_runtime.py` `TankActions`):** `91` tank có class hành vi riêng.
- **Go (`tank_stats.go` / `tank_skills.go`):** `93` tank có chỉ số, `95` tank có slot kỹ năng.
- **Đã chuyển Behavior & Audit (`[x]` trong `AUDIT_LIST.md`):** **`91 / 91`** tank có Python Actions (`0` tạm gác `[~]`, `0` chưa audit `[ ]`; `5` tank XML-only `[!]` là `10000068`, `10000116`, `10000122`, `10000123`, `10000124`).
- **Đã có Note kiểm chứng trong `tank_notes/`:** **`90`** thư mục (`88` có đủ `python_logic.md` + `go_implementation.md`, `2` có `go_implementation.md`).

## Danh sách Toàn bộ Tank (Đối chiếu Python vs Go)

| Tank ID | Tên Tank | Python (`battle_runtime.py`) | Go Stats / Skills | Go Behavior (`server_game/game/`) | Note chi tiết | Trạng thái |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| `10000001` | Iron Man | `IronManActions` | ✓ / ✓ | [`ironman.go`](../server_game/game/ironman.go) | [python](./10000001_ironman/python_logic.md) · [go](./10000001_ironman/go_implementation.md) | ✅ **Đã chuyển + Note** |
| `10000002` | Groot | `GrootActions` | ✓ / ✓ | [`groot.go`](../server_game/game/groot.go) | [python](./10000002_groot/python_logic.md) · [go](./10000002_groot/go_implementation.md) | ✅ **Đã chuyển + Note** |
| `10000003` | Panda | `PandaActions` | ✓ / ✓ | [`panda.go`](../server_game/game/panda.go) | [python](./10000003_panda/python_logic.md) · [go](./10000003_panda/go_implementation.md) | ✅ **Đã chuyển + Note** |
| `10000008` | Spider Man | `SpiderActions` | ✓ / ✓ | [`spiderman.go`](../server_game/game/spiderman.go) | [python](./10000008_spiderman/python_logic.md) · [go](./10000008_spiderman/go_implementation.md) | ✅ **Đã chuyển + Note** |
| `10000019` | Gundam | `GundamActions` | ✓ / ✓ | [`gundam.go`](../server_game/game/gundam.go) | [go](10000019_gundam/go_implementation.md) | ✅ Đã Audit + Test |
| `10000029` | Chopper | `ChopperActions` | ✓ / ✓ | [`chopper.go`](../server_game/game/chopper.go) | [python](./10000029_chopper/python_logic.md) · [go](./10000029_chopper/go_implementation.md) | ✅ **Đã chuyển + Note** |
| `10000030` | Dark Knight | `DarkKnightActions` | ✓ / ✓ | [`darkknight.go`](../server_game/game/darkknight.go) | [python](./10000030_darkknight/python_logic.md) · [go](./10000030_darkknight/go_implementation.md) | ✅ **Đã chuyển + Note** |
| `10000031` | Captain | `CaptainActions` | ✓ / ✓ | [`captain.go`](../server_game/game/captain.go) | [python](./10000031_captain/python_logic.md) · [go](./10000031_captain/go_implementation.md) | ✅ **Đã chuyển + Note** |
| `10000032` | Teddy Bear | `TeddyActions` | ✓ / ✓ | [`teddy.go`](../server_game/game/teddy.go) | [python](./10000032_teddy/python_logic.md) · [go](./10000032_teddy/go_implementation.md) | ✅ **Đã chuyển + Note** |
| `10000033` | Pea Shooter | `PeaActions` | ✓ / ✓ | [`peashooter.go`](../server_game/game/peashooter.go) | [python](./10000033_peashooter/python_logic.md) · [go](./10000033_peashooter/go_implementation.md) | ✅ **Đã chuyển + Note** |
| `10000034` | Hulk | `HulkActions` | ✓ / ✓ | [`hulk.go`](../server_game/game/hulk.go) | [python](./10000034_hulk/python_logic.md) · [go](./10000034_hulk/go_implementation.md) | ✅ **Đã chuyển + Note** |
| `10000035` | Pegasus | `PegasusActions` | ✓ / ✓ | [`pegasus.go`](../server_game/game/pegasus.go) | [python](./10000035_pegasus/python_logic.md) · [go](./10000035_pegasus/go_implementation.md) | ✅ **Đã chuyển + Note** |
| `10000036` | Ngộ Không | `WukongActions` | ✓ / ✓ | [`wukong.go`](../server_game/game/wukong.go) | — | ✅ **Đã chuyển Go** *(chưa tách note)* |
| `10000037` | Hồ Lô | `HuluActions` | ✓ / ✓ | `HuluBehavior` (`hulu.go`) | [python_logic](10000037_hulu/python_logic.md) · [go_implementation](10000037_hulu/go_implementation.md) | ✅ Đã chuyển |
| `10000038` | Ghost Rider | `GhostActions` | ✓ / ✓ | `GhostBehavior` (`ghost.go`) | [python_logic](10000038_ghost/python_logic.md) · [go_implementation](10000038_ghost/go_implementation.md) | ✅ Đã chuyển |
| `10000039` | Thor | `ThorActions` | ✓ / ✓ | `ThorBehavior` (`thor.go`) | [python_logic](10000039_thor/python_logic.md) · [go_implementation](10000039_thor/go_implementation.md) | ✅ Đã chuyển |
| `10000040` | Người Sói | `WolfActions` | ✓ / ✓ | `WolfBehavior` (`wolf.go`) | [python_logic](10000040_wolf/python_logic.md) · [go_implementation](10000040_wolf/go_implementation.md) | ✅ Đã chuyển |
| `10000041` | Legolas | `LegolasActions` | ✓ / ✓ | `LegolasBehavior` (`legolas.go`) | [python_logic](10000041_legolas/python_logic.md) · [go_implementation](10000041_legolas/go_implementation.md) | ✅ Đã chuyển |
| `10000042` | Songoku | `SongokuActions` | ✓ / ✓ | `SongokuBehavior` (`songoku.go`) | [python_logic](10000042_songoku/python_logic.md) · [go_implementation](10000042_songoku/go_implementation.md) | ✅ **Đã Audit + Test (100% — Rework `garage.json`)** |
| `10000043` | Thánh Gióng | `GiongActions` | ✓ / ✓ | `GiongBehavior` (`giong.go`) | [python_logic](10000043_giong/python_logic.md) · [go_implementation](10000043_giong/go_implementation.md) | ✅ Đã chuyển |
| `10000044` | Naruto | `NarutoActions` | ✓ / ✓ | `NarutoBehavior` (`naruto.go`) | [python_logic](10000044_naruto/python_logic.md) · [go_implementation](10000044_naruto/go_implementation.md) | ✅ Đã chuyển |
| `10000045` | Bọt Biển | `SpongeActions` | ✓ / ✓ | `SpongeBehavior` (`sponge.go`) | [python_logic](10000045_sponge/python_logic.md) · [go_implementation](10000045_sponge/go_implementation.md) | ✅ Đã chuyển |
| `10000046` | Luffy | `LuffyActions` | ✓ / ✓ | `LuffyBehavior` (`luffy.go`) | [python_logic](10000046_luffy/python_logic.md) · [go_implementation](10000046_luffy/go_implementation.md) | ✅ Đã chuyển |
| `10000047` | Pikachu | `PikachuActions` | ✓ / ✓ | `PikachuBehavior` (`pikachu.go`) | [python_logic](10000047_pikachu/python_logic.md) · [go_implementation](10000047_pikachu/go_implementation.md) | ✅ Đã chuyển |
| `10000048` | Sát thủ | `AssassinActions` | ✓ / ✓ | `AssassinBehavior` (`assassin.go`) | [python_logic](10000048_assassin/python_logic.md) · [go_implementation](10000048_assassin/go_implementation.md) | ✅ Đã chuyển |
| `10000049` | Transformer | `TransformerActions` | ✓ / ✓ | `TransformerBehavior` (`transformer.go`) | [python_logic](10000049_transformer/python_logic.md) · [go_implementation](10000049_transformer/go_implementation.md) | ✅ Đã chuyển |
| `10000050` | Thợ Săn Thời Gian | `TimeHunterActions` | ✓ / ✓ | `TimeHunterBehavior` (`timehunter.go`) | [python_logic](10000050_timehunter/python_logic.md) · [go_implementation](10000050_timehunter/go_implementation.md) | ✅ Đã chuyển |
| `10000051` | Sơn Tinh | `SonTinhActions` | ✓ / ✓ | `SonTinhBehavior` (`sontinh.go`) | [python_logic](10000051_sontinh/python_logic.md) · [go_implementation](10000051_sontinh/go_implementation.md) | ✅ Đã chuyển |
| `10000052` | Bí Ngô Vương | `PumpkinActions` | ✓ / ✓ | `PumpkinBehavior` (`pumpkin.go`) | [python_logic](10000052_pumpkin/python_logic.md) · [go_implementation](10000052_pumpkin/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000053` | Superman | `SupermanActions` | ✓ / ✓ | `SupermanBehavior` (`superman.go`) | [python_logic](10000053_superman/python_logic.md) · [go_implementation](10000053_superman/go_implementation.md) | ✅ Đã chuyển |
| `10000054` | Ông già Noel | `NoelActions` | ✓ / ✓ | `NoelBehavior` (`noel.go`) | [python_logic](10000054_noel/python_logic.md) · [go_implementation](10000054_noel/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000055` | Kakashi | `KakashiActions` | ✓ / ✓ | [`kakashi.go`](../server_game/game/kakashi.go) | [python_logic](10000055_kakashi/python_logic.md) · [go_implementation](10000055_kakashi/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000056` | Quan Vũ | `QuanVuActions` | ✓ / ✓ | `QuanVuBehavior` (`quanvu.go`) | [python_logic](10000056_quanvu/python_logic.md) · [go_implementation](10000056_quanvu/go_implementation.md) | ✅ Đã chuyển |
| `10000057` | Dracula | `DraculaActions` | ✓ / ✓ | `DraculaBehavior` (`dracula.go`) | [python_logic](10000057_dracula/python_logic.md) · [go_implementation](10000057_dracula/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000058` | Medusa | `MedusaActions` | ✓ / ✓ | `MedusaBehavior` (`medusa.go`) | [python_logic](10000058_medusa/python_logic.md) · [go_implementation](10000058_medusa/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000059` | Phượng Hoàng Lửa | `PhoenixActions` | ✓ / ✓ | `PhoenixBehavior` (`phoenix.go`) | [python_logic](10000059_phoenix/python_logic.md) · [go_implementation](10000059_phoenix/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000060` | Minion | `MinionActions` | ✓ / ✓ | `MinionBehavior` (`minion.go`) | [python_logic](10000060_minion/python_logic.md) · [go_implementation](10000060_minion/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000061` | Thiên Thần | `AngelActions` | ✓ / ✓ | `AngelBehavior` (`angel.go`) | [python_logic](10000061_angel/python_logic.md) · [go_implementation](10000061_angel/go_implementation.md) | ✅ Đã chuyển |
| `10000062` | Optimus Prime | `OptimusActions` | ✓ / ✓ | `OptimusBehavior` (`optimus.go`) | [python_logic](10000062_optimus/python_logic.md) · [go_implementation](10000062_optimus/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000063` | Thạch Sanh | `ThachSanhActions` | ✓ / ✓ | [`thachsanh.go`](../server_game/game/thachsanh.go) | — | ✅ **Đã chuyển Go** *(chưa tách note)* |
| `10000064` | Ichigo | `IchigoActions` | ✓ / ✓ | `IchigoBehavior` (`ichigo.go`) | [python_logic](10000064_ichigo/python_logic.md) · [go_implementation](10000064_ichigo/go_implementation.md) | ✅ Đã chuyển |
| `10000065` | Tiên Cá | `MermaidActions` | ✓ / ✓ | `MermaidBehavior` (`mermaid.go`) | [python_logic](10000065_mermaid/python_logic.md) · [go_implementation](10000065_mermaid/go_implementation.md) | ✅ Đã chuyển |
| `10000066` | Edwina Knight | `EdwinaActions` | ✓ / ✓ | `EdwinaBehavior` (`edwina.go`) | [python_logic](10000066_edwina/python_logic.md) · [go_implementation](10000066_edwina/go_implementation.md) | ✅ Đã chuyển |
| `10000067` | Triệu Vân | `ZhaoYunActions` | ✓ / ✓ | [`zhaoyun.go`](../server_game/game/zhaoyun.go) | [go](10000067_zhaoyun/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000068` | *(chưa rõ tên)* | *(không có)* | ✓ / ✓ | *(DefaultBehavior)* | — | ⚠️ Chỉ có data XML/Go *(chưa có Python Actions)* |
| `10000069` | Bò Cạp Độc | `ScorpionActions` | ✓ / ✓ | `ScorpionBehavior` (`scorpion.go`) | [python_logic](10000069_scorpion/python_logic.md) · [go_implementation](10000069_scorpion/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000070` | Deadpool | `DeadpoolActions` | ✓ / ✓ | `DeadpoolBehavior` (`deadpool.go`) | [python_logic](10000070_deadpool/python_logic.md) · [go_implementation](10000070_deadpool/go_implementation.md) | ✅ Đã chuyển |
| `10000071` | Joker | `JokerActions` | ✓ / ✓ | `JokerBehavior` (`joker.go`) | [python_logic](10000071_joker/python_logic.md) · [go_implementation](10000071_joker/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000072` | Apocalypse | `ApocalypseActions` | ✓ / ✓ | `ApocalypseBehavior` (`apocalypse.go`) | [python_logic](10000072_apocalypse/python_logic.md) · [go_implementation](10000072_apocalypse/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000073` | Baymax | `BaymaxActions` | ✓ / ✓ | `BaymaxBehavior` (`baymax.go`) | [python_logic](10000073_baymax/python_logic.md) · [go_implementation](10000073_baymax/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000074` | Điêu Thuyền | `DiaoChanActions` | ✓ / ✓ | `DiaoChanBehavior` (`diaochan.go`) | [python_logic](10000074_diaochan/python_logic.md) · [go_implementation](10000074_diaochan/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000075` | Lữ Bố | `LuBuActions` | ✓ / ✓ | [`lubu.go`](../server_game/game/lubu.go) | [python_logic](10000075_lubu/python_logic.md) · [go_implementation](10000075_lubu/go_implementation.md) | ✅ **Đã chuẩn hóa Lữ Bố (98.5%)** *(E/Space theo Python, Nội tại/R theo Text)* |
| `10000076` | Kaneki - Ghoul | `KanekiActions` | ✓ / ✓ | `KanekiBehavior` (`kaneki.go`) | [python_logic](10000076_kaneki/python_logic.md) · [go_implementation](10000076_kaneki/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000077` | Zoro | `ZoroActions` | ✓ / ✓ | [`zoro.go`](../server_game/game/zoro.go) | [python_logic](10000077_zoro/python_logic.md) · [go_implementation](10000077_zoro/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000078` | Mikasa | `MikasaActions` | ✓ / ✓ | [`mikasa.go`](../server_game/game/mikasa.go) | [python_logic](10000078_mikasa/python_logic.md) · [go_implementation](10000078_mikasa/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000079` | Thủy Tinh | `ThuyTinhActions` | ✓ / ✓ | `ThuyTinhBehavior` (`thuytinh.go`) | [python_logic](10000079_thuytinh/python_logic.md) · [go_implementation](10000079_thuytinh/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000080` | Doraemon | `DoraemonActions` | ✓ / ✓ | `DoraemonBehavior` (`doraemon.go`) | [python_logic](10000080_doraemon/python_logic.md) · [go_implementation](10000080_doraemon/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000081` | Kiếm Thần | `SwordGodActions` | ✓ / ✓ | `SwordGodBehavior` (`swordgod.go`) | [python_logic](10000081_swordgod/python_logic.md) · [go_implementation](10000081_swordgod/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000082` | Na Tra | `NezhaActions` | ✓ / ✓ | `NezhaBehavior` (`nezha.go`) | [python_logic](10000082_nezha/python_logic.md) · [go_implementation](10000082_nezha/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000083` | Doctor Strange | `StrangeActions` | ✓ / ✓ | `StrangeBehavior` (`strange.go`) | [python_logic](10000083_strange/python_logic.md) · [go_implementation](10000083_strange/go_implementation.md) | ✅ Đã chuyển |
| `10000084` | Gia Cát Lượng | `ZhugeActions` | ✓ / ✓ | `ZhugeBehavior` (`zhuge.go`) | [python_logic](10000084_zhuge/python_logic.md) · [go_implementation](10000084_zhuge/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000085` | Athena | `AthenaActions` | ✓ / ✓ | `AthenaBehavior` (`athena.go`) | [python_logic](10000085_athena/python_logic.md) · [go_implementation](10000085_athena/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000086` | Cửu Vĩ Hồ | `FoxActions` | ✓ / ✓ | `FoxBehavior` (`fox.go`) | [python_logic](10000086_fox/python_logic.md) · [go_implementation](10000086_fox/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000087` | Dương Tiễn | `ErlangActions` | ✓ / ✓ | `ErlangBehavior` (`erlang.go`) | [python_logic](10000087_erlang/python_logic.md) · [go_implementation](10000087_erlang/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000088` | Gilgamesh | `GilgameshActions` | ✓ / ✓ | `GilgameshBehavior` (`gilgamesh.go`) | [python_logic](10000088_gilgamesh/python_logic.md) · [go_implementation](10000088_gilgamesh/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000089` | Star Lord | `StarLordActions` | ✓ / ✓ | `StarLordBehavior` (`starlord.go`) | [python_logic](10000089_starlord/python_logic.md) · [go_implementation](10000089_starlord/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000090` | Natsu | `NatsuActions` | ✓ / ✓ | `NatsuBehavior` (`natsu.go`) | [python_logic](10000090_natsu/python_logic.md) · [go_implementation](10000090_natsu/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000091` | Tào Tháo | `CaoCaoActions` | ✓ / ✓ | `CaoCaoBehavior` (`caocao.go`) | [python_logic](10000091_caocao/python_logic.md) · [go_implementation](10000091_caocao/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000092` | Hades | `HadesActions` | ✓ / ✓ | `HadesBehavior` (`hades.go`) | [python_logic](10000092_hades/python_logic.md) · [go_implementation](10000092_hades/go_implementation.md) | ✅ Đã chuyển |
| `10000093` | Sasuke | `SasukeActions` | ✓ / ✓ | `SasukeBehavior` (`sasuke.go`) | [python_logic](10000093_sasuke/python_logic.md) · [go_implementation](10000093_sasuke/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000094` | Lạc Long Quân | `LacLongQuanActions` | ✓ / ✓ | `LacLongQuanBehavior` (`laclongquan.go`) | [python_logic](10000094_laclongquan/python_logic.md) · [go_implementation](10000094_laclongquan/go_implementation.md) | ✅ Đã chuyển |
| `10000095` | Kurumi | `KurumiActions` | ✓ / ✓ | `KurumiBehavior` (`kurumi.go`) | [python_logic](10000095_kurumi/python_logic.md) · [go_implementation](10000095_kurumi/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000096` | Kirito | `KiritoActions` | ✓ / ✓ | `KiritoBehavior` (`kirito.go`) | [python_logic](10000096_kirito/python_logic.md) · [go_implementation](10000096_kirito/go_implementation.md) | ✅ Đã chuyển |
| `10000097` | Magneto | `MagnetoActions` | ✓ / ✓ | `MagnetoBehavior` (`magneto.go`) | [python_logic](10000097_magneto/python_logic.md) · [go_implementation](10000097_magneto/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000098` | Tư Mã Ý | `SimayiActions` | ✓ / ✓ | `SimayiBehavior` (`simayi.go`) | [python_logic](10000098_simayi/python_logic.md) · [go_implementation](10000098_simayi/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000099` | Hoa Mộc Lan | `MulanActions` | ✓ / ✓ | `MulanBehavior` (`mulan.go`) | [python_logic](10000099_mulan/python_logic.md) · [go_implementation](10000099_mulan/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000100` | Black Panther | `PantherActions` | ✓ / ✓ | `PantherBehavior` (`panther.go`) | [python_logic](10000100_panther/python_logic.md) · [go_implementation](10000100_panther/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000101` | Sniper | `SniperActions` | ✓ / ✓ | `SniperBehavior` (`sniper.go`) | [python_logic](10000101_sniper/python_logic.md) · [go_implementation](10000101_sniper/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000102` | Saitama | `SaitamaActions` | ✓ / ✓ | [`saitama.go`](../server_game/game/saitama.go) | [python](./10000102_saitama/python_logic.md) · [go](./10000102_saitama/go_implementation.md) | ✅ **Đã Audit + Test (100%)** |
| `10000103` | Ngưu Ma Vương | `OxActions` | ✓ / ✓ | `ox.go` (`OxBehavior`) | [notes](10000103_ox/python_logic.md) · [go](10000103_ox/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000104` | Falcon | `FalconActions` | ✓ / ✓ | `falcon.go` (`FalconBehavior`) | [notes](10000104_falcon/python_logic.md) · [go](10000104_falcon/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000105` | Hỏa Thần | `FireGodActions` | ✓ / ✓ | `firegod.go` (`FireGodBehavior`) | [notes](10000105_firegod/python_logic.md) · [go](10000105_firegod/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000106` | Elsa | `ElsaActions` | ✓ / ✓ | `elsa.go` (`ElsaBehavior`) | [notes](10000106_elsa/python_logic.md) · [go](10000106_elsa/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000107` | Hikari | `HikariActions` | ✓ / ✓ | `hikari.go` (`HikariBehavior`) | [notes](10000107_hikari/python_logic.md) · [go](10000107_hikari/go_implementation.md) | ✅ Đã Audit + Test (99%) |
| `10000108` | Shadowblade | `ShadowbladeActions` | ✓ / ✓ | `shadowblade.go` (`ShadowbladeBehavior`) | [notes](10000108_shadowblade/python_logic.md) · [go](10000108_shadowblade/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000109` | Thạch Thần | `StoneGodActions` | ✓ / ✓ | `stonegod.go` (`StoneGodBehavior`) | [notes](10000109_stonegod/python_logic.md) · [go](10000109_stonegod/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000110` | Aquaman | `AquamanActions` | ✓ / ✓ | [`aquaman.go`](../server_game/game/aquaman.go) | [python](./10000110_aquaman/python_logic.md) · [go](./10000110_aquaman/go_implementation.md) | ✅ **Đã Audit + Test (100%)** |
| `10000111` | Tsubasa | `TsubasaActions` | ✓ / ✓ | `tsubasa.go` (`TsubasaBehavior`) | [notes](10000111_tsubasa/python_logic.md) · [go](10000111_tsubasa/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000112` | Chu Du | `ChuDuActions` | ✓ / ✓ | `chudu.go` (`ChuDuBehavior`) | [notes](10000112_chudu/python_logic.md) · [go](10000112_chudu/go_implementation.md) | ✅ Đã Audit + Test (100%) |
| `10000113` | Nữ Thần Thời Gian | `TimeGoddessActions` | ✓ / ✓ | `timegoddess.go` (`TimeGoddessBehavior`) | [notes](10000113_timegoddess/python_logic.md) · [go](10000113_timegoddess/go_implementation.md) | ✅ **Đã Audit + Test (100%)** |
| `10000114` | Night Wing | `NightWingActions` | ✓ / ✓ | `nightwing.go` (`NightWingBehavior`) | [notes](10000114_nightwing/python_logic.md) · [go](10000114_nightwing/go_implementation.md) | ✅ **Đã Audit + Test (100%)** |
| `10000115` | Daredevil | `DaredevilActions` | ✓ / ✓ | `daredevil.go` (`DaredevilBehavior`) | [notes](10000115_daredevil/python_logic.md) · [go](10000115_daredevil/go_implementation.md) | ✅ **Đã Audit + Test (100%)** |
| `10000116` | *(chưa rõ tên)* | *(không có)* | ✓ / ✗ | *(DefaultBehavior)* | — | ⚠️ Chỉ có data XML/Go *(chưa có Python Actions)* |
| `10000122` | *(chưa rõ tên)* | *(không có)* | ✗ / ✓ | *(DefaultBehavior)* | — | ⚠️ Chỉ có data XML/Go *(chưa có Python Actions)* |
| `10000123` | *(chưa rõ tên)* | *(không có)* | ✗ / ✓ | *(DefaultBehavior)* | — | ⚠️ Chỉ có data XML/Go *(chưa có Python Actions)* |
| `10000124` | *(chưa rõ tên)* | *(không có)* | ✗ / ✓ | *(DefaultBehavior)* | — | ⚠️ Chỉ có data XML/Go *(chưa có Python Actions)* |
