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
> **Nguyên tắc Audit Chuẩn ("Logic giống Python — Chỉ số giống XML") & Trung Thực:**
> - **Nguồn chuẩn đối chiếu:** **Logic/cơ chế** đối chiếu theo **Python (`*_actions.py`)**; **chỉ số/hệ số/thời lượng/phạm vi** đối chiếu theo **XML (`BangBang_Offline/data/xmlpack/*.xml` / `bangbang.sqlite3`)**. Khi Python, XML và mô tả chiêu (`szDesc`/`szDesc2`/`szBuffDesc`) khác nhau, phải tách rõ 3 cột (**Python** | **XML & Mô tả** | **Go**) để xử lý chính xác.
> - **Chỉ kết luận dựa trên code & file manifest thực tế đã đọc**, tuyệt đối không suy đoán từ tên biến hay unit test rời.
> - **Mọi `BuffID`, `SkillID`, `ObjectID` dạng số** khi ghi chú hoặc lập bảng đối chiếu phải mở ngoặc đơn `(...)` giải thích ý nghĩa ngay đằng sau (ví dụ: `331212 (Xuất huyết E2 Quan Vũ)`).
> - Nếu Go đang dùng cơ chế xấp xỉ (như cửa sổ thời gian thay cho kiểm tra trực tiếp, thiếu xoay tia `514`, hay chỉ test ở tầng `game` chưa qua `handler`), **bắt buộc đánh dấu là `Lệch / Xấp xỉ`** thay vì `Khớp`.

---

## Quy trình đối chiếu 5 bước

### Bước 1: Xác định phạm vi & tìm file đối ứng
1. Tìm toàn bộ file liên quan ở cả 4 phía:
   - **Python (tham chiếu gốc):** `BangBang_Offline/server/*.py` + XML `BangBang_Offline/data/xmlpack/*.xml`.
   - **Go Logic & Engine:** `server_game/game/*.go` (`actor_behavior.go`, `battle_aoe.go`, `battle_tick.go`, `buff_system.go`, `skin_catalog.go`, `object_kind_data.go`, `bot_tank_kits.go`).
   - **Go Handler & Protocol (BẮT BUỘC ĐỌC):** `server_game/handler/handler_battle.go`, `server_game/protocol/messages.go`.
   - **Client & Assets (khi kiểm tra hình chiêu/skin/gói tin):** `client_godot/battle/*.gd`, `server/public/godot/a/e/index.json`, `l/ainpc.json`, `a/index.json`.
2. Liệt kê rõ các ID liên quan: `MsgID` (WebSocket), route HTTP (`*.php`), `TankID`, `SkillID`, `BuffID`, `ObjectID`, `ItemID`, `MapID`.

---

### Bước 2: Đối chiếu chi tiết theo 6 trục + Rà soát Bẫy Tích Hợp Engine

1. **Dữ liệu, Hệ sát thương, Mô tả chiêu & Chỉ số cấu hình:**
   - **Hệ sát thương:** Xác định đúng `physical` (`Attack` / `Pierce` / `Armor`) hay `energy` (`EnergyAtk` / `EnergyPen` / `EnergyDef`) hay `true` (chuẩn) cho đòn đánh thường và từng chiêu.
   - **Kiểm tra Mô tả Chiêu & Buff (`szDesc`, `szDesc2`, `szBuffDesc`):** Đối chiếu trực tiếp mô tả tiếng Việt/gốc trong `SkillTemplate_table.xml`, `BuffTemplate_table.xml` và `BangBang_Offline/data/bangbang.sqlite3` (`client_SkillTemplate_table`, `client_BuffTemplate_table`) cùng với `*_actions.py`. Khi `*_actions.py` + `szDesc` khác với `EffectTemplate` cũ còn sót lại (ví dụ các skill đã rework/rebalance như Space Triệu Vân `342301`), phải **ghi rõ sự khác biệt giữa 3 nguồn (Python / Mô tả skill / EffectTemplate)** để không port nhầm dữ liệu cũ.
   - **Chỉ số cấu hình:** Đối chiếu XML gốc (`TankTemplate` / `TankUpTemplate` / `SkillTemplate` / `BuffTemplate`) với `tank_stats.go`, `tank_skills.go`, `skill_effect_data.go`, `buff_data.go` (HP, Công VL/NL, Giáp VL/NL, Xuyên VL/NL, Tốc chạy, Tốc bắn, Tầm bắn, MP, `CoolTime`, `MpCost`, `FlyRange`, `AddVal`, `EffectType`, `TypeParam`, `PersistTime`).
   - **Từng chiêu + Bị động chính + Bị động ẩn theo chiêu:** Công thức sát thương, ngưỡng HP (`LowHPThreshold` / `LowHPBonusMult`), kết liễu xuyên khiên (`ExecuteMaxHPPct` + kiểm tra miễn dịch kết liễu / `death_floor`), budget mỗi mục tiêu (`VolleyBudget`), hit deduplication (`HitSet`), hồi máu (`HealSelfMaxPct` / `HealSelfMissingPct`), khiên (`Refresh` vs `Stack`), chí mạng.
