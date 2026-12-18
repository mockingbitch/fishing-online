# Kiến trúc – trạng thái sau Phase 5, đang làm Phase 6 (ngày/đêm, thời tiết)

Tài liệu này mô tả những gì **đang có trong repo**. Thiết kế đích và lý do nằm trong `PLAN.md`; bất biến kiến trúc nằm trong `CLAUDE.md`.

## Sơ đồ

```text
  Trình duyệt                                      Máy chủ
┌──────────────────────────────┐             ┌───────────────────────────────┐
│ apps/web-game                │  WebSocket  │ services/server (Go)          │
│  React → HUD tĩnh, banner    │  /ws, Proto │  wsapi    giới hạn, timeout   │
│  GameEngine (Babylon.js)     │ ◀─────────▶ │  session  1 goroutine / phòng │
│   └ GameLoop bước cố định    │   30 Hz     │           tick 30 Hz          │
│  player  dự đoán + hòa giải  │             │  world    luật di chuyển      │
│  net     GameClient          │    HTTP     │  httpapi  /healthz /readyz    │
│  world   hồ, địa hình, nước  │ ──────────▶ │  store    pgx + migration     │
│  signs   dấu hiệu mặt nước   │             │  fishing  mô hình câu, fight  │
│                              │             │  fish     Fish AI, hồ cá chung│
└──────────────┬───────────────┘             └──────┬───────────────┬────────┘
               │                                    │               │
   packages/game-protocol  (file .proto → Go + TypeScript)      PostgreSQL 18
   packages/game-data      (JSON + luật di chuyển tham chiếu)   (chưa có dữ liệu gameplay)
```

Chưa có: tiến trình người chơi, thiết bị mua bán, chế độ chơi khác (Phase 5 trở đi). Thiết kế chi tiết của Phase 4: `docs/design/phase-4-multiplayer.md`.

## Luồng di chuyển

1. Client lấy mẫu input đúng một lần mỗi tick của server (30 Hz), đánh số `seq` từ 1, gửi `PlayerMove` và áp dụng ngay bằng luật tham chiếu (dự đoán).
2. Server xếp input vào hàng đợi của người chơi. Mỗi tick, goroutine của phòng lấy tối đa một input của mỗi người, tính vị trí mới bằng cùng luật, rồi gửi `WorldSnapshot` cho mọi người, kèm `last_input_seq`.
3. Client nhận snapshot: đặt lại trạng thái theo server, bỏ các input đã được xác nhận, chạy lại các input còn chờ. Sai lệch nhỏ được làm mượt ở vị trí vẽ; vị trí mô phỏng luôn chính xác.

Luật di chuyển chỉ có một định nghĩa: `packages/game-data/movement.mjs`. Client dùng thẳng module đó; server Go viết lại và phải khớp từng bit với `testdata/movement-vectors.json` (957 bước, 3.000 điểm sát biên, 600 hướng sát độ dài 1).

Hàng đợi input là bộ đệm chống jitter: độ sâu mục tiêu 2, trần 10. Sâu hơn mục tiêu 15 tick liên tiếp thì server bỏ input cũ nhất; input bị bỏ không bao giờ được áp dụng. Gửi dồn không làm người chơi đi nhanh hơn.

## Thành phần

### `services/server` – một binary Go

| Package | Trách nhiệm |
|---|---|
| `cmd/server` | Đọc cấu hình, chạy migration, mở cổng, tắt êm khi nhận SIGINT/SIGTERM |
| `internal/config` | Cấu hình từ biến môi trường |
| `internal/httpapi` | Router, handler, log request (kèm request id), metrics HTTP, recover panic |
| `internal/store` | Pool pgx, trình chạy migration nhúng trong binary |
| `internal/logging` | Logger `log/slog`; handler tự thêm `request_id` từ context |
| `internal/metrics` | Số đo vận hành tự viết, chỉ thư viện chuẩn: counter, gauge qua hàm, histogram thời gian; xuất định dạng text Prometheus 0.0.4. Ghi trên tick không khóa, không cấp phát |
| `internal/gamedata` | Nạp và kiểm tra `zones.json`; server thoát nếu dữ liệu sai |
| `internal/world` | Luật di chuyển thuần, khớp bản tham chiếu |
| `internal/fishing` | Mô phỏng câu cá thuần: mô hình fight, tín hiệu cắn, máy trạng thái của người câu (`Angler`). Không I/O, không đồng hồ |
| `internal/session` | Phòng chơi: trạng thái thuần (`room`), goroutine tick (`Session`), một phòng mỗi khu vực (`Manager`); gộp lệnh câu cá mỗi tick và ánh xạ sang protocol |
| `internal/wsapi` | Endpoint `/ws`: origin, kích thước frame, tần suất, số kết nối theo địa chỉ, timeout |
| `internal/protocol` | Code Go sinh từ `.proto`; không sửa tay |
| `cmd/wsprobe` | Công cụ dev lái server thật qua WebSocket |
| `internal/playtest` | Bộ ghi số liệu playtest (JSON lines), chỉ bật bằng `PLAYTEST_RECORD_DIR` |
| `cmd/ptmark`, `cmd/ptreport` | Công cụ của người điều phối playtest: ghi dấu, dựng bảng số liệu từ bản ghi của server |

