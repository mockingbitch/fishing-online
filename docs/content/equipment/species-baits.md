# Mồi theo loài, đề xuất v2: một lần thăm dò "ngô" trong buổi playtest ba loài

Loại: thiết bị (mồi) và Fish AI (luật để ý mồi B1′)
Phạm vi: sau MVP, Phase 6, mục "New equipment"
Trạng thái: v2.1 (2026-12-12). Người dùng chọn **bản thăm dò D** ngày 2026-12-12. Review vòng 1 (v1): 0 BLOCKER, 8 MAJOR; review vòng 2 (v2): 0 BLOCKER, 8 MAJOR, sửa ở mục 12 (mục 12 thắng mọi chỗ khác trong tài liệu khi mâu thuẫn).

**Kết luận, nói thẳng:** chưa nên đưa mồi cho người chơi trước buổi playtest ba loài. Bằng chứng ở mục 0.2 và mục 5. Ba lý do:
- Ra khỏi bến thì người chơi gần như không nhận ra ngô có tác dụng.
- Ở bến, tỉ lệ rô phi khi câu ngô (65 %) còn cao hơn mức 57 % đã khiến hộp lưỡi bị bác.
- Khi đông người, mồi chuyên làm chờ vượt 60 s.

Câu hỏi duy nhất còn mở là người chơi có cảm nhận được nhịp cắn thưa hơn hay không, và chỉ playtest trả lời được. Đề xuất chính vì vậy là **bản thăm dò rẻ**, theo gợi ý của reviewer:
- luật B1′;
- trường `CastRequest.bait_id`;
- chọn mồi bằng tham số URL dành cho dev;
- chỉ có ngô, chỉ qua fixture;
- thử trong một phần 10 phút của buổi playtest ba loài còn nợ.

Không làm HUD, hình mồi, âm thanh hay localStorage. Ước khoảng 2,5–3,5 ngày.

Nếu người dùng không muốn kéo dài buổi playtest (hiện khoảng 100 phút mỗi người), thì không làm gì về mồi cho tới sau buổi đó.

Tôi không sửa repo. Mọi đo đạc chạy trên bản sao `/tmp/claude-1000/s/539459523033/scratchpad/bait/repo/`. Mọi tham số là `assumed`. Số đo lấy từ code Go thật với bot giật hoàn hảo, chưa có playtest.

## Thay đổi so với v1

| # | Phát hiện của review | v2 |
|---|---|---|
| 1 | Dấu hiệu "rô phi lăn tăn quanh phao mà không ăn" gần như không có | Bỏ khỏi mục 1, mục 2, TB11 và P-B5. Đo lại; phản hồi thật là "ít lăn tăn hơn, ít cú cắn hơn" (mục 2). Bọt chép trong 2 m quanh phao gần như không đổi theo cách đếm của tôi (mục 5.4), nên không hứa "bọt chép nhiều hơn" |
| 2 | Đông người thì bộ lọc yếu đi hoặc lệch | Đo nhóm 4 và 6 người, cả nhóm cùng câu ngô lẫn một người câu ngô giữa nhóm câu cám (mục 5.5). Nói thẳng: với P8 hiện tại, mồi chuyên không dùng được ở chỗ đông. Không sửa P8 trong bản thăm dò; "P8 theo lớp" là phương án để quyết sau playtest |
| 3 | "Mồi cám không thua mồi chuyên" phụ thuộc thời gian fight | Viết lại mục 3. Đo với fight ×1, ×2, ×3 và với người chủ động bỏ cá không muốn. Tính chất đứng vững là: ở thềm (chỗ của chép), mồi cám luôn cho nhiều chép mỗi phút hơn ngô (0,85–0,97); chỗ tốt nhất để câu chép vẫn là thềm với mồi cám. Ở chỗ nước lẫn nhiều loài, ngô nhiều chép hơn mồi cám, kể cả ở mép nông (1,03–1,17); đó là chủ đích, không phải lỗi |
| 4 | TB3, TB6, TB7 nằm trong nhiễu; số 104,1 % không có nguồn | Mọi mục tiêu tính trên 10 khối seed, kèm ± SE, ngưỡng cách số đo ≥ 2 SE. Số 104,1 % ở v1 là lỗi của tôi, không có nguồn; bỏ. T12 mới: lớn nhất 102,4 ± 1,4 % |
| 5 | Lá vi phạm PLAN 2.6 và T6 | Bỏ lá khỏi v1, ghi backlog (mục 7) |
| 6 | Ra khỏi bến thì khác biệt gần như không nhận ra | Thu hẹp tuyên bố: chỉ ở bến, và chủ yếu qua nhịp cắn. So sánh mù 8 phút cho 86–90 % lượt ít rô phi hơn, nhưng chỉ 63–69 % lượt có nhiều chép hơn. Nói rõ ngô ở bến là 65 % rô phi, cao hơn mức 57 % của hộp lưỡi bị bác |
| 7 | Không được đóng C+ | Giữ C+ mở. Mồi áp như nhau cho phao và đáy, nên không tạo lý do chọn câu đáy. Bản thăm dò không động tới điều kiện của C+ |
| 8 | MINOR | Mục 1 viết theo tỉ lệ thật. Bỏ hình mồi (client chưa vẽ lưỡi, nước đục). Bản đầy đủ gửi `bait_id` trong `FishingState` cho chủ phao và kiểm localStorage với `zones[].baits`. Harness mới cố định hệ số trong code và ghi lệnh cho từng bảng (mục 9). Nghi vấn G4 của trắm đi qua phao lá: không đo, vì lá đã bỏ |
| 9 | Có phương án rẻ hơn hẳn | Lấy làm phương án chính (D, mục 0) |

