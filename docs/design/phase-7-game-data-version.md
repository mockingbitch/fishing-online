# Phase 7 – Phiên bản game-data giữa client và server, chặn fixture ở production: thiết kế interface

- **Nguồn:** agent `game-architect`, 2026-12-15.
- **Nợ được trả:** `docs/content/backlog.md`, mục "Nợ đưa sang chuẩn bị phát hành", hai dòng "Hash nội dung game-data giữa client và server" và "Chốt chặn fixture ở server production".
- **Quyết định:** PLAN.md mục 15 (Phase 7) và mục 16 dòng "Thứ tự Phase 7" xếp việc này vào nhóm hạ tầng làm trước. Không đổi quyết định nào ở mục 16.
- **Trạng thái:** review đối kháng thiết kế xong 2026-12-15 (hai reviewer): 0 BLOCKER, 2 MAJOR, 11 MINOR, 5 NIT. Đã sửa trong tài liệu này; mục 13 ghi các thay đổi và **thắng các mục trước khi mâu thuẫn**. Đã cài 2026-12-15 (server, dữ liệu dùng chung, client); review đối kháng bản cài cùng ngày: 0 BLOCKER, 1 MAJOR (khóa luật, sửa ở 13.3), các MINOR đã sửa.

## 1. Vấn đề

- Server đọc `GAME_DATA_DIR` lúc chạy. Client nhúng dữ liệu lúc build bằng Vite; `vite-alt` nhúng thư mục fixture qua `UFJ_GAME_DATA_DIR`. Không bên nào so phiên bản với bên kia.
- Hậu quả: client cũ còn trong cache, hoặc server chạy fixture với client thường, sẽ vẽ sai buổi, kêu chuông sai, dự đoán di chuyển lệch mà không báo lỗi gì.
- Server chạy được với bất kỳ `GAME_DATA_DIR` nào qua validate, ghép với bất kỳ `DATABASE_URL` nào.
  - Fixture `snakehead-lake` dùng id của hồ thật, nên stamps cá lóc được ghi vĩnh viễn vào database.
  - `catch_records` không có cột phiên bản dữ liệu.

## 2. Hash tính trên cái gì

- **Đầu vào:** đúng 5 file server đọc, theo thứ tự cố định `species, gear, zones, fishing, progression`. Thứ tự này trùng `DATA_FILES` trong `fixtures.mjs`.
  - `progression.lock.json` và file đánh dấu fixture không nằm trong hash.
- **Hash trên byte thô trên đĩa, không chuẩn hóa.** Các trường chỉ là tài liệu (`source`, `note`, `balanceStatus`) vẫn được tính.
- **Công thức:**
  ```
  manifest = "ufj-game-data/1\n" + với mỗi f theo thứ tự: f + ".json " + hex(sha256(bytes_f)) + "\n"
  game_data_sha256 = hex(sha256(manifest))   // chữ thường, 64 ký tự
  ```
- **Lý do không chuẩn hóa JSON:** muốn Go và JS ra cùng một giá trị thì phải khớp cách in số và cách escape ở hai phía. `encoding/json` của Go escape `<`, `>`, `&`, U+2028, in được `-0`, và từ Go 1.22 in `\b`, `\f`. Byte thô thì hai phía tự trùng nhau.
- **Cái giá:** sửa một dòng `note` cũng bắt mọi client tải lại. Chấp nhận được, vì client và server build từ cùng một commit.
- **Line ending:** thêm `.gitattributes` với dòng `packages/game-data/data/*.json text eol=lf`, để checkout trên Windows không đổi byte.

## 3. Tính ở đâu

### 3.1. Server

`gamedata.Load` hash chính các byte `raw` nó đã đọc để parse, không đọc file lần hai, và gán vào trường mới `Data.Hash string`. Code mới:

- `gamedata.DataFiles = []string{"species","gear","zones","fishing","progression"}`;
- `func HashFiles(raw map[string][]byte) (string, error)`, báo lỗi khi thiếu file.

### 3.2. Client (lúc build, plugin Vite)

Plugin `apps/web-game/scripts/gameDataHashPlugin.mjs` cung cấp virtual module `virtual:ufj-game-data-hash`, nội dung `export default "<hex>"`.

