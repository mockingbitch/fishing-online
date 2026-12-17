# Server (Go)

Backend duy nhất của Ultimate Fishing Journey: một process, một binary. Ở Phase 3 server có ba endpoint kiểm tra, quản lý schema database, và endpoint realtime `/ws`: mỗi khu vực một session chạy vòng tick 30 Hz, quyết định vị trí của mọi người chơi, cá trong hồ (Fish AI: cá ở đâu, con nào tới mồi, khi nào cắn, dấu hiệu trên mặt nước) và toàn bộ việc câu cá (ném, giật, fight, kết quả).

Chưa có: đăng nhập, lưu session, vị trí hay cá bắt được vào database (bảng `game_sessions` và `catch_records` chưa được ghi; việc đó thuộc Phase 4), kết nối lại (reconnect), ghép phòng.

## Chạy

Yêu cầu: Go 1.27 trở lên, Docker với Compose v2. Các lệnh dưới đây chạy từ thư mục gốc của repo.

```bash
make db-up                       # PostgreSQL 18, cổng host 5433
make server                      # lắng nghe ở 127.0.0.1:8080 (đổi bằng SERVER_ADDR=...)
```

`make server` đặt sẵn mọi biến cần cho máy dev trên dòng lệnh của nó: `DATABASE_URL`, khóa dev công khai kèm `AUTH_ALLOW_DEV_KEY=1`, `AUTH_COOKIE_SECURE=0`, các giới hạn chống lạm dụng nâng khoảng 1000 lần. Chạy thẳng `go run ./cmd/server` (từ `services/server`) thì phải tự đặt ít nhất `DATABASE_URL` và `AUTH_TOKEN_KEY` (khóa riêng, `openssl rand -base64 48`), và `WS_ALLOWED_ORIGINS` nếu không đặt `AUTH_COOKIE_SECURE=0`.

Server đọc dữ liệu game từ `GAME_DATA_DIR`. Giá trị mặc định `../../packages/game-data/data` chỉ đúng khi chạy từ `services/server` (như lệnh trên và `make server`); chạy từ thư mục khác thì phải đặt biến này.

Server không tự đọc file `.env`. Nếu dùng `.env` ở thư mục gốc (chép từ `.env.example`), nạp vào shell trước: `set -a; . ./.env; set +a`.

Khi khởi động, server nạp và kiểm tra dữ liệu game, chạy migration rồi mới mở cổng. Thiếu file dữ liệu, dữ liệu sai, `WS_ALLOWED_ORIGINS` sai định dạng hoặc thiếu khi cookie là Secure, `TRUSTED_PROXIES` sai, khóa dev công khai dùng sai chỗ, database không kết nối được hoặc migration lỗi thì process thoát với mã 1 kèm thông báo nêu rõ chỗ sai. Sau khi đã chạy, database mất kết nối không làm server dừng: `/readyz` trả 503 cho đến khi database trở lại.

Dừng bằng Ctrl+C hoặc SIGTERM: các session dừng tick, mọi kết nối WebSocket được đóng với mã 1001, rồi server chờ các request và kết nối đang đóng tối đa 10 giây.

Chạy cả server trong container: `docker compose --profile full up -d` (build từ gốc repo, image có sẵn dữ liệu game). Phải đặt `AUTH_TOKEN_KEY` và `WS_ALLOWED_ORIGINS`, không thì server không khởi động; sau nginx trên máy host thì đặt cả `TRUSTED_PROXIES` (mục "Sau reverse proxy"). Cấu hình deploy đầy đủ ở `docs/deployment/README.md`.

## Biến môi trường

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `DATABASE_URL` | không có, bắt buộc | URL PostgreSQL, scheme `postgres://` |
| `SERVER_ADDR` | `:8080` | Địa chỉ lắng nghe HTTP |
| `METRICS_ADDR` | rỗng (tắt) | Địa chỉ lắng nghe riêng của `GET /metrics` (định dạng text của Prometheus 0.0.4), dạng `host:port` hoặc `:port`. Rỗng thì không có metrics. Không được trùng `SERVER_ADDR`: cổng game không bao giờ phục vụ `/metrics`. Chạy thẳng trên máy: `127.0.0.1:9464`; trong container: `:9464` và **không** publish cổng này. Xem mục "Monitoring" |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `LOG_FORMAT` | `text` | `text` hoặc `json` |
| `GAME_DATA_DIR` | `../../packages/game-data/data` | Thư mục chứa `zones.json`. Đường dẫn tương đối tính từ thư mục đang chạy server |
| `DATABASE_OPTIONAL` | tắt | **Chỉ dùng khi phát triển.** Đặt `1` hoặc `true` thì server vẫn khởi động khi không có server database nào trả lời (database trả lời mà sai thì vẫn thoát): ghi một dòng WARNING, phục vụ `/ws` và gameplay bình thường, `/readyz` trả 503 với `"db":"not_migrated"` cho đến khi khởi động lại (kể cả khi database trở lại sau đó, vì schema chưa hề được kiểm tra), không chạy migration và không lưu gì. Không đặt (hoặc `0`, `false`) thì hành vi như cũ: thoát mã 1. `DATABASE_URL` vẫn bắt buộc và phải đúng cú pháp |
| `GAME_DATA_EXPECTED_SHA256` | rỗng (không kiểm) | Hash `game-data` mà server phải nạp: đúng 64 ký tự hex chữ thường, là nội dung file `dist/game-data.sha256` của bản build client cùng phát hành. Sai dạng thì là lỗi cấu hình. Đặt mà hash của `GAME_DATA_DIR` khác thì server thoát mã 1 trước khi mở database, lỗi nêu cả hai hash (`hash <nạp được> differs from GAME_DATA_EXPECTED_SHA256=<mong đợi>`) và trỏ tới `docs/deployment/README.md` mục "Phát hành". Rỗng thì không kiểm (máy dev). Dòng log `game data loaded` có `sha256_pinned=true` khi biến được đặt |
| `GAME_DATA_ALLOW_FIXTURE` | tắt | **Chỉ dùng khi phát triển.** Đặt `1` hoặc `true` thì server khởi động được trên thư mục dữ liệu fixture (có `fixture.json`, do `packages/game-data/make-fixture.mjs` hoặc `gamedatatest` ghi). Không đặt (hoặc `0`, `false`) thì server thoát mã 1 trước khi mở database, với lỗi `fixture data (<tên>): refused`. Chỉ `make server-short-day` và `make server-fixture` đặt cờ này, trên dòng lệnh của chúng; không bao giờ đặt ở deployment |
| `WS_MAX_CONNS_PER_IP` | `16` | Số kết nối `/ws` tối đa từ một địa chỉ (1–1024; địa chỉ IPv4, hoặc tiền tố /48 của IPv6). Mặc định đủ cho hai hồ đầy tab trên máy dev, nơi mọi tab đi qua proxy Vite và đều đến từ `127.0.0.1` |
| `WS_MAX_CONNECTIONS` | `128` | Số kết nối `/ws` tối đa của cả server, kể cả chưa join (1–100000) |
| `WS_MAX_CONNS_PER_ACCOUNT` | `2` | Số kết nối `/ws` tối đa của một tài khoản, kể cả chưa join (1–64). Hai là một tab cộng lần kết nối lại khi socket cũ chưa bị server phát hiện là đã chết, hoặc tab thứ hai giành chỗ |
| `WS_HANDSHAKE_IP_RATE_PER_SECOND`, `WS_HANDSHAKE_IP_BURST` | `2`, `30` | Bucket số lần bắt tay `/ws` theo địa chỉ. **Giả định, chưa đo** |
| `WS_HANDSHAKE_ACCOUNT_RATE_PER_SECOND`, `WS_HANDSHAKE_ACCOUNT_BURST` | `0.5`, `10` | Bucket số lần bắt tay `/ws` theo tài khoản. **Giả định, chưa đo**: client thử lại sau 0,5; 1; 2; 4 rồi mỗi 8 giây, nên hai tab của một người không chạm tới |
| `WS_ALLOWED_ORIGINS` | `http://localhost:5173,http://127.0.0.1:5173` **chỉ khi** `AUTH_COOKIE_SECURE=0`; bắt buộc khi cookie là Secure | Danh sách origin của trình duyệt được mở `/ws` và gửi POST tới API tài khoản, cách nhau bằng dấu phẩy, dạng `http(s)://host[:port]`. Không hỗ trợ ký tự đại diện. Cookie Secure (mặc định, tức là triển khai thật) mà không đặt biến này thì server không khởi động |
| `TRUSTED_PROXIES` | rỗng (không tin ai) | Các reverse proxy được tin, dạng CIDR cách nhau bằng dấu phẩy (`10.0.0.0/8,2001:db8::/32`; một địa chỉ đơn được hiểu là /32 hoặc /128). Xem "Sau reverse proxy" bên dưới. `0.0.0.0/0` và `::/0` bị từ chối |
| `AUTH_TOKEN_KEY` | không có, bắt buộc | Khóa ký cookie phiên, tối thiểu 32 byte (`openssl rand -base64 48`). Khóa dev công khai của `Makefile` chỉ được nhận khi `AUTH_COOKIE_SECURE=0` **và** `AUTH_ALLOW_DEV_KEY=1`; địa chỉ loopback không phải ngoại lệ, vì production sau nginx cùng máy cũng nghe ở `127.0.0.1` |
| `AUTH_COOKIE_SECURE` | bật | Thuộc tính Secure của cookie phiên. Tắt (`0`) chỉ khi phát triển qua HTTP thường; bật là chế độ triển khai (origin bắt buộc, khóa dev bị từ chối) |
| `AUTH_ALLOW_DEV_KEY` | tắt | **Chỉ dùng khi phát triển.** Cho phép khóa dev công khai. Chỉ các target server của `Makefile` đặt cờ này, trên dòng lệnh của chúng; không bao giờ đặt ở deployment |
| `AUTH_LOGIN_PAIR_MAX`, `AUTH_LOGIN_IP_MAX`, `AUTH_LOGIN_ACCOUNT_SLOW_AFTER`, `AUTH_REGISTER_PER_HOUR`, `AUTH_REGISTER_ATTEMPTS_PER_HOUR` | `5`, `50`, `10`, `5`, `20` | Giới hạn đăng nhập và đăng ký (`docs/design/phase-4-multiplayer.md` mục 2.4) |
| `AUTH_IP_RATE_PER_SECOND`, `AUTH_IP_BURST` | `2`, `20` | Bucket theo khối địa chỉ trước `/api/v1/auth/register` và `/login` |
| `PLAYTEST_RECORD_DIR` | rỗng (tắt) | **Chỉ dùng cho buổi playtest.** Đường dẫn tuyệt đối; đặt thì mọi phòng ghi sự kiện câu cá vào `<dir>/server-<UTC yyyymmdd-hhmmss>-<pid>.jsonl` (thư mục 0700, file 0600) và server ghi một dòng WARN kèm đường dẫn. Đặt cùng `AUTH_COOKIE_SECURE` bật, hoặc đường dẫn tương đối, thì server không khởi động. Xem mục "Ghi số liệu playtest" |
| `AUTH_ACCOUNT_RATE_PER_SECOND`, `AUTH_ACCOUNT_BURST` | `1`, `30` | Bucket theo cookie phiên (tài khoản và epoch của cookie) trước `/auth/me`, `/me/catches`, `/me/journal` (dùng chung một bucket) và một bucket riêng như vậy trước `/auth/logout`; kiểm sau chữ ký cookie và trước database, hết thì 429 kèm `Retry-After`. Cookie đã đăng xuất không tiêu được token của phiên đang sống: server từ chối ngay (401, không chạm database) khi biết epoch đã bị thu hồi, và nếu không biết (sau khi khởi động lại) thì lần tra database đầu tiên của một cookie cũ dạy cho process epoch hiện tại của tài khoản (nâng epoch tối thiểu trong bộ nhớ, không đóng kết nối nào), nên mọi cookie cũ hơn của tài khoản đó sau đó bị từ chối trong bộ nhớ: tối đa khoảng một lần tra cho mỗi tài khoản. **Giả định, chưa đo** |