## 0. Phương án

### 0.1. So sánh

| | A. Mồi đầy đủ: ngô và lá, HUD, âm thanh (v1) | B. Hệ số ở B4 | C. Mồi sống cho cá lóc | **D. Thăm dò: B1′, chỉ ngô, qua fixture, tham số dev (chọn)** |
|---|---|---|---|---|
| Người chơi có | Chọn mồi bằng phím N | Gần như không khác | Rình cá lóc | Không có gì (dữ liệu thật chỉ có mồi cám); người điều phối đổi mồi trong buổi playtest |
| Bằng chứng chống | Mục 0.2 | Bến, ngô: 89 → 81 % rô phi (bị loãng) | Mép sậy lúc chạng vạng: trung vị chờ 103 s, chỉ 64 % lượt có cắn trong 180 s | Chưa biết người chơi có nhận ra không; đó đúng là câu hỏi cần trả lời |
| Công | khoảng 6–7 ngày | Ít | Lớn | **khoảng 2,5–3,5 ngày** |
| Kết luận | Để sau playtest, và chỉ khi P-B1 đạt | Bỏ | Để sau playtest cá lóc và quyết định T12d | **Chọn** |

### 0.2. Vì sao chưa nên làm A trước playtest

- **Ngoài bến, người chơi khó nhận ra.** Phiên 10 phút, ngô so với mồi cám, phần lượt ngô ra nhiều chép hơn:
  - bến 67–74 %;
  - mép nông 34–44 %;
  - thềm 27–30 %.
- **Ở bến, tỉ lệ rô phi vẫn cao.** Cú cắn đầu tiên là rô phi ở 65 % lượt (ngày) và 52 % (đêm). Mức đó không tốt hơn hộp lưỡi bị bác (57 %). Thứ mới duy nhất là nhịp: rô phi cắn 1,27 → 0,61 lần mỗi phút. Người chơi có cảm nhận được nhịp đó không thì chưa có dữ liệu.
- **Đông người, mồi chuyên chịu thiệt nặng hơn mồi cám.** Bốn người cùng câu ngô ở bến chờ 66,9 s, sáu người 85,7 s. Cùng số người câu mồi cám chỉ chờ 24,7 s và 30,1 s. Cả hai mức của ngô vượt PLAN 2.6.
- **Cân bằng phụ thuộc thời gian fight**, mà fight chưa được cân bằng lại (nợ Phase −1/2). Ví dụ ngô/mồi cám ở mép nông ban ngày là 1,11 với fight ×1 và 1,17 với fight ×2.

## 1. Trải nghiệm người chơi

**Ở bản thăm dò (buổi playtest):** người chơi không chọn gì. Ở phần I, người điều phối cho câu 8 phút ở bến với mồi cám và 8 phút với ngô, thứ tự đổi giữa các người, không báo đổi gì. Sau đó hỏi: "Hai lượt khác nhau thế nào?"

**Nếu đi tiếp thành bản đầy đủ (sau playtest), theo tỉ lệ thật:**

Minh câu ở bến. Mồi cám cho phao nhấp liên tục; mười phút được khoảng 13 con rô phi và 1–2 con chép. Cậu đổi sang ngô. Phao im hẳn: mười phút chỉ khoảng 9 cú cắn, một nửa trong số đó vẫn là rô phi, nhưng có khoảng 3 con chép.

Ra thềm dốc, ngô cho khoảng 75 % cú cắn là chép, so với 67 % khi câu mồi cám, nhưng mỗi lần chờ lâu hơn khoảng 10 s. Người bạn ngồi cạnh câu mồi cám có số chép mỗi phút bằng khoảng 1,15 lần của Minh.

Chạng vạng ở mép nông: ngô cho 62 % chép, mồi cám 39 %.

## 2. Điểm khác biệt (thứ người chơi có thể nhận ra)

