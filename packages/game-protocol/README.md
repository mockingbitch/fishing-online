# @ufj/game-protocol

Hợp đồng Protocol Buffers giữa web client và server Go. Lý do dùng Protobuf là có một nguồn kiểu dữ liệu chung cho hai ngôn ngữ.

| Đường dẫn | Nội dung |
|---|---|
| `proto/ufj/v1/game.proto` | Nguồn duy nhất. Chỉ sửa file này. |
| `gen/ts/ufj/v1/game_pb.ts` | Code TypeScript sinh ra; client import qua `@ufj/game-protocol` |
| `services/server/internal/protocol/ufj/v1/game.pb.go` | Code Go sinh ra, nằm trong module của server |

```bash
npm run generate -w @ufj/game-protocol   # cài plugin Go vào .bin/ rồi sinh code cho cả hai phía
npm run lint -w @ufj/game-protocol       # buf lint
npm test -w @ufj/game-protocol           # fail nếu code sinh ra lệch với proto/
```

Quy tắc (xem `.claude/rules/protocol.md`):

- Không sửa tay code sinh ra; sinh lại trong cùng thay đổi với file `.proto`.
- Không đổi và không tái sử dụng số field; bỏ field thì đánh dấu `reserved`.
- Message từ client chỉ chứa input và ý định, không chứa kết quả gameplay.
- Thay đổi mà client cũ không xử lý được thì thêm giá trị mới vào `ProtocolVersion`; phiên bản hiện hành là giá trị lớn nhất của enum.

Vận chuyển: một kết nối WebSocket tại `/ws`, frame nhị phân, mỗi frame đúng một `ClientMessage` hoặc `ServerMessage`.

Phase 1 chỉ có: vào phòng, input di chuyển, snapshot vị trí, người chơi vào và rời, ping.
