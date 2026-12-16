# Tranh cá khi đông người, v2 (P8-K1)
Loại: cân bằng (Fish AI)
Trạng thái: **đã chốt 2026-12-12, đã cài** (luật P8 trong `services/server/internal/fish/pond.go`). Review vòng 1 (v1): 0 BLOCKER, 9 MAJOR. Review vòng 2 (v2, minAgeO 30 s): 0 BLOCKER, 3 MAJOR, nặng nhất là đám đông ném lại trước 30 s thì P8 tắt và quay về chết chỗ. Người dùng chốt 2026-12-12: **mồi được tính khi đã lắng (6 s, như v1), τ = 20 s, chấp nhận lợi thế tài khoản phụ khoảng 11–13 % (đo trên code thật: khoảng 10 %, 0,897 lần; sau bản sửa luật P4 ngày 2026-12-14 khoảng 14 %, 0,857 lần, người dùng chấp nhận lại 2026-12-14), T34 ≥ 1,1 mọi buổi, không có vùng loại S1/S2, không sửa P4 bờ thẳng (sang backlog), chấp nhận đuôi chờ của kênh fixture 24 người nhưng phải đạt trước sông Bước 1 và ao.** Giữ các sửa kỹ thuật của v2: tính lại O theo cụm, cấp phát theo số loài, chặn τ > 0. Các mục tiêu C bên dưới viết cho v2 (minAgeO 30, τ 10); mục tiêu áp cho cấu hình đã chốt nằm ở mục "Mục tiêu sau khi cài" cuối tài liệu, đặt từ số đo trên code thật. Khóa cấu hình thật là `fishAi.crowdBalanceTauS` trong `fishing.json` (khối JSON nháp bên dưới là tên cũ).
Phạm vi: Phase 6 (ngoài MVP). Luật áp cho mọi khu vực, gồm hồ, kênh fixture, bến, sậy và cá lóc qua fixture. Sông thật thuộc Bước 1 nên ngoài phạm vi.

Tôi không sửa file nào trong repo. Mọi thí nghiệm chạy trên bản sao `/tmp/claude-1000/s/539459523033/scratchpad/crowd/`. Code hiện tại nằm ở `/tmp/claude-1000/s/539459523033/scratchpad/crowd/services/server/internal/fish/pond.go`. Harness nằm ở `.../internal/fish/zz_crowd_test.go` và `zz_default_test.go`. Lưu ý: `/tmp/claude-1000/s/539459523033/scratchpad/crowd/pond-experiment.diff` vẫn là bản v1 và đã cũ, muốn có diff v2 thì phải sinh lại. Mọi con số dưới đây là **assumed**. Phần lớn đo bằng bot mô phỏng, chưa có playtest.

## Thay đổi so với v1

| Hạng mục | v1 | v2 | Lý do |
|---|---|---|---|
| τ (hằng số thời gian cân bằng) | 20 s | **10 s** | Đuôi chờ ở ghế giữa ngắn hơn |
| Tuổi tối thiểu để mồi được tính vào O (minAgeO) | 6 s (đã lắng) | **30 s** | Người phụ ném lại nhanh không kéo được P8. T34 lên từ 1,18 thành 1,28–1,31 |
| Vùng S1/S2 bị loại khỏi O | không có | **tùy chọn 0 / 10 / 20 s**, người dùng chốt; đề xuất 0 | Đổi được tác dụng S1/S2 lấy đuôi chờ, xem bảng đánh đổi |
| Tính lại O | toàn bộ | **theo cụm** mồi chồng nhau | CPU: kịch bản xấu nhất giảm 4–9 lần số phép thử đĩa |
| Sửa P4 ở bờ thẳng | có | **bỏ** | Theo review. Ghi backlog: dời sang sông Bước 1, mức lệch thật +11 % |
| Câu nói về người phụ | "người phụ có lợi" | **sửa** | Lợi thế đó do P8 v1 tạo ra. Luật cũ cho trung bình 0,989 |
| Câu "gỡ chặn ao" | có | **bỏ** | Kênh 14 m, 24 người: đuôi >180 s là 17,6 %, chưa đạt |
| Mục tiêu | đặt sát số đo | đặt theo quy tắc biên, chỗ không đủ biên thì ghi "biên mỏng" | Review điểm 3 |
| Mảng theo loài | `[8]int` | cấp phát theo số loài | Review MINOR |

## Trải nghiệm người chơi

Một người tới hồ, ngồi cạnh hai người lạ cách 6–12 m. Với luật cũ, sau 10 phút cả ba gần như không còn cá cắn. Thời gian chờ gấp 2–4 lần lúc câu một mình, và ghế giữa có 74 % lượt chờ quá 3 phút. Người chơi đọc chuyện đó là "game hỏng", không phải "hồ đông".

