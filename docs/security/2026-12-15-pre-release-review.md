# Review bảo mật trước phát hành (Phase 7)

- **Ngày:** 2026-12-15. Agent `adversarial-reviewer`, chỉ đọc. Phần join và hash game-data đang sửa lúc đó được xét theo bản đã commit (HEAD 9770975).
- **Phạm vi:** đăng nhập, phiên, HTTP, WebSocket, database, container, phía client (XSS, lưu trữ).
- **Kết luận:** 1 BLOCKER, 2 MAJOR, 4 MINOR, 6 NIT. Không thấy lỗi ở băm mật khẩu, chữ ký cookie, SQL, CSRF, XSS.
- **Trạng thái:** đang sửa. Phần server của S1, S2, S4, S5, S7, N1 đã có bản sửa (mục "Trạng thái sửa"), qua hai vòng review đối kháng (2026-12-16) và đã sửa các phát hiện của hai vòng đó (bản sửa của vòng thứ hai chưa qua review đối kháng, mới kiểm bằng test và một lần chạy server thật, xem cuối mục "Trạng thái sửa"); S6, N3 đã sửa ở phía proxy và client; N5 đã sửa; S3 chờ quyết định sản phẩm.

## Phát hiện

| # | Phát hiện | Mức | Phán quyết | Hướng xử lý |
|---|---|---|---|---|
| S1 | Sau reverse proxy, mọi giới hạn theo IP gộp thành một: 5 lần đăng nhập sai khóa tài khoản người khác 15 phút, cả server chỉ đăng ký được 5 tài khoản/giờ, 16 kết nối WebSocket. Bằng chứng: `httpapi/auth.go:177` `remoteIP` trả `RemoteAddr`; `wsapi/config.go` ghi "needs an explicit trusted-proxy setting, which does not exist yet"; test tạm của reviewer cho "victim login after 5 attacker failures … retry after 14m55s", "register #6 … retry after 1h0m0s". CGNAT (di động, trường học) cũng gặp | BLOCKER | Xác nhận | `TRUSTED_PROXIES` (CIDR): chỉ khi `RemoteAddr` thuộc danh sách mới đọc `X-Forwarded-For`, lấy địa chỉ phải nhất không phải proxy; dùng chung cho `httpapi` và `wsapi`; test với proxy giả. CGNAT ghi là giới hạn đã biết |
| S2 | Một tài khoản và 16 khối IPv6 /64 (một /60) giữ hết 128 kết nối bằng socket không gửi `JoinSession` (giữ 10 s, mở lại liên tục); người chơi khác nhận 503. `wsapi` gộp IPv6 theo /64, auth theo /48 | MAJOR | Xác nhận (test tạm: "128 of MaxConnections=128; next real player: ok=false status=503") | Tối đa 2 socket mỗi tài khoản (thứ ba 429); gộp IPv6 theo /48 như auth; giới hạn tần suất handshake theo tài khoản và IP; `MaxConnections` đọc từ cấu hình |
| S3 | Tám tài khoản giữ kín hồ duy nhất vô thời hạn: `maxPlayers` 8, một khu vực, mỗi khu vực một phòng; chỗ chỉ hết khi không có `PlayerMove` trong 300 s, nên bot gửi một `PlayerMove` vài phút một lần là đủ | MAJOR | Xác nhận. Cách sửa là quyết định sản phẩm | PLAN.md mục 16.1, dòng "Chỗ trong hồ bị chiếm giữ" |
| S4 | Khóa HMAC dev công khai được chấp nhận khi `AUTH_COOKIE_SECURE=0`; `.env.example` đặt hai giá trị cạnh nhau; Makefile nâng giới hạn brute-force 1000 lần | MINOR | Xác nhận | Từ chối khóa dev trừ khi có cờ dev tường minh hoặc địa chỉ nghe là loopback |
| S5 | Endpoint có cookie (`/me`, `/catches`, `/journal`), handshake WebSocket và `/readyz` chạm database mà không có giới hạn tần suất; pool pgx mặc định max(4, NumCPU) | MINOR | Xác nhận ở code; ngưỡng nghẽn chưa đo | Bucket theo tài khoản; `/readyz` chỉ cho mạng nội bộ (chặn ở proxy); đo khi load test |
| S6 | Không có header bảo mật cho trang (CSP, `frame-ancestors`, HSTS, Referrer-Policy) và chưa ai chịu trách nhiệm đặt; server không phục vụ file tĩnh | MINOR | Xác nhận | Tài liệu deploy quy định proxy đặt header; thử CSP với Babylon (`blob:`, worker) |
| S7 | `docker-compose.yml` không truyền `AUTH_TOKEN_KEY` nên service `server` không khởi động; khi không đặt `WS_ALLOWED_ORIGINS`, production vẫn cho `localhost:5173`; proxy viết lại `Host` thì đăng nhập trả 403 | MINOR | Xác nhận | `${AUTH_TOKEN_KEY:?}` trong compose; không có origin mặc định ở production; hướng dẫn proxy về `Host`, `Upgrade` |
| N1 | `/api/v1/version` trả `goVersion` | NIT | Xác nhận | Bỏ hoặc chỉ cho mạng nội bộ |
| N2 | `POST /register` trả 409 `username_taken`, dò được tên | NIT | Chấp nhận (thiết kế; 20 lần/giờ/IP, mỗi lần một lần băm) | Ghi lại |
| N3 | Tên hiển thị có chữ phải sang trái và dấu `–` giả được thông báo cá lên bờ | NIT | Xác nhận | Bọc tên bằng U+2068 … U+2069 hoặc `<bdi>` |
| N4 | Ping WebSocket không tính vào giới hạn tần suất | NIT | Đã ghi trong README | — |
| N5 | Base image Docker chưa ghim digest | NIT | Xác nhận | Ghim khi làm build Docker |
| N6 | Cookie chưa dùng tiền tố `__Host-` | NIT | Xác nhận | Cân nhắc khi deploy |

