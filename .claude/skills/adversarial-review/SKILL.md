---
name: adversarial-review
description: Review đối kháng cho một thay đổi code, thiết kế, đề xuất nội dung hoặc tài liệu của Ultimate Fishing Journey - công kích độc lập, bảo vệ có bằng chứng, rồi phán quyết. Dùng khi thay đổi chạm tới mô hình simulation, protocol, schema database, quyết định trong PLAN.md, nội dung game mới, khi qua cổng phase, hoặc khi người dùng yêu cầu phản biện.
argument-hint: "[đường dẫn, mô tả thay đổi, hoặc để trống cho thay đổi hiện tại]"
---

# Review đối kháng

Đối tượng: $ARGUMENTS

Nếu không có đối tượng, dùng các thay đổi chưa commit (`git status`, `git diff`); nếu chưa có git, dùng các file đã tạo hoặc sửa trong phiên này.

## Bước 1 – Xác định đối tượng và mức rủi ro

Liệt kê các file thuộc đối tượng và mục PLAN.md liên quan. Xếp mức rủi ro:

- **Cao**: mô hình simulation, protocol, schema database, auth, quyết định ở PLAN.md mục 16, cổng phase.
- **Thường**: mọi thứ còn lại.

## Bước 2 – Công kích

Gọi agent `adversarial-reviewer`. Trong lời giao việc:

- Đưa danh sách file, mục PLAN.md liên quan và mục đích của thay đổi trong một câu.
- Không đưa lý lẽ bảo vệ, không đưa kết luận của bạn, không nói phần nào bạn cho là ổn.
- Nêu các góc công kích cần dùng.

Với rủi ro cao, gọi hai reviewer song song trong cùng một lượt, mỗi người một nhóm góc nhìn:

- Reviewer A: bất biến kiến trúc, quyền hạn và gian lận, tính đúng, hiệu năng.
- Reviewer B: trải nghiệm người chơi, phạm vi, kiểm chứng.

Với rủi ro thường, một reviewer dùng tất cả các góc phù hợp.

## Bước 3 – Bảo vệ

Với từng phát hiện, tự kiểm tra bằng chứng: mở đúng file và dòng, chạy lại lệnh, thử tái hiện kịch bản. Rồi xếp loại:

- **Xác nhận**: bạn tái hiện được hoặc bằng chứng đúng.
- **Bác bỏ**: bạn có phản chứng cụ thể (code, test, output). "Tôi nghĩ là không sao" không phải phản chứng.
- **Cần người dùng quyết định**: đúng sai phụ thuộc vào lựa chọn sản phẩm hoặc đánh đổi mà bạn không có quyền chốt.

Không bác bỏ một phát hiện vì nó phiền hoặc tốn công sửa.

## Bước 4 – Xử lý

- Sửa mọi phát hiện BLOCKER và MAJOR đã xác nhận, rồi chạy lại build và test.
- MINOR: sửa nếu rẻ, nếu không thì ghi lại.
- Sau khi sửa BLOCKER, gọi reviewer xét lại riêng phần sửa. Tối đa hai vòng; còn BLOCKER sau hai vòng thì dừng và báo người dùng.
- Phát hiện cần người dùng quyết định: nếu là quyết định về sản phẩm hoặc kiến trúc, thêm vào PLAN.md mục 16.1.
- Nếu phần sửa làm lệch PLAN.md, chạy `/decision`.

## Bước 5 – Báo cáo

Mở đầu bằng kết luận: đối tượng được chấp nhận, được chấp nhận sau khi sửa, hay bị chặn.

Sau đó một bảng:

| Phát hiện | Mức | Phán quyết | Hành động |
|---|---|---|---|

Rồi nêu:
- Những gì reviewer đã thử công kích mà không phá được.
- Những gì chưa được kiểm tra và vì sao.
- Các câu hỏi cần người dùng trả lời.

Báo cả những phát hiện bị bác bỏ kèm phản chứng, để người dùng tự đánh giá được.
