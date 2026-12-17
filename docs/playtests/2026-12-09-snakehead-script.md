# Kịch bản playtest – Cá lóc (`snakehead`)

Ngày soạn: 2026-12-09
Trạng thái: **chưa thực hiện**. Chưa có kết quả nào trong tài liệu này.

Đi kèm:
- Checklist dựng máy: `docs/playtests/2026-12-09-facilitator-checklist.md`.
- Bộ ghi lượt câu dán vào DevTools: `docs/playtests/2026-12-09-bite-logger.js`.

Nguồn: `docs/content/species/snakehead.md` v2, mục 8 (P-L1…P-L6) và mục 7; `docs/design/phase-6-snakehead.md`; backlog dòng T12d.

**Chạy SAU buổi ba loài** (`docs/playtests/2026-12-09-three-species-script.md`), vì:
- PLAN.md mục 16, dòng "Cá lóc (Phase 6)", nhánh a: cá lóc chỉ vào `zones.json` thật sau khi buổi ba loài có kết quả. Đến lúc đó cá lóc chỉ có trong hồ qua fixture.
- P-L1 so độ chính xác đoán ba loài cũ của mỗi người với chính họ ở buổi ba loài.

## 0. Việc phải chốt trước buổi thử

**Đã chốt 2026-12-17** (người dùng: "làm theo đề xuất, dùng phương án 5 người"): thứ tự bỏ phần và cách chạy buổi này trong gói gộp được chốt ở `docs/playtests/2026-12-17-release-playtest-pack.md`, mục 0.

**Đã chốt 2026-12-11 (điều phối).** Các điểm dưới đây chỉ đổi cách chạy buổi thử, không đổi mục tiêu nào trong `snakehead.md`:

- **P-L2:** theo phương án (a), kéo dài tới khi đủ 10 cú cá lóc, trần 30 phút. Ghi thời gian thật.
- **P-L1:** kéo dài tới khi đủ 16 cú, trần 18 phút.
- **Che dòng kết quả:** che ở P-L1 và P-L3, không che ở P-L2.
- Người dùng muốn đổi thì sửa ở đây trước buổi.

Phần còn lại của mục này giữ nguyên để ghi lý do.

1. **Cỡ mẫu P-L2 không đạt được trong 18 phút với cá lóc khoảng 40 % số cú cắn** (số đo ở mục 2.1).
   - Bài đo Go với người chơi mô hình (giật hoàn hảo, 25 s giữa hai cú cắn) cho số cú cá lóc trong 18 phút:
     - p10 / trung vị / p90 = 5 / 8 / 11–12;
     - với 12 s giữa hai cú cắn: 7 / 11 / 15.
   - Người thật chậm hơn mô hình. Giữ nguyên 18 phút và luật "ít hơn 10 cú cá lóc thì loại người đó" thì phần lớn người chơi sẽ bị loại.
   - Ba phương án:
     - **(a)** Kéo dài P-L2 tới khi đủ 10 cú cá lóc, trần 30 phút. Ghi thời gian thật. Người soạn đề xuất phương án này.
     - **(b)** Giữ 18 phút và chấp nhận loại người.
     - **(c)** Tăng tỉ lệ cá lóc trong fixture L lên khoảng 55 %. Như vậy là lệch khỏi "khoảng 40 %" của đề xuất.
   - Đổi mục tiêu trong `snakehead.md` thì phải qua `/decision`.
2. **Cỡ mẫu P-L1:** cần ≥ 16 cú mỗi người trong 12 phút. Bài đo cho 13 / 14 / 15 cú (p10 / trung vị / p90) với 25 s giữa hai cú cắn. Đề xuất kéo dài tới khi đủ 16 cú, trần 18 phút.
3. **Che dòng kết quả ở P-L2.** Đề xuất đọc như sau, cần người dùng xác nhận:
   - "Che dòng kết quả như phần C" áp cho P-L1 và P-L3.
   - P-L2 là bài học, và lời giải đến qua ghi chú giật trượt "Giật sớm: cá lóc chưa nuốt mồi" (`snakehead.md` mục 4). Vì vậy ở P-L2 **không** che.
