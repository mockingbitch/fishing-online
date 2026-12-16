# Hệ thống tiến trình Phase 5: Sổ cá và kỷ lục cá nhân

- **Loại:** tiến trình
- **Phạm vi:** Phase 5, chỉ dùng nội dung MVP (1 hồ, 3 loài, câu phao).
- **Phiên bản:** v2 (2026-12-03).
- **Trạng thái:** đã qua một lượt review đối kháng; người dùng đã chốt hướng ở mục 1. Mọi con số là giả định (`assumed`).

Bản v1 (phương án B "Hộp lưỡi mở dần", do agent `game-designer` soạn) bị review bác ở phần hộp lưỡi. Lý do và các thay đổi nằm ở mục 8.

## 1. Quyết định của người dùng (2026-12-03)

- **Phạm vi Phase 5 chỉ gồm phương án A gọn:** sổ cá, hạng cỡ, kỷ lục cá nhân, thống kê.
  - Hộp lưỡi để sau, khi có đủ hai điều kiện:
    - Fish AI có cơ chế "cá nhớ mồi đã chê" hoặc lọc ngay ở bước phát hiện mồi;
    - đã có playtest.
- **Economy** (tiền, cửa hàng, bán cá) và **nâng cấp thiết bị "mạnh hơn"** dời ra khỏi Phase 5. Chỉ mở lại khi có đủ hai điều kiện:
  - có biện pháp chống bot (PLAN 12.4, Phase 7);
  - fight đã được cân bằng lại tới mức người chơi có thể thua.

## 2. Giá trị thật: nói thẳng

Với 3 loài cá và fight hiện tại, tiến trình này giữ chân người chơi khoảng **1 giờ** (ước lượng của review). Mô phỏng trọn vòng ngày 2026-12-03 cho thấy con số này đúng bậc với người chơi đi thẳng tới đúng vùng; phần đuôi dài hơn nhiều (xem bảng).

**Số đo mô phỏng trọn vòng (2026-12-03)**, thay ước lượng cũ 7 / 20 / 30 phút. Test `TestJourneyMeasure` trong `services/server/internal/session/journey_measure_test.go`: room thật, game-data thật, gọi `step()` trực tiếp, 200 lượt chạy mỗi vùng, seed cố định.

Bot đứng một chỗ và ném cố định vào đúng vùng:
- bến: đứng (0; 6), ném thẳng 15 m;
- thềm dốc: góc 130°, phao cách bờ 12 m;
- mép sậy: góc 209°, phao cách bờ 10 m.

Bot giật **hoàn hảo**: nó giật ở tick đầu của cửa sổ take, đọc từ kịch bản cắn mà server giữ, nên không trượt cú cắn nào. Nó kéo cá bằng chính sách "thu dây trừ khi hãm trượt", ở mức hãm ban đầu. Trước mỗi lần ném, sau cooldown của server, bot cộng thêm 3 s thao tác của người (giả định). Vì vậy **mọi thời gian dưới đây là cận dưới**; người thật sẽ chậm hơn.

| Vùng | Loài mục tiêu | Cúp đầu tiên của loài mục tiêu: median / p90 | Cúp đầu tiên của loài bất kỳ: median / p90 | Cá lên bờ mỗi phút | Fight median (cá lên bờ) |
|---|---|---|---|---|---|
| Bến | rô phi | 7,9 / 27,9 phút | 7,2 / 23,1 phút | 1,41 | rô phi 8,9 s |
| Thềm dốc | chép | 28,4 / 86,1 phút | 20,4 / 60,5 phút | 0,53 | chép 60,7 s |
| Mép sậy | trắm cỏ | 37,4 / 121,4 phút | 19,4 / 75,2 phút | 0,46 | trắm 87,6 s |

