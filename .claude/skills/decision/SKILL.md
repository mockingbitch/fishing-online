---
name: decision
description: Ghi một quyết định về kiến trúc, công nghệ, phạm vi hoặc thiết kế game vào PLAN.md của Ultimate Fishing Journey và sửa mọi chỗ liên quan cho nhất quán. Dùng khi người dùng chốt một điều, khi giải quyết một mục ở phần quyết định còn mở, hoặc khi một thay đổi làm lệch PLAN.md.
argument-hint: "<quyết định cần ghi>"
---

# Ghi quyết định

Quyết định: $ARGUMENTS

## Bước 1 – Xác định quyết định
Phát biểu quyết định trong một câu, có giá trị cụ thể. Xác định ai đã chốt:

- Người dùng đã nói rõ: tiếp tục.
- Bạn tự suy ra hoặc một agent đề xuất: đây mới là đề xuất. Trình bày cho người dùng và chờ họ chốt trước khi sửa PLAN.md.

## Bước 2 – Tìm mọi chỗ bị ảnh hưởng
Tìm trong PLAN.md, `CLAUDE.md`, `.claude/rules/`, `.claude/agents/`, `.claude/skills/` và `docs/` mọi nơi nhắc tới giá trị cũ hoặc phụ thuộc vào nó. PLAN.md lặp lại cùng một thông tin ở nhiều mục (1.2, 3.2, 8.1, 11.1, 15, 16, 17), nên luôn tìm bằng từ khóa thay vì nhớ.

Kiểm tra quyết định có mâu thuẫn với quyết định khác ở mục 16 hoặc với bất biến trong `CLAUDE.md` không. Nếu có, nêu mâu thuẫn và hỏi người dùng muốn giữ bên nào.

## Bước 3 – Phản biện ngắn
Với quyết định đổi công nghệ cốt lõi, bất biến kiến trúc hoặc phạm vi MVP, viết ba dòng trước khi sửa:

- **Công kích**: lý do mạnh nhất chống lại quyết định.
- **Bảo vệ**: vì sao vẫn chọn.
- **Cái giá**: việc phải làm lại, phase bị ảnh hưởng.

Nếu cái giá lớn hơn người dùng có thể đã hình dung, nói ra trước khi sửa.

## Bước 4 – Sửa
- Cập nhật bảng ở PLAN.md mục 16.
- Nếu quyết định giải quyết một dòng ở mục 16.1, xóa dòng đó khỏi 16.1.
- Sửa mọi chỗ đã tìm thấy ở bước 2.
- Nếu quyết định đổi bất biến hoặc quy tắc, sửa `CLAUDE.md` và file rule tương ứng.
- Nếu quyết định sinh ra câu hỏi mới chưa trả lời được, thêm vào mục 16.1 kèm phase cần chốt.
- Tăng số phiên bản ở đầu PLAN.md.

## Bước 5 – Kiểm tra và báo cáo
Tìm lại giá trị cũ để chắc không còn sót. Báo cáo:

- Quyết định đã ghi.
- Danh sách mục và file đã sửa.
- Code nào đang có sẽ phải đổi theo, nếu có.
- Câu hỏi mới phát sinh.