- Ở hook `load`, với mỗi file trong 5 file, plugin gọi `this.resolve('@ufj/game-data/<name>', <root>/src/main.tsx)`. Lệnh resolve đi qua alias, nên plugin hash đúng file mà bundle nhúng vào. Với `vite-alt` có `UFJ_GAME_DATA_DIR`, nó tự hash thư mục fixture.
- Plugin đọc byte, gọi hàm hash dùng chung, và gọi `this.addWatchFile(id)` cho mỗi file.
- Plugin chỉ đăng ký trong `vite.config.ts`. `vite-alt` thừa hưởng qua `mergeConfig`.
- Khai báo kiểu: thêm `declare module 'virtual:ufj-game-data-hash'` vào `src/vite-env.d.ts`.

### 3.3. Hàm hash dùng chung phía Node

- File `packages/game-data/datahash.mjs` cùng `datahash.d.mts`, và export `"./datahash"` trong `package.json`.
- Nội dung:
  - `export const HASH_FILES`;
  - `export function hashDataFiles(files: Record<string, Uint8Array>): string`;
  - `export function hashDataDir(dir): string`.
- Chỉ Node dùng (plugin Vite và test). Trình duyệt không tính hash.

## 4. Ai so: server so, client gửi hash trong message đầu

Không làm theo hướng "hash trong `Welcome`" ghi ở backlog, vì hai lý do:

1. Client cũ trong cache được build trước thay đổi này, nên không có code so một trường mới. Chỉ server từ chối được nó.
2. Server phải từ chối trước khi `Manager.Join` đuổi chỗ cũ của tài khoản ở khu vực khác. Nếu so sau `Welcome` thì chỗ cũ đã mất.

Không chặn ở HTTP (`/api`):

- Đăng nhập, đăng ký và sổ cá không làm sai trạng thái server.
- Không vào hồ được thì người chơi vẫn thấy biểu ngữ báo lỗi.
- Cái giá: sổ cá của client cũ có thể hiển thị lệch cho tới khi người chơi tải lại trang.

## 5. Protocol (`packages/game-protocol/proto/ufj/v1/game.proto`)

```proto
enum ProtocolVersion { ... PROTOCOL_VERSION_V3 = 3; }   // V3: JoinSession.game_data_sha256 bắt buộc và phải khớp
message JoinSession { ... string game_data_sha256 = 5; } // hex chữ thường 64 ký tự; khai báo, không phải kết quả
message JoinRejected { enum Reason { ... REASON_GAME_DATA_MISMATCH = 6; } }
```

- **Thứ tự kiểm** trong `Manager.Join`: phiên bản, rồi hash, rồi khu vực. Cả ba nằm trước `lockUser` và `evict`. Thứ tự này ghi trong chú thích ở proto và ở `Manager.Join`. `room.join` không kiểm hash.
- **Tương thích:**
  - Client V2 cũ nhận `REASON_PROTOCOL_VERSION`. Nó đã có câu "This client is out of date. Reload the page to update.". Vì vậy mới tăng lên V3: nếu chỉ từ chối khi trường rỗng, client cũ không biết lý do 6 và chỉ hiện "The server refused the connection.".
  - Client V3 gặp server V2 sẽ thấy câu "client cũ". Câu này sai, nhưng chỉ xảy ra lúc dev, vì chưa có bản production nào.
- **Chống gian lận:** client sửa đổi có thể gửi hash đúng mà vẫn dùng dữ liệu đã sửa. Không sao, vì mọi kết quả do server tính. Hash chỉ giữ cho client trung thực nhất quán với server; nó không phải biện pháp chống gian lận. Chú thích trong proto phải nói đúng như vậy.

## 6. Server, phần còn lại