Với v2, ngồi gần nhau vẫn chậm hơn một mình rõ rệt, khoảng 1,4–1,8 lần, đủ để thấy "chỗ này đông, dạt ra thì nhanh hơn". Tuy vậy cá vẫn về đều và hiếm khi phải chờ quá 3 phút. Một cú giật hay một cú quăng phao của người bên cạnh vẫn làm vùng nước của mình vắng đi một lúc, nhưng ít hơn luật cũ. Đó là cái giá của v2, nói rõ ở phần đánh đổi.

## Điểm khác biệt (thứ người chơi nhận ra)
- Dạt ra xa thì cá cắn nhanh hơn. Hai người cách 3 m chậm 1,37 lần; cách 8 m chậm 1,2 lần; từ 14 m trở lên gần như không chậm.
- Hồ đông thì vẫn có cá; không còn tình trạng chết hồ.
- Ném lại liên tục để "gọi cá" không có lợi, mà chờ lâu hơn hẳn (số đo C4b bên dưới).

## Cơ chế (server quyết định toàn bộ, trong `fish/pond.go`)

> Mục này và mục "Dữ liệu cấu hình nháp" mô tả v2 (minAgeO 30 s, τ 10 s, khối `crowding`). Luật đang chạy: mồi được tính khi đã lắng (`landingSettleS`), τ = 20 s, khóa `fishAi.crowdBalanceTauS`, không có vùng loại S1/S2; xem P8 trong `phase-3-fish-ai.md`.

P1–P7, B và S giữ nguyên. Luật mới là **P8**:

- **Vùng chung O.** O là phần nước nằm dưới ≥ 2 đĩa R = 14 m của các mồi *được tính*. Mồi được tính khi đã lắng và có tuổi ≥ minAgeO (30 s). Khi zone > 0, phần nước còn trong vùng S1/S2 đang hiệu lực bị loại khỏi O.
- **Cân bằng, mỗi bước 0,5 s, theo từng loài.**
  - E là số cá kỳ vọng theo mật độ vùng × diện tích O. E tính trên lưới 1 m và được cache theo vùng sống.
  - C là số cá đang ở trong O.
  - C < E: sinh cá với kỳ vọng dt·(E−C)/τ, rải theo mật độ bằng tỉa Poisson.
  - C > E: xóa cá đang ROAMING.
- **Một người không đổi.** Không có O thì không rút số ngẫu nhiên nào, nên kết quả giữ nguyên từng bit (golden gói fishing đạt, xem dưới).
- **Tính lại O** chỉ khi tập mồi được tính thay đổi, và chỉ trong cụm mồi có đĩa chồng nhau.
- **Input và phản hồi:** không có input mới. Phản hồi là tín hiệu phao hiện có, chỉ khác ở tần suất.
- **Client:** không đổi gì.

## Dữ liệu cấu hình nháp (`packages/game-data`, mục fish_ai)
```json
"crowding": {
  "enabled": true,
  "tau_s": 10,             "_tau_s": "assumed",
  "min_bait_age_s": 30,    "_min_bait_age_s": "assumed; quyết định mức T34",
  "strike_zone_hold_s": 0, "_strike_zone_hold_s": "assumed; người dùng chọn 0/10/20",
  "grid_m": 1,             "_grid_m": "assumed"
}
```

## Số đo

Cách đo: 12 seed × 2 giờ, trừ khi ghi khác. Tỉ số tính bằng trung vị thời gian chờ cắn, so với một người câu một mình ở đúng ghế đó.

### Hồ
| Cấu hình | 6 m: 2 / 4 / 8 người | 12 m: 2 / 4 / 8 người | Ghế giữa, 12 m, 8 người: >180 s (một mình 0,86 %) |
|---|---|---|---|
| Luật cũ | 1,51 / 3,87 / 3,55 | 1,64 / 3,09 / 2,11 | 74 % |
| P8 v1 (τ 20, minAge 6) | – | – | 12,4 % |
| minAge 20 (mức C) | 1,40 / 1,64 / 1,57 | 1,35 / 1,39 / 1,41 | 7,0 %, p90 2,01× |
| **minAge 30 (K1, mức B)** | 1,36 / 1,85 / 1,77 | 1,51 / 1,56 / 1,49 | **6,5 %, p90 1,98×** |
| minAge 40 (mức A) | 1,45 / 2,13 / 2,02 | 1,60 / 1,68 / 1,57 | 7,65 % |

