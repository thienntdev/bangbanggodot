---
name: go-python-parity-audit
description: >-
  Quy trình đối chiếu chi tiết logic giữa Python (BangBang_Offline) và Go (server_game)
  cho bất kỳ hệ thống, chế độ chơi, giao thức, hoặc tank nào, phát hiện sai lệch và đề xuất/sửa chuẩn.
  Kích hoạt khi người dùng yêu cầu check/so sánh/đối chiếu logic giữa Go và Python.
---

# Go vs Python Parity Audit Skill

Dùng skill này khi cần kiểm tra, so sánh và đồng bộ logic giữa **Python (`BangBang_Offline/server/`)** và **Go (`server_game/`)** (bao gồm cả dữ liệu hiển thị/gói tin với **Client `client_godot/`** và **`server/public/godot/a/`**).

> [!IMPORTANT]
> **Nguyên tắc & Luật Bắt Buộc Khi Audit:**
> 0. **Phạm vi Project (`BangBang_Offline` chỉ để tham khảo):** Server Python (`BangBang_Offline/`) **không thuộc runtime project của người dùng**, chỉ dùng làm tài liệu tham khảo logic/XML. **Tuyệt đối không sửa `BangBang_Offline/`** và không sửa `client_godot/` chỉ để tương thích riêng cho server Python; mọi bản sửa chỉ áp dụng cho project chính (`server_game/`, `client_godot/`, `tank_notes/`).
> 1. **Logic Python (Chức năng + Phi chức năng) & Ưu tiên Mô tả Chiêu:**
>    - Luôn đối chiếu đủ **3 nguồn**: **Python `*_actions.py`** (bao gồm cả **logic chức năng** kỹ năng lẫn **logic phi chức năng** đảm bảo game chạy đúng & mượt như lifecycle, `lifeGen`/`epoch`, `Ready: 1->0->1583`, `PreserveCooldown`, dọn `SlotSwap` khi chết/CC, va chạm mượt) | **Mô tả chiêu (`server/public/godot/a/i/tips.json`, `garage.json`, `SkillTemplate_table.xml` `szDesc`)** | **Go `server_game`**.
>    - **Nếu Mô tả Chiêu lệch so với Python → LÀM THEO MÔ TẢ CHIÊU.**
>    - **Số liệu lấy từ Mô tả Chiêu:** Các thông số số học (%, sát thương, thời lượng, phạm vi, CD, stack, hồi máu...) lấy theo **Mô tả Chiêu** (chỉ fallback sang XML/Python đối với thông số kỹ thuật ẩn mô tả không ghi).
>    - **Ngưỡng lệch ~50% → Tạm gác chuyển tank khác:** Nếu kết quả đối chiếu cho thấy tank lệch **~50% trở lên**, **tạm gác tank đó lại** (note rõ `Tạm gác (lệch ~XX%)` + bảng chênh lệch vào `tank_notes/`) và báo chuyển sang tank khác.
> 2. **Ghi FULL TEXT mô tả chiêu:** Khi lập bảng hoặc báo cáo cho người dùng, **bắt buộc trích dẫn đầy đủ nguyên văn** mô tả từ `server/public/godot/a/l/garage.json` (`skills[id]`) và `SkillTemplate_table.xml` (`szDesc`), tuyệt đối không tóm tắt hay cắt bớt.
> 3. **Soi kỹ cả Visual, Timing & Lifecycle:** Ngoài sát thương/phạm vi/CD, phải kiểm tra **thứ tự & thời điểm phát `SkillEvent` vs `SkillStops (1583)`**, cặp `Ready: 1 -> 0 -> 1583`, `HasCount/Count/NextChargeMS`, `mu sync.Mutex`, `epoch` guard trong `DelayedAction`, và xử lý ngắt (`interrupt` / CC / chết).
> 4. **Mọi `BuffID`, `SkillID`, `ObjectID` dạng số** khi ghi chú hoặc lập bảng phải mở ngoặc đơn `(...)` giải thích ý nghĩa ngay đằng sau (ví dụ: `331212 (Xuất huyết E2 Quan Vũ)`).
> 5. **Trung thực & Parity Score:** Nếu Go đang xấp xỉ (cửa sổ thời gian, thiếu xoay tia `514`, thiếu `1583` giữa các nhịp, hay chưa test tầng `handler`), **bắt buộc đánh dấu `Lệch / Xấp xỉ`** và chấm **Parity Score (`%`)** rõ ràng.
> 6. **Tự sửa theo Mô tả Chiêu & Python; Chia nhỏ đầu mục để không sót:**
>    - Nếu **Mô tả chiêu và code Python giống nhau**, hoặc **Mô tả chiêu khác Python nhưng có mô tả rõ ràng**: **tự động sửa luôn trong Go theo Mô tả chiêu + logic phi chức năng Python** (và đồng bộ `tank_notes/`) mà không cần chờ hỏi. Chỉ hỏi lại nếu bản thân Mô tả chiêu bị mơ hồ/thiếu thông số nghiêm trọng hoặc tank lệch **~50% trở lên** (khi đó tạm gác chuyển tank khác).
>    - Khi triển khai sửa/migrate, **chia nhỏ từng đầu mục** (`Chỉ số & Assets` → `Đánh thường` → `Nội tại/Spawn` → `E` → `Space` → `R` → `Phi chức năng & Bot AI` → `Test xuyên tầng`), làm xong mục nào note/đánh dấu `[x]` lại rồi **recheck tiến độ** cuối cùng.
> 7. **Ưu tiên tài liệu mô tả chiêu cho cả số liệu lẫn ràng buộc đặc biệt:** Các số liệu (%, dmg, thời lượng, phạm vi, CD) và quy định phụ (*không gây sát thương lên công trình*, *giảm X% sát thương lên công trình*, *không kích hoạt tán xạ/liên xạ*, *bị khống chế sẽ ngắt*, *không xuyên tường*...) trong `tips.json` / `garage.json` / `szDesc` luôn được **ưu tiên số 1** ngay cả khi Python khác hoặc bỏ sót.
> 8. **Không được để logic Go khác cả Mô tả chiêu lẫn Python:** Tuyệt đối không tự ý chế logic riêng hoặc giữ bản xấp xỉ sai lệch; mọi sai khác đều phải được sửa chuẩn (hoặc đánh dấu tạm gác nếu lệch ~50%).
> 9. **Bắt buộc sửa dứt điểm tới 100% (Cấm dừng ở 97–99%):** Khi tank dưới ngưỡng tạm gác (`< 50%`), **tuyệt đối không viện cớ ngại đụng tầng engine dùng chung (`ActorContext`, `BattleState`, `handler_battle.go`, `battle_aoe.go`, `buff_system.go`) hay bỏ sót edge-case/handler test để dừng ở 97–99%**. Mọi sai khác đã phát hiện ở cả tầng tank lẫn tầng engine/handler đều phải được sửa triệt để tới **100%**.

