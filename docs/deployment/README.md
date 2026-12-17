# Triển khai production

Tài liệu cho người dựng máy chạy game. Phạm vi Phase 7 (PLAN.md mục 15): một máy, nginx đứng trước, một service Go, một PostgreSQL. Chưa có CDN, object storage, CD (PLAN.md mục 8.1 "Sau MVP").

Trạng thái: cấu hình nginx đã chạy thử trên một máy với bản build client production và server thật (mục "Kiểm tra trên máy"). Chưa dựng trên máy thật có tên miền và TLS, nên khối TLS (`ufj-tls.conf.example`) chưa chạy lần nào.

## Thành phần

| Thành phần | Ở đâu | Ghi chú |
|---|---|---|
| nginx | `infrastructure/deployment/nginx/` | TLS, phục vụ client tĩnh, header bảo mật, proxy `/api/`, `/ws`, `/healthz`, `/readyz` sang server |
| Server Go | image từ `services/server/Dockerfile` | nghe ở loopback hoặc mạng riêng, không mở ra internet |
| Client | `apps/web-game/dist` (`make build`) | chỉ file tĩnh; không có server giả và `__ufjDebug` trong bản production |
| PostgreSQL 18 | ngoài phạm vi tài liệu này | sao lưu, quyền truy cập: chưa làm |

## File cấu hình nginx

- `ufj-site.conf`: các `location`, dùng chung cho production và kiểm tra trên máy. Cần ở khối `server` bên ngoài: `root`, biến `$ufj_hsts`, upstream tên `ufj_server`.
- `ufj-headers.conf`: header bảo mật. Mỗi `location` có `add_header` riêng phải `include` lại file này, vì nginx bỏ header của cấp ngoài khi cấp trong có `add_header`.
- `ufj-tls.conf.example`: khối `server` cho production (chuyển 80 sang 443, TLS, HSTS). Thay tên miền và đường dẫn chứng chỉ.
- `ufj-local-test.conf`: khối HTTP thường cho kiểm tra trên máy. Không dùng ở production.

Hai file `ufj-site.conf` và `ufj-headers.conf` đặt ở `/etc/nginx/ufj/`.

## Header và cache

| Đường dẫn | Cache-Control | Lý do |
|---|---|---|
| `/`, `/index.html` | `no-cache` | `index.html` trỏ tới chunk có hash; nút Reload sau khi lệch `game-data` phải lấy bản mới (`docs/design/phase-7-game-data-version.md` mục 13.2) |
| `/assets/*-xxxxxxxx.js`, `.css` | 1 năm, `immutable` | tên có hash nội dung |
| `/assets/*.glb`, `/env/*` | `no-cache` (ETag, trả 304) | tên giữ nguyên qua các bản phát hành |
| `/game-data.sha256` | `no-cache` | dùng khi phát hành |
| `/api/` | do server đặt | |

Header bảo mật (security review S6): CSP, `X-Content-Type-Options`, `Referrer-Policy: no-referrer`, `Permissions-Policy`, `Cross-Origin-Opener-Policy`, `frame-ancestors 'none'` (thay `X-Frame-Options`), HSTS chỉ trên TLS. HSTS bắt đầu với `max-age=86400`; tăng lên một năm khi HTTPS đã chắc chắn giữ, vì trình duyệt đã nhận HSTS thì không rút lại được.

### Kiểm tra CSP

CSP hiện tại không có `'unsafe-inline'` và `'unsafe-eval'`:

```
default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; media-src 'self' data: blob:; font-src 'self'; connect-src 'self'; worker-src 'self' blob:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'
```

Đã kiểm ngày 2026-12-15 với bản build production qua nginx và server thật (dữ liệu thật), trình duyệt headless trên máy dev:

| Trình duyệt | Kết quả |
|---|---|
| Chrome 155 (`smoke.mjs --no-debug-hook`) | SMOKE OK: vào phòng, đi bộ, không lỗi console, không request hỏng |
| Firefox 162 (Playwright) | vào hồ (Connected), WebGL2, không vi phạm CSP, không lỗi console |
| WebKit 27.2 (Playwright) | vào hồ, WebGL2, không vi phạm CSP; lỗi console duy nhất là 401 của `/api/v1/auth/me` trước khi đăng nhập (đúng thiết kế) |