Ghi chú về độ tin cậy:
- Chạy lại với `-journey.seed=1` ra median 8,4 / 28,4 / 33,8 phút và p90 24,2 / 76,5 / 88,9 phút. Median ổn định trong khoảng ±10 %. p90 dao động tới ±30 % với 200 lượt chạy, nhất là p90 của trắm.
- Ở lượt seed 1, 2/200 lượt chạy ở mép sậy chưa có Cúp trắm sau 240 phút.

**Tỉ lệ hạng trong số cá lên bờ** (30 phút đầu của mỗi lượt chạy):
- Fight hiện tại gần như không làm mất cá: trên 14 364 con cắn câu chỉ mất 1 con (một rô phi cỡ Cúp tuột lưỡi ở thềm dốc), không có lần đứt dây nào.
- Vì vậy tỉ lệ trên cá lên bờ bằng tỉ lệ trên cá cắn câu, và rủi ro ở mục 10 của thiết kế không xảy ra với fight hiện tại.

| Loài (vùng của nó) | Cá lên bờ | Đẹp trở lên | Cúp |
|---|---|---|---|
| Rô phi (bến) | 7 457 | 27,1 % | 7,5 % |
| Chép (thềm dốc) | 2 286 | 25,4 % | 6,3 % |
| Trắm cỏ (mép sậy) | 1 762 | 25,5 % | 6,7 % |

Các số trên nằm trong sai số thống kê quanh 27 % và 7 % (với khoảng 2 000 con, sai số chuẩn khoảng ±1 điểm phần trăm).

Bậc của con số chỉ đổi khi fight được cân bằng lại tới mức người chơi có thể thua. Khi đó phải chạy lại test này.

### 2.1. Vào hồ lúc khác giờ trưa (Phase 6, đo 2026-12-16)

Từ Phase 6 đồng hồ hồ quay thật (ngày 40 phút: bình minh 0–6, ban ngày 6–22, chạng vạng 22–28, đêm 28–40 phút; mật độ chuyển buổi trong 2 phút, `fishing.json` `worldClock`). `TestJourneyMeasure` mặc định vẫn bắt đầu lúc trưa (giây 840 của ngày). Cờ `-journey.start` cho bắt đầu lúc khác. Với `dawn`, `dusk`, `night`, mốc là **giữa phần đã ổn định của buổi** (sau 2 phút chuyển), cùng quy ước với `-fish.crowd.periods`:

| Vào hồ lúc | Giây của ngày | Còn lại của buổi đó | 30 phút đầu chia theo buổi |
|---|---|---|---|
| Trưa (`noon`, mặc định) | 840 | 8 phút ban ngày | bình minh 4, ngày 8, chạng vạng 6, đêm 12 |
| Bình minh (`dawn`) | 240 | 2 phút | bình minh 2, ngày 16, chạng vạng 6, đêm 6 |
| Chạng vạng (`dusk`) | 1 560 | 2 phút | bình minh 6, ngày 10, chạng vạng 2, đêm 12 |
| Đêm (`night`) | 2 100 | 5 phút | bình minh 6, ngày 16, chạng vạng 3, đêm 5 |

Vì ngày chỉ dài 40 phút, "vào lúc đêm" chỉ quyết định **con cá đầu tiên** (nó đến trong vài phút, khi đêm chưa hết). Con Cúp đầu tiên và tỉ lệ hạng trải qua gần hết các buổi, nên chủ yếu đo việc vào giữa chu kỳ ngày, không đo riêng ban đêm.

Cách đo: cùng bot, cùng ba chỗ đứng như bảng trên, **1 000 lượt chạy mỗi vùng mỗi giờ vào**, hai bộ seed độc lập (`-journey.seed=0` và `-journey.seed=1`). Các giờ vào dùng cùng seed, nên so giữa các giờ là so cặp. Mọi thời gian vẫn là **cận dưới** (bot giật hoàn hảo, 3 s thao tác mỗi lần ném). Lệnh:

```bash
cd services/server && go test -count=1 -timeout 30m ./internal/session -run TestJourneyMeasure -v -journey.start=night -journey.seeds=1000 [-journey.seed=1]
```