---

## Quy trình đối chiếu 5 bước

### Bước 1: Xác định phạm vi & tìm file đối ứng
1. Tìm toàn bộ file liên quan ở cả 4 phía:
   - **Python (tham chiếu gốc):** `BangBang_Offline/server/*.py` + XML `BangBang_Offline/data/xmlpack/*.xml`. **Bắt buộc truy và đọc hết toàn bộ class cha / mixin / module phụ được `import` trong `*_actions.py`** (ví dụ `kakashi_borrowing.py`, `melee_common.py`, `strange_actions.py`, `transform_actions.py`...).
   - **Go Logic & Engine:** `server_game/game/*.go` (`actor_behavior.go`, `battle_aoe.go`, `battle_tick.go`, `buff_system.go`, `skin_catalog.go`, `object_kind_data.go`, `bot_tank_kits.go`).
   - **Go Handler & Protocol (BẮT BUỘC ĐỌC):** `server_game/handler/handler_battle.go`, `server_game/protocol/messages.go`.
   - **Client & Assets (khi kiểm tra hình chiêu/skin/gói tin):** `client_godot/battle/*.gd`, `server/public/godot/a/e/index.json`, `l/ainpc.json`, `a/index.json`.
2. Liệt kê rõ các ID liên quan: `MsgID` (WebSocket), route HTTP (`*.php`), `TankID`, `SkillID`, `BuffID`, `ObjectID`, `ItemID`, `MapID`.

---