API hiện có:

| Request | Phản hồi |
|---|---|
| `GET /healthz` | 200 `{"status":"ok"}`; không chạm database |
| `GET /readyz` | 200 `{"status":"ok","db":"ok"}`; 503 `{"status":"unavailable","db":"unreachable"\|"timeout"}`. Kết quả ping giữ 1 giây, request đồng thời dùng chung một lần ping |
| `GET /api/v1/version` | 200 `{"version","phase","commit","gameDataSha256","gameDataFixtures"}`; `version` và `commit` gắn lúc build bằng `-ldflags -X`; không có phiên bản Go |
| `GET /ws` | WebSocket, frame nhị phân, mỗi frame một message Protobuf. Mã đóng liệt kê ở đầu file `.proto` |
| Khác | 404 hoặc 405 dạng JSON |

**Ghi số liệu playtest (Phase 7, công cụ playtest):** `PLAYTEST_RECORD_DIR` (mặc định tắt; bị từ chối khi `AUTH_COOKIE_SECURE` bật) cho mọi phòng ghi sự kiện câu cá (ném, phao chạm nước, cắn kèm cửa sổ giật, giật kèm thời điểm server chấm, kết quả, vị trí mỗi 5 s, dấu hiệu và người nhận, thời tiết) vào một file JSON lines mỗi lần khởi động. Phòng chỉ đẩy sự kiện vào hàng đợi không chặn của `internal/playtest`; một goroutine ghi file, đóng sau khi phòng dừng và hàng đợi ghi cá đã xả, trước database. Bộ ghi chỉ đọc trạng thái phòng: không rút số ngẫu nhiên, không đổi frame nào gửi client (golden câu phao giữ nguyên khi bật; câu đáy và fixture cá lóc so từng byte frame khi bật và tắt). Chỉ ghi id tài khoản, id người chơi, id phiên chơi, vị trí và thao tác câu; không tên, IP, cookie. `cmd/ptmark` ghi dấu của người điều phối, `cmd/ptreport` ghép hai nguồn thành bảng markdown theo từng phần của gói playtest, với định nghĩa của từng kịch bản. Các cột chỉ trình duyệt biết vẫn lấy từ bộ ghi lượt câu trên DevTools. Đây không phải mục "Analytics" của Phase 7. Chi tiết: `services/server/README.md`, mục "Ghi số liệu playtest".

**Monitoring (Phase 7):** `METRICS_ADDR` (mặc định rỗng, tức là tắt) mở một listener thứ hai trong cùng process, với `http.Server` riêng chỉ phục vụ `GET /metrics`; cổng game không có `/metrics` và nginx không proxy tới listener này. Goroutine phòng, kết nối và handler HTTP chỉ ghi atomic; goroutine scrape chỉ đọc atomic, `pgxpool.Stat()`, độ dài hàng ghi cá, số socket (dưới khóa của `wsapi`), `/proc/self`, và kiểm tra database của `/readyz` cho `ufj_db_up` (cùng một bộ đệm 1 s, tối đa một ping mỗi giây); không có gì đi ngược vào phòng. Mỗi phòng còn ghi dòng log Info `room summary` mỗi 60 s khi có người hoặc có tick trễ. Danh sách metric, quy tắc label: `services/server/README.md` mục "Monitoring"; thiết kế: `docs/design/phase-7-monitoring.md`. Cấu hình Prometheus/Alertmanager nằm ở `infrastructure/monitoring/` (`prometheus.yml`, `alerts.yml` với test `alerts.test.yml`, `alertmanager.yml.example` chưa có kênh nhận), chạy bằng profile compose `monitoring`; cách chạy và những gì chưa chạy thật ở `docs/deployment/README.md`, mục "Monitoring".

Biến môi trường: `DATABASE_URL` (bắt buộc), `AUTH_TOKEN_KEY` (bắt buộc), `SERVER_ADDR` (mặc định `:8080`), `METRICS_ADDR` (mặc định tắt), `GAME_DATA_DIR`, `WS_ALLOWED_ORIGINS` (bắt buộc khi cookie là Secure, tức là khi triển khai), `TRUSTED_PROXIES` (CIDR của reverse proxy được tin; rỗng thì bỏ qua `X-Forwarded-For`, và `X-Forwarded-For` từ bên không tin cậy sinh WARN), `WS_MAX_CONNECTIONS`, `WS_MAX_CONNS_PER_IP`, `WS_MAX_CONNS_PER_ACCOUNT`, `WS_HANDSHAKE_*`, `AUTH_COOKIE_SECURE`, các giới hạn `AUTH_*`, `LOG_LEVEL`, `LOG_FORMAT`; bảng đầy đủ ở `services/server/README.md`. Khóa dev công khai chỉ được nhận khi cookie không Secure và có `AUTH_ALLOW_DEV_KEY=1` (chỉ các target server của `Makefile` đặt, cùng các giới hạn đã nâng cho máy dev và `SERVER_ADDR=127.0.0.1:8080`). Sau reverse proxy, `TRUSTED_PROXIES` là địa chỉ proxy kết nối từ đó; server trong container thì là gateway của mạng Docker, không phải `127.0.0.1`. `DATABASE_OPTIONAL=1` chỉ dùng khi phát triển: server chạy được khi database không trả lời. `GAME_DATA_ALLOW_FIXTURE=1` chỉ dùng khi phát triển: cho server khởi động trên dữ liệu fixture (thư mục có `fixture.json`); mặc định tắt, chỉ `make server-short-day` và `make server-fixture` đặt trên dòng lệnh của chúng. `Makefile` đặt sẵn `DATABASE_URL` trỏ tới database dev.

