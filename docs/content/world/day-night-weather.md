# Ngày/đêm và thời tiết

- **Phiên bản:** v2.5 (2026-12-09). v2 do agent `game-designer` soạn; v2.1 sửa theo review lần 2 (mục 13); v2.2 đổi tiêu chí độ đọc được thành một chiều; v2.3 thay tỉ số bằng sàn tuyệt đối ΔL\* (người dùng chốt 2026-12-04, PLAN.md mục 16); v2.4 đổi sàn từ phân vị 95 sang số pixel đổi ≥ 3 ΔL\*, phao đứng yên ở cảnh chính chỉ báo cáo (người dùng chốt 2026-12-08), thêm sàn ánh sáng lúc chạng vạng (sau review đối kháng cùng ngày); v2.5 (2026-12-09) miễn gate bóng cá khi tối (đêm hẳn hoặc nền dưới BG_FLOOR), dưới mây bóng cá là mảng tối (người dùng chốt 2026-12-09).
- **Loại:** môi trường và cân bằng.
- **Phạm vi:** Phase 6.
- **Trạng thái:** đã qua hai lượt review đối kháng. Không còn BLOCKER hay MAJOR sau v2.1; đủ để thiết kế kỹ thuật.
- **Người dùng chốt (2026-12-03):** nhận mặc định ở cả 6 điểm của v1:
  - ngày 40 phút, dùng chung cho mọi phòng;
  - thời tiết ở v1 không tác động lên cá;
  - không buổi nào cho thêm cá cỡ Cúp;
  - đồng hồ lấy theo giờ tường, dùng chung;
  - ban đêm có trăng, phao phát sáng;
  - chưa ghi buổi vào `catch_records`.

  Người dùng muốn ưu tiên **độ chân thực**.

**Quy ước số liệu:** mọi con số là `assumed`.
- **"Đo"** là kết quả chạy code Go thật (`TestMeasurements`, `TestJourneyMeasure`, `TestPeriodTotals`, `TestPeriodView`, `TestPeriodTrack`) trên bản sao repo, có seed cố định, ≥ 4 000 lần ném mỗi kịch bản. Harness: scratchpad `v2/`.
- **"Mục tiêu"** là cổng mà bản cài đặt Go phải đạt.

## 0. Thay đổi so với v1

| # | v1 | v2 | Lý do |
|---|---|---|---|
| 1 | Chạng vạng: chép ở mép nông ×4, ở thềm ×0,85 | Chép mép nông 1,6, chép thềm 0,7, rô phi mép nông 1,0 | Với v1 đo được chép 29 %, bọt 0,29/phút: không ai nhận ra. Với v2 đo được 40,4 % và 1,0–1,2 bọt/phút |
| 2 | Hệ số nhân, giới hạn [0,25; 4] | Mật độ tuyệt đối theo buổi (`densityAt`), giới hạn [0, 10] | Chép mép nông tăng ×16 so với ban ngày; ghi số tuyệt đối dễ đọc hơn |
| 3 | Bình minh 5 / ngày 18 / chạng vạng 5 / đêm 12 phút | 6 / 16 / 6 / 12 | Giờ ăn đủ dài để thấy khoảng 6–7 cụm bọt |
| 4 | "Tổng lượng cá giữ nguyên" | Bỏ tuyên bố này. Rô phi ban đêm giảm thật (−37 % trên cả hồ), công khai | Chân thực. Thứ được giữ cố định là kết quả của một buổi câu 60 phút (D3) |
| 5 | Chỉ nội suy mật độ, `blendS` 90 s | Thêm luật P7, `blendS` 120 s | Không có P7 thì quần thể cá trễ tới +73 %; có P7 thì lệch ≤ 6 điểm |
| 6 | Một bảng mục tiêu chung | Mục tiêu riêng theo buổi: T1–T10, T9, T27–T30, thêm T37 | Ban đêm trượt 8 cổng của bảng chung |
| 7 | D3 so trung vị thời gian tới Cúp | D3 so số cá loài chủ mỗi phút, buổi câu 60 phút | Trung vị Cúp nhiễu ±20–30 % |
| 8 | Hash độc lập cho từng ô thời tiết, kèm `noRepeat` | Xích Markov có tính bền | Chân thực, và tỉ lệ thời tiết được đặc tả rõ |
| 9 | Đồng hồ suy từ `server_tick` | Message `WorldClock` chỉ dùng số không âm, hiệu chỉnh khi lệch ≥ 0,5 s | `time.Ticker` trễ dần so với giờ thật |
| 10 | PhotoDome + HDR cố định | Trời thủ tục theo vật lý, IBL sinh theo giờ | Ảnh trời in sẵn mặt trời ở một chỗ |
| 11 | Độ đọc được xét một chiều | Xét hai chiều: tương phản đêm và mưa nằm trong [0,8; 1,25] lần ban ngày; thêm bóng cá lúc kéo | Ban đêm có thể dễ đọc hơn ban ngày. **Đã thay ngày 2026-12-04:** người dùng chốt quay về một chiều (≥ 0,8), vì giữ cận trên buộc phải làm mờ nguồn sáng thật và chuẩn hóa độ sáng vật theo nền, trái với chân thực. Độ dễ đọc ban đêm đưa vào playtest. **Thay lần nữa cùng ngày (v2.3):** bỏ tỉ số, dùng sàn tuyệt đối ΔL\* (mục 7), vì ánh sáng đúng vật lý cho tỉ số âm u/mưa ban ngày chỉ 0,1–0,3. **v2.4 (2026-12-08):** sàn tính bằng số pixel đổi thay cho phân vị 95 |
| 12 | D1: 100 % có tín hiệu trong 60 s | ≥ 98 % | Ban ngày hiện chỉ đạt 99,4 % |