### Bước 2: Đối chiếu chi tiết theo 6 trục + Rà soát Bẫy Tích Hợp Engine

1. **Dữ liệu, Hệ sát thương, Mô tả chiêu & Chỉ số cấu hình:**
   - **Hệ sát thương:** Xác định đúng `physical` (`Attack` / `Pierce` / `Armor`) hay `energy` (`EnergyAtk` / `EnergyPen` / `EnergyDef`) hay `true` (chuẩn) cho đòn đánh thường và từng chiêu.
   - **Kiểm tra Mô tả Chiêu & Buff (`szDesc`, `szDesc2`, `szBuffDesc`, `garage.json`):** Đối chiếu trực tiếp mô tả tiếng Việt/gốc trong `SkillTemplate_table.xml`, `BuffTemplate_table.xml`, `server/public/godot/a/l/garage.json` (`skills[id]` mà client hiển thị) và `BangBang_Offline/data/bangbang.sqlite3` cùng với `*_actions.py`. Khi `*_actions.py` + `szDesc` khác với `EffectTemplate` / `garage.json` (ví dụ Space Triệu Vân `342301`), phải **ghi rõ sự khác biệt giữa các nguồn và trích dẫn FULL TEXT mô tả chiêu** (tuyệt đối không tóm tắt hay cắt bớt).
   - **Chỉ số cấu hình:** Đối chiếu XML gốc (`TankTemplate` / `TankUpTemplate` / `SkillTemplate` / `BuffTemplate`) với `tank_stats.go`, `tank_skills.go`, `skill_effect_data.go`, `buff_data.go` (HP, Công VL/NL, Giáp VL/NL, Xuyên VL/NL, Tốc chạy, Tốc bắn, Tầm bắn, MP, `CoolTime`, `MpCost`, `FlyRange`, `AddVal`, `EffectType`, `TypeParam`, `PersistTime`).
   - **Từng chiêu + Bị động chính + Bị động ẩn theo chiêu:** Công thức sát thương, ngưỡng HP (`LowHPThreshold` / `LowHPBonusMult`), kết liễu xuyên khiên (`ExecuteMaxHPPct` + kiểm tra miễn dịch kết liễu / `death_floor`), budget mỗi mục tiêu (`VolleyBudget`), hit deduplication (`HitSet`), hồi máu (`HealSelfMaxPct` / `HealSelfMissingPct`), khiên (`Refresh` vs `Stack`), chí mạng.