### Database

Migration đánh số, nhúng trong binary, tự áp dụng lúc khởi động, có checksum để chặn việc sửa file đã áp dụng. Migration `0001_init` tạo ba bảng của MVP (`0003_game_data_hash`, Phase 7, thêm `game_sessions.game_data_sha256`):

| Bảng | Nội dung |
|---|---|
| `users` | `id`, `display_name`, `created_at` |
| `game_sessions` | `id`, `location_id`, `started_at`, `ended_at` |
| `catch_records` | 13 cột theo PLAN.md mục 9.2; `weight` tính bằng gram, `length` bằng mm |

Bảng thứ tư, `schema_migrations`, là sổ sách của trình chạy migration, không phải bảng gameplay.

### `apps/web-game` – client

| Thư mục | Trách nhiệm |
|---|---|
| `src/game/engine` | `GameEngine` sở hữu Engine, Scene, vòng render, resize, dispose, và chính sách lỗi dừng game. `GameLoop` chạy bước cố định 1/60 giây |
| `src/game/world` | Hồ dựng từ dữ liệu khu vực: địa hình (`groundHeight` là hàm độ cao duy nhất), nước PBR đục, ánh sáng HDR, cây và lau sậy dựng bằng code, đồ vật từ quy trình asset |
| `src/game/player` | Nhịp input theo tick của server, dự đoán, hòa giải, làm mượt vị trí vẽ, hình nộm và chu kỳ bước |
| `src/game/fishing` | Input câu cá, trạng thái hiển thị suy từ message của server, dây và cần (chỉ để vẽ), phao, HUD lực căng |
| `src/game/audio` | Âm thanh tổng hợp bằng Web Audio, tham số suy từ trạng thái server |
| `src/game/camera` | Camera chính: góc nhìn thứ ba (mặc định), xoay bằng kéo chuột, không lọt xuống đất hay nước; góc nhìn thứ nhất là một chế độ của cùng camera (`thirdPerson`), bật bằng V hoặc cuộn bánh xe quá mức gần nhất, ẩn thân và đầu của chính mình theo layer (`src/game/layers.ts`), vẫn vẽ cần và tay cầm cần |
| `src/net` | `GameClient` (trạng thái kết nối, RTT), kiểm tra tên hiển thị, hỏi trạng thái server |
| `src/ui` | `GameCanvas` (cầu nối duy nhất giữa React và engine), bảng trạng thái, banner kết nối, chọn chất lượng |

Quy ước đã thành code:

- React chỉ mount và unmount engine. Hệ thống game đăng ký vào `engine.loop.register(system)`.
- Giá trị đổi mỗi frame được ghi thẳng vào DOM, không qua React state.
- Khi chưa vào phòng, nhân vật không đi được: vị trí luôn đi qua server.
- Kiểu message lấy từ `@ufj/game-protocol`; luật di chuyển lấy từ `@ufj/game-data/movement`.
- ESLint cấm import nguyên gói Babylon và cấm import từ `prototypes/`. Chỉ dùng WebGL2.

Phần thế thân, chưa phải asset cuối: nhân vật là hình nộm dựng từ khối cơ bản; cây và lau sậy dựng bằng code. Năm đồ vật quét đang ở trạng thái `checked`, chưa `approved`.

`apps/web-game/public/assets` được sinh bằng `node tools/assets/cli.mjs publish --to apps/web-game/public/assets --include-checked`; `public/env` chứa ảnh HDR, ảnh trời và texture nền (Poly Haven, CC0).

### `packages/game-data`

File JSON cho loài cá, thiết bị và khu vực, kèm `validate.mjs`, `geometry.mjs` (`isWalkable`, `inWater`, `worldBounds`: định nghĩa chuẩn của vùng đi được và vùng nước cho hồ và kênh, Phase 6; `validate.mjs` export lại) và `movement.mjs` (luật di chuyển tham chiếu). Mọi giá trị đang ở trạng thái `assumed`, lấy từ prototype Phase −1. Sức chứa người chơi là trường `maxPlayers` của từng khu vực.

