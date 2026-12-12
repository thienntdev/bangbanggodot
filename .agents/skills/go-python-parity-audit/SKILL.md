---
name: go-python-parity-audit
description: >-
  Quy trình đối chiếu chi tiết logic giữa Python (BangBang_Offline) và Go (server_game)
  cho bất kỳ hệ thống, chế độ chơi, giao thức, hoặc tank nào, phát hiện sai lệch và đề xuất/sửa chuẩn.
  Kích hoạt khi người dùng yêu cầu check/so sánh/đối chiếu logic giữa Go và Python.
---

# Go vs Python Parity Audit Skill

Dùng skill này để đối chiếu và đồng bộ logic giữa **Python (`BangBang_Offline/server/`)**, **XML/Mô tả chiêu**, **Go (`server_game/`)**, và **Client (`client_godot/`, `server/public/godot/a/`)**.

> [!IMPORTANT]
> **Nguyên tắc Cứng & Cổng Chống Báo 100% Ảo (Evidence Gates):**
> 0. **Phạm vi Project:** `BangBang_Offline/` chỉ để tham khảo, **tuyệt đối không sửa `BangBang_Offline/`** và không sửa `client_godot/` chỉ để tương thích riêng cho Python.
> 1. **Ưu tiên 3 nguồn & FULL TEXT:** Đối chiếu `*_actions.py` (cả chức năng lẫn phi chức năng + **toàn bộ class cha/mixin/import**) | **Mô tả chiêu (`tips.json`, `garage.json` cả mô tả ngắn & dài, `SkillTemplate` `szDesc`, `EffectTemplate`, `BuffTemplate`)** | **Go (`server_game/`)**.
>    - **Nếu Mô tả chiêu / XML khác Python → LÀM THEO MÔ TẢ CHIÊU / XML.** Số liệu & ràng buộc phụ (*cấm đánh công trình*, *giảm X% lên công trình*, *hướng lùi `nEffectValD=4`*, *bị CC ngắt*...) ưu tiên **Mô tả chiêu / XML** số 1.
>    - Khi báo cáo hoặc ghi `tank_notes/`, **bắt buộc trích nguyên văn FULL TEXT** từ `garage.json` (`skills[id]`) và `SkillTemplate` (`szDesc`), cấm cắt/tóm tắt; mọi `BuffID`/`SkillID`/`ObjectID` số phải mở ngoặc `(...)` giải thích nghĩa.
> 2. **Ngưỡng `~50%` vs Dứt điểm `100%`:** Lệch `>= 50%` → ghi `Tạm gác (lệch ~XX%)` vào `tank_notes/README.md` + `AUDIT_LIST.md` và chuyển tank khác. Lệch `< 50%` → **cấm dừng ở 97–99%**; phải sửa dứt điểm cả ở tầng tank lẫn tầng engine dùng chung (`handler_battle.go`, `room.go`, `battle_tick.go`, `battle_aoe.go`, `buff_system.go`).
> 3. **Cổng Cấm Chấm `100%` Sai (4 bắt buộc trước khi được ghi `Parity: 100%`):**
>    - **Gate A — Bảng Trace 1-đối-1:** Từng hàm/nhánh trong `*_actions.py` (`cast`, `_flight`, `_event`, `interrupt`, `damage`, `cleanse`) và từng thông số XML (`nEffectVal*`, `nBuildingAmend`, `iUseInStun`, `iReadyTime`, `iFlyRange`, `iLifeTime`, `iRange1`) phải map sang đích danh `file:line` trong Go. Nếu Go dùng bản xấp xỉ/gộp nhịp (VD: nổ `t=0` thay vì quét `20ms`, gán thẳng điểm cuối thay vì `GetMemberPosAt`), **bắt buộc đánh dấu `Lệch / Xấp xỉ`**.
>    - **Gate B — Chống bẫy cộng hưởng Engine:** Kiểm tra công thức thực tế trong `CalculateDamage` / `battle_aoe.go` / `battle_tick.go` — không đặt nhầm cả `DamageMult: 2.0` lẫn `ForceCrit: true` (thành `4x`); mọi nội tại/hiệu ứng (`InverseArmor`, `Lifesteal`, `NoDamage`) phải kiểm tra trên **cả player lẫn NPC/công trình**.
>    - **Gate C — Test Hành Vi Thật & Phủ Định (Anti-Shortcut Tests):** Cấm chỉ viết test kiểm tra struct flags. Bắt buộc có:
>      1) Test đi qua `BattleState` / `CalculateDamage` thật kiểm tra **số HP mất thực tế**.
>      2) Test thời gian & vị trí cho mọi chiêu lướt/đa nhịp/`_event`: ở tick đầu địch ở cuối đường **chưa** mất máu; bấm skill giữa đường phải dùng `GetMemberPosAt` đánh đúng quanh vị trí sống (không nhảy ra điểm cuối); bị CC/hủy giữa đường thì phần sau **không** chạy.
>    - **Gate D — Reviewer Độc Lập:** Sau khi sửa và chạy `go test -count=1 ./...` pass, phải dùng subagent `research` đối chiếu ngược `*_actions.py` + XML + `garage.json` với diff Go + `handler_battle.go`; chỉ ghi `Parity: 100%` khi Reviewer xác nhận không còn sai lệch.