## 1. Trải nghiệm người chơi

Vào hồ lúc trưa: nắng, ve kêu, mép nông lăn tăn rô phi.

Khoảng 16 phút sau trời ngả cam, mặt trời xuống thấp, bóng đổ dài. Bọt bắt đầu nổi ngay sát mép bờ, đúng chỗ trước giờ chỉ thấy lăn tăn. Ném sát mép nước thì phao nâng lên rồi kéo đi: một con chép.

Trời tối dần thành ánh trăng, sao hiện, que phát sáng ở đầu phao sáng xanh lá, ếch nhái kêu. Ở bến, cứ khoảng bốn, năm con thì có một con chép; mặt nước gần bờ bớt lăn tăn.

Bình minh có sương mỏng, chim hót. Chép còn ở sát bờ thêm vài phút rồi về chỗ cũ.

Trời âm u, khoảng 10–20 phút sau thì mưa: mặt hồ lấm tấm hạt mưa nhỏ và đều. Cụm lăn tăn của rô phi vẫn phân biệt được với hạt mưa.

## 2. Người chơi nhận ra khác biệt thế nào

| Buổi | Thấy | Nghe | Cá |
|---|---|---|---|
| Bình minh (6 phút) | Trời hồng cam, sương mỏng, mặt trời thấp ở phía đông | Chim | Như chạng vạng |
| Ban ngày (16 phút) | Nắng, mây theo thời tiết | Ve, chim thưa | Như dữ liệu hiện có |
| Chạng vạng (6 phút) | Trời cam rồi tím, bóng dài | Ve chiều | Bọt chép sát bờ (1,0–1,2 bọt/phút), mép nông có 40 % là chép |
| Ban đêm (12 phút) | Trăng, sao, không bao giờ tối đen, phao có que phát sáng | Ếch nhái, dế | Rô phi nghỉ; ở bến 1 trên 4–5 con là chép; mép nông chép khoảng 50 %; trắm chậm hơn một chút |
| Âm u | Trời xám, không có bóng | Gió | v1: không đổi |
| Mưa (cường độ 0,3–1) | Hạt mưa, mặt nước lấm tấm | Mưa trên nước và lá | v1: không đổi |

**Chân thực về sinh học:**
- Rô phi kiếm ăn bằng mắt vào ban ngày, ban đêm nghỉ.
- Chép kiếm ăn mạnh ở chỗ nông lúc chạng vạng và ban đêm.
- Trắm cỏ ăn chủ yếu ban ngày.

**Nguyên tắc chặn:** bóng tối và mưa không làm mất thông tin gameplay (mục 7). Bản đầu còn đòi "không làm game dễ đọc hơn đáng kể"; từ 2026-12-04 ban đêm được phép dễ đọc hơn vì que phát sáng là nguồn sáng thật (mục 10 và PLAN.md mục 16), playtest hỏi có "dễ hơn" phi lý không.

## 3. Cơ chế

### 3.1. Đồng hồ (server quyết)

- Một ngày dài `dayLengthS` = 2 400 s.
- Pha ngày = `(unixS − originUnixS) mod dayLengthS`, đổi sang tick nguyên.
- Phòng đọc `time.Now()` lúc được tạo và mỗi phút một lần, **ngoài hàm bước**. Pond nhận pha ngày làm input của `Step`.
- Khi lệch so với giờ thật từ `resyncDriftS` = 0,5 s trở lên, phòng đặt lại gốc và gửi `WorldClock` mới. Hai khu vực lệch nhau tối đa 0,5 s; chấp nhận được.
- **Protocol:** `WorldClock { uint64 ref_tick; uint32 day_phase_ticks; uint32 day_ticks; }`, gửi trong `Welcome` và mỗi lần hiệu chỉnh. Client tính pha bằng `(day_phase_ticks + (server_tick − ref_tick)) mod day_ticks`. Không có số âm.

### 3.2. Cá theo buổi

- Mỗi buổi trỏ tới một bộ mật độ: `base` (dữ liệu hiện có), `twilight` (bình minh và chạng vạng) hoặc `night`.
- Trong `blendS` = 120 s đầu mỗi buổi, mật độ nội suy tuyến tính từ bộ cũ sang bộ mới.
- `dmax` lấy giá trị lớn nhất qua mọi bộ. P1, P3, P4, G2 giữ nguyên.
- Dấu hiệu xa mồi (G2) tự dời theo mật độ.

**P7 (luật mới).** Áp ở mỗi bước AI khi mật độ đã nội suy khác bước trước:
- **Mật độ giảm:** mỗi cá thể ROAMING ở điểm p có `d_now(p) < d_prev(p)` bị xóa với xác suất `1 − d_now/d_prev`. Xóa lặng lẽ, không phát dấu hiệu G5.
- **Mật độ tăng:** với mỗi mồi và mỗi loài, rút K ~ Poisson(`dmax/100 × πR²`) điểm đều trong đĩa. Một điểm nằm trong vùng giao của nhiều đĩa thuộc về **đĩa của mồi rơi trước** (cùng quy ước `edgeTaken` của P3): chỉ mồi đó được sinh ở điểm này, các mồi khác bỏ qua. Giữ điểm khi `U < max(0, d_now − d_prev)/dmax`; mỗi điểm giữ lại thành một cá thể ROAMING. Trần P2 vẫn áp dụng. (Bản v2 bỏ qua vùng giao ở mọi mồi nên hai phao cách 3 m không được bù: lệch −39 % ở t = 120 s.)
- Cá đã khóa vào mồi không bao giờ bị xóa (B2, B8).