**Phiên bản dữ liệu (Phase 7):** `datahash.mjs` và `internal/gamedata/datahash.go` tính cùng một sha256 trên byte thô của 5 file (`species, gear, zones, fishing, progression`). Client nhúng hash lúc build qua plugin Vite (`apps/web-game/scripts/gameDataHashPlugin.mjs`, module ảo `virtual:ufj-game-data-hash`, file `dist/game-data.sha256`) và gửi trong `JoinSession` (V3); server từ chối khi lệch hoặc rỗng (`REASON_GAME_DATA_MISMATCH`), trước khi động tới chỗ của tài khoản. Client bị từ chối vì phiên bản thì hiện nút Reload (kèm query phá cache) và tự thử lại mỗi 20 s trong 5 phút. Thư mục do `make-fixture.mjs` hoặc `gamedatatest` sinh có `fixture.json`; server từ chối khởi động trên nó trừ khi `GAME_DATA_ALLOW_FIXTURE=1` (chỉ `make server-short-day` và `make server-fixture` đặt cờ này). `/api/v1/version` trả `gameDataSha256` và `gameDataFixtures`. Code luật dùng chung client cũng chạy (`movement.mjs`, `geometry.mjs`, `bell.mjs` và file cục bộ chúng import) khóa bằng sha256 trong `rules.lock.json`: đổi code luật mà không tăng phiên bản protocol thì `npm test` fail; đổi dữ liệu thì không cần tăng. Thiết kế: `docs/design/phase-7-game-data-version.md`.

### `packages/game-protocol`

`proto/ufj/v1/game.proto` là hợp đồng duy nhất giữa client và server. `npm run generate -w @ufj/game-protocol` sinh code Go vào `services/server/internal/protocol` và TypeScript vào `gen/ts`. Message từ client chỉ mang input và ý định.

### Ngoài workspace

| Thư mục | Vai trò |
|---|---|
| `prototypes/feel` | Prototype bỏ đi của Phase −1. Mô hình fight ở `src/sim/fight.ts` là bản tham chiếu để viết lại bằng Go ở Phase 2 |
| `tools/assets` | Quy trình asset 3D (tải nguồn, giảm lưới, LOD, kiểm tra, render, trang duyệt) |
| `assets/` | Manifest và asset đã xử lý |

Hai thư mục đầu có `package.json` và `node_modules` riêng, không thuộc npm workspaces của gốc.

## Chạy

```bash
make install    # cài dependency JS
make db-up      # PostgreSQL trong Docker
make server     # server Go ở :8080
make web        # client ở http://localhost:5173
make check      # lint, test, build
```

## Phân chia quyền hạn (đích đến, chưa có code)

Server là bên duy nhất quyết định kết quả gameplay; client gửi input và hiển thị. Chi tiết ở PLAN.md mục 7 và 12. Phase 0 chưa có dữ liệu gameplay nào đi qua mạng.

## Luồng câu cá

Mô phỏng câu cá chỉ tồn tại ở server, trong `services/server/internal/fishing`. Client gửi ý định và vẽ lại thứ server gửi về.

1. **Ném**: client gửi `CastRequest` (hướng, lực; từ Phase 6 thêm `method` và `bait_id`, cả hai là ý định). Server tính điểm rơi, từ chối nếu đang câu, vừa câu xong chưa tới 1 giây, đang di chuyển, input không hợp lệ, điểm rơi không phải mặt nước, kỹ thuật khu vực không có (`REASON_METHOD_NOT_ALLOWED`), hoặc mồi khu vực không có hay không biết (`REASON_BAIT_NOT_ALLOWED`, kiểm theo `zones[].baits`).
2. **Chờ và cắn**: Fish AI (mục dưới) quyết định con cá nào tới mồi và lúc nào; cân nặng rút khi cá nhận mồi. Khi cá tới, tư thế phao được gửi **từng tick** trong `FishingState`; server không bao giờ gửi trước chuyển động tương lai, loài, cân nặng hay cửa sổ giật.
3. **Giật**: `StrikeRequest` được xét theo đồng hồ của server, có nới 0,1 giây ở cuối cửa sổ.
4. **Fight**: client gửi `ReelInput` khi trạng thái thu dây hoặc hãm thay đổi. Mỗi tick server chạy 2 bước mô hình (60 bước mỗi giây) và gửi lực căng, vị trí cá, dây đã ra, các cờ. Vị trí cá gửi đi (`fish_x/z`) chỉ để vẽ: từ 2026-12-14 nó là điểm nước gần nhất với điểm thô của mô hình (`fishing/fishview.go`, PLAN.md mục 16 "Fight ở nước hẹp"), nên cá không bao giờ được vẽ trên cạn; mô hình fight không đổi.
5. **Kết quả**: `FishingResult` do server quyết định. Loài chỉ lộ khi cá đã mắc câu, cân nặng chỉ lộ khi bắt được. Ngoại lệ có chủ đích (cá lóc, Phase 6): giật hụt (MISS_EARLY/MISS_LATE) báo loài qua `missed_species_id`, chỉ trong bản gửi chủ phao, không trong bản gửi cả phòng.

Trong lúc câu người chơi đứng yên: server vẫn nhận mỗi tick một `PlayerMove` nhưng coi hướng bằng 0.

Mô hình fight là bản viết lại của prototype Phase −1 và phải khớp từng số với `packages/game-data/testdata/fight-vectors.json` (36 trận, 24 tín hiệu cắn). Mọi hằng số nằm trong `packages/game-data/data/fishing.json`, `species.json` và `gear.json`.

Ngẫu nhiên: mỗi người câu có một luồng ChaCha8 với khóa từ `crypto/rand`. Bộ sinh 32 bit của prototype chỉ còn dùng để chạy vector.

Trên client, dây câu (24 đoạn, Verlet) và độ cong cần chỉ để hiển thị: chúng nhận lực căng và vị trí từ server và không có gì được đọc ngược lại.

## Fish AI

