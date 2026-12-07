---
name: asset-gen
description: Chạy quy trình asset 3D tự động của Ultimate Fishing Journey cho một hoặc nhiều asset - sinh model bằng AI, dọn, tối ưu, kiểm tra ngân sách, render ảnh xem trước, soát lỗi qua ảnh và dựng trang duyệt. Dùng khi người dùng muốn tạo, sinh lại, render, kiểm tra hoặc duyệt asset 3D.
argument-hint: "<id asset | all | check | approve <id> | reject <id> <lý do>>"
---

# Quy trình asset

Yêu cầu: $ARGUMENTS

## Bước 0 – Điều kiện
- Đọc phase hiện tại trong `CLAUDE.md`. Quy trình asset thuộc Phase 1. Nếu dự án còn ở phase trước đó, nói rõ điều này và chỉ tiếp tục khi người dùng đồng ý làm trước.
- Đọc `.claude/rules/assets.md` và `assets/manifest.yaml`. Nếu chưa có manifest hoặc script trong `tools/assets/`, việc đầu tiên là dựng chúng; giao cho agent `asset-engineer`.
- Kiểm tra công cụ: Blender, Node, công cụ tối ưu glTF, trình nén KTX2, và biến môi trường chứa API key của dịch vụ sinh model. Thiếu thứ nào thì báo cụ thể cách cài hoặc cấu hình, và chỉ chạy những bước không phụ thuộc vào nó.
- Dịch vụ sinh model chưa được chọn thì hỏi người dùng. Không tự chọn dịch vụ trả phí.

## Bước 1 – Chọn việc theo tham số

- **`<id>`**: chạy trọn quy trình cho một asset.
- **`all`**: chạy cho mọi asset đang ở `draft` hoặc `rejected`. Trước khi chạy, báo số asset và số lần gọi dịch vụ trả phí ước tính, rồi chờ người dùng đồng ý.
- **`check`**: không sinh gì; chỉ chạy lại kiểm tra máy và render cho asset hiện có, dùng sau khi đổi ngân sách hoặc ánh sáng.
- **`approve <id>`** / **`reject <id> <lý do>`**: ghi quyết định của người dùng vào manifest. Chỉ làm khi người dùng nói rõ; không suy ra từ ngữ cảnh.

## Bước 2 – Sinh và xử lý
Gọi agent `asset-engineer` với danh sách `id`. Nhiều asset độc lập thì chia cho nhiều agent chạy song song, mỗi agent một nhóm, tối đa bốn agent.

Mỗi asset đi qua: ảnh mẫu → sinh model → dọn → tối ưu → kiểm tra máy → render ảnh xem trước → soát qua ảnh. Sinh lại tối đa ba lần.

## Bước 3 – Soát chéo
Với asset loại `fish` và mọi asset mà agent đánh dấu nghi ngờ, tự mở ảnh xem trước và xét lại theo danh sách lỗi trong định nghĩa của `asset-engineer`. Với cá, đối chiếu đặc điểm loài ở PLAN.md mục 3.2.

Kiểm tra tính nhất quán: mở ảnh của vài asset đã `approved` cùng loại và so phong cách, tỉ lệ, độ chi tiết.

## Bước 4 – Trang duyệt
Dựng hoặc cập nhật `assets/_review/index.html`: mỗi asset một ô gồm ảnh bốn góc, ảnh tỉ lệ, số tam giác, dung lượng, trạng thái, các lỗi đã soát thấy. Asset mới và asset có lỗi xếp lên đầu.

## Bước 5 – Báo cáo
- Kết luận trước: bao nhiêu asset sẵn sàng để duyệt, bao nhiêu hỏng.
- Bảng: asset, trạng thái, số lần sinh, tam giác, dung lượng, lỗi soát thấy.
- Tổng dung lượng so với ngân sách tải.
- Số lần gọi dịch vụ trả phí đã dùng.
- Bước nào không chạy được và vì sao.
- Đường dẫn trang duyệt, và lệnh để duyệt hoặc loại từng asset.

## Nguyên tắc
- Không chuyển asset sang `approved` khi người dùng chưa nói rõ.
- Không báo một bước đã chạy nếu công cụ của bước đó không có trên máy.
- Không ghi API key vào file, log hay báo cáo.
- Asset có điều khoản sử dụng không rõ ràng thì nêu ra trong báo cáo, không để lẫn vào danh sách sẵn sàng.
- Tỉ lệ asset đạt ngay lần sinh đầu là số liệu quan trọng để đánh giá quy trình: luôn ghi lại.