2. **Điều kiện thi triển, Tài nguyên & Thứ tự Thực thi ở `handler_battle.go`:**
   - **Mana / Tài nguyên:** Kiểm tra `MP`, `MPRecover`, `MpCost`, tài nguyên đặc biệt (Nộ, Kiếm Khí, hồi MP riêng) có bị cơ chế tự hồi `+5 MP/s` trong `handler_battle.go` làm sai lệch không.
   - **Kiểm tra Hook & `dispatchActionResult`:**
     - `OnUseSkill`: có đọc nhầm `ctx.TargetX/TargetY` thay vì `(destX, destY)` không? `OnTick` có đọc nhầm `ctx.TargetX/Y` thay vì `ctx.NearestEnemy(...)` không?
     - `OnTick`, `OnKill`, `OnTakeDamage`, `OnBulletHit` trong `handler_battle.go`: có trường nào trong `ActionResult` bị điều kiện lọc bỏ sót không? Có bị cộng **2 lần** (`MPGain`, `Heal*`, `Shields`) không?
     - **Thứ tự ghi đè Cooldown / SlotSwap:** Nếu 1 `ActionResult` trả `Cooldowns`/`SlotSwaps` đồng thời với `AreaHits` kích hoạt `OnKill`/`OnAreaHit`, kiểm tra xem cooldown gốc có bị áp đè sau `OnKill`/`OnAreaHit` không.
     - `OnAreaHit`: hiệu ứng thưởng (combo, hồi MP, giảm CD) có kiểm tra **`hitCount > 0`** thay vì chạy cả khi chém trượt không?
     - `PreserveCooldown` & `KeepServerCooldown` trên `SlotSwapEvent` (chiều swap sang chiêu phụ hiển thị `0 CD` như Bankai `339306` **bắt buộc** dùng `KeepServerCooldown: true` để không xóa CD gốc trên server, chiều trả về dùng `PreserveCooldown: true`), `HasCount`/`Count`/`NextChargeMS` trên `CooldownEvent`/`SlotSwapEvent`, `BypassMPCost`, `BypassCooldown`, `DamageReducePct` / `ClearDamageReduce`, và ngoại lệ cast trong lúc bị CC (`iUseInStun=1` ở `handler_battle.go#L74`).
     - **Đối chiếu từng `guard` đầu `cast()` trong Python & Bám mục tiêu sống:** Bắt buộc kiểm tra đủ mọi dòng `if ...: return []` ở `cast()` Python (bắt buộc `targetID != 0` với chiêu chỉ định mục tiêu, điều kiện `Airborne` / `has_buff` trên mục tiêu, cấm fallback sang tọa độ chuột đánh vào không khí); các đòn trì hoãn/nhiều nhịp (`_event` / `OnTick` / `DelayedAction`) phải cập nhật theo vị trí sống của mục tiêu (`position_at(now)` / `ctx.Actors`), và khi Python gọi `self.shoot(...)` (kể cả `raw=0`) thì Go phải dùng `FireEvent` thay vì `SkillEvent`.
     - **Kiểm tra sát thương giả, Non-tank & Vật phẩm (`Type == 1`):** Các `AreaHitEvent` chỉ gắn buff/debuff bắt buộc dùng `NoDamage: true` (tránh `DamageMult: 0.01` gây sát thương giả); kiểm tra phân biệt đơn vị không phải tank (`NonTankTarget` / `NonTankLifestealHalf`), công trình (`SkipStructures` / `StructureDmgMult` / `iBdArmor`), và vật phẩm map (`Type == 1`: chiêu kỹ năng `!Basic` mặc định **không** gây sát thương lên vật phẩm `Type == 1`, còn `NearestEnemy` / `AreaHit` chỉ nhắm tank/actor khi Python dùng `enemies()`, dùng `SkipNPCs: true` nếu cần).
     - **Kiểm tra Visual Crit & Đạn cường hóa (`HpDeltaEvent.Crit`, `Template`):** Với đòn đánh cường hóa / đánh lan có crit bắt buộc hoặc đổi hiệu ứng (VD: `ForceCrit`, Space đổi đạn), bắt buộc kiểm tra **đúng `Template` đạn/AOE** và cờ `Crit` trả ra trong `HpDeltaEvent` (gói `1605`) để client hiển thị đúng hiệu ứng chí mạng.
     - **Rà soát Core Engine & Hardcoded Globals (khi đụng công thức chung):** Nếu tank phụ thuộc vào crit, giáp/xuyên giáp, hút máu/hồi máu, CDR, cấp độ hay hồi sinh, đối chiếu trực tiếp `combat.go`, `battle_tick.go`, `battle_aoe.go`, `battle_build.go` với `combat_math.py`, `crystal_combat.py`, `battle_runtime.py`, `battle_levels.py`, `map_objects.py` (tránh sót hằng số hardcode lệch như base crit, `ArmorConstant`, cap CDR, `ApplyHealLocked`).
3. **Di chuyển, Va chạm & Địa hình:**
   - Đạn bay & Tốc độ bay skill: đối chiếu `iFlyRange`, `iLifeTime`, `fixed_destination` (`Speed = iFlyRange * 1000 / iLifeTime` hoặc `dist * 1000 / iLifeTime` khi `fixed_destination=True`), `LifeMS`, `Piercing`, `ThroughWalls`, `BulletWalls` vs `MoveWalls`, đạn bay xuyên địch tới đích mới nổ (`IgnoreActors: true` + `SegmentHitsWall` + `CheckProjectileBlockedLocked`).
   - Dịch chuyển: `ClipTankMotion` (dừng mép tường) vs `ClearTankLanding` (nhảy vượt tường mỏng), va chạm địch dọc đường lướt.
   - Đẩy/kéo (`PushTargets`): cắt theo `ClipTankMotion`, `WallSlamMissingPct`, `WallSlamBuff`, đồng bộ `bs.BotNav`.
