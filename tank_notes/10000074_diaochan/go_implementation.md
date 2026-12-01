# Triển khai Go & Kiểm kê Assets: Điêu Thuyền (`10000074`)

## 1. Đối chiếu Chỉ số & Cấu hình (XML/Python vs Go)

### 1.1. Chỉ số cơ bản (`TankUpTemplate_table.xml` Lv1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `3125` | `3125` | ✅ Khớp |
| Giáp VL (`Armor`) | `162` | `162` | ✅ Khớp |
| Công VL (`Attack`) | `107` | `107` | ✅ Khớp |
| Xuyên VL (`Pierce`) | `18` | `18` | ✅ Khớp |
| Giáp NL (`EnergyDef`) | `179` | `179` | ✅ Khớp |
| Công NL (`EnergyAtk`) | `282` | `282` | ✅ Khớp |
| Xuyên NL (`EnergyPen`) | `30` | `30` | ✅ Khớp |
| Tốc bắn (`FireRateMS`) | `900` | `900` | ✅ Khớp |
| Tốc chạy (`MoveSpeed`) | `165` | `165` | ✅ Khớp |
| Tầm bắn (`Range`) | `480` | `480` | ✅ Khớp |
| MP | `100` | `100` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{348201, 348301, 348101, 348401}` | `{348201, 348301, 348101, 348401}` | ✅ Khớp |

### 1.2. Dữ liệu Skill, Buff & Skin (`skill_effect_data.go`, `buff_data.go`, `skin_catalog.go`)
- Đầy đủ tất cả Skill ID (`348100..348401`), Buff ID (`348101..348404`), và skin `3007415 -> 19701` (`648xxx`) trong `skin_catalog.go`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/diaochan.go`)

- **Struct `DiaoChanBehavior`** đăng ký cho `TankID = 10000074`:
  - `epoch uint64`: vô hiệu hóa các `DelayedAction` cũ khi `OnSpawn`.
  - `marks map[uint32]dcMark`: theo dõi số tầng (`1..4`) và thời hạn (`4000 ms`) trên từng mục tiêu.
  - `spaceCharges int` (`0..3`), `spaceNextChargeMS int64` (`8000 ms`).
  - `readyUntilMS int64`: khóa hành động trong `100 ms` gồng.

### Bảng đối chiếu Parity Python vs Go

| Cơ chế | Python (`diaochan_actions.py`) | Go (`diaochan.go`) | Đánh giá |
|---|---|---|---|
| Đánh thường (`348100`) | `1.0 * EnergyAtk`, `energy`, `480px`, tích dấu ấn | `FireEvent` `1.0 * EnergyAtk`, `energy`, `Speed 565`, `OnBulletHit` tích dấu ấn | ✅ Khớp |
| Nội tại (`348101`/`348102`) & Nổ 4 tầng | 4 tầng `348111..348114` (`4s`) -> tầng 5 nổ `192px` `1.0 * EnergyAtk` `true` + trói `348123` + `25%` hút máu | `addMarkLocked` gắn `348111..348114`, tầng 5 gỡ hết + `AreaHitEvent` `192px` `1.0 * EnergyAtk` `true` `Lifesteal: 0.25` + `348123` | ✅ Khớp |
| Chiêu E (`348201` + `348211`) | Gồng `100ms` -> lướt `360px` @ `960px/s`, bất tử `1s` (`348202`), 4 hoa (`200..650ms`) `0.5 * EnergyAtk` + `348313` + tích dấu ấn | `DelayedAction` `100ms` -> `MoveType=3`, `ImmuneMS: 1000`, 4 `DelayedAction` bắn `FireEvent 348211` `0.5 * EnergyAtk` `Lifesteal: 0.25` | ⚠️ Xấp xỉ (hoa bắn theo hướng aim hiện tại thay vì tự dò mục tiêu gần nhất nếu không có `TargetID`) |
| Chiêu Space (`348301`/`348311`) | 3 tích trữ (`8000ms`), gồng `100ms`, 3 quạt đi (`0.6x`, `480px`) -> 3 quạt về (`1.8x`), mỗi quạt trúng giảm `30%` CD còn lại của E & R | `spaceCharges` (3), 3 `FireEvent 348301` (`Piercing: true, ThroughWalls: true, 0.6x`), sau `800ms` 3 `FireEvent 348311` quay về (`1.8x`), `OnBulletHit` giảm `30%` CD slot 1 & 10 | ✅ Khớp |
| Chiêu R (`348401`) | Gồng `100ms`, tim xuyên tường `480px` `1.52 * EnergyAtk`, mê hoặc `348402` + kéo lại gần trong `1s` | `DelayedAction` `100ms` -> `FireEvent` `ThroughWalls: true` `1.52 * EnergyAtk` `Lifesteal: 0.25`, `OnBulletHit` gắn `348402..348404` + kéo `AreaHitEvent` `PushTargets` về phía Điêu Thuyền | ✅ Khớp |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
|---|---|---|---|---|
| Model | `c/6349.json`, `c/6349-0.webp` | Model Điêu Thuyền | Đã dùng | Khung model tank |
| Đạn (`e/bullet/`) | `bullet_diaochan01@8`, `03`, `04_new@10` (+ `_pf01..03`) | `348100`, `348301/348311`, `348401` | Đã dùng | Đầy đủ bản gốc & skin `_pf01..03` |
| Buff (`e/buff/`) | `buff_diaochan_b01..04`, `buff_diaochan04..06`, `buff_diaochan_r` (+ `_pf01..03`) | Dấu ấn 1–4, nổ 5, mê hoặc, lướt E | Đã dùng | Đầy đủ hiệu ứng |
| Thi triển (`e/use/`) | `skill_diaochan01` (+ `_pf01..03`) | Cast kỹ năng | Đã dùng | Hiệu ứng cast |
| Icon (`i/s/`, `i/s4/`, `i/b/`) | `skill_diaochan01..04`, `buff_diaochan01,02,04` (+ `_pf01..03`) | UI Skill & Buff | Đã dùng | Hiển thị giao diện |
| Lobby & Item (`l/t/`, `l/it/`, `e/face/`) | `diaochan03..05`, `diaochan_pf01..03`, `ds_diaochan`, `diaochanegg`, `upitem_diaochan_S` | Shop / Nâng cấp / Avatar | Đã dùng | Tài nguyên sảnh |
| Âm thanh (`s/f/`) | `diaochan_k.mp3`, `diaochan_k_01.mp3` | Đánh thường / Combat | Đã dùng | Audio combat Điêu Thuyền |

---

## 4. Unit Test (`server_game/game/diaochan_test.go`)

- Kiểm tra đăng ký `NewTankBehavior(10000074)` và cấp `348101`, `348102`.
- Kiểm tra đánh thường `348100` (`energy`, `25%` hút máu) + tích 4 tầng dấu ấn `348111..348114` -> đòn thứ 5 nổ `192px` `1.0 * EnergyAtk` sát thương chuẩn + trói `348123`.
- Kiểm tra E (`348201`) bất tử `1000ms` + 4 hoa `348211`.
- Kiểm tra Space (`348301` -> `348311`) 3 quạt đi/về + giảm `30%` CD slot 1 và 10 khi trúng.
- Kiểm tra R (`348401`) xuyên tường `1.52x` + mê hoặc `348402..348404` + kéo về phía Điêu Thuyền.
