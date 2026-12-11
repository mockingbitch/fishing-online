# Kịch bản playtest nội bộ – Fight và Fish AI (Phase 2–3)

Ngày soạn: 2026-12-03
Trạng thái: chưa thực hiện

> Đã thay bằng `docs/playtests/2026-12-09-three-species-script.md` (bản build Phase 6). Giữ file này làm lịch sử.

Buổi thử này là điều kiện của cổng Phase 2 và Phase 3 (playtest nội bộ). Nó **không thay** playtest Phase −1, vốn cần người ngoài đội phát triển và chơi trên prototype `prototypes/feel/`. Nếu người chơi của buổi này cũng là người ngoài đội, có thể ghi kết quả cho cả ba tiêu chí ở PLAN.md mục 3.3; việc có tính nó là bằng chứng cho Phase −1 hay không là quyết định của bạn.

## 1. Câu hỏi cần trả lời

1. **Fight (Phase 2):** giằng co với cá trong game thật, qua server, có vui không và có còn giống cảm giác của prototype không? Người chơi có hiểu vì sao mình mất cá không?
2. **Ba loài (Phase 2–3):** người chơi có phân biệt được rô phi, chép, trắm cỏ qua tín hiệu phao, dấu hiệu mặt nước và cảm giác kéo không?
3. **Fish AI (Phase 3):**
   - Người chơi có nhận ra dấu hiệu mặt nước (gợn lăn tăn, bọt tăm, xoáy) không, và có dùng chúng để chọn chỗ ném không?
   - Thời gian chờ cắn có chấp nhận được không? Mục tiêu ở PLAN.md mục 2.6: trung vị 20–45 giây; ở bến câu 12–20 giây.
   - Họ có nhận ra mỗi chỗ có loài cá khác nhau không? Theo dữ liệu, trắm cỏ ở trước bãi sậy, chép ở thềm dốc, rô phi ở bến và mép nông.
   - Người đang câu nhận khoảng 7–13 dấu hiệu mỗi phút. Mức đó có rối mắt hay quá dày không?

4. **Phase 6 (thêm 2026-12-09):**
   - **Câu đáy:** có đoán đúng loài chỉ bằng tiếng chuông, khi tắt inset, không? Đây là P1 ở `docs/content/techniques/bottom-fishing.md` mục 8; dùng fixture cân bằng loài, ≥ 9 cú cắn mỗi người. Có dùng cả hai kỹ thuật không, và vì sao (P2)?
   - **Bóng cá lúc kéo, ban ngày âm u và mưa, nhất là buổi sáng:** có thấy lưng cá tối dưới nước không? Lượt đo tương phản 2026-12-09 còn một dòng sát sàn (18 px). Người dùng chấp nhận và để buổi này quyết có cần bóng đậm hơn không.

Ba tiêu chí ở PLAN.md mục 3.3, ghi lại nếu có dữ liệu:

1. Phân biệt được ba loài qua tín hiệu phao và cảm giác kéo.
2. Người chơi mới câu được con cá đầu tiên trong vòng 3 phút.
3. Đa số muốn câu tiếp sau con cá đầu tiên.

## 2. Bản build

Chạy từ thư mục gốc, mỗi lệnh một cửa sổ terminal:

```bash
make db-up     # PostgreSQL trong Docker
make server    # server Go ở :8080 (phiên bản Phase 3)
make web       # client ở http://localhost:5173
```

- Kiểm tra trước: `curl localhost:8080/readyz` trả `{"status":"ok","db":"ok"}`, và `curl localhost:8080/api/v1/version` có `"phase":"3"`.
- Mở `http://localhost:5173` bằng Chrome trên máy có GPU thật, cửa sổ toàn màn hình, có chuột.
  - Ô FPS ở góc trái trên phải ổn định trên 30. Dưới 20 thì cảm giác fight sai lệch; ghi lại và đổi máy.
  - Chất lượng để `High` nếu máy chạy nổi.
- **Bắt buộc bật loa hoặc tai nghe.** Tiếng hãm và tiếng dấu hiệu mặt nước là kênh phản hồi chính. Âm thanh chưa ai nghe thử, nên buổi này cũng là lần kiểm tra âm thanh đầu tiên.
- Mỗi lần chỉ một người chơi. Phase 3 chưa hiển thị người chơi khác (đó là Phase 4).
- Cấu hình cân bằng nằm trong `packages/game-data/data/` (`species.json`, `fishing.json`, `zones.json`, `gear.json`). Mọi giá trị đang là `assumed`. Ghi lại ngày và giờ của bản build đã dùng.
- Máy đang chạy container Docker nặng của dự án khác thì tắt trước, nếu không FPS sẽ thấp.