`Makefile` nâng mọi giới hạn chống lạm dụng lên khoảng 1000 lần, đặt khóa dev kèm `AUTH_ALLOW_DEV_KEY=1` và mặc định `SERVER_ADDR=127.0.0.1:8080`, nhưng chỉ trên dòng lệnh của `make server`, `make server-short-day`, `make server-fixture`; không target nào khác và không bản triển khai nào thừa hưởng. Khi khởi động, server ghi một dòng WARN liệt kê mọi giới hạn lỏng hơn mặc định production, và một dòng WARN khi đang dùng khóa dev.

`docker-compose.yml` đọc thêm `POSTGRES_USER` (`ufj`), `POSTGRES_PASSWORD` (`ufj_dev_password`), `POSTGRES_DB` (`ufj`), `POSTGRES_PORT` (`5433`) và `SERVER_PORT` (`8080`). Các giá trị mặc định chỉ dành cho máy phát triển.

## Endpoint

Trừ `/ws`, mọi phản hồi là JSON (`Content-Type: application/json; charset=utf-8`).

| Request | Phản hồi |
|---|---|
| `GET /healthz` | 200 `{"status":"ok"}`. Process đang chạy; không chạm database. |
| `GET /readyz` | 200 `{"status":"ok","db":"ok"}` khi PostgreSQL trả lời ping trong 2 giây. 503 `{"status":"unavailable","db":"unreachable"}` hoặc `"db":"timeout"` nếu không. Kết quả ping được giữ 1 giây và các request đồng thời dùng chung một lần ping, nên database chịu tối đa một ping mỗi giây dù endpoint mở cho trình duyệt (client hỏi 5 giây một lần). Với `DATABASE_OPTIONAL` và khởi động không có database: luôn 503 `"db":"not_migrated"`. Lỗi chi tiết chỉ nằm trong log. |
| `GET /api/v1/version` | 200 `{"version":"0.0.0-dev","phase":"7","commit":"9940a70b5bb9-dirty","gameDataSha256":"4544f6b7…","gameDataFixtures":[]}`. `version` và `commit` gắn lúc build bằng `-ldflags -X` (`make build`, build arg `VERSION`/`COMMIT` của Dockerfile; mặc định `0.0.0-dev` và `unknown`). Không trả phiên bản Go (review bảo mật N1). `gameDataSha256` là hash của 5 file dữ liệu server đang chạy (64 ký tự hex chữ thường), để bước deploy so với bản build client; `gameDataFixtures` liệt kê fixture của dữ liệu, mảng rỗng với dữ liệu thật |
| `GET /ws` | Nâng cấp lên WebSocket (101). Xem mục "Realtime" bên dưới. Lỗi bắt tay trả về dạng văn bản: 426 nếu không phải yêu cầu nâng cấp, 403 nếu origin không được phép, 401 nếu cookie không hợp lệ, 429 nếu địa chỉ hoặc tài khoản này đã dùng hết số kết nối hay số lần bắt tay của nó (bucket có `Retry-After`), 503 nếu server đã đủ số kết nối hoặc đang tắt |
| Đường dẫn khác | 404 `{"error":"not_found"}` (kể cả `/metrics`: metrics chỉ có trên `METRICS_ADDR`) |
| Sai method | 405 `{"error":"method_not_allowed"}`, header `Allow: GET, HEAD` |

Mọi phản hồi có header `X-Request-ID`. Server nhận giá trị `X-Request-ID` của request chỉ khi kết nối TCP đến từ một proxy trong `TRUSTED_PROXIES` **và** giá trị đúng 32 ký tự hex chữ thường (dạng `$request_id` của nginx); trường hợp khác header bị bỏ qua và server tự sinh một id mới, để client không chọn được id ghi vào log. Khi chạy không có tài khoản (`DATABASE_OPTIONAL`), server luôn tự sinh. Id nằm trong dòng log `http request` và trong mọi dòng log handler ghi kèm context của request (`request_id=…`), nên một lỗi `account endpoint` hay `journal` nối được với request gây ra nó. Socket `/ws` mang id của request bắt tay trong các dòng của nó, cũng dưới tên `request_id` (`join rejected`, `websocket closed`, `join rejected: game data mismatch`), nên một lần grep tìm được mọi dòng của một socket. `/healthz` và `/readyz` trả 2xx thì dòng `http request` ở mức Debug (mỗi client hỏi `/readyz` 5 giây một lần).

Server không bật CORS. Dev server của web client proxy `/healthz`, `/readyz`, `/api` và `/ws` sang `http://localhost:8080`.

## Realtime: `GET /ws`

Hợp đồng message nằm ở `packages/game-protocol/proto/ufj/v1/game.proto`. Mỗi frame WebSocket **nhị phân** chứa đúng một `ClientMessage` (client gửi) hoặc `ServerMessage` (server gửi). Không nén. Thư viện: `github.com/coder/websocket` (còn được bảo trì, không kéo thêm dependency, mọi thao tác đọc ghi nhận `context`).

### Luồng của một kết nối

1. Client mở `/ws` (tài khoản lấy từ cookie phiên của handshake) rồi gửi `JoinSession{protocol_version, zone_id, no_takeover, game_data_sha256}`. Từ V3 `protocol_version` phải là `PROTOCOL_VERSION_V3` và `game_data_sha256` phải bằng hash dữ liệu của server (`packages/game-data/datahash.mjs`, cùng giá trị với `/api/v1/version`); rỗng cũng tính là lệch.
2. Server trả `Welcome` (id người chơi, tick rate, sức chứa, trạng thái của chính mình, danh sách người trong session kể cả mình). Người khác trong session nhận `PlayerJoined`.
3. Mỗi tick client gửi một `PlayerMove` có `seq` tăng dần từ 1. Mỗi tick server gửi một `WorldSnapshot` chứa trạng thái mọi người chơi; `last_input_seq` là `seq` lớn nhất server đã áp dụng cho người đó.
4. `Ping` được trả bằng `Pong` kèm `server_tick` hiện tại.
5. `LeaveSession`, đóng kết nối hoặc mất kết nối: người chơi bị gỡ khỏi session ngay, người khác nhận `PlayerLeft`. Không có kết nối lại: vào lại là một người chơi mới với id mới.

### Quy tắc phía server

| Tình huống | Hành vi |
|---|---|
| Message trước khi join thành công, không phải `JoinSession` | Bỏ qua (vẫn tính vào giới hạn tần suất). Kết nối chưa join sau 10 giây thì bị đóng, mã 4001 |
| `JoinSession` bị từ chối | Server gửi `JoinRejected{reason}` rồi đóng kết nối, mã 4000. Muốn thử lại thì mở kết nối mới |
| `JoinSession` lần thứ hai sau khi đã join | Bỏ qua |
| Thứ tự kiểm tra khi join | Phiên bản protocol (phải bằng `PROTOCOL_VERSION_V3`, nếu không: `REASON_PROTOCOL_VERSION`), rồi hash dữ liệu game (`REASON_GAME_DATA_MISMATCH`), rồi khu vực có trong dữ liệu game (`REASON_UNKNOWN_ZONE`); ba bước này nằm trước khi động tới chỗ của tài khoản ở khu vực khác, nên bị từ chối ở đây thì chỗ cũ giữ nguyên. Sau đó mới tới chỗ của tài khoản (`REASON_ALREADY_PLAYING` khi `no_takeover`) và session còn chỗ (`maxPlayers` của khu vực) |
| Tên hiển thị | Xem mục "Tên hiển thị" bên dưới |
| Frame không giải mã được thành `ClientMessage`, hoặc frame văn bản | Đóng kết nối, mã 1007 |
| Frame lớn hơn 1024 byte | Đóng kết nối, mã 1009 |
| Gửi quá nhanh | Token bucket trên mọi message của kết nối: 60 message/giây, dồn tối đa 120. Vượt thì đóng kết nối, mã 1008 |
| Không có hoạt động trong 30 giây sau khi join | Đóng kết nối, mã 4003. **Chỉ `PlayerMove`, `Ping` và bốn message câu cá (`CastRequest`, `StrikeRequest`, `ReelInput`, `RetrieveRequest`) được tính là hoạt động.** Message rỗng, message không rõ loại hay `JoinSession` lặp lại không giữ được chỗ |
| Client đọc chậm | Mỗi kết nối có hàng đợi gửi 64 frame (khoảng 2 giây snapshot). Hàng đợi đầy thì người chơi bị gỡ khỏi session và kết nối bị đóng, mã 4002. Mỗi lần ghi ra socket có hạn 5 giây |
| `LeaveSession` | Đóng kết nối, mã 1000 |
| Server tắt | Đóng kết nối, mã 1001 |
| Origin | Request không có header `Origin` (không phải trình duyệt) được chấp nhận. Có `Origin` thì phải trùng host của request hoặc nằm trong `WS_ALLOWED_ORIGINS`, không thì 403 |
| Số kết nối toàn server | Tối đa `WS_MAX_CONNECTIONS` (128) kết nối `/ws` cùng lúc, kể cả chưa join; vượt thì 503 |
| Số kết nối theo địa chỉ | Tối đa `WS_MAX_CONNS_PER_IP` (16) kết nối từ một địa chỉ, trong đó tối đa 8 kết nối chưa join; vượt thì 429. Địa chỉ là nguyên địa chỉ với IPv4, tiền tố /48 với IPv6 (như giới hạn đăng nhập). Đó là địa chỉ TCP của bên kết nối, trừ khi bên kết nối là proxy trong `TRUSTED_PROXIES` (xem "Sau reverse proxy"). Header `X-Real-IP`, `Forwarded` không bao giờ được đọc; `X-Forwarded-For` chỉ được đọc khi bên kết nối là proxy tin cậy |
| Số kết nối theo tài khoản | Tối đa `WS_MAX_CONNS_PER_ACCOUNT` (2) kết nối của một tài khoản, kể cả chưa join; cái thứ ba nhận 429 **trước khi nâng cấp**. Kết nối chỉ được tính cho tài khoản sau khi database xác nhận epoch của cookie, nên bắt tay bằng cookie cũ đang chờ tra cứu không chiếm chỗ của chủ tài khoản. Trình duyệt không đọc được mã HTTP của một bắt tay WebSocket thất bại: client chỉ thấy kết nối hỏng và thử lại theo backoff của nó |
| Tần suất bắt tay | Chỉ bắt tay có chữ ký cookie hợp lệ (và epoch chưa bị thu hồi theo hiểu biết của process) mới tốn token: bucket theo tài khoản tại epoch của cookie (0,5/s, burst 10), rồi bucket theo địa chỉ (2/s, burst 30); hết thì 429 kèm `Retry-After`, trước mọi truy vấn database. Cookie sai hay đã đăng xuất nhận 401 mà không tốn gì |

