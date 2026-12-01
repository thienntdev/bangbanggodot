# Triển khai Go & Kiểm kê Assets: Deadpool (`10000070`)

## 1. Đối chiếu Chỉ số & Cấu hình (XML/Python vs Go)

### 1.1. Chỉ số cơ bản (`TankUpTemplate_table.xml` Lv1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `3250` | `3250` | ✅ Khớp |
| Giáp VL (`Armor`) | `212` | `212` | ✅ Khớp |
| Công VL (`Attack`) | `234` | `234` | ✅ Khớp |
| Xuyên VL (`Pierce`) | `35` | `35` | ✅ Khớp |
| Giáp NL (`EnergyDef`) | `207` | `207` | ✅ Khớp |
| Công NL (`EnergyAtk`) | `107` | `107` | ✅ Khớp |
| Xuyên NL (`EnergyPen`) | `18` | `18` | ✅ Khớp |
| Tốc bắn (`FireRateMS`) | `850` | `850` | ✅ Khớp |
| Tốc chạy (`MoveSpeed`) | `170` | `170` | ✅ Khớp |
| Tầm bắn (`Range`) | `336` | `336` | ✅ Khớp |
| MP | `100` | `100` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{344201, 344301, 0, 344101}` | `{344201, 344301, 0, 344101}` | ✅ Khớp |

### 1.2. Dữ liệu Skill & Buff (`skill_effect_data.go` & `buff_data.go`)
- `skill_effect_data.go`: Đã có đầy đủ `344100 (Bắn tỉa)`, `344101 (Tái Sinh Bất Diệt)`, `344201 (Dấu Ấn Hủy Diệt)`, `344202 (Thuấn Di Truy Hồn)`, `344301 (Song Đao Đỏ)`, `344302`, `344304`, `344306` cùng skin `450101`.
- `buff_data.go`: Đã có đầy đủ `344101`, `344103`, `344104`, `344106`, `344108..344113`, `344204..344207`, `344211`, `344212`, `344303`, `344305`, `344307`.
- `skin_catalog.go`: Có mapping item skin `2907011 -> 10618`, `2907021 -> 524`, `2907022 -> 525`, `2904911 -> 344`. Bổ sung `skinEffectMaps[10618]` để dịch bộ `344xxx` sang `450xxx` cho skin `_pf01`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/deadpool.go`)

- **Struct `DeadpoolBehavior`** đăng ký cho `TankID = 10000070`:
  - Trạng thái nội bộ:
    - `epoch uint64` (tăng khi `OnSpawn` hoặc `rebirth` kích hoạt, chặn mọi `DelayedAction` cũ).
    - `markTargetID uint32`, `markUntilMS int64` (dấu ấn `344211 (Dấu ấn hủy diệt 6000ms)` và trạng thái đổi slot E sang `344202 (Thuấn Di Truy Hồn)`).
    - `recastReady bool`, `recastToken uint64` (gồng `50 ms` trước khi blink E2, cho phép ngắt nếu bị CC hoặc kích hoạt tái sinh).
    - `rebirthActive bool`, `rebirthUntilMS int64` (trạng thái biến mất `1000 ms` chờ hồi sinh).
    - `rebirthStacks uint8` (0..3 tầng cộng dồn vĩnh viễn sau mỗi lần tái sinh thành công).
- **Mở rộng Engine chung (sạch, tái sử dụng được):**
  1. `FireEvent.ThroughWalls` & `BulletFlight.ThroughWalls` (`actor_behavior.go`, `battle_tick.go`, `handler_battle.go`): hỗ trợ đạn xuyên tường nhưng dừng ở mục tiêu đầu tiên (`344201 (Dấu Ấn Hủy Diệt)`).
  2. `AreaHitEvent.TargetID` & `AreaHitEvent.TargetMissingPct` (`actor_behavior.go`, `battle_aoe.go`): cho phép đánh trúng đúng mục tiêu chỉ định và tính sát thương chuẩn theo `% HP đã mất` của mục tiêu (`344202 (Thuấn Di Truy Hồn)`).
  3. `BuffEffectRescue = 58` & `checkDeathRescueLocked` (`buff_system.go`, `battle_tick.go`, `battle_aoe.go`): khi `state.HP <= 0` và có buff `EffectType == 58` (`344101 (Cửa sổ Tái Sinh Bất Diệt)`), giữ `state.HP = 1`, không tính `Deaths`/`Kills`/`Scores`/`DeathEvent`, gỡ buff `58` và để `OnTakeDamage` chạy chuỗi tái sinh `1000 ms`.
  4. `AttrDmgTaken = 19` và `BuffEffectDmgReduce = 29` trong `applyDefenseModifiers` (`buff_system.go`, `battle_tick.go`): áp dụng giảm sát thương nhận vào từ `344110 (-50% dmg nhận 4000ms)` và `344113 (-10% dmg nhận/tầng)`.

### Bảng đối chiếu Parity Python vs Go

