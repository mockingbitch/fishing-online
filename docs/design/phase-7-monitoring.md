# Thiết kế monitoring cho server Go (Phase 7)

- **Ngày:** 2026-12-15. Agent `game-architect`, chỉ đọc.
- **Trạng thái:** bước 1–4 (mục 9) đã implement (endpoint `/metrics`, dòng `room summary`, request id; tên metric thật ở `services/server/README.md`, mục "Monitoring"). Bước 5 đã viết ngày 2026-12-16: `infrastructure/monitoring/` (`prometheus.yml`, `alerts.yml` với 16 cảnh báo của mục 2.7 và mọi ngưỡng `# assumed`, `alerts.test.yml`, `alertmanager.yml.example` với receiver để trống), profile compose `monitoring` (image ghim digest, giao diện chỉ ở 127.0.0.1), xoay vòng log json-file 50m × 5 (giả định); cách chạy ở `docs/deployment/README.md`, mục "Monitoring". Bước 6 (kiểm chứng) đã chạy 2026-12-16, cả 12 dòng ĐẠT (mục 6.1). Bước 7 (review đối kháng) đã chạy; các phát hiện được xác nhận đã sửa ngày 2026-12-16: thời gian bận của tick gồm cả lệnh xử lý giữa hai tick (mục 2.2, 4); series counter có label các cảnh báo đọc được tạo sẵn bằng 0 lúc khởi động; `HTTP5xx` chỉ tính route tài khoản; `GameDataMismatch` không bắn vì một lần deploy; `FDsHigh` so với `WS_MAX_CONNECTIONS` thay vì `process_max_fds`; thêm `DBQueryErrors`, `CatchWritesRetrying`, `AbuseCloses`, `Watchdog` (20 cảnh báo); mô tả cảnh báo không còn bảo đặt `LOG_LEVEL=debug`; tên người dùng đã có không còn tính là lỗi truy vấn; số cá Submit từ chối được ghi rõ là nằm trong cả hai counter (mục 2.2). Bước 8 chưa làm. Bước 7 (review đối kháng) xong 2026-12-17, các phát hiện đã sửa. Bước 8 xong 2026-12-17: người dùng chốt cách đọc bất biến 8 và giữ số đo 15 ngày (PLAN.md mục 16, dòng "Monitoring"). Còn mở tới lúc deploy (PLAN.md mục 16.1, dòng "Monitoring khi deploy"): kênh nhận cảnh báo, dịch vụ bên ngoài cho `/healthz` và `Watchdog`, thời gian giữ log, cách chạy server ở production.
- **Đã xử lý sau khi viết:** mâu thuẫn `/readyz` ở mục 7 đã sửa trong `ufj-site.conf` (2026-12-15): `/readyz` mở cho trình duyệt, server tự giới hạn số lần hỏi database.

## 1. Phán quyết

Làm được trong Phase 7. Monitoring nằm trong danh sách "hạ tầng trước" (PLAN.md mục 15 Phase 7, mục 16 dòng "Thứ tự Phase 7", mục 8.1 "Sau MVP, khi chuẩn bị phát hành"). Không đổi protocol, không đổi schema database, không đổi simulation, không có gì chạy trên client. Một kỹ sư làm trong khoảng 1,5 ngày.

Thiết kế chỉ phục vụ việc vận hành. Các chỉ số hành vi người chơi (cá theo loài, thời gian câu) thuộc hạng mục "Analytics" và không làm ở đây.

## 2. Thiết kế

### 2.1 Phân chia

| Thành phần | Chạy ở đâu | Ghi chú |
|---|---|---|
| Ghi số đo (atomic counter, histogram) | Server Go, ngay trong `session`, `wsapi`, `httpapi`, `store` | Gói mới `internal/metrics`, chỉ dùng thư viện chuẩn |
| `GET /metrics` (định dạng text của Prometheus 0.0.4) | Server Go, **trên một listener riêng** `METRICS_ADDR` | Mặc định tắt. nginx không bao giờ proxy tới đây |
| Scrape, lưu, luật cảnh báo | Process Prometheus trên cùng máy (profile compose `monitoring`) | Đây là công cụ vận hành, không phải backend |
| Gửi cảnh báo | Process Alertmanager | Kênh nhận (email, Telegram, Discord…) do người dùng chọn |
| Kiểm tra máy còn sống từ bên ngoài | Dịch vụ uptime bên ngoài gọi `https://<domain>/healthz` | Người dùng chọn. Prometheus chạy cùng máy nên không báo được khi chính máy đó chết |
| Client | Không có gì | |
| Protocol, database | Không đổi | |

### 2.2 Tín hiệu cần đo

Mọi tên có tiền tố `ufj_`, trừ các chỉ số process theo tên chuẩn để quen tay khi dùng dashboard. Label chỉ được lấy từ tập hữu hạn ghi ở cột "Label".