Đo bằng `TestPeriodTrack`, 300 lượt, mồi nằm yên:

| Chuyển buổi | Lệch lớn nhất khi không có P7 | Có P7: lệch tại t=0 → lệch lớn nhất |
|---|---:|---|
| Mép nông, chép: ngày → chạng vạng | −38 % | +6 % → −6 % |
| Mép nông, chép: chạng vạng → ngày | +73 % | −12 % → −12 % |
| Mép nông, chép: đêm → ngày | +46 % | −5 % → −5 % |
| Thềm, chép: ngày → đêm | −21 % | −15 % → −15 % |
| Bến, rô phi: ngày → đêm | +14 % | 0 % → +4 % |
| Mép nông, rô phi: ngày → đêm | +42 % | −11 % → −16 % |

Phần lệch còn lại khi có P7 là sai số tĩnh ở ranh vùng, đã ghi trong backlog; phần lớn sai số này do P4 và đã sửa ngày 2026-12-14 (`docs/content/fish-ai/phase-3-fish-ai.md`).

### 3.3. Thời tiết (server quyết; v1 không tác động lên cá)

- Xích Markov chạy theo ô thời gian `slotS` = 600 s, tính từ mốc 00:00 UTC.
  - Ô đầu tiên lấy từ phân phối dừng.
  - Mỗi ô sau rút bằng `hash(weatherSalt, zoneId, ngày, chỉ số ô)` theo ma trận chuyển trạng thái.
  - Không cần lưu trạng thái. Lúc 00:00 UTC có thể đổi trạng thái đột ngột; chấp nhận.
- **Ma trận chuyển:**

  | Từ \ sang | Trời quang | Âm u | Mưa |
  |---|---|---|---|
  | Trời quang | 0,6 | 0,4 | — |
  | Âm u | 0,35 | 0,4 | 0,25 |
  | Mưa | — | 0,7 | 0,3 |

- **Tỉ lệ thời gian:** trời quang 39 %, âm u 45 %, mưa 16 %. Mỗi đợt kéo dài trung bình 25 / 17 / 14 phút. Cường độ mưa của mỗi ô: U(0,3; 1).
- **Protocol:** `WeatherState { kind; float intensity; uint64 since_tick; uint32 blend_ticks }` gửi trong `Welcome` và trong message `WeatherChanged`. Không gửi dự báo.
- **`weatherSalt`:** ở v1 được dùng giá trị mặc định trong repo. Nếu sau này thời tiết tác động lên cá thì salt phải là bí mật cấu hình (ghi backlog).

## 4. Dữ liệu cấu hình nháp (`assumed`)

`fishing.json`:

```json
"worldClock": {
  "dayLengthS": 2400, "originUnixS": 0, "blendS": 120, "resyncDriftS": 0.5,
  "periods": [
    { "id": "dawn",  "nameVi": "Bình minh",  "startFrac": 0.0,  "fish": "twilight" },
    { "id": "day",   "nameVi": "Ban ngày",   "startFrac": 0.15, "fish": "base" },
    { "id": "dusk",  "nameVi": "Chạng vạng", "startFrac": 0.55, "fish": "twilight" },
    { "id": "night", "nameVi": "Ban đêm",    "startFrac": 0.70, "fish": "night" }
  ]
},
"weather": {
  "slotS": 600, "blendS": 90,
  "states": [
    { "id": "clear",    "nameVi": "Trời quang", "next": { "clear": 0.6, "overcast": 0.4 } },
    { "id": "overcast", "nameVi": "Âm u",       "next": { "clear": 0.35, "overcast": 0.4, "rain": 0.25 } },
    { "id": "rain",     "nameVi": "Mưa",        "next": { "overcast": 0.7, "rain": 0.3 }, "intensity": [0.3, 1.0] }
  ]
}
```

`zones.json`, `densityAt` trong từng vùng. Chỉ ghi giá trị khác `density` gốc:

```json
"landing_bay": { "densityAt": { "night": { "tilapia": 1.26, "common_carp": 1.3 } } },
"reed_edge":   { "densityAt": { "night": { "grass_carp": 2.4 } } },
"margin":      { "densityAt": { "twilight": { "tilapia": 1.0, "common_carp": 1.6 },
                                "night":    { "tilapia": 0.6, "common_carp": 1.0 } } },
"shelf":       { "densityAt": { "twilight": { "common_carp": 0.75 },
                                "night":    { "tilapia": 0.04, "common_carp": 0.8 } } },
"open_water":  { "densityAt": { "night": { "tilapia": 0.015, "common_carp": 0.2 } } }
```

`journalHints[loài].periodHintVi` và `periodHintEn` (thêm 2026-12-14; UI hiện bản tiếng Anh):
- Chép: "Chạng vạng và ban đêm hay vào sát bờ" / "Comes close to the bank at dusk and at night".
- Rô phi: "Ban đêm ít ăn" / "Feeds little at night".

**Tổng số cá trên cả hồ** (đo):

| Buổi | Rô phi | Chép | Trắm |
|---|---:|---:|---:|
| Ngày | 51 | 55 | 52 |
| Chạng vạng / bình minh | 48 | 67 | 52 |
| Đêm | 32 | 65 | 46 |

**Luật kiểm** (cả `validate.mjs` và loader Go):
1. `dayLengthS` trong [120, 7200]; `blendS` trong [5, 600]; `resyncDriftS` trong (0, 5].
2. `periods`:
   - id duy nhất;
   - `startFrac` đầu tiên bằng 0, tăng ngặt, mọi giá trị < 1;
   - mỗi buổi dài ≥ 2 × `blendS`;
   - `fish` thuộc {`base`} ∪ các khóa của `densityAt`.