## Trạng thái sửa

Bản sửa phía server ngày 2026-12-15, sửa tiếp sau vòng review 2026-12-16 (bên dưới bảng). Test Go chạy với `-race`.

| # | Trạng thái | Sửa thế nào |
|---|---|---|
| S1 | Đã sửa (cấu hình container phải đúng, xem R4) | `TRUSTED_PROXIES` (CIDR, mặc định rỗng là không tin ai; không rộng hơn /8 với IPv4, /32 với IPv6). Gói `internal/clientip` dùng chung cho `httpapi` (bucket, đăng nhập, đăng ký) và `wsapi` (số kết nối, bắt tay): chỉ đọc `X-Forwarded-For` khi bên kết nối thuộc danh sách, lấy địa chỉ phải nhất không phải proxy, mục sai định dạng thì dừng ở địa chỉ tốt cuối cùng. Test proxy giả: nạn nhân không bị khóa, `X-Forwarded-For` giả từ bên không tin cậy bị bỏ qua, chuỗi nhiều proxy, IPv6. Danh sách in ra log lúc khởi động; `X-Forwarded-For` từ bên không tin cậy sinh WARN (mỗi địa chỉ IPv4 hay khối IPv6 /48 tối đa một lần một giờ, cả process tối đa 10 dòng một phút). CGNAT và việc gộp IPv6 theo /48 ghi là giới hạn đã biết trong README của server |
| S2 | Đã sửa | Tối đa 2 socket mỗi tài khoản (`WS_MAX_CONNS_PER_ACCOUNT`), cái thứ ba nhận 429 trước khi nâng cấp; `wsapi` gộp IPv6 theo /48; bucket bắt tay theo địa chỉ (2/s, burst 30) và theo tài khoản (0,5/s, burst 10), giả định chưa đo; `WS_MAX_CONNECTIONS` đọc từ cấu hình (mặc định 128) |
| S3 | Mở | Quyết định sản phẩm, PLAN.md mục 16.1 |
| S4 | Đã sửa | Khóa dev công khai chỉ được nhận khi `AUTH_COOKIE_SECURE=0` **và** `AUTH_ALLOW_DEV_KEY=1`; không còn ngoại lệ loopback (R1). `Makefile` chỉ đặt khóa dev, cờ này, `SERVER_ADDR=127.0.0.1:8080` và các giới hạn nâng 1000 lần trên dòng lệnh của ba target server, không `export` cho cả file; server ghi WARN khi giới hạn lỏng hơn mặc định (cả khi không có database) hoặc khi dùng khóa dev. `.env.example` để trống `AUTH_TOKEN_KEY` kèm lệnh sinh khóa |
| S5 | Đã sửa (ngưỡng chưa đo) | Bucket theo cookie phiên, tức tài khoản và epoch của cookie (1/s, burst 30, giả định), cho `/auth/me`, `/me/catches`, `/me/journal` và một bucket riêng cho `/auth/logout` (R2), kiểm sau chữ ký cookie và trước database; cookie có epoch mà process biết đã bị thu hồi nhận 401 không chạm database (R3). Bắt tay WebSocket có bucket theo tài khoản tại epoch của cookie (S2). `/readyz` vẫn mở cho trình duyệt (client hỏi 5 giây một lần để báo "database không có") nên không chặn ở proxy: server giữ kết quả ping 1 giây, request đồng thời dùng chung một lần ping. Ngưỡng nghẽn pool vẫn cần load test |
| S7 | Đã sửa | Compose truyền `AUTH_TOKEN_KEY`, `WS_ALLOWED_ORIGINS`, `TRUSTED_PROXIES`. Không dùng `${AUTH_TOKEN_KEY:?}` vì Compose kiểm biến bắt buộc của cả service có profile đang tắt, làm `make db-up` hỏng khi chưa đặt khóa; thay vào đó server từ chối khởi động khi thiếu. Cookie Secure (triển khai) thì `WS_ALLOWED_ORIGINS` không có mặc định và server không khởi động khi thiếu. Hướng dẫn proxy về `Host`, `Upgrade` thuộc tài liệu deploy |
| N1 | Đã sửa | `/api/v1/version` bỏ `goVersion`, thêm `commit`; client không còn đòi `goVersion` |
| S6 | Đã sửa (chưa chạy trên máy có TLS) | Cấu hình nginx `infrastructure/deployment/nginx/` đặt CSP không có `'unsafe-inline'`/`'unsafe-eval'`, `frame-ancestors 'none'`, `nosniff`, `Referrer-Policy`, `Permissions-Policy`, COOP, HSTS chỉ trên TLS. CSP đã kiểm với bản build production qua nginx trên Chrome, Firefox, WebKit headless (`docs/deployment/README.md`, mục "Kiểm tra CSP") |
| N3 | Đã sửa | Client bọc tên trong thông báo cá lên bờ bằng U+2068 … U+2069 (`remoteActivity.ts`, `isolateName`) |
| N5 | Đã sửa (2026-12-16) | Hai base image trong `services/server/Dockerfile` ghim theo digest (`golang:1.27-alpine@sha256:116c17d8…`, `distroless/static-debian12:nonroot@sha256:afa5c872…`); image build lại và chạy sau nginx, xem `docs/ARCHITECTURE.md`. `VERSION`, `COMMIT` là build arg, `phase` là "7" |