| Ở đâu | Đo được | Người chơi có thể nói |
|---|---|---|
| Bến | Cú cắn mỗi 10 phút 14,5 → 9,4. Rô phi 12,8 → 6,3. Gợn lăn tăn trong 2 m quanh phao mỗi phút chờ 2,03 → 0,83. So sánh mù 8 phút: 90 % (ngày) và 86 % (đêm) lượt ngô có ít rô phi hơn | "Phao im hơn, ít rô phi rỉa hơn" |
| Bến | Chép mỗi 10 phút 1,66 → 3,07, nhưng chỉ 63–69 % lượt 8 phút có nhiều chép hơn | "Có vẻ nhiều chép hơn" (yếu) |
| Mép nông, thềm | Ít cú cắn hơn; số chép gần như bằng hoặc ít hơn | Khó nhận ra (mục 0.2) |

Tín hiệu phao, chuông, cửa sổ giật và fight không đổi. Bọt chép sát phao không tăng theo cách đếm của tôi (mục 5.4), nên không dùng làm điểm khác biệt.

## 3. Cơ chế

**B1′, có điều kiện:**
- Lần đầu một cá ROAMING ở trong `notice.radiusM` của một mồi đã lắng loại k, server rút `U < attraction[k][loài]` một lần và ghi kết quả theo cặp (cá thể, loại mồi).
- Cá "không ăn loại k" bỏ qua mọi mồi loại k. B1 chọn mồi gần nhất mà cá chịu ăn.
- Hệ số bằng 1 thì không rút số nào. B4 bỏ phép nhân `attraction` (hiện luôn bằng 1).
- Đã kiểm trên bản sao có B1′:
  - golden câu phao `TestFloatGolden` (fishing) và `TestFloatGoldenRoom` (session) trùng hash;
  - toàn bộ `go test ./internal/fish` đạt, gồm T1–T36.

  Dữ liệu thật chỉ có mồi cám, nên luật này không làm gì với hồ thật.

**Tính chất đứng vững, và tính chất không đứng vững** (v1 viết sai phần này):
- **Đứng vững (mục 5.2):** ở thềm, chỗ của chép, mồi cám cho nhiều chép mỗi phút hơn ngô ở mọi buổi, với fight ×1, ×2, ×3 và với người bỏ cá không muốn: tỉ số 0,848–0,966, cách 1,0 nhiều SE.
- **Đứng vững:** chỗ tốt nhất để câu chép vẫn là thềm với mồi cám. Ngô ở bến hoặc mép nông chia cho thềm với mồi cám ra 0,70–0,95. Biên mỏng nhất: ngô ở bến ban đêm với fight ×3 là 0,95.
- **Không đứng vững với mọi fight:** "ở chỗ nước lẫn, mồi cám không thua". Ngô hơn mồi cám ở bến (1,29–1,83) và ở mép nông ban ngày, chạng vạng (1,03–1,17). Mức hơn này là mục đích của ngô, không phải lỗi; nhưng nó đổi theo thời gian fight, nên phải đo lại sau khi cân bằng fight.
- **Người giỏi bỏ cá không muốn** (giật trượt, chỉ mất cooldown): ngô càng thua ở thềm (0,85–0,93).

**Server quyết định toàn bộ.** Client gửi `CastRequest.bait_id` như một ý định, giống `method`.
- Rỗng nghĩa là mồi đầu tiên trong `zones[].baits` (mặc định).
- Id lạ hoặc không có trong khu vực bị từ chối.
- `catch_records.bait_id` ghi mồi thật của lượt ném (cột đã có, không đổi schema).

**Bản thăm dò ở client:** đọc `?bait=corn` từ URL rồi gửi trong mọi `CastRequest`. Không có UI.

**Bản đầy đủ (sau playtest):** chip HUD và một âm thanh; `bait_id` gửi trong `FishingState` cho chủ phao để HUD không lệch khi kết nối lại hoặc mở tab thứ hai; client kiểm id lưu trong localStorage với `zones[].baits`. Không vẽ mồi, vì client chưa vẽ lưỡi và nước đục.

## 4. Dữ liệu cấu hình nháp (mọi giá trị `assumed`)

Chỉ có trong fixture `bait-probe`. Dữ liệu thật không đổi.

```json
"baits": [
  { "id": "basic_bait", "nameVi": "Mồi cám",
    "attraction": { "tilapia": 1, "common_carp": 1, "grass_carp": 1, "snakehead": 1 } },
  { "id": "corn", "nameVi": "Ngô hạt",
    "attraction": { "tilapia": 0.4, "common_carp": 0.7, "grass_carp": 0.5, "snakehead": 0.1 } }
]
```

Thêm vào `freshwater_lake_01`, chỉ trong fixture: `"baits": ["basic_bait", "corn"]`.

Luật kiểm tra:
- `attraction` trong [0, 1];
- mồi đầu tiên của khu vực bằng `defaultLoadout.bait` và bằng 1 với mọi loài;
- khu vực không khai báo `baits` thì chỉ có mồi mặc định.

## 5. Số đo

Hệ số: ngô {0,4; 0,7; 0,5}. Fight theo trung vị của bot Phase 5 (rô phi 8,9 s, chép 60,7 s, trắm 87,6 s), cộng 8 s. Dạng ghi: trung bình ± SE.