3. `densityAt`:
   - khóa bộ mật độ hợp lệ;
   - khóa loài thuộc khu vực;
   - giá trị trong [0, 10];
   - ở mỗi bộ, mỗi loài có mật độ > 0 ở ít nhất một vùng.
4. Mỗi bộ mật độ được ít nhất một buổi dùng.
5. `weather`:
   - id thuộc tập client vẽ được;
   - `next` chỉ chứa id đã có, mọi trọng số > 0, tổng bằng 1 ± 1e-9;
   - mọi trạng thái đi tới được nhau;
   - `slotS` ≥ 4 × `blendS`;
   - `intensity` trong (0, 1].
6. Mọi khoảng thời gian chia hết thành số tick nguyên.

**Fixture kiểm thử:** `dayLengthS` 120, `blendS` 5, `slotS` 40.

## 5. Mục tiêu theo từng buổi

Cột "Ngày" là mục tiêu hiện có, giữ nguyên.

### Thời gian chờ

| # | Ngày | Chạng vạng (đo) | Đêm (đo) | Mục tiêu |
|---|---|---|---|---|
| T1 | 12–20 s | 15,5 s; 99,2 % | 19,0 s; 98,7 % | 12–20 s, ≥ 98 % trong 60 s |
| T2 | 20–45 | 25,0 | 30,5 | 20–45 |
| T3 | 20–45 | 35,5 | 38,0 | 20–45 |
| T4 | 20–45 | 43,0 (với chép thềm 0,75) | 44,0 | 20–45 |
| T5 | 20–45 | 40,5 | 42,0 | 20–45 |
| T6 | ≥ 80 % | 94,9 % | 94,9 % | ≥ 80 % |
| T8 | ≥ 90 % | 99,1 % | 96,0 % | ≥ 90 % |

### Tỉ lệ loài của tín hiệu đầu tiên

Mục tiêu ở cột chạng vạng và cột đêm.

| # | Ngày | Chạng vạng: đo → mục tiêu | Đêm: đo → mục tiêu |
|---|---|---|---|
| T10a bến, rô phi | 82–92 | 88,6 → 82–92 | 76,3 → 70–84 |
| T10a2 bến, chép | 8–16 | 11,2 → 8–16 | 23,3 → 16–30 |
| T10b mép nông, rô phi | 65–82 | 57,2 → 50–66 | 45,3 → 38–54 |
| T10b2 mép nông, chép | 14–30 | 40,4 → 35–50 | 49,9 → 42–58 |
| T10c thềm gần, chép | 58–74 | 72,5 → 64–80 | 78,6 → 70–86 |
| T10c2 thềm gần, rô phi | 16–32 | 19,6 → 12–28 | 12,9 → 6–20 |
| T10d thềm xa, chép | 70–86 | 73,8 → 66–82 | 81,6 → 74–88 |
| T10d2 thềm xa, rô phi | 0–18 | 13,9 → 0–20 | 6,3 → 0–14 |
| T10e mép sậy, trắm | 52–68 | 60,8 → 52–68 | 59,8 → 52–68 |
| T10e2 mép sậy, chép | 23–39 | 30,9 → 23–39 | 32,3 → 24–40 |
| T10e3 mép sậy, rô phi | 0–15 | 8,4 → 0–15 | 7,9 → 0–15 |
| T10f ngoài dải sậy, chép | 42–58 | 43,8 → 36–52 | 49,5 → 42–58 |
| T10f2 ngoài dải sậy, trắm | 32–48 | 46,5 → 38–54 | 44,5 → 36–52 |
| T10g nước sâu, chép | 73–88 | 77,0 → 70–85 | 80,7 → 73–88 |

### Bến

| # | Ngày | Chạng vạng | Đêm: đo → mục tiêu |
|---|---|---|---|
| T9a phần tín hiệu là chép | 8–15 % | 10,8 % | 21,5 % → 16–28 % |
| T9b trung vị tới tín hiệu chép đầu tiên | 110–180 s | 147,5 s | 82,5 s → 60–110 s |
| T9b2 có chép trong 300 s | ≥ 70 % | 78,3 % | 95,0 % → ≥ 85 % |

### Dấu hiệu mặt nước

| # | Ngày | Chạng vạng | Đêm | Mục tiêu |
|---|---|---|---|---|
| T27 | ≥ 85 % | 92,0 % | 92,6 % | ≥ 85 % |
| T28 | thềm + bến ≥ 82 % | thềm + bến + mép nông 94,4 % | 94,9 % | Ngày: như cũ. Chạng vạng và đêm: thềm + bến + mép nông ≥ 88 % |
| T29 | ≥ 85 % | 88,1 % | 86,1 % | ≥ 85 % |
| T30 | 2–6 | 2,9–4,7 | 2,2–4,0 | 2–6 ở mọi buổi |
| **T37** (mới): bọt ở mép nông nhìn từ bờ trống | ≤ 0,15/phút | 1,01–1,19 | 0,63–0,73 | Chạng vạng ≥ 0,8; đêm ≥ 0,5; ngày ≤ 0,15 |

### Các cổng khác

- **Đạt cả hai buổi:** T11, T12a–c, T13 (±10 %), T32, T32b, T33, T35.
- **T34 chạng vạng: mục tiêu ≥ 1,25×** (review đồng ý): đo 1,285–1,290× qua 3 seed, 1,286× với chép thềm 0,75. Giờ ăn có nhiều cá hơn nên hai người câu sát nhau ít phải giành cá hơn; chênh khoảng 0,5 s trung vị, người chơi không cảm nhận được. Biên an toàn mỏng (khoảng 0,02×). T34 ban đêm 1,324× đạt ngưỡng cũ ≥ 1,3×. **Thay bởi quyết định 2026-12-12:** T34 ≥ 1,1× ở mọi buổi, cùng luật P8 (`docs/content/fish-ai/crowding.md`).