Không có cờ thì kết quả giữ nguyên từng byte (đã so: bảng 200 lượt lúc trưa trước và sau khi thêm cờ trùng nhau, chỉ khác số dòng của `t.Log` và thời gian chạy). Có cờ thì thêm bảng "spread" (p10, p25, median, p75, p90) cho con cá đầu tiên và con Cúp đầu tiên, và số lượt có cá đầu tiên trong 3 phút.

**Con cá đầu tiên lên bờ** (loài bất kỳ, hạng bất kỳ), median / p90 tính bằng phút, kèm tỉ lệ lượt có cá trong 3 phút. Mỗi ô ghi "bộ seed 0 ; bộ seed 1":

| Vào hồ lúc | Bến (chỗ người mới xuất hiện) | Thềm dốc | Mép sậy |
|---|---|---|---|
| Trưa | 0,5 / 1,1 (100 %) ; 0,5 / 1,3 (99,9 %) | 1,9 / 2,9 (91,0 %) ; 1,8 / 3,0 (90,4 %) | 2,0 / 3,1 (87,1 %) ; 2,1 / 3,1 (88,1 %) |
| Bình minh | 0,5 / 1,1 (100 %) ; 0,5 / 1,3 (99,9 %) | 1,8 / 2,6 (95,6 %) ; 1,7 / 2,6 (95,7 %) | 2,2 / 3,1 (85,1 %) ; 2,2 / 3,1 (86,8 %) |
| Chạng vạng | 0,5 / 1,1 (100 %) ; 0,5 / 1,3 (99,9 %) | 1,8 / 2,6 (95,7 %) ; 1,7 / 2,6 (95,9 %) | 2,2 / 3,1 (85,3 %) ; 2,2 / 3,1 (86,7 %) |
| Đêm | 0,6 / 1,8 (99,7 %) ; 0,6 / 1,8 (99,9 %) | 1,9 / 2,8 (93,4 %) ; 1,9 / 2,7 (94,1 %) | 2,1 / 3,2 (85,3 %) ; 2,1 / 3,1 (84,9 %) |

- Ở bến, bình minh và chạng vạng cho đúng số của trưa vì bến không có mật độ riêng cho hai buổi đó (`zones.json`, `landing_bay.densityAt` chỉ có `night`); cùng seed nên cùng con cá đầu tiên.
- Ban đêm ở bến, con cá đầu tiên là rô phi ở 785 và 783 trên 1 000 lượt (trưa: 900 và 886), còn lại phần lớn là chép (207 và 214; trưa 99 và 112). Rô phi đầu tiên ban đêm có p90 2,6 và 2,7 phút (trưa 1,5 và 1,8).
- Ở thềm dốc và mép sậy, cả bot giật hoàn hảo cũng chỉ có cá trong 3 phút ở 85–96 % lượt chạy, ở mọi giờ. Hai chỗ này không phải chỗ của người mới.

**Con Cúp đầu tiên của loài mục tiêu**, median / p90 (phút), "bộ seed 0 ; bộ seed 1":

| Vào hồ lúc | Bến, rô phi | Thềm dốc, chép | Mép sậy, trắm cỏ |
|---|---|---|---|
| Trưa | 7,4 / 26,9 ; 7,6 / 29,1 | 23,8 / 75,2 ; 24,2 / 76,0 | 31,7 / 96,5 ; 32,6 / 105,2 |
| Bình minh | 7,0 / 24,4 ; 7,7 / 27,1 | 24,6 / 76,1 ; 21,9 / 72,2 | 30,5 / 93,7 ; 31,0 / 92,2 |
| Chạng vạng | 9,1 / 29,9 ; 9,0 / 29,0 | 23,3 / 73,9 ; 21,2 / 68,4 | 29,2 / 100,2 ; 32,0 / 98,3 |
| Đêm | 9,8 / 27,5 ; 9,8 / 27,3 | 22,9 / 71,5 ; 24,2 / 75,7 | 31,2 / 99,8 ; 32,0 / 95,9 |