2. **Điều kiện thi triển, Tài nguyên & Thứ tự Thực thi ở `handler_battle.go`:**
   - **Mana / Tài nguyên:** Kiểm tra `MP`, `MPRecover`, `MpCost`, tài nguyên đặc biệt (Nộ, Kiếm Khí, hồi MP riêng) có bị cơ chế tự hồi `+5 MP/s` trong `handler_battle.go` làm sai lệch không.
   - **Kiểm tra Hook & `dispatchActionResult`:**
     - `OnUseSkill`: có đọc nhầm `ctx.TargetX/TargetY` thay vì `(destX, destY)` không? `OnTick` có đọc nhầm `ctx.TargetX/Y` thay vì `ctx.NearestEnemy(...)` không?
     - `OnTick`, `OnKill`, `OnTakeDamage`, `OnBulletHit` trong `handler_battle.go`: có trường nào trong `ActionResult` bị điều kiện lọc bỏ sót không? Có bị cộng **2 lần** (`MPGain`, `Heal*`, `Shields`) không?
     - **Thứ tự ghi đè Cooldown / SlotSwap:** Nếu 1 `ActionResult` trả `Cooldowns`/`SlotSwaps` đồng thời với `AreaHits` kích hoạt `OnKill`/`OnAreaHit`, kiểm tra xem cooldown gốc có bị áp đè sau `OnKill`/`OnAreaHit` không.
     - `OnAreaHit`: hiệu ứng thưởng (combo, hồi MP, giảm CD) có kiểm tra **`hitCount > 0`** thay vì chạy cả khi chém trượt không?
     - `PreserveCooldown` trên `SlotSwapEvent`, `HasCount`/`Count`/`NextChargeMS` trên `CooldownEvent`/`SlotSwapEvent`, `BypassMPCost`, `BypassCooldown`, `DamageReducePct` / `ClearDamageReduce`.
3. **Di chuyển, Va chạm & Địa hình:**
   - Đạn bay: `FlyRange`, `Speed`, `Piercing`, `ThroughWalls`, `BulletWalls` vs `MoveWalls`.
   - Dịch chuyển: `ClipTankMotion` (dừng mép tường) vs `ClearTankLanding` (nhảy vượt tường mỏng), va chạm địch dọc đường lướt.
   - Đẩy/kéo (`PushTargets`): cắt theo `ClipTankMotion`, `WallSlamMissingPct`, `WallSlamBuff`, đồng bộ `bs.BotNav`.