### K1 theo buổi
| Buổi | 6 m: 4 / 8 người | 12 m: 4 / 8 người | Ghế giữa >180 s |
|---|---|---|---|
| Chạng vạng | 1,69 / 1,69 | 1,62 / 1,58 | ≤ 6,4 % |
| Đêm | 1,75 / 1,60 | 1,61 / 1,56 | ≤ 9,8 % |

Luật cũ lúc chạng vạng và đêm: 2,1–3,9 lần, ghế giữa >180 s ở 54–85 % lượt.

### Các kịch bản khác (K1)
- **Tỉ lệ loài, hồ 12 m, 8 người** (rô phi / chép / trắm): 23 / 61 / 15 %, so với một mình 21 / 64 / 15 %.
- **Hai người, 48 seed, tỉ số trung bình:**

  | Khoảng cách | Tỉ số | Khoảng tin cậy 95 % |
  |---|---|---|
  | 3 m | 1,35–1,38 | ±0,016–0,033 |
  | 8 m | 1,18–1,21 | như trên |
  | 14 m | 1,06–1,07 | như trên |
  | 20 m | 1,01–1,03 | như trên |

- **Kênh, 8 / 24 người cách 4,5 m:**

  | Độ sâu | Trung vị | Ghế giữa >180 s | Một mình >180 s |
  |---|---|---|---|
  | 4 m | 1,59 / 1,62 | ≈ 1 % | ≈ 1 % |
  | 14 m | 1,57 / 1,79 | **12,6 % / 17,6 %** | 3,3 % |
  | 24 m | 1,28 / 1,36 | 8–10 % | 5,6 % |

  Đuôi ở 14 m, 24 người chưa đạt. Đã thử τ = 5 (12,8 %), minAge 20 (17,1 %) và b1rand: đều không gỡ được.
- **Bến, 4 / 8 người, nghỉ 5 s:** 1,63 / 1,73. v1 cho 1,47; luật cũ 3,27.
- **Cá lóc, fixture snakehead-lake, chạng vạng, 4 / 8 người:** 1,39 / 1,34. Phần cá lóc 25 / 21 %, so với một mình 24 / 18 %. Mục tiêu ≤ 35 % vẫn giữ.
- **Tổng cá lấy ra từ một vùng, so với một người:**

  | Khu vực | 2 / 4 / 8 người (K1) | Luật cũ |
  |---|---|---|
  | Hồ 6 m | 1,70 / 3,00 / 6,11 lần | 1,42 / 1,27 / 1,77 |
  | Hồ 12 m | 1,64 / 3,12 / 5,99 lần | 1,32 / 1,34 / 2,08 |
  | Kênh, 24 người | ≈ 16–20 lần | – |

  Lượng cá tăng gần tỉ lệ thuận với số mồi. Đây là chủ đích: hồ không cạn khi đông. Hệ quả cho economy sau này nằm ở phần Rủi ro.

### Người phụ và ném lại (P6, vế "không bơm được")
- **Câu sửa lại:** P8 v1 tạo ra lợi thế cho người có người phụ (trung bình 0,885). Luật cũ không có lợi thế này: 0,989.
- **C4, quét chu kỳ ném lại của người phụ 7 / 10 / 15 / 25 / 40 s, K1:** trung bình nhỏ nhất **0,999**.
  - Ở 7–10 s, người phụ không bao giờ đủ 30 s tuổi, nên kết quả trùng luật cũ. Trung vị 0,936; luật cũ cũng lõm như vậy.
  - Từ 15 s trở lên, người phụ thành người tranh cá thật, và người được giúp chậm đi (≥ 1,0).
- **C4b, chính người câu ném lại liên tục, 48 seed, thời gian chờ trung bình so với để mồi yên:**

  | Kịch bản | Ném lại mỗi 15 s | 30 s | 60 s |
  |---|---|---|---|
  | 6 m, 2 người | 192 % | 135 % | 109 % |
  | 6 m, 8 người | 323 % | 169 % | 118 % |
  | 12 m, 2 người | 845 % | 259 % | 133 % |
  | 12 m, 8 người | 1007 % | 270 % | 133 % |

  Ném lại không bao giờ có lợi.

### Tác dụng S1/S2: đánh đổi bằng số
Không giữ được cả tác dụng S1/S2 của luật cũ lẫn việc hết chậm.

C/E là tỉ số cá thực có trên cá kỳ vọng trong bán kính để ý của ghế giữa. Bảng đo tại +5 s và +20 s sau cú giật của hàng xóm, hồ 12 m, 8 người (thấp hơn = cú giật đuổi cá mạnh hơn):