- Lượt chạy chưa có Cúp loài mục tiêu sau 240 phút: 0–4 trên 1 000 ở thềm và sậy, 0 ở bến.
- Độ lệch giữa hai bộ seed của cùng giờ vào: tới 0,7 phút ở bến, 2,7 phút ở thềm, 2,8 phút ở sậy (tới khoảng 12 %). Chênh giữa các giờ vào ở thềm và sậy nằm trong độ lệch đó, nên **chưa thấy khác biệt** ở hai chỗ này.
- Ở bến, vào lúc chạng vạng hoặc đêm thì Cúp rô phi đến muộn hơn trưa 1,4–2,4 phút (chạng vạng khoảng +20 %, đêm khoảng +30 %), lặp lại ở cả hai bộ seed. Độ trải p25–p75 lúc đêm 4,6–17,6 và 4,7–17,0 phút (trưa 2,8–14,3 và 3,2–15,9).
- Số lúc trưa với 1 000 lượt (median 7,4–7,6 / 23,8–24,2 / 31,7–32,6 phút) cao hơn số 200 lượt mặc định (7,0 / 22,8 / 27,7 phút, chạy cùng ngày). Số mép sậy 200 lượt nằm ở phía thấp của độ lệch mẫu.

**Tỉ lệ hạng trên cá lên bờ** của loài mục tiêu (30 phút đầu, gộp hai bộ seed, tính lại từ các dòng đã làm tròn 0,1 %):

| Vào hồ lúc | Rô phi ở bến: Đẹp trở lên / Cúp | Chép ở thềm | Trắm ở sậy | Mọi loài, mọi vùng |
|---|---|---|---|---|
| Trưa | 27,0 / 7,1 % (67 366 con) | 26,6 / 6,7 % (25 335) | 26,3 / 6,7 % (18 204) | 26,8 / 7,0 % (137 682) |
| Bình minh | 27,0 / 7,0 % (72 454) | 26,8 / 7,0 % (24 718) | 26,4 / 6,8 % (18 343) | 26,8 / 7,0 % (141 540) |
| Chạng vạng | 27,2 / 7,2 % (67 162) | 26,7 / 7,1 % (25 429) | 26,5 / 7,0 % (18 218) | 27,0 / 7,1 % (137 527) |
| Đêm | 26,9 / 6,9 % (71 904) | 26,4 / 6,8 % (24 751) | 26,1 / 6,8 % (18 127) | 26,6 / 6,8 % (141 075) |

Giờ vào không đổi tỉ lệ hạng: cân nặng rút đều và hạng không theo buổi. Cá mất trong fight vẫn gần như không có: 6 rô phi tuột lưỡi ở bến trên 278 892 rô phi cắn câu ở bến (cả bốn giờ vào) (bình minh 1, chạng vạng 2, đêm 3; trưa 0), không lần nào đứt dây.

**So với mục tiêu:** PLAN.md mục 2.6 và 3.3 đòi người mới câu được con cá đầu tiên trong 3 phút; `docs/content/world/day-night-weather.md` mục 11 đòi điều đó cả khi vào lúc đêm. Ở bến, bot đạt ở 99,7–99,9 % lượt chạy khi vào lúc đêm (trưa 99,9–100 %), median 0,6 phút. Mô phỏng vì vậy **không chặn** tiêu chí này. Nhưng bot giật hoàn hảo, nên đây chỉ là điều kiện cần. Tiêu chí vẫn chỉ playtest trả lời được: nó còn tùy người mới giật trúng rô phi ban đêm thế nào, và ban đêm một phần năm con cá đầu tiên là chép (fight median khoảng 63 s thay cho 9 s). Thời gian tới Cúp vẫn chưa có mục tiêu (mục 7).