- `session.JoinRequest` có thêm `GameDataSHA256 string`, là đầu vào không tin được. `wsapi/handler.go` điền nó từ `j.GetGameDataSha256()`.
- `NewManager` lưu `m.dataHash = data.Hash` và so bằng chính xác từng ký tự.
- Khi lệch: log mức Info `"join rejected: game data mismatch"` với `user_id`, hash của server và hash của client. Hash của client chỉ được log khi đúng dạng 64 ký tự hex; ngược lại log `"invalid"` cùng độ dài.
- `CurrentProtocolVersion` lên V3.
- `cmd/wsprobe`:
  - gửi V3;
  - lấy hash từ `GET /api/v1/version`. Probe là công cụ thử server nên nó tin dữ liệu của server; client thật không được làm vậy;
  - cờ `-game-data-sha256` để ghi đè.
- `httpapi.BuildInfo` có thêm `GameDataSHA256 string` (`json:"gameDataSha256"`), để bước deploy đối chiếu với bản build client.

## 7. Chặn fixture ở server production

### 7.1. Đánh dấu dữ liệu fixture

Hiện `make-fixture.mjs` không ghi dấu gì, và `note` của patch bị bỏ khi áp. Thay đổi:

- `make-fixture.mjs` ghi thêm `fixture.json` cạnh 5 file, nội dung `{"fixtures":["snakehead-lake","ten-minute-day"]}`.
- Mỗi file ghi ra file tạm rồi `rename`, để hai server dùng chung một thư mục không đọc phải file đang ghi dở.
- `gamedatatest.FixtureDir`, `ShortDayDir` và `FastBiteDir` cũng ghi file này.
- `gamedata.Load` đọc `fixture.json` nếu có và parse chặt:
  - object chỉ có đúng key `fixtures`;
  - giá trị là mảng không rỗng gồm các tên kebab-case;
  - sai định dạng thì báo lỗi.

  Kết quả nằm ở `Data.Fixtures []string`, bằng nil khi không có file.
- `cp *.json` copy theo cả file đánh dấu.

### 7.2. Cờ cho phép

- Biến môi trường `GAME_DATA_ALLOW_FIXTURE`, nhận `1`, `true`, `0`, `false` như `DATABASE_OPTIONAL`. **Mặc định tắt.** Ánh xạ vào `config.Config.GameDataAllowFixture bool`.
- Không thêm khái niệm môi trường chung kiểu `UFJ_ENV`. Không suy ra từ `AUTH_COOKIE_SECURE`, vì như vậy là ràng ngầm hai thứ khác nghĩa.
- Trong `run()`, ngay sau `gamedata.Load` và trước khi mở database:
  - Có fixture mà cờ tắt: dừng với lỗi `game data (GAME_DATA_DIR=…): fixture data (snakehead-lake): refused; development sets GAME_DATA_ALLOW_FIXTURE=1`.
  - Mọi lần khởi động: log `"game data loaded"` kèm `dir`, `zones`, `sha256`, `fixtures`.
  - Khi đang chạy fixture: thêm một dòng Warn.
- Makefile:
  - `server-short-day` và `server-fixture` export `GAME_DATA_ALLOW_FIXTURE=1`;
  - bỏ `mktemp`, ghi vào đường dẫn cố định `$(CURDIR)/.cache/game-data/$(FIXTURE)` (short-day dùng `.cache/game-data/short-day`), rồi in gợi ý `UFJ_GAME_DATA_DIR=<dir>` cho `vite-alt`;
  - thêm `.cache/` vào `.gitignore`;
  - `make server` không đổi.

### 7.3. Lưu hash vào database: cột trên `game_sessions`

- `sessionID` là một lần chạy của một phòng trong một process (`room.go`), nên hash không đổi suốt session. Từ một catch, truy ra hash qua `session_id`.
- Không thêm bảng mới; thêm bảng phải qua `/decision` theo `.claude/rules/server.md`.
- Migration `services/server/internal/store/migrations/0003_game_data_hash.sql`:
  ```sql
  ALTER TABLE game_sessions ADD COLUMN game_data_sha256 text
    CHECK (game_data_sha256 ~ '^[0-9a-f]{64}$');   -- NULL cho các dòng trước 0003
  ```