Lần đầu WebKit báo "Refused to apply a stylesheet". Nguồn là thẻ `<style>` Playwright chèn khi chụp ảnh màn hình để ẩn con trỏ, không phải code của game: bỏ lệnh chụp ảnh thì lỗi mất, và không có code nào của trang tạo thẻ `<style>`.

Chưa kiểm: Safari thật trên macOS/iOS, Chrome Android, trình duyệt có tiện ích chặn quảng cáo. Khi nới CSP, chạy lại các lệnh ở mục "Kiểm tra trên máy" và ghi vào bảng này.

## Biến môi trường của server khi production

Danh sách đầy đủ ở `services/server/README.md`. Những biến phải đặt đúng ở production:

| Biến | Giá trị production |
|---|---|
| `DATABASE_URL` | PostgreSQL production; `sslmode` theo mạng giữa hai máy |
| `AUTH_TOKEN_KEY` | ≥ 32 byte ngẫu nhiên (`openssl rand -base64 48`), giữ ngoài repo; đổi khóa là đăng xuất mọi người |
| `AUTH_COOKIE_SECURE` | để mặc định (bật) |
| `WS_ALLOWED_ORIGINS` | đúng origin công khai, ví dụ `https://game.example.org` |
| `TRUSTED_PROXIES` | địa chỉ của nginx **nhìn từ server**. Binary chạy thẳng trên máy, nginx cùng máy: `127.0.0.1/32`. Server trong container, nginx trên máy gọi cổng đã publish: kết nối tới từ gateway của mạng Docker, không phải 127.0.0.1 (đo ngày 2026-12-16: `172.17.0.1` với mạng bridge mặc định, `172.24.0.1` với mạng compose `ufj_default` trên máy dev); đặt gateway của mạng mà container dùng (`docker network inspect <mạng> --format '{{(index .IPAM.Config 0).Gateway}}'`). Sai biến này thì mọi người chơi bị tính là một IP: năm lần đăng nhập sai của một người khóa tài khoản của người khác (security review S1). Server ghi WARN khi nhận `X-Forwarded-For` từ một địa chỉ không được tin; sau khi deploy, xem log có dòng đó không và trường `client` của dòng `http request` có phải địa chỉ người chơi không |
| `SERVER_ADDR` | loopback hoặc địa chỉ mạng riêng, không phải `0.0.0.0` trên máy có IP công khai |
| `GAME_DATA_EXPECTED_SHA256` | nội dung `apps/web-game/dist/game-data.sha256` của bản build client cùng phát hành (64 ký tự hex chữ thường). Server nạp dữ liệu có hash khác thì không khởi động, trước khi mở database; lỗi nêu cả hai hash. Xem mục "Phát hành" |
| `GAME_DATA_ALLOW_FIXTURE` | không đặt |
| `AUTH_ALLOW_DEV_KEY` | không đặt (chỉ dành cho máy dev; Makefile tự đặt) |

Các giới hạn `AUTH_*` và `WS_*` mà Makefile nâng lên chỉ dành cho máy dev; production dùng mặc định. Server ghi WARN khi một giới hạn lỏng hơn mặc định.

## Proxy và địa chỉ người chơi

nginx là proxy duy nhất: nó ghi đè `X-Forwarded-For` bằng `$remote_addr`, nên người chơi không giả được địa chỉ. Server chỉ đọc `X-Forwarded-For` khi kết nối đến từ một địa chỉ trong `TRUSTED_PROXIES`.

Nếu đặt thêm CDN hoặc load balancer trước nginx:

1. Đổi `X-Forwarded-For $remote_addr` thành `$proxy_add_x_forwarded_for` trong `ufj-site.conf`.
2. Cho nginx lấy địa chỉ thật bằng `real_ip` (chỉ tin dải địa chỉ của CDN), hoặc thêm dải đó vào `TRUSTED_PROXIES`.
3. CDN phải chuyển tiếp WebSocket và không cache `/api/`.

