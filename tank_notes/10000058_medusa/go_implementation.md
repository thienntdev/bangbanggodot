# Medusa (`TankID = 10000058`) — Thiết kế & Triển khai Go

## 1. Kiến trúc `MedusaBehavior`

- **File triển khai:** [medusa.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/medusa.go)
- **File test:** [medusa_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/medusa_test.go)
- **Đăng ký:** `RegisterTankBehavior(10000058, ...)` trong `init()`.

### Các cơ chế xử lý trong Go
- **Bị động (`333101`, `333102`) & Thạch Hóa Nguyền Rủa:**
  - Gắn `333101, 333102` khi spawn.
  - Theo dõi `curseStacks[targetID]`: mỗi lần trúng đòn gắn `333112` + `333121..333124` (`2000ms`), đạt tầng `5` gắn hóa đá `333125` (`500ms`) và reset về `0`, cộng `5` MP.
- **Đánh thường (`slot 0`, `333100`):** Bắn `FireEvent` năng lượng `1.0 * EnergyAtk`, tầm `480px`.
- **Chiêu E (`slot 1`, `333201` -> `333211`):**
  - Quản lý `eCount` (tối đa `2` lần), nạp mỗi lần `8000ms`, giãn cách `3000ms`.
  - Bắn `333201` (`1.51x` năng lượng); khi trúng (`OnBulletHit`), gắn nguyền rủa + giảm `800ms` thời gian nạp E kế tiếp + bắn chuỗi nảy `333211` (`1.66x` năng lượng) nếu có mục tiêu kế cận.
- **Chiêu Space (`slot 2`, `333301` -> `333311`):**
  - Mở kênh duy trì `channelActive` (gắn `333301..333305`), mỗi `500ms` tiêu `25` MP bắn 3 rắn `333311` góc `(-15, 0, +15)` độ (`Piercing: true`, `1.0x` năng lượng). Khi hết MP gỡ buff và đặt cooldown `15000ms`.
- **Chiêu R (`slot 3/10`, `333401`):**
  - Vận sức `500ms` (`readyActive`), sau `500ms` (`OnTick`) quét `AreaHitEvent` hình nón `Radius: 480, AngleDeg: 60`, gây `1.87x` năng lượng + hóa đá `333402` (`1000ms`).

---

## 2. Ánh xạ Buff / Skill ID sử dụng trong Go

| ID | Tên | Vai trò trong Go |
| --- | --- | --- |
| `333100` | Xà Phát | Đánh thường năng lượng (`1.0x`) |
| `333101`, `333102` | Thạch Hóa Nguyền Rủa | Buff bị động khi spawn |
| `333112`, `333121..333125` | Dấu ấn Nguyền Rủa | Giảm xuyên giáp & hóa đá `500ms` ở tầng 5 |
| `333201`, `333211` | Bí Thuật Dị Xà | Chiêu E (`1.51x`) & đạn nảy (`1.66x`), tích 2 lần |
| `333301..333305`, `333311` | Ma Xà Chi Xúc | Kênh duy trì bắn 3 rắn xuyên (`1.0x`), CD `15000ms` |
| `333401`, `333402` | Tử Vong Ngưng Thị | Quét nón `60°` (`480px`, `1.87x`) + hóa đá `1000ms` |
