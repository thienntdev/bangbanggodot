# Groot (`10000002`) — Triển khai Go & Kiểm kê Assets / Âm thanh / Skin

> **File code Go:** [`server_game/game/groot.go`](../../server_game/game/groot.go)
> **Unit Test:** [`server_game/game/groot_test.go`](../../server_game/game/groot_test.go)
> **Bot AI Kit:** [`server_game/game/bot_tank_kits.go`](../../server_game/game/bot_tank_kits.go) (`case 10000002`)
> **Đăng ký:** `RegisterTankBehavior(10000002, ...)`

---

## 1. Kiến trúc Triển khai Go (`GrootBehavior`)

- **Loại sát thương (`School`):** `"energy"` trên toàn bộ đòn đánh thường, E (`416201`), Space (`416311`), và R (`416411`).
- **Tài nguyên (`MP`):** **Không dùng Mana** (`BypassMPCost: true` trên toàn bộ skill; không hồi MP).
- **Nội tại (`416101` — Sinh Mệnh Mạch Động):**
  - Khi nhận sát thương làm `estHP < 80% MaxHP` (ICD `10000ms`): `CleanseCC: true`, hồi `5% MaxHP`, gắn `416102 (Hồi 2% MaxHP/1s trong 3s)`, `416104 (FX nội tại 800ms)`, `416105 (+25% giáp/kháng 3s)`.
- **Kỹ năng E (`416201` -> `416204`):**
  - Bắn đạn `416201` tầm `480px` tốc `800`. Khi trúng địch (`OnBulletHit`) hoặc tới đích (`Delayed` có `eExploded` guard + `castEpoch`): nổ `168px` (`1.89x energy`), gắn `416202 (Câm lặng 1s)` + `416203 (Làm chậm 50% 1.5s)` và đặt `SceneItem 416204` (`LifeMS: 800, DestroyOnExpire: true`).
- **Kỹ năng Space (`416301` -> `416311`):**
  - Đặt `SceneItem 416301` (`1000ms`), sau `1000ms` (kiểm tra `castEpoch`) mở `SceneItem 416311` (`4000ms`), nổ `264px` (`2.47x energy`, `416315`), hồi `10% MaxHP` + `416313` cho bản thân; mỗi `500ms` trong `4000ms` buff bản thân (`416321, 416322, 416325`) và gắn `416323, 416324` lên địch.
- **Kỹ năng R (`416401` -> `416411`):**
  - Aura di động `5000ms` (`416401, 416402, 416403`), mỗi `500ms` (`10` nhịp) nổ `192px` (`0.42x energy`), dùng `OnAreaHit(hitCount)` hồi máu & cộng stack mượn chỉ số `416412, 416413` cho bản thân và `416415, 416416` lên địch. Hết `5000ms` gỡ `416403`, gắn `416421 (3s)`, vào CD `8000ms`.

---

## 2. Bảng Đối chiếu Parity Python vs Go