Các giới hạn trên có mặc định trong `internal/wsapi/config.go` và `internal/session/config.go`; số kết nối và tần suất bắt tay đổi được bằng biến môi trường `WS_*` (bảng "Biến môi trường"), các giới hạn message của một kết nối thì là hằng số.

### Tên hiển thị

Server xử lý theo thứ tự:

1. Phải là UTF-8 hợp lệ.
2. Chuẩn hóa về Unicode NFC (bằng `golang.org/x/text`, vốn đã có trong module), rồi cắt khoảng trắng hai đầu. Tên gửi lại cho mọi người là tên đã chuẩn hóa.
3. Dài 1–20 code point.
4. Mọi ký tự phải in được (`unicode.IsPrint`): chữ, dấu kết hợp, số, dấu câu, ký hiệu, dấu cách ASCII. Từ chối ký tự điều khiển, ký tự định dạng (zero-width, bidi), khoảng trắng không phải ASCII, private-use, chưa gán.
5. Từ chối ký tự "in được" nhưng không vẽ ra gì: variation selector, nhóm default-ignorable của Unicode (Hangul filler U+115F, U+1160, U+3164, U+FFA0; U+034F; ...), và chữ nổi trống U+2800.
6. Phải có ít nhất một chữ cái hoặc chữ số.
7. Không được bắt đầu bằng dấu kết hợp; không quá 3 dấu kết hợp liền nhau (tiếng Việt dạng NFD cần nhiều nhất 2).

Tên được trùng nhau. Các ký tự như `<` và `>` hợp lệ (`<img src=x>` là một tên hợp lệ), nên **client phải luôn hiển thị tên dưới dạng văn bản thuần, không bao giờ chèn như HTML**. Luật này thu hẹp chứ không loại bỏ được tên giả dạng: Unicode còn nhiều chữ trông giống nhau.

### Di chuyển

- Server giữ vị trí bằng `float64` và áp dụng đúng quy tắc của `packages/game-data/movement.mjs` (bản Go ở `internal/world`). Test phát lại toàn bộ `packages/game-data/testdata/movement-vectors.json` và đòi kết quả trùng từng bit.
- Mỗi tick, mỗi người chơi tiêu thụ **nhiều nhất một** `PlayerMove` đang chờ, theo thứ tự `seq`, cho đúng một tick thời gian. Không có input chờ thì người chơi đứng yên trong tick đó. Gửi dồn nhiều input không làm đi nhanh hơn.
- `PlayerMove` có `seq` không lớn hơn `seq` đã nhận trước đó bị bỏ qua (trùng lặp, đến muộn, phát lại).
- Hàng đợi input của mỗi người chơi là một jitter buffer:
  - **Trần cứng 10 input** (`InputQueueLen`). Đầy thì input cũ nhất bị bỏ.
  - **Độ sâu mục tiêu 2** (`InputTargetDepth`): sau khi tick đã lấy input của nó, còn tối đa 2 input chờ là bình thường. Mỗi input chờ là một tick độ trễ, tức nhiều nhất 67 ms; đổi lại một input đến muộn tới 2 tick không làm người chơi khựng.
  - **Xả sau 15 tick** (`InputDrainAfterTicks`, nửa giây): nếu hàng đợi sâu hơn mục tiêu suốt 15 tick liên tiếp, các input cũ nhất bị bỏ cho đến khi còn đúng mục tiêu. 15 lớn hơn trần cứng 10, nên một đợt input chỉ đơn giản là đến sớm sẽ tự cạn trước khi bị xả; cái còn lại sau 15 tick là độ trễ thật.
  - Input bị bỏ không bao giờ được áp dụng (không làm đi nhanh hơn), và `last_input_seq` nhảy qua chúng. Client phải chịu được khoảng nhảy này và không tự "xả" bằng cách ngừng gửi.
- Cờ `moving` và `running` chỉ để hiển thị. Ở tick không có input, vị trí không đổi nhưng hai cờ giữ giá trị cũ thêm 3 tick (`MovingHoldTicks`, 100 ms) rồi mới về `false`, để jitter không làm nháy animation của người khác. Dừng thật (input hướng 0) thì cờ tắt ngay tick đó.
- `dir_x`, `dir_z`, `yaw` trên đường truyền là `float32`; server mở rộng nguyên giá trị sang `float64` rồi tính. `x`, `z`, `yaw` trong snapshot là giá trị `float64` của server làm tròn về `float32`.

### Cá trong hồ (Fish AI)

Thiết kế: `docs/content/fish-ai/phase-3-fish-ai.md` (v3). Code: `internal/fish` (thuần, không mạng, không đồng hồ), do session lái. Mọi con số nằm trong `packages/game-data` (`zones[].features`, `zones[].habitats`, `species[].ai`, `fishing.fishAi`).

**Mô hình.** Xa mồi không có con cá nào, chỉ có mật độ theo habitat (bến câu, trước bãi sậy, mép nông, thềm dốc, nước sâu). Khi phao chạm nước, cá thể được lấy mẫu trong đĩa bán kính `activeRadiusM` (14 m) quanh phao, rồi tiếp tục bơi vào qua mép đĩa; cá ra khỏi mọi đĩa thì bị xóa. Một con cá đang lang thang ở gần một mồi đã lắng (`landingSettleS`, 6 giây) có thể để ý, bơi tới, xem xét, rồi ăn hoặc bỏ đi. Cá là của chung cả session: hai người ném sát nhau chia nhau cùng đàn cá.

**Nhịp.** Fish AI chạy `fishAi.stepHz` lần mỗi giây (2), tức mỗi 15 tick một bước, trong goroutine của session. Server từ chối khởi động nếu tần số tick không chia hết cho `stepHz`.

**Mồi nằm trong hồ khi nào.** Từ tick phao chạm nước (`CASTING` sang `WAITING`) đến tick lượt ném kết thúc hoặc cá mắc câu. Angler không còn tự rút thời gian chờ hay loài cá: nó chờ ở `WAITING` cho đến khi Fish AI báo một con cá đã ăn mồi (loài và cân nặng của **con cá đó**), và từ đó mọi thứ như Phase 2 (tín hiệu phao, luật giật, fight, kết quả).

**Làm cá chạy.**

- Phao rơi: xóa cá đang lang thang trong `spook.splashRadiusM` của loài nó (chép 4 m, trắm 6 m, rô phi 0). Cá đã khóa vào một mồi, của bất kỳ ai, không bị ảnh hưởng.
- Một cú cắn kết thúc (giật trúng, sớm, muộn, thu cần giữa lúc cắn, mất mồi): xóa cá đang lang thang và cá đang tới **chính mồi đó** trong `spook.strikeRadiusM` (chép 8 m, trắm 12 m). Cá đang tới, đang xem hoặc đang ăn mồi của **người khác** không bị đụng tới.
- Thu cần hoặc giật khi chưa có cắn, trận kéo cá, người chơi rời session: không ảnh hưởng tới cá của ai khác. Một cú cắn đã bắt đầu thì không hành động nào của người khác đổi được nó.

**Dấu hiệu mặt nước: `SurfaceSign{x, z, kind, intensity, tick}`.**

- Ba kiểu, mỗi loài một kiểu: `KIND_DIMPLES` (rô phi), `KIND_BUBBLES` (chép), `KIND_SWIRL` (trắm). Cá bị dọa chạy luôn cho một `KIND_SWIRL` với `intensity` 1,0; dấu hiệu thường có `intensity` 0,6.
- **Một người chơi nhận một dấu hiệu khi** nó cách chỗ họ đứng dưới `signs.viewM` (hiện 20 m), **hoặc** họ đang có phao trên mặt nước và dấu hiệu cách **phao của chính họ** dưới `signs.floatViewM` (hiện 6 m). Phao của người khác không bao giờ được tính. "Phao trên mặt nước" là từ lúc phao chạm nước đến hết tick lượt ném kết thúc (kể cả trong fight; không tính lúc phao đang bay), nên người ném xa vẫn thấy vệt bọt tiến về phao mình và vòng xoáy khi cá bỏ chạy lúc cú cắn kết thúc. Mỗi dấu hiệu đến một người nhiều nhất một lần. Ai không thỏa điều nào thì không nhận gì.
- Trong một tick: `BiteSignal`/`FishingResult`, rồi các `SurfaceSign`, rồi `WorldSnapshot`. `tick` của dấu hiệu là tick của snapshot đó.
- Xa mọi mồi, dấu hiệu là thống kê theo mật độ (cho biết loài nào hay ở vùng đó). Trong đĩa của một mồi, dấu hiệu đến từ cá thật: chép để lại vệt bọt mỗi 3–5 giây khi đang tới mồi, trắm và rô phi cho một dấu hiệu khi tới gần.
- **Dấu hiệu gần mồi lộ loài cá trước khi phao động, và đó là chủ đích** ("đọc nước"). Nó cũng là thứ bot đọc được: bot thu cần khi thấy dấu hiệu của loài không muốn, mất thời gian ném lại cộng 6 giây lắng. Ghi nhận là nợ bot.
- Client không bao giờ nhận: habitat của một điểm, số cá, trạng thái cá, con cá nào gây ra dấu hiệu.

