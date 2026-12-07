---
paths:
  - "services/server/**"
---

# Quy tắc cho server (Go)

## Kiến trúc
- Một process, một binary. Auth, session, fishing, fish, world, store là package trong `internal/`, không phải service riêng.
- Presence và session nằm trong bộ nhớ. Không dùng Redis trước khi chạy nhiều instance.
- Mỗi phòng có một vòng tick riêng ở 30 Hz. Chỉ goroutine của phòng được sửa trạng thái phòng; kết nối gửi input vào qua channel.
- Sức chứa phòng đọc từ `maxPlayers` của khu vực. Từ chối `JoinSession` khi phòng đầy.

## Tin cậy và kiểm tra
- Mọi message từ client là không đáng tin. Kiểm tra trạng thái người chơi, thiết bị, tầm ném, vị trí câu trước khi xử lý (PLAN.md mục 12.1).
- Giới hạn tần suất message theo kết nối.
- Thời điểm bite và cửa sổ giật cần tính theo đồng hồ server, có bù độ trễ của kết nối.
- Chỉ server tạo `CatchResult` và chỉ server ghi `catch_records`.

## Lỗi và vòng đời
- Không nuốt lỗi. Trả lỗi lên hoặc log kèm ngữ cảnh.
- Mọi goroutine phải có đường thoát qua `context`. Đóng kết nối thì dọn người chơi khỏi phòng.
- Xác định rõ hành vi khi mất kết nối giữa lúc đang fight; không để trạng thái treo.
- Ghi database nằm ngoài vòng tick, không chặn tick.
- Thứ tự tắt: dừng phòng, chờ phòng xong, xả hàng đợi ghi cá, rồi mới đóng database.

## Database
- MVP chỉ có ba bảng gameplay: `users`, `game_sessions`, `catch_records`. Thêm bảng phải qua `/decision`. Bảng `schema_migrations` là sổ sách của trình chạy migration và không tính.
- Thay đổi schema đi qua migration có đánh số, không sửa tay.
- Truy vấn dùng tham số, không nối chuỗi.
- Đăng nhập không có bảng phiên: phiên là cookie ký HMAC, thu hồi bằng `users.session_epoch`.

## Test
- Test của Go chạy với `-race`.
- Logic phòng và validation có test không cần mạng thật.
