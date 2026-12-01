# Triển khai Go & Kiểm kê Assets: Kiếm Thần (`10000081`)

## 1. Đối chiếu Chỉ số & Cấu hình (XML/Python vs Go)

### 1.1. Chỉ số cơ bản (`TankUpTemplate_table.xml` Lv1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `2425` | `2425` | ✅ Khớp |
| Giáp VL (`Armor`) | `167` | `167` | ✅ Khớp |
| Công VL (`Attack`) | `245` | `245` | ✅ Khớp |
| Xuyên VL (`Pierce`) | `31` | `31` | ✅ Khớp |
| Giáp NL (`EnergyDef`) | `138` | `138` | ✅ Khớp |
| Công NL (`EnergyAtk`) | `107` | `107` | ✅ Khớp |
| Xuyên NL (`EnergyPen`) | `18` | `18` | ✅ Khớp |
| Tốc bắn (`FireRateMS`) | `900` | `900` | ✅ Khớp |
| Tốc chạy (`MoveSpeed`) | `165` | `165` | ✅ Khớp |
| Tầm bắn (`Range`) | `480` | `480` | ✅ Khớp |
| MP | `100` | `100` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{355201, 355301, 355101, 355401}` | `{355201, 355301, 355101, 355401}` | ✅ Khớp |

### 1.2. Dữ liệu Skill & Buff (`skill_effect_data.go` & `buff_data.go`)
- Đầy đủ Skill ID (`355100..355401`) và Buff ID (`355101..355406`).

---

## 2. Kiến trúc triển khai Go (`server_game/game/swordgod.go`)

- **Struct `SwordGodBehavior`** đăng ký cho `TankID = 10000081`:
  - `epoch uint64`, `spawnBuffSent bool`, `energy int` (`0..100`), `lastPosX/Y int16`, `walkDist float64`, `lastMoveGainMS int64`, `lastGainMS int64`, `eCharges int` (`0..3`), `eNextChargeMS int64`, `eMarks map[uint32]int64`, `readyUntilMS int64`.

### Bảng đối chiếu Parity Python vs Go

| Cơ chế | Python (`swordgod_actions.py`) | Go (`swordgod.go`) | Đánh giá |
|---|---|---|---|
| Thanh Kiếm Khí (`0..100`) | `+5` mỗi `120px` đi bộ (ICD `1s`), rớt về `0` sau `2s` đứng yên; tăng `power` | `OnTick` theo dõi dịch chuyển `PosX/Y` tích `+5` mỗi `120px`, rớt sau `2s` đứng yên | ✅ Khớp |
| Đánh thường (`355100`) | `1.0 * power` (`+25%` theo Kiếm Khí), `480px` | `FireEvent` `1.0 + 0.25*energy/100`, `physical`, `Speed 686` | ✅ Khớp |
| Chiêu E (`355201`) | 3 tích trữ (`6s`), tiêu hao Kiếm Khí (`+50%` dmg/speed), gồng `50ms`, đạn xuyên tường `840px` (`1x..2x` theo khoảng cách, `ignore_armor`), gắn `355202` + hoàn `25` Kiếm Khí | `eCharges` (3), `DelayedAction` `50ms` -> `FireEvent 355201` `ThroughWalls: true`, `OnBulletHit` tính khoảng cách & `AreaHitEvent` `TargetID` bù phần sát thương theo khoảng cách + `355202` + hoàn `25` Kiếm Khí | ⚠️ Xấp xỉ (`FireEvent` chưa hỗ trợ `IgnoreArmor`) |
| Chiêu Space (`355301`) | Khóa tướng địch `1200px` (`355301`), sau `1.5s` chém `1.0x` (`3.0x` nếu có `355202`) + `15%` missing HP chuẩn + `355305` | `AreaHitEvent` `1200px` gắn `355301`, sau `1500ms` nổ `1200px` với `MarkBuff: 355202`, `MarkBonusMult: 3.0` + `15%` missing HP chuẩn (`355305`) | ✅ Khớp |
| Chiêu R (`355401`) | Dùng khi choáng, giải CC, `+50` Kiếm Khí, `355403`, quét `196px` `1.0x` + `355406` + đẩy `240px` | `CleanseCC: true`, `MPGain: 50`, `355403`, `AreaHitEvent` `196px` `PushTargets: true` + `355406` | ⚠️ Xấp xỉ (`CanCastSlot` vẫn chặn khi bị Stun nếu chưa có ngoại lệ `iUseInStun`) |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
|---|---|---|---|---|
| Model | `c/6356.json`, `c/6356-0.webp` | Model Kiếm Thần | Đã dùng | Khung model tank |
| Đạn (`e/bullet/`) | `bullet_libai01`, `02@8` (+ `_pf01`, `_pf02`) | `355100`, `355201` | Đã dùng | Đầy đủ bản gốc & skin |
| Buff (`e/buff/`) | `buff_libai01`, `03`, `04` (+ `_pf01`, `_pf02`) | `355403`, `355301`, `355305` | Đã dùng | Đầy đủ hiệu ứng |
| Icon (`i/s/`, `i/s4/`, `i/b/`) | `skill_libai01..03`, `buff_libai01,03` (+ `_pf01`, `_pf02`) | UI Skill & Buff | Đã dùng | Hiển thị giao diện |
| Lobby & Item (`l/t/`, `l/it/`, `e/face/`) | `libai03..05`, `libai_pf01/02`, `ds_libai`, `libaiegg`, `upitem_libai_S` | Shop / Nâng cấp / Avatar | Đã dùng | Tài nguyên sảnh |
| Âm thanh (`s/f/`) | *(không có file `.mp3` riêng cho `libai` / `jianshen`)* | — | Chưa có asset | Dùng âm thanh chung |

---

## 4. Unit Test (`server_game/game/swordgod_test.go`)

- Kiểm tra đăng ký `NewTankBehavior(10000081)` và tích Kiếm Khí khi di chuyển trong `OnTick`.
- Kiểm tra E (`355201`) tiêu hao Kiếm Khí -> gồng `50ms` -> đạn xuyên tường + hoàn Kiếm Khí khi trúng.
- Kiểm tra Space (`355301`) khóa `1200px` -> sau `1500ms` giáng kiếm (`MarkBuff 355202` x3) + `15%` missing HP chuẩn.
- Kiểm tra R (`355401`) giải CC + `+50` Kiếm Khí + đẩy lùi `196px`.