**Giới hạn công việc.** Mỗi mồi tối đa `maxFishPerBait` (40) cá thể trong đĩa và cả hồ tối đa 40 × số mồi; mỗi bước AI tối đa 64 ứng viên dấu hiệu nền cho mỗi loài và 64 dấu hiệu, mỗi tick tối đa 96 dấu hiệu gửi đi. Ba con số 64/64/96 là hằng trong Go có chủ đích: chúng chặn khối lượng việc của server, cao hơn nhiều so với mức dữ liệu hợp lệ sinh ra, không phải số cân bằng. Phần bị cắt được đếm và hiện trong dòng `tick stats` (mức debug): `pond_cap_hits_total`, `pond_total_cap_hits_total`, `pond_signs_cut_total`, `signs_cut_total`.

**Hai phao trùng đúng một điểm.** Hai đĩa trùng nhau chỉ nhận dòng cá vào một lần (tính cho phao rơi trước), nên số cá quanh đó vẫn bằng mật độ của một đĩa; con cá để ý tới các mồi cách đều nhau thì chọn mồi theo id của nó, nên các phao chia nhau cú cắn thay vì phao rơi trước được hết.

**Bộ dữ liệu "cắn nhanh" cho test.** `internal/gamedata/gamedatatest` ghi một thư mục dữ liệu trong đó rô phi cắn sau vài giây ở mọi chỗ (một habitat duy nhất, không thời gian lắng). Test đầu-cuối dùng nó; server không có công tắc ẩn nào để ép cắn nhanh.

**Phần còn thiếu và điểm đã biết.**

- Thời gian chờ thật ở hồ: trung vị khoảng 16 giây ở bến câu, 24–48 giây ở chỗ khác; ở vùng nước sâu khoảng 3 % lượt ném không có cú cắn nào trong 3 phút.
- Cá không có trí nhớ: con vừa chê mồi có thể quay lại ngay.
- Cá mắc câu bị xóa khỏi hồ ngay khi cú cắn kết thúc; trận kéo cá không ảnh hưởng gì tới hồ.
- Khoảng cách tới bờ dùng công thức theo tia từ tâm hồ như thiết kế định nghĩa, không phải khoảng cách vuông góc; hai số lệch nhau nhiều nhất khoảng 8 % (0,5 m ở cách bờ 8 m).
- Các con số của thiết kế là giả định; bài đo tự động (`go test ./internal/fish -run TestMeasurements -v`, không `-race`; `make test` chạy nó sau lượt `-race`) là phép đo đầu tiên trên bản cài đặt thật. Lượt mặc định mất một đến hai phút tùy máy và tải; nó gồm cả T12 (ném lại không nhanh hơn để yên quá 1–2 %; ngưỡng là 5 %) và T34 trên 50 000 hồ mỗi vế; chỉ T11c cần `-fish.full` (thêm khoảng một phút). `-fish.seed=N` dịch seed của T12 và T33–T35 để xem kết quả phụ thuộc seed tới đâu. Mục tiêu chưa đạt được liệt kê trong `knownGaps` của file test và hiện thành dòng SKIP.
- Chưa có playtest.

### Câu cá

Mô hình câu cá nằm ở `internal/fishing` (thuần, không mạng, không đồng hồ). Session chỉ lái nó: mỗi người chơi có một `fishing.Angler` từ lúc join đến lúc rời. Client chỉ gửi ý định; mọi thứ client hiển thị đến từ `FishingState`, `BiteSignal` và `FishingResult`.

**Lệnh của client.** Cả bốn có hiệu lực ở tick kế tiếp. Các message đến trong cùng một tick được gộp và áp dụng theo thứ tự cố định mô tả bên dưới, không theo thứ tự đến.

| Message | Tác dụng |
|---|---|
| `CastRequest{yaw, power}` | Ném từ vị trí hiện tại của người chơi theo hướng `yaw`; `power` 0..1 (server kẹp) ánh xạ vào `castDistanceM` của khu vực. Bị từ chối thì chỉ người gửi nhận `CastRejected` |
| `StrikeRequest` | Giật. Xét theo đồng hồ server tại tick áp dụng. Không có cá ở mồi thì kết thúc lượt ném (`RETRIEVED`). Bỏ qua khi đang fight. Nếu `StrikeRequest` và `RetrieveRequest` cùng được áp dụng trong một tick khi cá đang cắn thì lệnh giật được xét, lệnh thu dây bị bỏ |
| `ReelInput{reeling, drag_steps}` | Ghi nhớ cờ quay máy; vặn drag `drag_steps` nấc (kẹp ±`input.maxDragStepsPerMessage` nấc mỗi message, hiện là 5; drag kẹp trong `[0, maxDragN]`). Bỏ qua khi không câu. Cờ quay máy tự tắt khi lượt ném kết thúc; mức drag thì được giữ |
| `RetrieveRequest` | Thu dây, dừng câu (`RETRIEVED`). Bỏ qua khi đang fight |

**Lý do `CastRejected`,** kiểm tra theo đúng thứ tự này:

1. `ALREADY_FISHING`: người chơi đang có lượt ném.
2. `TOO_SOON`: lượt ném trước vừa kết thúc chưa đủ `cast.cooldownS` (hiện 1 giây, làm tròn lên theo tick). Nếu kết quả phát ở tick R thì tick đầu tiên chấp nhận lệnh ném mới là R + 30. Lượt ném đầu tiên sau khi join không bị chờ. Client thấy lý do này thì gửi lại sau.
3. `MOVING`: tick trước đó vị trí người chơi có thay đổi, **hoặc** trong hàng đợi input còn một `PlayerMove` có hướng khác 0 (sau khi kẹp). Cờ `moving` trong snapshot không được dùng cho việc này vì nó còn giữ thêm 3 tick sau khi dừng. Hệ quả cho client: dừng lại, đợi server xác nhận đã dừng rồi mới gửi `CastRequest`; và không gửi `PlayerMove` có hướng trong cùng tick với `CastRequest`.
4. `INVALID_INPUT`: `yaw` hoặc `power` không phải số hữu hạn.
5. `TARGET_NOT_WATER`: điểm rơi của phao không nằm trên mặt nước.

**Nhiều message câu cá trong cùng một tick được gộp, không bị bỏ.** Việc xử lý mỗi tick là hằng số dù kết nối gửi một hay một trăm message:

- `ReelInput`: cờ `reeling` **cuối cùng** của tick thắng; `drag_steps` của từng message được kẹp về ±`input.maxDragStepsPerMessage` (5 nấc) rồi **cộng lại**, và tổng lại bị kẹp về ±5 nấc. Vậy một tick vặn drag nhiều nhất 5 nấc, tức 10 N với máy câu hiện tại, và một message vượt khoảng cho cùng kết quả dù đi chung tick với message khác hay không.
- `ReelInput` đi cùng tick với `CastRequest` được áp dụng cho lượt ném mới nếu lệnh ném được chấp nhận, giống hệt như khi nó đến muộn hơn một tick.
- `StrikeRequest`, `RetrieveRequest`: ghi nhận là "đã yêu cầu trong tick này". Không message nào đi kèm làm mất được lệnh giật.
- `CastRequest`: nhiều lệnh trong một tick là một lệnh (lấy lệnh cuối), và chỉ có một câu trả lời.
- Thứ tự áp dụng cố định, không phụ thuộc thứ tự đến trong tick: quay máy và drag, rồi giật và thu dây, cuối cùng là ném. Giật và thu dây nói về lượt ném đã có từ trước tick này; lệnh ném của cùng tick bắt đầu sau chúng. Hệ quả: `CastRequest` + `StrikeRequest` (hoặc `RetrieveRequest`) trong cùng tick khi đang rảnh thì lượt ném mới được giữ; khi đang câu thì lượt cũ kết thúc và lệnh ném bị từ chối `ALREADY_FISHING`.
- `FishingState.reeling` cho biết server đang tin gì; client thấy khác với trạng thái của mình thì gửi lại.

**Trong một tick,** với từng người chơi theo thứ tự: áp dụng message câu cá, tiêu một input di chuyển, rồi `Angler.Tick()` đúng một lần. Message gửi ra theo thứ tự cố định: `CastRejected` (chỉ cho người gửi), rồi mọi `BiteSignal` và `FishingResult` của tick, cuối cùng là một `WorldSnapshot`. Nhờ vậy khi đọc một snapshot, client đã nhận sự kiện giải thích thay đổi trong đó.

**Các mốc mà client thấy:**

| Lúc | Trên đường truyền |
|---|---|
| Tick chấp nhận lệnh ném | Snapshot của tick đó có `FishingState` `CASTING`, `phase_ticks = 1` |
| Phao chạm nước | `WAITING`, `phase_ticks = 0`; đến sau `cast.flightS` (làm tròn theo tick) |
| Cá cắn | `BiteSignal{player_id, start_tick = tick này}` rồi snapshot `BITING`, `phase_ticks = 0`. `BiteSignal` chỉ đánh dấu thời điểm; phao làm gì thì đến từng tick trong `FishingState.float_dy`, `float_dx`, `float_tilt` (tư thế của **đúng tick đó**, bằng 0 ngoài pha `BITING`) |
| Giật trúng | Snapshot `FIGHTING`, `phase_ticks = 0`; không có message nào khác. Bước fight đầu tiên chạy ở tick sau |
| Kết thúc | `FishingResult` rồi snapshot **không còn** mục `fishing` của người đó |

`phase_ticks` là số tick kể từ khi pha bắt đầu. Một lần giật được xét với `phase_ticks` của snapshot ngay trước tick áp dụng nó.

**Đứng yên khi câu.** Từ tick chấp nhận lệnh ném đến hết tick phát `FishingResult`, người chơi không di chuyển: `PlayerMove` vẫn được tiêu mỗi tick một cái (`last_input_seq` vẫn tăng, `yaw` vẫn theo input) nhưng hướng được coi là 0. Di chuyển trở lại từ tick ngay sau tick có kết quả. Client phải tự đứng yên trong prediction khi mình đang câu.

**Giới hạn.**

- Message câu cá không còn bị bỏ ở tầng session; chúng được gộp theo tick như mô tả ở trên. Thứ duy nhất có thể làm mất message là giới hạn tần suất của kết nối.
- Giữa hai lượt ném có khoảng cách tối thiểu `cast.cooldownS`, nên một kết nối tạo ra nhiều nhất khoảng một `FishingResult` mỗi giây.
- Message câu cá tính vào giới hạn tần suất chung của kết nối (60/giây, dồn 120; vượt thì đóng 1008).
- Người đang chờ cá vẫn phải gửi gì đó ít nhất mỗi 30 giây; client thật gửi `PlayerMove` mỗi tick nên không gặp vấn đề.

