# Triển khai Go & Kiểm kê Assets: Kaneki - Ghoul (`10000076`)

## 1. Đối chiếu Chỉ số & Cấu hình (XML/Python vs Go)

### 1.1. Chỉ số cơ bản (`TankUpTemplate_table.xml` Lv1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `4200` | `4200` | ✅ Khớp |
| Giáp VL (`Armor`) | `266` | `266` | ✅ Khớp |
| Công VL (`Attack`) | `207` | `207` | ✅ Khớp |
| Xuyên VL (`Pierce`) | `26` | `26` | ✅ Khớp |
| Giáp NL (`EnergyDef`) | `344` | `344` | ✅ Khớp |
| Công NL (`EnergyAtk`) | `107` | `107` | ✅ Khớp |
| Xuyên NL (`EnergyPen`) | `18` | `18` | ✅ Khớp |
| Tốc bắn (`FireRateMS`) | `900` | `900` | ✅ Khớp |
| Tốc chạy (`MoveSpeed`) | `155` | `155` | ✅ Khớp |
| Tầm bắn (`Range`) | `336` | `336` | ✅ Khớp |
| MP | `100` | `100` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{350201, 350301, 350101, 350401}` | `{350201, 350301, 350101, 350401}` | ✅ Khớp |

### 1.2. Dữ liệu Skill & Buff (`skill_effect_data.go` & `buff_data.go`)
- Đầy đủ Skill ID (`350100..350401`) và Buff ID (`350101..350405`).

---

## 2. Kiến trúc triển khai Go (`server_game/game/kaneki.go`)

- **Struct `KanekiBehavior`** đăng ký cho `TankID = 10000076`:
  - `epoch uint64`, `spawnBuffSent bool`, `rCharges int` (`0..2`), `rNextChargeMS int64`, `passiveReadyAtMS int64`, `spaceEndMS int64`.

### Bảng đối chiếu Parity Python vs Go

| Cơ chế | Python (`kaneki_actions.py`) | Go (`kaneki.go`) | Đánh giá |
|---|---|---|---|
| Đánh thường (`350100`) | `1.0 * Attack`, physical, `336px`, `560px/s` | `FireEvent` `1.0 * Attack`, physical, `Speed 560` | ✅ Khớp |
| Nội tại (`350101`) | Cộng dồn `350111` + `350112` (5 tầng, `5s`, ICD `100ms`) khi E/R gây mất máu | `applyProcLocked` gắn `350111` + `350112` (ICD `100ms`) khi E/R trúng địch | ✅ Khớp |
| Chiêu E (`350201`/`350211`) | Tiêu hao `15% HP hiện tại`, bắn đạn xuyên tường `1.47 * Attack + 10% HP đã mất`, trúng -> hồi `10% MaxHP`, đặt CD `1500ms`, gắn `350215` | `FireEvent 350211` `ThroughWalls: true` `1.47 * Attack`, `OnBulletHit` -> `HealSelfMaxPct: 0.10`, `Cooldowns` `1500ms`, gắn `350215` + `_proc` | ⚠️ Xấp xỉ (không trừ trực tiếp 15% HP hiện tại và cộng 10% HP đã mất của Kaneki do `ActorContext` chưa đọc trực tiếp `state.HP`) |
| Chiêu Space (`350301`) | Dùng được khi bị choáng (`iUseInStun=1`), gắn `350301` (`5%` missing HP x 10 đợt), `350302` (cap 5% MaxHP/đòn), `350303` (Unstoppable `5s`) | Gắn `350301`, `350302`, `350303` (`5s`) + `10` đợt `DelayedAction` `HealSelfMissingPct: 0.05` mỗi `500ms` | ⚠️ Xấp xỉ (`CanCastSlot` vẫn chặn khi bị Stun nếu chưa có ngoại lệ `iUseInStun`, và `EffectType 48` cap 5% MaxHP chưa gắn vào `applyDefenseModifiers`) |
| Chiêu R (`350401`) | 2 tích trữ (`10s`), tốn `20% HP hiện tại`, nón `408px / 60°`, `1.64 * Attack + 10% HP đã mất`, trúng -> hồi `10% MaxHP` + `350405` + `_proc` | `rCharges` (2), `AreaHitEvent` `"cone"` `408px / 60°`, `1.64 * Attack`, `OnHitBuffs: [350405]`, `OnAreaHit` (`hitCount > 0`) -> hồi `10% MaxHP` + `_proc` | ⚠️ Xấp xỉ (không trừ trực tiếp 20% HP hiện tại và cộng 10% HP đã mất của Kaneki) |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
|---|---|---|---|---|
| Model | `c/6351.json`, `c/6351-0.webp` | Model Kaneki | Đã dùng | Khung model tank |
| Đạn (`e/bullet/`) | `bullet_jinmuyan01@4`, `02@4` (+ `_pf01`, `_pf02`) | `350100`, `350211` | Đã dùng | Đầy đủ bản gốc & skin |
| Buff (`e/buff/`) | `buff_jinmuyan01` (+ `_pf01`, `_pf02`) | `350302` (Tiến hóa Kagune) | Đã dùng | Hiệu ứng khiên/tiến hóa |
| Thi triển (`e/use/`) | `skill_jinmuyan01` (+ `_pf01`, `_pf02`) | E / Space / R | Đã dùng | Hiệu ứng cast |
| Icon (`i/s/`, `i/s4/`, `i/b/`) | `kaneki_default_01..03_v2`, `kaneki_ss_*`, `kaneki_sss_*` | UI Skill & Buff | Đã dùng | Hiển thị giao diện |
| Lobby & Item (`l/t/`, `l/it/`, `e/face/`) | `jinmuyan03..05`, `jinmuyan_pf01/02`, `ds_jinmu`, `jinmuegg`, `upitem_jinmu_S` | Shop / Nâng cấp / Avatar | Đã dùng | Tài nguyên sảnh |
| Âm thanh (`s/f/`) | *(không có file `.mp3` riêng cho `kaneki` / `jinmu`)* | — | Chưa có asset | Dùng âm thanh chung |

---

## 4. Unit Test (`server_game/game/kaneki_test.go`)

- Kiểm tra đăng ký `NewTankBehavior(10000076)` và cấp `350101`.
- Kiểm tra E (`350201`/`350211`) xuyên tường `1.47x`, `OnBulletHit` hồi `10% MaxHP`, đặt CD `1500ms`, gắn `350215` và `_proc` (`350111`, `350112`).
- Kiểm tra Space (`350301`) gắn `350301..350303` + `10` đợt hồi `5%` missing HP mỗi `500ms`.
- Kiểm tra R (`350401`) 2 tích trữ, chém nón `408px / 60°` `1.64x`, hồi `10% MaxHP` + `_proc` khi trúng địch (`hitCount > 0`).