Nó không phải "động lực lâu dài" theo mục tiêu Phase 5 của PLAN. Động lực lâu dài cần ít nhất một trong ba thứ, đều nằm ngoài Phase 5:
- thêm nội dung (ngoài phạm vi MVP);
- economy (cần chống bot trước);
- fight có thể thua (cần playtest trước).

## 3. Trải nghiệm người chơi

**Lần đầu mở sổ cá** (phím J): người chơi thấy ba ô bóng đen. Mỗi ô có một gợi ý nơi sống và một mô tả tín hiệu phao, ví dụ "Ăn rỉa quanh bến, phao nhấp liên tục".

**Bắt được con đầu tiên của một loài:** ô đó sáng lên, kèm số con đã bắt, cân nặng lớn nhất và ngày bắt con đầu tiên.

**Mỗi con cá lên bờ đều được xếp hạng:** Thường, Đẹp hoặc Cúp.
- Cá cỡ Cúp có âm báo riêng, kèm huy hiệu trong dòng thông báo cho cả hồ.
- Cá vượt kỷ lục cũ của chính người chơi thì hiện dòng "Kỷ lục cá nhân mới" kèm âm ngắn. Thông báo này chỉ người đó thấy.

**Dấu mốc** (cũng là phần "achievements" của Phase 5):
- con đầu tiên của từng loài;
- đủ cả 3 loài;
- con cỡ Cúp đầu tiên của từng loài.

## 4. Cơ chế

**Hạng cỡ:**
- Tính theo `frac = (w − min)/(max − min)`, trên phân bố cân nặng **đều** hiện có. Fight không đổi gì.
- Ngưỡng: Đẹp khi `frac ≥ 0,73`, Cúp khi `frac ≥ 0,929`. Tỉ lệ tương ứng khoảng 27 % và 7 %.
- Server quyết định hạng lúc cá lên bờ.

**Kỷ lục cá nhân:** cân nặng lớn nhất theo loài của người chơi đó.

**Sổ cá được tính từ `catch_records` cộng game-data**, ở hai chỗ:
- Endpoint đọc `GET /api/v1/me/journal`.
- Bộ nhớ của chỗ ngồi trong phòng (để quyết định "kỷ lục mới" và "dấu mốc mới" lúc cá lên bờ):
  - nạp **ngoài vòng tick** khi người chơi vào hồ;
  - **gộp thêm các bản ghi đang chờ ghi** của người chơi đó trong `CatchWriter`, để không mất kỷ lục hay dấu mốc khi database chậm.

**Khi sổ cá chưa nạp xong:**
- Cá vẫn lên bờ bình thường.
- "Kỷ lục mới" và "dấu mốc mới" của con cá đó được tính lại khi nạp xong, và gửi muộn nếu đúng là mới.

**Chấp nhận mất** khi `CatchWriter` bỏ một bản ghi (lỗi vĩnh viễn, hoặc server tắt mà hàng đợi chưa ghi kịp):
- Kỷ lục hay dấu mốc của con cá đó có thể không còn sau lần vào lại.
- Không có vật phẩm nào phụ thuộc vào nó.
- Mỗi lần mất đều có log.

**Gợi ý nơi sống** đặt trong `zones.json` theo từng hồ, không đặt trong `species.json`.

**Phân quyền:**
- Server quyết định hạng cỡ, kỷ lục và dấu mốc.
- Client không gửi gì mới. Phase này không có input nào mới từ client.

## 5. Dữ liệu cấu hình nháp (assumed)

`progression.json` (file mới):