| Cấu hình | Chép +5 / +20 s | Trắm +5 / +20 s | Ghế giữa >180 s |
|---|---|---|---|
| Luật cũ | 0,17 / 0,20 | 0,22 / 0,23 | 74 % |
| P8 v1 | 0,27 / 0,33 | 0,34 / 0,38 | 12,4 % |
| K1, zone 0 | 0,27 / 0,30 | 0,33 / 0,35 | 6,5 % |
| K1 + zone 10 | 0,22 / 0,27 | 0,26 / 0,30 | (chưa đo riêng) |
| K1 + zone 20 | 0,21 / 0,23 | 0,28 / 0,26 | **18,6 %**; phần chép 50 % (một mình 64 %) |

- Zone 20 lấy lại khoảng 80 % tác dụng S1/S2 của luật cũ, nhưng đuôi chờ gần gấp ba và lệch tỉ lệ loài.
- **Chỉ số "thời gian tới cú cắn kế tiếp của người bên cạnh sau một cú giật"** (TestZZAfterStrike): tỉ số so với bắt đầu đo ở thời điểm ngẫu nhiên là 0,94–1,00 ở **mọi** luật, kể cả luật cũ. Nghĩa là chỉ số này không phân biệt được các luật, và người chơi nhiều khả năng cũng không cảm nhận được tác dụng S2 lên hàng xóm qua thời gian chờ. Tôi đề xuất không dùng nó làm mục tiêu. C/E ở trên là thứ đo được, nhưng người chơi không nhìn thấy trực tiếp.

## Mục tiêu đo được (đề xuất, theo quy tắc biên)
| ID | Mục tiêu | Số đo K1 | Biên |
|---|---|---|---|
| C1 | Hồ 6–12 m, 2–8 người, mọi buổi: trung vị ≤ 2,0 lần một mình | 1,36–1,85 | đủ, trừ 6 m 4 người 1,85 (**biên mỏng**) |
| C1k | Ghế giữa hồ: >180 s ≤ 12 %, p90 ≤ 2,3 lần một mình | 6,5–9,8 %; p90 1,98 | đủ |
| C1c | Kênh 14 m, 24 người: >180 s ≤ ? | 17,6 % | **chưa đạt, người dùng chốt** |
| C2 | Phần mỗi loài lệch ≤ 5 điểm tuyệt đối; loài < 10 % thì lệch tương đối ≤ 40 % | ≤ 3 điểm | đủ (cá lóc +3 điểm, tương đối ≤ 17 %) |
| C3 | Hai người cách ≥ 14 m: tỉ số trung bình ≤ 1,10, có khoảng tin cậy 95 % với 48 seed | 1,06–1,07 ±0,03 | **biên mỏng** ở 14 m |
| C4 | Người phụ, chu kỳ 7–40 s: trung bình ≥ 0,97 | ≥ 0,999 | đủ |
| C4b | Ném lại mỗi ≤ 60 s không nhanh hơn để mồi yên | ≥ 109 % | đủ |
| C5 | Một người: golden gói fishing giữ nguyên từng bit | giữ | đủ |
| C6 | CPU, đếm phép thử đĩa trung bình mỗi bước: 24 mồi ≤ 8 000; 12 cặp rải xa ≤ 4 000 | 6 363 / 2 044 (theo cụm) | đủ ở 12 cặp, kênh 24 mồi biên vừa |

Số đo CPU (không phụ thuộc máy, ngoại trừ cột thời gian):

| Kịch bản | Không cụm | Theo cụm |
|---|---|---|
| 8 mồi | 665 phép thử đĩa / bước | 366 |
| Kênh 24 mồi | 14 417 | 6 363 |
| 24 người ném lại mỗi 35 s | 12 318 | 1 898 |
| 12 cặp rải quanh hồ | 18 053 (tối đa 4,8 ms) | 2 044 (tối đa 1,5 ms) |

Kênh 24 mồi tính lại O 2 321 lần mỗi giờ, mỗi lần khoảng 2 800 ô. Tối ưu còn lại: lưới chỉ số vùng tính sẵn (RegionAt là phần nặng nhất), và tính lại theo phần thay đổi thay vì cả cụm.

## Ba mức T34 (người dùng chốt)
T34 là bài đo "hai người cạnh nhau chậm hơn một mình", 40 000 lượt. Mục tiêu hiện tại: ≥ 1,3; riêng chạng vạng ≥ 1,25.

