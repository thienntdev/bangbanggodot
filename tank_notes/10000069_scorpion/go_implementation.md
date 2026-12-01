# Bò Cạp Độc (`TankID = 10000069`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `ScorpionBehavior`

- **File triển khai:** [scorpion.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/scorpion.go)
- **File test:** [scorpion_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/scorpion_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000069, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Bị động (`343101`, `343102`) & Tích tầng độc (`343111..343120`):**
  - Gắn `343101, 343102` khi spawn.
  - Theo dõi `marks[targetID]` (`1..10` tầng, `5000ms`), tăng tầng khi đạn thường (`343100`/`343211`) hoặc chiêu R trúng địch.
- **Đánh thường (`slot 0`):**
  - Thường (`343100`): `1.0 * EnergyAtk`, `510px`.
  - Khi bật E (`343211`): `1.0 * EnergyAtk`, `630px`, `Piercing: true`.
- **Chiêu E (`slot 1`, `343201`):** Cooldown `6000ms`, bật trạng thái `3000ms` (`343201..343203`), đổi slot 0 sang `343211`.
- **Chiêu Space (`slot 2`, `343301`):**
  - Tích tối đa `2` lần (`15000ms`/lần, giãn cách `5000ms`).
  - Quét `AreaHitEvent` `600px` (`2.37x` năng lượng, `50%` hút máu, `343302, 343304, 343305`), đồng thời kích nổ độc đã tích trên `ctx.TargetID` (`1.0x..2.5x`, `120px`, tầng `10` gắn `343321, 343322`).
- **Chiêu R (`slot 3/10`, `343401`):**
  - Cooldown `8000ms`, phun `5` đợt nón `480px` góc `30°` (mỗi `300ms`), mỗi đợt gây `0.58 * EnergyAtk` năng lượng và tích độc.

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `343100`, `343211` | Độc Châm / Ô Nhiễm | Đánh thường (`510px`) / xuyên mục tiêu (`630px`) |
| `343101`, `343102`, `343111..343120` | Độc Tố Xâm Nhập | Buff bị động & `10` tầng độc |
| `343201..343203` | Ô Nhiễm Chí Mạng | Cường hóa đánh thường, `+200%` tốc đánh, `+50%` tốc chạy `3s` |
| `343301..343305`, `343321`, `343322` | Bộc Phá Độc Tố | Nổ `600px` (`2.37x`), kích nổ độc & tê liệt `2s` ở tầng 10 |
| `343401` | Phun Độc | Phun `5` đợt nón `30°` (`0.58x` năng lượng/đợt) |