**Cái gì được lộ, cái gì không.**

- Server **không bao giờ gửi điều gì về tương lai**: không có keyframe, không có kịch bản phao, không có thời điểm giật. Mỗi snapshot chỉ mang tư thế phao và trạng thái fight của đúng tick đó.
- Không bao giờ gửi: cửa sổ giật, stamina của cá, hành vi sắp tới của cá.
- Loài cá chỉ xuất hiện trong `FishingResult` khi cá đã mắc câu (`LANDED`, `LINE_BREAK`, `HOOK_LOST`). Trọng lượng chỉ có khi `LANDED`. Lượt hụt, mất mồi hay thu dây không lộ gì về con cá.
- `BiteSignal` và `FishingResult` gửi cho **mọi người** trong session, và người khác cũng không biết sớm hơn chính người câu.
- Nếu trạng thái của một angler có giá trị không hữu hạn (không được xảy ra), server không gửi mục đó, ghi log lỗi kèm ngữ cảnh và đặt lại angler; người chơi trở về trạng thái rảnh mà không có `FishingResult`.

**Ngẫu nhiên không đoán trước được.** Mỗi angler rút số ngẫu nhiên từ một luồng ChaCha8 riêng, khóa bằng 32 byte lấy từ `crypto/rand` lúc người chơi join, và giữ luồng đó đến khi rời session. Không có seed 32 bit nào trên đường chạy thật; bộ sinh mulberry32 của bản tham chiếu chỉ còn dùng cho vector kiểm thử và test.

- Điều này chặn được: quan sát chuyển động phao, vị trí cá hay lực căng rồi tính ngược ra trạng thái bộ sinh để biết trước trọng lượng cá (chọn chỉ giật cá to), thời điểm cá cắn lần sau, hay lúc cá sắp lao đi trong fight.
- Điều này **không** chặn được, và không định chặn: một bot **phản ứng** với thứ nó nhìn thấy, đúng như người chơi. Phép đo trong `internal/fishing` (`TestReactiveBotHookRates`, 3000 lượt mỗi mức trễ) cho thấy một bot chỉ nhìn tư thế phao của tick hiện tại giật trúng 100% cả ba loài với độ trễ phản ứng đến 0,5 giây; ở 0,7 giây nó hụt toàn bộ rô phi nhưng vẫn trúng 100% chép và trắm cỏ. Chống bot là việc của PLAN.md mục 12.4.
- Thứ được hiển thị là vật lý, và vật lý suy ngược được: lực căng và chiều dài dây ở vài tick đầu của fight đủ để ước lượng trọng lượng cá nhẹ (rô phi) trong khoảng vài gam, và hình dạng chuyển động phao cho biết loài. Điều này được chấp nhận, vì người chơi cũng học được như vậy qua cần câu.

**Hành vi đã biết và phần còn thiếu.**

- **Fight có giới hạn thời gian** `limits.maxFightS` trong `fishing.json` (hiện 600 giây). Mô hình fight có trạng thái không tự kết thúc (trắm cỏ nặng đã kiệt sức mà không ai quay máy sẽ giữ dây vừa căng mãi mãi); khi fight chạm giới hạn, kết quả là `HOOK_LOST`. Fight của người chơi cẩn thận dài nhất đo được là 151 giây.
- **Chưa lưu cá bắt được.** `catch_records` chưa được ghi; việc đó thuộc Phase 4.
- **Không bù độ trễ theo từng kết nối.** Chỉ có `fishing.bite.strikeGraceS` (0,1 giây) cộng vào cuối cửa sổ giật cho mọi người như nhau. Người chơi có độ trễ cao hơn thế sẽ thiệt.
- **Rời session giữa lúc câu** (kể cả mất kết nối giữa fight): angler bị bỏ, không có `FishingResult`; người khác chỉ thấy `PlayerLeft`.

**Vấn đề cân bằng đã biết, chờ playtest (chưa chỉnh).**

- Chiến thuật "quay máy trừ khi drag đang trượt" kéo lên 400/400 con ở cả ba loài: không có rủi ro nào buộc người chơi phải đọc con cá.
- Không quay máy cho đến khi cá kiệt sức vẫn kéo lên được phần lớn chép và trắm cỏ, và bỏ qua hoàn toàn cú lao (bolt) của trắm cỏ, vì nhánh "kiệt sức" được xét trước nhánh báo hiệu/lao đi.
- Tín hiệu phao đọc được hoàn hảo bằng ngưỡng đơn giản (xem số đo bot ở trên).

**Nợ thiết kế về bot, chấp nhận cho đến khi có kinh tế hoặc bảng xếp hạng (PLAN.md mục 12.4).** Ba điều sau một bot làm được chỉ bằng thứ nó được phép nhìn thấy:

- **Chọn loài miễn phí.** Hình dạng chuyển động phao lộ loài cá trước khi cửa sổ giật mở, và thu dây bỏ con cá không muốn chỉ tốn `cast.cooldownS`.
- **Chọn trọng lượng rẻ với cá nhẹ.** Lực căng ở tick đầu của fight lộ trọng lượng, và con cá có thể được thả bằng cách nới drag và không quay máy.
- **Vào lại session thì bỏ qua được khoảng chờ giữa hai lượt ném.** Khoảng chờ nằm trong angler của kết nối: ở lại thì phải chờ 30 tick, rời rồi join lại thì ném được ngay ở tick kế tiếp. Hết khi vị trí và khoảng chờ được gắn với tài khoản ở Phase 4.
- **Chỉnh drag tối ưu liên tục.** Mỗi tick drag vặn được tối đa 5 nấc (10 N trên dải 0–45 N), nên bot đi hết dải trong 5 tick (0,17 giây) và có thể đặt drag gần tối ưu ở mọi thời điểm.

### Lạm dụng chưa giải quyết được trước khi có đăng nhập (Phase 4)

Các giới hạn ở trên chặn một máy đơn lẻ chiếm hết tài nguyên; chúng **không** phải là chống lạm dụng hoàn chỉnh. Khi chưa có tài khoản, những việc sau vẫn làm được:

- **Chiếm cả hồ.** Một địa chỉ được 16 kết nối trong khi hồ chỉ có 8 chỗ. Tám kết nối đã join, mỗi cái gửi một `Ping` mỗi 29 giây, giữ trọn hồ vô thời hạn. Hạ `WS_MAX_CONNS_PER_IP` xuống dưới 8 làm giảm chứ không loại bỏ: vài địa chỉ là đủ.
- **Chiếm hết 128 kết nối** bằng nhiều địa chỉ và nhiều tài khoản: mỗi tài khoản chỉ giữ được 2 socket, nên cần 64 tài khoản (đăng ký 5 tài khoản/giờ mỗi địa chỉ) và 8 địa chỉ IPv4 hoặc 8 khối IPv6 /48. Người chơi thật khi đó nhận 503.
- **Bot và người treo máy.** Một client gửi `PlayerMove` hợp lệ đều đặn không khác gì người chơi (PLAN.md mục 12.4).
- **Frame ping của WebSocket** (control frame) không tính vào giới hạn tần suất; trình duyệt không gửi được, client tự viết thì gửi được.
- **Tên giả dạng** bằng chữ trông giống nhau; tên không định danh ai cả.

### Sau reverse proxy (`TRUSTED_PROXIES`)

Mọi giới hạn theo địa chỉ (đăng nhập, đăng ký, bucket `/api/v1/auth/*`, số kết nối và số lần bắt tay `/ws`) dùng chung một cách xác định địa chỉ client (`internal/clientip`):

- `TRUSTED_PROXIES` rỗng (mặc định): địa chỉ là địa chỉ TCP của bên kết nối; `X-Forwarded-For` bị bỏ qua. Đặt server sau proxy mà không đặt biến này thì mọi client có chung địa chỉ của proxy: 5 lần đăng nhập sai khóa tài khoản người khác, cả server chỉ đăng ký được 5 tài khoản/giờ.
- Có `TRUSTED_PROXIES` (CIDR không rộng hơn /8 với IPv4, /32 với IPv6): chỉ khi bên kết nối TCP nằm trong một CIDR của danh sách thì server mới đọc `X-Forwarded-For` (mọi dòng header, nối theo thứ tự), đi từ phải sang trái, và lấy địa chỉ đầu tiên **không** phải proxy tin cậy. Phần bên trái đó do client hoặc proxy không tin cậy viết và không bao giờ được dùng. Mục sai định dạng (rỗng, `unknown`, rác) dừng việc đi ở địa chỉ tốt cuối cùng (có thể chính là proxy); nếu mọi mục đều là proxy tin cậy thì lấy mục trái nhất. Tối đa 32 mục được xét.
- Khi nginx là proxy **duy nhất** (cấu hình trong `infrastructure/deployment/nginx/ufj-site.conf`), nó **ghi đè** `X-Forwarded-For` bằng địa chỉ nó thấy: `proxy_set_header X-Forwarded-For $remote_addr;`. Chỉ khi phía trước nginx còn một chặng tin cậy (CDN, load balancer) thì mới **nối thêm** (`$proxy_add_x_forwarded_for`) và liệt kê cả chặng đó. Cách cấu hình proxy: `docs/deployment/README.md`.
- Chỉ liệt kê đúng địa chỉ mà proxy **kết nối từ đó** tới server. Tin cả một dải có máy không phải proxy thì máy đó tự chọn được địa chỉ của mình.
- **Server trong container, nginx trên máy host:** request tới cổng publish ở `127.0.0.1` đi vào container từ gateway của mạng Docker (ví dụ `172.17.0.1`, hay gateway của mạng compose `ufj_default`), không phải từ `127.0.0.1`. Tìm bằng `docker network inspect ufj_default --format '{{(index .IPAM.Config 0).Gateway}}'` (hoặc `bridge` cho mạng mặc định) và đặt `TRUSTED_PROXIES` là địa chỉ đó (hoặc subnet của mạng, `{{(index .IPAM.Config 0).Subnet}}`, nếu chỉ có proxy vào được mạng này). Đặt `127.0.0.1/32` ở đây thì `X-Forwarded-For` bị bỏ qua và mọi người chơi thành một địa chỉ.
- Danh sách CIDR được ghi vào log lúc khởi động; với proxy tin cậy, dòng `http request` có thêm trường `client` cạnh `remote`. Request mang `X-Forwarded-For` từ một bên **không** tin cậy sinh một dòng WARN `X-Forwarded-For ignored: the peer is not in TRUSTED_PROXIES` nêu địa chỉ bên đó và danh sách hiện tại (tối đa một lần mỗi giờ cho mỗi khối địa chỉ, tức địa chỉ IPv4 hoặc khối IPv6 /48, nhớ tối đa 1024 khối; cả process tối đa 10 dòng mỗi phút, số dòng bị giữ lại được báo ở dòng kế tiếp qua trường `held_back_since_last`): thấy dòng này với địa chỉ của proxy là cấu hình sai.
- **Giới hạn đã biết: IPv6 gộp theo /48.** Mọi giới hạn theo địa chỉ coi một khối /48 là một client, vì một thuê bao thường giữ cả /48 hoặc /56. Nhà mạng cấp /64 cho từng thuê bao trong cùng một /48 (một số mạng di động) thì những thuê bao đó chia chung giới hạn như sau CGNAT.
- **Giới hạn đã biết: CGNAT.** Nhà mạng di động, ký túc xá, trường học đặt nhiều người sau một địa chỉ IPv4 công cộng; với server họ là một client. Họ chia chung 16 kết nối `/ws`, 50 lần đăng nhập sai mỗi 15 phút (người đã từng đăng nhập từ địa chỉ đó được miễn), 5 tài khoản mới mỗi giờ. Không sửa được ở tầng địa chỉ; theo dõi khi có người chơi thật.