4. Ngưỡng ở mục 8 giữ đúng `snakehead.md` mục 8; chỉ cần chốt cách tính.

## 1. Câu hỏi cần trả lời

| # | Câu hỏi | Phần |
|---|---|---|
| P-L1 | Thêm cá lóc có làm người chơi kém đoán ba loài cũ không? | 1 |
| P-L2 | Người chơi có học được "phao mất hút thì chờ, phao nổi lại mới giật" không? | 2 |
| P-L3 | Sau fight, có nhận ra con cá lóc không? | 1 |
| P-L4 | Khi cá lóc thắng, người chơi thấy là lỗi của mình hay của game? | 1, 2 |
| P-L5 | Với đồng hồ ngày ngắn và dữ liệu thật, có ai tự nhận ra chạng vạng có gì khác không? | Nhóm |
| P-L6 | Lúc chạng vạng có nhiều người ra mép sậy hơn ban ngày không? | Nhóm |
| T12d | Ở mép sậy lúc chạng vạng, người chơi có tự ném lại liên tục không? Bao lâu một lần? | 3 |

Thêm, chỉ quan sát:
- tiếng "bụp" và "lóc" có nghe rõ không;
- vòng nước lúc phao chìm có thấy ở cảnh chính không (R1 chưa đo);
- fight quẫy lặp có khác rõ ba loài kia không.

### T12d: vì sao cần quan sát

- Bài đo Go trên fixture `snakehead-lake`: ném lại mỗi 30 s nhanh hơn để yên 9–11 % lúc chạng vạng và đêm, trong khi cổng yêu cầu ≥ 95 %. Cụ thể:
  - chạng vạng: 91,0 %;
  - đêm, ném lại mỗi 30 s: 89,5 %;
  - đêm, ném lại mỗi 15 s: 94,9 %.
  - Sau bản sửa luật P4 ngày 2026-12-14, ném lại còn có lợi hơn: chạng vạng mỗi 15 s 89,2 %, mỗi 30 s 84,9 %; đêm mỗi 15 s 89,1 %, mỗi 30 s 86,3 % (`docs/content/species/snakehead.md`).
- Ba phương án dữ liệu đều không đạt.
- Người dùng phải chọn: sửa luật Fish AI cho loài thưa, nới mục tiêu, hoặc để nguyên.
- Lợi thế 9–11 % (11–15 % sau bản sửa P4) chỉ quan trọng nếu người chơi thật **có** ném lại đều đặn. Phần 3 đo điều đó.

## 2. Bản build

Như buổi ba loài (checklist bước 3): server :18097 trên database `ufj_fixture`, Vite thứ hai :5215 với `UFJ_GAME_DATA_DIR`, Chrome GPU thật, loa, chất lượng High nếu chạy nổi.

Kiểm tra trước mỗi người:
- `/readyz` ok;
- `/api/v1/version` có `"phase":"6"`;
- dòng log `game data loaded dir=…` trùng thư mục của Vite;
- sổ cá (J) có **4 ô**: rô phi, chép, trắm, cá lóc. Nếu chỉ 3 ô thì client không nạp dữ liệu fixture; dừng lại và sửa trước khi tiếp tục.

| Cấu hình | Fixture (theo thứ tự) | Mốc giờ (`pt_data`) | Dùng cho |
|---|---|---|---|
| D | `snakehead-lake,snakehead-d,long-day-clear` | 0,175 | Phần 1 (P-L1, P-L3, P-L4) |
| L | `snakehead-lake,snakehead-l,long-day-clear` | 0,175 | Phần 2 (P-L2, P-L4) |
| T | `snakehead-lake,weather-clear` (ngày thật 40 phút) | 0,525: khoảng 1 phút trước chạng vạng | Phần 3 (T12d) |
| N | `snakehead-lake,ten-minute-day` | 0,40: khoảng 90 s trước chạng vạng | Phần nhóm (P-L5, P-L6) |