### Vòng review đối kháng 2026-12-16

Review bản sửa trên (chưa commit). Không có BLOCKER; bốn MAJOR, đã sửa:

| # | Phát hiện | Sửa |
|---|---|---|
| R1 | Khóa dev được nhận khi `SERVER_ADDR` là loopback, mà production sau nginx cùng máy cũng nghe ở `127.0.0.1`; `.env.example` đặt khóa dev, cookie không Secure và `127.0.0.1:8080` cạnh nhau | Chỉ nhận khóa dev khi có `AUTH_ALLOW_DEV_KEY=1`; `.env.example` để trống khóa |
| R2 | `POST /auth/logout` không có giới hạn; cookie đã thu hồi (chữ ký còn hạn 30 ngày) gọi mỗi lần là một `UserByID` | Logout có bucket riêng theo cookie phiên; mọi phản hồi vẫn xóa cookie; client đã xử lý 429 của logout |
| R3 | Bucket theo tài khoản bị tiêu trước khi kiểm epoch: người giữ cookie cũ đã đăng xuất làm chủ tài khoản nhận 429 ở `/me`, `/me/journal` và bắt tay `/ws` (tái hiện trên server thật) | Bucket khóa theo (tài khoản, epoch); epoch dưới `MinEpoch` trong bộ nhớ bị từ chối trước khi tiêu token; ở bắt tay `/ws`, bucket tài khoản đứng trước bucket địa chỉ nên cookie cũ hết token không tiêu tiếp token của địa chỉ. Test: cookie cũ flood rồi cookie mới vẫn 200 và 101; số truy vấn của cookie cũ bị chặn ở burst của nó |
| R4 | Container sau nginx trên máy host: request tới cổng publish ở `127.0.0.1` đi vào từ gateway của mạng Docker (đo được `172.17.0.1`), nên `TRUSTED_PROXIES=127.0.0.1/32` lặng lẽ bỏ qua `X-Forwarded-For` và mọi người chơi thành một địa chỉ (S1 quay lại) | Server ghi WARN khi `X-Forwarded-For` đến từ bên không tin cậy, nêu địa chỉ đó và `TRUSTED_PROXIES`; README của server hướng dẫn tin gateway của mạng Docker (`docker network inspect`) |

