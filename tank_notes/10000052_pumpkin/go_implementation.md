# Bí Ngô Vương (`10000052`) — Báo Cáo Triển Khai Go & Đối Chiếu 1-Đối-1 (Gate A–D)

> Cập nhật: 2026-12-13 | Trạng thái: **`[x]` Parity 100%** (theo Python `pumpkin_actions.py` + XML `SkillTemplate`/`EffectTemplate`/`BuffTemplate`/`SceneItem_Templet`/`TankExternalTemplate`/`TankBaseTemplate` + `server/public/godot/a/l/garage.json`, ưu tiên mô tả chiêu `garage.json` theo quy tắc audit).

---

## 1. Bảng Đối Chiếu Chỉ Số & Khớp Gói Skin / Config

| Nguồn | HP | Attack | EnergyAtk | Armor | EnergyDef | FireRateMS | MoveSpeed | MP | Range | Skill IDs |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `garage.json` (`10000052` Lv1) | 2400 | 107 | 263 | 155 | 180 | 950 | 160 | 100 | 480 | `327100, 327201, 327301, 327101, 327401` |
| Go (`tank_stats.go#L50`, `tank_skills.go#L33`) | 2400 | 107 | 263 | 155 | 180 | 950 | 160 | 100 | 480 | `327201, 327301, 327101, 327401` |

- **Skin catalog (`server_game/game/skin_catalog.go#L140-L142`, `#L497-L503`)**:
  - Skin `10605` (`2905201`, `#L497-L503`) ánh xạ đầy đủ `Skill` (`327100..327411 -> 427100..427411`), `Buff` (`327101..327402 -> 427101..427402`), `Scene` (`327201->427201, 327212->427212, 327303->427303`), và `NPC` (`20001 -> 20010`).
  - Skin `10606` (`2905211`, `#L141`) và `10607` (`2905212`, `#L142`) giữ nguyên bộ kỹ năng/hiệu ứng gốc `327*` + `Npc:20001` theo `TankExternalTemplate_table.xml` nên không cần entry đổi ID trong `skinEffectMaps`.