- D và L bỏ `densityAt` của vùng mép sậy, nên tỉ lệ loài ở đó không đổi theo giờ. `long-day-clear` chỉ ghim nhìn trời (ban ngày, quang), để độ đọc của phao không lệch theo buổi.
- T và N là dữ liệu cá lóc như đề xuất (`snakehead-lake`), đồng hồ chạy thật:
  - T: ngày 40 phút. Chạng vạng kéo dài 6 phút, mật độ chuyển trong 2 phút đầu.
  - N: ngày 10 phút. Chạng vạng 90 s.
  - Thời tiết của N chạy theo xích thật, rút gọn theo tỉ lệ 600/2 400. Bộ ghi lượt câu ghi lại thời tiết.

### 2.1. Số đo của fixture (Go, 2026-12-09, mọi số `assumed`)

Cách đo:
- `TestPlaytestMix` (`services/server/internal/fish/playtest_mix_test.go`), chỉ chạy khi có flag `-fish.playtest`.
- Chỗ câu: cung sậy tây nam (203–216°), ném vào 7–13 m tính từ mép nước. Phao và đáy dùng chung Fish AI.
- Người chơi mô hình giật ngay mọi cú cắn. Phao mới chạm nước 25 s sau mỗi cú cắn, ở điểm ngẫu nhiên.
- 2 000 phiên mỗi buổi, seed 20261209.

| Dữ liệu, chỗ | Rô phi | Chép | Trắm | Cá lóc | Chờ (trung vị, p90) | Cú cắn mỗi phiên (p10 / trung vị / p90) |
|---|---|---|---|---|---|---|
| D, mép sậy, 12 phút, ngày / chạng vạng / đêm | 23,1–24,3 % | 24,2–24,8 % | 24,5–25,7 % | 26,1–26,9 % | 27,0 s; 43 s | 13 / 14 / 15 (12 s giữa hai cú: 16–17 / 18 / 20) |
| L, mép sậy, 18 phút, ngày / chạng vạng / đêm | 16,9–17,9 % | 21,8–22,3 % | 20,1–21,6 % | 39,5–39,9 % | 25,5–26,0 s; 44,5 s | 19 / 21 / 22–23 cú; cá lóc 5 / 8 / 11–12 (12 s giữa hai cú: 7 / 11 / 15) |
| `snakehead-lake` (dùng ở T, N), mép sậy, 12 phút, ngày | 9,4 % | 31,4 % | 57,8 % | 1,5 % | 39,5 s; 60,5 s | 9 / 11 / 12 |
| như trên, chạng vạng (giữa buổi, sau blend) | 7,9 % | 25,4 % | 46,2 % | 20,5 % | 36,5 s; 57 s | 10 / 11 / 13 |
| như trên, đêm | 7,5 % | 29,6 % | 51,5 % | 11,4 % | 39,0 s; 62 s | 9 / 11 / 12 |

Biên 95 % của tỉ lệ gộp là ±0,5 điểm. Một người chơi chỉ thấy 14–21 cú, nên tỉ lệ của riêng họ dao động nhiều hơn nhiều.

Lệnh tái lập:

```bash
cd services/server
go test -count=1 ./internal/fish -run TestPlaytestMix -v -data.fixture=snakehead-lake,snakehead-d -fish.playtest=reed -fish.playtest.minutes=12
go test -count=1 ./internal/fish -run TestPlaytestMix -v -data.fixture=snakehead-lake,snakehead-l -fish.playtest=reed -fish.playtest.minutes=18
go test -count=1 ./internal/fish -run TestPlaytestMix -v -data.fixture=snakehead-lake -fish.playtest=reed -fish.playtest.minutes=12
```

### Những điều người điều phối cần biết (không nói cho người chơi)

- **Chỗ đứng: trước bãi sậy, cung tây nam.** Từ điểm xuất phát đi sang trái theo bờ, tới đám sậy. Script kiểm thử đứng ở (x −57,1; z 27,05) và quay về giữa hồ (yaw 1,047 rad). Ngày 2026-12-09, script đi tới đó và câu được cá lóc trên fixture D.
  - Mọi cung sậy đều là vùng `reed_edge`. Bài đo chỉ dùng cung tây nam.
  - Ném gần: phao rơi trong 14 m tính từ mép nước.