`Host` được chuyển nguyên (`proxy_set_header Host $host`). Server so `Origin` của POST và của `/ws` với `Host` hoặc với `WS_ALLOWED_ORIGINS`; proxy viết lại `Host` thì đăng nhập trả 403 (security review S7).

Giới hạn đã biết: người chơi sau CGNAT (mạng di động, trường học) dùng chung một địa chỉ và chung giới hạn theo IP; với IPv6, server gộp theo khối /48, nên các thuê bao di động cùng một /48 cũng chung giới hạn.

## `/readyz` và `/healthz`

- `/healthz`: server còn sống. Không chạm database.
- `/readyz`: server và database. Client gọi mỗi 5 giây để hiện trạng thái server, nên không chặn ở proxy được. Server giới hạn số lần hỏi database của `/readyz` (security review S5, xem `services/server/README.md`).

## Monitoring

Thiết kế: `docs/design/phase-7-monitoring.md`. Danh sách số đo, label và dòng log `room summary`: `services/server/README.md`, mục "Monitoring".

- Server mở `/metrics` (định dạng text của Prometheus) trên một cổng riêng, `METRICS_ADDR`; để trống là tắt. Trong container (cách duy nhất có cấu hình Prometheus sẵn, xem dưới): `METRICS_ADDR=:9464` và **không** publish cổng đó; nếu buộc phải publish thì chỉ `127.0.0.1:9464:9464`. Chạy thẳng trên máy với `METRICS_ADDR=127.0.0.1:9464` thì chỉ `curl` từ chính máy đó đọc được: Prometheus của profile `monitoring` chạy trong container và không tới được loopback của máy.
- nginx không proxy cổng này. `/metrics` trên cổng game trả 404, và qua nginx cũng 404 (`location /` chỉ phục vụ file có thật).
- Không có xác thực: nội dung chỉ là số đếm, hash `game-data` và commit, không có định danh người chơi hay IP.
- nginx gửi `X-Request-ID` (`$request_id`) sang server ở `/api/` và `/ws`; server ghi `request_id` vào log của request đó. Để nối với access log của nginx, thêm `$request_id` vào `log_format` ở khối `http`.
- Log có `user_id` và IP. Giữ số đo 15 ngày (PLAN.md mục 16, dòng "Monitoring", chốt 2026-12-17); thời gian giữ log: chưa chốt, chốt lúc deploy.

### Prometheus và Alertmanager

Cấu hình ở `infrastructure/monitoring/`: `prometheus.yml` (job `ufj`, scrape 15 s vào `server:9464`), `alerts.yml` (20 cảnh báo: 16 của thiết kế mục 2.7, thêm `DBQueryErrors`, `CatchWritesRetrying`, `AbuseCloses` và `Watchdog` sau review đối kháng; **mọi ngưỡng là giả định**, ghi `# assumed`), `alerts.test.yml` (test của từng cảnh báo), `alertmanager.yml.example`. Hai process này là công cụ vận hành, không nằm trên đường đi của request: server không gọi chúng, tắt chúng thì game vẫn chạy như cũ. Theo cách đọc bất biến 8 người dùng chốt 2026-12-17 (PLAN.md mục 16, dòng "Monitoring"), chúng không phải service của backend.

Chạy cùng server trong compose (profile `full`, server đã đặt `METRICS_ADDR=:9464` và không publish cổng đó):

```bash
docker compose --profile full --profile monitoring up -d
```

Image ghim theo digest trong `docker-compose.yml` (`prom/prometheus:v3.17.0`, `prom/alertmanager:v0.35.1`). Số đo giữ 15 ngày (chốt 2026-12-17, đổi bằng `PROMETHEUS_RETENTION`).

**Monitoring dùng được với cách chạy nào, hôm nay:**