| Metric | Kiểu | Label | Người chơi cảm thấy gì, hoặc người vận hành làm gì |
|---|---|---|---|
| `ufj_room_tick_seconds` | histogram; bucket 0.0005, 0.001, 0.002, 0.004, 0.008, 0.016, 0.033333, 0.066667 | `zone` | Thời gian bận của goroutine phòng trong một chu kỳ tick: mọi lệnh nó xử lý kể từ tick trước (lệnh nhận khi đang chờ tick, cộng dồn vào tick kế tiếp, và lệnh còn trong hàng lúc tick tới) cộng với `room.step`. Khi vượt 33,3 ms, tick bị trễ và người chơi thấy giật, phao và cú cắn đến muộn. `busy_max_ms` và `overruns` của `room summary` dùng cùng số này; `work_*` của `tick stats` chỉ đo `room.step` |
| `ufj_room_ticks_total` | counter | `zone` | `time.Ticker` bỏ tick khi bên nhận chậm, nên khi rate < 30/s thì thời gian trong game chạy chậm lại. Đây là tín hiệu quá tải rõ nhất, gồm cả trường hợp argon2 hay GC tranh CPU |
| `ufj_room_players` | gauge | `zone` | Số chỗ đang bị giữ, kể cả chỗ của người mất kết nối |
| `ufj_room_capacity` | gauge (hằng) | `zone` | `maxPlayers` của khu vực. Khi `players == capacity` kéo dài và có từ chối `session_full`, đó là hồ đầy hoặc bị chiếm chỗ (S3, PLAN.md mục 16.1) |
| `ufj_room_angler_resets_total` | counter | `zone` | Lượt câu bị đặt lại vì trạng thái không hữu hạn (`fishResets`). Người chơi mất lượt câu mà không có kết quả. Đây là bug, cần xem log |
| `ufj_room_catches_lost_total` | counter | `zone` | Cá đã lên bờ mà không vào hàng ghi (`catchesLost`). Người chơi mất cá vĩnh viễn. Gồm cả bản ghi `Submit` từ chối, mà `dropped{cause=queue_full\|closed}` cũng đếm: một con cá mất được đếm ở cả hai, không cộng hai metric. Giữ như vậy để dòng `room summary` vẫn đủ khi không có Prometheus; cảnh báo `CatchLost` là `or` của hai phép `> 0` nên đúng trong mọi trường hợp |
| `ufj_catch_writer_queue_depth` | gauge | — | Số cá đang chờ ghi. Hàng tăng dần nghĩa là database chậm |
| `ufj_catch_writer_retries_total` | counter | — | Database chập chờn, báo trước khi có mất mát. Lỗi tạm thời (`08`, `25006` read-only, `53xxx` đĩa đầy hay quá nhiều kết nối) được thử lại mãi trong khi ping vẫn được, nên đây là tín hiệu duy nhất (`CatchWritesRetrying`) |
| `ufj_catch_writer_dropped_total` | counter | `cause` = `queue_full`, `closed`, `rejected`, `retries_exhausted`, `shutdown` | Cá đã lên bờ nhưng không được ghi, sổ cá thiếu con đó |
| `ufj_ws_connections` / `ufj_ws_max_connections` | gauge | — | Khi gần chạm `MaxConnections`, người mới nhận 503 |
| `ufj_ws_join_rejected_total` | counter | `reason` = tên enum `JoinRejected.Reason` bỏ `REASON_` và viết thường (`game_data_mismatch`, `session_full`, `protocol_version`, `already_playing`…). Mọi giá trị của enum có series bằng 0 từ lúc khởi động | Tăng vọt `game_data_mismatch` sau một lần deploy nghĩa là client cũ còn trong cache hoặc client và server lệch phiên bản. `session_full` cho biết sức chứa không đủ hoặc có người chiếm chỗ |
| `ufj_ws_closed_total` | counter | `reason` = `CloseReason.String()` (`gone`, `slow_consumer`, `idle_timeout`, `rate_limited`, `malformed_message`, `seat_released`, `replaced`…). Mọi giá trị (`session.CloseReasons()`) có series bằng 0 từ lúc khởi động | `slow_consumer` cho biết băng thông hoặc mạng có vấn đề. `rate_limited` hay `malformed_message` là client sửa đổi hoặc bị tấn công |
| `ufj_http_requests_total` | counter | `route` = `r.Pattern` của mux (tập đăng ký cố định; không khớp thì `"/"`), `code` lấy từ danh sách cố định, ngoài danh sách thì `other`. Tạo sẵn bằng 0: `500`, `503` trên sáu route tài khoản, `429` trên login và register | Lượng 5xx. Số 429 trên `/api/v1/auth/login` và `/register` cho biết bị dò mật khẩu, **hoặc `TRUSTED_PROXIES` sai làm mọi người chung một IP** (tái phát S1). Handshake `/ws` bị từ chối hiện ra ở đây (403, 429, 503), chi tiết nằm trong log |
| `ufj_http_request_duration_seconds` | histogram; bucket 0.005, 0.025, 0.1, 0.25, 0.5, 1, 2.5, 5 | `route` (bỏ `/ws`, vì thời lượng của nó là cả đời kết nối) | Đăng nhập chậm vì argon2 hoặc database |
| `ufj_db_up` | gauge, ping lúc scrape với timeout 2 s | — | Khi bằng 0, không đăng nhập được và cá dồn vào hàng ghi |
| `ufj_db_pool_max_conns`, `ufj_db_pool_acquired_conns` | gauge (`pgxpool.Stat`) | — | Pool bão hòa (S5: pool mặc định max(4, NumCPU)) |
| `ufj_db_pool_empty_acquire_total`, `ufj_db_pool_empty_acquire_wait_seconds_total` | counter | — | Số lần và tổng thời gian request phải chờ để có kết nối |
| `ufj_db_query_errors_total` | counter (`pgx.QueryTracer`, không tính `context.Canceled`, `ErrNoRows` và vi phạm unique `users_username_key` của tên đã có) | — | Lỗi truy vấn ở bất kỳ đâu, kể cả trong `auth`, mà không phải sửa `auth` |
| `process_start_time_seconds` | gauge | — | Phát hiện server crash rồi khởi động lại. Panic trong goroutine phòng làm chết process (không có `recover`, và điều này đúng) |
| `process_resident_memory_bytes`, `process_open_fds`, `process_max_fds`, `go_goroutines` | gauge | — | Có nguy cơ bị OOM, rò file descriptor, hoặc rò goroutine. `process_max_fds` gần như vô dụng cho cảnh báo: Go ≥ 1.19 nâng giới hạn mềm `RLIMIT_NOFILE` lên giới hạn cứng lúc khởi động (cỡ 524288) |
| `ufj_build_info` | gauge = 1 | `version`, `commit`, `game_data_sha256` (cố định trong một process) | Xác nhận bản nào đang chạy sau deploy |

Những thứ đã bỏ vì không ai hành động theo chúng: input bị bỏ hay bị xả, trần của hồ cá, dấu hiệu bị cắt, `clockResyncs` (đã thể hiện qua tốc độ tick), số lần nạp sổ cá, thời lượng kết nối, loài cá, GC pause (đã thể hiện qua histogram tick). Các số này vẫn có trong dòng log `tick stats` ở mức debug.

Ước tính khoảng 250 series với một khu vực thật. Phần lớn là histogram HTTP, cỡ 9 route × 11 series.

### 2.3 Gói `internal/metrics` (tự viết, không thêm dependency)

So sánh `client_golang` v1.25.0 với tự viết (go.mod của `client_golang` đã kiểm trong module cache):

| | `client_golang` | Tự viết |
|---|---|---|
| Dependency | Kéo thêm `client_model`, `common`, `procfs`, `beorn7/perks`, `xxhash`, `klauspost/compress`, `json-iterator`, `goautoneg`…, và nâng `golang.org/x/sys`. Repo hiện có 5 dependency trực tiếp và chọn `coder/websocket` vì nó "không kéo thêm dependency" | Không thêm gì |
| Đúng định dạng | Đã được kiểm chứng rộng rãi | Phải test. Kiểm bằng `promtool check metrics` (mục 6) |
| Khối lượng | 0 dòng | Khoảng 250 dòng cộng test |
| Kiểm soát label | Phải giữ bằng kỷ luật | Bắt buộc trong code: vec có `maxSeries`, vượt thì dồn vào series `other` |