### D3: một buổi câu 60 phút bắt đầu ở bất kỳ giờ nào

Chỉ số: số cá loài chủ lên bờ mỗi phút, tại điểm câu của loài đó.

| Điểm câu | Ngày / chạng vạng / đêm (con/phút) | So với chỉ ban ngày | Chênh giữa giờ bắt đầu tốt nhất và tệ nhất | Mục tiêu |
|---|---|---|---|---|
| Bến, rô phi | 1,250 / 1,272 / 0,912 | −7,6 % | 6,0 % | ≤ 10 % |
| Thềm, chép | 0,380 / 0,436 / 0,428 | +8,2 % | 3,3 % | ≤ 10 % |
| Mép sậy, trắm | 0,294 / 0,310 / 0,295 | +1,7 % | 0,4 % | ≤ 10 % |
| Mép nông, chép | 0,200 / 0,345 / 0,357 | +45 % | 15,2 % | Miễn: thay đổi có chủ đích |
| Mép nông, rô phi | 0,776 / 0,579 / 0,346 | −24 % | 18,4 % | Miễn: chỗ tốt nhất cho rô phi là bến |

Bản Go có thêm `TestJourneyD3` (trong `internal/session/journey_measure_test.go`) chạy với đồng hồ quay thật, bắt đầu ở 8 pha khác nhau. Mục tiêu: chênh ≤ 10 % ở ba điểm câu của loài chủ. Test cần ít nhất 80 lượt mỗi điểm câu và mỗi pha; ít hơn thì test báo "chưa kiểm chứng" (4 lượt cho chênh 14–24 % chỉ do nhiễu).

**Đo bằng bản Go** (2026-12-03, 100 lượt mỗi điểm câu × 8 pha, phiên 60 phút, bot đánh trúng mọi lần cắn; số cá loài chủ lên bờ mỗi phút):

| Điểm câu | Chênh phiên 60 phút (cổng ≤ 10 %) | Chênh phiên 20 phút (chỉ báo) | Theo buổi so với ban ngày (tức thời) |
|---|---:|---:|---|
| Bến, rô phi | 7,1 % (1,113–1,196) | 18,3 % | bình minh −7 %, chạng vạng +2 %, đêm −24 % |
| Thềm, chép | 2,3 % (0,416–0,426) | 9,7 % | bình minh +8 %, chạng vạng +8 %, đêm +9 % |
| Mép sậy, trắm | 3,1 % (0,304–0,314) | 5,7 % | bình minh 0 %, chạng vạng −1 %, đêm +1 % |

Cả ba đạt cổng. Rô phi ở bến gần cổng nhất (với 80 lượt đo được 7,6 %).

Đo lại 2026-12-15 trên code sau bản sửa luật P4 (`TestJourneyD3 -journey.d3seeds=100`): bến, rô phi 7,7 % (1,115–1,203); thềm, chép 4,0 %; mép sậy, trắm 2,4 %. Cả ba vẫn đạt; theo buổi ở bến: bình minh −7 %, chạng vạng +1 %, đêm −24 %.

Giới hạn của D3 (review): cửa sổ 60 phút luôn chứa ít nhất một chu kỳ 40 phút, nên chỉ số này gần như luôn đạt. Báo thêm, không làm cổng:
- chênh tức thời theo buổi (ví dụ rô phi ở bến ban đêm −27 %);
- chênh trong một phiên 20 phút.

"Không buổi nào cho thêm cá cỡ Cúp" hiểu theo **từng con**: tỉ lệ Cúp của mỗi con không đổi. Số Cúp mỗi phút thì có đổi theo số cá; ví dụ chép ở thềm lúc chạng vạng và đêm nhiều hơn ban ngày khoảng 13 %.

### D4–D8

- **D4:** có P7, **cho cả một phao lẫn hai phao cách 3 m** (số cá trong phần hợp hai đĩa). Sửa ngày 2026-12-03, sau review code Phase 6:
  - **Mốc:** lấy số lớn hơn trong hai giá trị: lệch ổn định trong 60 s trước chuyển buổi, và lệch trong 60 s cuối của cửa sổ [0, `blendS` + 180 s].
  - **Chặn 1:** trong cửa sổ đó, lệch không được vượt mốc quá +8 điểm.
  - **Chặn 2:** lệch cuối cửa sổ không được cao hơn lệch trước chuyển buổi quá +8 điểm.
  - **Lý do:**
    - Sai số tĩnh của quần thể so với tích phân mật độ khác nhau giữa các bộ mật độ. Sau chuyển buổi, quần thể trôi chậm về sai số của bộ mới; đó không phải P7 vượt quá. Vì vậy mốc chỉ lấy "tại t=0" là không công bằng. Trước 2026-12-14 phần lớn sai số này đến từ P4 ở ranh vùng; sau bản sửa P4 nó nhỏ hơn nhiều, nhưng luật mốc vẫn giữ.
    - Nhưng mốc có chứa giá trị cuối cửa sổ, nên chính giá trị cuối phải bị chặn riêng (chặn 2). Đột biến tắt nhánh xóa của P7 đẩy lệch cuối lên +20–22 %, và chặn 2 bắt được đột biến này.
  - Lệch xuống chỉ ghi lại, không chặn.
  - **Khoảng hở đã biết** (2026-12-03, đo với 2 000 pond; **đã đóng 2026-12-14**):
    - **Case:** chép ở mép nông, lúc bình minh chuyển sang ban ngày (mật độ 1,6 → 0,1). Ngày 2026-12-03, chặn 2 đo được +8,7 điểm với một phao, +7,9 với hai phao.
    - **Đo lại 2026-12-14, cùng pond và seed:** code trước bản sửa P4 đã chỉ còn +3,8 và +1,1 điểm, tức dưới ngưỡng 8 do những thay đổi khác từ 2026-12-03. Bản sửa P4 (cá quay ngược hướng khi bước bị từ chối, `docs/content/fish-ai/phase-3-fish-ai.md`) đưa về +1,5 và −0,1, và giảm sai số tĩnh lúc xuất phát (−6,3 % → −2,3 % với một phao). Phần P4 cải thiện rõ nhất ở D4 là trắm mép sậy, không còn tụt 8–10 điểm mỗi lần chuyển buổi.
    - Danh sách `d4KnownGaps` để rỗng; cơ chế chịu tới +12 điểm vẫn giữ cho case mới nếu có.
  - Bản Go ban đầu (v2) đo được một phao ≤ 6 điểm.