4. **Vòng đời Buff, Trạng thái, `OnTakeDamage` & Dọn dẹp:**
   - `OnSpawnResult` (`SpawnResultBehavior`): kiểm tra buff/khiên/charge khởi tạo lúc **vào trận VÀ lúc hồi sinh (`Respawns`)**.
   - `OnTakeDamage`: kiểm tra **không đặt nhầm `isSkill` thành `isKill`**; phải phân biệt `Killed bool` (chết thật) với `Rescued bool` (`BuffEffectRescue (58)`) và `isSkill bool` (đòn kỹ năng).
   - `ApplyBuff`: `Stacks: 0` (tăng +1 stack) vs `Stacks >= 1` (ghi đè stack); `CasterID` để dịch skin buff từ tick/AOE đúng người tung; các `EffectType` đặc thù (`40/41/60`, `44`, `49`, `58`, `74`, `76`...).
   - `DelayedAction`: mọi tầng lồng nhau có check `generation`/`epoch` khi chết hoặc bị ngắt chưa?
   - Hết giờ / CC / Chết: gỡ buff tạm, trả `SlotSwap`, xóa `SceneItem` (`DestroyOnExpire: true` -> `1564`), gửi `SkillStops` (`1583`), hỗ trợ xoay hướng `Msg 514` (nếu có).
5. **Giao thức mạng, ObjectKind & Client Visual (`client_godot/` + `e/index.json`):**
   - Wire format S→C / C→S (`1550`, `1556`, `1558`, `1559`, `1560`, `1564`, `1572`, `1579`, `1583`, `1585`, `1595`, `514`, `1510`) và JSON HTTP (`*.php`).
   - `ObjectEvent.ObjectKind`: kiểm tra `4` (`SceneItem`) vs `5` (`AINpc`) khớp `ResolveObjectKind` / `e/index.json` / `l/ainpc.json` (không bị đảo bit `(4<<26)` vs `(5<<26)`).
   - **Kiểm tra Manifest Client:** Mọi `SkillID` trong `SkillEvent` / `FireEvent` / `ObjectEvent` có thực sự tồn tại trong `server/public/godot/a/e/index.json` không? Đã gửi đủ cặp `Ready: 1` → `Ready: 0` → `1583` chưa?
6. **Skin & Bot AI:**
   - Kiểm tra `skin_catalog.go` (`skinItemToExternal`, `skinEffectMaps`, `TranslateSkinNPC`, `TranslateSkinObject`), `a/index.json` (`externals`), `rejoinBattle`, bot/turret fires, và `garagex.json`.
   - Kiểm tra `bot_tank_kits.go` xem Bot AI dùng đúng bộ chiêu chưa.

---

### Bước 3: Lập bảng chênh lệch (Gap Report)

Trình bày rõ ràng theo bảng:

| Hạng mục | Logic Python (`BangBang_Offline`) | Logic Go (`server_game`) | Mức độ lệch | Hướng xử lý |
| :--- | :--- | :--- | :--- | :--- |
| ... | ... | ... | Khớp / Xấp xỉ / Thiếu / Sai | ... |

*(Nếu là audit một Tank, đồng bộ kết quả vào `tank_notes/<tank_id>_<slug>/go_implementation.md` theo skill `tank-porting-notes`.)*

---

### Bước 4: Triển khai sửa lỗi (nếu được yêu cầu)

- Sửa đúng phần chênh lệch ở `server_game` (ưu tiên tái sử dụng helper sẵn có như `ClipTankMotion`, `ClearTankLanding`, `ApplyBuff`, `HealMaxHPPct`, `HealMissingHPPct`, `Cleanse`, `NearestEnemy`, `ResolveObjectKind`).
- Khi lỗi nằm ở tầng chung (`handler_battle.go`, `battle_aoe.go`, `battle_tick.go`, `buff_system.go`, `skin_catalog.go`), kiểm tra tác động lên các tank khác đang dùng chung cơ chế.

---

### Bước 5: Xác nhận (Verification) — Không dùng cache

1. **Test xuyên tầng:** Nếu sửa hành vi gắn với `handler_battle.go`, `OnKill`, `OnSpawnResult`, `ExecuteMaxHPPct`, cooldown/slot swap hoặc skin dispatch, **bắt buộc có test tầng `handler` (`WSConn.executeActorSkill` / `processTick` / `BattleState`)** bên cạnh unit test trong `game`.
2. Chạy trong `server_game`:
   - `go build ./...`
   - `go test -count=1 ./...`
3. Chỉ báo pass khi toàn bộ package đều exit 0 ở lần chạy sau chỉnh sửa cuối cùng; báo cáo chính xác đường dẫn file (`file://`), tên hàm, thông số thực tế đã đọc và phạm vi test đã chạy.