**Chọn tự viết.** Chỉ có ba kiểu (counter, gauge qua hàm, histogram thời gian) và khoảng 25 tên metric. Chuyển sang `client_golang` khi cần summary, native histogram, hoặc vượt khoảng 40 tên.

```go
package metrics // services/server/internal/metrics

type Label struct{ Name, Value string }

type Registry struct{ /* mu; families theo thứ tự đăng ký */ }
func NewRegistry() *Registry
// Đăng ký trùng tên thì panic: đó là lỗi lập trình lúc khởi động.
func (r *Registry) Counter(name, help string, labels ...Label) *Counter
func (r *Registry) CounterFunc(name, help string, f func() uint64, labels ...Label)
func (r *Registry) GaugeFunc(name, help string, f func() float64, labels ...Label) // NaN: bỏ series
func (r *Registry) Histogram(name, help string, bounds []time.Duration, labels ...Label) *Histogram
func (r *Registry) CounterVec(name, help string, labelNames []string, maxSeries int) *CounterVec
func (r *Registry) HistogramVec(name, help string, labelNames []string, bounds []time.Duration, maxSeries int) *HistogramVec
func (r *Registry) WriteText(w io.Writer) error   // text/plain; version=0.0.4
func (r *Registry) Handler() http.Handler         // chỉ GET/HEAD

type Counter struct{ v atomic.Uint64 }            // Inc, Add(uint64), Load; an toàn khi receiver là nil
type Histogram struct {                           // Observe(time.Duration): 0 alloc, 0 lock, an toàn khi nil
    bounds []int64           // ns
    counts []atomic.Uint64   // KHÔNG cộng dồn; len(bounds)+1
    sumNs  atomic.Uint64
}
func (v *CounterVec) With(values ...string) *Counter     // map + mutex; vượt maxSeries thì trả series "other"
func (v *HistogramVec) With(values ...string) *Histogram

type BuildInfo struct{ Version, Commit, GameDataSHA256 string }
func RegisterProcess(r *Registry, info BuildInfo) // /proc/self/statm, /proc/self/fd, Getrlimit, runtime.NumGoroutine
```

Khi scrape, `_bucket` được cộng dồn từ các ô, và `_count` bằng tổng các ô vừa đọc. Không giữ bộ đếm count riêng, nên `_count` luôn khớp bucket. `_sum` có thể lệch tối đa một quan sát, chấp nhận được.

### 2.4 Nối vào từng gói

| Gói | Thay đổi | Chạm file đang bị sửa? |
|---|---|---|
| `config` | `MetricsAddr string` từ `METRICS_ADDR`. Rỗng là tắt; nếu có thì phải qua `net.SplitHostPort` và có cổng | Không |
| `cmd/server/main.go` | Có `METRICS_ADDR` thì tạo `reg`, gọi `RegisterProcess`, và `GaugeFunc("ufj_db_up")` gọi `readinessFor(db, schemaVerified).Ping` với timeout 2 s. Gọi `net.Listen(MetricsAddr)` trước Serve, để cổng bị chiếm báo thành lỗi khởi động. Dùng `http.Server` riêng (`ReadHeaderTimeout` 5 s, `WriteTimeout` 10 s), mux chỉ có `/metrics`. Khi tắt thì `Shutdown` sau `srv.Shutdown`. Log `metrics listening addr=…` | Không (main.go không nằm trong git status) |
| `session` | `Config.Metrics *metrics.Registry` (nil là tắt). `NewManager` tạo sẵn `roomMetrics` cho **mọi** zone (zone cố định lúc khởi động, nên không cần khóa map khi scrape). `newSession` nhận con trỏ. Thêm file mới `session/metrics.go` | Không |
| `store` | `Open` gắn `ConnConfig.Tracer` đếm lỗi vào `atomic.Uint64` của `Store`. Thêm `(*Store).RegisterMetrics(reg)` (pool, lỗi truy vấn) và `(*CatchWriter).RegisterMetrics(reg)`. CatchWriter có thêm atomic `retries`, `dropped[cause]`; chỉ tăng ở đúng các chỗ đang log `catch record dropped` / `retrying` | Không |
| `wsapi` | `Config.Metrics *metrics.Registry`. Trong `NewHandler`: đăng ký `ufj_ws_connections` (đọc `h.open` dưới `h.mu`), `ufj_ws_max_connections`, `join_rejected` và `closed` (vec, `maxSeries` 32). Thêm hai dòng gọi: trong `rejectJoin` và ngay trước `c.logger.Info("websocket closed")` | **Có**, làm sau khi bản sửa bảo mật đã vào |
| `httpapi` | `NewHandler(…, reg *metrics.Registry)`. Trong `logRequests`, sau `next.ServeHTTP` đọc `r.Pattern`. Mux gán `r.Pattern` lên chính con trỏ request nó nhận (đã kiểm `net/http/server.go:2901`). Nếu thêm `r.WithContext` (request id) thì phải đọc Pattern trên request **đã truyền xuống** | **Có**, làm sau |

Luồng dữ liệu: goroutine phòng, goroutine kết nối và handler HTTP chỉ ghi atomic. Goroutine scrape chỉ `Load` atomic, đọc `pgxpool.Stat()`, `len(queue)`, `h.open` dưới `h.mu`, và gọi `/proc`. Không có gì đi ngược vào phòng.

### 2.5 Phơi ra ngoài

- Chỉ dùng listener riêng `METRICS_ADDR`. Cổng game (`SERVER_ADDR`) không có `/metrics` và trả 404 JSON như mọi đường dẫn lạ. nginx chỉ proxy `/api/`, `/ws`, `/healthz`, `/readyz` tới upstream `ufj_server`, nên không bao giờ chạm cổng metrics.
- Chạy trực tiếp trên host: `METRICS_ADDR=127.0.0.1:9464`. Chạy trong Docker: `METRICS_ADDR=:9464` bên trong container, **không** khai báo `ports:` cho cổng này. Prometheus scrape qua mạng compose. Nếu buộc phải publish thì chỉ `127.0.0.1:9464:9464`.
- Không bắt host phải là loopback, vì trong container `:9464` là đúng. Quy tắc này nằm ở tài liệu deploy.
- Không có xác thực. Nội dung chỉ là số đếm, hash dữ liệu và commit, không có dữ liệu cá nhân.

### 2.6 Quy tắc label (bắt buộc, review chặn khi vi phạm)