## Monitoring

Thiết kế: `docs/design/phase-7-monitoring.md`. Server chỉ ghi số đo và phơi chúng ra; scrape, lưu và cảnh báo là việc của Prometheus/Alertmanager (cấu hình ở `infrastructure/monitoring/`, profile compose `monitoring`; cách chạy ở `docs/deployment/README.md`, mục "Monitoring").

Đặt `METRICS_ADDR` thì server mở thêm một listener (cùng process, `http.Server` riêng, chỉ có `GET`/`HEAD /metrics`; đường dẫn khác 404, method khác 405). Cổng bị chiếm là lỗi khởi động. Listener này hỏng giữa chừng thì server ghi ERROR và game vẫn chạy (Prometheus thấy `up == 0`). Không có xác thực: nội dung chỉ là số đếm, hash dữ liệu và commit. Không đưa cổng này qua nginx, không publish nó ra internet.

Code: gói `internal/metrics` tự viết, chỉ dùng thư viện chuẩn (counter, gauge đọc qua hàm, histogram thời gian). Các lệnh ghi trên đường nóng (`Counter.Inc`, `Histogram.Observe`) không khóa và không cấp phát. Kiểm bằng `go test ./internal/metrics ./internal/session -run 'Alloc|Observe'` và `go test -run xxx -bench 'Observe' ./internal/metrics ./internal/session`.

### Metric

| Metric | Kiểu | Label | Đo gì |
|---|---|---|---|
| `ufj_room_tick_seconds` | histogram (0.0005 … 0.066667 s) | `zone` | Thời gian bận của goroutine phòng trong một chu kỳ tick: mọi lệnh nó xử lý kể từ tick trước (cả lệnh nhận lúc đang chờ tick lẫn lệnh còn trong hàng lúc tick tới) cộng `room.step`. **Khác** `work_*` của dòng `tick stats` (chỉ `room.step`). Trên 33,3 ms là tick trễ |
| `ufj_room_ticks_total` | counter | `zone` | Số tick đã chạy. Dưới 30/s là `time.Ticker` đã bỏ tick, đồng hồ game chạy chậm lại |
| `ufj_room_players` | gauge | `zone` | Số chỗ đang giữ, kể cả chỗ của người mất kết nối (về 0 sau khi chỗ hết hạn) |
| `ufj_room_capacity` | gauge | `zone` | `maxPlayers` của khu vực |
| `ufj_room_angler_resets_total` | counter | `zone` | Lượt câu bị đặt lại vì trạng thái không hữu hạn (bug, xem log) |
| `ufj_room_catches_lost_total` | counter | `zone` | Cá đã lên bờ mà không vào được hàng ghi. **Gồm cả** những bản ghi `CatchWriter.Submit` từ chối, mà `ufj_catch_writer_dropped_total` với `cause` `queue_full` hoặc `closed` cũng đếm: không cộng hai metric này với nhau |
| `ufj_catch_writer_queue_depth` | gauge | | Số cá đang chờ ghi |
| `ufj_catch_writer_retries_total` | counter | | Lần ghi cá lỗi và được thử lại. Lỗi tạm thời (mất kết nối, read-only `25006`, đĩa đầy hay quá nhiều kết nối `53xxx`) được thử lại tới khi tắt server trong khi ping vẫn thành công, nên số này tăng đều là dấu hiệu duy nhất (cảnh báo `CatchWritesRetrying`) |
| `ufj_catch_writer_dropped_total` | counter | `cause` = `queue_full`, `closed`, `rejected`, `retries_exhausted`, `shutdown` | Cá không được ghi; bản ghi đầy đủ nằm ở dòng ERROR `catch record dropped`. `queue_full` và `closed` (Submit từ chối) cũng nằm trong `ufj_room_catches_lost_total`; ba nguyên nhân còn lại là bản ghi đã vào hàng. `shutdown` và `closed` chỉ tăng trong lúc tắt server, sau khi listener metrics đã đóng, nên **không bao giờ được scrape**: hai nguyên nhân này chỉ thấy trong log ERROR (`catch record dropped: shutdown deadline`, `catch record dropped: writer is closed`) |
| `ufj_ws_connections`, `ufj_ws_max_connections` | gauge | | Socket `/ws` đang mở (kể cả chưa join) và `WS_MAX_CONNECTIONS` |
| `ufj_ws_join_rejected_total` | counter | `reason` = tên `JoinRejected.Reason` bỏ `REASON_`, chữ thường (`game_data_mismatch`, `session_full`, `protocol_version`, `unknown_zone`, `already_playing`…) | `JoinSession` bị từ chối. Mọi lý do của enum có series bằng 0 ngay từ lúc khởi động |
| `ufj_ws_closed_total` | counter | `reason` = `CloseReason.String()` (`gone`, `left`, `join_rejected`, `slow_consumer`, `idle_timeout`, `rate_limited`, `malformed_message`, `replaced`, `seat_released`, `server_shutdown`…) | Socket đã nâng cấp bị đóng, theo lý do. Mọi lý do (`session.CloseReasons()`) có series bằng 0 từ lúc khởi động. Frame vượt giới hạn kích thước (thư viện đóng với mã 1009) được tính là `gone`, không phải `malformed_message`: lỗi đó đến từ lệnh đọc, như mất kết nối |
| `ufj_http_requests_total` | counter | `route` = pattern của mux (`/api/v1/auth/login`…; không khớp thì `/`), `code` trong danh sách cố định, ngoài danh sách là `other` | Request HTTP. `/ws` được đếm khi socket kết thúc (101 nếu đã nâng cấp). Các cặp mà cảnh báo đọc có series bằng 0 từ lúc khởi động: `500` và `503` trên sáu route tài khoản (`/api/v1/auth/*`, `/api/v1/me/*`), `429` trên login và register; các cặp khác xuất hiện ở request đầu tiên |
| `ufj_http_request_duration_seconds` | histogram (0.005 … 5 s) | `route` (không có `/ws`) | Thời lượng request |
| `ufj_db_up` | gauge | | 1 khi database trả lời lần ping gần nhất (timeout 2 s) và schema đã được kiểm lúc khởi động; luôn 0 với `DATABASE_OPTIONAL` khởi động không có database. Dùng chung bộ nhớ đệm 1 s và cơ chế một-lần-ping với `/readyz`: scrape và trình duyệt cộng lại chỉ làm database nhận tối đa một ping mỗi giây |
| `ufj_db_pool_max_conns`, `ufj_db_pool_acquired_conns` | gauge | | Pool pgx |
| `ufj_db_pool_empty_acquire_total`, `ufj_db_pool_empty_acquire_wait_seconds_total` | counter | | Số lần và tổng thời gian phải chờ kết nối |
| `ufj_db_query_errors_total` | counter | | Truy vấn lỗi ở mọi package (qua `pgx.QueryTracer`). Không tính context bị hủy, `pgx.ErrNoRows`, và vi phạm unique `users_username_key` (người chơi chọn tên đã có, `ErrUsernameTaken`); có tính quá hạn (database chậm). Ping không đi qua tracer |
| `ufj_metrics_overflow_total` | counter | | Quan sát bị dồn vào series `other` vì một metric có label đã chạm giới hạn số series |
| `ufj_build_info` | gauge = 1 | `version`, `commit`, `game_data_sha256` | Bản đang chạy |
| `process_start_time_seconds`, `process_resident_memory_bytes`, `process_open_fds`, `process_max_fds`, `go_goroutines` | gauge | | Process (đọc `/proc/self`; không có `/proc` thì bỏ series). `process_start_time_seconds` là lúc đăng ký metrics khi khởi động |

Mọi khu vực có series `ufj_room_*` ngay từ lúc khởi động (players 0), trước khi phòng được tạo. Mọi counter mà `infrastructure/monitoring/alerts.yml` đếm bằng `increase()`/`rate()` đều có series từ lúc khởi động: một series chỉ xuất hiện ở sự kiện đầu tiên thì `increase()` không thấy sự kiện đó.

### Quy tắc label

Label chỉ lấy từ tập hữu hạn: `zone` (id trong dữ liệu game), `reason`/`cause` (enum), `route` (pattern của mux, không bao giờ là đường dẫn thô), `code` (danh sách cố định), và `version`/`commit`/`game_data_sha256` (một giá trị mỗi process). **Không bao giờ** dùng user id, player id, tên, IP, đường dẫn thô, catch id, User-Agent, origin. Mỗi metric có label tạo series khi dùng có giới hạn số series; vượt thì dồn vào series có mọi label là `other` và `ufj_metrics_overflow_total` tăng.

### Dòng log `room summary`

Mức Info, mỗi phòng tối đa một dòng mỗi 60 s (`session.Config.SummaryInterval`), đọc được cả khi không có Prometheus. Chỉ ghi khi trong cửa sổ có người trong phòng (`players > 0` lúc đóng cửa sổ), có tick vượt chu kỳ, hoặc số người khác lúc mở cửa sổ; phòng trống yên lặng thì không ghi.

```text
level=INFO msg="room summary" zone=freshwater_lake_01 players=8 capacity=8 ticks=1800 ticks_missed=0 busy_max_ms=0.207 overruns=0 catches_queued=0 catches_lost=0 angler_resets=0
```

`ticks` là số tick trong cửa sổ, `ticks_missed` = round(thời lượng cửa sổ / chu kỳ) − `ticks` (tick `time.Ticker` đã bỏ), `busy_max_ms` là thời gian bận lớn nhất của một tick (mọi lệnh xử lý kể từ tick trước cộng `room.step`, cùng định nghĩa với `ufj_room_tick_seconds`), `overruns` là số tick bận lâu hơn một chu kỳ. `catches_queued`, `catches_lost`, `angler_resets` là số **trong cửa sổ**, không phải tổng dồn (tổng dồn nằm ở `tick stats` mức Debug và ở metric).