MINOR/NIT của vòng này cũng đã sửa: hướng dẫn nginx ghi đè `X-Forwarded-For` khi là proxy duy nhất; dòng cũ trong README của server; target dev mặc định nghe ở `127.0.0.1:8080`; gộp IPv6 theo /48 ghi là giới hạn đã biết; bucket địa chỉ của bắt tay `/ws` chỉ tiêu khi chữ ký cookie hợp lệ; `TRUSTED_PROXIES` từ chối prefix rộng hơn /8 (IPv4), /16 (IPv6); cảnh báo giới hạn lỏng chạy cả khi không có database và có `WS_MAX_CONNS_PER_IP`; cách truyền `COMMIT` khi build image; bảng lỗi và thứ tự bắt tay trong `docs/design/phase-4-multiplayer.md`.

### Vòng review đối kháng thứ hai (2026-12-16)

Review bản sửa R1–R4. R1, R2 đứng vững trong một process; không có BLOCKER.

| # | Mức | Phát hiện | Sửa |
|---|---|---|---|
| R5 | MAJOR | Bucket theo epoch (R3) mà không ghi nhớ sau khi khởi động lại: mỗi cookie cũ thu được (đăng nhập, đăng xuất lặp lại) có bucket riêng, nên không còn giới hạn theo tài khoản (test của reviewer: 20 cookie cũ của một tài khoản, cùng địa chỉ, cùng lúc: 1200 lần `UserByID`) | `LoadUser` thấy epoch trong database mới hơn cookie thì nâng epoch tối thiểu trong bộ nhớ (`Revoker.RaiseMinEpoch`, không đóng kết nối); mọi cookie cũ hơn sau đó bị từ chối trong bộ nhớ. Test: 20 cookie cũ × 40 request sau khi khởi động lại tốn đúng 1 lần tra; 5 epoch cũ × 10 bắt tay `/ws` tốn 1 lần tra; phiên đang sống vẫn 200/101 |
| R6 | MINOR | `acquire` tính socket của tài khoản trước `LoadUser`: hai bắt tay bằng cookie cũ đang chờ tra cứu làm chủ tài khoản nhận 429 | Socket chỉ được tính cho tài khoản lúc đăng ký (sau khi database xác nhận epoch); `acquire` chỉ kiểm sớm. Test với tra cứu chậm 500 ms: chủ tài khoản vẫn mở được hai socket |
| R7 | MINOR | WARN về `X-Forwarded-For` không tin cậy giới hạn theo từng địa chỉ /128: một máy IPv6 xoay địa chỉ trong /64 sinh một dòng mỗi request | Gộp theo khối như mọi giới hạn khác (IPv4, IPv6 /48; một hàm `clientip.Block` dùng chung cho `auth`, `wsapi`, `clientip`) và trần 10 dòng mỗi phút cho cả process, số bị giữ lại báo ở dòng kế tiếp |
| R8 | MINOR | `.env.example` có `AUTH_TOKEN_KEY=` rỗng; sau `set -a; . ./.env` biến rỗng mà vẫn "được đặt" vượt qua `?=` của Makefile và server từ chối khởi động | Dòng đó để dạng chú thích; Makefile coi giá trị rỗng là chưa đặt cho mọi biến dev |
| R9 | NIT | Prefix IPv6 tối thiểu /16 quá rộng (`2001::/16`, `2002::/16`) | Nâng lên /32 |

