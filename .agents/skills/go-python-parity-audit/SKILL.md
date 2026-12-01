---
name: go-python-parity-audit
description: >-
  Quy trình đối chiếu chi tiết logic giữa Python (BangBang_Offline) và Go (server_game)
  cho bất kỳ hệ thống, chế độ chơi, giao thức, hoặc tank nào, phát hiện sai lệch và đề xuất/sửa chuẩn.
  Kích hoạt khi người dùng yêu cầu check/so sánh/đối chiếu logic giữa Go và Python.
---

# Go vs Python Parity Audit Skill

Dùng skill này khi cần kiểm tra, so sánh và đồng bộ logic giữa **Python (`BangBang_Offline/server/`)** và **Go (`server_game/`)** (bao gồm cả tương tác với **Client `client_godot/`**).

---

## Quy trình đối chiếu 5 bước

### Bước 1: Xác định phạm vi & tìm file đối ứng
1. Tìm toàn bộ file liên quan ở cả 3 phía:
   - **Python (tham chiếu gốc):** `BangBang_Offline/server/*.py` + dữ liệu XML `BangBang_Offline/data/xmlpack/*.xml`.
   - **Go (triển khai hiện tại):** `server_game/game/*.go`, `server_game/handler/*.go`, `server_game/protocol/*.go`.
   - **Client (nếu liên quan gói tin/UI/HTTP):** `client_godot/`.
2. Liệt kê rõ các ID liên quan: `MsgID` (WebSocket), route HTTP (`*.php`), `TankID`, `SkillID`, `BuffID`, `ItemID`, `MapID`.
   - **Quy tắc trình bày ID (Bắt buộc):** Mọi `BuffID` dạng số khi ghi chú hoặc lập bảng đối chiếu phải mở ngoặc đơn `(...)` giải thích ý nghĩa ngay đằng sau (ví dụ: `385223 (Choáng 1000ms)`).

---

### Bước 2: Đối chiếu chi tiết theo 6 trục bắt buộc

Khi so sánh Python vs Go, kiểm tra từng trục sau — **chỉ kết luận dựa trên code thực tế đã đọc**:

1. **Dữ liệu, Hệ sát thương & So sánh Chỉ số cấu hình:**
   - **Hệ sát thương (Vật lý vs Năng lượng):** Xác định rõ Tank dùng `physical` (`Attack` / `Pierce` / `Armor`) hay `energy` (`EnergyAtk` / `EnergyPen` / `EnergyDef`), từng chiêu có `School` đúng với Python chưa (kể cả sát thương chuẩn `true`).
   - **So sánh với chỉ số cấu hình:** Đối chiếu trực tiếp XML gốc (`TankTemplate` / `TankUpTemplate` / `SkillTemplate` / `BuffTemplate`) với `tank_stats.go`, `tank_skills.go`, `skill_data.go`, `buff_data.go` (HP, Công VL/NL, Giáp VL/NL, Xuyên VL/NL, Tốc chạy, Tốc bắn, Tầm bắn, MP, `CoolTime`, `MpCost`, `FlyRange`, `AddVal`, `PersistTime`).
   - **Note kỹ từng kỹ năng + Bị động:** Kiểm tra tách biệt từng chiêu (Đánh thường/Cường hóa, E, Space, R) cùng **bị động chính (nội tại)** và các **bị động ẩn đi kèm mỗi chiêu** (tăng tốc, hút máu, giảm CD, reset CD, cộng dồn stack, miễn CC...).
   - Công thức sát thương, cộng dồn chỉ số (`battle_build.go` vs `combat_math.py`), cap/budget mỗi mục tiêu, hồi máu/khiên, chí mạng.
2. **Điều kiện thi triển & Hệ tài nguyên / Mana:**
   - **Có dùng Mana hay không:** Kiểm tra `MP`, `MPRecover`, `MpCost` từng chiêu: tank không dùng Mana (`MP=0`), tank dùng Mana thường, hay tank dùng tài nguyên riêng (như Lữ Bố tự hồi +10 MP/5s và hồi khi trúng đòn — không để hồi MP mặc định làm sai lệch).
   - Kiểm tra `CanCastSlot`, Cooldown, Charge/Recast (`BypassMPCost`, `BypassCooldown`), và hành vi khi bị CC (có dùng được khi choáng/câm lặng/trói không).
   - **Kiểm tra điều kiện On-Hit & Double-Processing:** Các hiệu ứng thưởng khi trúng chiêu (nối pha combo, hồi MP, giảm CD, cộng stack) có bị kích hoạt ngay cả khi **chém trượt** không? Các trường `MPGain`/`HealSelfMaxPct` trong `OnBulletHit`/`OnTick` có bị `handler_battle.go` cộng **2 lần** không? `DamageReducePct` có được clear khi thả sớm chiêu tụ lực không?
