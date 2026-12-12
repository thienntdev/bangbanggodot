# PvP Map & Mode Audit List (22 Maps)

> Tiêu chuẩn đối chiếu: `BangBang_Offline/server/` + `server/public/godot/a/m/<id>/map.json` + XML (`MapTemplate`, `AINpcTemplate`) + `client_godot/battle/` ↔ `server_game/`.

## Bảng tổng hợp 22 Map PvP

- [x] `Map 1` | **Maya Tiên Tri (`玛雅预言[热血]`)** | `maya_map.py`, `robo_actions.py` | Pre-audit ~25% → **100%** (2 `MayaChieftain` `2102`, 2 ổ `MineSpider` `2104` kích hoạt khi vỡ thùng, thử thách `90s` +3 điểm, passive buffs `10400231..233`)
- [x] `Map 4` | **Băng Thiên Tuyết Địa (`冰天雪地[热血]`)** | `map_objects.py`, `quicksand_map.py` | Pre-audit ~80% → **100%** (240s, 25 kills, 3 air-drops, passive buffs `10400231..233`)
- [x] `Map 7` | **Việt Dã Rally (`越野拉力[据点]`)** | `occupy_rules.py` | Pre-audit ~85% → **100%** (600s, 1 cờ, 1000 điểm, S1565 entry + S1731 rejoin + S1732 score tick)
- [x] `Map 9` | **Cổ Mộ Ai Cập (`埃及古墓[据点]`)** | `occupy_rules.py` | Pre-audit ~85% → **100%** (600s, 3 cờ, 1000 điểm, `x2` khi chiếm 3 cờ, S1565 + S1731 + S1732)
- [x] `Map 10` | **Trung Tâm Vận Chuyển (`货运中心[据点]`)** | `occupy_rules.py` | Pre-audit ~85% → **100%** (600s, 3 cờ, 1000 điểm, `x2` khi chiếm 3 cờ, S1565 + S1731 + S1732)
- [x] `Map 12` | **Tranh Đoạt Tinh Khoáng (`晶矿争夺[基地]`)** | `base_mode.py` | Pre-audit ~75% → **100%** (900s, bỏ robot cứng sai map, `ModeType=1`, % HP nhà chính, passive buffs `10400231..233`)
- [x] `Map 14` | **Di Tích Maya (`玛雅遗址[基地]`)** | `base_mode.py` | Pre-audit ~75% → **100%** (900s, `ModeType=1`, % HP nhà chính, `RespawnDelay`, passive buffs `10400231..233`)
- [x] `Map 17` | **Fastfood Nhiệt Huyết (`热血快餐[热血]`)** | `fastfood_map.py` | Pre-audit ~20% → **100%** (2 KFC Mascots `2401`/`2402` 5000 HP tuần tra & hồi máu `300+5%` `1000058` mỗi `10s`, +1 điểm khi hạ)
- [x] `Map 18` | **Vùng Đất Hoang Dã (`荒野大地[热血]`)** | `totem_objectives.py` | Pre-audit ~20% → **100%** (2 Vật Tổ `2107`/`2108` 336 HP, CC immune, +1 điểm, hồi sinh `30s`)
- [x] `Map 19` | **Tinh Tế Tranh Bá (`星际争霸[热血]`)** | `robo_actions.py`, `map_portals.py` | Pre-audit ~40% → **100%** (2 Robo `2100`/`2101` 1800 HP bắn burst 3 viên `1000006` + 4 Cổng dịch chuyển S1589)
- [x] `Map 20` | **Bò Sữa Chạy Nhanh (`奶牛快跑[热血]`)** | `cow_objectives.py` | Pre-audit ~15% → **100%** (2 Bò `2301` `-1` HP + 2 Chuồng `2302`, lùa `100+12*(n-1)` buff `50313`, về chuồng `+1` điểm, hồi sinh `3s`)
- [x] `Map 21` | **Điện Thiểm Lôi Minh (`电闪雷鸣[热血]`)** | `lightning_map.py` | Pre-audit ~35% → **100%** (`EnergyTower` `1703`/`1704` buff `10001321/1322` + `ElectricTower` `1701`/`1702` sét chuỗi `1000114->1001114` 150 true dmg)
- [x] `Map 30` | **Hầm Mỏ Sụp Đổ (`崩塌矿井[死亡]`)** | `death_mode.py` | Pre-audit ~35% → **100%** (**Sửa lỗi đánh 1 ván**: tách `ModeType != 4` khỏi `bs.Scores`, BO3 đủ 2 thắng, S1733/1734/1735/1736, reset hiệp hoàn chỉnh, sụp mỏ `9000030`)
- [x] `Map 34` | **Tiền Đồn Cực Địa (`极地哨站[热血]`)** | `map_objects.py`, `quicksand_map.py` | Pre-audit ~80% → **100%** (210s, 25 kills, 3 air-drops, passive buffs `10400231..233`)
- [x] `Map 35` | **Pháo Đài Tinh Tế (`星际要塞[热血]`)** | `robo_actions.py`, `map_portals.py` | Pre-audit ~45% → **100%** (2 Robo `2100`/`2101` tuần tra + 4 Cổng chunk 13 S1589 + passive buffs)
- [x] `Map 36` | **Khu Mỏ Phóng Xạ (`辐射矿区[热血]`)** | `cow_objectives.py` | Pre-audit ~15% → **100%** (2 Xe mỏ `2303`/`2305` `-1` HP + 2 Chuồng `2304`, bot `cowPlan`, passive buffs `10400231..233`)
- [x] `Map 37` | **Quân Khu Tử Vong (`死亡军区[据点]`)** | `occupy_rules.py` | Pre-audit ~85% → **100%** (600s, 1 cờ, 1000 điểm, S1565 + S1731 + S1732)
- [x] `Map 40` | **Thành Phố Tận Thế (`末日之城[死亡]`)** | `death_mode.py`, `death_city.py`, `map_portals.py` | Pre-audit ~30% → **100%** (BO3 2 thắng, `108001..108003`, lỗ khí `10301001/1002` `20s`, phóng xạ `5%..10%/s`, 2 cổng chống kẹt exit S1589)
- [x] `Map 50` | **Thị Trấn Ánh Dương (`阳光小镇[基地]`)** | `base_mode.py` | Pre-audit ~45% → **100%** (Wave `2431`/`2432` 3 đường từ Chunk 9 + AI đẩy đường bắn `1000165`, bot base plan)
- [x] `Map 70` | **Chuyến Hàng Sinh Tử (`玩命速递[护送]`)** | `escort_mode.py` | Pre-audit ~35% → **100%** (2 Xe Bom `1601` 2 phe từ Chunk 9, tốc độ `0..80`, DR 90%, đồng bộ Move `1564`, bot `escortPlan`, tie-break `%` tiến độ)
- [x] `Map 169` | **Cực Địa DOTA (`极地DOTA[基地]`)** | `base_mode.py` | Pre-audit ~75% → **100%** (900s, `ModeType=1`, % HP nhà chính, bỏ robot đứng yên sai map, passive buffs)
- [x] `Map 170` | **Vùng Đất Cát Lún (`流沙之地[据点]`)** | `quicksand_map.py`, `occupy_rules.py` | Pre-audit ~45% → **100%** (3 cờ chiếm đóng + 4 Lốc `3260216` `-1` HP theo tuyến `0/60/180/270s` hất `10400191` & chậm `10400193` **0 dmg** + passive buffs)