| Cách chạy server | Prometheus của profile `monitoring` scrape được? | Ghi chú |
|---|---|---|
| Service `server` của compose (profile `full`) cùng profile `monitoring` | **Được**, đã chạy 2026-12-17: target `http://server:9464/metrics` `up`, 20 luật `ok`, Alertmanager nhận cảnh báo | Chạy trên máy dev với tên project riêng và cổng riêng (`docker compose -p ufjmon --env-file <file> --profile full --profile monitoring up -d --build`, file env đặt `SERVER_PORT`, `POSTGRES_PORT`, `PROMETHEUS_PORT`, `ALERTMANAGER_PORT`, `AUTH_TOKEN_KEY`, `WS_ALLOWED_ORIGINS`). Prometheus ghi TSDB vào volume với user `nobody`, không có lỗi trong log |
| Binary chạy thẳng trên máy (systemd, `make server`) | **Không.** `prometheus.yml` trỏ `server:9464`, và container không tới được `127.0.0.1` của máy | Chưa có cấu hình. Cần một trong hai: chạy Prometheus bằng `network_mode: host` và đổi target thành `127.0.0.1:9464`, hoặc cho server nghe ở địa chỉ gateway của mạng Docker và chặn cổng đó bằng firewall. Cả hai chưa viết, chưa kiểm |
| Server ở máy khác với Prometheus | Không có cấu hình | Ngoài thiết kế: cổng metrics không có xác thực, không được đi qua mạng ngoài |

Các lần chạy thật:

- Bước 6 (2026-12-16): Prometheus và Alertmanager trong hai container mạng host, tên `server` và `alertmanager` trỏ về 127.0.0.1, server chạy từ mã nguồn; `ServerDown` và `ServerRestarted` tới Alertmanager.
- Compose `full` + `monitoring` (2026-12-17, commit `f697c9c`, project `ufjmon` để không đụng database dev): `Watchdog` tới receiver `deadman`. Dừng container database của project đó: `ufj_db_up` về 0, `/readyz` trả 503, `DatabaseDown` tới Alertmanager sau 70 s (`for: 1m` cộng chu kỳ scrape và đánh giá), tự hết khi database chạy lại. Dừng container server: `ServerDown` sau 80 s; chạy lại: `ServerRestarted`. `/metrics` trên cổng game trả 404, cổng 9464 không mở ra máy. `rate(ufj_room_ticks_total[30s])` = 30. Không chạy được tải bằng wsprobe: đăng ký tài khoản thứ sáu bị 429 (giới hạn 5 lần mỗi giờ mỗi địa chỉ, compose không chuyển `AUTH_REGISTER_PER_HOUR`).

- Database chỉ đọc khi có cá lên bờ (2026-12-17): `CatchWritesRetrying` và `DBQueryErrors` tới Alertmanager sau khoảng 5 phút trong khi `DatabaseDown` im lặng; trả quyền ghi thì cá đang chờ được ghi hết và cảnh báo tự hết (`docs/design/phase-7-monitoring.md` mục 6.1).

Các cảnh báo còn lại (tick, HTTP, lạm dụng, fd, `CatchLost`) mới được kiểm bằng series tổng hợp (`alerts.test.yml`).

Hai giao diện chỉ nghe ở loopback của máy chủ: Prometheus `127.0.0.1:9090`, Alertmanager `127.0.0.1:9093` (đổi bằng `PROMETHEUS_PORT`, `ALERTMANAGER_PORT`). Không mở chúng qua nginx. Xem từ máy mình qua SSH tunnel:

```bash
ssh -N -L 9090:127.0.0.1:9090 -L 9093:127.0.0.1:9093 <người dùng>@<máy chủ>
# rồi mở http://127.0.0.1:9090 (Alerts, Graph) và http://127.0.0.1:9093
```

Kênh nhận cảnh báo **chưa chọn**. `alertmanager.yml.example` có một receiver `default` để trống: cảnh báo hiện trong giao diện Alertmanager và không gửi đi đâu. Cảnh báo `Watchdog` luôn bắn và đi theo route riêng tới receiver `deadman`, cũng để trống: nó phải tới một dịch vụ dead man's switch bên ngoài, dịch vụ đó báo khi **không** còn nhận được nhịp (Prometheus, Alertmanager hoặc cả máy đã chết). Dịch vụ nào: **chưa quyết**, cùng câu hỏi với uptime bên ngoài; cho tới khi có, monitoring chết thì không ai biết. Khi đã chọn kênh:

