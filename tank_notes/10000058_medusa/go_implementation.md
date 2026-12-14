# Medusa (`10000058`) — Triển khai Go & Đối chiếu Parity (Gate A–D)

## 1. Thông số cấu hình & Nguồn đối chiếu (`garage.json` + XML + Python + Go)
- **Tank**: `10000058` (Medusa — Pháp Sư Hóa Thạch Bắn Đạn)
- **Chỉ số Lv1 (`TankUpTemplate` / `tank_stats.go:56`)**: `HP=2475, Armor=147, Attack=107, Pierce=18, EnergyDef=171, EnergyAtk=268, EnergyPen=27, FireRateMS=1000, MoveSpeed=175, MP=150 (MPRecover=5/1000ms), Range=480`.
- **Skins (`garage.json looks` / `skin_catalog.go`)**: `414 (Medusa II)`, `415 (Medusa III)` (dùng chung Skill/Buff ID `333*`, không có skin override riêng).
- **Skill Slots (`tank_skills.go:39`)**: `{333201, 333301, 333101, 333401}`.

### Full Text Mô tả Chiêu (`server/public/godot/a/l/garage.json`)
- **Bị động (`333101` — Lời Nguyền Hóa Đá)**:
  > Đánh thường và kỹ năng của Medusa trúng mục tiêu sẽ đánh cắp 5 điểm năng lượng của mục tiêu và cộng dồn ấn; mỗi lớp ấn giảm 10% xuyên giáp của mục tiêu, cộng dồn tối đa 5 lớp, kéo dài 2 giây. Khi đủ 5 lớp, mục tiêu bị hóa đá 0,5 giây. Medusa có hệ năng lượng, năng lượng tối đa 150 điểm, mỗi 3 giây hồi 10 điểm.
- **Chiêu E (`333201` — Bí Thuật Dị Xà, CD 8000ms)**:
  > Triệu hồi độc xà lượn qua lượn lại giữa các kẻ địch, gây #EN_151%_ER# Sát Thương Năng Lượng lên kẻ địch đầu tiên chạm phải. Độc xà gây sát thương tối đa 5 lần, mỗi lần sát thương tăng 10% và giảm 10% thời gian hồi của kỹ năng này. Nếu mục tiêu có năng lượng thì còn tiêu hao thêm 10 điểm năng lượng của mục tiêu. Kỹ năng có thể tích lũy, tối đa 2 lần, mỗi lần dùng cách nhau 3 giây.
- **Chiêu Space (`333301` — Ma Xà Chi Xúc, CD 15000ms)**:
  > Medusa tiêu hao năng lượng để mở một khiên ma pháp tồn tại 1 giây có thể miễn nhiễm Sát Thương Năng Lượng, đồng thời liên tục thả ba con độc xà về phía trước tấn công mục tiêu địch (có thể chỉnh hướng tấn công bằng chuột); độc xà xuyên qua mục tiêu, gây #EN_100%_ER# Sát Thương Năng Lượng (trúng cùng một mục tiêu thì sát thương giảm dần). Mỗi giây tiêu hao 50 điểm năng lượng; mỗi 25 điểm năng lượng tiêu hao kéo dài khiên ma pháp thêm 0,5 giây. Trong lúc thi triển kỹ năng, Medusa không thể đánh thường và bị giảm 25% tốc độ di chuyển. Kỹ năng chỉ bắt đầu hồi chiêu sau khi thi triển xong; bị khống chế sẽ ngắt kỹ năng.
- **Chiêu R (`333401` — Ánh Nhìn Tử Thần, CD 10000ms)**:
  > Bị động: Đánh thường và kỹ năng trúng mục tiêu sẽ đánh cắp 5 điểm năng lượng của mục tiêu và cộng 1 lớp Ấn Nguyền Rủa; mỗi 1 lớp ấn giảm 10% xuyên giáp tấn công của mục tiêu, cộng dồn tối đa 5 lớp, kéo dài 3 giây; khi Ấn Nguyền Rủa đủ 5 lớp, mục tiêu bị hóa đá 0,5 giây. Medusa có hệ năng lượng, năng lượng tối đa 150 điểm, mỗi giây hồi 5 điểm.
  > Chủ động: Nhìn chằm chằm kẻ địch trong vùng hình quạt phía trước, khiến chúng bị hóa đá 1 giây sau 0,5 giây và chịu #EN_187%_ER# Sát Thương Năng Lượng.