```json
{
  "balanceStatus": "assumed",
  "weightClasses": [
    { "id": "normal", "nameVi": "Thường", "fromFrac": 0.0 },
    { "id": "good",   "nameVi": "Đẹp",    "fromFrac": 0.73 },
    { "id": "trophy", "nameVi": "Cúp",    "fromFrac": 0.929 }
  ],
  "stamps": [
    { "id": "first_tilapia",      "when": { "species": "tilapia",     "minCount": 1 } },
    { "id": "first_common_carp",  "when": { "species": "common_carp", "minCount": 1 } },
    { "id": "first_grass_carp",   "when": { "species": "grass_carp",  "minCount": 1 } },
    { "id": "journal_complete",   "when": { "allSpecies": true,       "minCount": 1 } },
    { "id": "trophy_tilapia",     "when": { "species": "tilapia",     "minClass": "trophy" } },
    { "id": "trophy_common_carp", "when": { "species": "common_carp", "minClass": "trophy" } },
    { "id": "trophy_grass_carp",  "when": { "species": "grass_carp",  "minClass": "trophy" } }
  ]
}
```

`zones.json`, thêm vào khu vực `freshwater_lake_01`:

```json
"journalHints": {
  "tilapia":     { "hintVi": "Ăn rỉa quanh bến, phao nhấp liên tục", "region": "landing_bay" },
  "common_carp": { "hintVi": "Thích thềm dốc, nâng phao rồi kéo đi", "region": "shelf" },
  "grass_carp":  { "hintVi": "Lảng vảng trước bãi sậy, kéo phao đi ngang", "region": "reed_edge" }
}
```

**Luật kiểm**, ở cả `validate.mjs` và loader Go:
- `fromFrac` tăng dần, bắt đầu từ 0, mọi giá trị nằm trong [0, 1).
- Mọi id loài, id vùng và `minClass` được tham chiếu đều tồn tại.
- Mỗi loài của khu vực có đúng một gợi ý.
- Id của dấu mốc là duy nhất.
- **Điều kiện của dấu mốc chỉ được nới, không được siết.** Lý do: dấu mốc được suy ra từ dữ liệu, nên siết điều kiện sẽ thu hồi dấu mốc người chơi đã có.

## 6. Protocol và endpoint (mức khái niệm, chờ `game-architect` duyệt)

- `GET /api/v1/me/journal` trả về:
  ```
  { species:[{id, count, bestG, bestAt, firstAt, classesSeen[]}],
    stamps:[{id, at}],
    stats:{totalCatches, totalG} }
  ```
  - Chỉ đọc, phải có cookie hợp lệ.
  - Có thể cần index `catch_records (player_id, fish_species_id, weight_g DESC)` (migration 0003).
- `FishingResult` hiện đang broadcast cho cả phòng. Message này chỉ thêm `weight_class`, vì người khác vẫn được thấy hạng cỡ.
- Thông tin riêng của chủ phao (`personal_best`, `new_stamps[]`) đi trong **một message riêng chỉ gửi cho chủ phao**, để không lộ cho người khác.
- Không có message mới từ client lên server.
- **Giới hạn của thống kê:** `catch_records` chỉ có cá đã lên bờ, nên chưa có tỉ lệ thành công hay số lần đứt dây.

## 7. Tiêu chí playtest

**Đo bằng mô phỏng hoặc test:**
- Với ngưỡng 0,73 và 0,929 trên phân bố đều, tỉ lệ hạng Đẹp và Cúp nằm trong 27 % ± 2 và 7 % ± 1, trên ≥ 10 000 mẫu.
  - Phần lấy mẫu cân nặng được kiểm ở bước 1 của thiết kế (loader và test tỉ lệ).
  - Trên cá **lên bờ** của mô phỏng trọn vòng, 2026-12-03: **đạt trong sai số mẫu**. Không loài nào trong mô phỏng có ≥ 10 000 con lên bờ (rô phi ở bến 7 457 con: 27,1 % và 7,5 %). Fight hiện tại không làm lệch tỉ lệ, vì gần như không mất con cá nào (mục 2).
