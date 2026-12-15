# Review bảo mật trước phát hành (Phase 7)

- **Ngày:** 2026-12-15. Agent `adversarial-reviewer`, chỉ đọc. Phần join và hash game-data đang sửa lúc đó được xét theo bản đã commit (HEAD 9770975).
- **Phạm vi:** đăng nhập, phiên, HTTP, WebSocket, database, container, phía client (XSS, lưu trữ).
- **Kết luận:** 1 BLOCKER, 2 MAJOR, 4 MINOR, 6 NIT. Không thấy lỗi ở băm mật khẩu, chữ ký cookie, SQL, CSRF, XSS.
- **Trạng thái:** mở. Phần sửa đặt sau khi phần client của `docs/design/phase-7-game-data-version.md` xong, vì cả hai cùng chạm `wsapi`.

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