| Hạng mục | Python (`groot_actions.py`) | Go (`groot.go`) | Trạng thái |
| --- | --- | --- | --- |
| Damage School & MP | `energy`, không dùng MP (`0 MP`) | `School: "energy"`, `BypassMPCost: true` | Khớp |
| Nội tại (`416101`) | `hp < 80% MaxHP` (ICD 10s): `cleanse`, hồi `5%` + `3x2%`, `416105 (+25% Def 3s)` | `CleanseCC`, hồi `5%` + `3x2%`, `416105 (+25% Def 3s)` | **Xấp xỉ** (ngưỡng `<80%` ước lượng qua `estHP` do `OnTakeDamage` chưa truyền `HP` thực tế sau hồi máu đồng minh) |
| Đánh thường (`416100`) | Tầm `336px`, tốc `600`, `1.0x energy` | `336px`, tốc `600`, `1.0x energy` | Khớp |
| E (`416201` -> `416204`) | CD `6s`, đạn `480px` tốc `800`, nổ `168px` (`1.89x`), `416202 (Câm lặng 1s)` + `416203 (Chậm 50% 1.5s)`, `SceneItem 416204 (800ms)` | Đủ đạn + nổ tại va chạm/đích (`eExploded`), `1.89x`, `416202`, `416203`, `SceneItem 416204 (DestroyOnExpire: true)` | Khớp |
| Space (`416301` -> `416311`) | CD `30s`, `1s` mở `416311` (`4s`), nổ `264px` (`2.47x` địch / `1.95*EgAtk` đồng minh), buff đồng minh, theo dõi địch chạy `360px` gây `25% HP` chuẩn | Đủ `SceneItem` 1s->4s, nổ `264px` `2.47x`, `AllyHealMult: 1.95`, `AllyBuffs`, `StripEnemyDefenses: true`, và bộ đếm `360px` trong `OnTick` (`416341..416343` -> `416351/416352` + `25% CurrentHP` True Damage) | Khớp (99%) |
| R (`416401` -> `416411`) | Aura `5s` (`10` nhịp x `500ms`), `192px`, `0.42x energy`, hồi `0.26*EgAtk`, mượn `5%/stack` (max 10) Công & Giáp, CD cuối `8s` | Đủ `10` nhịp `OnTick`, `192px`, `0.42x`, `OnAreaHit` hồi máu & gắn `416412/416413/416415/416416`, CD cuối `8s` | Khớp |

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

| Nhóm | File / Asset trong `server/public/godot/a/` | Mục đích / Template | Trạng thái sử dụng | Ghi chú |
| --- | --- | --- | --- | --- |
| **Model Tank** | `l/t/shuren01.webp`, `shuren03.webp`, `shuren04.webp`, `e/face/shuren04` | Ngoại hình & avatar gốc `10000002` (`nExternal=483`) | **Đã dùng** | Tank gốc |
| **Bullet FX** | `e/bullet/shuren_gongji_zidan01`, `shuren_dazhao_zidan01@9` (+ `shurenSSS_...`) | Đạn thường `416100` & đạn E `416201` | **Đã dùng (gốc) / Chưa mở (SSS)** | `groot.go` bắn `416100` & `416201` |
| **Blow FX** | `e/blow/shuren_dazhao_baozha01`, `shurenSSS_dazhao_baozha01` | Hiệu ứng nổ E (`416201`) | **Đã dùng (gốc)** | |
| **SceneItem FX** | `e/item/shuren_dazhao_dilie01`, `si_shuren_k01`, `si_shuren_k02`, `e/remove/sceneItem_si_shuren_k03` (+ `_pf01`) | Vùng nổ E `416204`, Space tụ `416301`, Space lĩnh vực `416311` & xóa | **Đã dùng (gốc) / Skin `_pf01`** | `ObjectEvent` `DestroyOnExpire: true` |
| **Buff FX** | `e/buff/buff_shuren_k01..03`, `buff_shuren_r`, `shuren_pojia01` (+ `_pf01` / `shurenSSS_...`) | Hiệu ứng Space, R aura, phá giáp | **Đã dùng (gốc)** | `groot.go` gắn/gỡ theo skill |
| **UI Icons** | `i/b/buff_shuren_{beidong_buff01,dazhao_buff01,xiaozhao01}.webp`, `i/s/skill_shuren_...webp`, `i/s4/skill_shuren_...webp` (+ `groot_sss_*_v2`) | Icon HUD buff & skill (gốc + SSS) | **Đã dùng (gốc)** | |
| **Shop / Bag Icons** | `l/it/ds_shuren.webp`, `shurenegg.webp`, `shuren_pf_lock01.webp`, `shuren_syk.webp`, `upitem_shuren_S.webp` | Mảnh, Trứng, Skin, Nguyên liệu S | **Tài nguyên shop/bag** | |
| **Âm thanh (`a/s/`)** | *(0 file mang tên `groot` / `shuren`)* | Âm thanh riêng của Groot | **Không có file riêng** | Dùng âm thanh chung mặc định |