## Mô hình session

- Mỗi khu vực trong dữ liệu game có nhiều nhất một session, tạo khi có người đầu tiên xin vào và tồn tại đến khi server tắt. Session chỉ nằm trong bộ nhớ.
- Mỗi session có đúng một goroutine. Goroutine này sở hữu toàn bộ trạng thái (người chơi, vị trí, hàng đợi input, số tick) và chạy vòng tick. Không có khóa nào bao quanh trạng thái session.
- Kết nối nói chuyện với session chỉ qua channel lệnh (join, move, ping, leave; đệm 256). Khi channel đầy, kết nối đang gửi phải chờ, tức là chỉ socket của nó bị dồn lại.
- Session gửi message ra qua hàng đợi có giới hạn của từng kết nối bằng thao tác gửi không chặn. Vòng tick không làm I/O mạng và không chạm database.
- Tick rate là hằng số `session.TickRateHz` (30), định nghĩa một chỗ và gửi cho client trong `Welcome.tick_rate_hz`.
- Id người chơi là `uint32` tăng dần trong một session, không dùng lại. Mỗi người đứng ở một điểm spawn riêng lấy từ dữ liệu game; điểm spawn được trả lại khi người đó rời đi.
- Sức chứa, hình dạng hồ, dải bờ đi được, điểm spawn và tốc độ đi, chạy đều đọc từ `zones.json`. Không có con số nào trong đó nằm trong code Go.
- Lúc khởi động server kiểm tra lại `zones.json` ở những chỗ an toàn phụ thuộc vào nó: bán kính, dải bờ, tốc độ phải dương; `runSpeedMs` không nhỏ hơn `walkSpeedMs` và không quá 12; đủ điểm spawn, không trùng, nằm trên vùng đi được; và quãng đường một tick ở tốc độ chạy không quá một phần mười bề rộng dải bờ lẫn đường kính nhỏ của hồ (để một bước không bao giờ nhảy qua mặt nước). Sai thì process thoát kèm thông báo.
- Với `LOG_LEVEL=debug`, mỗi session ghi một dòng `tick stats` mỗi 10 giây: khoảng cách giữa các tick và thời gian xử lý một tick (nhỏ nhất, trung bình, lớn nhất), số input bị bỏ, và các bộ đếm của hồ cá (cá bị trần từ chối, dấu hiệu bị cắt).

## Ghi số liệu playtest

Bộ ghi (`internal/playtest`) là công cụ cho buổi playtest, không phải analytics của bản phát hành. Nó điền các cột [server] của gói playtest (`docs/playtests/2026-12-17-release-playtest-pack.md` mục 5) bằng lệnh. Cách chạy trong buổi thử: gói mục 5.0 và checklist mục 3, 6.

- **Bật:** `PLAYTEST_RECORD_DIR=/đường/dẫn/tuyệt/đối` cùng `AUTH_COOKIE_SECURE=0` (ví dụ `PLAYTEST_RECORD_DIR=$PT/record make server`). Mỗi lần khởi động là một file mới; dòng đầu là header (revision và commit, hash và thư mục `game-data`, fixture, tick rate, đồng hồ ngày với `originUnixS` và các buổi, khu vực với loài, mồi, vùng, kỹ thuật), nên xóa thư mục dữ liệu fixture giữa các cấu hình không làm mất gì báo cáo cần. `make server`, `make server-short-day`, `make server-fixture` chạy `go run -buildvcs=true` với `-ldflags` của `make build`, nên header có revision và commit.
- **Ghi gì:** `room_start`, `join`, `leave`, `cast` (chỗ đứng, kỹ thuật, mồi), `cast_rejected`, `float_landed` (điểm rơi, vùng, khoảng cách tới bờ), `bite` (loài, cân, cửa sổ giật, lúc phao bắt đầu động, với cá lóc là lúc bắt đầu chìm), `strike` (pha, thời điểm trong cú cắn đúng như lúc server chấm), `result` (kết quả, loài, cân, thời gian kéo), `track` (5 s một lần mỗi người), `sign` (ai nhận được), `weather`, `dropped`. Mỗi sự kiện có giờ server, tick, khu vực, id phiên chơi (`game_sessions`), id người chơi trong phòng, id tài khoản và số thứ tự lượt ném. **Không** ghi tên hiển thị, tên đăng nhập, địa chỉ IP, cookie, mật khẩu, user agent.
- **Không ảnh hưởng game:** phòng gửi sự kiện vào hàng đợi 8192 không chặn; hàng đầy thì bỏ và đếm (file có dòng `dropped` ở chỗ thiếu, log WARN tối đa 10 s một lần); đĩa lỗi thì ghi ERROR một lần và bỏ phần còn lại. Bộ ghi không rút số ngẫu nhiên, không tạo id, không đổi frame nào gửi cho client: `TestPlaytestRecorderGolden` (golden câu phao giữ nguyên hash) và `TestPlaytestRecorderLeavesFramesAlone` (câu đáy; fixture cá lóc, kể cả loài giật trượt chỉ gửi cho chủ phao) so từng byte mọi frame khi bật và tắt. Tắt thì phòng không dựng sự kiện nào. Khi tắt server, file được đóng sau khi các phòng dừng và hàng đợi ghi cá đã xả, trước khi database đóng.

Người điều phối đánh dấu bằng `cmd/ptmark`. Giờ của dấu lấy từ máy chạy `ptmark`, nên chạy nó qua SSH vào máy chạy server (cùng đồng hồ), hoặc trên máy thứ hai đã kiểm NTP (`timedatectl` báo `System clock synchronized: yes` trên cả hai máy). **Không gõ `ptmark` trên máy của người chơi trong các phần thử mù** (3S C, D, G, CL phần 1): người chơi thấy dòng in lại, có tên loài.

```bash
go run ./cmd/ptmark -dir=$PT/record   # mỗi dòng một lệnh, ghi vào $PT/record/marks.jsonl
p N1 n1 B1-A K1  # phần B1-A, cấu hình K1, người N1 đăng nhập bằng tài khoản n1; N1 thành người hiện tại
g ti             # đoán loài ngay sau tín hiệu (id hoặc phần đầu duy nhất của id, ? = không biết)
G grass          # đoán loài sau fight
G grass B1-C#4   # như trên, nói rõ là lượt #4 của phần B1-C (cột # của bảng từng lượt), kể cả khi phần đó đã hết
G grass #4       # lượt #4 của phần đang chạy của người đó
f                # người chơi nói "cá" (B3 C)
o <câu nói>      # người chơi nói; h <gợi ý> người điều phối gợi ý; n <ghi chú>
@N2 f            # lệnh cho N2, người hiện tại vẫn là N1
e                # hết phần của người hiện tại
```

- **Gõ `p` trước khi người chơi đăng nhập**, và gõ lại `p` ở mỗi phần (tên phần như gói: B1-A, B1-B, B1-E, B1-C, B1-D, B1-F, B1-H1, B1-H2, B1-G, B3-A, B3-C, B3-B, B3-D, B2-1, B2-2, B2-3, B2-I, B4-G1, B4-G2). Sự kiện trước dấu `p` không thuộc phần nào; báo cáo cảnh báo kèm số lần và giờ.
- **Gõ `G` trước khi người chơi ném lại** khi có thể. Báo cáo gán `G` cho lượt có cú cắn bắt đầu trước dấu và kết thúc trong 60 s trước dấu (`-guess-fight-s`); khớp nhiều lượt thì bỏ qua lượt đã có `G`, rồi chọn lượt duy nhất có fight (lên bờ, đứt dây, sổng); không có hoặc có hơn một lượt fight thì không gán và cảnh báo. `g` gán cho cú cắn bắt đầu trong 20 s trước dấu (`-guess-signal-s`); hơn một cú thì không gán. Dấu không gán được thì gõ lại với `<phần>#<số lượt>`, gõ lúc nào cũng được, kể cả cuối ngày.
- Chỉ người đã có dấu `p` mới được nhắc tới (`@N9 …` của mã chưa có phần bị từ chối). Khởi động lại `ptmark` thì nó đọc lại người hiện tại (dấu `p` cuối) từ `marks.jsonl`.
- Loài lấy từ header của file server mới nhất trong thư mục. `ptmark` không nói chuyện với server hay database.
- Mỗi trạm một thư mục ghi (một server, một database); chạy `ptreport` riêng cho từng trạm với database của trạm đó.

Sau buổi chơi, `cmd/ptreport` dựng báo cáo markdown:

```bash
go run ./cmd/ptreport -dir=$PT/record -db="$PT_DB" [-parts=B1-C,B2-1] [-configs=K2] [-tables=summary,casts,guess,3s,bottom,cl,snakehead,t12d,period,crowd,bait,partc,notes,positions] [-mark-lag-s=1] [-utc] [-out=report.md]
```