| Mức | Cấu hình | T34 ngày / chạng vạng / đêm | Cái giá |
|---|---|---|---|
| Luật cũ (tham chiếu) | – | 1,331 / 1,290 / 1,318 | Chết hồ khi đông, ghế giữa >180 s 74 % |
| A | minAge 40 | 1,317 / 1,287 / 1,311 | Đông người chậm nhất: 6 m 4 người 2,13 lần, vượt C1; ghế giữa 7,65 % |
| **B (đề xuất)** | minAge 30 | 1,306 / 1,279 / 1,300 (TestMeasurements: đêm 1,297, **FAIL** vì thiếu 0,003) | Đạt ở biên mỏng. Hoặc giữ 1,3 và chấp nhận dao động, hoặc hạ T34 đêm xuống ≥ 1,28 |
| C | minAge 20 | 1,244 / 1,246 / 1,239 | Ít chậm nhất (1,35–1,64); phải hạ T34 xuống ≥ 1,2 |

Lưu ý: ngay luật cũ lúc chạng vạng cũng chỉ đạt 1,290, nên mức B không làm chạng vạng tệ đi nhiều (1,279).

## Tương tác với nội dung đang có
- **T1–T36** (TestMeasurements với K1): đạt hết, trừ T34 đêm 1,297 FAIL ≥ 1,3. T33 1,175–1,193 (≤ 1,4); T35 đạt. Log: `/tmp/claude-1000/s/539459523033/scratchpad/crowd/meas-k1.log`.
- **D4/D5** (đổi buổi, ném lại quanh lúc đổi buổi): đạt. Log: `/tmp/claude-1000/s/539459523033/scratchpad/crowd/period-k1.log`. Test luật: đạt, log `/tmp/claude-1000/s/539459523033/scratchpad/crowd/rules-k1.log`.
- **D3, J1, cá đầu tiên trong 3 phút:** đều là kịch bản một người, nên không đổi (C5 giữ từng bit).
- **Golden:**
  - Golden câu phao gói fishing không đổi.
  - Golden phòng 3 người (`TestFloatGoldenRoom`) đổi khi bật P8: FAIL với ZZ_BALANCE=1, đạt với ZZ_BALANCE=0, vừa chạy lại hôm nay. Cần sinh lại có chủ đích, như người dùng đã chốt.
- **Cá lóc:** giữ tỉ lệ.
- **Câu đáy:** chưa đo riêng. Câu đáy dùng chung bể cá và luật Fish AI, chỉ khác tín hiệu, nên dự kiến cùng kết quả. Còn nợ một lần đo.
- **Nguy cơ làm nội dung khác vô dụng:** không có. Ghế xa vẫn tốt hơn ghế đông, nên lựa chọn chỗ ngồi vẫn có ý nghĩa.

## Chi phí
- Khoảng 400 dòng Go trong `pond.go`: recomputeO, recomputeClusters, balanceStep, cache E theo vùng; thêm addZone/expireZones nếu chọn zone > 0.
- Cấu hình trong game-data, kèm schema và test.
- Test mới trong `make test`: hai người ở nhiều khoảng cách, 8 người, người phụ, ném lại, CPU đếm phép thử. Bài quét đầy đủ chạy khoảng 20–40 phút, nên tách ra ngoài `make test`, giống TestJourneyD3.
- Sinh lại golden phòng.
- Không cần asset hay âm thanh.

## Rủi ro và cách lạm dụng
- **Nhiều tài khoản đứng sát nhau để bơm cá:** tổng cá tăng gần tỉ lệ số mồi, nhưng mỗi mồi vẫn chậm hơn một người đứng một mình. Hiện chưa có economy nên chưa thành vấn đề. Khi có economy thì cần giới hạn theo tài khoản, không theo Fish AI.
- **Người phụ ném lại nhanh:** không có lợi (C4, C4b).
- **Bot đứng chen vào ghế người khác để làm họ chậm:** vẫn chậm 1,4–1,8 lần. Đây là chủ đích của "đông thì chậm", nhưng không còn làm chết ghế.
- **Đuôi kênh 14 m:** người ở giữa hàng 24 người chờ quá 3 phút ở khoảng 1/6 số lượt.
- **T34 đêm ở biên:** dễ bật FAIL khi đổi seed hoặc đổi dữ liệu.

## Tiêu chí playtest
1. Ba đến tám người thật ngồi cách nhau 6–12 m trong 20 phút. Không ai nói "hết cá" hoặc bỏ chỗ vì chờ quá 3 phút. Người chơi vẫn nhận ra ngồi xa thì nhanh hơn: hỏi sau buổi, ≥ 2/3 trả lời đúng.
2. Log server: ghế giữa >180 s ≤ 12 %.
3. Không ai tìm ra cách ném lại hay đứng cụm để câu nhanh hơn câu một mình.