### Những điều người điều phối cần biết (không nói cho người chơi)

- **Điều khiển:**
  - Đi bộ: W A S D hoặc phím mũi tên; giữ Shift để chạy.
  - Quay camera: kéo chuột trái.
  - Ném: giữ chuột trái hoặc Space để lấy lực, thả ra để ném.
  - Giật khi cá cắn: bấm chuột trái hoặc Space.
  - Fight: giữ chuột trái hoặc Space để thu dây; lăn chuột hoặc Q / E để chỉnh hãm.
  - Thu cần: R. Bật/tắt khung zoom phao: Z.
- Game **không có** phím cố định loài, chế độ thử mù hay bảng thống kê như prototype. Loài chỉ được chọn bằng chỗ ném, và chỉ được ghi bằng tay.
- Tên loài chỉ hiện trong dòng kết quả ở cuối lượt câu: khi bắt được, khi đứt dây, hoặc khi sổng cá.
- Mỗi loài có kiểu dấu hiệu mặt nước riêng (đáp án, không nói cho người chơi):
  - rô phi: gợn lăn tăn;
  - chép: vệt bọt tăm tiến về phao;
  - trắm cỏ: một vòng xoáy gần phao.
- Bán kính của dấu hiệu:
  - Thấy được trong khoảng 20 m quanh người chơi, hoặc trong 6 m quanh phao của chính họ.
  - Phao rơi làm cá gần đó dạt ra. Giật làm cá ở gần bỏ đi.
  - Ném đi ném lại không làm cá tới nhanh hơn.

## 3. Người chơi

- Tối thiểu 3 người; 5 người thì tốt hơn. Đây là playtest nội bộ nên được dùng người trong đội, nhưng ghi rõ ai đã từng đọc thiết kế hoặc từng chơi prototype.
- Với mỗi người, ghi lại:
  - Đã từng đi câu thật chưa.
  - Đã từng chơi game câu cá chưa.
  - Có hay chơi game bằng chuột và bàn phím không.
  - Đã chơi prototype Phase −1 chưa.

## 4. Kịch bản

Mỗi người khoảng 30 phút. Người điều phối ngồi cạnh, bấm giờ, quan sát, không giải thích. Nếu người chơi kẹt quá 2 phút ở cùng một việc, được gợi ý đúng một câu và ghi lại câu đó.

### Phần A – Chơi tự do, không hướng dẫn (10 phút)

1. Mở game ở điểm xuất phát. Không nói gì thêm.
2. Bấm giờ từ lúc vào hồ (thấy nhân vật), và một lần nữa từ lần ném đầu tiên, tới khi con cá đầu tiên được kéo lên bờ.
3. Quan sát và ghi lại:
   - Họ tự hiểu cách ném chưa. Lần ném đầu rơi xuống nước hay lên bờ.
   - Họ nhìn khung zoom phao (góc phải trên) hay nhìn phao trong cảnh chính.
   - Họ có nhìn hoặc chỉ tay vào dấu hiệu trên mặt nước không. Có nói gì về chúng không. Có nghe thấy tiếng của chúng không.
   - Lần đầu có cá cắn: giật sớm, muộn hay đúng lúc.
   - Lần đầu fight: có giữ thu dây suốt không, mất bao lâu để hiểu phải ngừng khi cá kéo, có tự tìm ra việc chỉnh hãm không.
   - Họ có tự đi bộ sang chỗ khác không, và vì sao (chán chờ, thấy dấu hiệu, thấy bãi sậy).
   - Lúc nào họ nói thành tiếng, cười, kêu lên, hoặc ngả người ra sau vì chán.
4. Ghi thời gian chờ của từng lần ném, từ lúc phao chạm nước tới lúc cá cắn hoặc người chơi bỏ cuộc thu cần.
5. Sau con cá đầu tiên, hỏi ngay: "Bạn có muốn câu tiếp không?" Ghi câu trả lời và thái độ.

### Phần B – Ba chỗ câu (12 phút)

Người điều phối chỉ chỗ đứng, không nói ở đó có loài gì. Mỗi chỗ khoảng 4 phút, câu ít nhất hai lượt. Người chơi được đọc dòng kết quả.

1. **Bến câu:** ngay điểm xuất phát, ném vừa phải. Nhiều rô phi, có chép.
2. **Trước bãi sậy:** đứng cạnh một đám sậy trên bờ, ném gần, dưới 14 m tính từ mép nước. Phần lớn là trắm cỏ.
3. **Thềm dốc:** chỗ bờ trống không có sậy, ném xa vừa, khoảng 8–22 m từ mép nước. Phần lớn là chép.

