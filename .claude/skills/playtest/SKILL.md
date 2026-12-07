---
name: playtest
description: Chuẩn bị kịch bản playtest và phân tích kết quả playtest cho Ultimate Fishing Journey theo các tiêu chí trải nghiệm. Dùng khi cần kiểm chứng cảm giác câu cá với người thật, khi người dùng mang kết quả playtest về, hoặc khi cổng phase yêu cầu bằng chứng playtest.
argument-hint: "[chuẩn bị | phân tích <ghi chú hoặc đường dẫn kết quả>]"
---

# Playtest

Yêu cầu: $ARGUMENTS

Bạn không chơi thay người thật và không tự đánh giá cảm giác. Việc của bạn là chuẩn bị buổi thử cho tốt và phân tích dữ liệu người dùng mang về. Không bao giờ điền kết quả mà không có dữ liệu.

## Chế độ chuẩn bị

Tạo `docs/playtests/<YYYY-MM-DD>-<tên-ngắn>-script.md` gồm:

1. **Câu hỏi cần trả lời** của buổi thử, lấy từ phase hiện tại. Với Phase −1: giằng co với cá bằng chuột và bàn phím có vui không.
2. **Bản build**: cách chạy, phiên bản, cấu hình cân bằng đang dùng.
3. **Người chơi**: ít nhất 3 người ngoài đội phát triển; ghi họ có đi câu thật hay chơi game câu cá chưa.
4. **Kịch bản**:
   - Không hướng dẫn trước. Ghi lại người chơi tự hiểu được gì.
   - Bấm giờ tới con cá đầu tiên.
   - Cho câu mỗi loài ít nhất hai lần.
   - Thử mù: che tên loài, hỏi người chơi vừa câu loài nào và vì sao họ biết.
   - Quan sát lúc nào người chơi chán, bối rối, hoặc phản ứng mạnh.
5. **Câu hỏi sau khi chơi**:
   - Bạn có muốn câu tiếp không? Vì sao?
   - Lúc nào hồi hộp nhất? Lúc nào chán nhất?
   - Bạn biết cá sắp đứt dây nhờ đâu?
   - Ba loài cá khác nhau ở điểm nào?
   - Điều gì khó hiểu?
6. **Bảng ghi số liệu** cho từng người: thời gian tới con cá đầu tiên, số lần đứt dây, số lần giật hụt, kết quả thử mù, có muốn chơi tiếp không.

## Chế độ phân tích

Đầu vào là ghi chú hoặc file kết quả người dùng cung cấp. Nếu thiếu dữ liệu cho một tiêu chí, ghi "chưa có dữ liệu" và nêu cần hỏi thêm gì.

Đối chiếu với tiêu chí trải nghiệm ở PLAN.md mục 3.3:

| Tiêu chí | Kết quả | Bằng chứng |
|---|---|---|
| Phân biệt được ba loài qua tín hiệu phao và cảm giác kéo | | |
| Con cá đầu tiên trong vòng 3 phút | | |
| Đa số muốn câu tiếp sau con cá đầu tiên | | |

Sau đó:

- **Kết luận**: giả định cốt lõi được xác nhận, cần điều chỉnh, hay bị bác bỏ.
- **Vấn đề quan sát được**, xếp theo số người gặp phải. Tách điều người chơi làm khỏi điều người chơi nói.
- **Đề xuất thay đổi**, mỗi đề xuất gắn với một quan sát cụ thể. Thay đổi cân bằng thì nêu tham số nào trong cấu hình.
- **Giới hạn của buổi thử**: số người, thành phần, điều gì chưa được kiểm tra.

Lưu vào `docs/playtests/<YYYY-MM-DD>-<tên-ngắn>-report.md`.

Nếu kết quả đủ để chuyển một giá trị cân bằng từ `assumed` sang `playtested`, nêu giá trị nào. Nếu kết quả đòi đổi thiết kế trong PLAN.md, đề nghị chạy `/decision`.