- **Đáp án cá lóc (`snakehead.md` mục 2):**
  - Câu phao: không báo trước. Phao **mất hút** ("bụp", vòng sủi), ở dưới 0,7–1,3 s, rồi **nổi lại** ("lóc"). Cửa sổ giật mở lúc phao nổi lại. Giật lúc phao đang dưới nước là giật sớm.
  - Câu đáy: chuông im, rồi "keng" dồn ngay, không có chuỗi "tinh" dài trước. Giật ngay khi nghe "keng".
  - Fight: quẫy khoảng mỗi 4 s, có pha lao về phía người câu (dây võng).
  - Không có dấu hiệu mặt nước riêng.
- Ghi chú giật trượt có tên loài ("Giật sớm: cá lóc chưa nuốt mồi") hiện ở dòng kết quả. Che dòng này ở phần 1.

## 3. Người chơi

- **Ít nhất 5 người**, mỗi người khoảng 45–65 phút, cộng 20 phút cho phần nhóm.
- Nên là **chính những người của buổi ba loài**, dùng lại mã N1…N5. P-L1 so với chính họ. Người mới thì không có mốc so sánh; vẫn ghi, nhưng tách riêng khi phân tích.
- Dùng lại tài khoản `n1`…`n5` trên `ufj_fixture`. Sổ cá của họ sẽ có thêm ô cá lóc; đó là hành vi thật của fixture.
- Phần nhóm cần ≥ 2 người chơi cùng lúc trên hai máy (mục 4, phần nhóm).

## 4. Kịch bản

Quy tắc chung:
- Như buổi ba loài: ngồi cạnh, không giải thích; kẹt quá 2 phút thì gợi ý đúng một câu và ghi lại.
- Dán lại bộ ghi lượt câu sau mỗi lần tải trang; lưu log trước mỗi lần đổi cấu hình.

Trước phần 1, nói đúng một câu: "Hồ hôm nay có thêm một loài cá mới." Không nói tên loài, không nói cách câu.

### Phần 1 – Phân biệt bốn loài (P-L1, P-L3, P-L4; cấu hình D, 12 phút, tối đa 18)

1. Che dòng kết quả. Nhắc: không mở sổ cá (J).
2. Người chơi câu phao ở mép sậy tây nam (chỉ chỗ đứng).
3. Mỗi cú cắn, kể cả giật hụt, hỏi hai lần:
   - **Ngay sau tín hiệu phao:** "Bạn đoán là loài nào? Vì sao?"
   - **Sau khi fight xong:** hỏi lại, rồi mới lật giấy xem đáp án.
4. Đủ 16 cú thì dừng, kể cả trước 12 phút. Chưa đủ ở phút 12 thì kéo dài tới khi đủ 16 cú hoặc tới phút 18 (theo lựa chọn ở mục 0). Ghi số cú thật.
5. **P-L4:** mỗi khi cá lóc thắng (đứt dây, tuột lưỡi, sổng), sau khi lật giấy, hỏi: "Bạn thua vì mình hay vì game?" Ghi nguyên văn.

### Phần 2 – Học cá lóc (P-L2, P-L4; cấu hình L, 18 phút, hoặc theo mục 0)

1. **Không che** dòng kết quả (mục 0, điểm 3). Người chơi được đọc ghi chú giật trượt.
2. Câu phao ở cùng chỗ. Không hỏi đoán loài, để người chơi tập trung học.
3. Người điều phối chỉ đếm và ghi, không nói gì:
   - mỗi cú cá lóc: giật lúc phao đang chìm (sớm), sau khi nổi lại (đúng), hay muộn;
   - cú thứ mấy thì người chơi bắt đầu chờ.
   Bộ ghi lượt câu ghi `outcome`, `missedSpeciesId`, `tPlunge`, `tSurface`, `tStrike`, `surfaceToStrikeMs`.
4. Dừng theo phương án đã chốt ở mục 0. Ghi số cú cá lóc thật và thời gian thật.
5. **P-L4:** như phần 1.
6. Cuối phần, hỏi: "Con cá mới cắn câu thế nào? Bạn làm gì để câu được nó?"

### Phần 3 – Ném lại ở mép sậy lúc chạng vạng (T12d; cấu hình T, khoảng 9 phút)