Nằm trong `services/server/internal/fish`, chạy 2 bước mỗi giây trong goroutine của phòng. Thiết kế và các mục tiêu đo: `docs/content/fish-ai/phase-3-fish-ai.md`.

- **Mật độ theo vùng**: `zones.json` khai báo các vùng sinh cảnh (vịnh thả mồi, mép sậy, ven bờ, thềm, nước sâu) và mật độ từng loài ở mỗi vùng. Không có cá thể nào tồn tại khi không có mồi.
- **Cá thể quanh mồi**: khi một phao rơi xuống, cá được sinh ra trong bán kính 14 m quanh nó theo mật độ tại chỗ (tối đa 40 con mỗi mồi). Mỗi phòng có một hồ cá chung cho mọi người chơi.
- **Trạng thái**: bơi quanh → nhận ra mồi → tiến lại → kiểm tra → nhận hoặc bỏ. Con cá nhận mồi được trao cho `fishing` qua `OfferBite(loài, cân nặng)`; từ đó mô hình cắn và fight của Phase 2 chạy như cũ.
- **Làm cá sợ**: phao rơi làm cá đang bơi quanh dạt ra; một cú giật xóa cá ở gần, trừ con đã khóa vào mồi của người khác.
- **Mồi theo loài (B1′, Phase 6, thăm dò)**: mỗi mồi có độ hấp dẫn theo loài trong `gear.json`; mồi mặc định của khu vực bằng 1 với mọi loài. Lần đầu một con cá vào bán kính để ý của một loại mồi có độ hấp dẫn dưới 1, nó rút một lần và giữ câu trả lời cho mọi mồi cùng loại (`fish/pond.go`, `eatsBait`). Dữ liệu thật chỉ có mồi cám; ngô chỉ có ở fixture `bait-probe`. Thiết kế: `docs/content/equipment/species-baits.md`.
- **Nước chung khi đông người (P8, Phase 6)**: vùng nước nằm trong đĩa của từ hai mồi đã lắng trở lên được đo theo ô 1 m; số cá trong đó hồi về tích phân mật độ với hằng số thời gian `fishAi.crowdBalanceTauS` (20 s), sinh thêm hoặc bớt cá lang thang. Không có nước chung thì luật không rút số ngẫu nhiên nào. Thiết kế và số đo: `docs/content/fish-ai/crowding.md`.
- **Dấu hiệu mặt nước** (`SurfaceSign`: gợn lăn tăn, bọt tăm, xoáy): thứ để người chơi đọc mặt hồ trong lúc chờ. Server gửi một dấu hiệu cho người chơi đứng cách nó dưới 20 m (`signs.viewM`), hoặc có phao của chính mình đang trên mặt nước cách nó dưới 6 m (`signs.floatViewM`). Xa mồi, dấu hiệu sinh theo thống kê từ mật độ vùng; gần mồi, nó đến từ cá thể thật.
- Dấu hiệu gần mồi mang kiểu của loài, nên người chơi tinh ý có thể đoán loài trước khi phao động. Đây là chủ ý: đọc nước là kỹ năng. Loài và cân nặng vẫn không được gửi dưới dạng dữ liệu trước khi mắc câu và bắt được.

Trên client, `src/game/signs` chỉ vẽ và phát tiếng cho dấu hiệu nhận được; sậy được đặt theo `features.reedArcs` trong dữ liệu để chỗ nhìn thấy sậy trùng với vùng mép sậy của server.

## Tài khoản và nhiều người chơi (Phase 4)

**Đăng nhập** (`internal/auth`, endpoint trong `internal/httpapi`):
- Tên đăng nhập + mật khẩu, băm argon2id; không có email, không có dịch vụ ngoài.
- Phiên là cookie httpOnly ký HMAC (`AUTH_TOKEN_KEY`), hạn 30 ngày. Đăng xuất tăng `users.session_epoch`, nên mọi phiên cũ của tài khoản mất hiệu lực và mọi kết nối bị đóng (4005). Không có bảng phiên.
- Giới hạn đăng nhập sai giữ trong bộ nhớ: theo cặp tên + IP, theo khối IP, làm chậm theo tài khoản; bucket theo khối IP trước login và register. Tên sai định dạng bị từ chối ngay, không băm.
- `/ws` chỉ nhận kết nối có cookie hợp lệ; tên hiển thị lấy từ tài khoản, client không gửi tên. `DATABASE_OPTIONAL=1` chỉ còn để kiểm server khởi động; đăng nhập và `/ws` trả 503.

**Một tài khoản một chỗ** (`internal/session`; từ Phase 6 là một chỗ trên toàn server, xem "Nhiều khu vực" bên dưới):
- Kết nối mới của cùng tài khoản vào cùng khu vực tiếp quản chỗ cũ (kết nối cũ nhận 4004). Vào khu vực khác thì chỗ cũ bị xóa trước (4004, cá đang mắc thành ABANDONED) và chỗ mới bắt đầu ở điểm xuất phát. Kết nối lại tự động gửi `no_takeover`, nên không đá được tab đang chơi.
- Bốn trạng thái theo luồng `PlayerMove` và mọi message: có mặt, không điều khiển (quá 0,5 giây), tab ẩn (chỉ còn Ping; giữ chỗ 5 phút), mất kết nối (không có gì trong 5 giây; giữ chỗ 20 giây). Thông số ở khối `session` của `fishing.json`.
- Khi người chơi không có mặt, trận kéo cá **đóng băng** nguyên trạng (`Angler.SetFrozen`); chờ cắn và đang cắn vẫn chạy. Hết chỗ thì kết quả `ABANDONED`, không lưu cá, rời hồ (4006).