---

## Quy trình 5 bước

### Bước 1: Xác định phạm vi & đọc đủ 4 phía
1. **Python & XML:** `BangBang_Offline/server/*_actions.py` (+ mọi class cha/mixin được import) + `BangBang_Offline/data/xmlpack/{Tank,TankUp,Skill,Effect,Buff}Template_table.xml`.
2. **Mô tả & Client:** `server/public/godot/a/l/garage.json`, `tips.json`, `a/e/index.json`, `l/ainpc.json`, `client_godot/battle/*.gd` (`skill_cast.gd`, `battle_state.gd`, `battle_fx.gd`).
3. **Go Logic & Engine:** `server_game/game/*.go` (`actor_behavior.go`, `room.go`, `battle_aoe.go`, `battle_tick.go`, `buff_system.go`, `skin_catalog.go`, `object_kind_data.go`, `bot_tank_kits.go`).
4. **Go Handler & Protocol:** `server_game/handler/handler_battle.go`, `ws_handler.go`, `server_game/protocol/messages.go`.
5. Liệt kê toàn bộ ID: `TankID`, `SkillID`, `BuffID`, `ObjectID`, `ItemID`, `MsgID`.

---

### Bước 2: Đối chiếu 6 trục + Bẫy Engine

1. **Hệ sát thương, Thông số XML & Công thức Engine (`combat.go`, `battle_aoe.go`, `battle_tick.go`):**
   - Phân biệt `physical` / `energy` / `true`. Kiểm tra `HP`, `Attack`/`EnergyAtk`, `Armor`/`EnergyDef`, `Pierce`/`EnergyPen`, `MoveSpeed`, `FireRateMS`, `Range`, `MP`, `CoolTime`, `MpCost`, `FlyRange`, `LifeTime`, `PersistTime`.
   - Đối chiếu cả **mô tả ngắn** (`szDesc2` / `garage[1]`), **mô tả dài** (`szDesc` / `garage[2]`), và **XML `EffectTemplate`** (`nEffectValD`: hướng lùi ngược/tiến, `nBuildingAmend`: hệ số công trình, `nFlag`).
   - Kiểm tra công thức ẩn: `InverseArmor` (trên cả player & NPC), `LowHPThreshold`/`LowHPBonusMult`, `ExecuteMaxHPPct` + miễn kết liễu/`death_floor`, `VolleyBudget`, `HitSet`, `HealMaxHPPct`/`HealMissingHPPct`, khiên (`Refresh` vs `Stack`), `ForceCrit` + `DamageMult` (tránh nhân đôi), `HpDeltaEvent.Crit` (`1605`).