1. Chép `infrastructure/monitoring/alertmanager.yml.example` thành `infrastructure/monitoring/alertmanager.yml` (đã có trong `.gitignore`), bỏ comment **một** khối ví dụ (email, Telegram, Discord webhook).
2. Mật khẩu SMTP, token bot, URL webhook để trong file riêng (trường `*_file`), không viết vào file cấu hình. Mount thư mục chứa chúng chỉ đọc vào `/etc/alertmanager/secrets` (dòng comment ở service `alertmanager` trong `docker-compose.yml`); container chạy bằng user `nobody` nên file phải đọc được với user đó.
3. Khởi động lại với `ALERTMANAGER_CONFIG=./infrastructure/monitoring/alertmanager.yml docker compose --profile full --profile monitoring up -d`. File phải có thật: thiếu thì Docker tạo một thư mục cùng tên và Alertmanager không khởi động.

Sửa luật cảnh báo: sửa `alerts.yml`, chạy lại các lệnh kiểm bên dưới, rồi `docker compose restart prometheus`. Kiểm cấu hình (không cần server):

```bash
M=$PWD/infrastructure/monitoring
docker run --rm --entrypoint promtool -v "$M:/etc/ufj-monitoring:ro" -w /etc/ufj-monitoring prom/prometheus:v3.17.0 check config prometheus.yml
docker run --rm --entrypoint promtool -v "$M:/etc/ufj-monitoring:ro" -w /etc/ufj-monitoring prom/prometheus:v3.17.0 test rules alerts.test.yml
docker run --rm --entrypoint amtool -v "$M:/etc/ufj-monitoring:ro" prom/alertmanager:v0.35.1 check-config /etc/ufj-monitoring/alertmanager.yml.example
curl -s 127.0.0.1:9464/metrics | docker run --rm -i --entrypoint promtool prom/prometheus:v3.17.0 check metrics   # server chạy thẳng trên máy
```

Prometheus chạy cùng máy nên không báo được khi chính máy đó chết hoặc mất mạng. Cần một dịch vụ uptime bên ngoài gọi `https://<tên miền>/healthz`; dùng dịch vụ nào, hay không dùng: **chưa quyết**.

### Xoay vòng log

Các service `server`, `prometheus`, `alertmanager` trong `docker-compose.yml` dùng driver `json-file`, tối đa 5 file × 50 MB mỗi container (giả định). Service `db` để mặc định, vì đổi cấu hình log làm `make db-up` tạo lại container database trên máy dev; ở production nên đặt giới hạn log cho database theo cách nó được chạy. Server chạy ngoài Docker thì xoay vòng log theo cách chạy nó (journald, logrotate): chưa làm.

### Còn chờ người dùng chốt (lúc deploy)

Đã chốt 2026-12-17 (PLAN.md mục 16, dòng "Monitoring"): Prometheus và Alertmanager chạy cạnh server trong profile `monitoring`, không tính là service của backend theo bất biến 8; giữ số đo 15 ngày. Còn lại, theo PLAN.md mục 16.1 dòng "Monitoring khi deploy":

1. Kênh nhận cảnh báo.
2. Có dùng dịch vụ uptime bên ngoài gọi `/healthz` không, dịch vụ nào; dead man's switch nào nhận `Watchdog`.
3. Thời gian giữ log (log có `user_id` và IP).
4. Server chạy bằng compose hay systemd ở production.

## Phát hành

Client và server phải cùng một bản `game-data`: server từ chối client lệch hash (`docs/design/phase-7-game-data-version.md` mục 13.2).

1. Build client và image server từ cùng một commit.
2. Đặt `GAME_DATA_EXPECTED_SHA256` của server mới bằng nội dung `apps/web-game/dist/game-data.sha256` của bản build client vừa làm:
   ```bash
   GAME_DATA_EXPECTED_SHA256=$(cat apps/web-game/dist/game-data.sha256)
   ```
   Server khởi động với dữ liệu khác (image cũ, `GAME_DATA_DIR` trỏ nhầm) thì thoát mã 1 trước khi mở database, với lỗi `game data (GAME_DATA_DIR=...): hash <của server> differs from GAME_DATA_EXPECTED_SHA256=<của client>`, thay vì chạy và từ chối mọi người chơi. Gặp lỗi này thì build lại client và server từ cùng một commit; đừng sửa biến cho khớp với server.