## Lựa chọn người dùng cần chốt
1. **Mức T34:** A, B (đề xuất; giữ ≥ 1,3 ở biên mỏng hoặc hạ đêm xuống ≥ 1,28) hay C (hạ xuống ≥ 1,2).
2. **Zone S1/S2:** 0 (đề xuất; đuôi 6,5 %, tác dụng cú giật lên hàng xóm còn khoảng 0,27–0,35), 10, hay 20 (tác dụng gần luật cũ nhưng đuôi 18,6 %).
3. **Đuôi kênh 14 m, 24 người, 17,6 %:** chấp nhận cho fixture, hoặc giữ làm điều kiện trước sông Bước 1.
4. **τ = 10 s:** chốt, hoặc để mở tới playtest.
5. **Có tách bài quét crowding ra khỏi `make test` không.**

## Việc cần /decision
- Thêm P8 vào luật Fish AI (`docs/content/fish-ai/phase-3-fish-ai.md`) và dòng "Cá trong hồ" ở PLAN.md mục 16.
- Mục tiêu T34 mới (nếu chọn B-hạ hoặc C), thêm C1–C6.
- Sinh lại golden phòng.
- **Không** gồm sửa P4 bờ thẳng. Phần đó vào `docs/content/backlog.md`: "P4 ở bờ thẳng lệch +11 % trên kênh tiếp tuyến; dời sang sông Bước 1; v1 có bản sửa thử đưa về +2,6 %".

## Lệnh tái hiện (chạy trong `/tmp/claude-1000/s/539459523033/scratchpad/crowd/services/server/internal/fish`)
```
go test -count=1 -timeout 30m -run TestZZCrowd -v . -crowd.rule=balance+settled -crowd.tau=10 -crowd.minage=30 -crowd.seeds=12 -crowd.ns=2,4,8 [-crowd.zone=channel|pondx1] [-crowd.period=dusk|night] [-crowd.zone_s=20]
go test -count=1 -run TestZZT34 -v . -crowd.rule=balance+settled -crowd.tau=10 -crowd.minage=30 -crowd.period=night
go test -count=1 -run TestZZHelper -v . -crowd.rule=balance+settled -crowd.tau=10 -crowd.minage=30 -crowd.helperevery=7,10,15,25,40
go test -count=1 -run TestZZCrowdRecast -v . -crowd.rule=balance+settled -crowd.tau=10 -crowd.minage=30 -crowd.seeds=48 -crowd.ns=2,8
go test -count=1 -run TestZZAfterStrike -v . -crowd.rule=balance+settled -crowd.tau=10 -crowd.minage=30
go test -count=1 -run TestZZCPU -v . -crowd.rule=balance+settled+cluster -crowd.tau=10 -crowd.minage=30 [-crowd.spam] [-crowd.pairs=12]
go test -count=1 -run TestMeasurements -v . -zz.balance   # mặc định của bản sao nay là K1
ZZ_BALANCE=1 go test -count=1 ../session -run TestFloatGoldenRoom   # FAIL, như dự kiến
```

## Mục tiêu sau khi cài (cấu hình đã chốt: τ 20 s, mồi đã lắng 6 s)

Đo trên code thật ngày 2026-12-12, bot giật hoàn hảo, 48 seed × 2 giờ, bỏ 10 phút đầu, ngày / chạng vạng / đêm. Lệnh: `TestCrowdMeasure` (CLAUDE.md). Mốc là một người câu ở đúng ghế đó. Mọi mục tiêu là `assumed`, đặt từ số đo để chặn hồi quy; playtest có thể đổi.