- `store.CatchRecord` có thêm `GameDataSHA256 string`, đưa vào `LogValue`. `room.recordCatch` điền trường này từ hash mà Manager truyền vào room.
- `InsertCatch` ghi `NULLIF($4, '')` vào `game_sessions`. Như vậy hash rỗng (dữ liệu tạo tay trong test) không thành lỗi vi phạm CHECK. Lỗi đó thuộc lớp 23, mà `classifyWriteError` coi lớp 23 là lỗi vĩnh viễn và làm mất cá.

## 8. Client

- **Gửi join** (`src/net/gameClient.ts`): `sendJoin` gửi V3 và `gameDataSha256`. Giá trị lấy từ option `gameDataSha256`, mặc định import từ `src/net/gameDataVersion.ts` (re-export virtual module), để test tiêm được giá trị khác.
- **Lý do từ chối mới:**
  - `RejectReason` thêm `'game-data-mismatch'`; `REJECT_REASONS[JoinRejected_Reason.GAME_DATA_MISMATCH]` ánh xạ tới nó.
  - Câu hiển thị trong `src/ui/connectionText.ts`: "This game version does not match the server. Reload the page to update."
- **Nút bấm:** với `protocol-version` và `game-data-mismatch`, đặt `canRetry: false` và thêm `canReload: true`. Biểu ngữ hiện nút Reload gọi `location.reload()`.
- **Không lặp kết nối lại:** `reconnect.ts` đã chuyển mọi `rejected`, trừ `already-playing`, sang `manual`.
- **Bản DEV:** `console.warn` in hash và gắn `__ufjDebug.gameDataSha256`.
- **Server giả:** `fakeServer.ts`, `fakeBot.ts` lên V3. Fake server chỉ kiểm phiên bản.

## 9. Bất biến

- **1, 2, 5:** không đụng simulation. Hash là khai báo phiên bản, không phải kết quả. Server quyết định chấp nhận hay từ chối.
- **7:** dữ liệu vẫn nằm trong `packages/game-data`. Fixture đi qua cùng phần validate. File đánh dấu chỉ cho server biết để từ chối, không phải công tắc gameplay ẩn.
- **8:** không thêm service, Redis hay bảng.
- **9:** biểu ngữ chỉ đổi khi trạng thái kết nối đổi.
- **Quy tắc protocol:** không đổi và không tái dùng số trường. Trường 5 của `JoinSession` còn trống (2 đã reserved; 1, 3, 4 đang dùng). Code sinh ra được sinh lại trong cùng thay đổi.
- **Quy tắc server:** hash tính lúc nạp dữ liệu, không trong tick. Ghi database vẫn nằm ngoài tick. Lỗi dữ liệu dừng process lúc khởi động.

## 10. Rủi ro

- **Quy trình dev vỡ có chủ ý.** Server short-day hoặc fixture chạy với client thường giờ bị từ chối, vì `make-fixture` ghi lại cả 5 file bằng `JSON.stringify` nên byte khác dữ liệu gốc. Từ nay `vite-alt` phải chạy kèm `UFJ_GAME_DATA_DIR=.cache/game-data/<FIXTURE>`.
- **Thư mục fixture do Go tạo (`gamedatatest`) và do JS tạo khác byte**, nên khác hash. Không ghép client JS với server chạy thư mục do Go tạo.
- **"Reload" chỉ có tác dụng khi `index.html` không bị cache.** Bước deploy phải phục vụ `index.html` với `Cache-Control: no-cache`.
- **File đánh dấu chỉ chặn nhầm lẫn, không chặn cố ý.** Dữ liệu sửa tay, hoặc thư mục đã xóa `fixture.json`, vẫn chạy được; khi đó chỉ còn hash được log và lưu để truy lại. Ghim hash mong đợi ở production qua biến môi trường là việc chưa làm.
- **Cờ cho phép có thể bị bật nhầm ở production.** Không có lớp chặn thứ hai.
- **Hash công khai** qua `/api/v1/version` và `JoinSession`. Nó chỉ giúp xác nhận một bản `species.json` đoán trước, nên coi là không đáng kể.

## 11. Cố ý không làm

- JSON chuẩn hóa, hoặc bỏ các trường tài liệu khỏi hash.
- So ở phía client qua `Welcome`.
- Chặn `/api` khi lệch.
- Biến `UFJ_ENV` chung.
- Ghim hash ở production.
- Lưu tên fixture vào database.
- Cột trên `catch_records`, hoặc bảng phiên bản riêng.
- Nạp lại dữ liệu nóng khi server đang chạy.