| Được dùng | Không bao giờ dùng |
|---|---|
| `zone` (id trong game data), `reason`/`cause` (enum), `route` (`r.Pattern`), `code` (danh sách cố định), `version`/`commit`/`game_data_sha256` (một giá trị cho mỗi process) | user id, player id, tên, IP, đường dẫn thô `r.URL.Path`, catch id, User-Agent, origin |

Mỗi `*Vec` có `maxSeries`. Khi vượt thì observation dồn vào series có mọi label là `other`, và `ufj_metrics_overflow_total` tăng.

### 2.7 Scrape và cảnh báo

- `infrastructure/monitoring/prometheus.yml`: `scrape_interval: 15s`, job `ufj`. Retention 15 ngày (giả định).
- Prometheus và Alertmanager chạy bằng `docker-compose.yml` profile `monitoring`. Ghim image theo digest (N5). UI chỉ bind `127.0.0.1`, xem qua SSH tunnel. Không dùng Grafana trong lần này; UI của Prometheus đủ để xem đồ thị.
- **Về bất biến 8:** không mâu thuẫn. Bất biến 8 nói về backend của game: một service Go, không Redis, không physics engine. Prometheus và Alertmanager là công cụ vận hành ngoài đường đi của request, giống nginx và PostgreSQL đang có. Server không gọi chúng và không phụ thuộc chúng; tắt hai process này thì gameplay không đổi. PLAN.md mục 8.1 đã liệt kê "Monitoring" trong Infrastructure, mục 13 đã có `infrastructure/monitoring/`. Câu chữ "Không thêm service" đọc máy móc vẫn gây tranh cãi, nên đề nghị ghi một dòng ở mục 16 qua `/decision` (mục 5).

Cảnh báo tối thiểu (bảng gốc; sau review đối kháng 2026-12-16 đã sửa bốn dòng và thêm bốn dòng cuối, `alerts.yml` là bản đúng). Mọi ngưỡng là **giả định** (ghi `# assumed` trong `alerts.yml`), xét lại sau load test và buổi playtest có người thật:

| Tên | Biểu thức (rút gọn) | Mức | Hành động |
|---|---|---|---|
| ServerDown | `up{job="ufj"} == 0` trong 1m | critical | Xem log, restart |
| ServerRestarted | `changes(process_start_time_seconds[15m]) > 0` | warning | Tìm panic trong log |
| DatabaseDown | `ufj_db_up == 0` trong 1m | critical | Kiểm tra PostgreSQL |
| TicksDropped | `rate(ufj_room_ticks_total[1m]) < 29 and ufj_room_players > 0` trong 2m | critical | Đọc dòng `room summary` mức Info (`ticks_missed`, `busy_max_ms`): bận lâu là phòng làm chậm, bận ít mà vẫn mất tick là goroutine bị đói CPU. Tick gần 0 là phòng kẹt: `docker kill -s QUIT <container>` để có goroutine dump trong `docker logs`, rồi khởi động lại. Không đặt `LOG_LEVEL=debug` (chỉ đọc lúc khởi động, khởi động lại thì mất phòng và bằng chứng) |
| TickSlow | p99 của `ufj_room_tick_seconds` > 0.016 (nửa ngân sách) và `players > 0`, trong 10m | warning | Báo trước khi bắt đầu mất tick |
| CatchLost | `increase(ufj_catch_writer_dropped_total[10m]) > 0 or increase(ufj_room_catches_lost_total[10m]) > 0` | critical | Người chơi đã mất cá. Lấy record từ log ERROR |
| CatchQueueBacklog | `ufj_catch_writer_queue_depth > 100` trong 2m | warning | Database chậm |
| AnglerReset | `increase(ufj_room_angler_resets_total[1h]) > 0` | warning | Bug simulation, mở issue |
| GameDataMismatch | `increase(…{reason="game_data_mismatch"}[10m]) > 20` và process đã chạy quá 15 phút | warning | Kiểm hash client/server, cache `index.html`. Một tab cũ bị từ chối mỗi 20 s trong 5 phút (tối đa 16 lần), nên ngưỡng 5 cũ bắn sau mọi lần deploy; 15 phút = cửa sổ 10m cộng 5 phút thử lại của client |
| RoomFull | `ufj_room_players >= ufj_room_capacity` trong 30m `and increase(…{reason="session_full"}[30m]) > 0` | warning | Sức chứa, hoặc S3 chiếm chỗ |
| WSNearLimit | `ufj_ws_connections / ufj_ws_max_connections > 0.8` trong 5m | warning | Nâng `WS_MAX_CONNECTIONS` hoặc tìm kẻ giữ socket (S2) |
| AuthRateLimited | `increase(ufj_http_requests_total{route=~"/api/v1/auth/(login\|register)",code="429"}[10m]) > 50` | warning | Bị dò mật khẩu, hoặc `TRUSTED_PROXIES` sai |
| HTTP5xx | tỉ lệ 5xx trên route tài khoản (`/api/v1/auth/*`, `/api/v1/me/*`) > 5 % và ít nhất 3 lỗi trong 5m, kéo dài 5m | warning | Xem log `account endpoint`. Không tính mọi route: mỗi client hỏi `/readyz` và `/api/v1/version` mỗi 5 s, lấp mất login hỏng hoàn toàn |
| SlowConsumers | `increase(ufj_ws_closed_total{reason="slow_consumer"}[10m]) > 10` | warning | Băng thông hoặc mạng |
| MemoryHigh | `process_resident_memory_bytes > 1.5e9` trong 10m (đổi theo RAM thật) | warning | Nguy cơ OOM |
| FDsHigh | `process_open_fds > 2 × ufj_ws_max_connections + 256` trong 10m | warning | Rò descriptor: so với `ufj_ws_connections`, xem `/proc/<pid>/fd`, goroutine dump. Không phải nâng ulimit (đã ở giới hạn cứng) |
| DBQueryErrors | `rate(ufj_db_query_errors_total[2m]) > 0` trong 5m | warning | Truy vấn lỗi trong khi ping vẫn được: thiếu migration hay quyền, đĩa đầy, read-only, quá nhiều kết nối |
| CatchWritesRetrying | `rate(ufj_catch_writer_retries_total[2m]) > 0` trong 5m | warning | Cá nằm trong bộ nhớ và mất nếu server dừng; đọc SQLSTATE ở WARN `catch record write failed; retrying`, kiểm đĩa và PostgreSQL |
| AbuseCloses | `increase(ufj_ws_closed_total{reason=~"rate_limited\|malformed_message"}[10m]) > 5` | warning | Client sửa đổi hoặc tấn công; xem `websocket closed` |
| Watchdog | `vector(1)`, luôn bắn | none | Phải route tới dead man's switch bên ngoài; dịch vụ chưa chọn (PLAN.md mục 16.1), hiện đi tới receiver `deadman` để trống |

