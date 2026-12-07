---
name: content-design
description: Phát triển một nội dung game mới cho Ultimate Fishing Journey từ ý tưởng thành đề xuất hoàn chỉnh đã qua phản biện - loài cá, thiết bị, mồi, khu vực câu, chế độ chơi, hệ thống tiến trình hoặc thay đổi cân bằng. Dùng khi người dùng muốn thêm, mở rộng hoặc cân bằng nội dung game.
argument-hint: "<ý tưởng hoặc loại nội dung>"
---

# Phát triển nội dung

Ý tưởng: $ARGUMENTS

## Bước 1 – Làm rõ
Xác định loại nội dung và nó phục vụ điều gì: lấp một khoảng trống trong trải nghiệm, tạo động lực chơi lâu, hay mở rộng thế giới. Nếu ý tưởng quá mơ hồ để thiết kế, hỏi người dùng một câu rồi tiếp tục.

Đọc `docs/content/backlog.md` nếu có, để xem ý tưởng đã từng được ghi hay bị loại chưa.

## Bước 2 – Thiết kế
Gọi agent `game-designer` với ý tưởng và loại nội dung. Yêu cầu trả về theo đúng định dạng đề xuất của agent đó.

Với ý tưởng rộng (ví dụ "thêm chế độ thi đấu"), yêu cầu tối đa ba phương án khác nhau về trải nghiệm kèm phương án được chọn.

## Bước 3 – Phản biện
Chạy `/adversarial-review` trên đề xuất, với các góc: trải nghiệm người chơi, phạm vi, quyền hạn và gian lận, bất biến kiến trúc.

Các câu hỏi đề xuất phải trả lời được:
- Người chơi có nhận ra khác biệt mà không cần đọc tên và con số không?
- Nó có làm một nội dung đang có thành vô dụng không?
- Nó cần hệ thống mới nào, và hệ thống đó thuộc phase nào?
- Server quyết định phần nào? Client có gửi gì ảnh hưởng tới kết quả không?
- Bot hoặc người chơi sẽ lạm dụng nó thế nào?
- Có phiên bản nhỏ hơn đạt 80% giá trị không?

Sửa đề xuất theo các phát hiện đã xác nhận.

## Bước 4 – Xếp chỗ
- **Thuộc phạm vi phase hiện tại**: lưu đề xuất vào `docs/content/<loại>/<tên-kebab-case>.md`. Chỉ đưa vào `packages/game-data` và code khi người dùng đồng ý.
- **Sau MVP hoặc ngoài phase hiện tại**: lưu đề xuất như trên và thêm một dòng vào `docs/content/backlog.md` gồm tên, loại, phase dự kiến, phụ thuộc, trạng thái. Không implement.
- **Bị loại sau phản biện**: vẫn ghi vào backlog với trạng thái "loại" và lý do, để không bàn lại từ đầu.

Nếu nội dung đòi mở rộng phạm vi MVP (thêm loài, kỹ thuật câu, khu vực, chỉ số thiết bị), không tự làm: nêu cái giá và đề nghị người dùng quyết định qua `/decision`.

## Bước 5 – Báo cáo
- Tóm tắt nội dung trong ba câu: người chơi trải nghiệm gì, khác biệt ở đâu, chi phí thế nào.
- Phán quyết sau phản biện và những gì đã sửa.
- Nơi lưu đề xuất.
- Điều cần người dùng quyết định.
- Tiêu chí playtest để biết nội dung có thành công không.
