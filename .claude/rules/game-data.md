---
paths:
  - "packages/game-data/**"
  - "docs/content/**"
---

# Quy tắc cho dữ liệu và nội dung game

- Dữ liệu cá, thiết bị, môi trường là file cấu hình dùng chung cho server và client. Có schema và được kiểm tra khi build.
- Mỗi giá trị cân bằng ghi rõ trạng thái: `assumed` (giả định) hoặc `playtested` (đã qua playtest, kèm ngày).
- Mỗi loài cá phải có: tín hiệu riêng cho mỗi kỹ thuật câu mà khu vực của nó có (phao; đầu cần và chuông khi câu đáy), một khoảnh khắc đặc trưng, và profile fight khác các loài còn lại theo cách người chơi nhận ra được mà không cần nhìn tên.
- Mỗi chỉ số thiết bị phải gắn với một tác động người chơi cảm nhận được. Không nêu được tác động thì không thêm chỉ số.
- MVP giữ nguyên phạm vi: 1 hồ, 3 loài, 1 kỹ thuật câu, 5 chỉ số thiết bị. Phase 6 thêm câu đáy (PLAN.md mục 16, 2026-12-09); một khu vực có thể có nhiều kỹ thuật trong `methods`. Phase 6 thêm cá lóc (PLAN.md mục 16, 2026-12-09); nó chỉ vào khu vực thật sau buổi playtest ba loài, trước đó chỉ qua fixture. Phase 6 thêm khu vực sông (PLAN.md mục 16, 2026-12-11); sông chỉ vào `zones.json` thật sau Bước 1 của đề xuất sông. Phase 6 thêm mồi theo loài dạng thăm dò (PLAN.md mục 16, 2026-12-12): mồi khác mồi mặc định chỉ có trong fixture `bait-probe` cho tới khi buổi playtest đạt P-B1. Nội dung ngoài phạm vi ghi vào `docs/content/backlog.md`, không đưa vào `game-data`.
- Nội dung mới đi qua `/content-design` rồi `/adversarial-review` trước khi vào PLAN.md hoặc `game-data`.
- Sức chứa người chơi của khu vực là trường `maxPlayers` của khu vực đó.
- Client và server phải chạy cùng dữ liệu: server từ chối `JoinSession` có `game_data_sha256` khác hash của 5 file nó nạp (`datahash.mjs`, `docs/design/phase-7-game-data-version.md`). Hash tính trên byte thô, nên sửa cả một dòng `note` cũng đổi hash; client và server phải build từ cùng commit.
- Đổi dữ liệu (kể cả số cân bằng câu đáy, khu vực) **không** tăng phiên bản protocol: hash dữ liệu đã chặn client build với dữ liệu khác. Đổi **code luật dùng chung** mà client cũng chạy (`movement.mjs`, `geometry.mjs`, `bell.mjs` và mọi file `.mjs` cục bộ chúng import) thì phải tăng: `rules.lock.json` khóa sha256 của các file đó, `npm test -w @ufj/game-data` fail khi một file đổi. Khi đó thêm giá trị mới vào `ProtocolVersion` trong `game.proto` (đổi hằng "current" ở cả hai phía), rồi chạy `node packages/game-data/check.mjs --update-rules-lock`; lệnh này từ chối ghi khi code luật đổi mà phiên bản protocol chưa tăng.
- Thư mục dữ liệu do `make-fixture.mjs` hoặc `gamedatatest` sinh có file đánh dấu `fixture.json`; server từ chối khởi động trên nó trừ khi `GAME_DATA_ALLOW_FIXTURE=1`. Không xóa file đánh dấu để lách.