- Ô "cá đầu tiên" của phần có dấu `p` trễ (người chơi đã vào hồ hoặc đã ném trước dấu) mang nhãn "⚠ dấu p trễ": thời gian có thể ngắn hơn thực tế.
- Database chỉ được đọc một lần, trong giao dịch chỉ đọc: `SELECT id::text, username FROM users WHERE username = ANY($1)` để đổi tên đăng nhập ở dấu `p` sang id tài khoản. Báo cáo chỉ in mã người chơi, không in id tài khoản hay tên đăng nhập.
- Mỗi sự kiện thuộc dấu `p` gần nhất trước nó của cùng tài khoản, qua nhiều file server. **Mọi bảng tính theo từng phần**; dòng "Tất cả" chỉ gộp những phần bảng đó nêu (ví dụ Q2 chỉ gộp B3-A, B3-B, B3-D). `-parts`, `-configs` lọc phần. Tên phần của các bảng theo kịch bản đổi được bằng `-names` (ví dụ `-names=cl-2=L,dn-q2=A+B`).
- Đầu báo cáo có định nghĩa (trúng, hụt, hai cách tính tỉ lệ trúng: TL-DN của DN 6.2 không tính mồi bị rỉa, TL-3S của 3S F, P5, P6 tính mồi bị rỉa là hụt; chờ; chuỗi chờ; gán dấu đoán) và cảnh báo chất lượng dữ liệu: sự kiện trước dấu `p` đầu tiên hay sau dấu `e`, người chơi đã ở trong hồ khi gõ `p`, dấu đoán không gán được hoặc khớp nhiều lượt, sự kiện bị bỏ, phần bị cắt bởi khởi động lại, tài khoản không có trong database, lượt không có kết quả, file bị cắt ở dòng cuối.
- Các bảng: bản build và cấu hình (gói 5.1: fixture, sha256 `game-data`, revision, `originUnixS`), các phần (ngày giờ, để tính khoảng cách B1 C → B2 phần 1), tổng hợp theo phần, từng lượt (chỗ đứng, điểm phao rơi, khoảng cách tới bờ, chờ, thu không cắn, dấu hiệu server gửi trước cắn, cân, số lượt # để gõ `#`), đoán loài theo phần, 3S A/B, câu đáy P1, P2, P4, P5 (kể cả giật khi không có cắn mỗi 10 phút), P6, cá lóc P-L1/P-L2/P-L3, cá lóc giật lúc nào (chỉ câu phao: trước khi chìm, lúc chìm, sau khi nổi lại, muộn; cú cá lóc ở câu đáy đếm riêng), T12d (lọc theo vùng phao rơi, có số lượt bị bỏ vì phao ngoài vùng; `-t12d-arc=200,219` lọc thêm theo chỗ đứng như CL phần 3), theo buổi × thời tiết với dòng Q2, đông người (chuỗi chờ theo người, phần trăm chuỗi quá 180 s, như `internal/fish/crowd_measure_test.go`; thêm thời gian không có phao trong chuỗi và số chuỗi có khoảng không phao quá 30 s, `-crowd-gap-s`, giả định), theo mồi, phần C (nguồn phụ), ghi chú, vị trí theo phút.
- **Phần C (DN Q5): nguồn chính là bộ đánh dấu DN 4.5 (`__dnmarks`, phím Insert, cùng đồng hồ với trang).** Dấu `f` gõ ở terminal chậm hơn lời người chơi so với vòng nhỏ chỉ hiện 1,25 s, nên bảng phần C của `ptreport` chỉ là nguồn phụ; `-mark-lag-s` lùi mọi dấu `f` một khoảng.
- **Bộ ghi lượt câu trên DevTools (`docs/playtests/2026-12-09-bite-logger.js`) vẫn phải dán** cho các cột [client]: inset và ngọn cần trong khung lúc giật, `heavyToStrikeMs` (keng → giật), FPS, tắt tiếng, góc nhìn. Server không biết những thứ đó.
- Cột chỉ người quan sát mới biết (người chơi có thấy dấu hiệu không, vì sao giật nhầm, câu trả lời mở, ai ngồi giữa ở G1) vẫn ghi tay.

## Công cụ thử `/ws`

`cmd/wsprobe` là client dòng lệnh để thử một server đang chạy; nó không nằm trong binary của server. Mặc định nó nối tới `ws://127.0.0.1:8080/ws`; server chạy ở địa chỉ khác thì thêm `-url ws://<SERVER_ADDR>/ws`, nếu không tải sẽ rơi vào bất kỳ thứ gì đang nghe cổng 8080.

```bash
cd services/server
go run ./cmd/wsprobe -scenario demo    # hai client, một người chạy xuống hồ, in vị trí
go run ./cmd/wsprobe -scenario full    # lấp đầy session rồi xem client thừa bị từ chối
go run ./cmd/wsprobe -scenario bad     # frame quá lớn và frame rác
go run ./cmd/wsprobe -scenario load -duration 10s   # đủ người, mỗi người gửi một input mỗi tick
go run ./cmd/wsprobe -scenario slow -duration 240s  # một client ngừng đọc, đo nhịp snapshot của client khỏe
go run ./cmd/wsprobe -scenario burst      # nghẽn 8 tick rồi gửi dồn; in độ trễ input theo từng tick
go run ./cmd/wsprobe -scenario iplimit    # mở kết nối cho tới khi bị giới hạn theo địa chỉ (429); mỗi socket một tài khoản probe vì mỗi tài khoản chỉ giữ được 2
go run ./cmd/wsprobe -scenario emptyidle  # đã join nhưng chỉ gửi message rỗng: bị đóng 4003 sau 30 giây
go run ./cmd/wsprobe -scenario names      # thử một loạt tên hiển thị
go run ./cmd/wsprobe -scenario fish -plan land,miss,break,lost   # chơi trọn từng lượt ném (chờ cá thật: 15-100 giây mỗi lượt)
go run ./cmd/wsprobe -scenario signs -duration 120s              # ai nhận được dấu hiệu mặt nước nào
go run ./cmd/wsprobe -scenario fish -anglers 8 -plan land -quiet # tám người cùng câu
go run ./cmd/wsprobe -scenario fishflood  # spam message câu cá: giới hạn drag mỗi tick và giới hạn tần suất
go run ./cmd/wsprobe -scenario fishburst  # "nhấn quay, 3 nấc drag, nhả" trong một loạt; rồi giật sau 4 ReelInput
go run ./cmd/wsprobe -scenario castspam -anglers 7 -duration 20s  # ném+thu dây mỗi tick; người đứng xem đếm frame
```

Kịch bản `fish` chỉ **phản ứng** với thứ một client nhìn thấy ở tick hiện tại, không nhìn trước được gì. Nó giật khi tư thế phao của tick đó thỏa một trong ba điều: phao nằm ngang (`float_tilt` từ 0,9); phao nghiêng và đang bị kéo xuống (`float_tilt` từ 0,3 và `float_dy` âm); phao chìm rõ (`float_dy` dưới −0,07 m). `-reaction N` thêm N tick trễ giữa lúc thấy và lúc giật. Khi fight với kế hoạch `land`, nó quay máy, nghỉ một phần ba giây mỗi khi `wearing`, và nới drag khi lực căng vượt 85% ngưỡng đứt. `miss` giật ngay lập tức; `break` siết drag tối đa và quay liên tục; `lost` không quay và nới hết drag.

Khi máy không có PostgreSQL, `cmd/server` mặc định không khởi động (thoát mã 1 ở bước migration). Để vẫn chạy được binary thật cho việc phát triển, đặt công tắc `DATABASE_OPTIONAL=1`:

```bash
DATABASE_URL='postgres://ufj:ufj_dev_password@127.0.0.1:5433/ufj?sslmode=disable' \
  DATABASE_OPTIONAL=1 SERVER_ADDR=127.0.0.1:8092 go run ./cmd/server
```

`DATABASE_URL` vẫn bắt buộc. Công tắc chỉ bỏ qua trường hợp **không ai trả lời ở tầng vận chuyển**: mọi lần quay số đều thất bại (bị từ chối kết nối, không phân giải được tên, hết thời gian khi đang quay số) và chưa từng có kết nối TCP nào tới database được thiết lập. Hễ đã có kết nối TCP thì mọi lỗi sau đó đều làm server thoát mã 1 dù công tắc đang bật: từ chối TLS, mọi lỗi xác thực, cổng không phải PostgreSQL, bên kia đóng kết nối giữa chừng, câu lệnh lỗi, migration lỗi, checksum lệch. Hệ quả: một cổng nhận kết nối TCP nhưng không trả lời gì (ví dụ proxy của Docker khi container đã treo) cũng bị coi là "có mặt nhưng sai".

## Migration

- File nằm ở `internal/store/migrations/`, tên dạng `NNNN_ten_ngan.sql` (bốn chữ số, chữ thường, gạch dưới), được nhúng vào binary.
- Số thứ tự phải liên tục từ 0001, không trùng, không nhảy cóc. Vi phạm thì server không khởi động.
- Mỗi migration chạy trong một transaction cùng với dòng ghi nhận vào bảng `schema_migrations`. Lỗi giữa chừng thì cả bước được rollback.
- Một advisory lock của PostgreSQL bảo đảm hai process khởi động cùng lúc không áp dụng cùng một bước.
- Migration đã áp dụng thì không sửa. Thay đổi schema bằng file mới có số kế tiếp. Chưa có migration lùi (down).
- Server từ chối chạy nếu database có migration mà binary không biết, tên đã ghi khác tên trong binary, hoặc nội dung file đã bị sửa sau khi áp dụng (so bằng SHA-256 lưu trong `schema_migrations.checksum`).
- File migration không được tự chứa `BEGIN`, `COMMIT`, `ROLLBACK` hay đổi `search_path`; runner chưa chặn các lệnh này.
- Không chạy các lệnh không thể nằm trong transaction (ví dụ `CREATE INDEX CONCURRENTLY`) bằng cơ chế này.

Migration `0001_init` tạo ba bảng MVP theo PLAN.md mục 9: `users`, `game_sessions`, `catch_records`. Thêm bảng phải qua `/decision`.

Xem schema hiện tại:

```bash
docker compose exec db psql -U ufj -d ufj -c '\dt' -c 'SELECT * FROM schema_migrations'
```

Xoá sạch database phát triển (mất toàn bộ dữ liệu): `docker compose down -v`.

## Test

```bash
cd services/server
gofmt -l .
go vet ./...
go test -race ./...                       # test tích hợp PostgreSQL bị bỏ qua
go test ./internal/fish -run TestMeasurements -v   # các mục tiêu đo của Fish AI; tự bỏ qua dưới -race nên phải chạy riêng
DATABASE_URL='postgres://ufj:ufj_dev_password@127.0.0.1:5433/ufj?sslmode=disable' \
  go test -race ./...                     # chạy thêm test tích hợp
```

Test tích hợp tạo một schema riêng tên `ufj_test_<ngẫu nhiên>` và xoá nó khi xong, nên không đụng tới các bảng trong schema `public`.

## Cấu trúc

```text
cmd/server/          điểm vào: cấu hình, dữ liệu game, migration, HTTP server, tắt êm
cmd/wsprobe/         công cụ thử /ws (không thuộc binary server)
internal/config/     đọc biến môi trường
internal/logging/    logger slog, request id trong context
internal/metrics/    số đo vận hành, định dạng text Prometheus (thư viện chuẩn)
internal/httpapi/    router, handler, middleware log, request id, metrics HTTP và recover
internal/gamedata/   nạp và kiểm tra zones.json, hình học vùng đi được
internal/world/      quy tắc di chuyển (hàm thuần, khớp movement.mjs)
internal/fishing/    mô hình câu cá (thuần): tín hiệu phao, giật, fight, Angler
internal/fish/       Fish AI (thuần): quần thể quanh mồi, để ý, tiếp cận, cắn, dấu hiệu mặt nước
internal/session/    room (trạng thái thuần), Session (goroutine tick), Manager, Peer
internal/wsapi/      endpoint /ws: giới hạn, origin, đọc ghi frame
internal/protocol/   code Go sinh từ .proto, không sửa tay
internal/store/      pool PostgreSQL, trình chạy migration, file SQL
```

Các package `auth`, `fish` trong PLAN.md mục 13 chưa được tạo; chúng thuộc các phase sau.