### Ghi chú Quy tắc Ưu tiên (`garage.json` vs Python `medusa_actions.py` & XML)
- **Thời gian Ấn Nguyền Rủa & Hồi MP (`333101` ngắn vs `333401` dài / XML)**:
  - Python `medusa_actions.py` và mô tả ngắn `333101` ghi ấn 2 giây & hồi 10 MP / 3s, trong khi **XML `BuffTemplate` (`333121..333124 PersistTime=3000`)**, **`TankUpTemplate` (`iMp=150, iMpRecover=5, iMpRecInterv=1000`)**, **`handler_battle.go:1534`**, và **mô tả chi tiết `garage.json 333401`** đều thống nhất: **ấn kéo dài 3 giây (`3000ms`), hồi 5 MP / 1 giây**. Thực hiện chuẩn theo `garage.json 333401` + XML (`mdCurseDurMS = 3000`, `MPRecover=5/1000ms`).

## 2. Bảng Trace 1-đối-1 (Python / XML / `garage.json` -> Go)

| Nhánh / Cơ chế | Python (`medusa_actions.py`) + XML + `garage.json` | File:Line Go (`server_game/`) | Trạng thái |
| :--- | :--- | :--- | :--- |
| Spawn & Passive buffs | Gắn `333101`, `333102` khi vào trận; giữ sạc E qua hồi sinh | `game/medusa.go` (`OnSpawn`, `OnSpawnResult`) | Match 100% |
| Đánh thường `333100` | Xử lý cả `OnUseSkill` slot `0` (trận thật/bot) & `OnBasicAttack` (delegate sang slot `0`); `Aimed(..., 480, fixed=true)` kéo đủ tầm `480px`, `Speed=565, LifeMS=850`, 1.0x Energy, trả `CooldownEvent` slot `0` theo `FireIntervalMS` | `game/medusa.go` (`OnUseSkill` case 0), `game/battle_tick.go:3325` | Match 100% |
| Bị động `_curse` & hút MP | Tank trúng đánh thường/E/Space/R -> `+5 MP` Medusa, `-5 MP` mục tiêu (clamp `0` via `AddMP`, không lỗi khi MP < 5); kiểm tra `AttackerDead` + `SourceGen == TargetGen+1`; cộng dồn `333121..124` (`3000ms`) + `333112` (`Stacks: 0`, `AttrAllPierce -10%/lớp`, max 5 lớp, `3000ms`); lớp 5 -> `333125` (`Stun 500ms`), giữ `-50%` xuyên giáp nếu đánh tiếp trong `3s` và reset về stack 1 sau `3s`/Giải | `game/medusa.go` (`applyCurseLocked`, `OnBulletHit`), `handler/handler_battle.go:1231,2650`, `game/battle_tick.go:1762,3319-3325` | Match 100% |
| Chiêu E `333201 -> 333211` | 2 tích trữ (`iCoolTime=8000ms`, `iStackCoolTime=3000ms` giãn cách); `OnTick` đồng bộ hồi stack cho HUD; chỉ chọn tank địch sống/lộ diện trong `600px` (`Speed=400, LifeMS=1500, ThroughWalls=true`); trúng trừ thêm `-10 MP` (`AddMP`), giảm `10%` CD hồi chiêu E (`rechargeMS/10`), nảy tối đa 4 lần (`5` hit, `333211` `336px`, `Speed=224, LifeMS=1500`), mỗi hit tăng `+10%` (`1.51 * 1.1^hop`), `ChainVisited` riêng từng phát | `game/medusa.go` (`OnUseSkill` case 1, `OnBulletHit`, `OnTick`, `advanceChargesLocked`), `game/battle_tick.go:3325` | Match 100% |
| Chiêu Space `333301 -> 333311` | Yêu cầu >=25 MP; mở khiên miễn nhiễm Sát Thương Năng Lượng `333301` (`EffectType 44`, `1000ms` đầu, `+500ms` mỗi `25 MP` = `50 MP/s`), giữ sát thương Vật lý/Chuẩn; gắn & refresh `333302..333305` mỗi `500ms` (không rớt sau 15s); xoay hướng chuột `C514` qua `CursorAimUpdatable` không chặn WASD; `DelayedAction` `500ms` lấy vị trí sống `GetMemberPosAt`, bắn 3 rắn `333311` (`-15/0/+15°`, `Speed=857, LifeMS=700, Piercing=true, ThroughWalls=true, StructureDmgMult=0.25, PerTargetDecay=0.75`); `battle_tick.go:3319` ghi `HitTargets` khi xuyên qua khiên `333301` (chỉ trigger `_curse` 1 lần/viên); hết MP `<25` clamp khiên `<=500ms` + CD `15s`; CC/câm lặng/ban Space (`ValB&4`)/chết ngắt sạch `333301..333305` + CD `15s` | `game/medusa.go` (`OnUseSkill` case 2, `UpdateCursorAim`, `nextSpaceTickActionLocked`, `endChannelResultLocked`, `OnControl`, `OnTakeDamage`), `game/actor_behavior.go:345,623`, `game/buff_system.go:1764`, `handler/ws_handler.go:3383`, `handler/handler_battle.go:1300` | Match 100% |
| Chiêu R `333401 -> 333402` | Khóa di chuyển `500ms` (`Ready=1`, `MoveType=5`, `IsMoveLocked`), CD `10000ms`; bị choáng/câm lặng/ban R (`ValB&8`)/chết ngắt giữa chừng -> `SkillStop 333401`; hoàn tất lấy vị trí sống `GetMemberPosAt`, quét nón `480px / 60°` (`ExactCenter=true, DamageMult=1.87` Energy), áp `333402 (Stun 1000ms)` + `_curse` lên cả mục tiêu có khiên năng lượng | `game/medusa.go` (`OnUseSkill` case 10, `IsMoveLocked`, `OnControl`, `medusaInterruptMask`), `game/battle_aoe.go:269-271` | Match 100% |