## 12. Thứ tự cài và kiểm

1. **Protocol:** sửa proto, rồi `npm run generate -w @ufj/game-protocol` và `npm test -w @ufj/game-protocol`.
2. **Hash dùng chung:**
   - `datahash.mjs`, `.d.mts`, export trong `package.json`;
   - vector `testdata/datahash-vectors.json` gồm byte base64 có UTF-8 tiếng Việt, CRLF, file rỗng, file thiếu newline cuối, kèm hex mong đợi;
   - `datahash.test.mjs`;
   - `make-fixture.mjs` ghi `fixture.json` và ghi file theo kiểu tạm rồi `rename`;
   - `.gitattributes`.
3. **Go:**
   - `internal/gamedata/datahash.go`; `Load` điền `Hash` và `Fixtures`;
   - `gamedatatest` ghi file đánh dấu;
   - `config`; `cmd/server/main.go` (chặn, log, `BuildInfo`);
   - `session` (`JoinRequest`, `Manager.Join`, hash vào room, `recordCatch`); `wsapi/handler.go`;
   - `store` (migration 0003, `CatchRecord`, `InsertCatch`);
   - `cmd/wsprobe`; Makefile, `.gitignore`.

   Test:
   - Go đọc cùng vector với JS và ra cùng hex;
   - `Load` hash đúng các byte đã parse;
   - `fixture.json` sai định dạng làm `Load` báo lỗi;
   - `run()` từ chối fixture khi không có cờ, trước khi mở database;
   - thứ tự lý do từ chối: V2 nhận PROTOCOL_VERSION; V3 với hash sai nhận GAME_DATA_MISMATCH, và chỗ của tài khoản ở khu vực khác không bị đuổi;
   - PostgreSQL: cột được ghi; hash rỗng thành NULL và không mất cá.
4. **Client:**
   - plugin Vite và khai báo kiểu;
   - `gameDataVersion.ts`, `gameClient.ts`;
   - `connectionText.ts` và nút Reload;
   - `fakeServer.ts`, `fakeBot.ts`;
   - chú thích ở `vite-alt`;
   - `smoke.mjs --expect-reject=game-data-mismatch`.

   Test vitest:
   - virtual module bằng `hashDataDir(packages/game-data/data)`;
   - `JoinSession` mang V3 và hash;
   - lý do 6 ra đúng câu hiển thị và nút Reload.
5. **Kiểm trên trình duyệt:**
   1. `make server` + `make web` + smoke: đạt.
   2. Server short-day + `vite-alt` không có `UFJ_GAME_DATA_DIR` + `smoke --expect-reject=game-data-mismatch`: exit 0, có ảnh biểu ngữ.
   3. Như trên nhưng `vite-alt` có `UFJ_GAME_DATA_DIR=.cache/game-data/short-day` + `smoke --day-cycle`: đạt.
   4. `GAME_DATA_DIR=.cache/game-data/snakehead-lake make server` không có cờ: exit 1 với "fixture data".
   5. `wsprobe -scenario fish` vẫn câu được.
   6. `make check`.
6. **Tài liệu:**
   - PLAN.md mục 7.2 (V3) và mục 9 (`game_sessions.game_data_sha256`);
   - `docs/ARCHITECTURE.md`;
   - `.env.example`;
   - backlog;
   - các dòng lệnh dev trong CLAUDE.md.

## 13. Review đối kháng thiết kế (2026-12-15) và thay đổi

Hai reviewer: A (bất biến, gian lận, tính đúng, hiệu năng), B (trải nghiệm, phạm vi, kiểm chứng). Phần đứng vững: thứ tự kiểm trước `lockUser`/`evict`; trường 5 và lý do 6 còn trống; hash byte thô; plugin Vite resolve đúng file bundle nhúng vào, cả qua alias của `vite-alt` (A chạy thử với Vite 8.4.0, dev và build); NULLIF tránh lỗi lớp 23; hash không phải chốt chống gian lận.