1. Dựng T đúng lúc người chơi sẵn sàng: `pt_data snakehead-lake,weather-clear 0.525`, chạy server và Vite, F5. Khoảng 1 phút sau là chạng vạng; chạng vạng kéo dài 6 phút.
2. Nói một câu: "Câu ở mép sậy này cho tới khi tôi bảo dừng." Không nói gì về giờ hay về cá lóc.
3. Không che dòng kết quả. Cho câu tới khoảng 1 phút sau khi trời tối hẳn (khoảng 8–9 phút).
4. Quan sát và ghi:
   - người chơi có tự thu cần (R) khi chưa có cá cắn không;
   - bao lâu sau khi phao chạm nước thì thu;
   - có ném lại cùng chỗ không;
   - có nói lý do không ("chờ lâu quá", "đổi chỗ", "thử lại").
   Bộ ghi lượt câu ghi mỗi lần thu cần là một lượt `RETRIEVED` có `tCast` và `tResult`, kèm `period`.
5. Hỏi sau phần: "Vừa rồi bạn có thu cần ném lại lần nào không? Vì sao?" Không nhắc tới cá lóc.

Đọc kết quả, chỉ quan sát, không có ngưỡng:
- Với mỗi người, lấy các lượt có `period` là `dusk` hoặc `night` và đứng ở mép sậy. Lấy `track` có `x`, `z` gần chỗ đứng, góc 200–219° quanh tâm hồ (0, 60).
- Tính:
  - số lượt `RETRIEVED` không có cắn;
  - trung vị thời gian từ phao chạm nước tới lúc thu;
  - tỉ lệ lượt kết thúc bằng thu cần.
- So với các chính sách mà T12d đã đo: ném lại mỗi 15 s, 30 s, 60 s.
  - Nếu người chơi gần như không thu cần trước 60 s, lợi thế đo được ít có tác động thật. Hướng "để nguyên" hoặc "nới mục tiêu" có thêm cơ sở.
  - Nếu người chơi thu đều đặn mỗi 15–30 s, lợi thế là thật. Hướng "sửa luật Fish AI cho loài thưa" có thêm cơ sở.
- Kết quả này chỉ là đầu vào cho quyết định của người dùng.

### Phần nhóm – Chạng vạng với dữ liệu thật (P-L5, P-L6; cấu hình N, 20 phút, ≥ 2 người cùng lúc)

1. Cần ≥ 2 máy có GPU, loa riêng, mỗi máy một người. Vite thứ hai phải mở ra mạng LAN. **Chưa chạy thử** cấu hình này:
   - thêm `--host 0.0.0.0` vào lệnh Vite ở checklist bước 5;
   - thêm origin của máy kia vào `WS_ALLOWED_ORIGINS`, ví dụ `WS_ALLOWED_ORIGINS=http://localhost:5215,http://127.0.0.1:5215,http://<IP-máy-chủ>:5215`;
   - máy kia mở `http://<IP-máy-chủ>:5215`.
   - Thiếu origin thì đăng nhập bị 403 `origin_not_allowed`.
   - Mở cổng ra mạng chỉ trong mạng nội bộ tin cậy, và tắt ngay sau buổi.
2. Dựng N: `pt_data snakehead-lake,ten-minute-day 0.40`. Mỗi người dán bộ ghi lượt câu ở máy mình.
3. Không nói gì về giờ, về chỗ hay về loài. Chơi tự do 20 phút, tức khoảng hai ngày; chạng vạng đầu tiên tới sau khoảng 90 s.
4. **P-L6:** mỗi phút, người điều phối ghi mỗi người đang đứng ở đâu (bến, mép sậy, thềm, nơi khác) và buổi trên màn hình. Bộ ghi lượt câu cũng ghi vị trí mỗi 5 s.
5. **P-L5:** cuối phần, hỏi riêng từng người: "Lúc chạng vạng có gì khác?" Ghi nguyên văn. Đạt khi tự nhắc tới cá lóc hoặc mép sậy.

## 5. Câu hỏi sau khi chơi

