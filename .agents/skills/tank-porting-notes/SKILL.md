---
name: tank-porting-notes
description: >-
  Workflow chuẩn hóa việc phân tích, ghi chú chi tiết logic Tank từ Python (BangBang_Offline)
  sang Go (server_game), kiểm kê toàn bộ assets/âm thanh/skin và đánh giá mức độ đã sử dụng.
  Kích hoạt khi người dùng yêu cầu làm logic tank, note logic tank, hoặc kiểm tra assets của một tank.
---

# Tank Porting & Assets Audit Skill

Khi làm hoặc kiểm tra logic một Tank (tướng) từ Python (`BangBang_Offline/server/`) sang Go (`server_game/game/`), luôn tạo/cập nhật bộ tài liệu chuẩn trong thư mục `tank_notes/<tank_id>_<slug>/` (ví dụ: `tank_notes/10000075_lubu/`).

> **Quy tắc trình bày ID (Bắt buộc):** Mọi **Buff ID** (và Skill/SceneItem ID) dạng chữ số khi viết trong tài liệu note **phải mở ngoặc đơn `(...)` ghi chú ý nghĩa ngay đằng sau** (tra từ `BuffTemplate_table.xml` / `buff_data.go` / logic chiêu), ví dụ: `385112 (Trói chân 250ms)`, `385311 (Miễn khống chế)`, `385315 (Khiên 100% MaxHP giảm dần)`. Tuyệt đối không chỉ ghi trơ trọi con số gây khó hiểu khi đọc.

## Cấu trúc thư mục ghi chú

```text
tank_notes/
├── README.md                       # Danh sách tổng hợp các tank & trạng thái triển khai
└── <tank_id>_<slug>/
    ├── python_logic.md             # Note chi tiết 100% logic Python + XML
    └── go_implementation.md        # Thiết kế triển khai Go + bảng kiểm kê Assets/Âm thanh/Skin
```

---

## Bước 1: Tạo `python_logic.md` (Đặc tả chi tiết từ Python)

Đọc kỹ file `BangBang_Offline/server/<tank>_actions.py`, `SkillTemplate_table.xml`, `BuffTemplate_table.xml`, `battle_runtime.py` và ghi đầy đủ các mục sau (không tóm tắt qua loa):

1. **Thông tin chung & Bảng so sánh Chỉ số cấu hình:**
   - `TankID`, tên tiếng Việt/Anh, vai trò.
   - **Hệ sát thương:** Tank **Vật lý** (`physical` — dùng `Attack` / `Pierce` / `Armor`) hay **Năng lượng** (`energy` — dùng `EnergyAtk` / `EnergyPen` / `EnergyDef`), ghi rõ từng chiêu có dùng `physical` / `energy` / `true` khác nhau không.
   - **Hệ tài nguyên / Mana:** Tank **có dùng Mana hay không** (`MP = 0` hay `MP > 0`):
     - Nếu dùng Mana thường: ghi rõ `MaxMP`, tốc độ hồi tự động (`MPRecover` / `MPRecInterv`), mức tiêu hao từng chiêu E/Space/R.
     - Nếu dùng tài nguyên đặc biệt (Nộ/Năng lượng riêng như Lữ Bố, hoặc không tốn Mana): ghi rõ cách nhận/tiêu hao, không để engine tự hồi Mana mặc định làm sai lệch.
   - **Bảng chỉ số cấu hình gốc (`TankTemplate` / `TankUpTemplate`):** Ghi rõ HP, Công VL, Công NL, Giáp VL, Giáp NL, Xuyên VL, Xuyên NL, Tốc chạy, Tốc bắn (`FireRateMS`), Tầm bắn (`Range`), MP, Hồi MP.
   - Bảng ID kỹ năng (`SLOTS = {0, 1, 2, 10}`) và ID skin (`external_id`, `skin_catalog`).
