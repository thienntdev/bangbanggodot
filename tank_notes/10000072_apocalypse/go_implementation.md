# Triển khai Go & Kiểm kê Assets: Apocalypse (`10000072`)

## 1. Đối chiếu Chỉ số & Cấu hình (XML/Python vs Go)

### 1.1. Chỉ số cơ bản (`TankUpTemplate_table.xml` Lv1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `2375` | `2375` | ✅ Khớp |
| Giáp VL (`Armor`) | `125` | `125` | ✅ Khớp |
| Công VL (`Attack`) | `252` | `252` | ✅ Khớp |
| Xuyên VL (`Pierce`) | `27` | `27` | ✅ Khớp |
| Giáp NL (`EnergyDef`) | `132` | `132` | ✅ Khớp |
| Công NL (`EnergyAtk`) | `107` | `107` | ✅ Khớp |
| Xuyên NL (`EnergyPen`) | `18` | `18` | ✅ Khớp |
| Tốc bắn (`FireRateMS`) | `450` | `450` | ✅ Khớp |
| Tốc chạy (`MoveSpeed`) | `170` | `170` | ✅ Khớp |
| Tầm bắn (`Range`) | `552` | `552` | ✅ Khớp |
| MP | `100` | `100` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{346201, 346301, 346101, 346401}` | `{346201, 346301, 346101, 346401}` | ✅ Khớp |

### 1.2. Dữ liệu Skill & Buff (`skill_effect_data.go` & `buff_data.go`)
- Đầy đủ tất cả Skill ID (`346100..346501`) và Buff ID (`346101..346303`) trong Go.

---

## 2. Kiến trúc triển khai Go (`server_game/game/apocalypse.go`)

- **Struct `ApocalypseBehavior`** đăng ký cho `TankID = 10000072`:
  - `epoch uint64`: chặn toàn bộ `DelayedAction` cũ khi `OnSpawn` hoặc ngắt chiêu.
  - `burstCount int`: cấp 2 lần bắn liên thanh sau mỗi lần tung E/Space/R (`346131`, `346132`).
  - `reloadReadyUntilMS int64` & `nextReloadMS int64`: vòng lặp nạp đạn liên thanh mỗi `3000 ms` (`346121`).
  - `passiveReadyAtMS int64`: ICD `30000 ms` cho hồi máu khẩn cấp (dưới `50% HP`: giải CC + hồi ngay `10% MaxHP` + `5 * 4%` mỗi `1000 ms`).
  - `readySkill uint32`, `readyUntilMS int64`: khóa `100 ms` khi gồng E/Space/R.

### Bảng đối chiếu Parity Python vs Go

| Cơ chế | Python (`apocalypse_actions.py`) | Go (`apocalypse.go`) | Đánh giá |
|---|---|---|---|
| Đánh thường (`346100`) & Liên thanh | `1.5 * Attack`, `Speed 1243`, bắn thêm 2 phát ở `+100ms`, `+200ms` khi có `346131` hoặc `346121` | `FireEvent` `1.5 * Attack`, `Speed 1243`, `DelayedAction` `+100ms` & `+200ms` bắn thêm 2 phát | ✅ Khớp |
| Nội tại (`346101`) | Nạp `346121` mỗi `3000ms`; khi nhận dmg với `HP < 50%` (ICD `30s`) -> cleanse + `10%` + `5 * 4%` MaxHP | `OnTick` nạp `346121` mỗi `3000ms`; `OnTakeDamage` cleanse + `10%` + `5` đợt `4%` MaxHP (ICD `30s`) | ⚠️ Xấp xỉ (`OnTakeDamage` không đọc trực tiếp `state.HP < MaxHP/2` nên kích hoạt khi chịu đòn lúc ICD sẵn sàng) |
| Chiêu E (`346201`) | Gồng `100ms` -> dải chữ nhật `480x72`, `1.5 * Attack` + `346203`, `346201`, self `346204` | `DelayedAction` `100ms` -> `AreaHitEvent` `"rect"` `Radius 480, HalfWidth 72`, `1.5 * Attack`, gắn đủ buff + `burstCount = 2` | ✅ Khớp |
| Chiêu Space (`346301`) | Gồng `100ms` -> đạn xuyên tường `840px`, nổ `120px` với `2.03 + 3.15 * (dist/840)` + `346303` + `346302` | `DelayedAction` `100ms` -> `FireEvent` `ThroughWalls: true`, `OnBulletHit` tính `dist` từ `(ctx.PosX,Y)` tới `(ctx.TargetX,Y)` phát `AreaHitEvent` `120px` + `346303` + `Object 346302` | ⚠️ Xấp xỉ (tách `DamageMult` giữa va chạm đầu `2.03x` và nổ `120px` `3.15 * ratio` để tránh double-hit mục tiêu đầu) |
| Chiêu R (`346401`) | Gồng `100ms` -> đẩy nón `168px / 30°` ra `240px` + 5 đạn xuyên tường (`-15°..+15°`), `1.6 * Attack`, `VolleyBudget 2.5 * Attack`, gắn `346201` | `DelayedAction` `100ms` -> `AreaHitEvent` `"cone"` `PushTargets: true` + 5 `FireEvent` `ThroughWalls: true`, `VolleyBudget 2.5 * Attack` + `OnBulletHit` gắn `346201` | ✅ Khớp |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
|---|---|---|---|---|
| Model | `c/6347.json`, `c/6347-0.webp` | Model Apocalypse | Đã dùng | Khung model tank |
| Đạn (`e/bullet/`) | `bullet_tianqi01@3`, `02@6`, `03@6` (+ `_pf01`) | `346100`, `346301`, `346401` | Đã dùng | Đầy đủ bản gốc & skin `_pf01` |
| Va chạm (`e/blow/`) | `tianqi02_blow`, `tianqi03_blow` (+ `_pf01`) | `346203`, `346301` | Đã dùng | Hiệu ứng trúng chiêu E & Space |
| Buff (`e/buff/`) | `buff_tianqi01`, `buff_tianqi03` | `346112`, `346121`, `346204` | Đã dùng | Hiệu ứng hồi máu & liên thanh |
| Thi triển (`e/use/`) | `skill_tianqi01..03` (+ `_pf01`) | E, Space, R | Đã dùng | Hiệu ứng thi triển |
| SceneItem (`e/item/`) | `si_tianqi01_blow` (+ `_pf01`) | `346302` | Đã dùng | Vụ nổ tên lửa Space |
| Icon (`i/s/`, `i/s4/`, `i/b/`) | `skill_tianqi01..04`, `buff_tianqi01..02` | UI Skill & Buff | Đã dùng | Hiển thị giao diện |
| Lobby & Item (`l/t/`, `l/it/`, `e/face/`) | `tianqi02..05`, `tianqi_pf11`, `ds_tianqi`, `tianqiegg`, `upitem_tianqi_S` | Shop / Nâng cấp / Avatar | Đã dùng | Tài nguyên sảnh |
| Âm thanh (`s/f/`) | `tianqi_e.mp3`, `tianqi_k_01.mp3`, `tianqi_p.mp3` | E / Đánh thường / Bị động | Đã dùng | Audio combat Apocalypse |

---

## 4. Unit Test (`server_game/game/apocalypse_test.go`)

- Kiểm tra đăng ký `NewTankBehavior(10000072)` và cấp buff `346101..346103`.
- Kiểm tra đánh thường `346100` + liên thanh 3 viên khi có `346121` / `346131`.
- Kiểm tra E (`346201`), Space (`346301` + nổ theo khoảng cách), R (`346401` 5 đạn chung `VolleyBudget 2.5x` + đẩy nón).
- Kiểm tra nội tại `OnTakeDamage` giải CC + hồi máu `10% + 5 * 4%` với ICD `30000 ms`.
