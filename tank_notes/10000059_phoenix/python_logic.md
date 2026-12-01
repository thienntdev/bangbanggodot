# Phượng Hoàng Lửa (`TankID = 10000059`, `PhoenixActions`) — Phân tích logic Python & Kiểm kê Assets

## 1. Tổng quan & Chỉ số cấu hình

- **File nguồn Python:** `BangBang_Offline/server/phoenix_actions.py` (`PhoenixActions`)
- **File cấu hình Go:**
  - `server_game/game/tank_stats.go` (`10000059`)
  - `server_game/game/tank_skills.go` (`10000059`: `{334021, 334031, 334011, 334041}`)
- **Slots kỹ năng (`SLOTS`):**
  - Slot `0` (Đánh thường): `334010` (Liệt Diễm)
  - Slot `1` (Chiêu E): `334021` (Phượng Vũ Cửu Thiên) — lần 2 `334023`
  - Slot `2` (Chiêu Space): `334031` (Niết Bàn Trọng Sinh)
  - Slot `10` (Chiêu R): `334041` (Liệt Diễm Xung Kích)
  - Bị động: `334011` (Liệt Diễm Chước Thiêu)

### Chỉ số cơ bản (`tank_stats.go`)
| Thuộc tính | Giá trị Go |
| --- | --- |
| HP | `2450` |
| MP | `100` |
| Attack | `107` |
| Armor | `161` |
| Pierce | `18` |
| EnergyDef | `173` |
| EnergyAtk | `259` |
| EnergyPen | `26` |
| FireRateMS | `1000` |
| MoveSpeed | `175` |
| Range | `480` |

---

## 2. Chi tiết từng chiêu thức & Bị động (Python)

### Bị động: Liệt Diễm Chước Thiêu (`334011`)
- Buff khi spawn: `334101` (Liệt Diễm Chước Thiêu).
- Mọi kỹ năng gây sát thương của Phượng Hoàng Lửa (`_hurt`) đều gắn hiệu ứng thiêu đốt trong `2000ms`:
  - `334111`: mỗi `1000ms` gây sát thương năng lượng bằng `3%` MaxHP của mục tiêu.
  - `334112`: giảm `30%` tốc độ đánh của mục tiêu (`2000ms`).

### Đánh thường: Liệt Diễm (`334010`)
- Tầm bắn `408px`, thời gian sống đạn `700ms`.
- Gây `1.0 * EnergyAtk` sát thương năng lượng (`school='energy'`, `basic=True`).

### Chiêu E: Phượng Vũ Cửu Thiên (`334021` -> `334023`)
- Hồi chiêu `6000ms`.
- Bay nhanh `432px` theo hướng chỉ định tốc độ `600` (`MoveType = 3`), gắn `334210, 334211` (hoặc `334261` ở lần 2), `334212` (miễn đạn thường), `334252` (giảm `50%` sát thương nhận vào).
- Kẻ địch va chạm trên đường bay (bán kính `60px`): chịu `1.38 * EnergyAtk` sát thương năng lượng + thiêu đốt (`334111`, `334112`). Nếu lần bay 1 trúng ít nhất 1 địch, mở khóa lần bay 2 (`334023`) trong `3000ms` (`334232`).
- Dọc đường bay (mỗi `144ms`) để lại vệt lửa `334241` tồn tại `3000ms`, mỗi `1000ms` thiêu đốt kẻ địch trong bán kính `72px` (`0.91 * EnergyAtk` sát thương năng lượng + `334251`).

### Chiêu Space: Niết Bàn Trọng Sinh (`334031`)
- Hồi chiêu `25000ms`.
- Tự trừ `50%` MaxHP hiện tại (tối thiểu còn `1 HP`), hóa thành trứng phượng hoàng (`334306`) trong `2500ms` cùng bộ buff `334301, 334303` (+250% giáp), `334304` (khiên `50%` MaxHP), `334305` (tự choáng), `334307`.
- Mỗi `500ms` (5 đợt), đốt kẻ địch trong bán kính `288px` gây `0.88 * EnergyAtk` sát thương năng lượng + làm chậm `60%` (`334312`) & giảm `50%` sát thương gây ra (`334313`).
- Nếu khiên `334304` không bị vỡ sau `2500ms`: hồi đầy máu (`100%` MaxHP), gắn `334333`, reset hoàn toàn hồi chiêu E (`slot 1`) & R (`slot 10`), và làm choáng kẻ địch trong `288px` suốt `2000ms` (`334332`). Nếu vỡ khiên trước khi nở, kết thúc sớm với `334321`.

### Chiêu R: Liệt Diễm Xung Kích (`334041`)
- Hồi chiêu `8000ms`.
- Nổ xung quanh bản thân bán kính `192px`: gây `2.14 * EnergyAtk` sát thương năng lượng, câm lặng `1500ms` (`334411`), làm chậm `35%` trong `1500ms` (`334412`) và áp dụng thiêu đốt (`334111, 334112`).

---

## 3. Kiểm kê Assets, Âm thanh & Skin (`server/public/godot/a/`)

Các tài nguyên đã kiểm kê trong `server/public/godot/a/`:
- **Model/Avatar chính:** `c/5334.json`, `c/5334-0.webp`, `c/6334.json`, `c/6334-0.webp`
- **Hiệu ứng Buff (`e/buff/`):** `buff_fenghuang2[_pf01,_pf02]`, `buff_fenghuangb[_pf01,_pf02]`, `buff_fenghuangb2[_pf01,_pf02]`, `buff_fenghuange[_pf01,_pf02]`, `buff_fenghuang_sss_{burn,dash,nirvana,rebirth}`
- **Hiệu ứng Đạn (`e/bullet/`):** `bullet_fenghuang01@4[_pf01,_pf02]`, `bullet_fenghuang_sss@4`, `fenghuang_blue@7`
- **Thoại / Face / Fam (`e/dlg/`, `e/face/`, `e/fam/`):** `fenghuang01`, `fenghuang_pf02`, `fenghuang_sss01_t`, `ts_fenghuang01`
- **Icon/UI/Thumbnail (`i/b/`, `i/s/`, `l/it/`, `l/t/`):**
  - `i/b/`: `buff_fenghuang{e,k,r}[02,_pf02]`, `buff_fenghuang_sss_{b,e,k,r}`
  - `i/s/`: `skill_fenghuang{e,k,r}[02_full50,_pf02]`, `skill_fenghuang_sss_{b,e,k,r}`
  - `l/it/`: `ds_fenghuang`, `fenghuangcard`, `fenghuangegg`, `fenghuang_pf01`, `fenghuang_pf_lock10`, `gift_fenghuang`, `icon_zs_fenghuang01..03`, `upitem_fenghuang_S`
  - `l/t/`: `fenghuang03..05`, `fenghuang_blue`, `fenghuang_pf02`, `fenghuang_sss01_t`
- **Âm thanh (`s/f/`):** `fenghuang_b_01.mp3`, `fenghuang_b_02.mp3`, `fenghuang_e_01.mp3`, `fenghuang_k.mp3`, `fenghuang_p.mp3`