- **D5:** T12 bắt đầu đúng lúc chuyển buổi (−60 / 0 / +60 / +120 s): ném lại không nhanh hơn để yên quá 5 %. Review đo với một phao: 100,1–107,7 % (ném lại không bao giờ nhanh hơn). Bản Go phải có, kể cả trường hợp hai phao.
- **D6:** pond tính xác định: test ghi lại rồi phát lại **chuỗi pha** đưa vào pond (pha phụ thuộc các lần hiệu chỉnh đồng hồ), không chỉ seed và gốc.
- **D7:** thời tiết không làm đổi sự kiện cá ở v1.
- **D8:** T36 không đổi.

## 6. Tương tác với nội dung đang có

- **Vai trò các vùng giữ nguyên ở mọi buổi:**
  - thềm dốc vẫn là chỗ tốt nhất cho chép;
  - mép sậy vẫn là chỗ của trắm;
  - bến vẫn cho người mới rô phi.
- **Mép nông** là vùng được lợi.
- **Hạng Cúp** không đổi theo buổi.
- **Số đo Phase 5** cần ghi chú: rô phi chậm hơn khoảng 8 %, chép nhanh hơn khoảng 8 %.

## 7. Đọc phao và dấu hiệu (sàn tuyệt đối, từ v2.3; số pixel, từ v2.4)

**Ánh sáng:** chân thực. Dưới mây, tổng độ rọi không vượt trời quang ở cùng độ cao mặt trời và độ chói tầng mây khớp độ rọi khuếch tán; lấp lánh trăng tỉ lệ cường độ trăng. **Chạng vạng (v2.4):** cảnh không bao giờ tối hơn đêm cùng thời tiết, vì chạng vạng thật luôn sáng hơn ánh trăng còn đêm của game được làm sáng hơn thực tế cho dễ đọc; phần thiếu bù vào tầng mây khi có mây (tầng mây vẫn khớp độ rọi khuếch tán), vào fill khi trời quang. Trước đó, seed 4 tìm ra lúc mặt trời −0,4° dưới mây cảnh không còn ánh khuếch tán nào, và trời quang lúc mọc chỉ bằng nửa đêm trăng. Không chuẩn hóa độ sáng vật theo nền, không thêm trợ giúp phi vật lý để vật dễ đọc hơn. Que phát sáng ban đêm là nguồn sáng thật và được phép rõ hơn ban ngày.

**Cổng (`assumed`):** ảnh chụp 720p ở Low và High, cho mọi buổi × thời tiết và tập giữ lại. Với mỗi đối tượng gate, **ít nhất N = 20 pixel trong ROI có |ΔL\*| ≥ 3** (CIELAB, ảnh sRGB hiển thị, giữa cặp ảnh có/không có đối tượng hoặc trước/sau chuyển động), sau khi trừ số pixel đổi ≥ 3 giữa cặp ảnh nhiễu (hai lần vẽ cùng một cảnh; với phao là cùng khoảnh khắc, với cắn và dấu hiệu là hai lượt cách nhau khoảng 0,3 s, đồng hồ nước và mưa dừng). Lý do chọn: JND của ΔL\* khoảng 1–2 trên nền phẳng; 3 là mức thấy được khi chú ý, chưa phải nổi bật. 20 px ở 720p là một đốm cỡ 4 × 5 px (`assumed`). **Đây là sàn kỹ thuật, chưa phải sàn cảm nhận:** chưa hiệu chỉnh bằng người nhìn, và mặt nước có vân sóng che lấp làm ΔL\* 3 khó thấy hơn trên nền phẳng. Dòng gate dưới 40 px được gắn cờ "sát ngưỡng" (hai lượt cùng code lệch tới 2 lần vì vị trí cá và dấu hiệu rút lại) và đưa vào kịch bản playtest. Cặp nhiễu không thấy hạt và vòng mưa nhấp nháy (mưa đứng yên khi đo); phân biệt lăn tăn với mưa là tiêu chí riêng ở mục 1, chưa đo. Đếm pixel không phụ thuộc cỡ ROI, nên ROI rộng (ví dụ đặt theo quầng đêm) không pha loãng một vật nhỏ — điều phân vị 95 của v2.3 không giữ được (lượt đo 2026-12-08: 31 dòng inset có 149–684 px đổi ≥ 3 mà p95 thấp hoặc bằng 0). Đối tượng gate: phao ở inset, chuyển động cắn ở inset và ở cảnh chính (inset tắt được bằng Z), ba loại dấu hiệu, bóng cá trừ lúc tối (`night` ≥ 1, hoặc độ chói trung bình của nước trong ROI dưới BG_FLOOR = 0,016 Y tuyến tính — mức đã cố định trước mọi lần đo, bằng sàn đêm; v2.5, người dùng chốt 2026-12-09). **Phao đứng yên ở cảnh chính (25 m) chỉ báo cáo:** ở 720p phao chỉ còn 4–24 px kể cả ban ngày; người chơi đọc phao qua inset (camera zoom phao, PLAN.md mục 2.3). **Bóng cá lúc tối không gate:** trên mặt nước gần đen lưng cá thật cũng không hiện; người chơi dựa vào gợn, dây và âm thanh; vẫn đo và báo cáo. Ban ngày, kể cả âm u và mưa, bóng cá vẫn gate. Phân vị 95 của |ΔL\*| vẫn được báo cáo.