`alertmanager.yml.example` có receiver `default` và `deadman` để trống. **Cần người dùng chọn kênh nhận và dead man's switch.** `ServerRestarted` nhắc tìm `catch record dropped` trong log, vì `dropped{cause=shutdown\|closed}` tăng sau khi listener metrics đã đóng và không bao giờ được scrape.

## 3. Log

| Đang có (đã đọc code) | Còn thiếu |
|---|---|
| slog; `LOG_FORMAT=json` (compose mặc định json); `LOG_LEVEL` | **Dòng tóm tắt phòng mức Info**: `room summary` mỗi 60 s (`session.Config.SummaryInterval`), chỉ ghi khi `players > 0`, khi có overrun, hoặc khi số người đổi. Các trường: `zone`, `players`, `capacity`, `ticks`, `ticks_missed` (= round(elapsed/period) − ticks), `busy_max_ms`, `overruns`, `catches_queued`, `catches_lost`, `angler_resets`. Dùng được khi Prometheus không chạy và khi đọc lại sự cố |
| Dòng `http request` cho mọi request (method, path, status, duration, remote, client) | **Request id**: middleware nhận `X-Request-ID` khi khớp `^[0-9a-f]{32}$` (dạng `$request_id` của nginx; kiểm định dạng để tránh chèn log), nếu không thì tự sinh. Gắn vào context, và `logging` bọc handler để `…Context()` tự thêm `request_id`. Nhờ đó các log lỗi trong handler (`account endpoint`, `journal`, `recent catches`) nối được với dòng request. nginx thêm `proxy_set_header X-Request-ID $request_id;` ở `/api/` và `/ws`; `log_format` có `$request_id` (đặt ở khối `http`, chỉ ghi trong tài liệu) |
| `websocket closed` (reason, duration, user_id, player_id), `join rejected` (reason), `player joined`, `session started/stopped` | `conn_id` = request id của handshake, gắn vào logger của `conn`, để nối các dòng `join rejected` / `websocket closed` của cùng một socket |
| `tick stats` mỗi 10 s, chỉ ở mức debug | Giữ nguyên |
| — | `/healthz` và `/readyz` trả 2xx thì log ở mức Debug. Client hỏi 5 s một lần mỗi người, nên ở Info chúng làm loãng log |
| — | Xoay vòng log: tài liệu deploy và `docker-compose.yml` đặt `logging: driver json-file, max-size 50m, max-file 5` (giả định). Không có thì đĩa đầy |

Log có `user_id` và IP. Thời gian giữ log cần ghi trong tài liệu deploy; người dùng quyết.

## 4. Chi phí trên đường nóng (vòng tick)

Code hiện tại (`session.go`, nhánh `case <-ticks`) đã gọi `time.Now()` / `time.Since` và `tickStats.record` (không alloc, không khóa). Thay đổi đề xuất:

```go
case cmd := <-s.cmds:              // giữa hai tick
    c0 := time.Now()
    s.handle(cmd)
    idleBusy += time.Since(c0)     // biến cục bộ của goroutine phòng
case <-ticks:
    t0 := time.Now()
    for n := len(s.cmds); n > 0; n-- { s.handle(<-s.cmds) }
    start := time.Now()
    s.room.step()
    end := time.Now()
    busy := idleBusy + end.Sub(t0); idleBusy = 0
    s.metrics.observeTick(busy, len(s.room.players), &s.room.counters) // nil-safe
    if stats.record(start, end.Sub(start)) { … }   // log debug giữ nguyên ý nghĩa
    s.summary.tick(t0, busy, …)                    // log Info 60 s
```

`observeTick` gồm: `ticks.Add(1)`; quét tuyến tính 8 cận `int64` để chọn ô; `counts[i].Add(1)`; `sumNs.Add`; `players.Store`; `resets.Store(c.fishResets)`; `lost.Store(c.catchesLost)`. Tổng khoảng 6 thao tác atomic không tranh chấp, vì goroutine scrape chỉ `Load` 15 s một lần. Không alloc, không khóa, không gọi qua interface. `room.go` không đổi: phòng vẫn thuần và counter vẫn là `uint64` thường, chỉ được *sao* sang atomic. Chi phí thêm mỗi tick là một `time.Now()` (vDSO, cỡ chục ns).

`ufj_room_tick_seconds` gồm mọi lệnh goroutine phòng xử lý trong chu kỳ, kể cả lệnh nhận khi đang chờ tick (bản đầu chỉ đo lệnh còn trong hàng lúc tick tới, nên một lệnh chậm giữa hai tick không hiện ra; review đối kháng 2026-12-16). Lệnh giữa hai tick tốn thêm hai `time.Now()`. Khác `work_*` của `tick stats` (chỉ `step`). Ghi rõ điều này trong README.

## 5. Bất biến liên quan

| Bất biến | Cách giữ |
|---|---|
| 1, 2, 3, 4, 5 (simulation, client, XPBD, prediction, trường kết quả) | Không đụng. Metrics chỉ đọc counter sẵn có; client không đổi; protocol không đổi |
| 6 (fixed timestep, tách khỏi render) | Không đổi nhịp tick. Đo không alloc, không khóa (mục 4), có benchmark chứng minh |
| 7 (dữ liệu trong game-data) | Ngưỡng cảnh báo là số vận hành, không phải cân bằng gameplay; nằm trong `infrastructure/monitoring/alerts.yml` và ghi rõ là giả định. `capacity` đọc từ `maxPlayers` |
| 8 (một service Go) | Vẫn một binary. Listener thứ hai nằm trong cùng process. Prometheus và Alertmanager là công cụ vận hành (mục 2.7). Ghi bằng `/decision` |
| 9 (React không quản từng frame) | Không liên quan |
| `.claude/rules/server.md`: ghi database ngoài tick, goroutine có đường thoát | Ping `ufj_db_up` chạy ở goroutine scrape, không ở tick. Server metrics tắt cùng `ctx` trong `run` |

## 6. Kiểm chứng