**Người chơi khác:** server gửi `PlayerState` và `FishingState` của mọi người mỗi tick (khoảng 300 B mỗi snapshot với 8 người). Client (`src/game/remote`) nội suy người khác 100 ms về quá khứ, vẽ mannequin, bảng tên, cần, dây, phao; chỉ khi cá lên bờ mới hiện dòng thông báo cho cả hồ và cá trong tay người đó.

**Lưu cá:** khi cá lên bờ, room nộp bản ghi cho `store.CatchWriter` (goroutine riêng, hàng đợi 4096, không chặn tick). `catch_id` do server sinh và UNIQUE nên ghi lại không bị trùng. Lỗi tạm thời của database được thử lại; lỗi vĩnh viễn thì log kèm bản ghi rồi bỏ. Khi tắt server, hàng đợi được ghi hết trước khi đóng database. "Cá của tôi" đọc từ `/api/v1/me/catches`.

## Sổ cá và kỷ lục (Phase 5)

Thiết kế: `docs/design/phase-5-journal.md`; nội dung: `docs/content/progression/phase-5-journal-and-hooks.md`.

- **Dữ liệu:** `packages/game-data/data/progression.json` (lớp cỡ Thường / Đẹp / Cúp theo tỉ lệ trong khoảng cân nặng của loài; dấu mốc) và `journalHints` trong `zones.json`. `progression.lock.json` chặn lúc build mọi thay đổi làm người chơi mất hạng hay dấu mốc đã có (chỉ được nới).
- **Server:** package `internal/progress` (thuần) tính hạng, kỷ lục cá nhân, dấu mốc; dùng chung cho phòng và endpoint. Hạng không lưu trong DB, tính lại từ `weight_g`.
- **Trong phòng:** sổ cá của mỗi chỗ ngồi được nạp ngoài vòng tick (một lần nạp cho mỗi tài khoản), gộp cả bản ghi `CatchWriter` chưa ghi xong. `FishingResult` có `weight_class` (cả hồ thấy); `CatchNews` (kỷ lục mới, dấu mốc mới) chỉ gửi cho chủ phao.
- **Endpoint:** `GET /api/v1/me/journal`, một lần đọc mỗi tài khoản, cache 5 giây, bỏ cache khi có cá lên bờ.
- **Client:** phím J mở sổ cá; HUD hiện hạng; thông báo hồ có huy hiệu Cúp; dòng "kỷ lục cá nhân mới" và âm báo chỉ cho chính mình. Client không tự tính hạng.
- **Mô phỏng** (`TestJourneyMeasure`, bot giật hoàn hảo nên là cận dưới): trung vị tới con Cúp đầu tiên 7,0 phút ở bến, 22,8 phút ở thềm, 27,7 phút ở mép sậy (đo lại 2026-12-15 sau bản sửa luật P4; trước đó khoảng 8 / 28 / 37 phút; đó là số 200 lượt mặc định, với 1 000 lượt là 7,4–7,6 / 23,8–24,2 / 31,7–32,6 phút, `phase-5-journal-and-hooks.md` mục 2.1). Bot vẫn không làm đứt dây hay tuột cá lần nào.

## Ngày/đêm và thời tiết (Phase 6, đang làm)

Thiết kế: `docs/design/phase-6-day-night-weather.md`; nội dung: `docs/content/world/day-night-weather.md`.

- **Đồng hồ:** server giữ giờ trong ngày (ngày 2400 s; bình minh / ngày / chạng vạng / đêm bắt đầu ở 0 / 0,15 / 0,55 / 0,70). `WorldClock` gửi trong Welcome và khi lệch ≥ 0,5 s; client chỉ nội suy, không tự quyết buổi. `make server-short-day` dùng ngày 120 s để thử nhanh.
- **Fish AI:** `Pond` nhận giờ làm đầu vào (không đọc đồng hồ). Mật độ theo buổi (`densityAt`: nền / chạng vạng–bình minh / đêm) trộn trong 120 s; cá lang thang được thêm hoặc bớt khi mật độ đổi. Dữ liệu trong `packages/game-data` (`internal/gamedata/world.go`).
- **Thời tiết:** package `internal/weather`, chuỗi Markov theo khe 600 s tính từ 00:00 UTC bằng HMAC-SHA256, không giữ trạng thái; gửi `WeatherState` trong Welcome và `WeatherChanged` khi đổi. Thời tiết chỉ đổi hình và âm, không đổi gameplay.
- **Client:** `src/game/world/sky/` (trời Preetham, probe phản chiếu chỉ vẽ trời làm lại theo lịch, sao/trăng, `SkyClock` giữ pha khi nối lại), `world/rain/` (gợn mưa qua plugin vật liệu; hạt mưa GPU chỉ ở High), que phát sáng trên phao ban đêm, âm nền tổng hợp (`audio/ambience.ts`). Phần trời tải động để chunk chính dưới 2000 kB. Probe lỗi thì dùng ánh sáng dự phòng và báo trong `problems`.
- **Kiểm chứng:** `TestPeriodTrack`, `TestRecastAroundPeriodChange`, `TestJourneyD3` (Go); `scripts/contrast-shots.mjs` đo tương phản phao, dấu hiệu và bóng cá theo buổi × thời tiết; `smoke.mjs --day-cycle`.

