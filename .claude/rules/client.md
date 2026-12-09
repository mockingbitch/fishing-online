---
paths:
  - "apps/web-game/**"
---

# Quy tắc cho client (apps/web-game)

## Quyền hạn
- Client chỉ gửi input và ý định (`CastRequest`, `ReelInput`, `RodInput`, `PlayerMove`). Không gửi kết quả.
- Trạng thái câu cá, cá, lực căng lấy từ server rồi nội suy. Không có bản simulation thứ hai trên client.
- Chỉ dự đoán trước di chuyển nhân vật của chính người chơi, và phải hòa giải với trạng thái server.

## Dây câu và cần câu
- XPBD chỉ tính hình dạng dây để vẽ. Lực căng là đầu vào từ server, không phải đầu ra của XPBD.
- Độ cong cần là hàm của lực căng nhận từ server và thông số cần trong `game-data`; khi câu đáy và chưa có lực căng, ngọn cần cong theo `tip_dy` server gửi (PLAN.md mục 16, 2026-12-09).
- Dây không được xuyên địa hình và phải võng khi chùng.

## Vòng lặp và rendering
- Fixed timestep cho phần cập nhật; rendering nội suy giữa hai bước.
- Babylon.js quản lý scene và vòng render. React chỉ quản lý menu, inventory, HUD tĩnh.
- Thanh lực căng và mọi phần tử đổi mỗi frame cập nhật qua DOM ref hoặc Babylon GUI, không qua React state.
- Mọi shader và hiệu ứng phải chạy đúng trên WebGL2. Không dùng tính năng chỉ có ở WebGPU.
- Không thêm physics engine đa dụng. Di chuyển trên bờ dùng truy vấn heightmap và collider đơn giản.

## Phản hồi cho người chơi
- Mỗi thay đổi trạng thái fight phải có ít nhất một phản hồi nghe được hoặc nhìn thấy được: âm thanh drag, độ cong cần, thanh lực căng, rung camera.
- Camera zoom phao bật khi chờ cá; camera fight bật khi cá mắc câu.

## Tổ chức code
- Tách rendering, network, UI, cấu hình thành các thư mục riêng theo PLAN.md mục 13.
- Kiểu message lấy từ code sinh ra trong `packages/game-protocol`, không khai báo lại bằng tay.
- Giải phóng tài nguyên Babylon (mesh, material, texture, observer) khi rời scene.