1. Loài cá mới khác ba loài kia thế nào: lúc cắn câu, lúc kéo?
2. Lần đầu thấy phao mất hút, bạn nghĩ gì, làm gì?
3. Bạn có nghe tiếng phao chìm và tiếng phao nổi lại không? Tiếng nào giúp bạn?
4. Ghi chú "Giật sớm: cá lóc chưa nuốt mồi" có giúp không? Có thấy khó chịu không?
5. Khi cá mới thắng bạn, lỗi là của bạn hay của game?
6. Kéo con cá mới có vui hơn, ngang, hay khó chịu hơn ba loài kia?
7. (Phần nhóm) Lúc chạng vạng có gì khác? Bạn có đổi chỗ không, vì sao?
8. Điều gì khó hiểu nhất?

## 6. Bảng ghi số liệu

### Theo người

| Người | Có ở buổi ba loài | Đoán ba loài cũ sau fight, buổi ba loài (C): đúng / tổng | P-L1: đoán ba loài cũ sau fight: đúng / tổng | P-L1: số cú, thời gian | P-L3: cá lóc đúng sau fight / tổng cá lóc | P-L2: số cú cá lóc, thời gian | P-L2: giật sớm / dính từ cú cá lóc thứ 7 | P-L4: "vì mình" / tổng lần hỏi | T12d: lượt thu cần không cắn / tổng lượt, trung vị giây tới lúc thu (chạng vạng và đêm) |
|---|---|---|---|---|---|---|---|---|---|
| N1 | | | | | | | | | |
| N2 | | | | | | | | | |
| N3 | | | | | | | | | |
| N4 | | | | | | | | | |
| N5 | | | | | | | | | |

### Từng lượt (phần 1, 2, 3)

| Người | Phần | Chờ (s) | Kết quả | Loài / loài giật trượt | Giật lúc (chìm / nổi lại / muộn) | Đoán sau tín hiệu | Đoán sau fight | "Vì mình hay vì game" |
|---|---|---|---|---|---|---|---|---|
| | | | | | | | | |

### Phần nhóm (P-L5, P-L6)

| Phút | Buổi trên màn hình | Người A ở | Người B ở | Người C ở | Ghi chú |
|---|---|---|---|---|---|
| 1 | | | | | |

| Người | P-L5: câu trả lời "lúc chạng vạng có gì khác?" | Có tự nhắc cá lóc hoặc mép sậy |
|---|---|---|
| | | |

## 7. Che dòng kết quả

- Như buổi ba loài (mục 7 kịch bản ba loài): giấy che dòng kết quả, không che thanh lực căng và inset.
- Che ở phần 1. Không che ở phần 2, 3 và phần nhóm (mục 0, điểm 3).
- Sổ cá (J) lộ loài vừa bắt: nhắc không mở ở phần 1.

## 8. Ngưỡng (`snakehead.md` mục 8, giữ nguyên)

| # | Đạt khi | Cách tính đề xuất |
|---|---|---|
| P-L1 | Độ chính xác đoán ba loài cũ không thấp hơn buổi ba loài quá 10 điểm | Theo từng người, đoán sau fight, rồi lấy trung vị độ chênh của nhóm. Mốc là phần C của buổi ba loài |
| P-L2 | Từ cú cá lóc thứ 7: giật sớm ≤ 35 % và dính ≥ 50 % | Gộp các cú từ thứ 7 trở đi của những người có ≥ 10 cú cá lóc. "Dính" là cá đã mắc câu: `LANDED`, `LINE_BREAK`, `HOOK_LOST` |
| P-L3 | ≥ 80 % | Đoán đúng cá lóc sau fight, trên mọi cú cá lóc của phần 1 |
| P-L4 | ≥ 70 % trả lời "vì mình" | |
| P-L5 | ≥ 60 % tự nhắc tới cá lóc hoặc mép sậy | |
| P-L6 | Chỉ quan sát | |
| T12d | Chỉ quan sát (mục 4, phần 3) | |

## 9. Sau buổi thử

1. Lưu kết quả vào `docs/playtests/2026-12-09-results/snakehead/` (checklist bước 7).
2. Chạy `/playtest phân tích docs/playtests/2026-12-09-results/snakehead/`. Báo cáo: `docs/playtests/2026-12-09-snakehead-report.md`.
3. Kết quả phần 3 đưa vào quyết định T12d (backlog).
4. Mọi thay đổi số liệu hay luật đi qua `/decision`.
