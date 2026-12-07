---
paths:
  - "packages/game-data/**"
  - "docs/content/**"
---

# Quy tắc cho dữ liệu và nội dung game

- Dữ liệu cá, thiết bị, môi trường là file cấu hình dùng chung cho server và client. Có schema và được kiểm tra khi build.
- Mỗi giá trị cân bằng ghi rõ trạng thái: `assumed` (giả định) hoặc `playtested` (đã qua playtest, kèm ngày).
- Mỗi loài cá phải có: tín hiệu phao riêng, một khoảnh khắc đặc trưng, và profile fight khác các loài còn lại theo cách người chơi nhận ra được mà không cần nhìn tên.
- Mỗi chỉ số thiết bị phải gắn với một tác động người chơi cảm nhận được. Không nêu được tác động thì không thêm chỉ số.
- MVP giữ nguyên phạm vi: 1 hồ, 3 loài, 1 kỹ thuật câu, 5 chỉ số thiết bị. Nội dung ngoài phạm vi ghi vào `docs/content/backlog.md`, không đưa vào `game-data`.
- Nội dung mới đi qua `/content-design` rồi `/adversarial-review` trước khi vào PLAN.md hoặc `game-data`.
- Sức chứa người chơi của khu vực là trường `maxPlayers` của khu vực đó.
