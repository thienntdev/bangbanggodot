---
name: tank-porting-notes
description: >-
  Workflow chuẩn hóa việc phân tích, ghi chú chi tiết logic Tank từ Python (BangBang_Offline)
  sang Go (server_game), kiểm kê toàn bộ assets/âm thanh/skin và đánh giá mức độ đã sử dụng.
  Kích hoạt khi người dùng yêu cầu làm logic tank, note logic tank, hoặc kiểm tra assets của một tank.
---

# Tank Porting & Assets Audit Skill

Khi làm hoặc kiểm tra logic một Tank (tướng) từ Python (`BangBang_Offline/server/`) sang Go (`server_game/game/`), luôn thực hiện đầy đủ các bước kiểm tra từ **Python -> Engine/Handler Go -> Client Asset/Skin -> Test xuyên tầng (`game` + `handler`)**, và cập nhật tài liệu trong `tank_notes/<tank_id>_<slug>/` (ví dụ: `tank_notes/10000075_lubu/`).

> [!IMPORTANT]
> **Quy tắc tối thượng khi viết/sửa Tank:**
> 0. **Phạm vi Project (`BangBang_Offline` chỉ để tham khảo):** Server Python (`BangBang_Offline/`) **không thuộc runtime project của người dùng**, chỉ dùng để đọc tham khảo logic/XML. **Tuyệt đối không sửa `BangBang_Offline/`** và không sửa `client_godot/` chỉ để phục vụ riêng server Python.
> 1. **Nguyên tắc Nguồn Chuẩn ("Logic Python [Chức năng + Phi chức năng] — Mô tả Chiêu ưu tiên số 1"):**
>    - **Logic Python gồm 2 lớp bắt buộc:**
>      - **Logic chức năng (Kỹ năng Tank):** cách chiêu hoạt động, pha tụ lực/ra đòn, tích đạn, điều kiện kích hoạt, vùng ảnh hưởng, đẩy/kéo, nội tại.
>      - **Logic phi chức năng (Đảm bảo game chơi đúng & mượt mà):** dọn state khi chết/CC, `lifeGen`/`epoch` guard trong `DelayedAction`, cặp `Ready: 1 -> 0 -> 1583`, `PreserveCooldown`, trả `SlotSwap` khi chết giữa combo, chống cộng dồn 2 lần, `NoDamage: true` cho AOE chỉ đẩy/kéo, đồng bộ vị trí/va chạm mượt mà.
>    - **Nếu Mô tả Chiêu lệch so với Python → LÀM THEO MÔ TẢ CHIÊU:** Khi mô tả chiêu (`server/public/godot/a/i/tips.json`, `server/public/godot/a/l/garage.json`, `SkillTemplate_table.xml` `szDesc`) khác với code Python (`*_actions.py`), **ưu tiên làm theo Mô tả Chiêu**.
>    - **Số liệu lấy từ Mô tả Chiêu:** Các thông số số học (%, sát thương, thời lượng, phạm vi, stack, hồi máu, CD...) lấy chuẩn theo **Mô tả Chiêu** (chỉ fallback sang XML `EffectTemplate`/`BuffTemplate` hoặc Python đối với các thông số kỹ thuật ẩn mà mô tả chiêu không ghi).
>    - **Quy tắc Tạm gác khi lệch ~50%:** Nếu khi phân tích/audit thấy tank lệch **~50% trở lên** (sai lệch/mâu thuẫn quá lớn), **tạm gác tank đó lại**, ghi rõ trạng thái `Tạm gác (lệch ~XX%)` + bảng điểm lệch vào `tank_notes/`, rồi chuyển sang làm tank khác.
>    - **Chia nhỏ từng đầu mục khi migrate:** Phải chia nhỏ thành checklist từng đầu mục (`Chỉ số & Assets` → `Đánh thường` → `Nội tại/Spawn` → `E` → `Space` → `R` → `Phi chức năng & Bot AI` → `Dual-layer Test`), **làm xong mục nào note/đánh dấu `[x]` ngay mục đó**, rồi **recheck tiến độ** trước khi kết thúc để tránh thiếu logic.
> 2. **Quy tắc trình bày ID (Bắt buộc):** Mọi `BuffID`, `SkillID`, `SceneItem/NPC ID` dạng số trong ghi chú/bảng đối chiếu **phải mở ngoặc đơn `(...)` giải thích ý nghĩa ngay đằng sau** (tra từ `BuffTemplate_table.xml` / `buff_data.go` / logic chiêu), ví dụ: `385112 (Trói chân 250ms)`, `331212 (Xuất huyết E2 Quan Vũ)`. Không ghi trơ trọi con số.
> 3. **Quy tắc trung thực Parity:** Tuyệt đối **không ghi "Khớp 100%"** nếu đang dùng cơ chế xấp xỉ (ví dụ: dùng cửa sổ thời gian thay vì kiểm tra điều kiện trực tiếp, thay `% HP đã mất` bằng `% MaxHP`, lướt không dừng khi chạm địch, chưa hỗ trợ xoay tia `Msg 514`, hoặc tự hồi `+5 MP/s` sai với tài nguyên riêng). Phải ghi rõ `Xấp xỉ` hoặc `Thiếu` và nêu chính xác sai khác.