## Câu đáy (Phase 6)

Thiết kế: `docs/design/phase-6-bottom-fishing.md`. Đề xuất: `docs/content/techniques/bottom-fishing.md`. Quyết định: PLAN.md mục 2.5 và 16.

- **Client:**
  - Chọn kỹ thuật bằng phím B hoặc nút HUD, chỉ khi idle.
  - Gửi `CastRequest.method`, là ý định chọn đồ câu.
- **Server:**
  - Kiểm `method` theo `zones[].methods`.
  - Dựng tín hiệu đầu cần bằng `fishing.MakeBottomBiteScript` (chỉ trục Dy, cửa sổ bằng câu phao cùng loài).
  - Gửi `FishingState.method` và `tip_dy` (tư thế của tick hiện tại, chỉ khi BITING).
  - Fish AI không đổi.
  - Người câu đáy không nhận dấu hiệu qua nhánh "quanh phao của mình" (G1).
- **Client trình bày:**
  - Cần gác trên cọc; ngọn sơn võng theo `tip_dy`, độ võng dồn ở đoạn ngọn.
  - Chuông: `@ufj/game-data/bell` chạy trên chuỗi `tip_dy` theo tick server, không theo frame. Tiếng tổng hợp bằng WebAudio, có hạ âm nền.
  - Inset nhìn ngọn từ bên hông; camera "chờ đáy"; pitch góc nhìn thứ nhất khi gác cần.
- **Kiểm chứng:**
  - Golden trace câu phao ở hai tầng Angler và room.
  - Vector đầu cần do Go sinh, `bell.test.mjs` chạy luật chuông và bộ phân loại trên đó.
  - Luật nhịp chuông trong `validate.mjs`.

## Nhiều khu vực (Phase 6, Bước 0 của sông)

Thiết kế: `docs/design/phase-6-river-step0.md`.

- **Hình học dùng chung.** Go `gamedata/geometry.go` và JS `packages/game-data/geometry.mjs`:
  - `World` là union của hồ (ellipse, chuyển nguyên văn, giữ từng bit) và kênh thẳng (hệ `(s, n)`, `walkNM`, khối rắn);
  - các hàm `Walkable`, `InWater`, `Bounds`;
  - vùng habitat `strip`/`rect` cho kênh.
- **Mỗi tài khoản một chỗ trên toàn server** (`session/seats.go`):
  - sổ chỗ ngồi trong `Manager` và cổng theo tài khoản;
  - phòng cũ đuổi người chơi (`cmdEvict`, mã 4004) trước khi phòng mới nhận;
  - `room.remove` nhả chỗ theo token.
- **Client:**
  - chọn khu vực qua `?zone=` và tải lại trang (`world/zone.ts`, `ui/ZonePicker.tsx`; nút chỉ hiện khi có từ hai khu vực);
  - cảnh kênh graybox trong `terrain.ts` và `lakeScene.ts`.
- **Dữ liệu thật vẫn chỉ có hồ.** Kênh có ở fixture `flat-channel`.

## Giới hạn đã biết