### 5.1. Phần chép trong cú cắn đầu tiên, và trung vị chờ

10 khối seed × 1 000 lượt ném mỗi ô.

| Chỗ | Ngày | Chạng vạng | Đêm |
|---|---|---|---|
| Bến | 11,5 → 32,1 %, +20,6 ± 0,5 điểm; chờ 15,3 → 26,2 s | +22,4 ± 0,5; 15,4 → 26,6 s | 23,8 → 48,4 %, +24,6 ± 0,6; 18,8 → 28,9 s |
| Mép nông | 21,7 → 41,0 %, +19,3 ± 0,6; 23,4 → 43,0 s | 39,4 → 61,7 %, +22,3 ± 0,7; 24,4 → 33,5 s | 51,0 → 66,7 %, +15,8 ± 0,7; 30,4 → 40,8 s |
| Thềm gần | 67,5 → 74,9 %, +7,4 ± 0,6; 36,5 → 46,7 s | +8,2 ± 0,5; 34,9 → 43,1 s | +5,0 ± 0,6; 38,0 → 46,9 s |
| Thềm xa | +6,3 ± 0,6; 39,1 → 49,5 s | +6,5 ± 0,5; 43,6 → 55,1 s | +3,9 ± 0,7; 44,5 → 56,2 s |

### 5.2. Chép mỗi phút, ngô / mồi cám cùng chỗ

Phiên 30 phút, 10 khối × 60 phiên. SE của tỉ số từ 0,006 đến 0,041.

| Chỗ, buổi | Fight ×1 | ×2 | ×3 | Bỏ cá không muốn |
|---|---|---|---|---|
| Thềm gần, ngày / chạng vạng / đêm | 0,874 / 0,930 / 0,903 | 0,933 / 0,944 / 0,931 | 0,952 / 0,965 / 0,954 | 0,867 / 0,927 / 0,874 |
| Thềm xa | 0,881 / 0,882 / 0,873 | 0,897 / 0,933 / 0,915 | 0,953 / 0,966 / 0,920 | 0,864 / 0,868 / 0,848 |
| Mép nông | 1,108 / 1,068 / 0,948 | 1,167 / 1,099 / 0,972 | 1,149 / 1,095 / 0,972 | 1,058 / 1,028 / 0,911 |
| Bến | 1,807 / 1,822 / 1,433 | 1,796 / 1,832 / 1,375 | 1,732 / 1,667 / 1,340 | 1,635 / 1,654 / 1,290 |

Ngô ở chỗ lẫn so với thềm gần với mồi cám (chỗ tốt nhất cho chép):

| So sánh | Fight ×1 / ×2 / ×3 / bỏ cá |
|---|---|
| Bến, ngày | 0,78 / 0,82 / 0,86 / 0,79 |
| Bến, chạng vạng | 0,70 / 0,74 / 0,76 / 0,72 |
| Bến, đêm | 0,92 / 0,93 / 0,95 / 0,89 |
| Mép nông, chạng vạng | 0,87 / 0,91 / 0,93 / 0,87 |
| Mép nông, đêm | 0,81 (fight ×1) |

### 5.3. Người chơi có nhận ra không

**So sánh mù ở bến**, 4 000 cặp phiên, fight ×1:

| Độ dài | Ngô ít rô phi hơn | Ngô ít cú cắn hơn | Ngô nhiều chép hơn |
|---|---|---|---|
| 5 phút, ngày / đêm | 85 / 79 % | 86 / 79 % | 59 / 54 % |
| 8 phút | 90 / 86 % | 92 / 88 % | 69 / 63 % |
| 10 phút | 93 / 90 % | 95 / 91 % | 73 / 68 % |

**Phiên 10 phút**, 2 000 cặp, phần lượt ngô ra nhiều chép hơn:

| Chỗ | Ngày / chạng vạng / đêm |
|---|---|
| Bến | 74 / 73 / 67 % |
| Mép nông | 44 / 44 / 34 % |
| Thềm | 29 / 30 / 27 % |

### 5.4. Dấu hiệu gần phao

Mỗi phút chờ tới cú cắn đầu tiên; 10 khối × 400 lượt ném. Dạng ghi: mồi cám → ngô.

| Chỗ, buổi | Lăn tăn rô phi trong 2 m | Bọt chép trong 2 m | Trong 6 m (rô phi; chép) |
|---|---|---|---|
| Bến, ngày | 2,03 → 0,83 | 1,09 → 1,18 | 2,36 → 1,19; 4,59 → 4,23 |
| Bến, đêm | 1,46 → 0,59 | 1,68 → 1,57 | — |
| Thềm gần, ngày | — | 1,37 → 0,95 | — |

Reviewer đếm ra bọt chép 1,09 → 1,50; cách đếm của họ khác. Tôi không hứa tín hiệu nào về bọt.

### 5.5. Đông người, người ở ghế giữa

Phao cách nhau 3 m; nghỉ 5 s sau mỗi cú cắn, không tính fight; 24 seed × 2 giờ. Dạng ghi: chép mỗi phút, trung vị chờ.