| Mức | Cách | Chứng minh điều gì |
|---|---|---|
| Unit `metrics` | So golden text cho counter, gauge, histogram, vec; bucket cộng dồn đúng; `_count` = tổng bucket; escape `\` `"` `\n` trong label; overflow sang `other`; receiver nil; `testing.AllocsPerRun(Observe) == 0`; `BenchmarkObserve` | Định dạng đúng và hot path không alloc |
| Unit `session` | Dùng `Config.NewTicker` giả, chạy N tick, đọc qua `WriteText` → `ufj_room_ticks_total{zone=…} N`, `_count` N, `players` 1 sau khi join và 0 sau khi rời. Ép `fishResets` qua `runOnRoom` và kiểm counter. `AllocsPerRun(observeTick) == 0`. Test log `room summary` có/không theo điều kiện | Số đúng và không làm chậm tick |
| Unit `wsapi` | Join với hash sai → `join_rejected{reason="game_data_mismatch"} 1` và `closed{reason="join_rejected"} 1`; phòng đầy → `session_full` | Mapping reason |
| Unit `httpapi` | `/api/v1/version` → `route="/api/v1/version",code="200"`; `/khong-co` → `route="/"`; `/ws` không có trong histogram | Label route có giới hạn |
| Test `store` (cần `db-up`) | `SELECT` vào bảng không tồn tại → `ufj_db_query_errors_total` tăng; CatchWriter giả đầy → `dropped{cause="queue_full"}` | Tracer và các nhánh bị bỏ |
| `config` | `METRICS_ADDR` rỗng thì tắt, sai định dạng thì lỗi | |
| Định dạng thật | `curl -s 127.0.0.1:9464/metrics \| docker run --rm -i --entrypoint promtool prom/prometheus:v3.17.0@sha256:a6f2ddb4d32d78318cb4b13444db5bc15121785be19b74599ae1067a9a20761c check metrics` (image ghim như `docker-compose.yml`) | Prometheus đọc được |
| Luật cảnh báo | `promtool check rules alerts.yml` và `promtool test rules alerts.test.yml` với series tổng hợp cho từng alert (bắn và không bắn) | Ngưỡng và biểu thức đúng |
| End-to-end | `make db-up`; `METRICS_ADDR=127.0.0.1:9464 make server`; `go run ./cmd/wsprobe -url ws://<SERVER_ADDR>/ws -scenario load -duration 20s` (luôn ghi `-url`: mặc định của wsprobe là cổng 8080, có thể là một service khác trên máy): hai lần curl cách 10 s thì `ticks_total` chênh 300 ± 3; `players` = số bot trong lúc chạy, giữ nguyên khi bot ngắt (chỗ còn giữ) và về 0 khi chỗ hết hạn (`seat_released`). `-scenario full` → có `session_full`. `-game-data-sha256=000…0` → `game_data_mismatch`. `-scenario fish -plan land`: `catch_writer_queue_depth` về 0 | Số khớp hành vi thật |
| Không lộ ra ngoài | Qua nginx (`ufj-local-test.conf`): `curl -i http://127.0.0.1:18180/metrics` → 404; `curl -i <SERVER_ADDR>/metrics` → 404 JSON (cổng game của lần chạy, không mặc định 8080) | Cổng metrics không ra internet |
| Tick không chậm đi | `BenchmarkObserveTick` và `BenchmarkTickClock` (`go test -run xxx -bench 'Observe\|TickClock' ./internal/metrics ./internal/session`), 0 alloc; thêm `LOG_LEVEL=debug`, `wsprobe -url … -scenario load -duration 60s` trước và sau thay đổi, so `tick stats` và `room summary` (`ticks_missed`, `overruns`, `busy_max_ms`). `work_*` của `tick stats` chỉ tính `room.step`, không gồm `observeTick` (`session.go`), nên một mình nó không bắt được hồi quy do monitoring | Không hồi quy (chênh trong mức nhiễu) |
| Toàn bộ | `make check` | |

### 6.1. Kết quả kiểm chứng (bước 6, 2026-12-16)

Chạy bởi `qa-engineer` trên máy dev (Xeon E5-2680 v4, 56 luồng, go1.27.1, load average khoảng 15 vì một bài đo SwiftShader chạy song song). Server chạy ở cổng riêng (18110, 18101, 18111), không ở 8080. Bản "trước" build từ `fc85a64`, commit ngay trước `1a07409` (bước 1). Cả 12 dòng ĐẠT; không tìm thấy lỗi trong code sản phẩm.

**Giới hạn của các kết quả dưới đây** (ghi sau review đối kháng): chỉ `ServerDown` và `ServerRestarted` từng chạy với server thật (Prometheus và Alertmanager trong container mạng host). Mọi cảnh báo khác chỉ được kiểm bằng series tổng hợp của `alerts.test.yml`. Đường mạng của compose và quyền ghi volume được kiểm sau, ngày 2026-12-17 (đoạn "Chạy thật profile compose" cuối mục này). Review đối kháng sau đó tìm ra lỗi trong cảnh báo và trong cách đo tick (mục "Trạng thái" ở đầu file); các dòng dưới đây là kết quả của bản trước khi sửa.