| Mã | Bài đo | Mục tiêu | Đo được | Biên |
|---|---|---|---|---|
| C1 | Hồ 6 m và 12 m, cách 2,9 m, 2/4/8 người, để mồi yên: trung vị chờ so với một mình | ≤ 1,9 | 1,16–1,71; **1,21–1,72 sau bản sửa P4 (đo 2026-12-16)** | đủ |
| C1t | Như C1, ghế trong: tỉ lệ chờ > 180 s | ≤ 15 % | 0,1–13,3 % (đêm 12 m 8 người 13,3 %; ngày 12,5 %); **0,1–14,0 % sau bản sửa P4 (ngày 12 m 8 người 14,0 %, đêm 13,8 %)** | **mỏng** |
| C1r | Như C1, mọi người ném lại sau X = 15/30/45/60 s không cắn | Không chết chỗ: trung vị ≤ 2,6 | 1,05–2,52 (luật cũ tới 34,8); **1,02–2,54 sau bản sửa P4** | mỏng; đuôi > 180 s ở 12 m còn 21–27 % khi X = 45–60, **sau bản sửa P4 13,7–34,1 % (đêm 8 người X = 45 nặng nhất)** (backlog: "hồ thật, đám đông ném lại sau 45–60 s", chờ người dùng chốt) |
| C1k | Kênh fixture, 24 người cách 4,5 m, 4/14/24 m | Trung vị ≤ 2,2 | 1,42–1,94 | đủ; đuôi > 180 s ở 14 m khoảng 22 % (người dùng chấp nhận cho fixture, phải đạt trước sông Bước 1 và ao) |
| Bến | 8 điểm spawn, ném 15 m, nghỉ 5 s, 4/8 người | Trung vị ≤ 1,7 | 1,37–1,51 | đủ |
| C2 | Tỉ lệ loài so với một mình cùng ghế | Lệch ≤ 10 điểm; loài đông nhất vẫn đông nhất | lệch tối đa 7 điểm (chép đêm 12 m 8 người) | đủ |
| C2s | Cá lóc, fixture, chạng vạng, sậy 7 m, 4 người cách 3 m | Cá lóc 15–35 %; trung vị ≤ 1,5 | 24 % (một mình 23 %); 1,17 | đủ |
| C3 | Hai người cách ≥ 14 m: trung bình tỉ số theo seed | 0,95–1,10 | 0,983–1,019 (±0,02) | đủ |
| C4 | Người phụ ném lại mỗi 7–40 s cạnh người câu: trung bình | ≥ 0,85 | 0,897 nhỏ nhất; **0,857 sau bản sửa P4 2026-12-14** (48 seed; 0,857 là cột pooled "mean x" của `TestCrowdMeasure`, là số cổng `-fish.crowd.gate` kiểm; trung bình theo seed 0,863 ± 0,027) | mỏng; người dùng chấp nhận lợi thế khoảng 11–13 % (2026-12-12), rồi khoảng 14 % sau bản sửa P4 (2026-12-14) |
| C5 | Người câu ném lại mỗi 15/30/60 s giữa đám đông | Không nhanh hơn để mồi yên | 105–897 % | đủ |
| T34 | Hai phao 3 m ở thềm, TestMeasurements | ≥ 1,1 mọi buổi | 1,177 / 1,201 / 1,188 | khoảng 7–9 % |
| CPU | Fish AI một phòng, kênh 24 mồi / 12 cặp rải xa | p99 mỗi bước ≤ 2 ms | 0,35–0,90 ms (max 2,2 ms) | đủ |

Người câu một mình giữ từng bit: TestJourneyMeasure trùng từng dòng, mọi T trừ T33/T34 trùng luật cũ (T35: hai đĩa cách ≥ 35 m, không có O, trùng từng bit), test `TestSharedWaterNeedsTwoSettledDiscs` so hash bật/tắt P8.

## Đuôi chờ khi đông: thử sửa 2026-12-14 (chưa đạt, không cài)

Mục tiêu: hai đuôi trong backlog ("Fish AI P8: đuôi chờ ở hàng 24 người"). Mọi số là bot giật hoàn hảo, 48 seed, ngày / chạng vạng / đêm, trừ khi ghi khác.

**Nguyên nhân (đo bằng instrumentation, `TestTailInstr`):** P8 bù vùng nước chung với một τ = 20 s, bất kể bao nhiêu mồi cùng rút cá ở đó. Chỗ 3–24 đĩa chồng nhau bị rút nhanh hơn chỗ một cặp nhiều lần nhưng bù không nhanh hơn, nên mức cá quanh mỗi ghế thấp và cả phân bố thời gian chờ giãn khoảng 2 lần (kênh 14 m, 24 người: q50 / q90 là 98 / 255 s, một mình 48 / 118 s). Thêm vào đó: lúc thả mồi giữa đám đông không có mẫu P1 (điểm nằm trong đĩa người khác bị bỏ); khoảng 40 % cá trong vùng để ý của một ghế bị khóa vào mồi bên cạnh; khi cả hàng ném lại, S1 của hàng xóm đuổi 0,8 chép/phút khỏi vùng để ý. Hố sau cú giật của hàng xóm không phải nguyên nhân (cá hồi gần đủ sau 45 s). Phản biện ghi chú: chênh C/E gần phao và xa phao ở kênh 14 m nhỏ (0,72 so với 0,84) trong khi kênh 4 m cạn hơn mà đuôi chỉ 1,5 %, nên đòn bẩy thật là "bù nhanh hơn", không phải "nước dưới nhiều đĩa bị cạn".