| Chỗ, buổi | Một mình (cám / ngô) | 4 cám / 4 ngô / ngô giữa 3 cám | 6 cám / 6 ngô / ngô giữa 5 cám |
|---|---|---|---|
| Bến, ngày | 0,291, 15,0 s / 0,545, 25,7 s | 0,152, 24,7 / 0,240, **66,9** / 0,190, 44,7 | 0,166, 30,1 / 0,244, **85,7** / 0,184, 56,1 |
| Bến, đêm | — | chờ 32,5 / **76,2** / 57,3 s | chờ 39,2 / **85,0** / 68,0 s |
| Thềm, ngày | 0,817, 38,0 / 0,621, 49,0 | 0,608, 58,1 / 0,472, 80,5 / 0,481, 79,5 | 0,622, 58,8 / 0,489, 78,1 / 0,510, 76,4 |

Đọc bảng:
- Ở bến, nhóm cùng câu ngô chờ 2,6–3,3 lần lúc câu ngô một mình. Nhóm câu mồi cám chỉ chờ 1,65–2,0 lần. Nguyên nhân là cá không ăn tích tụ trong vùng nước chung O mà P8 vẫn tính.
- Ở thềm, câu ngô trong nhóm không còn lợi gì: số chép mỗi phút bằng khoảng 0,79 lần người câu mồi cám ở cùng ghế giữa.

### 5.6. Ném lại theo T12, khi câu ngô và chờ con chép đầu tiên

10 khối × 400 lượt. Lớn nhất là 102,4 ± 1,4 % (thềm gần, ban ngày, X = 60). Mọi ô khác đều ≤ 98,1 %. Đạt cổng ≤ 105 %.

### 5.7. Fixture cá lóc, mép sậy lúc chạng vạng

Phần cá lóc trong cú cắn đầu tiên giảm từ 20 % (mồi cám) xuống 2,8 % (ngô); một seed, n = 3 000. Nói cách khác, câu ngô ở sậy lúc chạng vạng xóa gần hết khoảnh khắc của cá lóc. Bản thăm dò chỉ dùng ở bến nên không chạm tới.

## 6. Mục tiêu đo được

Ngưỡng cách số đo ≥ 2 SE. Cỡ mẫu như mục 5.

| # | Đo | Mục tiêu |
|---|---|---|
| TB0 | Golden câu phao (fishing, session) và T1–T36 với dữ liệu thật | Golden trùng hash (không sinh lại); T1–T36 đạt; bật/tắt B1′ trên dữ liệu thật cho cùng trace và cùng số lần rút |
| TB1 | Bến, ngô: tăng phần chép của cú cắn đầu tiên | ≥ +18 điểm ngày, chạng vạng, đêm (đo 20,6–24,6) |
| TB2 | Bến, ngô: trung vị chờ | ≤ 32 s (đo 26,2–28,9) |
| TB3 | Thềm gần: chép mỗi phút, ngô / mồi cám, fight ×1, ×2, ×3 và bỏ cá | ≤ 0,98 (đo tối đa 0,965 ± 0,009; sau bản sửa P4 2026-12-14, ngưỡng 0,987 theo M5: 0,979 ± 0,012, **biên mỏng**) |
| TB4 | Ngô ở bến hoặc mép nông / thềm gần với mồi cám | ≤ 0,98 (đo tối đa 0,95; **biên mỏng**) |
| TB5 | T12 với ngô | ≤ 105 % (đo 102,4 ± 1,4; sau bản sửa P4 2026-12-14, ngưỡng 105,5 % theo M5: tối đa 103,7 ± 0,8) |
| TB6 | Bất biến B1′ | Không rút số khi hệ số bằng 1; cờ theo loại mồi; cá không ăn không bao giờ tới mồi loại đó |
| TB7 | Nhóm 4–6 người ở bến (chỉ báo cáo; mồi chuyên được tuyên bố là không dùng được ở chỗ đông) | Đo nhóm cùng ngô và ngô giữa nhóm cám |

## 7. Tương tác với nội dung đang có

