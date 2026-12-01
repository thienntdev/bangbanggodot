# Hoa Mộc Lan (`10000099`) — Triển khai Go (`MulanBehavior`)

## 1. Cấu trúc & Đăng ký
- File triển khai: [mulan.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/mulan.go)
- Unit test: [mulan_test.go](file:///e:/Thien_Personal/bangbanggodot/server_game/game/mulan_test.go)
- Đăng ký `RegisterTankBehavior(10000099, ...)` trong `init()`.

## 2. Đối chiếu cơ chế Python → Go
| Cơ chế | Python (`MulanActions`) | Go (`MulanBehavior`) |
|---|---|---|
| Bị động 4 ấn (`374111..114`) | Đủ 4 ấn nổ `8% MaxHP` + `374122/123/124` + self `374125/126` | `OnHitBuffs` tích ấn trên E/Space/R & `OnBulletHit(374100)` đếm ấn, đủ 4 nổ `8% MaxHP` (`TargetMissingPct`/proc) |
| E (`374201`) | Lướt `360px` (`240px/s`) + 3 nhịp (`1.27x`, `1.59x`, `1.98x` + `3% MaxHP` true) | `MoveEvent{MoveType: 3, Speed: 240}` + `AreaHitEvent` nhát 1 & 2 `Delayed` `650ms`/`1300ms` |
| Space (`374301` → `374321`) | Tụ lực `<=3000ms` → chém `120..480px` (`2.23..4.46x`) + đẩy lùi | `chargeBeginMS` + `SlotSwap` `2 → 374321`; thả/hết `3000ms` tính `fraction` → `AreaHitEvent{Shape: "rect", PushTargets: true}` |
| R1/R2 (`374401` → `374411`) | R1 vùng `144px` (`1.34x` + 4 tick `0.67x`) → R2 lướt `720px/s` (`1.62x` + đẩy) | `Delayed` `500ms` nổ `1.34x` + 4 `Delayed` `1000ms` (`0.67x`) + `SlotSwap(10→374411)`; R2 `MoveType: 3` + `1.62x` |
