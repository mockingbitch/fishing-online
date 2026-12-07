---
name: phase-gate
description: Cổng chuyển phase của Ultimate Fishing Journey. Kiểm tra từng deliverable của phase hiện tại bằng bằng chứng thật, đối chiếu Definition of Done, rà các quyết định còn mở, chạy review đối kháng, rồi đề xuất sang phase sau hay chưa. Dùng khi người dùng hỏi phase đã xong chưa hoặc muốn sang phase tiếp theo.
---

# Cổng chuyển phase

## Bước 1 – Đọc trạng thái
- Phase hiện tại trong `CLAUDE.md`.
- Mục tiêu, công việc và deliverables của phase đó trong PLAN.md mục 15.
- Definition of Done ở mục 18.
- Các quyết định còn mở ở mục 16.1 có cột "Cần chốt trước" là phase hiện tại hoặc phase kế tiếp.

## Bước 2 – Kiểm chứng deliverables
Gọi agent `qa-engineer` kiểm chứng từng deliverable. Mỗi deliverable nhận một trong ba trạng thái: ĐẠT, KHÔNG ĐẠT, CHƯA KIỂM CHỨNG ĐƯỢC, kèm lệnh đã chạy và output.

Deliverable về gameplay phải được chạy thật trên trình duyệt. Đọc code không được tính là bằng chứng.

`make check` không chạm tới vòng đời engine của client vì phần đó cần GPU. Từ Phase 0 trở đi, cổng phase phải chạy thêm `make smoke` với dev server đang bật.

## Bước 3 – Kiểm tra phạm vi
- Có thứ nào thuộc phase sau đã bị làm trước không. Nếu có, nêu ra.
- Có placeholder nào đang đóng vai tính năng hoàn chỉnh không.
- `CLAUDE.md` đã có lệnh build và test đúng chưa.
- PLAN.md có còn khớp với code không.

## Bước 4 – Review đối kháng
Chạy `/adversarial-review` trên toàn bộ kết quả của phase, mức rủi ro cao.

## Bước 5 – Điều kiện riêng của từng phase

**Phase −1:** cổng này là quyết định tiếp tục, điều chỉnh hay dừng dự án.
- Cần kết quả playtest của người thật ngoài đội phát triển, ghi trong `docs/playtests/`. Nếu chưa có, cổng không qua; chạy `/playtest` để chuẩn bị.
- Đối chiếu với ba tiêu chí trải nghiệm ở PLAN.md mục 3.3.
- Không tự suy ra kết quả playtest từ việc bạn đã chạy prototype.

**Phase 2 và Phase 3:** cần playtest nội bộ cho cảm giác fight và sự khác biệt giữa ba loài.

**Phase 4:** cần chạy thật hai phiên trình duyệt trong cùng một hồ và đối chiếu toàn bộ tiêu chí ở mục 3.3.

## Bước 6 – Phán quyết
Báo cáo theo thứ tự:

1. **Kết luận**: QUA, CHƯA QUA, hoặc với Phase −1: TIẾP TỤC, ĐIỀU CHỈNH, DỪNG.
2. Bảng deliverables với trạng thái và bằng chứng.
3. Các phát hiện từ review đối kháng còn mở.
4. Các quyết định ở mục 16.1 phải chốt trước khi sang phase sau.
5. Việc còn thiếu, nếu chưa qua.

Không tính là qua nếu còn deliverable KHÔNG ĐẠT, còn BLOCKER, hoặc còn deliverable CHƯA KIỂM CHỨNG ĐƯỢC mà người dùng chưa đồng ý bỏ qua.

## Bước 7 – Chuyển phase
Chỉ khi kết luận là qua và người dùng xác nhận rõ ràng:
- Sửa dòng "Phase hiện tại" trong `CLAUDE.md`.
- Nêu công việc đầu tiên của phase mới và agent phù hợp.

Không tự chuyển phase.