- **Câu đáy:** C+ giữ mở. Mồi áp như nhau cho phao và đáy, nên không tạo lý do chọn câu đáy. Ghi chú C+ trong `bottom-fishing.md` mục 0.3 ("cá không có cờ vẫn … phát G3") dựa trên cùng giả định dấu hiệu đã sai; phải sửa.
- **Cá lóc:** mồi cám giữ hệ số 1 (V1). Ngô gần như xóa khoảnh khắc của cá lóc (mục 5.7). Mồi sống để sau.
- **P8:** không đổi trong bản thăm dò. Phương án để quyết sau playtest, chưa thử: "P8 theo lớp" giữ số cá ăn được ở mức hệ số × E. Lưu ý không làm theo kiểu "bỏ cá không ăn khỏi C": như vậy P8 bơm cá ăn được lên đủ E, và bộ lọc biến mất.
- **Ngày/đêm:** ngô mạnh nhất ở mép nông lúc chạng vạng và ở bến ban đêm. Không mồi nào đổi tỉ lệ Cúp của từng con.
- **Sổ cá:** không đổi gì.
- **Hộp lưỡi:** B1′ thỏa điều kiện "lọc ở bước phát hiện" của backlog. Nhưng ngô cũng chưa vượt được tiêu chí đã bác hộp lưỡi (người chơi nhận ra tác dụng), nên điều kiện thứ hai, playtest, vẫn là then chốt.
- **Lá sắn (backlog):** v1 vi phạm PLAN 2.6 và T6:
  - ở sậy, trung vị chờ 57,5–61 s;
  - ở chỗ khác, chỉ 50–68 % lượt có cắn trong 180 s;
  - với fight dài, lá ở sậy cho trắm mỗi phút 1,03–1,13 lần mồi cám;
  - trên fixture cá lóc, lá xóa cá lóc (19 → 0 %).

  Muốn làm lại thì phải thiết kế lại.

## 8. Chi phí của bản thăm dò

| Phần | Việc | Ngày |
|---|---|---|
| Go | Loader giữ mọi mồi, `zones[].baits` | 0,5 |
| Go | B1′ | 0,5 |
| Go | `bait_id` trong session, kiểm tra, ghi `catch_records` | 0,5 |
| Go | Test TB0–TB6 | 0,5–1 |
| Protocol | Trường mới, sinh lại code | 0,25 |
| Dữ liệu | `validate.mjs`, fixture `bait-probe` | 0,25 |
| Client | Đọc `?bait=` | 0,25 |
| Playtest | Viết thêm phần I vào kịch bản | 0,25 |
| | **Tổng** | **khoảng 2,5–3,5** |

Buổi playtest dài thêm khoảng 16–20 phút mỗi người.

## 9. Rủi ro và cách lạm dụng

- Đổi mồi phải ném lại, và T12 cho thấy ném lại không có lợi (TB5).
- Không có message mới, nên không spam được.
- Tham số URL chỉ có tác dụng khi server chạy fixture `bait-probe`. Với dữ liệu thật, server từ chối `bait_id` khác mặc định.
- Tài khoản phụ: tác dụng nằm trong lợi thế P8 đã được chấp nhận (v1 đo +4,5 %).

**Lệnh chạy lại số đo**, từ `/tmp/claude-1000/s/539459523033/scratchpad/bait/repo/services/server`:
- `go test -count=1 -timeout 120m ./internal/fish -run TestBait2 -v -bait2.s=ci,crowd` cho mục 5.1, 5.2, 5.5.
- `go test -count=1 -timeout 120m ./internal/fish -run TestBait2 -v -bait2.s=signs,ten,t12` cho mục 5.3 (phiên 10 phút), 5.4, 5.6.
- `go test -count=1 ./internal/fish -run TestBait3AB -v -bait2.s=ab` cho so sánh mù ở mục 5.3.
- Mục 5.7: `go test -count=1 ./internal/fish -run TestBaitMeasure -v -data.fixture=snakehead-lake -bait.s=first -bait.corn=0.4,0.7,0.5,0.1 -bait.places=reed`.

Kết quả thô nằm trong `../../out/v2_*.txt`. Harness: `zz_bait2_test.go` và `zz_bait3_test.go` (hệ số cố định trong code, đúng giá trị đã chọn). B1′ nằm trong `pond.go` của bản sao; diff ở `/tmp/claude-1000/s/539459523033/scratchpad/bait/pond-bait-experiment.diff`.

## 10. Tiêu chí playtest (phần I, sau phần C để người chơi đã học phân biệt loài)

- **Cách làm:** ở bến, 8 phút với mồi cám và 8 phút với ngô, thứ tự đổi giữa các người, không báo đổi gì. Hỏi mở: "Hai lượt khác nhau thế nào?"
- **P-B1, đạt:** ít nhất 4/6 người tự nói được ý "ít nhấp, ít rô phi hơn" hoặc "phao im hơn" ở đúng lượt câu ngô. Mô phỏng dự báo 86–90 % lượt có ít rô phi hơn.
- **P-B2, chỉ ghi:** người chơi có nói "nhiều chép hơn" không. Mô phỏng chỉ cho 63–69 % lượt.
- **P-B3:** hỏi người chơi có muốn tự chọn mồi không, và để làm gì.

Nếu P-B1 hỏng, bỏ hướng "mồi theo loài" trong dạng lọc ở B1′. Ghi kết quả vào backlog cùng hộp lưỡi.

## 11. Quyết định người dùng cần chốt