## Cấu trúc thư mục ghi chú

```text
tank_notes/
├── README.md                       # Danh sách tổng hợp các tank & trạng thái triển khai
└── <tank_id>_<slug>/
    ├── python_logic.md             # Note chi tiết 100% logic Python + XML
    └── go_implementation.md        # Thiết kế triển khai Go + bảng kiểm kê Assets/Âm thanh/Skin
```

---

## Bước 1: Tạo `python_logic.md` (Đặc tả chi tiết 100% từ Python)

Đọc toàn bộ `BangBang_Offline/server/<tank>_actions.py`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`, `BangBang_Offline/data/bangbang.sqlite3` (`client_SkillTemplate_table`, `client_BuffTemplate_table`), `battle_runtime.py` và ghi đầy đủ các mục sau (không tóm tắt qua loa):

> [!NOTE]
> **Bắt buộc kiểm tra Mô tả Chiêu & Buff (`szDesc`, `szDesc2`, `szBuffDesc`) song song với code Python và `EffectTemplate`:**
> - Đọc kỹ mô tả từng chiêu/buff trong `SkillTemplate_table.xml`, `BuffTemplate_table.xml` và `bangbang.sqlite3`. Nhiều kỹ năng đã được tác giả cân bằng lại ở bản Python offline — khi đó **code `*_actions.py` và mô tả tiếng Việt (`szDesc`/`szDesc2`) đã đổi theo bản mới**, nhưng dòng `EffectTemplate` cũ (như `fAddVal`) đôi khi vẫn còn sót trong DB/XML gốc (ví dụ Space Triệu Vân `342301` chỉ định thân + kéo không sát thương theo `zhaoyun_actions.py` & `szDesc`, dù `EffectTemplate 342303` vẫn ghi `2.57`).
> - Nếu phát hiện `*_actions.py` + `szDesc` khác với `EffectTemplate` / `BuffTemplate` trong XML (hoặc Python tự hardcode số khác XML), **phải ghi chú rõ cả hai nguồn vào `python_logic.md`**: áp dụng quy tắc **Logic theo `*_actions.py`, Chỉ số theo XML** (trường hợp đặc biệt như thay đổi hẳn bản chất chiêu có/không có sát thương thì hỏi/xác nhận rõ với người dùng trước khi chốt).

1. **Thông tin chung & Bảng so sánh Chỉ số cấu hình:**
   - `TankID`, tên tiếng Việt/Anh, vai trò.
   - **Hệ sát thương:** Tank **Vật lý** (`physical` — `Attack` / `Pierce` / `Armor`) hay **Năng lượng** (`energy` — `EnergyAtk` / `EnergyPen` / `EnergyDef`), ghi rõ từng chiêu có dùng `physical` / `energy` / `true` (sát thương chuẩn) hay không.
   - **Hệ tài nguyên / Mana:** `MP = 0` (không dùng Mana), dùng Mana thường (`MaxMP`, `MPRecover`, `MpCost`), hay dùng tài nguyên đặc biệt (Nộ, Kiếm Khí, đạn đặc biệt, hồi MP riêng).
   - **Bảng chỉ số cấu hình gốc (`TankTemplate` / `TankUpTemplate`):** HP, Công VL, Công NL, Giáp VL, Giáp NL, Xuyên VL, Xuyên NL, Tốc chạy, Tốc bắn (`FireRateMS`), Tầm bắn (`Range`), MP, Hồi MP.
   - Bảng ID kỹ năng (`SLOTS = {0, 1, 2, 10}`), `SkillID` pha 1/pha 2, `NPC/Object ID`, và danh sách `SkinID` (`external_id`, `skin_catalog`).
2. **Bị động / Nội tại chính & Bị động kèm theo chiêu:**
   - Logic khởi tạo lúc **spawn và hồi sinh (`on_spawn`)**: ID buff/khiên, stack, thời lượng.
   - Điều kiện kích hoạt (`on_damage`, `on_kill`, `on_bullet_hit`, khi dùng chiêu, theo tick...), công thức chính xác (tỉ lệ %, cộng dồn tối đa, giảm hồi chiêu, hút máu, khiên, miễn dịch kết liễu / `death_floor`).
   - Liệt kê riêng **bị động ẩn đi kèm từng chiêu E, Space, R** (tăng tốc sau lướt, reset CD khi kết liễu, hồi % HP đã mất, miễn CC khi gồng...).
3. **Chi tiết từng kỹ năng (tách riêng Đánh thường, E, Space, R):**
   - `SkillID`, thông số (`CoolTime`, `MpCost`, `FlyRange`, `LifeTime`, `Range`, `Charges`).
   - Chuỗi gói tin trình diễn (`Ready: 1` tụ lực → `Ready: 0` phóng chiêu, `1583` `NotifySkillStop` khi ngắt/xong, `1572`/`1579` cooldown & `iCount`/`nCountCoolTime`, `1556`/`1564` `SceneItem` vs `AINpc`).
   - Cơ chế di chuyển (`clip_motion` dừng mép tường vs `blink_destination` vượt tường mỏng, dừng khi chạm địch), miễn khống chế (`cc_immune`), không thể chọn (`untargetable`), bất tử (`damage_immune`).
   - Vùng ảnh hưởng (`circle`, `cone`, `rect`, `strip`), kích thước chính xác, công thức sát thương, điều kiện `execute` (ngưỡng HP, xuyên khiên/miễn dmg), đẩy/kéo (`MoveType`), ngắt chiêu (`interrupt` khi bị CC/chết) và dọn state.

---

## Bước 2: Tạo `go_implementation.md`, Chia Nhỏ Đầu Mục & Triển khai Go chuẩn Engine

> [!TIP]
> **Quy trình chia nhỏ & recheck tiến độ (Bắt buộc):**
> Lập checklist 8 đầu mục ngay trong `go_implementation.md` (hoặc `update_steps`) và làm tuần tự từng mục — xong mục nào đánh dấu `[x]` và ghi note ngay:
> 1. `[ ]` Chỉ số cấu hình, Skin & Kiểm kê Assets (`e/index.json`, `tips.json`)
> 2. `[ ]` Đánh thường (School, FlyRange, đạn đặc biệt/tách/nảy)
> 3. `[ ]` Nội tại chính & `OnSpawnResult` (Spawn + Respawn)
> 4. `[ ]` Chiêu `E` (chức năng + bị động ẩn + assets)
> 5. `[ ]` Chiêu `Space` (chức năng + bị động ẩn + assets)
> 6. `[ ]` Chiêu `R` (chức năng + bị động ẩn + assets)
> 7. `[ ]` Logic phi chức năng (Lifecycle/CC/Chết/SlotSwap/`1583`/`lifeGen`/Va chạm mượt) & Bot AI
> 8. `[ ]` Dual-layer Test (`game` + `handler`) & **Recheck toàn bộ tiến độ 8/8 mục**

### 2.1. Đối chiếu chỉ số cấu hình trước khi code
- So sánh XML/Python (`TankTemplate` / `TankUpTemplate` / `SkillTemplate` / `BuffTemplate`) với `tank_stats.go`, `tank_skills.go`, `tank_config.go`, `skill_effect_data.go`, `buff_data.go`: HP, Công VL/NL, Giáp VL/NL, Xuyên VL/NL, Tốc chạy, Tốc bắn, Tầm bắn, MP, Hồi MP, `CoolTime`, `MpCost`, `FlyRange`, `AddVal`, `EffectType`, `TypeParam`, `PersistTime` (cả bản Base lẫn Skin).

### 2.2. Checklist Bẫy Hệ Thống Go ↔ Python (BẮT BUỘC KIỂM TRA ĐỦ 10 MỤC)
Trước khi viết xong bất kỳ file `server_game/game/<slug>.go` nào, đối chiếu từng mục sau với `actor_behavior.go`, `handler_battle.go`, `battle_aoe.go`, `battle_tick.go`, `buff_system.go`:

1. **Aim (`destX, destY` vs `ctx.TargetX, ctx.TargetY`):**
   - Trong `OnUseSkill(ctx, slotNo, targetID, destX, destY)`, **luôn dùng tham số `(destX, destY)`** (hoặc tìm `targetID` qua `ctx.Actors`), **TUYỆT ĐỐI KHÔNG đọc `ctx.TargetX/TargetY`** (chỉ có `OnBulletHit` mới được engine gán `TargetX/Y`).
   - Trong `OnTick` cho trụ/đệ/aura tự nhắm, **bắt buộc dùng `ctx.NearestEnemy(fromX, fromY, maxRange)`** trên `ctx.Actors`, không đọc `ctx.TargetX/Y`.
2. **Chữ ký `OnTakeDamage` (`isSkill` vs `ctx.Killed`):**
   - Chữ ký chuẩn là `OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool)`.
   - **TUYỆT ĐỐI KHÔNG đặt tên biến thứ 4 là `isKill`**. Khi cần biết phát đánh có hạ gục bản thân hay không, phải kiểm tra **`ctx.Killed`** (hoặc `!ctx.Rescued` khi xử lý cứu tử `BuffEffectRescue (58)`).
3. **Khởi tạo lúc Spawn & Hồi sinh (`SpawnResultBehavior`):**
   - Nếu tank có buff, khiên, aura hoặc charge khởi tạo lúc vào trận / hồi sinh, **bắt buộc implement `OnSpawnResult(ctx *ActorContext) ActionResult`** (đã được `handler_battle.go` gọi tự động ở cả `startBattle` lẫn `Respawns`).
   - Trong `OnSpawn(ctx)`, reset toàn bộ biến trạng thái nội bộ của struct (`eSecondUntilMS`, `rCount`, `lifeGen++`,...) về trạng thái sạch.
4. **Thứ tự & phạm vi xử lý ở `handler_battle.go` (`dispatchActionResult`):**
   - Kiểm tra điểm gọi thực tế của `OnUseSkill`, `OnTick`, `OnKill`, `OnTakeDamage`, `OnBulletHit` trong `handler_battle.go` xem toàn bộ trường trong `ActionResult` có được giữ qua `HasEffects()` và `dispatchActionResult` hay không.
   - Khi 1 chiêu vừa trả `Cooldowns`/`SlotSwaps` ban đầu vừa có thể kích hoạt `OnKill`/`OnAreaHit` làm thay đổi cooldown (ví dụ: kết liễu giảm/reset CD), **bắt buộc kiểm chứng bằng test tầng `handler`** để chắc chắn cooldown gốc không ghi đè mất kết quả `OnKill`/`OnAreaHit`.
5. **Vùng AOE, Sát thương bằng 0 & Kết liễu (`AreaHitEvent`):**
   - Mọi AOE chỉ dùng để đẩy, kéo, trói, câm lặng, đánh dấu mà **không gây sát thương**: bắt buộc đặt **`NoDamage: true`** (nếu không `ApplyAreaHit` có thể xử lý `DamageMult <= 0` sai).
   - Chiêu kết liễu dưới ngưỡng % HP (kể cả khi mục tiêu còn khiên/miễn dmg thông thường): dùng **`ExecuteMaxHPPct`**; chiêu tăng sát thương khi địch dưới ngưỡng % HP: dùng **`LowHPThreshold` + `LowHPBonusMult`**.
   - Chiêu có nhiều phân đoạn vùng (`multi-segment` / dash sweep): dùng chung `HitSet: map[uint32]bool{}` để không đánh trúng 1 mục tiêu nhiều lần trong 1 lần thi triển.
   - Chỉ kích hoạt phần thưởng "khi đánh trúng" (nối combo, hồi MP, giảm CD, hồi máu) bên trong callback `OnAreaHit(hitCount int)` khi **`hitCount > 0`** hoặc `OnBulletHit`, **không kích hoạt nếu chém trượt**.
6. **Phân biệt `ObjectKind` & Hủy hiệu ứng (`ObjectEvent`, `SkillEvent`, `SkillStopEvent`):**
   - `SceneItem` (bẫy, vòng cảnh báo, hộp quà, vùng đất, đạn cảnh) phải có **`ObjectKind: 4`** và **`DestroyOnExpire: true`** nếu cần client phát FX biến mất qua `1564 m_delVec` (tổng hợp kiểm chứng qua `ResolveObjectKind` và `e/index.json`).
   - `AINpc` (trụ Minion, ma con Bí Ngô, phân thân có HP/AI) phải có **`ObjectKind: 5`** (khớp `l/ainpc.json`), không để bị biến thành `kind=4`.
   - Mọi chiêu có pha gồng `SkillEvent{Ready: 1}` phải phát `SkillEvent{Ready: 0}` khi ra đòn (nếu client có entry `s:` trong `e/index.json`) và phát `SkillStops` (`1583`) khi kết thúc, thả sớm, bị CC ngắt hoặc chết.
7. **Cooldown, Charge & SlotSwap (`CooldownEvent`, `SlotSwapEvent`):**
   - Chiêu tích nhiều đạn (như R Quan Vũ, E Minion) phải truyền đủ `HasCount: true`, `Count`, `NextChargeMS` để đồng bộ `1572`/`1579`.
   - Khi đổi skin skill trên 1 slot nhưng **giữ nguyên hồi chiêu hiện có**, đặt **`PreserveCooldown: true`** (không gửi `CooldownMS: 0` vì `0` sẽ xóa sạch CD của slot).
   - Không đặt `CooldownEvent{CooldownMS: X}` đè lên `SlotSwapEvent` khác ID nếu làm client mất thanh chiêu đang recast, và kiểm tra `BypassMPCost`/`BypassCooldown` cho recast pha 2.
8. **Di chuyển, Va chạm tường & Đẩy/Kéo:**
   - Lướt/đẩy dừng mép tường (`clip_motion`) → dùng `ClipTankMotion`; nhảy/tốc biến vượt tường mỏng (`blink_destination`) → dùng `ClearTankLanding`; lướt xuyên hay dừng khi chạm địch → kiểm tra bằng `ctx.Actors`.
   - Kéo/đẩy (`PushTargets: true`) phải đảm bảo tương thích với `ClipTankMotion`, `WallSlamMissingPct`, `WallSlamBuff` và đồng bộ `BotNav`.
9. **Buff, Stack, `DamageReduce` & Tài nguyên / Mana:**
   - `BuffEvent.Stacks`: để `0` nếu muốn tự `+1` stack khi tái kích hoạt; đặt `>= 1` nếu muốn đặt cứng số stack. Gắn `CasterID` khi buff phát sinh từ tick/AOE cần dịch skin theo người tung.
   - Kiểm tra `EffectType` trong `buff_system.go` (`40/41/60` DoT, `44` giảm phép, `49` xuyên giáp, `58` rescue, `74` HP floor=1, `76` chuyển dmg thành heal...). Nếu chưa hỗ trợ đủ thì bổ sung vào `buff_system.go` hoặc ghi rõ `Thiếu/Xấp xỉ` trong bảng Parity.
   - Nếu chiêu có `DamageReducePct` khi gồng/tụ lực, phải gửi `ClearDamageReduce: true` khi thả sớm/hết giờ/bị ngắt.
   - Nếu tank không dùng Mana thường hoặc dùng tài nguyên riêng (Nộ, Kiếm Khí, tự hồi MP khác chuẩn), kiểm tra logic hồi `+5 MP/s` trong `handler_battle.go` (`battleTickLoop`) không làm lệch.
10. **Multi-stage `DelayedAction`, Hủy trạng thái khi CC/Chết & Bot AI:**
    - Mọi `DelayedAction` phải chụp và kiểm tra `generation` (`lifeGen` tăng khi chết/spawn/ngắt) để không nổ bù sau khi đã chết hoặc bị CC.
    - Kiểm tra dọn sạch trạng thái tạm (gồng, slot swap, biến hình, buff tạm, `1583`) ở cả `OnTakeDamage` (khi trúng CC / chết) lẫn `OnTick` (hết giờ / đang bị choáng-câm lặng).
    - Kiểm tra `bot_tank_kits.go` nếu Bot AI dùng tank này cần bổ sung bộ combo skill.

### 2.3. Kiểm kê Assets, Client `e/index.json` & Skin (`server/public/godot/a/`)
1. Quét tất cả file/key liên quan đến `<slug>` trong `server/public/godot/a/` (`e/bullet/`, `e/blow/`, `e/use/`, `e/buff/`, `e/item/`, `e/remove/`, `e/face/`, `l/t/`, `l/it/`, `s/f/`) và skin (`_pf01`, `_pf02`,...).
2. **Bắt buộc đối chiếu trực tiếp mọi `SkillID`, `BuffID`, `Object Template` dự định gửi với `server/public/godot/a/e/index.json` (và `l/ainpc.json`)**: không gửi `SkillEvent`/`ObjectEvent` bằng một ID không có trong manifest client (ví dụ phải gửi ID phát hình thực tế như `331203` thay vì `331201`).
3. Đối chiếu `server_game/game/skin_catalog.go` (`skinItemToExternal`, `skinEffectMaps`, `TranslateSkinNPC`, `TranslateSkinObject`) và `externals` trong `server/public/godot/a/index.json` để đảm bảo đủ 100% skin của tank không bị mất hiệu ứng chiêu hay NPC.
4. Lập bảng kiểm kê trong `go_implementation.md`: `Loại` | `Tên file / Key` | `Skill/Buff/Skin ID` | `Trạng thái (Đã dùng / Chưa dùng)` | `Ghi chú`.

---

## Bước 3: Kiểm chứng Dual-Layer (`game` + `handler`) BẮT BUỘC

Không bao giờ chỉ viết unit test rời trong `server_game/game/` rồi kết luận chiêu đúng 100%, vì nhiều bug chỉ lộ ra khi ghép qua `handler_battle.go` + `BattleState`.

1. **Unit test trong `server_game/game/<slug>_test.go`:**
   - Kiểm chứng từng chiêu (sát thương, `School`, ngưỡng HP/kết liễu, budget/cap, CC/cleanse, recast, va chạm tường, cooldown/MP, `TranslateSkin*`, `OnSpawnResult`).
2. **Integration test tầng Handler trong `server_game/handler/<slug>_dispatch_test.go` (Bắt buộc với chiêu có tương tác xuyên tầng):**
   - Gọi thực tế qua `WSConn.executeActorSkill` / `processTick` / `dispatchActionResult` trên `Room` + `BattleState` thật cho các kịch bản dễ gãy:
     - `OnKill` / `OnAreaHit` thay đổi cooldown hoặc slot swap (xác nhận không bị `Cooldowns` gốc đè lại).
     - `ExecuteMaxHPPct` xuyên giáp / `OnSpawnResult` chạy ở cả spawn lẫn respawn.
     - Trúng CC / chết (`Killed: true` vs `isSkill: true`) dọn đúng trạng thái và `1583`.
     - Recast / đổi slot có `PreserveCooldown` hoặc trừ tích đạn `1572`/`1579`.
3. **Chạy lệnh xác nhận không dùng cache:**
   - Chạy trong `server_game`:
     - `go build ./...`
     - `go test -count=1 ./...`
   - Bắt buộc tất cả package (`game`, `handler`, `protocol`) pass 100% sau chỉnh sửa cuối cùng.

---

## Bước 4: Cập nhật `tank_notes/README.md`

Sau khi hoàn thành mỗi tank, **thay thế đúng dòng của Tank ID đó** trong `tank_notes/README.md` (không chèn trùng dòng) với trạng thái trung thực (`Hoàn chỉnh` / `Còn xấp xỉ: ...` / `Đang sửa`), link tới `python_logic.md` và `go_implementation.md`.