2. **Bị động / Nội tại chính & Bị động kèm theo chiêu:**
   - Buff khởi tạo ở `on_spawn` (ID buff, thời lượng).
   - Điều kiện kích hoạt (`on_damage`, `on_kill`, khi dùng chiêu, theo tick...), công thức chính xác (tỉ lệ %, cộng dồn tối đa, giảm hồi chiêu, hút máu, khiên...).
   - Liệt kê riêng cả các **bị động ẩn / bị động kèm theo từng chiêu E, Space, R** (ví dụ: tăng tốc sau lướt, tăng giới hạn stack, reset hồi chiêu khi hạ địch, miễn khống chế trong lúc gồng...).
3. **Chi tiết từng kỹ năng (tách mục riêng cho Đánh thường, E, Space, R):**
   - Với **mỗi chiêu** (Đánh thường / Cường hóa, E1/E2, Space, R), bắt buộc ghi đầy đủ:
     - Skill ID, thông số cấu hình (`CoolTime`, `MpCost`, `FlyRange`, `LifeTime`, `Range`, `Charges`).
     - Cơ chế thi triển: gồng/chờ (`ready`, `DelayMS`), di chuyển (`_set_motion`/`clip_motion` chặn tường vs `blink_destination`/`clear_tank_landing` vượt tường mỏng), miễn khống chế (`cc_immune`), không thể chọn (`untargetable`), bất tử (`damage_immune`).
     - Vùng ảnh hưởng (`circle`, `cone`, `rect`, `strip`), kích thước chính xác (bán kính, góc, chiều dài, bề rộng), công thức sát thương, điều kiện buff đính kèm lên địch/bản thân, hiệu ứng khống chế (đẩy/lùa `MoveType=1`, kéo `MoveType=5`, choáng, trói, làm chậm).
     - Bị động đi kèm riêng của chiêu đó (nếu có) và cơ chế ngắt chiêu (`interrupt`), dọn dẹp khi chết (`dead`), `1583`, `1579`/`1572`, `SceneItem`.

---

## Bước 2: Tạo `go_implementation.md` (Triển khai Go & Kiểm kê Assets)

1. **Kiểm tra & So sánh Chỉ số cấu hình (Bắt buộc trước khi viết behavior):**
   - Lập bảng so sánh trực tiếp chỉ số cấu hình gốc giữa XML/Python (`TankTemplate_table.xml` / `TankUpTemplate_table.xml`) và Go (`tank_stats.go`, `tank_skills.go`, `tank_config.go`): HP, Công VL, Công NL, Giáp VL, Giáp NL, Xuyên VL, Xuyên NL, Tốc chạy, Tốc bắn, Tầm bắn, MP, Hồi MP, 4 slot skill `{E, Space, Passive, R}`.
   - So sánh cấu hình từng kỹ năng & buff trong `SkillTemplate_table.xml` / `BuffTemplate_table.xml` với `skill_data.go` & `buff_data.go`: `CoolTime`, `MpCost`, `FlyRange`, `LifeTime`, `AddVal`, `EffectType`, `TypeParam`, `PersistTime` (cả bản Base lẫn Skin). Phát hiện và sửa ngay nếu số cấu hình bị lệch.
2. **Kiến trúc triển khai Go (`server_game/game/<slug>.go`):**
   - Struct `<Tank>Behavior`, các state cần lưu trên struct (`charges`, `lockedUntil`, `empowered`, `spaceUntil`, v.v.) và reset toàn bộ trong `OnSpawn`.
   - Mapping từng hàm `ActorBehavior`: `OnSpawn`, `OnUseSkill`, `OnBulletHit`, `OnTakeDamage`, `OnKill`, `OnTick`.
   - Các phần cần nối thêm ở engine chung (nếu có): `battle_tick.go`, `battle_aoe.go`, `buff_system.go`, `actor_behavior.go`, `handler_battle.go`.
   - Bảng đối chiếu **Python vs Go**: ghi rõ phần nào đã khớp 100%, phần nào xấp xỉ, phần nào đã sửa bug. **Tuyệt đối không ghi "Khớp" nếu đang xấp xỉ** (ví dụ: thay `% máu đã mất` bằng `% MaxHP`, lướt hết đường thay vì dừng khi chạm địch, hoặc cộng `MPGain`/`CooldownPcts` kể cả khi chém trượt).
