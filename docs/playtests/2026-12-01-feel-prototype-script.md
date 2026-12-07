# Kịch bản playtest – Feel Prototype (Phase −1)

Ngày soạn: 2026-12-01
Trạng thái: chưa thực hiện

## 1. Câu hỏi cần trả lời

Giằng co với cá bằng chuột và bàn phím trên trình duyệt có vui không?

Ba tiêu chí trải nghiệm ở PLAN.md mục 3.3:

1. Người chơi phân biệt được ba loài cá chỉ qua tín hiệu phao và cảm giác kéo.
2. Người chơi mới câu được con cá đầu tiên trong vòng 3 phút.
3. Đa số người chơi muốn câu tiếp sau con cá đầu tiên.

## 2. Bản build

- Thư mục: `prototypes/feel/`
- Chạy: `npm install` rồi `npm run dev`, mở địa chỉ Vite in ra bằng Chrome trên máy tính có chuột.
- Cấu hình cân bằng: `src/config.ts`, toàn bộ giá trị đang là giả định.
- Bắt buộc bật loa hoặc tai nghe. Tiếng hãm là kênh phản hồi chính.
- Thời gian chờ cắn đang là 10–25 giây.

## 3. Người chơi

- Tối thiểu 3 người ngoài đội phát triển; 5 người thì tốt hơn.
- Với mỗi người, ghi lại:
  - Đã từng đi câu thật chưa.
  - Đã từng chơi game câu cá chưa.
  - Có hay chơi game bằng chuột và bàn phím không.

## 4. Kịch bản

Mỗi người khoảng 20 phút. Người điều phối ngồi cạnh, quan sát, không giải thích.

### Phần A – Chơi tự do, không hướng dẫn (8 phút)

1. Mở game, để người chơi tự đọc màn hình bắt đầu. Không nói gì thêm.
2. Bấm giờ từ lần ném đầu tiên. Bảng thống kê trong game (phím Tab) cũng tự ghi thời gian tới con cá đầu tiên.
3. Quan sát và ghi lại:
   - Người chơi có nhìn vào khung zoom phao không, hay nhìn vào phao ở cảnh chính.
   - Lần đầu có cá cắn, họ giật sớm, muộn hay đúng lúc.
   - Lần đầu fight, họ có giữ nút thu dây suốt không. Mất bao lâu để hiểu phải ngừng khi cá kéo.
   - Họ có tự phát hiện ra việc chỉnh hãm không.
   - Lúc nào họ nói thành tiếng, cười, kêu lên, hoặc ngả người ra sau vì chán.
4. Sau con cá đầu tiên, hỏi ngay: "Bạn có muốn câu tiếp không?" Ghi câu trả lời và thái độ.

### Phần B – Từng loài (6 phút)

Người điều phối nhấn `1`, `2`, `3` để cố định loài. Mỗi loài cho câu ít nhất hai lần. Người chơi được thấy tên loài trong phần này.

Ghi lại với từng loài: số lần giật hụt, số lần đứt dây, số lần sổng cá, thời gian fight.

### Phần C – Thử mù (6 phút)

1. Nhấn `B` để bật thử mù, nhấn `0` để cá ra ngẫu nhiên. Người điều phối cũng có thể dùng `1`, `2`, `3` khi người chơi không nhìn bàn phím, để bảo đảm đủ cả ba loài.
2. Sau mỗi lần cá cắn, kể cả khi giật hụt hay để sổng, hỏi: "Vừa rồi là loài nào? Vì sao bạn biết?"
3. Ghi câu trả lời, rồi nhấn `R` để xem đáp án.
4. Làm ít nhất 6 lượt, mỗi loài ít nhất hai lần.

Ghi riêng hai thời điểm đoán nếu được: đoán ngay sau tín hiệu phao, và đoán sau khi fight.

## 5. Câu hỏi sau khi chơi

1. Bạn có muốn chơi tiếp không? Vì sao?
2. Lúc nào hồi hộp nhất?
3. Lúc nào chán nhất?
4. Bạn biết dây sắp đứt nhờ đâu?
5. Bạn biết cá đang kéo dây ra nhờ đâu?
6. Ba loài cá khác nhau ở điểm nào?
7. Có lần nào bạn mất cá mà không hiểu vì sao không?
8. Điều gì khó hiểu nhất?
9. Nếu được đổi một thứ, bạn đổi gì?

## 6. Bảng ghi số liệu

Cuối mỗi phiên, nhấn Tab rồi `C` để chép thống kê dạng JSON, dán vào ghi chú của người chơi đó.

| Người chơi | Đi câu thật | Chơi game câu cá | Thời gian tới con cá đầu tiên | Đứt dây | Sổng cá | Giật sớm | Giật muộn | Thử mù đúng / tổng | Muốn chơi tiếp |
|---|---|---|---|---|---|---|---|---|---|
| 1 | | | | | | | | | |
| 2 | | | | | | | | | |
| 3 | | | | | | | | | |
| 4 | | | | | | | | | |
| 5 | | | | | | | | | |

Thử mù theo từng loài:

| Người chơi | Rô phi đúng / tổng | Chép đúng / tổng | Trắm cỏ đúng / tổng | Dấu hiệu họ dựa vào |
|---|---|---|---|---|
| 1 | | | | |
| 2 | | | | |
| 3 | | | | |
| 4 | | | | |
| 5 | | | | |

## 7. Ngưỡng đánh giá đề xuất

Các ngưỡng dưới đây là đề xuất, cần được chốt trước buổi thử để không chỉnh theo kết quả.

| Tiêu chí | Đạt khi |
|---|---|
| Phân biệt ba loài | Ít nhất 2/3 số lượt thử mù đúng, và không loài nào dưới một nửa |
| Con cá đầu tiên | Ít nhất 4/5 người (hoặc tất cả, nếu chỉ có 3 người) câu được trong 3 phút |
| Muốn câu tiếp | Hơn một nửa trả lời có mà không cần gợi ý |

## 8. Sau buổi thử

Mang ghi chú và các đoạn JSON về, chạy `/playtest phân tích <đường dẫn ghi chú>` để lập báo cáo, rồi `/phase-gate` để quyết định tiếp tục, điều chỉnh hay dừng.