| Mức | Kết quả | Bằng chứng |
|---|---|---|
| Unit `metrics` | ĐẠT | 8 test PASS với `-race` (golden toàn văn, escape, overflow sang `other`, receiver nil, `_count` = bucket); `BenchmarkObserve` 16,0–17,5 ns/op, 0 alloc |
| Unit `session` | ĐẠT | 5 test PASS; ticker giả 7 tick → `ticks_total 7`, `_count 7`, `players` 1 rồi 0; `fishResets` 3, `catchesLost` 2 qua `runOnRoom`. `BenchmarkObserveTick` 88,8–93,4 ns/op, 0 alloc; `BenchmarkTickClock` 46 ns |
| Unit `wsapi` | ĐẠT | `game_data_mismatch 1`, `session_full 1`, `closed{reason="join_rejected"}` 1 rồi 2; label không chứa IP hay tên |
| Unit `httpapi` | ĐẠT | 6 test PASS: `route="/api/v1/version",code="200"`, `/khong-co` → `route="/"`, `/ws` không có histogram |
| Test `store` | ĐẠT | 3 test PASS trên PostgreSQL thật, không skip. `ErrNoRows`, context hủy và ping không bị đếm là lỗi (trả lời câu hỏi ở mục 7); đủ 5 cause của `dropped` |
| `config` | ĐẠT | Rỗng = tắt, sai định dạng = lỗi nêu tên biến; cổng metrics đã bị chiếm thì server từ chối khởi động |
| Định dạng thật | ĐẠT | `promtool check metrics` exit 0 lúc mới khởi động (102 dòng) và sau tải (147 dòng, 28 họ metric) |
| Luật cảnh báo | ĐẠT | `check config`, `check rules` (16 luật), `test rules`, `amtool check-config` đều SUCCESS. Mỗi cảnh báo có ca bắn và ca không bắn; đổi ngưỡng `TicksDropped` từ `< 29` thành `< 31` trên bản chép thì `test rules` fail |
| End-to-end | ĐẠT | `ticks_total` chênh 301 trong 10,035 s; `players` 8 lúc chạy, 0 sau `seat_released` 12 s; `session_full` và `game_data_mismatch` đều 1; `fish` lên bờ 2 con, có trong `catch_records`; `queue_depth` 0 ở 2264 lần lấy mẫu mỗi 50 ms, nên giá trị khác 0 chỉ được chứng minh ở test store |
| Không lộ ra ngoài | ĐẠT | nginx (`ufj-local-test.conf` trong container `nginx:alpine`, cổng 18180): `/metrics`, `HEAD`, `/metrics/`, `/metrics?x=1`, `/api/../metrics` đều 404; `/api/metrics` nhận 404 JSON của server; cổng game trả `404 {"error":"not_found"}` |
| Tick không chậm đi | ĐẠT (bằng chứng là benchmark) | Bằng chứng là benchmark: chi phí thêm khoảng 0,14 µs mỗi tick, 0 alloc. Phép so trước/sau không chứng minh được gì về monitoring: `work_avg_ms` (0,070 / 0,049 / 0,047 / 0,056, xen kẽ trước, sau, trước, sau, 60 s với 8 người) không gồm `observeTick`, và bản "trước" chưa có `room summary`; nó chỉ cho thấy `room.step` không đổi. Bản sau có 300 tick mỗi cửa sổ, 0 tick bị bỏ, `ticks_missed=0 overruns=0` |
| Toàn bộ | ĐẠT | `make check` exit 0: 22 gói Go ok (store với PostgreSQL), vitest 873 đạt và 1 bỏ qua, build server và client xong |

**Kiểm lại sau bản sửa review đối kháng (2026-12-16, `server-engineer`):** `go test -race` toàn bộ với PostgreSQL ok; test mới `TestCommandBetweenTicksCountsAsBusy` (lệnh chậm 50 ms giữa hai tick hiện ra trong histogram và `busy_max_ms`; bỏ phần cộng dồn thì test fail), `TestPresetRequestSeries`, `TestTakenUsernameIsNotAQueryError`; `BenchmarkObserveTick` 80 ns/op, 0 alloc. `promtool check rules` (20 luật), `test rules`, `amtool check-config` SUCCESS; ba kịch bản của người review (polling 24 client, một tab cũ sau deploy, rò fd khi `process_max_fds` = 524288) cho kết quả đúng với luật mới; đổi ngưỡng từng cảnh báo mới trên bản chép thì `test rules` fail. Server thật ở cổng riêng: series tạo sẵn có trong `/metrics` ngay lúc khởi động, `promtool check metrics` exit 0 sau `wsprobe -scenario load` và một lần từ chối `game_data_mismatch`. `docker kill -s QUIT` với một process Go là PID 1 trong container ghi stack mọi goroutine ra `docker logs` và container **không** tự khởi động lại dù có `restart: unless-stopped` (đã thử), nên mô tả cảnh báo bảo chạy lại `docker compose up -d server`.

**Chạy thật profile compose (2026-12-17, commit `f697c9c`, sau các bản sửa):** `full` + `monitoring` dưới project `ufjmon` với cổng riêng, không đụng database dev hay cổng 8080. Prometheus scrape `http://server:9464/metrics` qua mạng bridge (`up`), ghi TSDB vào volume với user `nobody` không lỗi, 20 luật `ok`, Alertmanager nhận cảnh báo. `Watchdog` tới receiver `deadman`. Dừng database: `ufj_db_up` 0, `/readyz` 503, `DatabaseDown` tới Alertmanager sau 70 s, tự hết khi database chạy lại (`ufj_db_up` về 1 trong khoảng 3 s). Dừng server: `ServerDown` sau 80 s; chạy lại: `ServerRestarted`. `rate(ufj_room_ticks_total[30s])` = 30. `/metrics` trên cổng game 404, 9464 không mở ra máy. Không chạy được tải: đăng ký tài khoản probe thứ sáu bị 429 (giới hạn đăng ký theo địa chỉ, compose không chuyển biến nới giới hạn). **Database chỉ đọc khi có cá lên bờ (2026-12-17, phát hiện MAJOR thứ hai của review):** server từ mã nguồn trên một database riêng, Prometheus và Alertmanager trong container mạng host. Bot `wsprobe -scenario fish -plan land,land` vào hồ, rồi `ALTER DATABASE … SET default_transaction_read_only = on` và ngắt các kết nối để pool nối lại. Hai con rô phi lên bờ; mỗi lần ghi trả 25006 và được thử lại (`retries_total` 16, `queue_depth` 1), `ufj_db_up` giữ 1 nên `DatabaseDown` im lặng. `CatchWritesRetrying` và `DBQueryErrors` tới Alertmanager lúc 02:47:15, 5 phút 11 s sau lần ghi hỏng đầu. Trả quyền ghi: hàng đợi xả hết trong khoảng 8 s, cả hai bản ghi có trong `catch_records`, không bản ghi nào bị bỏ; hai cảnh báo hết sau khoảng 1,5 phút. Còn chưa kiểm với server thật: các cảnh báo tick, HTTP, lạm dụng, fd, `CatchLost`.

Mâu thuẫn `/readyz` ghi ở mục 7 đã hết: cấu hình nginx không còn `allow`/`deny`, `ufj-site.conf` để `/readyz` mở cho mọi người, khớp với client và README.

## 7. Rủi ro và điểm chưa chắc

**Đã kiểm trong code:**
- Vòng tick và `tickStats` ở `session.go`.
- `roomCounters` có `fishResets` và `catchesLost`.
- Mọi từ chối join đi qua `wsapi.(*conn).rejectJoin`; mọi lần đóng socket đi qua cuối `serve`.
- `ServeMux.ServeHTTP` gán `r.Pattern` lên chính request nó nhận.
- `pgxpool.Stat` v5.13 có `EmptyAcquireCount` và `EmptyAcquireWaitTime`.
- `pgx.Conn.Ping` đi thẳng vào `pgConn.Ping`, nên ping không qua tracer và không bị tính là lỗi truy vấn.
- Không có `recover` trong session: panic làm chết process.
- `wsprobe` có `-game-data-sha256`.
- Image server 25,6 MB theo ARCHITECTURE.md.
- Danh sách dependency của `client_golang` v1.25.0.