4. **Vòng đời Buff, Trạng thái, `OnTakeDamage` & Dọn dẹp:**
   - `OnSpawnResult` (`SpawnResultBehavior`): kiểm tra buff/khiên/charge khởi tạo lúc **vào trận VÀ lúc hồi sinh (`Respawns`)**.
   - `OnTakeDamage`: kiểm tra **không đặt nhầm `isSkill` thành `isKill`**; phải phân biệt `Killed bool` (chết thật) với `Rescued bool` (`BuffEffectRescue (58)`) và `isSkill bool` (đòn kỹ năng). Với chiêu phản đòn, phải kiểm tra `DamageSchool` (`"energy"` vs `"physical"`), `!DamageReflected`, và đúng nguồn công kích (`AttackerAttack` vs chỉ số bản thân).
   - **Bẫy chết / ngắt giữa chừng (Lifecycle Edge-Cases — BẮT BUỘC CHECK):**
     - **Chết khi đang giữ `SlotSwap` / combo lần 2 (VD: E2 Quan Vũ, Hủy Space Iron Man):** `OnTakeDamage` (`ctx.Killed`) **bắt buộc** trả `SlotSwapEvent` về chiêu gốc kèm phần `Cooldowns` (`remCD`) còn lại để client không bị kẹt icon chiêu 2 và server không mất cooldown.
     - **Chết khi đang bật Aura/Channel có CD sau khi tắt (VD: Groot R, Panda Space):** Chỉ đặt `Cooldowns` khi aura/channel **thực sự đang bật** lúc chết (không đặt nhầm CD khi chết lúc chưa bật, và không bỏ sót CD khi chết lúc đang bật).
     - **Chết hoặc bị CC khi đang gồng (`readySkill`):** Chặn cast chiêu khác trong lúc `readySkill != 0`, tăng `castEpoch` hủy `DelayedAction`, và gửi `SkillStopEvent (1583)`.
     - **Chết khi khiên nội tại vỡ trên đòn chí mạng (VD: Iron Man):** Kiểm tra hiệu ứng nổ vỡ khiên có chạy trước khi `return` theo `ctx.Killed` không.
   - `ApplyBuff`: `Stacks: 0` (tăng +1 stack, **bắt buộc dùng cho buff cộng dồn nhiều lớp**) vs `Stacks >= 1` (ghi đè stack về 1); `CasterID` để dịch skin buff từ tick/AOE đúng người tung; các `EffectType` đặc thù (`40/41/60`, `44`, `49`, `58`, `74`, `76`...).
   - **Kiểm tra khoảng hở Aura / `OnTick` (`tick_interval <= buff_duration`):** Với mọi vùng/aura/trạng thái gia hạn buff theo chu kỳ (`OnTick`), bắt buộc đối chiếu chu kỳ `tick_interval` với `PersistTime` (`DurationMS`) của buff (tránh lỗi tick `1000ms` nhưng buff chỉ dài `300ms`) và kiểm tra phạm vi mục tiêu (`OnHitBuffs` vs `AllyBuffs`).
   - `DelayedAction`: mọi tầng lồng nhau có check `generation`/`epoch` khi chết hoặc bị ngắt chưa?
   - Hết giờ / CC / Chết: gỡ buff tạm, trả `SlotSwap`, xóa `SceneItem` (`DestroyOnExpire: true` -> `1564`), gửi `SkillStops` (`1583`), hỗ trợ xoay hướng `Msg 514` (nếu có).
5. **Giao thức mạng, ObjectKind & Client Visual (`client_godot/` + `e/index.json`):**
   - Wire format S→C / C→S (`1550`, `1556`, `1558`, `1559`, `1560`, `1564`, `1572`, `1579`, `1583`, `1585`, `1595`, `514`, `1510`) và JSON HTTP (`*.php`).
   - `ObjectEvent.ObjectKind`: kiểm tra `4` (`SceneItem`) vs `5` (`AINpc`) khớp `ResolveObjectKind` / `e/index.json` / `l/ainpc.json` (không bị đảo bit `(4<<26)` vs `(5<<26)`).
   - **Kiểm tra Manifest Client:** Mọi `SkillID` trong `SkillEvent` / `FireEvent` / `ObjectEvent` có thực sự tồn tại trong `server/public/godot/a/e/index.json` không? Đã gửi đủ cặp `Ready: 1` → `Ready: 0` → `1583` chưa?