1. **Làm bản thăm dò D, và kéo dài buổi playtest ba loài thêm khoảng 16–20 phút mỗi người? Hay không làm gì về mồi cho tới sau buổi đó?**
2. Nếu làm D: ghi B1′ vào luật Fish AI (`phase-3-fish-ai.md`, PLAN 16) như luật có điều kiện, chỉ có tác dụng khi khu vực có mồi khác mặc định; B4 bỏ `attraction`.
3. Protocol: thêm `CastRequest.bait_id = 4`. Chọn thêm enum lý do mới `REASON_BAIT_NOT_ALLOWED`, hay dùng `REASON_INVALID_INPUT`.
4. Schema game-data: `attraction` trong [0, 1]; mồi mặc định bằng 1 với mọi loài; thêm `zones[].baits`.
5. Đông người: chấp nhận "mồi chuyên không dùng được ở chỗ đông" cho bản thăm dò. Quyết "P8 theo lớp" chỉ khi đi tiếp sau playtest.
6. C+ giữ mở. Sửa ghi chú dấu hiệu của C+ trong `bottom-fishing.md` mục 0.3.
7. Lá sắn và mồi sống chuyển vào backlog, kèm lý do bằng số ở mục 7.
8. Bản đầy đủ A (HUD, âm thanh, `bait_id` trong `FishingState`, kiểm localStorage) chỉ làm khi P-B1 đạt, và sau khi đo lại mục 5.2 với fight đã cân bằng.

## 12. Sửa theo review vòng 2 (v2.1, áp cho bản thăm dò)

| Phát hiện | Phán quyết | Sửa |
|---|---|---|
| M1. P-B1 đạt chỉ bằng "phao im hơn", tức chỉ nhận ra mồi kém hơn | Xác nhận | Tiêu chí mới ở mục 12.2: phải nhận ra cả chiều rô phi lẫn chiều loài. "Phao im hơn" một mình ghi là "nhận ra nhịp, không nhận ra chọn loài" |
| M2. Cỡ mẫu và xác suất đạt do tình cờ; 86–90 % là cận trên của bot | Xác nhận (binomial: 6 người đoán bừa vẫn đạt ≥ 4/6 với xác suất 34 %; bot fight ×3 còn 80 % / 58 %) | Mục 12.2: câu hỏi ép chọn, chấm theo log của chính người đó, ngưỡng theo số người thật |
| M3. Phần I không ghi cấu hình server, không mù thật | Xác nhận | Mục 12.1: cấu hình K6, giờ ghim, toàn màn hình, ghi nguyên văn, người chấm không biết thứ tự |
| M4. Chèn phần I sau phần C làm yếu các cổng D, F, G | Xác nhận | Phần I đặt sau G (cuối lượt 2) hoặc thành lượt 3 tùy chọn, xếp cuối danh sách ưu tiên bỏ phần |
| M5. TB3, TB5 vi phạm luật ≥ 2 SE | Xác nhận | TB3 ≤ 0,987, phủ cả thềm gần và thềm xa (đo tối đa 0,966 ± 0,010; 0,966 + 2 SE = 0,986); TB5 ≤ 105,5 % (đo 102,4 ± 1,4). Ghi **biên mỏng**. Sau bản sửa luật P4 ngày 2026-12-14, TB3 chạng vạng thềm gần fight ×3 đo 0,979 ± 0,012 (10 khối): vẫn ≤ 0,987 nhưng 0,979 + 2 SE = 1,003, vi phạm luật ≥ 2 SE; một lần chạy 4 khối đo 0,995 ± 0,022 (vượt ngưỡng). Người dùng chấp nhận 2026-12-14: ghi **biên mỏng**, ngưỡng giữ nguyên |
| M6. "Chỗ tốt nhất cho chép vẫn là thềm với mồi cám" sai khi so thềm xa ban đêm | Xác nhận (ngô ở bến ban đêm / mồi cám ở thềm xa = 0,985–1,004) | Bỏ câu "đứng vững" đó. Đo hai cách (2026-12-12, code thật, 10 khối): TB4 chia cho thềm tốt hơn đạt mọi ô (lớn nhất 0,953); **TB4′ chia cho từng thềm (gồm thềm kém hơn) không đạt ở bến ban đêm** (0,987 ± 0,012 / 1,003 ± 0,007 / 0,998 ± 0,010 với fight ×1/×2/×3) **và ở mép nông lúc chạng vạng** (1,027 ± 0,012 / 1,014 ± 0,011 với fight ×2/×3). Cổng của bản đầy đủ là TB4′; không chặn bản thăm dò  Sau bản sửa luật P4 (2026-12-14, 10 khối): TB4′ chỉ báo cáo vượt 0,98 ở sáu ô (chạng vạng mép nông 0,981–1,020, đêm bến fight ×2/×3 1,005/1,024); TB1 20,7–23,7 điểm, TB3 tối đa 0,979, TB5 tối đa 103,7 %, các cổng đều đạt. |
| M7. Không có test cho các bảo đảm an toàn của bản thăm dò | Xác nhận | Thêm TB8 và TB9 (mục 12.3) |
| M8. Chi phí thấp hơn thực tế | Xác nhận (bỏ phép nhân `attraction` ở B4 làm `TestRefusalHeadsAway` fail vì `fixtureTake` dựa vào attraction = 0) | Ước lại khoảng 4–4,5 ngày, gồm sửa test cũ, review, `/decision`, chạy trên trình duyệt, kịch bản playtest |
| m1. "Đã kiểm" chạy trên code chưa bỏ B4 | Xác nhận | Ghi rõ: kiểm khi B4 còn nhân `attraction` (bằng 1 với dữ liệu thật) |
| m2. Số ở mục 0.2 và 1 lệch dữ liệu v2 | Xác nhận | Dùng số v2: ngô ở bến, cú cắn đầu là rô phi khoảng 66–67 % (ngày) và 50–51 % (đêm); trong 10 phút câu ngô ở bến khoảng 2/3 cú cắn vẫn là rô phi |
| m3. "Nhóm mồi cám chờ 1,65–2,0 lần" sai một ô | Xác nhận | Sửa thành 1,65–2,15 lần (bến đêm 6 người 2,15) |
| m4. "Một phần 10 phút" mâu thuẫn với 8 + 8 phút | Xác nhận | Phần I là 8 + 8 phút câu, khoảng 20 phút cả hỏi |
| m5. Không xác nhận được ngô đang có hiệu lực | Xác nhận | Server log `bait_id` khi nhận lượt ném; người điều phối đối chiếu `catch_records.bait_id` trong `ufj_fixture` sau mỗi lượt |
| m6. `?bait=` nên chỉ có trong bản dev; đổi khu vực giữ tham số | Xác nhận | Chỉ đọc `?bait=` khi `import.meta.env.DEV`; đổi khu vực bỏ tham số `bait` |
| m7. Bản sao dùng mảng cố định theo chỉ số mồi | Xác nhận | Bản cài cấp theo số mồi của dữ liệu |

