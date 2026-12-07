---
paths:
  - "services/server/internal/fishing/**"
  - "services/server/internal/fish/**"
---

# Quy tắc cho simulation (Go)

Đây là phần lõi của sản phẩm và là nguồn duy nhất quyết định kết quả câu cá.

## Mô hình
- Mô hình scalar: lực căng, chiều dài dây đã nhả, độ giãn, drag, stamina cá, lực cá. Không mô phỏng từng segment dây trên server.
- State machine theo PLAN.md mục 4.1, gồm cả các nhánh thất bại (`MISSED_HOOK`, `LINE_BREAK`, `HOOK_LOST`, `FISH_ESCAPED`, `CATCH_FAILED`).
- Cá không cắn ngay khi mồi chạm nước. Bite đi qua các bước ở mục 4.6.
- Fish AI dùng mật độ theo vùng; chỉ sinh cá thể khi có mồi ở gần (mục 5.2).

## Tính chất bắt buộc
- Hàm bước simulation là hàm thuần: nhận trạng thái, input, `dt` cố định, trả trạng thái mới. Không I/O, không đọc đồng hồ, không goroutine bên trong.
- Nguồn ngẫu nhiên được truyền vào và có seed, để test tái lập được.
- Không có con số cân bằng nào nằm trong code. Tất cả đọc từ `packages/game-data`.
- Mọi input từ client được kẹp vào khoảng hợp lệ trước khi dùng.
- Không có NaN hay Inf thoát ra khỏi một bước; chia và căn bậc hai phải được bảo vệ.

## Test
Mỗi thay đổi mô hình phải có test table-driven cho các tình huống:
- Dây chùng: lực căng bằng 0, cá không bị ép.
- Dây căng dưới ngưỡng drag: không nhả dây.
- Cá kéo vượt drag: nhả dây, lực căng giữ ở mức drag.
- Vượt ngưỡng đứt: chuyển sang `LINE_BREAK`.
- Cá kiệt sức: stamina về 0 thì chuyển sang `EXHAUSTED`.
- Hết dây trong spool.
- Ba loài cho ra chuỗi lực khác nhau rõ rệt với cùng seed và cùng input.
- Cùng seed, cùng input cho ra cùng kết quả.

Thay đổi ở thư mục này luôn phải qua `/adversarial-review`.