6. **Assets, Âm thanh, Skin & Bot AI:**
   - **Kiểm kê Assets chi tiết theo từng chiêu:** Quét toàn bộ asset liên quan trong `server/public/godot/a/` (`e/bullet/`, `e/blow/`, `e/use/`, `e/buff/`, `e/item/`, `e/remove/`, `e/face/`, `l/t/`, `l/it/`, `s/f/`) và `a/e/index.json` (`skills`, `exhibits`, `buffs`, `items`, `show`, `shake`), ghi rõ cho từng chiêu: **asset nào được dùng, phát lúc nào (bắt đầu/tụ lực/bay/trúng/đáp/hết hạn), hiển thị trên ai (bản thân hay kẻ địch), và trạng thái đã dùng trong Go**.
   - Kiểm tra `skin_catalog.go` (`skinItemToExternal`, `skinEffectMaps`, `TranslateSkinNPC`, `TranslateSkinObject`), `a/index.json` (`externals`), `rejoinBattle`, bot/turret fires, và `garagex.json`.
   - Kiểm tra `bot_tank_kits.go` và `bot_tank_profiles.go` xem Bot AI dùng đúng bộ chiêu và **đúng BuffID của tank đó** chưa (tránh lỗi copy nhầm BuffID của tank khác).

---

### Bước 3: Lập bảng chênh lệch (Gap Report), Thông tin chung, Assets & Parity Score

Khi xuất báo cáo hoặc ghi vào `tank_notes/<tank_id>_<slug>/` (`python_logic.md` / `go_implementation.md`), **cấm viết bản rút gọn chỉ có checklist ngắn**; bắt buộc phải có đủ cả 4 phần sau mới được tính là hoàn tất:
1. **Thông tin chung & Chỉ số cấu hình:** `TankID`, Tên/Vai trò, Hệ sát thương (`physical`/`energy`), Hệ tài nguyên/MP, Bảng chỉ số gốc, Bảng mã `SkillID`/`BuffID`/`SceneItemID` (có giải thích trong ngoặc đơn), và Danh sách Skin.
2. **Bảng đối chiếu 3 nguồn** (cột **XML & Mô tả** và phần báo cáo cho người dùng **bắt buộc ghi FULL TEXT mô tả chiêu** từ `garage.json` / `SkillTemplate_table.xml`, không rút gọn):

| Hạng mục | Logic Python (`BangBang_Offline`) | XML & Mô tả (`szDesc` / `garage.json` — FULL TEXT) | Logic Go (`server_game`) | Mức độ lệch | Hướng xử lý |
| :--- | :--- | :--- | :--- | :--- | :--- |
| ... | ... | ... | ... | Khớp / Xấp xỉ / Thiếu / Sai | ... |

3. **Bảng kiểm kê Assets theo từng chiêu:** Liệt kê chi tiết từng chiêu (`Nội tại`, `Đánh thường`, `E`, `Space`, `R`): `Asset thực tế` | `Thời điểm phát` | `Hiển thị trên ai (bản thân / địch / điểm đáp)` | `Trạng thái trong Go`, kèm bảng Skin & Âm thanh (`s/f/*.mp3`).
4. **Đánh giá tỷ lệ chuẩn logic (Parity Score):** Chấm điểm `%` theo từng hạng mục (chỉ số, đánh thường, nội tại, từng chiêu `E`/`Space`/`R`, giao thức/skin/assets) và tính **tổng % chuẩn logic** để lượng hóa mức độ khớp.

---

### Bước 4: Quy tắc Chia nhỏ Đầu mục, Tạm gác (~50%) & Triển khai sửa lỗi

- **Quy tắc Tự sửa vs Tạm gác (~50%):**
  - Nếu tank lệch **~50% trở lên**: **tạm gác lại** (ghi `Tạm gác (lệch ~XX%)` vào `tank_notes/README.md` và `go_implementation.md`), chuyển sang tank tiếp theo.
  - Nếu dưới ngưỡng tạm gác: **tự sửa luôn trong Go theo Mô tả chiêu (`tips.json`/`garage.json`/`szDesc`) + logic phi chức năng Python** (ưu tiên Mô tả chiêu nếu có lệch với Python).