2. **Điều kiện `cast()`, Tài nguyên & `handler_battle.go`:**
   - Đối chiếu mọi `if ...: return []` đầu `cast()` Python (cấm cast không mục tiêu, điều kiện `Airborne`/`has_buff`, `start == dest`, `slotOnCD`, `iUseInStun=1`).
   - `OnUseSkill` đọc `(destX, destY)` (không nhầm `ctx.TargetX/Y`); `OnTick` dùng `ctx.NearestEnemy` + cập nhật theo vị trí sống `GetMemberPosAt` / `ctx.Actors`.
   - Nếu Python gọi `self.shoot(...)` (kể cả `raw=0`) → Go dùng `FireEvent` (không dùng `SkillEvent`).
   - Kiểm tra `AreaHit` chỉ gắn buff phải bật `NoDamage: true`; `OnAreaHit` thưởng chỉ chạy khi `hitCount > 0`; không cộng/trừ 2 lần `MPGain`/`Heal`/`Shields` trong `OnKill`/`OnTakeDamage`/`OnBulletHit`; không để cooldown/SlotSwap gốc ghi đè sau `OnKill`/`OnAreaHit`.
   - `SlotSwapEvent`: chiều phụ `0 CD` dùng `KeepServerCooldown: true`, chiều trả về dùng `PreserveCooldown: true`; charge dùng `HasCount`/`Count`/`NextChargeMS`.
   - Phân biệt Non-tank (`NonTankLifestealHalf`), công trình (`SkipStructures`/`StructureDmgMult`), vật phẩm map (`Type == 1` không ăn sát thương từ `!Basic`), và `enemies()` vs `SkipNPCs`.

3. **Di chuyển, Va chạm & Địa hình:**
   - Đạn bay (`Speed = iFlyRange * 1000 / iLifeTime` hoặc `dist * 1000 / iLifeTime` khi `fixed_destination=True`), `BulletWalls` vs `MoveWalls` (`-1` vs `-2` nước tĩnh vs nước động), `IgnoreActors`, `Piercing`, `ThroughWalls`.
   - **Lướt / Kéo / Đẩy (`MoveType: 3`):** Dùng `SetMemberMotion` / `GetMemberPosAt` để giữ tọa độ nội suy sống dọc đường bay (không teleport `MemberPositions` về đích trước khi bay xong); quét va chạm dọc đường theo đúng nhịp Python (`20ms` `DelayedAction` hoặc `DashImpacts`); `ClipTankMotion` vs `ClearTankLanding`; đẩy có `WallSlamMissingPct`/`WallSlamBuff` + `BotNav`.

4. **Vòng đời Buff, Trạng thái, `OnTakeDamage` & Ngắt/Chết:**
   - `OnSpawnResult`: chạy cả lúc **vào trận VÀ hồi sinh (`Respawns`)**.
   - `OnTakeDamage`: phân biệt `Killed` vs `Rescued` (`BuffEffectRescue (58)`) vs `isSkill`, kiểm tra `DamageSchool`, `!DamageReflected`, đúng nguồn công kích.
   - **4 bẫy lifecycle bắt buộc check:**
     1) Chết khi đang giữ `SlotSwap`/combo lần 2 → trả `SlotSwapEvent` về chiêu gốc + `remCD`.
     2) Chết khi đang bật Aura/Channel có CD sau khi tắt → chỉ đặt CD nếu đang bật.
     3) Chết/CC lúc đang gồng (`readySkill`) → tăng `epoch` hủy `DelayedAction` + phát `SkillStops (1583)`.
     4) Chết khi vỡ khiên nội tại trên đòn chí mạng → hiệu ứng nổ vỡ khiên vẫn chạy trước `Killed`.
   - `ApplyBuff`: `Stacks: 0` cho buff cộng dồn (+1/lần), `Stacks >= 1` để ghi đè; `CasterID` đúng để dịch skin buff; mọi vùng/aura `OnTick` đảm bảo `tick_interval <= buff_duration`.
   - Mọi `DelayedAction` lồng nhau đều phải check `epoch`/`gen`; dọn `SceneItem` bằng `DestroyOnExpire: true` (`1564`), hỗ trợ `Msg 514` nếu có.