**Ứng viên "nước sâu"** (`crowdDeepDiscs` 3, `crowdDeepTauS` 7: nước dưới ≥ 3 đĩa được cân bằng riêng với τ 7 s; cặp và người phụ giữ từng bit):

| | Luật đang chạy | Nước sâu τ 7 |
|---|---|---|
| Kênh 14 m, 24 người, ghế trong > 180 s | 22,0 / 21,1 / 22,8 % | 13,7 / 13,1 / 14,5 % |
| Hồ 12 m, 8 người ném lại sau 45 s | 27,1 / 23,7 / 33,3 % | 15,7 / 14,0 / 20,7 % |
| Hồ 12 m, 8 người ném lại sau 60 s | 21,0 / 16,0 / 23,7 % | 10,2 / 8,7 / 12,9 % |

Đổi τ toàn cục cho kết quả đuôi tương tự (τ 5: kênh 13,4 / 13,1 / 14,9 %) nhưng phá C3, C4, T34.

**Review đối kháng 2026-12-14 (hai người): chặn.**

| Phát hiện | Mức | Phán quyết |
|---|---|---|
| Golden phòng 3 người không còn chạm `OUTCOME_LINE_BREAK`, `make test` đỏ kể cả khi sinh lại | BLOCKER | Xác nhận (sửa được: đổi kịch bản hoặc seed) |
| C2 vế "loài đông nhất vẫn đông nhất" hỏng: C1 đêm 6 m, 8 người: rô phi / chép / trắm 52/42/6 (một mình 42/50/7; luật đang chạy 44/47/9); 4 người 49/48/3. Đứng vững qua 3 offset seed; mọi τ sâu 4–8 đều đảo | BLOCKER | Xác nhận (đối chiếu log gate). Bù nhanh hơn có lợi cho rô phi vì vùng để ý 4 m của nó ít bị chia với hàng xóm |
| Bơm cá theo nhóm: 3–4 tài khoản đứng cách nhau 10–12 m (hàng hoặc hình vuông) câu nhanh hơn mỗi người một mình: tỉ số chờ 0,94–0,96 (luật đang chạy 1,00–1,02). Lý do: nước sâu hồi với τ 7 s, đĩa một mình chỉ hồi qua P3 với τ khoảng 37–55 s | MAJOR | Xác nhận theo cơ chế; số của reviewer, 48 seed |
| Mục tiêu đặt sau khi đo: τ 7 là giá trị nhanh nhất còn qua C2 ≤ 10 điểm; kênh đêm 14,5 % so với mục tiêu ≤ 15 %; hồ ném lại sau 45 s phải đặt mục tiêu ≤ 22 % (trái tiêu chí playtest "ghế giữa > 180 s ≤ 12 %") | MAJOR | Xác nhận |
| Chưa có `/decision`, P8 trong `phase-3-fish-ai.md` và PLAN.md mục 16 chưa sửa | MAJOR | Xác nhận (không cài nên không phát sinh) |
| Trong đám đông 6 m, chen thêm người không còn chậm hơn (1,21 / 1,26 / 1,20 lần với 2 / 4 / 8 người); thêm phao ở xa 10–16 m làm cặp nhanh hơn; số cá sinh và xóa ngầm tăng gấp đôi; test "cặp không đổi" không so với luật đang chạy | MINOR | Ghi lại |

Phần đứng vững: tất định; không có nước sâu thì trùng từng bit với luật đang chạy (một người, cặp, người phụ, hai cặp xa nhau); CPU p99 ≤ 0,85 ms; ném lại giữa đám đông vẫn không có lợi (C5 ≥ 105 %).

**Kết luận:** chỉ đổi tốc độ bù thì không gỡ được đuôi mà không tạo đường bơm cá theo nhóm và không làm rô phi lấn chép ban đêm. Hướng tiếp, nếu làm: chặn tốc độ bù không vượt dòng vào P3 của một đĩa đứng một mình, và bù trung tính theo loài; hoặc đổi mục tiêu đuôi bằng dữ liệu chu kỳ ném lại thật từ playtest. Diff và log của lần thử nằm ở scratchpad của phiên (`p8tail/deep-water.diff`, `p8tail/runs/`), có thể đã bị dọn.

**Hướng đã chọn (người dùng, 2026-12-14):** chưa sửa tiếp. Mục tiêu đuôi chờ được đặt lại bằng dữ liệu playtest: người chơi thật ném lại sau bao lâu khi chưa có cá cắn, và chờ tới đâu thì nói "hết cá" (kịch bản `docs/playtests/2026-12-09-three-species-script.md`, mục 8 và 9). Đuôi chờ vẫn là điều kiện trước sông Bước 1 và ao dịch vụ.