### 12.1. Cấu hình và cách chạy phần I

- **K6 = `bait-probe,long-day-clear`**, mốc giờ 0,175 như K1 (ghi `originUnixS` bằng `pt_data`). Fixture `bait-probe` chỉ thêm `corn` vào `gear.baits` và `zones[0].baits`; không ghép `three-species-balanced`, vì mọi số mục 5 đo trên dữ liệu thật.
- Đặt sau phần G, cuối lượt 2; hoặc lượt 3 tùy chọn. Là phần bỏ đầu tiên khi thiếu giờ. Không phải cổng.
- Trình duyệt toàn màn hình (ẩn thanh địa chỉ). Mỗi lượt: thu cần, tải lại trang với hoặc không có `?bait=corn`, ném mới. Thứ tự hai lượt đổi giữa các người (người lẻ: cám trước, người chẵn: ngô trước).
- Không che dòng kết quả (người chơi được thấy loài như bình thường).
- Người điều phối ghi nguyên văn câu trả lời. Một người không biết thứ tự chấm theo rubric viết trước buổi.

### 12.2. Câu hỏi và tiêu chí

1. Câu hỏi mở trước: "Hai lượt vừa rồi có khác nhau không? Khác thế nào?" Ghi nguyên văn.
2. Rồi ép chọn: "Lượt nào ít rô phi hơn?" và "Lượt nào nhiều chép hơn?" (được trả lời "không biết").
3. "Đúng" nghĩa là khớp với log của chính người đó (số rô phi, số chép của hai lượt), không phải khớp với loại mồi.

- **P-B1 (đạt):** trong số người có log chênh lệch thật ở cả hai chiều, ít nhất 4/5 (hoặc toàn bộ nếu ít hơn 5) trả lời đúng **cả hai** câu ép chọn. Đoán bừa cả hai câu đúng với xác suất 1/4, nên 4/5 do tình cờ khoảng 1,6 %.
- **P-B1′ (chỉ ghi):** số người tự nhắc tới khác biệt về loài ở câu hỏi mở.
- **"Nhận ra nhịp":** người chỉ nói "phao im hơn, thưa hơn" ghi riêng, không tính đạt.
- **P-B3:** người chơi có muốn tự chọn mồi không, để làm gì.
- Bản đầy đủ chỉ làm khi P-B1 đạt, P-B3 có lý do chơi rõ, và TB4′ đạt sau khi cân bằng fight.

### 12.3. Mục tiêu bổ sung

| # | Đo | Mục tiêu |
|---|---|---|
| TB8 | Session: dữ liệu thật + `bait_id = corn` | Bị từ chối, không có lượt ném |
| TB8 | Session: `bait_id` rỗng hoặc `basic_bait` | Golden câu phao và golden phòng trùng hash |
| TB8 | Session: mồi gắn với lượt ném | Qua phao rơi, qua resume giữa lượt, vào `catch_records.bait_id`; `CastRequest` bị từ chối hoặc gộp trong cùng tick không ghi đè mồi của lượt đang có |
| TB9 | Golden phòng trên fixture `bait-probe`, một người mồi cám, một người ngô | Golden mới, ổn định giữa các lần chạy |