| Phát hiện | Mức | Phán quyết | Thay đổi |
|---|---|---|---|
| Checklist playtest (`docs/playtests/2026-12-09-facilitator-checklist.md` bước 4) chạy fixture bằng `make server`, sẽ bị từ chối giữa buổi playtest (A, B) | MAJOR | Xác nhận (dòng 81) | 13.1 |
| Lệch phiên bản lúc deploy: client mới gặp server cũ thì Reload không cứu, câu hiển thị sai; CDN giữ `index.html` cũ thì Reload quay vòng; bản build client không cho biết hash (A, B) | MAJOR | Xác nhận: server không phục vụ file tĩnh, nên client và server deploy tách nhau | 13.2 |
| Hash không phủ code luật dùng chung (`movement.mjs`, `geometry.mjs`, `bell.mjs`); commit `9a666bc` đổi luật mà dữ liệu không đổi (A, B) | MINOR | Xác nhận | 13.3 |
| Hash rỗng ở server thì `"" == ""` mở cửa; hash rỗng thành NULL lặng lẽ; 17 `JoinRequest{` trong test sẽ hỏng và dễ bị "sửa" bằng cách bỏ qua phép so (A, B) | MINOR | Xác nhận | 13.4 |
| Đường dẫn `.cache/...` tương đối: `vite-alt` chạy ở `apps/web-game`, server ở `services/server`; bước kiểm 5.4 chỉ xem exit code nên đạt sai (A, B) | MINOR | Xác nhận (`Makefile:50`, `vite-alt.config.mjs`) | 13.5 |
| Plugin `.mjs` import từ `vite.config.ts` làm `tsc` báo TS7016 (B chạy thử); file khai báo là `src/env.d.ts`, không phải `vite-env.d.ts` (A, B) | MINOR | Xác nhận | 13.6 |
| Migration 0003 làm checkout cũ (worktree, bisect) không khởi động được trên database dev chung; chặn rollback (A, B) | MINOR | Xác nhận (`migrate.go` từ chối migration lạ) | Chấp nhận, ghi ở mục 10 (13.7) |
| Kế hoạch test thiếu: tab đang chơi gặp server restart với dữ liệu khác; `reconnect` không có test cho lý do mới; không kiểm `server-fixture` (B) | MINOR | Xác nhận | 13.8 |
| Script trình duyệt chờ 60 s rồi báo timeout chung khi bị từ chối (B) | MINOR | Xác nhận (`fishing-real.mjs`, `two-players.mjs`, `smoke.mjs`) | 13.8 |
| File tạm tên cố định thì hai server cùng sinh fixture va nhau; `fixture.json` ghi cuối thì lần ghi đứt để lại fixture không dấu (A); ghi từng file không nguyên tử cả bộ (B) | MINOR / NIT | Xác nhận | 13.9 |
| `/api/v1/version` không cho biết fixture nào (B) | NIT | Xác nhận, rẻ | 13.10 |
| `FastBiteDir` ghép với `FixtureDir` làm mất tên fixture nguồn (B) | NIT | Xác nhận | 13.9 |
| "export" trong Makefile dễ thành export toàn cục, bật cờ cho cả `make server` (A) | NIT | Xác nhận (`Makefile:13-21` dùng `export X ?=` toàn cục) | 13.9 |

### 13.1. Checklist và tài liệu playtest

- Bước 4 của checklist thêm `GAME_DATA_ALLOW_FIXTURE=1`. Grep `GAME_DATA_DIR=` và `UFJ_GAME_DATA_DIR` trong toàn bộ `docs/` và sửa mọi chỗ chạy fixture.
- Mục 12.6 thêm `docs/playtests/2026-12-09-facilitator-checklist.md` và `docs/playtests/2026-12-09-three-species-script.md`.
- Mục 12.5 thêm một bước: chạy đúng bước 2–4 của checklist (`pt_data` rồi server), server phải lên.

### 13.2. Lệch phiên bản lúc deploy

