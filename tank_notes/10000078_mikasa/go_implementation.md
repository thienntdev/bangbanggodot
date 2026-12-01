# Triển khai Go & Kiểm kê Assets: Mikasa (`10000078`)

## 1. Đối chiếu Chỉ số & Cấu hình (XML/Python vs Go)

### 1.1. Chỉ số cơ bản (`TankUpTemplate_table.xml` Lv1 vs `tank_stats.go` / `tank_skills.go`)

| Trường | XML / Python | Go (`tank_stats.go` / `tank_skills.go`) | Trạng thái |
|---|---|---|---|
| HP | `2850` | `2850` | ✅ Khớp |
| Giáp VL (`Armor`) | `167` | `167` | ✅ Khớp |
| Công VL (`Attack`) | `186` | `186` | ✅ Khớp |
| Xuyên VL (`Pierce`) | `23` | `23` | ✅ Khớp |
| Giáp NL (`EnergyDef`) | `146` | `146` | ✅ Khớp |
| Công NL (`EnergyAtk`) | `107` | `107` | ✅ Khớp |
| Xuyên NL (`EnergyPen`) | `18` | `18` | ✅ Khớp |
| Tốc bắn (`FireRateMS`) | `900` | `900` | ✅ Khớp |
| Tốc chạy (`MoveSpeed`) | `165` | `165` | ✅ Khớp |
| Tầm bắn (`Range`) | `408` | `408` | ✅ Khớp |
| MP | `150` | `150` | ✅ Khớp |
| Slots `{E, Space, Passive, R}` | `{352201, 352301, 352101, 352401}` | `{352201, 352301, 352101, 352401}` | ✅ Khớp |

### 1.2. Dữ liệu Skill & Buff (`skill_effect_data.go` & `buff_data.go`)
- Đầy đủ Skill ID (`352100..352601`) và Buff ID (`352101..352602`).

---

## 2. Kiến trúc triển khai Go (`server_game/game/mikasa.go`)

- **Struct `MikasaBehavior`** đăng ký cho `TankID = 10000078`:
  - `epoch uint64`, `spawnBuffSent bool`, `eCharges int` (`0..3`), `eNextChargeMS int64`, `spaceCharges int` (`0..3`), `spaceNextChargeMS int64`, `flyUntilMS int64`, `readyUntilMS int64`.

### Bảng đối chiếu Parity Python vs Go

| Cơ chế | Python (`mikasa_actions.py`) | Go (`mikasa.go`) | Đánh giá |
|---|---|---|---|
| Đánh thường (`352100`) | `1.0 * Attack`, `408px`, trúng hồi `+5 MP` | `FireEvent` `1.0 * Attack`, `Speed 583`, `OnBulletHit` `MPGain: 5` | ✅ Khớp |
| Nội tại (`352101`) | `inverse_armor = True` cho sát thương vật lý | Gắn `352101` lúc spawn | ⚠️ Xấp xỉ (`CalculateDamage` chưa hỗ trợ cờ `InverseArmor`) |
| Chiêu E (`352201`→`352501`) | 3 tích trữ (`4000ms`), tốn `50 MP`, móc chạm tường trong `720px` kéo tới tường (`720px/s`), gây `1.0x` + `352602`, bật `352502` | `eCharges` (3), kiểm tra `SegmentHitsWall` trong `720px`: nếu chạm tường thì `MoveType=3` tới điểm chạm tường + `AreaHitEvent` dọc đường `1.0x` + `352602` + `flyUntilMS` (`352502`, `352504`) | ✅ Khớp (tiêu hao `50 MP` qua `skill_effect_data.go` khi cast hoặc cấu hình MP) |
| Chiêu Space (`352301`) | 3 tích trữ (`4000ms`), chém `144px` `1.0x` (`2.0x` chí mạng khi đang bay E), +25%/tầng `352302` (max 3), hút máu `50%` | `spaceCharges` (3), `AreaHitEvent` `144px` (`ForceCrit` + `DamageMult: 2.0` khi `flyUntilMS > now`), `Lifesteal: 0.50`, `OnHitBuffs: [352302]`, `MarkBuff: 352302` (`1.25`) | ⚠️ Xấp xỉ (`MarkBuff` tăng cố định `1.25x` thay vì nhân theo 1..3 tầng `352302`) |
| Chiêu R (`352401`) | Dùng khi choáng, giải CC, gồng `150ms` -> lướt `336px` (`960px/s`), hồi `+75 MP`, khiên `25% MaxHP`, `352404`, `352405` | `CleanseCC: true`, `DelayedAction` `150ms` -> `MoveType=3` `336px`, `MPGain: 75`, `Shields` `0.25 MaxHP`, gắn `352404..352406` | ⚠️ Xấp xỉ (`CanCastSlot` vẫn chặn khi bị Stun nếu chưa có ngoại lệ `iUseInStun`) |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Loại | Tên file / Key | Dùng cho Skill / Buff / Skin ID | Trạng thái | Ghi chú |
|---|---|---|---|---|
| Model | `c/6353.json`, `c/6353-0.webp` | Model Mikasa | Đã dùng | Khung model tank |
| Đạn & Dây (`e/bullet/`, `e/link/`) | `bullet_sanli01@6`, `bullet_sanli02.*` (+ `_pf01`, `_pf02`) | `352100`, `352501` | Đã dùng | Đạn & dây móc cáp |
| Buff (`e/buff/`) | `buff_sanli02`, `buff_sanli03` (+ `_pf01`, `_pf02`) | `352302`, `352404` | Đã dùng | Hiệu ứng dấu ấn & miễn CC |
| Thi triển (`e/use/`) | `skill_sanli01..03` (+ `_pf01`, `_pf02`) | E / Space / R | Đã dùng | Hiệu ứng cast |
| Icon (`i/s/`, `i/s4/`, `i/b/`) | `skill_sanli01..03`, `buff_sanli01,02` (+ `_pf01`, `_pf02`) | UI Skill & Buff | Đã dùng | Hiển thị giao diện |
| Lobby & Item (`l/t/`, `l/it/`, `e/face/`) | `sanli03..05`, `sanli_pf01/02`, `ds_sanli`, `sanliegg`, `upitem_sanli_A` | Shop / Nâng cấp / Avatar | Đã dùng | Tài nguyên sảnh |
| Âm thanh (`s/f/`, `s/x/`) | `mikasa_e_user_v2.mp3`, `mikasa_r_fallback.mp3`, `mikasa_space_user_v2.mp3`, `mikasa_p_02.mp3` | E / R / Space / Bị động | Đã dùng | Audio combat Mikasa |

---

## 4. Unit Test (`server_game/game/mikasa_test.go`)

- Kiểm tra đăng ký `NewTankBehavior(10000078)` và cấp `352101`.
- Kiểm tra đánh thường `352100` -> `OnBulletHit` hồi `+5 MP`.
- Kiểm tra E (`352201`) khi có tường trong `720px` kéo tới tường + bật `flyUntilMS`, và khi không có tường chỉ bắn móc.
- Kiểm tra Space (`352301`) chém `144px` `50%` hút máu, và khi đang bay (`flyUntilMS > now`) gây `ForceCrit` `2.0x`.
- Kiểm tra R (`352401`) giải CC + lướt `336px` + hồi `+75 MP` + khiên `25% MaxHP`.