3. Khởi động server mới, chờ `/readyz` trả `ok`.
4. So hash trước khi chuyển traffic (bước 2 đã buộc hai giá trị bằng nhau; bước này kiểm server đang trả lời đúng là server mới):
   ```bash
   curl -s https://game.example.org/api/v1/version | jq -r .gameDataSha256
   cat apps/web-game/dist/game-data.sha256
   ```
   Hai giá trị phải bằng nhau.
5. Chép `dist/` vào `root` của nginx (chép sang thư mục mới rồi đổi symlink, để không có lúc nửa cũ nửa mới), rồi `nginx -s reload`.

Người đang chơi với client cũ sẽ bị từ chối khi kết nối lại, thấy biểu ngữ và nút Reload.

## Kiểm tra trên máy

Kiểm cấu hình nginx với bản build production, không cần tên miền. Cổng 18101 và 18180 là ví dụ; chọn cổng trống.

```bash
make build
cd services/server && go build -o /tmp/ufj-server ./cmd/server && cd ../..
# Server với database dev, nghe ở 127.0.0.1:18101, khóa dev và các giới hạn production
# (smoke đăng nhập vài lần, nằm trong giới hạn)
SERVER_ADDR=127.0.0.1:18101 AUTH_COOKIE_SECURE=0 AUTH_ALLOW_DEV_KEY=1 \
  AUTH_TOKEN_KEY=dev-only-session-key-never-use-in-production-0123 \
  DATABASE_URL='postgres://ufj:ufj_dev_password@127.0.0.1:5433/ufj?sslmode=disable' \
  WS_ALLOWED_ORIGINS=http://127.0.0.1:18180,http://localhost:18180 \
  TRUSTED_PROXIES=127.0.0.1/32 /tmp/ufj-server
# Ở terminal khác: nginx trong Docker, mạng của máy
docker run --rm --name ufj-nginx-check --network host \
  -v $PWD/infrastructure/deployment/nginx/ufj-local-test.conf:/etc/nginx/conf.d/default.conf:ro \
  -v $PWD/infrastructure/deployment/nginx:/etc/nginx/ufj:ro \
  -v $PWD/apps/web-game/dist:/srv/ufj/web:ro nginx:alpine
# Kiểm
cd apps/web-game && node scripts/smoke.mjs http://127.0.0.1:18180/ --no-debug-hook
curl -sI http://127.0.0.1:18180/ | grep -i content-security
```

Server có thể cần thêm biến tùy bản (khóa dev, cờ dev); nếu nó từ chối khởi động thì log ghi rõ biến nào.

## Chưa làm

- Dựng trên máy thật có TLS và tên miền; khối `ufj-tls.conf.example` chưa chạy.
- Monitoring: kênh nhận cảnh báo, dịch vụ uptime bên ngoài và dead man's switch cho `Watchdog`, thời gian giữ log và cách chạy server ở production (chốt lúc deploy, PLAN.md mục 16.1 dòng "Monitoring khi deploy"). Cấu hình Prometheus cho server chạy thẳng trên máy (không qua compose): chưa có. Đã kiểm trên máy dev ngày 2026-12-16: promtool/amtool, và `prometheus.yml`, `alerts.yml`, `alertmanager.yml.example` thật trong hai container mạng host (tên `server`, `alertmanager` trỏ về 127.0.0.1) với server chạy từ mã nguồn: scrape được, tắt server thì `ServerDown` tới Alertmanager, bật lại thì `ServerRestarted`; các cảnh báo khác chỉ qua series tổng hợp. Chưa chạy chính profile `monitoring` cùng server trong compose (đường mạng `server:9464`, quyền volume cho user `nobody`), chưa chạy trên máy thật, chưa ngưỡng cảnh báo nào được đo.
- Sao lưu PostgreSQL, quyền tài khoản database.
- CD, CDN.