3. **Ràng buộc kỹ thuật bắt buộc (Không được bỏ sót):**
   - **Kiểm tra Năng lực Engine & Tránh Double-Processing (Bắt buộc trước khi viết):**
     - Kiểm tra `ActorContext` / `ActionResult` / `AreaHitEvent` / `handler_battle.go` xem engine đã có sẵn cơ chế đặc thù chưa: hồi `% máu đã mất` (`HealSelfMissingPct`), hiệu ứng **chỉ kích hoạt khi đánh trúng đích** (chỉ nối combo / hồi MP / giảm CD khi `hit > 0`, không kích hoạt khi chém trượt), va chạm **dọc đường lướt** (dừng khi chạm mục tiêu đầu tiên), và **sát thương đập tường riêng từng mục tiêu**. Nếu thiếu -> bổ sung sạch vào engine hoặc ghi rõ `Xấp xỉ` trong Parity table.
     - Kiểm tra các hook (`OnBulletHit`, `OnTick`, `OnTakeDamage`) trong `handler_battle.go` để chắc chắn `MPGain`, `HealSelfMaxPct`, `Shields` không bị cộng **2 lần** (ví dụ gọi `dispatchActionResult` rồi lại cộng thêm ở ngoài).
     - Nếu kỹ năng có `DamageReducePct` khi tụ lực/gồng (như Saitama Space), khi **thả sớm hoặc bị hủy** phải reset `DamageReduce` về `0`, không để buff giảm sát thương tồn tại đến hết thời gian tối đa.
   - **Hệ sát thương & Tài nguyên / Mana (Bắt buộc):**
     - Mọi `FireEvent` và `AreaHitEvent` phải truyền đúng `School: "physical"` hoặc `"energy"` (hoặc `"true"`), khớp 100% với loại tank/chiêu ở Python — tuyệt đối không để Tank Năng lượng bắn sát thương Vật lý hoặc ngược lại.
     - Kiểm tra `tank_stats.go` (`MP`), `skill_data.go` (`MpCost`) và `MPRecover`: nếu tank **không dùng Mana** hoặc dùng **tài nguyên riêng** (tự hồi theo nội tại/trúng chiêu), không để cơ chế hồi MP mặc định cộng sai hoặc chặn cast chiêu.
   - **Điều kiện thi triển (`CanCastSlot` / MP / CD / CC):**
     - Nếu chiêu dùng được khi đang bị CC (như giải CC) → kiểm tra `CanCastSlot` không chặn nhầm.
     - Nếu chiêu có Recast / miễn phí / bỏ qua CD → dùng `BypassMPCost`, `BypassCooldown` và kiểm tra thứ tự check MP/CD trong `handler_battle.go`.
     - Kiểm tra các buff tự gắn khi cast xem có vô tình mang `EffectType = 31` (Silence) hoặc `66` (BanActions) làm khóa các chiêu khác không.
   - **Địa hình, lướt/nhảy & đẩy/kéo (`MoveWalls` vs `BulletWalls`):**
     - Lướt chặn tường (`_set_motion`/`clip_motion`) → bắt buộc dùng `ClipTankMotion`; nhảy vượt tường mỏng (`blink_destination`) → dùng `ClearTankLanding`.
     - Mọi kỹ năng đẩy/kéo mục tiêu (`PushTargets`) → phải cắt đích qua `ClipTankMotion` để không kéo xuyên tường và phải đồng bộ `bs.BotNav` để bot không bị giật về chỗ cũ.
     - Đạn xuyên mục tiêu (`Piercing`) / xuyên tường (`ThroughWalls`) → kiểm tra đúng theo Python.
   - **Dọn dẹp trạng thái, `DelayedAction` & đồng bộ hình ảnh/âm thanh:**
     - **Mọi tầng `DelayedAction` lồng nhau** (ví dụ gồng -> đặt vùng -> nổ nhiều đợt) đều phải kiểm tra `epoch` / `generation` để nếu tướng chết hoặc bị ngắt giữa chừng thì không còn đợt nổ/hiệu ứng nào chạy tiếp.
     - **`OnSpawn` & Khiên (`Refresh` vs `Stack`):** Lưu ý `OnSpawn(*ActorContext)` ở Go không trả về `ActionResult`; nếu tank có buff/khiên khởi tạo ngay khi vào trận thì cấp ở `OnTick` / hành động đầu tiên. Phân biệt rõ khiên **làm mới (`Refresh`)** vs **cộng dồn (`Stack`)** vì `AddShield` bên Go mặc định cộng dồn.
     - **Kênh chiêu xoay hướng (`Msg 514`):** Nếu chiêu đứng yên kênh tia cho phép xoay hướng bằng chuột trong lúc bắn, kiểm tra xem `OnTick` có nhận được hướng aim mới hay không; nếu chưa hỗ trợ thì ghi rõ `Xấp xỉ` trong bảng Parity.
     - Khi hết thời gian cường hóa, bị ngắt chiêu (`interrupt` do **CC** như Choáng/Câm lặng/Trói — không chỉ khi chết `isKill`), hoặc chết → phải gỡ sạch buff tạm, trả `SlotSwap` về skill gốc, hủy `SceneItem` (`DestroyOnExpire: true` → `1564 m_delVec`), và gửi `1583` (`SkillStops`) cho hiệu ứng loop. Kiểm tra xem `OnTakeDamage` có đủ để bắt CC không hay cần kiểm tra trạng thái CC trong `OnTick`.
     - Các buff hiệu ứng chỉ kích hoạt theo điều kiện (ví dụ hút máu khi trúng đạn) phải có `DurationMS` hữu hạn và đăng ký qua `applyBuffLocked`, không gắn vĩnh viễn.
   - **Bot AI (`bot_tank_kits.go`):** Kiểm tra xem Bot dùng tank này có cần bổ sung combo skill AI không.