- Mô phỏng trọn vòng (chờ, giật, fight) thời gian tới con Cúp đầu tiên ở mỗi vùng, rồi ghi số đo thật vào tài liệu này.
  - **Đã làm, 2026-12-03.** Số đo ở mục 2. Bot giật hoàn hảo nên đây là cận dưới.
  - Lệnh chạy: `cd services/server && go test -count=1 ./internal/session -run TestJourneyMeasure -v`. Khoảng 40 s, đã nằm trong `make test`, tự bỏ qua dưới `-race`.
  - Chưa có tiêu chí đạt/không cho thời gian tới Cúp, vì v2 đã bỏ mục tiêu "30–90 phút".
  - Vào hồ lúc bình minh, chạng vạng, đêm (cờ `-journey.start`, 1 000 lượt × hai bộ seed): **đã đo 2026-12-16**, số ở mục 2.1. Không có `-journey.seeds` thì mặc định 200 lượt; một lần chạy 1 000 lượt mất khoảng 70 s trên máy 56 luồng đang tải.

**Quan sát người thật:**
- ≥ 50 % người chưa bắt được trắm cỏ ra mép sậy trong 10 phút sau khi đọc gợi ý trong sổ.
- Khi được hỏi vì sao muốn chơi tiếp, đa số nhắc tới một ô còn trống hoặc một ô Cúp trong sổ.
- Ghi lại sau bao lâu người chơi thấy "đã xong" sổ cá. Con số này đo trực tiếp giới hạn của Phase 5.

**Bot:** chạy 8 giờ không làm đổi trạng thái nào người khác thấy, ngoài thông báo cá lên bờ.

## 8. Thay đổi so với v1 (sau review đối kháng 2026-12-03)

| Phát hiện | Cách xử lý |
|---|---|
| MAJOR: hiệu ứng lưỡi gần như không nhận ra được. Cá chê mồi rồi thử lại, nên hệ số bị pha loãng; ở bến, lưỡi to vẫn để 57 % số cú cắn là rô phi | Bỏ hộp lưỡi khỏi Phase 5. Ghi backlog, kèm điều kiện cần cơ chế mới trong Fish AI |
| MAJOR: lưỡi cơ bản bị lấn át; chỉnh mạnh hơn thì thềm dốc thành thừa | Như trên. Thiết kế sau phải có cái giá đặt lên chính loài mục tiêu |
| MAJOR: đường cong cân nặng k = 2,2 không cần, và làm mất những đợt chạy dài của chép | Bỏ đường cong. Hạng cỡ dùng ngưỡng 0,73 và 0,929 trên phân bố đều |
| MAJOR: mục tiêu "30–90 phút tới Cúp" lệch 5–10 lần; tiến trình chỉ khoảng 1 giờ | Nói thẳng ở mục 2. Bỏ mục tiêu cũ; mô phỏng trọn vòng rồi ghi số thật |
| MAJOR: lưỡi nhỏ xóa khoảnh khắc đặc trưng của rô phi | Bỏ cùng hộp lưỡi |
| MAJOR: mở khóa và kỷ lục lệch DB khi `CatchWriter` bất đồng bộ | Nạp sổ cá ngoài tick, gộp bản ghi đang chờ ghi, định nghĩa rõ trường hợp chưa nạp xong và trường hợp chấp nhận mất. Không còn vật phẩm phụ thuộc vào sổ cá |
| MINOR: `FishingResult` broadcast cho cả phòng | Thông tin riêng đi trong message riêng cho chủ phao |
| MINOR: `habitatHintRegion` đặt trong `species.json` | Chuyển gợi ý sang `zones.json` |
| MINOR: Cúp rô phi không làm trận nặng hơn | Không hứa điều đó; Cúp chỉ thể hiện bằng âm thanh và huy hiệu |
| MINOR: tỉ lệ rô phi nền ở bến ghi sai; mục tiêu chờ lỏng hơn PLAN | Không còn áp dụng sau khi bỏ hộp lưỡi |
| MINOR: chọn cân nặng bằng cách bỏ cá sớm | Ghi vào nợ bot. Chỉ có lợi cho chính tài khoản đó |