- **Tái sử dụng engine chung**:
  - `server_game/game/battle_tick.go#L1203-L1256`: thêm `(*BattleState).SetNPCMove(id, destX, destY, speed, moveType, nowMS)` cho phép `MapNPC` (`PvpKind == "shadow"`, template `20001`) nội suy tuyến tính trong `TickAt` ([`battle_tick.go#L3032`](file:///e:/Thien_Personal/bangbanggodot/server_game/game/battle_tick.go#L3032)) qua `advanceNpcLinearMotionLocked` dùng chung.
  - `server_game/game/battle_tick.go#L835-L899` & `L5175-L5201`: thêm `isCombatTargetNPCLocked`, `GetNPCSnapshotsAt(nowMS)`, `IsCombatTarget`/`MoveBlocked`/`AttackBlocked`/`SpeedScale` trên `ActorPosSnapshot`, cùng `OnlyCombatTargets` (`allowsBulletNPCLockedEx`) và `CalcNPCMotionStateLocked` (`server_game/game/buff_system.go#L1465-L1500`) giúp U Linh (`20001`), Space (`327301`), R (`327411`) nhắm đủ mục tiêu chiến đấu (tướng địch, trụ Minion `20008/20018`, trụ/nhà chính, lính/quái kể cả `Camp == 0`) mà vẫn loại trừ hoàn toàn vật phẩm bản đồ / vật thể phi chiến đấu (`Type 1`, `barn`, `tornado`, `cow`, `329303`, `353201`, `368402`).
  - `server_game/game/buff_system.go#L305-L319`: `ShouldBlockDisplacement` chặn đẩy xác chết (`!target.Alive -> return true`); `#L1397-L1429` chuẩn hóa `effectiveMaxBuffStacks` / `resolveBuffStacksLocked` cho phép `327113`/`427113` cộng dồn tối đa **6 stack** (`-50%` tốc độ chạy).
  - `server_game/handler/handler_battle.go#L613`, `#L1071-L1086`, `#L2186`: truyền `OnlyCombatTargets`, nhánh `isNPCTarget` (scale `MoveType == 3` theo `ScaleMoveSpeed`, gọi `SetNPCMove`, phát `EncodeSyncSceneMove`), và `GetNPCSnapshotsAt(nowMS)`.

---

## 2. Quy Tắc Ưu Tiên & Ngoại Lệ Đối Chiếu (`garage.json` vs XML vs Python)

Trích nguyên văn mô tả chiêu từ `server/public/godot/a/l/garage.json`:

- **`327101` — Tà Linh Nhập Thể**:
  - Ngắn: `"Khi kẻ địch chết, chúng biến thành ma và tấn công những kẻ địch khác ở gần. Con ma gây sát thương khu vực khi nó biến mất."`
  - Dài: `"Khi kẻ địch chết, Bí Ngô có thể triệu hồi u linh; u linh có 50% máu của Bí Ngô. U linh tấn công kẻ địch trong phạm vi, gây 50% Sát Thương Năng Lượng và giảm 20% tốc độ di chuyển của chúng trong 1 giây. Sinh lực của u linh yếu dần theo thời gian; khi tan biến hoàn toàn sẽ gây 150% Sát Thương Năng Lượng lên kẻ địch trong phạm vi. Cùng một phe chỉ có một Bí Ngô có hiệu lực."`
- **`327201` — Bí Ngô Ma Trơi**:
  - Ngắn: `"Đặt đầu bí ngô. Kẻ địch chạm vào sẽ bị sát thương và bị đẩy lùi; những cú chạm đồng minh có thể hồi máu và không 1 giây cho kẻ địch."`
  - Dài: `"Đặt tại vị trí chỉ định một đầu bí ngô tồn tại 45 giây. Kẻ địch chạm vào đầu bí ngô sẽ khiến nó phát nổ, gây 215% Sát Thương Năng Lượng và đẩy lùi kẻ địch. Nếu va chạm trong lúc bị đẩy lùi, kẻ địch bị choáng 0,5 giây. Đồng đội chạm vào đầu bí ngô sẽ được hồi 127% máu và nhận trạng thái vô địch 1 giây. Kỹ năng có thể tích lũy 2 lần, mỗi lần dùng cách nhau 4 giây."`
- **`327301` — Vua U Linh**:
  - Ngắn: `"Triệu hồi Ma Vương di chuyển theo hướng chỉ định để tấn công kẻ địch, cuối cùng phát nổ gây sát thương."`
  - Dài: `"Sau một nhịp tụ lực ngắn, từ vị trí bản thân triệu hồi một Vua U Linh khổng lồ di chuyển chậm theo đường thẳng về hướng chỉ định (không truy đuổi mục tiêu). Khi va trúng kẻ địch hoặc tới điểm cuối, Vua U Linh phát nổ, gây 111% Sát Thương Năng Lượng lên kẻ địch trong phạm vi (sát thương cuối cùng phụ thuộc vào khoảng cách đường thẳng giữa mục tiêu và Bí Ngô lúc nổ, càng xa sát thương càng cao, tối đa không quá 777%) và làm choáng các mục tiêu trong phạm vi 1,5 giây; đồng thời tạo ra một cổng u linh, cổng liên tục sinh ra u linh nhỏ tấn công kẻ địch trong phạm vi."`
- **`327401` — Đại Quân U Linh**:
  - Ngắn: `"Triệu hồi 10 con ma, khóa và theo dõi kẻ địch ở gần, gây sát thương khi đánh."`
  - Dài: `"Bị động: Khi kẻ địch chết, Bí Ngô có thể triệu hồi u linh; u linh có 100% máu của Bí Ngô. U linh tấn công kẻ địch trong phạm vi, gây 50% Sát Thương Năng Lượng và giảm 25% tốc độ di chuyển của chúng trong 1,5 giây; làm chậm cộng dồn dần theo số lần gây sát thương, tối đa 50%. ... Chủ động: Triệu hồi 10 u linh, khóa và truy đuổi kẻ địch gần nhất trong phạm vi; u linh va trúng người chơi địch gây 65% Sát Thương Năng Lượng và hồi cho Bí Ngô lượng máu bằng 5% máu đã mất. Kỹ năng chỉ bắt đầu hồi chiêu sau khi thi triển xong"`

**Giải quyết chênh lệch / ngoại lệ**:
1. **Máu & làm chậm U Linh (`20001`)**: Ô nội tại chính thức (`327101`) và Python `pumpkin_actions.py#L54` quy định U Linh có **`50%` MaxHP Bí Ngô**, tan biến `12.5%/giây` (`327122`), cận chiến mỗi `1500ms` (`0.50x` Năng lượng `327112`) và nổ chết `1.50x` Năng lượng (`327121`, bán kính `168px`). Về hiệu ứng làm chậm `327113`, Go đồng bộ hoàn toàn với `garage 327401` và Python `battle_runtime.py#L942`: `effectiveMaxBuffStacks` (`buff_system.go#L1397-L1400`) cho phép `327113`/`427113` cộng dồn tối đa **6 stack** (`-0.25 + (-0.05)*5 = -0.50`, `1500ms`) dù XML `BuffTemplate` đặt `iStackCount=5`.
2. **Sát thương R (`327411`)**: `garage 327401` và Python `pumpkin_actions.py#L172` đều ghi **`0.65x`** Sát Thương Năng Lượng (XML `EffectTemplate 327411` ghi `0.66`), Go lấy **`0.65x`**.
3. **Sát thương Space (`327301`)**: XML có `fAddVal=0.777, fEffectUpperRate=7.77`, còn `garage 327301` quy định tối thiểu **`111%`** -> tối đa **`777%`** theo khoảng cách đường thẳng giữa **từng mục tiêu** và **vị trí sống Bí Ngô lúc nổ**. Go tính riêng cho từng mục tiêu trong bán kính nổ `192px` theo `1.11 + (7.77 - 1.11) * clamp(d / 960, 0, 1)`.

---

## 3. Bảng Trace 1-Đối-1 Python / XML / `garage.json` -> Go

| STT | Nhánh / Cơ chế nguồn chuẩn | Thực thi bên Go (File:Line) | Trạng thái |
| --- | --- | --- | --- |
| 1 | Interfaces: `SpawnResultBehavior`, `TargetDeathBehavior`, `ControlBehavior`, `DeadTickBehavior`, `MoveLockable`, `CooldownFreezeBehavior`, `OnSpawn(RoundReset)` | `pumpkin.go#L181-L188`, `L213-L265`, `L433-L474` | Khớp |
| 2 | Đánh thường `327100`: `dest == pos` hủy bắn; tầm cố định `480px` (`Aimed(..., true)`), tốc độ `600`, `LifeMS: 850`, `School: "energy"`, `ExactCooldown: BasicFireCooldownMS` | `pumpkin.go#L584-L610` | Khớp |
| 3 | Nội tại `327101`: `OnSpawnResult` cấp buff `327102` + nạp `2` tích trữ E; `OnTargetDeath` khi **tướng địch** chết, chỉ Bí Ngô (`10000052`) còn sống có ID nhỏ nhất cùng phe triệu hồi `20001` tại `ClearTankLanding` với `0.5*MaxHP`, `Armor/EnergyArmor`, `SpawnDecayPct: 0.125`, `SpawnPvpKind: "shadow"` | `pumpkin.go#L348-L398`, `L453-L501` | Khớp |
| 4 | AI U Linh `20001` di động: mỗi `100ms` ưu tiên khoảng cách đồng nhất cả tướng địch lẫn trụ/lính/quái (`IsCombatTarget`); tuân thủ `MoveBlocked`/`AttackBlocked`/`SpeedScale` (`CalcNPCMotionStateLocked`); di chuyển `ClipTankMotion` bám tường `150` (`MoveType: 3 -> SetNPCMove + TickAt`, không xuyên tường); đánh mỗi `1500ms` chiêu `327112` `0.50x` + `327113` (tối đa 6 stack = `-50%`); khi chết phát VFX `327121`, nổ `168px` `1.50x`, và xóa bằng `DestroyOnExpire: true` (`SyncSceneDel`) | `pumpkin.go#L970-L1012`, `L1230-L1413`; `battle_tick.go#L835-L899`, `L1203-L1256`, `L3032`; `buff_system.go#L1397-L1500`; `handler_battle.go#L1071-L1086`, `L2186` | Khớp |
| 5 | Chiêu E `327201`: tối đa `2` tích trữ (`8000ms` CDR-scaled), giãn cách `4000ms` (`CooldownFreezeBehavior`), chặn `dist > 480`, phóng đạn `800 px/s` (`ThroughWalls`, `IgnoreActors`, `SkipProjectileBlock`, `BlowOnEnd`) -> `OnEnd` đặt SceneItem bẫy `327201` tồn tại `45s` (`DestroyOnExpire`, `SkipAutoRemove`) | `pumpkin.go#L267-L309`, `L538-L566`, `L612-L673` | Khớp |
| 6 | Bẫy E `50ms` `96px`: đồng minh vào phạm vi hồi `1.27 * EnergyAtk` + `327222` vô địch `1000ms`; địch vào phạm vi chịu `327211` `2.15x` Năng lượng; nếu còn sống (`ShouldBlockDisplacement` chặn xác chết) đẩy lùi `240px` tốc độ `480` (`MoveType: 1`) + `327213/327214` + `DelayedAction` `20ms` độc lập kiểm tra va chạm tường hoặc **bất kỳ actor sống nào** trong `72px` để dừng đẩy (`MoveType: 5`), choáng `327231` `500ms` (kèm `327232` `500ms` nếu actor chạm là kẻ địch) | `pumpkin.go#L882-L968`, `L1098-L1228`; `buff_system.go#L305-L319` | Khớp |
| 7 | Chiêu Space `327301`: cho phép `start == dest`, phát `MoveType: 5` ngắt chuyển động khi bắt đầu tụ lực `500ms` (`IsMoveLocked`) và hủy nếu dính CC (`OnControl`/`live`, phát `SkillStops`), phóng từ `live.PosX/Y` đạn `192 px/s` `5000ms` (`ThroughWalls`, `OnlyCombatTargets`, `SkipDirectDamage`, `ExplodeOnExpire`, `BlowOnEnd`), CD `30s` CDR-scaled | `pumpkin.go#L219-L223`, `L400-L409`, `L503-L513`, `L675-L748` | Khớp |
| 8 | Nổ Space `327301` + Cổng `327303`: `OnBulletHit` nổ `192px` `ExactCenter` sát thương `1.11..7.77x` Năng lượng theo khoảng cách mục tiêu -> Bí Ngô lúc nổ lên cả tướng & combat NPC (`IsCombatTarget`), kèm choáng `327302` `1500ms`; đặt cổng `327303` sinh đủ `6` `20001` mỗi `1000ms` (`AllowWhenOwnerDead: true`, `HasDeadTickWork: true`) kể cả sau khi Bí Ngô chết rồi gỡ cổng ở lần sinh #6 | `pumpkin.go#L213-L217`, `L786-L866`, `L1075-L1096` | Khớp |
| 9 | Chiêu R `327401`: chuẩn hóa `SlotNo: 10`, bật `327401` (`DurationMS: 60000`) + `327402` (`DurationMS: 0`, `-1`), mỗi `500ms` (đủ `10` nhịp, bỏ qua khi `SelfExiled`) khóa mục tiêu địch gần nhất trong `600px` (tướng/trụ/lính/quái `IsCombatTarget`) bắn `327411` (`Speed: 300`, `LifeMS: 6000`, `ThroughWalls`, `OnlyCombatTargets`, `DamageMult: 0.65`; không bắn mù khi không có địch); trúng **tướng địch** với `!p.dead && !ctx.AttackerDead && !ctx.SelfExiled && SourceGen == TargetGen+1` hồi `5%` máu đã mất; xong `10` nhịp hoặc chết giữa R (`ctx.Killed`) đều gỡ `327401/327402` + bắt đầu CD `10s` trên Slot `10` | `pumpkin.go#L411-L431`, `L515-L536`, `L750-L775`, `L868-L878`, `L1042-L1073` | Khớp |

---

## 4. Kiểm Chứng Gate C (Unit Tests + Dispatch Tests + Full Suite)

- **Unit tests (`server_game/game/pumpkin_test.go`)**:
  - `TestPumpkinBasicAndPassiveGhost` (`#L32`): bắn thường `480px` fixed energy (`850ms`, chặn `dest==pos`), `OnSpawnResult` (`327102` + `2` charge E), chỉ `10000052` sống ID nhỏ nhất gọi `20001` (`50%` MaxHP, giáp `155/180`, tan biến `0.125/s`), AI `20001` ưu tiên trụ/NPC gần hơn, không xuyên tường & dừng khi `MoveBlocked`, cận chiến nhịp `1500ms` (`327112` `0.50x` + `327113`), nổ chết `327121` + `SkillEvent` + `DestroyOnExpire: true`, và kiểm tra 6 stack `327113` đạt `-50%` tốc độ di chuyển.
  - `TestPumpkinSkillETrapPushAndCollisions` (`#L163`): chặn `dist > 480`, đạn bay `800 px/s` + charge/gap CD scaled theo CDR, `OnEnd` đặt bẫy `327201` -> địch `2.15x` + đẩy `240px` (`20ms` poll va chạm tướng choáng `327231/327232`, va tường choáng `327231`) và đồng minh hồi `1.27*EnergyAtk` + vô địch `327222`.
  - `TestPumpkinSpaceWindupPortalAndDeadWork` (`#L299`): cho phép `start==dest`, ngắt chuyển động ngay `MoveType: 5`, `IsMoveLocked` khi tụ lực `500ms` & ngắt khi ăn choáng `OnControl`, phóng theo `live.PosX/Y` với `OnlyCombatTargets`/`ExplodeOnExpire`/`SkipDirectDamage`/`ThroughWalls`, scale `1.11..7.77x`, cổng `327303` sinh đủ `6` `20001` sau khi Bí Ngô chết rồi tự xóa.
  - `TestPumpkinSkillRHomingHealKillAndFreeze` (`#L383`): chuẩn hóa Slot `10`, không bắn mù ngoài `600px`, ưu tiên trụ Minion gần hơn tướng địch, bắn đuổi `327411` `0.65x`, hồi `5%` missing HP đúng thế hệ (chặn NPC, chặn thế hệ cũ, chặn sau chết), chết giữa R gỡ `327401/327402` + bắt đầu CD `10s`, đóng băng cooldown & `RoundReset`.
- **Dispatch tests (`server_game/handler/pumpkin_dispatch_test.go`)**:
  - `TestPumpkinETrapPushCollisionAndAllyHealDispatch` (`#L104`): chạy qua `executeActorSkill` + `BattleState` kiểm tra HP địch mất thực tế (`2.15x`), `GetMemberPosAt` di chuyển khi bị đẩy và choáng kép `327231/327232`, và hồi HP thực tế + vô địch `327222` cho đồng minh `102`.
  - `TestPumpkinSpaceDistancePortalAndGhostMotionDispatch` (`#L158`): kiểm tra đạn `327301` nổ mất HP + choáng `327302`, cổng `327303` sinh U Linh `20001` sau khi caster chết và xác nhận `SetNPCMove` + `TickAt` đẩy tọa độ `npc.X` tiến về phía địch.
  - `TestPumpkinPassiveMinIDAndRKillCooldownDispatch` (`#L220`): xác nhận phân quyền ID nhỏ nhất `101 vs 102`, đạn R `327411` gây mất HP thực tế cho địch và hồi thực `5%` missing HP cho caster, chết giữa R gỡ `327401/327402` + Slot `10` vào CD `10s`, trụ Minion `20008` gần hơn hứng đạn R `327411`, và bẫy E kết liễu `2.15x` không đẩy xác chết.
- **Lệnh kiểm chứng cuối cùng (`task-33713`)**:
  - `cd server_game; go build ./...; go test -v -count=1 -run 'TestPumpkin' ./game ./handler; go test -count=1 ./...` -> **PASS toàn bộ** (`TestPumpkin` targeted `game 0.449s`, `handler 1.672s`; full suite `game 2.834s`, `handler 189.115s`, `protocol 0.356s`).