3. **Di chuyển, Va chạm & Địa hình:**
   - Đạn bay: `FlyRange`, `Speed`, xuyên mục tiêu (`Piercing`), xuyên tường (`ThroughWalls`), chặn bởi tường (`BulletWalls`) vs nước (`MoveWalls`).
   - Dịch chuyển tank: phân biệt `clip_motion` (`ClipTankMotion` — dừng mép tường) vs `blink_destination` (`ClearTankLanding` — vượt tường mỏng).
   - Đẩy/kéo mục tiêu (`PushTargets`): có cắt theo `ClipTankMotion` không, có đồng bộ `bs.BotNav` cho bot không.
4. **Vòng đời Buff, Trạng thái, Khiên & Dọn dẹp:**
   - Thời lượng buff (`DurationMS`), số stack, `EffectType` / `TypeParam`, điều kiện `RequireBuff` (combo giữa 2 chiêu).
   - **Khiên & `OnSpawn`:** Kiểm tra xem tank có buff/khiên khởi tạo ngay khi spawn không (vì Go `OnSpawn` là `void`), và khiên khi tái kích hoạt là **làm mới (`Refresh`)** hay **cộng dồn (`Stack`)**.
   - **Nested `DelayedAction` & Channel Aim (`Msg 514`):** Mọi tầng `DelayedAction` lồng nhau có check `epoch`/`generation` khi chết/bị CC không; chiêu kênh tia có cập nhật hướng quay chuột (`514`) không.
   - Khi hết giờ, bị ngắt (`interrupt` do CC hoặc chết): có gỡ sạch buff tạm, hoàn trả `SlotSwap`, xóa `SceneItem` (`DestroyOnExpire: true`), dừng hiệu ứng loop (`1583`), và reset kill streak/âm thanh không.
5. **Giao thức mạng (Wire Format & Message ID):**
   - Kiểm tra từng gói tin S→C / C→S (`1550`, `1558`, `1559`, `1560`, `1564`, `1572`, `1579`, `1583`, `1585`, `1595`, `1510`, v.v.) và JSON HTTP (`*.php`) xem **đúng tên trường, kiểu dữ liệu, thứ tự byte** mà `client_godot` đọc chưa.
6. **Skin & Bot AI:**
   - Kiểm tra `skin_catalog.go` (`skinEffectMaps`) và `garagex.json` (`active_skin_types` + `skin_bonuses`).
   - Kiểm tra `bot_tank_kits.go` xem Bot có dùng đúng bộ chiêu nếu là Tank.

---

### Bước 3: Lập bảng chênh lệch (Gap Report)

Trình bày ngắn gọn, rõ ràng theo bảng:

| Hạng mục | Logic Python (`BangBang_Offline`) | Logic Go (`server_game`) | Mức độ lệch | Hướng xử lý |
| :--- | :--- | :--- | :--- | :--- |
| ... | ... | ... | Khớp / Thiếu / Sai | ... |

*(Nếu là audit một Tank, đồng bộ kết quả vào `tank_notes/<tank_id>_<slug>/go_implementation.md` theo skill `tank-porting-notes`.)*

---

### Bước 4: Triển khai sửa lỗi (nếu được yêu cầu)

- Sửa đúng phần chênh lệch ở `server_game` (ưu tiên tái sử dụng helper sẵn có như `ClipTankMotion`, `ClearTankLanding`, `ApplyBuff`, `HealMaxHPPct`, `Cleanse`).
- Không phá vỡ các tank/hệ thống khác đang dùng chung engine (`battle_tick.go`, `battle_aoe.go`, `buff_system.go`).

---

### Bước 5: Xác nhận (Verification)

1. Chạy `go build ./...` và `go test ./...` trong `server_game` (bắt buộc pass 100%).
2. Báo cáo chính xác đường dẫn file (`file://`), tên hàm, thông số thực tế đã kiểm tra và kết quả test.
