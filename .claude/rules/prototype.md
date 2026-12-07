---
paths:
  - "prototypes/**"
---

# Quy tắc cho Phase −1 (prototype bỏ đi)

Mục tiêu duy nhất: trả lời câu hỏi "giằng co với cá bằng chuột và bàn phím trên trình duyệt có vui không" (PLAN.md Phase −1).

- Không server, không database, không đăng nhập, không nhân vật, không asset hoàn chỉnh.
- Được phép chạy mô hình fight bằng TypeScript trên client. Đây là ngoại lệ duy nhất của bất biến "simulation chỉ viết bằng Go".
- Giữ mô hình fight scalar trong một module thuần, không phụ thuộc Babylon hay DOM, nhận `dt` cố định. Module này sẽ được chuyển sang Go ở Phase 2, nên phải đọc được và có test.
- Mọi tham số cân bằng nằm trong một file cấu hình, chỉnh được mà không sửa logic.
- Phải có âm thanh drag và thanh lực căng; thiếu hai thứ này thì kết quả playtest không có giá trị.
- Ba loài cá phải khác nhau ở tín hiệu phao và khoảnh khắc đặc trưng (PLAN.md mục 3.2), không chỉ khác con số.
- Không tối ưu, không trau chuốt đồ họa, không dựng kiến trúc để tái sử dụng. Code ở đây được phép bỏ đi.
- Không import code từ `prototypes/` vào `apps/` hay `services/`.
