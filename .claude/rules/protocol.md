---
paths:
  - "packages/game-protocol/**"
---

# Quy tắc cho protocol

File `.proto` là hợp đồng giữa Go và TypeScript. Đây là lý do dùng Protocol Buffers.

- Chỉ sửa file `.proto`. Code sinh ra cho Go và TypeScript không sửa tay và phải được sinh lại trong cùng thay đổi.
- Không đổi số field, không tái sử dụng số field đã xóa; đánh dấu `reserved` khi bỏ field.
- Message từ client lên server chỉ chứa input và ý định. Không có field kết quả (trọng lượng cá, loài cá, thành công hay thất bại, phần thưởng).
- Mỗi message có một mục đích. Sự kiện quan trọng (`BiteEvent`, `CatchResult`) gửi theo sự kiện, không nhồi vào state định kỳ.
- Không gửi vị trí các segment dây câu.
- Fish state chỉ gửi cho cá thể gần mồi hoặc đang mắc câu.
- Delta compression và interest management chưa làm trong MVP.

Mọi thay đổi protocol phải qua `/adversarial-review` với góc nhìn chống gian lận.