- **Yêu cầu cho việc deploy** (ghi vào backlog dòng deploy, áp khi làm build Docker và deploy của Phase 7): client và server ra cùng một bản phát hành. Nếu hai bên đổi ở hai thời điểm thì bước deploy phải so `GET /api/v1/version` `.gameDataSha256` với hash của bản build client trước khi chuyển traffic. `index.html` phục vụ với `Cache-Control: no-cache`.
- **Bản build client ghi hash ra file:** plugin phát `dist/game-data.sha256` (một dòng hex) bằng `emitFile` lúc build, để bước deploy so được.
- **Client khi gặp `game-data-mismatch` hoặc `protocol-version`:**
  - câu trung tính: "The game was updated. Reload the page. If this message comes back, the server is still updating: wait a minute.";
  - nút Reload điều hướng tới cùng đường dẫn kèm query phá cache (`?v=<thời điểm>`, giữ các query khác), không dùng `location.reload()`;
  - tự thử join lại thưa: mỗi 20 s, tối đa 5 phút, rồi dừng ở trạng thái thủ công. Cách này chữa chiều "client mới, server cũ" mà không cần người chơi làm gì. Lần thử lại dùng `no_takeover` như kết nối lại hiện có.
  - Hằng 20 s và 5 phút nằm trong config mạng của client, ghi `assumed`.
- Mục 5 bỏ câu "chỉ xảy ra lúc dev": lệch hai chiều xảy ra ở mọi lần deploy có đổi dữ liệu hoặc protocol.

### 13.3. Luật dùng chung: khóa bằng phiên bản protocol

- Hash chỉ phủ dữ liệu. Mục 1 sửa lại cho đúng phạm vi này.
- File mới `packages/game-data/rules.lock.json`: `protocolVersion` và sha256 của từng **file code luật** mà client cũng chạy: `movement.mjs`, `geometry.mjs`, `bell.mjs` (`RULES_ENTRIES` trong `rules-lock.mjs`) cùng mọi file `.mjs` cục bộ mà chúng import, tìm bằng cách đọc câu `import`/`export ... from`/`import()` (bỏ qua gói ngoài và file khai báo kiểu `.d.mts`). Hiện là `bell.mjs`, `geometry.mjs`, `movement.mjs`. File dữ liệu JSON và `validate.mjs` không vào, vì không file luật nào import chúng.
- **Đổi hướng sau review đối kháng bản cài (2026-12-15, MAJOR, cả hai reviewer).** Bản cài đầu khóa các file vector (`testdata/movement-vectors*.json`, `geometry-vectors.json`, `bottom-tip-vectors.json`). Cách đó sai hai chiều:
  - Vector được sinh từ cả dữ liệu lẫn luật: `bottom-tip-vectors.json` đọc `species.json` và `fishing.json`, vector di chuyển đọc `zones` của hồ và của fixture `flat-channel`. Chỉnh một số cân bằng câu đáy sẽ buộc tăng protocol, trái mục 2 (đổi dữ liệu chỉ đổi hash dữ liệu).
  - Sửa `bell.mjs` (code client chạy) không làm file vector nào đổi, nên không bị chặn.
  
  Khóa code luật thì đổi dữ liệu không đụng tới lock (hash dữ liệu đã lo phần đó), còn mọi thay đổi code luật client chạy đều bị bắt. Phần còn hở: hằng hay hàm client lấy từ `validate.mjs` (`SESSION_TICK_HZ`, `arcContains`, `isWalkable` re-export từ `geometry.mjs`) không bị khóa; trong đó `isWalkable` đã được khóa qua `geometry.mjs`.
- Test `node --test` của `game-data` (`rules-lock.test.mjs`) tính lại sha256 của các file trên, kiểm danh sách khép kín theo import, và kiểm `protocolVersion` của lock bằng giá trị lớn nhất của enum `ProtocolVersion`. Lệch thì fail với câu: code luật dùng chung đã đổi, tăng `ProtocolVersion` trong `game.proto` rồi chạy `node packages/game-data/check.mjs --update-rules-lock`.
- `--update-rules-lock` từ chối ghi khi file luật đổi mà phiên bản lớn nhất trong enum `ProtocolVersion` của proto không lớn hơn `protocolVersion` trong lock. Đổi luật mà không tăng protocol thì không qua được `make test`.
- `.gitattributes` giữ LF cho `packages/game-data/*.mjs`, để checkout trên Windows không làm lệch sha256.
- Ghi quy tắc này vào `.claude/rules/game-data.md`.