## 3. Các file đã sửa / thêm mới
- `server_game/game/medusa.go` — Viết lại hoàn chỉnh `MedusaBehavior` (slot 0..10, E charges + `OnTick` sync, Space `333302..333305` refresh, `medusaInterruptMask`, `AttackerDead`/`SourceGen` guard).
- `server_game/game/actor_behavior.go` — Thêm `MP`, `HasMP`, `Silenced` vào `DelayedContext`, `SourceGen` vào `ActorContext`, và interface `CursorAimUpdatable`.
- `server_game/handler/ws_handler.go` — Route `case 514` (`RequestCacheSkillDestPos`) sang `CursorAimUpdatable` trước `AimUpdatable`.
- `server_game/handler/handler_battle.go` — Sửa `TargetMPs` âm dùng `AddMP` (clamp `0`), truyền `MP`/`HasMP`/`Silenced` vào `DelayedContext`, và `SourceGen` vào `OnBulletHit`.
- `server_game/game/buff_system.go` — Cập nhật `IsHarmfulControlBuff` cho `BuffEffectBanSkills`/`BuffEffectBanActions` phủ cả bit `4` (`&12`) khi khóa Space.
- `server_game/game/battle_tick.go` — Lưu `OwnerGen` vào `BulletFlight`/`BulletHitEvent`, cho phép 4 đạn Medusa trigger `OnBulletHit` khi gặp khiên miễn nhiễm năng lượng và ghi `HitTargets` một lần cho `333311`/`nzSkillEForm`.
- `server_game/game/medusa_test.go` — Suite unit test Gate C (5 test) qua `BattleState`.
- `server_game/handler/medusa_dispatch_test.go` — Suite dispatch test thật (4 test) qua `WSConn`, `slot 0` basic click ngắn, `333311` xuyên khiên 1 lần, `DelayedAction`, `GetMemberPosAt`, `triggerControlBehavior`, `AddMP` clamp.

## 4. Kết quả kiểm chứng (Gate C–D)
- **Unit & Dispatch (`go test -v -count=1 -run TestMedusa ./game ./handler`)**: PASS 9/9 test (`game` 5/5, `handler` 4/4).
- **Full suite (`go build ./... && go test -count=1 ./...`)**: PASS (`game 3.152s`, `handler 152.282s`, `protocol 0.930s`).
- **Gate D (`research` subagent review)**: **APPROVED** (Round 2 — `Medusa Gate D Reviewer`).