5. **Giao thức & Client (`client_godot/` + `a/e/index.json`):**
   - Kiểm tra cặp `Ready: 1 -> 0 -> 1583`, `ObjectKind` (`4` `SceneItem` vs `5` `AINpc` theo `ResolveObjectKind`/`ainpc.json`), và sự tồn tại thực tế của mọi `SkillID`/`BuffID`/`ItemID` trong `a/e/index.json`.

6. **Assets, Âm thanh, Skin & Bot AI:**
   - Quét toàn bộ `a/e/` (`bullet/`, `blow/`, `use/`, `buff/`, `item/`, `remove/`, `face/`, `l/t/`, `s/f/`) theo từng chiêu (`Nội tại`, `Đánh thường`, `E`, `Space`, `R`).
   - Kiểm tra `skin_catalog.go` (`skinItemToExternal`, `skinEffectMaps`, `TranslateSkinNPC`, `TranslateSkinObject`), `rejoinBattle`, `bot_tank_kits.go` & `bot_tank_profiles.go` (không dùng nhầm BuffID tank khác).

---

### Bước 3: Lập báo cáo `tank_notes/<tank_id>_<slug>/go_implementation.md`
Cấm viết bản rút gọn; phải đủ **4 phần**:
1. **Thông tin chung & Chỉ số cấu hình** (bảng chỉ số gốc, ID giải thích trong `(...)`, danh sách Skin).
2. **Bảng đối chiếu 3 nguồn + Gate A trace** (cột Mô tả trích **FULL TEXT** từ `garage.json` & `SkillTemplate`).
3. **Bảng kiểm kê Assets, Skin & Âm thanh theo từng chiêu** (`Asset` | `Thời điểm phát` | `Hiển thị trên ai` | `Trạng thái trong Go`).
4. **Checklist 8 đầu mục & Parity Score (`%`)** theo từng hạng mục + tổng `%`.

---

### Bước 4: Quy trình Triển khai & Kiểm soát 8 đầu mục
- Nếu lệch `>= 50%`: đánh dấu `[~] Tạm gác (lệch ~XX%)` vào `tank_notes/README.md` + `AUDIT_LIST.md`, dừng và chuyển tank kế tiếp.
- Nếu `< 50%`: tách rõ **8 đầu mục** (`1. Chỉ số & Assets` → `2. Đánh thường` → `3. Nội tại/Spawn` → `4. E` → `5. Space` → `6. R` → `7. Phi chức năng & Bot AI` → `8. Dual-layer Test`). Mỗi chiêu check đủ 5 lớp: *Thông số/Công trình → Đủ IDs → Timing/`OnTick`/`Fire` vs `Skill` → `cast()` guards/Ngắt/Chết → Test xuyên tầng*.
- Nếu sửa engine dùng chung (`handler_battle.go`, `room.go`, `battle_tick.go`, `battle_aoe.go`, `buff_system.go`), kiểm tra ảnh hưởng lên các tank khác.

---

### Bước 5: Xác nhận (Verification) & Reviewer Độc Lập
1. Bắt buộc có cả unit test (`server_game/game/*_test.go`) lẫn dispatch test (`server_game/handler/*_dispatch_test.go` qua `WSConn.executeActorSkill` / `BattleState`), thỏa mãn **Gate C** (số damage thật + test thời gian/vị trí sống/ngắt giữa chừng).
2. Chạy trong `server_game` (sau chỉnh sửa cuối):
   - `go build ./...`
   - `go test -count=1 ./...`
3. Chạy **Gate D**: dùng subagent `research` rà lại chéo Go vừa sửa với Python + XML + `garage.json` trước khi cập nhật `AUDIT_LIST.md` = `Parity: 100%`. Báo cáo chỉ nêu đúng file, hàm, thông số và kết quả test đã quan sát trực tiếp.