**Báo cáo, không gate:** tỉ số Weber tuyến tính so với ngày/quang (cách đo của v2.2). Âm u, mưa và đêm khó đọc hơn trưa nắng là độ khó thật; playtest phải hỏi người chơi có thấy nó bất công không.

Các đối tượng:
- phao và chuyển động cắn ở 25 m;
- ba loại dấu hiệu ở 20 m;
- bóng cá lúc kéo: mặt nước vỡ quanh con cá. Khi lấp lánh của ánh sáng trực tiếp (mặt trời hoặc trăng) sáng hơn bầu trời mà nước lặng phản chiếu thì vẽ lớp sáng (cộng, tỉ lệ ánh sáng trực tiếp), ngược lại vẽ lớp tối (độ đục cố định). Lấp lánh là ảnh của đĩa mặt trời hoặc trăng, nên chỉ phần ánh sáng đi qua mây thành tia mới tạo ra nó: lấp lánh nhân (1 − độ phủ mây) (v2.5, `assumed`); dưới mây phủ kín bóng cá luôn là lớp tối. Xem `AnglerRig.setLight` và `docs/design/phase-6-readability.md` mục 2.4.

**Ban đêm:**
- Sàn sáng tối thiểu là hemispheric fill màu trăng.
- **Sàn sáng có số (`assumed`, chốt 2026-12-03):** luminance tuyến tính trung bình của vùng hồ và bờ trong khung nhìn (ảnh hiển thị sRGB đổi sang Y tuyến tính; vùng (160, 180)–(1120, 600) ở 1280×720, như smoke `--day-cycle`) **≥ 0,016** ở mọi thời tiết ban đêm. Lý do giống `BG_FLOOR` của phép đo tương phản: dưới mã sRGB 34/255, một bước 8-bit đổi Y khoảng 5 %, lượng tử hóa chi phối. Giá trị ánh trăng và hemispheric đạt sàn này nằm trong `skyConfig` của client.
- Dấu hiệu dùng vật liệu có chiếu sáng, không emissive (v2.3): bọt không tự phát sáng.
- Que phát sáng = emissive unlit + billboard quầng sáng additive, chạy được ở Low mà không cần bloom.

**Mưa:**
- Gợn mưa là normal map thủ tục: vòng 5–15 cm, đều, sống khoảng 0,4 s, không thành cụm.
- Lăn tăn của rô phi là vòng 0,3–0,6 m, cụm 3–5 vòng, lặp lại 1–2 s.

**Sương bình minh:** tầm nhìn ≥ 1 km (sương mỏng), vẽ bằng fog mũ với density = 3,912 / tầm nhìn; mưa nhẹ để lại 4–10 km. Thay dòng `fogEnd ≥ 60 m` cũ (fog tuyến tính 5,4–67,5 m lúc bình minh mưa là sương dày, trái với mục 2), theo `docs/design/phase-6-readability.md` mục 2.6, 2026-12-04; cần duyệt bằng ảnh.

## 8. Client: trời và ánh sáng

| | A. Trời thủ tục theo vật lý (**chọn**) | B. Hòa trộn ảnh trời CC0 |
|---|---|---|
| Cách làm | Sky Preetham (`SkyMaterial` của `@babylonjs/materials` 9.x — cần thêm dependency) theo vị trí mặt trời. Mây bằng shader nhiễu, độ phủ theo thời tiết. Ban đêm cần shader riêng cho sao và trăng (Preetham không có). IBL ở **mọi preset kể cả Low**: `ReflectionProbe` chỉ vẽ mái vòm trời (không vẽ cảnh), 32–64 px, cập nhật mỗi 30–60 s, có lọc khi dùng làm IBL. Lý do: nước (albedo 0,012, roughness 0,06) gần như chỉ nhìn thấy qua phản chiếu môi trường, nên Low không được mất IBL | 4–6 HDRI, cross-fade |
| Độ chân thực | Mặt trời, bóng và màu trời khớp nhau ở mọi giờ | Mây thật, nhưng mặt trời nhảy chỗ |
| Dung lượng tải | **−4,4 MB** | +9 MB |
| Chi phí | Khoảng 6–7 ngày (kể cả shader sao/trăng) | Khoảng 3 ngày + 1 ngày asset |

- **Âm thanh:** bản thu CC0 (chim, ve, ếch, dế, mưa), dạng OGG lặp, khoảng 1–1,5 MB, kèm manifest giấy phép. Nếu tải lỗi thì dùng âm tổng hợp.
- **Hạt mưa:** chỉ ở High.

## 9. Chi phí

