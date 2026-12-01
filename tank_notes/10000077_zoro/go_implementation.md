# Triển khai Go & Kiểm kê Assets: Zoro (`10000077`)

## 1. Đối chiếu Chỉ số & Cấu hình (XML/Python vs Go)

### 1.1. Chỉ số cơ bản (`TankUpTemplate_table.xml` Lv1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `3125` | `3125` | ✅ Khớp |
| Giáp VL (`Armor`) | `191` | `191` | ✅ Khớp |
| Công VL (`Attack`) | `206` | `206` | ✅ Khớp |
| Xuyên VL (`Pierce`) | `26` | `26` | ✅ Khớp |
| Giáp NL (`EnergyDef`) | `165` | `165` | ✅ Khớp |
| Công NL (`EnergyAtk`) | `107` | `107` | ✅ Khớp |
| Xuyên NL (`EnergyPen`) | `18` | `18` | ✅ Khớp |
| Tốc bắn (`FireRateMS`) | `850` | `850` | ✅ Khớp |
| Tốc chạy (`MoveSpeed`) | `175` | `175` | ✅ Khớp |
| Tầm bắn (`Range`) | `336` | `336` | ✅ Khớp |
| MP | `100` | `100` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{351201, 351301, 351101, 351401}` | `{351201, 351301, 351101, 351401}` | ✅ Khớp |

### 1.2. Dữ liệu Skill & Buff (`skill_effect_data.go` & `buff_data.go`)
- Đầy đủ Skill ID (`351100..351411`) và Buff ID (`351101..351402`).
- `buff_system.go` đã có sẵn `351401` trong `schoolImmuneAll` và `projBlockAll`.

---

## 2. Kiến trúc triển khai Go (`server_game/game/zoro.go`)

- **Struct `ZoroBehavior`** đăng ký cho `TankID = 10000077`:
  - `epoch uint64`, `spawnBuffSent bool`, `scatterCount int`, `spaceCharges int` (`0..3`), `spaceNextChargeMS int64`, `marks map[uint32]int64`, `rActiveUntilMS int64`.

### Bảng đối chiếu Parity Python vs Go

| Cơ chế | Python (`zoro_actions.py`) | Go (`zoro.go`) | Đánh giá |
|---|---|---|---|
| Đánh thường (`351100`) & 3 tia E | 1 tia (`1.0x`) hoặc 3 tia (`-15°, 0°, +15°`, chung `hits`) | 1 `FireEvent` hoặc 3 `FireEvent` chung `VolleyBudget{MaxRaw: power}` | ✅ Khớp |
| Nội tại (`351101`) | Dấu ấn `351111..351113` (`3s`), đánh thường trúng dấu ấn -> hồi `0.25 * Attack` + giảm `500ms` CD E/Space/R; hạ địch có dấu ấn -> reset CD E | `marks` theo dõi `3s`, `OnBulletHit` `351100` -> hồi `0.25 * Attack` + `Cooldowns` giảm CD; `OnKill` -> reset CD E (`351121`) | ✅ Khớp |
| Chiêu E (`351201`) | Gồng `50ms` -> blink `456px`, dải `432x96` `2.07 * Attack` + `351202` + dấu ấn + `scatter_count = 3` + `351204..351206` | `DelayedAction` `50ms` -> `ClearTankLanding`, `AreaHitEvent` `"rect"` `432x96` `2.07x` + dấu ấn + `scatterCount = 3` + `351204..351206` | ✅ Khớp |
| Chiêu Space (`351301`) | 3 tích trữ (`10s`), kiếm khí xuyên tường/mục tiêu `3.22 * Attack` + `5%` HP đã mất chuẩn + `351303` + dấu ấn | `spaceCharges` (3), `FireEvent` `Piercing: true, ThroughWalls: true, DamageMult: 3.22`, `OnBulletHit` -> `AreaHitEvent` `TargetMissingPct: 0.05` `true` + `351303` + dấu ấn | ✅ Khớp |
| Chiêu R (`351401`/`351411`) | Chặn đạn `2s` (`351401`, `351402`), gửi `S1590/C510` phản kiếm khí `351411` (`1.5 * Attack`, xuyên tường) | `ImmuneMS: 2000`, `351401`, `351402`; trong `2s` nếu bị đòn (`OnTakeDamage` giả lập/hứng đòn) bắn kiếm khí `351411` | ⚠️ Xấp xỉ (chưa nối giao thức `S1590/C510` chọn hướng chuột trực tiếp khi chặn đạn trong `battle_tick`) |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
|---|---|---|---|---|
| Model | `c/6352.json`, `c/6352-0.webp` | Model Zoro | Đã dùng | Khung model tank |
| Đạn (`e/bullet/`) | `bullet_suolong01..03` (+ `_pf01`, `_pf02`) | `351100`, `351301`, `351411` | Đã dùng | Đầy đủ bản gốc & skin |
| Buff (`e/buff/`) | `buff_suolong01..03` (+ `_pf01`, `_pf02`) | `351401`, `351202`, `351112` | Đã dùng | Đầy đủ hiệu ứng |
| Thi triển (`e/use/`) | `skill_suolong01..05` (+ `_pf01`, `_pf02`) | E / Space / R | Đã dùng | Hiệu ứng cast |
| Icon (`i/s/`, `i/s4/`, `i/b/`) | `skill_suolong01..03`, `zoro_ss_*`, `buff_suolong01,03` | UI Skill & Buff | Đã dùng | Hiển thị giao diện |
| Lobby & Item (`l/t/`, `l/it/`, `e/face/`) | `suolong03..05`, `suolong_pf01/02`, `ds_suolong`, `suolongegg`, `upitem_suolong_S` | Shop / Nâng cấp / Avatar | Đã dùng | Tài nguyên sảnh |
| Âm thanh (`s/f/`, `s/x/`) | `suolong_e.mp3`, `k.mp3`, `p_01.mp3`, `p_02.mp3`, `r_01.mp3`, `r_02.mp3` | E / Đánh thường / Bị động / R | Đã dùng | Audio combat Zoro |

---

## 4. Unit Test (`server_game/game/zoro_test.go`)

- Kiểm tra đăng ký `NewTankBehavior(10000077)` và cấp `351101`.
- Kiểm tra E (`351201`) blink `456px` + dải `2.07x` + bật `scatterCount = 3` (đánh thường 3 tia dùng chung `VolleyBudget`).
- Kiểm tra Space (`351301`) xuyên tường/mục tiêu `3.22x` + `OnBulletHit` gây `5%` missing HP chuẩn + gắn dấu ấn `351111..351113`.
- Kiểm tra `OnKill` mục tiêu có dấu ấn -> reset hồi chiêu E (`351121`).
- Kiểm tra R (`351401`) bất tử `2000ms` + gắn `351401`, `351402`.