4. **Kiểm kê Assets & Âm thanh & Skin (`server/public/godot/a/`):**
   - Quét tất cả file liên quan đến `<slug>` trong `server/public/godot/a/` (`e/bullet/`, `e/blow/`, `e/use/`, `e/buff/`, `e/item/`, `e/remove/`, `e/face/`, `l/t/`, `l/it/`, `s/f/`) và các bản skin (`_pf01`, `_pf02`, `_pf03`...).
   - Lập bảng gồm các cột: `Loại` | `Tên file / Key` | `Dùng cho Skill/Buff/Skin ID` | `Trạng thái (Đã dùng / Chưa dùng)` | `Ghi chú`.
   - Đối chiếu với `server_game/game/skin_catalog.go` (`skinEffectMaps` và bảng đổi skin item → external ID).
   - Kết luận rõ asset nào chưa dùng (ví dụ: skin chỉ có ngoại hình, không có bộ effect riêng).
5. **Kiểm tra & Unit Test bắt buộc:**
   - Viết unit test trong `server_game/game/<slug>_test.go` kiểm chứng từng chiêu (sát thương, budget/cap, CC/cleanse, recast, va chạm tường, cooldown/MP, skin translate) đối chiếu số liệu Python.
   - Chạy `go build ./...` và `go test ./...` trong `server_game` (bắt buộc pass 100%).
   - Liệt kê các case test thực tế trong trận cần xác nhận.

---

## Bước 3: Cập nhật `tank_notes/README.md`

Sau khi hoàn thành mỗi tank, **thay thế đúng dòng của Tank ID đó** (tuyệt đối không chèn thêm dòng mới gây trùng lặp) hoặc chạy script đồng bộ bảng trong `tank_notes/README.md` (Tank ID, Tên, Python class, Go Stats/Skills, Go Behavior, Link tới `python_logic.md` và `go_implementation.md`, Trạng thái).