- Vào lại sau khi hết thời gian giữ chỗ là xuất hiện ở điểm spawn; server khởi động lại thì mất mọi chỗ và trận đang dở.
- Quên mật khẩu là mất tài khoản (chưa có cách khôi phục).
- Giới hạn đăng nhập mất khi server khởi động lại. Sau reverse proxy phải đặt `TRUSTED_PROXIES`, không thì mọi người dùng chung một IP; người chơi sau CGNAT (di động, trường học) vẫn chung một địa chỉ. Khoảng 40 khối IP có thể làm đăng nhập trả 503 trong khoảng 25 giây mỗi 15 phút.
- Chrome có thể giãn timer khi tab ẩn lâu; chưa đo trên trình duyệt thật.
- Một bot chỉ phản ứng với thứ nó thấy vẫn giật trúng gần như mọi lần và chọn được loài; xem `docs/content/backlog.md`.
- Cân bằng của mô hình fight chưa qua playtest; một chính sách đơn giản thắng mọi trận.
- Image Docker của server build được lần đầu 2026-12-15 (`docker build -f services/server/Dockerfile .` từ gốc repo, 25,6 MB, chạy bằng `nonroot`), chạy được trên database dev (`/readyz` ok, hash game-data trong image trùng dữ liệu thật). Từ sau review bảo mật: `version` và `commit` là build arg (`VERSION`, `COMMIT`), `phase` là "7", `docker-compose.yml` truyền `AUTH_TOKEN_KEY`, `WS_ALLOWED_ORIGINS` và `TRUSTED_PROXIES` (thiếu khóa hay origin thì server không khởi động). Base image ghim theo digest từ 2026-12-16. Build lại cùng ngày (25,8 MB) và chạy như ở production: container trên mạng compose `ufj_default`, cổng publish ở 127.0.0.1, nginx trên máy, cookie Secure, khóa ngẫu nhiên. Với `TRUSTED_PROXIES=127.0.0.1/32`, mọi request bị tính là gateway `172.24.0.1` và server ghi WARN ngay request đầu; với `TRUSTED_PROXIES=172.24.0.1/32`, server thấy đúng địa chỉ client mà nginx ghi.
- FPS trên GPU thật mới đo headless; chưa ai nghe âm thanh. Đo 2026-12-18 bằng `fps.mjs --mode=headless-gpu` (ANGLE GL) trên GTX 1080 với driver NVIDIA 580.196.07, Chrome 159, canvas 1920×993, server giả: Low và High đều 59,6–60 FPS ở bốn cảnh, p99 16,8 ms (headless khóa ở 60); bỏ khóa nhịp (`--disable-gpu-vsync --disable-frame-rate-limit`, bản sao script) thì 304–560 FPS, cảnh nặng nhất High đêm mưa 3,3 ms median. ANGLE Vulkan headless chỉ khoảng 30 FPS ở cả Low lẫn High, giới hạn ở đường trình bày khung chứ không phải tải vẽ; Chrome trên Linux mặc định dùng GL. Chưa đo được có cửa sổ (màn hình đang khóa thì compositor không trình bày khung), nên FPS qua compositor của desktop còn nợ. Số cũ, đo 2026-12-15 bằng `apps/web-game/scripts/fps.mjs --mode=headless-gpu` trên GTX 1080 chạy driver nouveau (Mesa, không tăng được xung nhịp nên card chạy ở xung khởi động), canvas 1920×993, server giả: Low 26–30 FPS, High 22–26 FPS ở bốn cảnh (bờ, chờ phao, đêm mưa, fight). Đây là cận dưới của máy này, chưa phải số của GPU thật; mục tiêu PLAN.md 11.1 là 60 FPS desktop. Một lượt headed bị khung hình 14–130 s vì cửa sổ không hiện trên màn hình (Wayland), nên script coi khung hình trên 1 s là trang ngừng vẽ.
- Mọi con số của Fish AI là giả định, chỉ được đo bằng mô phỏng; chưa có người thật nào chơi thử. Người đang câu nhận khoảng 8–12 dấu hiệu mỗi phút, chưa biết như vậy có quá dày không.
- Ảnh chụp trên trình duyệt headless cho thấy gợn lăn tăn ở xa khó thấy; xoáy thì rõ.
- Khu vực kênh (fixture):
  - Cá đang bơi tới mồi có thể đi xuyên qua kè, vì steering không kiểm `InWater`. Chỉ ảnh hưởng hình, không đổi kết quả; để Bước 1. Lúc fight thì không còn: từ 2026-12-14 vị trí cá gửi đi là điểm nước gần nhất (`fishing/fishview.go`), nhưng cá vẽ ra có thể đứng im ở bờ (PLAN.md mục 16.1).
  - Đổi chỗ câu khi đang fight thì mất con cá. Picker có cảnh báo nhưng không hỏi xác nhận.
  - Vào khu vực đầy sau khi đã bị đuổi khỏi khu vực cũ thì chỗ cũ mất.
- Câu đáy:
  - Chưa ai nghe tiếng chuông (headless tắt tiếng).
  - Chưa playtest; độ khó so với câu phao chỉ đo bằng bot proxy.
  - Trên Chrome headless (khoảng 10 FPS) bot hay giật muộn nên rô phi trộm mồi.
  - Khi khung hình khựng, tiếng chuông nhẹ quá hạn hơn 0,25 s bị bỏ; tiếng "keng" và "cạch" mới nhất luôn được giữ.
  - Cọc và chuông là hình khối dựng bằng code, chưa qua quy trình asset.
- Phase 6: D4 không còn giới hạn đã biết từ 2026-12-14 (`d4KnownGaps` rỗng; chép ở thềm lúc bình minh→ngày từng lệch +8,7, sau bản sửa luật P4 còn +1,5). Tương phản theo buổi và thời tiết (cổng v2.4, đo 2026-12-08):
  - Bóng cá ở cảnh chính: sau bản sửa 2026-12-09 (lấp lánh giảm theo mây, lưng cá màu đen; miễn gate khi tối), còn 1 dòng hỏng ở tập giữ lại: buổi sáng âm u, High, 18 px. Người dùng chấp nhận (2026-12-09); playtest quyết có cần bóng đậm hơn không.
  - Lúc hoàng hôn, trời quang tối hơn trời âm u.
  - Sàn đêm chỉ cao hơn ngưỡng khoảng 0,5 % ở Low.
  - Mọi số đo đều từ SwiftShader, chưa đo trên GPU thật. Kết quả chi tiết ở `docs/design/phase-6-readability.md` mục 3.

## Việc sau Phase 5

- Economy, nâng cấp thiết bị, hộp lưỡi và bảng xếp hạng đã dời ra (PLAN.md Phase 5 và `docs/content/backlog.md`): cần chống bot, fight có thể thua, và playtest.
- Phần còn lại của Phase 6 (World Expansion) theo PLAN.md mục 15, sau hạng mục ngày/đêm.