Phía client (2026-12-16): 429 ở `/auth/me` lúc tải trang trước đây hiện "Cannot reach the server."; nay hiện "Too many requests for this account. Checking again in N s." và tự hỏi lại sau `Retry-After` (`apps/web-game/src/app/accountCheck.ts`). Đã chạy trên trình duyệt với bucket tài khoản thu nhỏ (burst 3): trang hiện câu đó ở giây 1,3 rồi tự vào game ở giây 6,1.

Kiểm chứng bản sửa R5–R9 trên server thật (2026-12-16, giới hạn production, khóa dev qua cờ): tài khoản `sec01` đăng nhập rồi đăng xuất 5 lần (5 cookie cũ), đăng nhập lần thứ 6 (cookie sống), **khởi động lại server**, rồi mỗi cookie cũ gửi 20 lần `/auth/me`, 20 lần logout, 20 lần bắt tay `/ws`: 200 × 401 (HTTP) và 100 × 401 (`/ws`), không có 429. Sau đó cookie sống: `/auth/me` 200, `/me/journal` 200, hai lần bắt tay 101, logout 204. Chưa có vòng review đối kháng thứ ba cho bản sửa R5–R9.

## Đã công kích mà đứng vững

- Mật khẩu: argon2id m=19 MiB, t=2, p=1, salt 16 byte; so sánh hằng thời gian; tên không tồn tại vẫn băm giả; tối đa 4 lần băm đồng thời.
- Token: HMAC-SHA256 có chuỗi ngữ cảnh, `hmac.Equal`, khóa ≥ 32 byte, hạn 30 ngày, `session_epoch` thu hồi; race đăng xuất với handshake đã chặn.
- Cookie: HttpOnly, SameSite=Strict, Secure mặc định, host-only.
- CSRF/CORS: POST bắt buộc JSON; kiểm Origin, từ chối `Origin: null`; không có header CORS.
- Đầu vào: body JSON ≤ 4 KiB, không trường lạ; frame WebSocket ≤ 1024 byte, 60/s burst 120; NaN/Inf bị chặn; khu vực lạ bị từ chối trước khi tạo phòng.
- SQL tham số hóa toàn bộ, có CHECK làm lớp cuối.
- Tên hiển thị: NFC, 1–20 code point, chặn ký tự điều khiển, ký tự định dạng, ký tự vô hình.
- Client: không `innerHTML`/`dangerouslySetInnerHTML`/`eval`; tên người khác vẽ bằng `fillText` hoặc text node; localStorage chỉ có cài đặt.
- Timeout HTTP chống Slowloris; WebSocket có join timeout và idle timeout.
- Log không in mật khẩu, cookie, hash; lỗi `DATABASE_URL` không in lại URL.
- Container distroless `nonroot`, binary tĩnh; database trong compose chỉ bind 127.0.0.1.
- Không có pprof hay expvar.

## Chưa kiểm

- Lỗ hổng dependency (Go, npm): máy không có `govulncheck`, `npm audit` cần mạng.
- Ngưỡng nghẽn pool database: cần load test.
- Hành vi sau nginx thật, CSP với Babylon: chưa có cấu hình proxy.
- Phần join và hash game-data mới (trường `JoinSession.game_data_sha256` là đầu vào không tin được): review lại khi phần client xong.