**Suy luận, chưa kiểm:**
- Chi phí thực của `observeTick` (benchmark sẽ cho biết).
- Lỗi từ `Scan` của `QueryRow` (`ErrNoRows`) có lọt vào `TraceQueryEnd` hay không. Test store phải chứng minh `ErrNoRows` không bị đếm.
- `client_golang` làm binary lớn thêm bao nhiêu.
- Ngưỡng của mọi cảnh báo.

**Va chạm với việc đang làm:** `httpapi`, `wsapi` và `auth` đang được sửa. Bước 4 làm sau khi bản đó vào. Thiết kế không động tới `auth`: số 429 lấy từ HTTP, lỗi database lấy từ tracer.

**Không phát hiện được:** máy chết hoặc mất mạng, vì Prometheus chạy cùng máy. Cần một dịch vụ uptime bên ngoài, người dùng chọn; chỉ gửi URL công khai `/healthz`.

**Mâu thuẫn tìm thấy khi đọc, ngoài phạm vi thiết kế này, cần người đang làm bảo mật xem (đã giải quyết, kiểm lại ở mục 6.1):**
- `infrastructure/deployment/nginx/ufj-site.conf` chặn `/readyz` với mọi địa chỉ trừ loopback ("monitoring only, never the public").
- Nhưng client gọi `/readyz` mỗi 5 s (`apps/web-game/src/net/serverStatus.ts:26`), và `services/server/README.md` cùng `httpapi/readiness.go` ghi "/readyz mở cho trình duyệt".
- Hệ quả: ở production, mọi người chơi sẽ nhận 403 và chỉ báo trạng thái có thể sai. Smoke qua nginx không bắt được vì chạy từ 127.0.0.1.
- Thiết kế này không cần Prometheus gọi `/readyz` (đã có `ufj_db_up`), nên có thể bỏ khối `allow/deny` này mà không ảnh hưởng monitoring.

**Cũng thấy:** README nay khuyên `$proxy_add_x_forwarded_for`, còn `ufj-site.conf` dùng `$remote_addr`. Với nginx là proxy duy nhất thì cả hai đều đúng, nhưng tài liệu nên thống nhất.

## 8. File, biến cấu hình, tài liệu

| Loại | Đường dẫn |
|---|---|
| Mới | `services/server/internal/metrics/{metrics.go,process.go,metrics_test.go}`, `services/server/internal/session/metrics.go` (+ test), `infrastructure/monitoring/{prometheus.yml,alerts.yml,alerts.test.yml,alertmanager.yml.example}` |
| Sửa | `services/server/internal/config/config.go`, `services/server/cmd/server/main.go`, `services/server/internal/session/{config.go,manager.go,session.go}`, `services/server/internal/store/{store.go,catches.go}`, `services/server/internal/wsapi/{config.go,handler.go}` (sau), `services/server/internal/httpapi/{httpapi.go,middleware.go}` (sau), `services/server/internal/logging/logging.go` (handler đọc request id từ context), `infrastructure/deployment/nginx/ufj-site.conf` (`X-Request-ID`), `docker-compose.yml` (profile `monitoring`, `METRICS_ADDR`, xoay vòng log), `.env.example` |
| Biến | `METRICS_ADDR` (mặc định rỗng = tắt; production: `127.0.0.1:9464` trên host, hoặc `:9464` trong container và không publish) |
| Tài liệu (tiếng Việt) | `services/server/README.md`: bảng biến, mục "Monitoring" liệt kê metric, label và dòng `room summary`. `docs/deployment/README.md`: mục Monitoring (chạy Prometheus/Alertmanager, không bao giờ publish `METRICS_ADDR`, uptime ngoài, xoay vòng log, thời gian giữ log), bỏ dòng "Monitoring (Phase 7, làm sau)" ở "Chưa làm". `docs/ARCHITECTURE.md`: gói `metrics`, listener thứ hai. Tùy chọn: thêm lệnh kiểm metrics vào mục lệnh của `CLAUDE.md` (không đổi dòng trạng thái) |
| PLAN.md | **Đã chạy `/decision` 2026-12-17** (dòng mục 16 "Monitoring"). Đề nghị ban đầu: thêm dòng mục 16 "Monitoring": endpoint Prometheus text tự viết trên listener riêng, tắt mặc định; Prometheus và Alertmanager là công cụ vận hành ngoài backend nên không phạm bất biến 8; label không chứa định danh người chơi. Lý do: câu "không thêm service" của bất biến 8 đọc được hai cách. Cái giá: hai process vận hành phải được cập nhật và theo dõi, và không phát hiện được máy chết nếu không có uptime ngoài. Mục 8.1 "Infrastructure" ghi thêm một câu trỏ tới dòng đó. Mục 13 đã có `infrastructure/monitoring/`, không đổi |

**Câu hỏi cho người dùng (còn lại sau 2026-12-17, chốt lúc deploy):** kênh nhận cảnh báo; có dùng dịch vụ uptime bên ngoài không; thời gian giữ log. Giữ số đo 15 ngày đã chốt.

## 9. Thứ tự implement

| # | Việc | Agent | Phụ thuộc |
|---|---|---|---|
| 1 | `internal/metrics`, `RegisterProcess`, `METRICS_ADDR`, listener trong `main.go`, `ufj_build_info`, `ufj_db_up` | `server-engineer` | Không |
| 2 | `session/metrics.go`, `observeTick`, dòng `room summary`, test và benchmark không alloc | `server-engineer` | 1 |
| 3 | `store`: tracer, pool, metrics của CatchWriter | `server-engineer` | 1 |
| 4 | `wsapi` (hai dòng gọi và gauge), `httpapi` (route/code/duration, request id, health ở mức Debug), `logging` có request id, nginx `X-Request-ID` | `server-engineer` | 1; **sau khi bản sửa bảo mật của httpapi/wsapi/auth đã vào** |
| 5 | `infrastructure/monitoring/*`, profile compose, `alerts.test.yml` | `server-engineer` | 1–4 (tên metric chốt) |
| 6 | Chạy kiểm chứng mục 6: `make check`, wsprobe, curl, promtool check/test, nginx 404, so `tick stats` trước và sau | `qa-engineer` | 5 |
| 7 | `/adversarial-review` cho diff, vì nó chạm vòng tick và gắn với một quyết định mục 16 | `adversarial-reviewer` | 6 |
| 8 | `/decision` dòng "Monitoring"; cập nhật ba tài liệu ở mục 8 | Người chạy skill | 7 |

Chia cho nhiều agent được sau bước 1, khi interface của `internal/metrics` đã cố định.