### 13.4. Hash rỗng

- `NewManager` trả lỗi khi `data.Hash` không đúng dạng 64 ký tự hex chữ thường.
- `Manager.Join` từ chối `GameDataSHA256 == ""` như mọi hash lệch.
- `Manager.DataHash()` cho helper test điền hash. Không có nhánh "rỗng thì bỏ qua".
- Các case "protocol version from the future" trong `wsapi_test.go` dùng `CurrentProtocolVersion + 1`.
- `room.recordCatch` luôn có hash (từ Manager). Giữ `NULLIF` trong `InsertCatch` để một lỗi lập trình không làm mất cá, nhưng log Warn `"catch without game data hash"` khi hash rỗng.
- Room test tạo bằng `Data` không qua `Load` (ví dụ `progress_test.go`) phải điền hash giả hợp lệ.

### 13.5. Đường dẫn tuyệt đối

- Makefile in gợi ý bằng `$(CURDIR)/.cache/game-data/<FIXTURE>`.
- Mọi lệnh trong tài liệu, CLAUDE.md và kế hoạch kiểm dùng đường dẫn tuyệt đối (`$PWD/.cache/...` chạy từ gốc repo).
- Bước kiểm 5.4: exit khác 0 **và** stderr chứa "fixture data".

### 13.6. Kiểu cho plugin

- Plugin viết ở `apps/web-game/scripts/gameDataHashPlugin.mjs` kèm `gameDataHashPlugin.d.mts`, hoặc viết bằng TS. Người cài chọn; `npm run typecheck` và `npm run build` phải qua.
- `declare module 'virtual:ufj-game-data-hash'` thêm vào `src/env.d.ts`, file đã có.

### 13.7. Migration và checkout cũ

Mục 10 thêm rủi ro: sau khi 0003 đã áp vào database dev `ufj` và `ufj_fixture`, checkout cũ hơn (worktree agent, `git bisect`) không chạy `make server` trên database đó được nữa. Cách xử lý ở dev: dùng database riêng qua `DATABASE_URL`. Ở production: rollback binary sau 0003 cần sửa database bằng tay. Chấp nhận.

### 13.8. Kiểm chứng bổ sung

- vitest: `classifyLoss` của lý do `game-data-mismatch` là `manual`; Reconnector không tự kết nối lại ngoài lịch thử lại thưa ở 13.2; lịch thử lại dừng sau 5 phút.
- Trình duyệt: smoke đang ở trạng thái joined trên server thật; khởi động lại server với `$PWD/.cache/game-data/short-day` và cờ cho phép; trang phải về biểu ngữ `rejected` có nút Reload, không vòng kết nối lại dày.
- `make server-fixture FIXTURE=snakehead-lake` lên được (cờ đặt riêng cho target).
- `smoke.mjs`, `fishing-real.mjs`, `two-players.mjs`: khi `net.state.kind === 'rejected'` thì in `reason` và thoát ngay, không chờ hết 60 s.

### 13.9. Sinh fixture

- File tạm có pid và chuỗi ngẫu nhiên trong tên.
- `fixture.json` ghi **trước** 5 file dữ liệu. Một lần ghi đứt giữa chừng vẫn để lại dấu fixture.
- Không làm nguyên tử cả bộ 5 file. Nửa bộ cũ nửa bộ mới chỉ xảy ra khi dữ liệu nguồn đổi đúng lúc sinh; chấp nhận.
- `FastBiteDir` đọc `fixture.json` của thư mục nguồn nếu có, rồi ghi hợp các tên cùng `fast-bite`.
- Cờ `GAME_DATA_ALLOW_FIXTURE=1` chỉ đặt trên dòng lệnh của target `server-short-day` và `server-fixture`, không bao giờ `export` toàn cục trong Makefile.

### 13.10. `/api/v1/version`

`BuildInfo` thêm `gameDataFixtures` (mảng, rỗng khi dữ liệu thật). Không lưu tên fixture vào database.