Với mỗi lượt câu, ghi: chỗ, thời gian chờ, dấu hiệu thấy trước khi cắn, kết quả (bắt được, đứt dây, sổng, giật sớm, giật muộn, mất mồi), loài, thời gian fight.

Cuối phần B, hỏi: "Ba chỗ vừa rồi khác nhau thế nào?"

### Phần C – Đoán loài (8 phút)

Game không có chế độ thử mù, nên làm thủ công:

1. Dán một mảnh giấy che dòng kết quả ở giữa phía dưới màn hình, hoặc yêu cầu người chơi không đọc nó.
2. Người chơi tự chọn chỗ câu.
3. Mỗi khi có cá cắn, kể cả khi giật hụt, hỏi hai lần:
   - **Ngay sau tín hiệu phao:** "Bạn đoán là loài nào? Vì sao?"
   - **Sau khi fight xong:** hỏi lại "Bạn đoán là loài nào? Vì sao?" rồi mới mở giấy xem đáp án.
4. Làm ít nhất 6 lượt. Không bảo đảm được đủ ba loài vì loài do Fish AI quyết định; nếu thiếu loài nào, gợi ý người chơi đổi chỗ và ghi lại.

## 5. Câu hỏi sau khi chơi

1. Bạn có muốn chơi tiếp không? Vì sao?
2. Lúc nào hồi hộp nhất? Lúc nào chán nhất?
3. Thời gian chờ cá cắn: quá lâu, vừa, hay quá nhanh?
4. Bạn có thấy gì trên mặt nước ngoài phao không? Những thứ đó cho bạn biết điều gì?
5. Mặt nước có quá nhiều chuyển động, hay quá ít?
6. Bạn chọn chỗ ném dựa vào đâu?
7. Bạn biết cá sắp đứt dây nhờ đâu? Biết cá đang kéo dây ra nhờ đâu?
8. Ba loài cá khác nhau ở điểm nào?
9. Có lần nào bạn mất cá mà không hiểu vì sao không?
10. Bạn có nghe được âm thanh nào giúp ích không? Âm thanh nào khó chịu?
11. Điều gì khó hiểu nhất? Nếu được đổi một thứ, bạn đổi gì?

## 6. Bảng ghi số liệu

Tổng hợp cho từng người:

| Người chơi | Đi câu thật | Chơi game câu cá | Từng chơi prototype | FPS | Vào hồ → con cá đầu tiên | Lần ném đầu → con cá đầu tiên | Đứt dây | Sổng cá | Giật sớm | Giật muộn | Mất mồi | Muốn chơi tiếp |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | | | | | | | | | | | | |
| 2 | | | | | | | | | | | | |
| 3 | | | | | | | | | | | | |
| 4 | | | | | | | | | | | | |
| 5 | | | | | | | | | | | | |

Từng lượt câu (một dòng cho mỗi lần ném, cả phần A, B, C):

| Người chơi | Phần | Chỗ | Chờ (giây) | Dấu hiệu thấy trước khi cắn | Kết quả | Loài | Fight (giây) | Đoán sau tín hiệu phao | Đoán sau fight |
|---|---|---|---|---|---|---|---|---|---|
| | | | | | | | | | |

Đoán loài (phần C):

| Người chơi | Rô phi đúng / tổng | Chép đúng / tổng | Trắm cỏ đúng / tổng | Dấu hiệu họ dựa vào |
|---|---|---|---|---|
| 1 | | | | |
| 2 | | | | |
| 3 | | | | |

## 7. Ngưỡng đánh giá đề xuất

Các ngưỡng dưới đây là đề xuất, cần được chốt trước buổi thử để không chỉnh theo kết quả.

| Tiêu chí | Đạt khi |
|---|---|
| Phân biệt ba loài | Ít nhất 2/3 số lượt đoán sau fight đúng, và không loài nào dưới một nửa |
| Con cá đầu tiên | Ít nhất 4/5 người (hoặc tất cả, nếu chỉ có 3 người) câu được trong 3 phút tính từ lần ném đầu |
| Muốn câu tiếp | Hơn một nửa trả lời có mà không cần gợi ý |
| Thời gian chờ | Trung vị của mọi lượt nằm trong 20–45 giây, và không quá một người nói "quá lâu" |
| Dấu hiệu mặt nước | Ít nhất một nửa số người tự nhắc tới dấu hiệu trên mặt nước mà không được hỏi, và không quá một người nói mặt nước rối mắt |
| Mất cá có lý do | Ở mọi lần đứt dây hoặc sổng cá, người chơi giải thích được lý do sau khi đọc dòng kết quả |

## 8. Sau buổi thử

Mang ghi chú và các bảng về, chạy `/playtest phân tích <đường dẫn ghi chú>` để lập báo cáo, rồi `/phase-gate` để quyết định Phase 3 có qua không.