- **Chia nhỏ đầu mục & Recheck tiến độ khi triển khai sửa lỗi:**
  - Chia rõ checklist 8 đầu mục (`1. Chỉ số & Assets` → `2. Đánh thường` → `3. Nội tại/Spawn` → `4. E` → `5. Space` → `6. R` → `7. Phi chức năng & Bot AI` → `8. Dual-layer Test`). Làm xong mục nào đánh dấu `[x]` + ghi note ngay vào `go_implementation.md`, sau đó **recheck lại toàn bộ 8/8 mục** để đảm bảo không sót logic.
  - **Với mỗi chiêu (`Đánh thường`, `Nội tại`, `E`, `Space`, `R`), bắt buộc tách đủ 5 mục con để bám theo và không bỏ sót:**
    1. *Thông số & Hệ sát thương:* `% dmg`, `physical`/`energy`/`true`, tầm, `MP`, `CD`, quy định công trình (`SkipStructures`/`StructureDmgMult`).
    2. *Đủ `BuffID` & `SceneItemID`:* đối chiếu toàn bộ ID phát ra trong `*_actions.py` (kể cả buff phụ/hiệu ứng ngắn và `DestroyOnExpire`).
    3. *Timing, `OnTick` & `FireEvent` vs `SkillEvent`:* `ready` delay, `PreserveCooldown`/`KeepServerCooldown`, kiểm tra `tick_interval <= buff_duration`, bám vị trí sống của mục tiêu trong `OnTick`, phân biệt đúng `self.shoot(...)` (`FireEvent`) vs `_skill_event(...)` (`SkillEvent`), và đối chiếu `iFlyRange` / `iLifeTime` / `fixed_destination` (`Speed`, `LifeMS`) cho mọi đạn skill.
    4. *Cơ chế đặc biệt, `cast()` guards & Ngắt/Chết:* đối chiếu đủ mọi `if ...: return []` ở `cast()` Python (`targetID`, `Airborne`, `has_buff`), copy chiêu, phá tàng hình, dừng khi chạm địch đầu tiên, cứu tử qua `BattleState` thật (`checkDeathRescueLocked`).
    5. *Test xuyên tầng:* viết case `*_dispatch_test.go` kiểm chứng đúng cơ chế của chiêu đó.
  - Sửa đúng phần chênh lệch ở `server_game` (ưu tiên tái sử dụng helper sẵn có như `ClipTankMotion`, `ClearTankLanding`, `ApplyBuff`, `HealMaxHPPct`, `HealMissingHPPct`, `Cleanse`, `NearestEnemy`, `ResolveObjectKind`).
  - Khi lỗi nằm ở tầng chung (`handler_battle.go`, `battle_aoe.go`, `battle_tick.go`, `buff_system.go`, `skin_catalog.go`), kiểm tra tác động lên các tank khác đang dùng chung cơ chế.
  - Đồng bộ kết quả và Parity Score vào `tank_notes/<tank_id>_<slug>/go_implementation.md` (và `tank_notes/README.md`).

---

### Bước 5: Xác nhận (Verification) — Không dùng cache

1. **Test xuyên tầng:** Nếu sửa hành vi gắn với `handler_battle.go`, `OnKill`, `OnSpawnResult`, `ExecuteMaxHPPct`, cooldown/slot swap hoặc skin dispatch, **bắt buộc có test tầng `handler` (`WSConn.executeActorSkill` / `processTick` / `BattleState`)** bên cạnh unit test trong `game`. Test tầng `handler` phải kiểm tra **đủ từng cơ chế tương tác engine cốt lõi của tank đó** (cứu tử/miễn tử qua `BattleState` thật, aura `AllyBuffs`, sao chép/biến hình, v.v.), không chỉ test 1 chiêu tượng trưng.
2. Chạy trong `server_game`:
   - `go build ./...`
   - `go test -count=1 ./...`
3. Chỉ báo pass khi toàn bộ package đều exit 0 ở lần chạy sau chỉnh sửa cuối cùng; báo cáo chính xác đường dẫn file (`file://`), tên hàm, thông số thực tế đã đọc và phạm vi test đã chạy.