| Cơ chế | Python (`deadpool_actions.py`) | Go (`deadpool.go` + Engine) | Đánh giá |
|---|---|---|---|
| Đánh thường (`344100`) | `1.0 * Attack`, physical, `336px`, `560px/s` | `FireEvent` `1.0 * Attack`, physical, `Speed 560` | ✅ Khớp |
| Chiêu E1 (`344201`) | `1.85 * Attack`, physical, `600px`, xuyên tường, gắn `344211` + swap E -> `344202` | `FireEvent` `ThroughWalls: true`, `OnBulletHit` gắn `344211`/`344212` + `SlotSwaps` `344202` | ✅ Khớp |
| Chiêu E2 (`344202`) | Check `<= 600px`, delay `50ms` (ngắt bởi CC `30,35,66`), blink tới địch, `25%` missing HP `true`, self `344204+344206`, target `344205+344207` | `DelayedAction` `50ms` (check `epoch` + CC), `ClearTankLanding`, `TargetMissingPct: 0.25` `school: "true"`, gắn đủ buff | ✅ Khớp |
| Chiêu Space (`344301`) | Target `<= 168px`, `3.58 * Attack`, đẩy `480px` @ `720px/s`, va địch (`72px`) -> `2.5 * Attack` cả 2 + `344305`, va tường -> `2.5 * Attack` + `344307` | Tính `ClipTankMotion` `480px`, `MoveType=1` @ `720px/s`, `DelayedAction` theo đoạn va chạm địch (`72px`, dedup) -> `2.5 * Attack` + `344305`, kết thúc nếu chạm tường -> `2.5 * Attack` + `344307` | ✅ Khớp |
| Chiêu R (`344101`) & Tái Sinh | Buff `344101` 2s -> `HP=0` cứu về `HP=1`, bất tử/ẩn `1000ms` (`344103`, `344104`), sau 1s hồi `50% MaxHP` + `344106..344113` + `SceneItem 344107` | `checkDeathRescueLocked` (`EffectType 58`) giữ `HP=1`, `OnTakeDamage` chạy `rebirth` `1000ms` (`ImmuneMS: 1000`, `344103`, `344104`, `CleanseCC`), sau `1000ms` hồi `50% MaxHP` + `344106..344113` + `Object 344107` | ✅ Khớp (`344112` dùng `+10%/tầng` theo `buff_data.go`; Python cộng thêm `+5%/tầng` trong `attr_bonus`) |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
|---|---|---|---|---|
| Model | `c/6345.json`, `c/6345-0.webp` | Model Deadpool | Đã dùng | Khung model tank |
| Đạn (`e/bullet/`) | `bullet_sishi01@6`, `bullet_sishi02@4` | `344100`, `344201` | Đã dùng | Đạn thường & E1 |
| Đạn Skin (`e/bullet/`) | `bullet_sishi01_pf01@6`, `bullet_sishi02_pf01@4`, `bullet_sishi11@6`, `bullet_sishi12@4` | `450100`, `450201` (Skin `10618` & biến thể) | Đã dùng / Một phần | `_pf01` dùng cho `10618`; `11/12` là biến thể |
| Thi triển (`e/use/`) | `skill_sishi01`, `skill_sishi02` (+ `_pf01`, `11`, `12`) | `344202`, `344301` | Đã dùng / Một phần | Base & `_pf01` cho `10618` |
| Buff (`e/buff/`) | `buff_sishi01..04` (+ `_pf01`, `11..14`) | `344101`, `344211`, `344106`, `344205` | Đã dùng / Một phần | Base & `_pf01` |
| SceneItem (`e/item/`) | `si_sishi01` (+ `_pf01`, `11`) | `344107` (Tái Sinh) | Đã dùng | Vật thể tại điểm hồi sinh |
| Icon kỹ năng (`i/s/`, `i/s4/`) | `skill_sishi01`, `02`, `04` (+ `_pf01`), `deadpool_e2_*`, `deadpool_ss_*` | UI Skill / Skin | Đã dùng | Hiển thị thanh chiêu |
| Icon Buff (`i/b/`) | `buff_sishi01`, `03`, `04` (+ `_pf01`, `11`, `13`, `14`) | UI Buff | Đã dùng | Hiển thị trạng thái buff |
| Lobby & Item (`l/t/`, `l/it/`, `e/face/`) | `sishi03..05`, `sishi_pf01/11`, `ds_sishi`, `gift_sishi`, `sishiegg`, `upitem_sishi_A/S`, `face/sishi_pf01/11` | Shop / Nâng cấp / Avatar | Đã dùng | Tài nguyên sảnh & skin |
| Âm thanh (`s/f/`) | `siwangshizhe_e_01.mp3`, `e_02.mp3`, `k.mp3`, `r_01.mp3`, `r_02.mp3` | E / Đánh thường / R | Đã dùng | Audio combat Deadpool |

---

## 4. Unit Test (`server_game/game/deadpool_test.go`)

- Kiểm tra đăng ký `NewTankBehavior(10000070)` và `SLOTS = {344201, 344301, 0, 344101}`.
- Kiểm tra E1 (`344201`) bắn đạn `ThroughWalls: true` `1.85 * Attack`, `OnBulletHit` gắn `344211` + `344212` và đổi slot 1 sang `344202`.
- Kiểm tra E2 (`344202`) sau delay `50 ms` gây sát thương chuẩn `25%` HP đã mất (`TargetMissingPct: 0.25`) và gắn `344204`, `344206`, `344205`, `344207`.
- Kiểm tra Space (`344301`) gây `3.58 * Attack`, đẩy lùi `480 px` @ `720 px/s`, va chạm địch và va chạm tường gây `2.5 * Attack` + choáng.
- Kiểm tra R (`344101`) + cơ chế cứu sống `checkDeathRescueLocked` (`EffectType 58`) giữ `HP = 1` và hồi sinh `50% MaxHP` + buff `344106..344113`.