| Agent | Việc | Ước lượng |
|---|---|---|
| simulation-engineer | Mật độ theo buổi, P7, mục tiêu theo buổi, D3 với đồng hồ quay, D4, D5 | 2–3 ngày |
| server-engineer | Đồng hồ và hiệu chỉnh, xích Markov, protocol, fixture | 1–1,5 ngày |
| game-data | Schema, luật kiểm, loader Go | 0,5–1 ngày |
| web-game-engineer | Trời thủ tục, IBL, mây, sao/trăng, ánh sáng, que phát sáng, bóng cá ban đêm, mưa, tương phản, âm nền | 5–7 ngày |
| asset | Âm thanh CC0 | 0,5–1 ngày |
| qa-engineer | Ảnh chụp, đo tương phản, D-series, smoke với fixture | 2 ngày |

**Bản nhỏ đạt khoảng 80 % giá trị:**
- đồng hồ, bảng cá theo buổi, P7, mục tiêu đo;
- trời Preetham không mây;
- que phát sáng, bóng cá ban đêm;
- âm tổng hợp;
- âm u và mưa (gợn nước + âm thanh).

**Để sau:**
- mây;
- hạt mưa;
- âm thanh thu thật;
- pha mặt trăng;
- đèn đội đầu.

**Ghi backlog:**
- thời tiết tác động lên cá (cần salt bí mật);
- gió;
- sương dày, bão;
- mùa;
- ghi buổi vào `catch_records`;
- dự báo thời tiết.

## 10. Rủi ro

- **Chọn giờ để câu:** lịch là công khai, nhưng chọn giờ chỉ dời được chỗ câu. Chênh tức thời theo buổi được báo ở D3 (tới khoảng 27 % với rô phi ở bến ban đêm); với chép, chạng vạng và đêm nhanh hơn khoảng 13 %.
- **Ném lại lúc chuyển buổi để được lợi:** chặn bằng P7, kiểm bằng D4 và D5.
- **Client tự sửa ánh sáng:** từ v2.3 không còn tỉ số nào giới hạn lợi thế này. Người sửa client có thể làm trời âm u hay đêm sáng như trưa. Chấp nhận: lợi thế chỉ là thị giác, kết quả câu do server quyết định, và client không thể chặn được việc này.
- **Ban đêm có thể dễ đọc hơn ban ngày** (que phát sáng). Đây là đánh đổi đã chấp nhận vì chân thực (2026-12-04); playtest phải hỏi người chơi có thấy ban đêm "dễ hơn" một cách phi lý không.
- **Rô phi ban đêm ít hơn:** có chủ đích và được công khai. Người mới vẫn câu được rô phi trước.

## 11. Tiêu chí playtest

- Không được dặn trước, sau 40 phút ≥ 50 % người chơi nói được "chiều tối chép vào bờ" hoặc "đêm rô phi im".
- Tỉ lệ giật trúng ban đêm và khi mưa chênh ≤ 10 điểm so với ban ngày.
- Không ai nói "tối quá" hay "mưa không thấy gì".
- Người mới vào lúc ban đêm có con cá đầu tiên trong 3 phút.
  - Mô phỏng (2026-12-16, `TestJourneyMeasure -journey.start=night`, bot giật hoàn hảo nên là cận dưới): ở bến, 99,7–99,9 % lượt chạy có cá trong 3 phút, median 0,6 phút, p90 1,8 phút; khoảng một phần năm con cá đầu tiên là chép. Mô phỏng không chặn tiêu chí; người thật vẫn phải thử (`docs/content/progression/phase-5-journal-and-hooks.md` mục 2.1).
- Phân biệt được gợn mưa với lăn tăn của rô phi.

## 12. Còn mở

- T34 lúc chạng vạng: nới ngưỡng xuống ≥ 1,25× (đề xuất), hoặc chỉnh dữ liệu.
- T4 lúc chạng vạng đang nằm đúng biên 45 s.
- D5 chưa đo.
- Phong cách đồ họa (PLAN 16.1) chưa chốt; trời thủ tục hợp với cả hai nhánh.

## 13. Thay đổi so với v2 (sau review lần 2, 2026-12-03)

| Phát hiện | Cách xử lý |
|---|---|
| MAJOR: P7 không sinh cá ở vùng giao khi hai phao câu gần nhau (hai phao cách 3 m ở mép nông: −39 % tại t = 120 s, vẫn −16 % tại t = 300 s) | Điểm ở vùng giao thuộc về đĩa của mồi rơi trước, như `edgeTaken` của P3. D4 và D5 thêm trường hợp hai phao |
| MINOR: D3 cửa sổ 60 phút gần như luôn đạt | Ghi rõ giới hạn; báo thêm chênh tức thời và chênh trong phiên 20 phút; bỏ câu "D3 giới hạn lợi thế ≤ 10 %" ở mục 10; Cúp hiểu theo từng con |
| MINOR: T4 chạng vạng đúng biên | Chép thềm lúc chạng vạng = 0,75 trong dữ liệu (T4 43,0 s, T10b2 39,4 %, T34 1,286×) |
| MINOR: Low mất IBL; probe vẽ cả cảnh gây giật; Preetham không có ban đêm | Probe chỉ vẽ mái vòm trời, 32–64 px, mọi preset, 30–60 s, có lọc. Shader sao/trăng riêng. Chi phí client nâng lên 6–7 ngày |
| MINOR: lập luận chống sửa client bị ngược; Weber không ổn định trên nền tối | Sửa mục 10; đo trên luminance tuyến tính, có sàn cho nền |
| MINOR: D6 phải phát lại chuỗi pha | Sửa D6 |
| T34 chạng vạng | Review đồng ý ≥ 1,25×; ghi biên mỏng. Thay 2026-12-12: ≥ 1,1× mọi buổi (P8, `crowding.md`) |
| D5 | Review đã đo với một phao: ném lại không bao giờ nhanh hơn để yên |
