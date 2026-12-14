# Thiết kế Phase 5 – Sổ cá

Phiên bản: v1.1 (2026-12-03), do agent `game-architect` soạn. Trạng thái: đã qua một lượt review đối kháng, không có BLOCKER hay MAJOR. Bảy MINOR được xử lý ở mục 11; mục 11 thắng các mục trước nếu mâu thuẫn.

Đặc tả nội dung: `docs/content/progression/phase-5-journal-and-hooks.md` (v2).

Ba điểm sản phẩm (mục 7) đang theo mặc định đề xuất. Người dùng chưa phản đối.

## 1. Tóm tắt

- Không thêm bảng, cột hay migration.
- Không có message mới từ client.
- Không đụng quyết định nào ở PLAN mục 16.

## 2. Game-data

### File mới `packages/game-data/data/progression.json`

```json
{
  "balanceStatus": "assumed",
  "source": "docs/content/progression/phase-5-journal-and-hooks.md v2",
  "weightClasses": [
    { "id": "normal", "nameVi": "Thường", "nameEn": "Regular", "fromFrac": 0,     "highlight": false },
    { "id": "good",   "nameVi": "Đẹp",    "nameEn": "Good",    "fromFrac": 0.73,  "highlight": false },
    { "id": "trophy", "nameVi": "Cúp",    "nameEn": "Trophy",  "fromFrac": 0.929, "highlight": true }
  ],
  "stamps": [
    { "id": "first_tilapia", "nameVi": "…", "nameEn": "First Tilapia", "when": { "species": "tilapia", "minCount": 1 } },
    { "id": "journal_complete", "nameVi": "…", "nameEn": "…", "when": { "speciesAll": ["tilapia","common_carp","grass_carp"], "minCount": 1 } },
    { "id": "trophy_tilapia", "nameVi": "…", "nameEn": "…", "when": { "species": "tilapia", "minClass": "trophy" } }
  ]
}
```

- **`nameEn`:** UI hiện bằng tiếng Anh.
- **`highlight`:** lớp nào có huy hiệu và âm Cúp thì đọc từ đây; client không hardcode id.
- **`speciesAll` là danh sách loài cụ thể, không phải `allSpecies: true`.** Lý do: khi thêm loài thứ 4, dấu mốc "đủ loài" sẽ âm thầm bị thu hồi với những người đã có nó.

**Luật của `when`:**
- Có đúng một trong hai khóa `species` hoặc `speciesAll`.
- `minCount` là số nguyên ≥ 1, mặc định 1.
- `minClass` mặc định là lớp thấp nhất.
- Điều kiện thỏa khi số cá của loài đó có hạng ≥ `minClass` đạt ≥ `minCount`. Với `speciesAll`, mọi loài trong danh sách đều phải thỏa.
- Thời điểm `at` của dấu mốc là `caught_at` của con cá làm điều kiện thành đúng.

### `zones.json`

Thêm `journalHints`, mỗi mục gồm `hintVi`, `hintEn` và `region`.

### Kiểm tra trong `validate.mjs`

Hàm mới `validateProgression`. Luật:
- Có header; khóa lạ bị từ chối.
- Id dạng snake_case và không trùng.
- `fromFrac` bắt đầu bằng 0, tăng ngặt, mọi giá trị trong [0, 1).
- Có ít nhất 2 lớp.
- Mọi tham chiếu (loài, lớp) đều tồn tại.
- `journalHints`: mỗi loài của khu vực có đúng một mục; `region` phải thuộc `habitats.regions`; hai trường chữ không rỗng.

`check.mjs` nạp thêm `progression`; `package.json` export `./progression`.

### Loader Go `gamedata/progression.go`

- `ParseProgression` đọc đủ mọi field.
- **Bắt buộc:** thêm `rawZone.JournalHints json.RawMessage`. `ParseZones` dùng `DisallowUnknownFields`, nên thiếu field này thì server không khởi động.
- Server không dùng gợi ý, nên chỉ phía JS kiểm nội dung của nó.
- `ClassOf(sp, weightG)`:
  1. `minG = round(WeightKg[0]·1000)`, `maxG = round(WeightKg[1]·1000)`;
  2. `frac = (w − minG)/(maxG − minG)`, kẹp vào [0, 1];
  3. trả lớp cao nhất có `fromFrac ≤ frac`.
  - Tính theo gram (không theo kg) để kết quả lúc cá lên bờ trùng với kết quả tính lại từ DB.
- `ClassFloorG(sp, class)`: số gram nhỏ nhất đạt lớp đó.

### Luật "điều kiện chỉ được nới": kiểm lúc build

Lưu một bản chụp trong repo: `packages/game-data/progression.lock.json`, gồm `floorsG` theo loài và lớp, điều kiện của từng dấu mốc, và `classOrder`.

`checkProgressionLock` chạy trong `check.mjs` (tức trong `make build`) và fail khi:
- một dấu mốc hay một lớp biến mất, hoặc thứ tự lớp đổi;
- `species` của một dấu mốc đổi, hoặc `speciesAll` mới không phải tập con của bản cũ;
- `minCount` tăng, hoặc `minClass` lên hạng;
- một ngưỡng gram bất kỳ tăng (bắt cả trường hợp sửa `weightKg` trong `species.json`).

Cập nhật lock:
- `node packages/game-data/check.mjs --update-lock` chỉ ghi khi các kiểm tra trên đã qua, tức chỉ ghi nhận được việc nới.
- Muốn siết thì phải sửa tay file lock, và phải qua `/decision`.

Test Go `TestClassFloorsMatchLock` kiểm `ClassFloorG` của Go ≤ số trong lock.

## 3. Hạng cỡ

Package mới `services/server/internal/progress`. Package này thuần, không I/O, chỉ import `gamedata` và `uuid`.

```go
type Rules struct{ /* progression + species ranges */ }
func NewRules(d *gamedata.Data) (*Rules, error)
func (r *Rules) ClassID(speciesID string, weightG uint32) string        // "" if species unknown
func (r *Rules) Highlight(classID string) bool
type Catch struct{ CatchID uuid.UUID; SpeciesID string; WeightG uint32; CaughtAt time.Time }
type Change struct{ PersonalBest bool; PreviousBestG uint32; NewStamps []string }
func (c Change) Empty() bool
type Journal struct{ /* per species: count, bestG, bestAt, firstAt, classesSeen; stamps map[id]time; totals; seen map[uuid]struct{} */ }
func NewJournal(r *Rules) *Journal
func (j *Journal) Add(c Catch) Change      // idempotent by CatchID (a nil CatchID is never deduplicated)
func (j *Journal) View() View
```

- Room và endpoint dùng chung một bản code.
- `resultFrame` đặt `WeightClass` khi kết quả là LANDED.
- `Rules` được dựng trong `NewManager`, nên data sai thì server dừng ngay lúc khởi động.
- **Không lưu `weight_class` vào `catch_records`.** Mọi thứ tính lại từ `weight_g` và game-data, nên hạng của bản ghi cũ đổi theo data. Lock ở mục 2 chặn chiều xấu: không ai bị hạ hạng.
- **Kỷ lục cá nhân:** đúng khi loài đó đã có ít nhất một con trước đó và cân nặng lớn hơn hẳn kỷ lục cũ. Con đầu tiên của một loài không tính là kỷ lục.

## 4. Protocol

```proto
message FishingResult {
  …
  // Id from progression.json weightClasses; set only for OUTCOME_LANDED.
  string weight_class = 7;
}

// Sent only to the player who landed the fish, after that fish's
// FishingResult (same tick), or later once the player's journal has loaded.
// Never sent when nothing is new. Other players never receive it.
message CatchNews {
  string species_id = 1;
  uint32 weight_g = 2;
  bool personal_best = 3;
  // Previous best of this species, set when personal_best is true.
  uint32 previous_best_g = 4;
  // Stamp ids from progression.json, in the order they were earned.
  repeated string new_stamps = 5;
}

// ServerMessage.oneof:
CatchNews catch_news = 11;
```

- **`weight_class` là string id**, giống `species_id`. Client gặp id lạ thì không hiện gì.
- **Không cần protocol V3**, vì thay đổi chỉ thêm field.
- **Thời điểm gửi `CatchNews`:** trong `step`, gom lại rồi gửi riêng cho từng người, sau vòng `broadcast(events)` và trước dấu hiệu mặt nước và snapshot.
- **Khi sổ cá chưa nạp xong:** `CatchNews` gửi muộn, ở tick xử lý `cmdJournal` (mục 5).
- **Khi resume:** `lastNews` và `lastNewsTick` được gửi lại cùng `lastResult`.

## 5. Sổ cá trong bộ nhớ của chỗ ngồi

### Store

```go
// store/catches.go: pending map, mutex-guarded
pending map[uuid.UUID]map[uuid.UUID]CatchRecord // userID -> catchID -> rec
func (w *CatchWriter) Pending(userID uuid.UUID) []CatchRecord
// store/journal.go
func (s *Store) PlayerCatches(ctx context.Context, userID uuid.UUID) ([]progress.Catch, error)
type JournalReader struct{ DB *Store; Writer *CatchWriter }
func (j JournalReader) Catches(ctx context.Context, userID uuid.UUID) ([]progress.Catch, error)
```

- `Submit` thêm bản ghi vào `pending`.
- `run` chỉ xóa bản ghi khỏi `pending` **sau khi** `write` kết thúc, dù là ghi xong hay bỏ.
- `JournalReader.Catches` làm theo thứ tự:
  1. chụp `Pending` **trước**;
  2. rồi mới query DB;
  3. hợp hai tập, khử trùng theo `CatchID`, sắp theo `(caught_at, catch_id)`.
- Làm ngược thứ tự thì mất bản ghi commit đúng lúc giữa hai bước.

### Session

```go
type JournalSource interface {
    Catches(ctx context.Context, userID uuid.UUID) ([]progress.Catch, error)
}
// Config.Journal JournalSource   // nil (DATABASE_OPTIONAL, tests) = journal unavailable, no news
// player gains: journal *progress.Journal; journalState (none|loading|loaded|failed); backlog []progress.Catch (cap 256, drop oldest + log)
```

**Nạp sổ cá:**
- `Session` (không phải room) chạy goroutine nạp và có `loaders sync.WaitGroup`. `run` chờ các loader xong trước khi `close(done)`.
- Khi join thành công, nếu `needsJournal` (trạng thái `none` hoặc `failed`): đánh dấu `loading` rồi chạy `go loadJournal`.
- `loadJournal` thử tối đa 5 lần, mỗi lần timeout 5 giây, backoff 0,5–8 giây, theo `s.ctx`. Kết quả quay về qua `cmdJournal`.
- `handle(cmdJournal)` **không kiểm `gen`**, vì sổ cá thuộc chỗ ngồi chứ không thuộc kết nối. Lệnh chỉ được áp khi khớp `playerID`, `userID` và trạng thái đang là `loading`.

**Khi cá lên bờ:**
- Sổ đã nạp: `Add`; nếu có thay đổi thì gửi `CatchNews`.
- Sổ chưa nạp: đưa con cá vào `backlog`.

**Khi nạp xong:**
1. `Add` lịch sử, bỏ những con có `CatchID` đã nằm trong backlog.
2. `Add` lần lượt từng con trong backlog; mỗi thay đổi thành một `CatchNews` gửi muộn.
3. Xóa backlog.

**Khi nạp lỗi:** chuyển sang `failed`, log ERROR, giữ nguyên backlog. Lần resume sau sẽ nạp lại.

## 6. Endpoint `GET /api/v1/me/journal`

- **Route:** `getOnly(h.authed(h.journal))`.
- **Lỗi:** timeout 2 giây, lỗi trả 503; không có cookie hợp lệ trả 401.
- **Bản ghi đang chờ ghi** cũng được gộp vào kết quả.

```json
{ "species": [ { "id": "common_carp", "count": 12, "bestG": 4810, "bestClass": "trophy",
                 "bestAt": "2026-12-03T10:00:00Z", "firstAt": "…", "classesSeen": ["normal","good","trophy"] } ],
  "stamps":  [ { "id": "first_common_carp", "at": "…" } ],
  "stats":   { "totalCatches": 31, "totalG": 52340 } }
```

- `species` chỉ gồm loài đã bắt; client tự dựng ô trống từ `journalHints`.
- SQL chỉ một query, gộp trong Go:
  ```sql
  SELECT catch_id, fish_species_id, weight_g, caught_at FROM catch_records WHERE player_id = $1 ORDER BY caught_at, id
  ```
- Index hiện có `catch_records_player_caught_idx` đã đủ (kiểm bằng EXPLAIN trên DB dev). Không cần migration 0003.

## 7. Client

- **Bảng sổ cá** (`ui/JournalPanel.tsx`):
  - Mở bằng phím J, bỏ qua khi đang gõ trong ô nhập.
  - React tĩnh. Fetch khi mở, và fetch lại sau mỗi lần cá của mình lên bờ hoặc khi nhận `CatchNews`.
  - Có ba ô theo `journalHints`, danh sách dấu mốc, thống kê, và mục "Recent" lấy từ `/me/catches`.
  - Thay nút "My catches" bằng nút "Journal (J)".
- **HUD kết quả:** thêm tên hạng. Vẫn cập nhật qua ref.
- **Thông báo hồ:** thêm huy hiệu khi lớp có `highlight`. Không phát âm cho cá của người khác.
- **`PersonalNotices`:** hiện "New personal best: … (was …)" và "Journal stamp: …".
- **Âm thanh:**
  - Ba âm Web Audio: `trophy`, `personalBest`, `stamp`. Tham số đặt trong `audioParams.ts`.
  - Trong cùng một tick, các âm phát cách nhau khoảng 0,25 giây.
  - Tôn trọng cài đặt tắt tiếng.
- **Client không tính hạng.**

## 8. Điểm sản phẩm (theo mặc định nếu người dùng không phản đối)

1. Con đầu tiên của một loài không hiện "kỷ lục cá nhân", chỉ có dấu mốc.
2. Cá Cúp của người khác chỉ có huy hiệu, không có âm.
3. Bỏ nút "My catches"; đưa "Recent" vào trong sổ cá.

## 9. Thứ tự implement

1. Game-data và loader (gồm lock, test tỉ lệ 27 % ± 2 và 7 % ± 1 trên ≥ 10 000 mẫu).
2. Package `progress`.
3. Store (`Pending`, `JournalReader`).
4. Protocol.
5. Session.
6. Endpoint.
7. Client.
8. Mô phỏng trọn vòng thời gian tới con cá Cúp đầu tiên, ghi số đo thật.
9. `/adversarial-review`.

**Không làm:**
- Hộp lưỡi, economy.
- Bảng xếp hạng.
- Cột hay bảng mới.
- Tính hạng trên client.
- Âm thanh cho cá Cúp của người khác.

## 10. Rủi ro

- Tỉ lệ 27 % và 7 % là tỉ lệ trong số cá **cắn câu**. Trong số cá **lên bờ** có thể thấp hơn, nếu cá nặng đứt dây nhiều hơn. Mô phỏng trọn vòng phải in tỉ lệ này.
- Endpoint và loader đọc toàn bộ bản ghi của người chơi. Chấp nhận được ở quy mô MVP.
- Chấp nhận mất dấu mốc hoặc kỷ lục khi `CatchWriter` bỏ bản ghi. Việc này có log.
- `cmd/server/main.go` vẫn ghi `phase = "3"`.

## 11. Sửa sau review đối kháng (2026-12-03)

| # | Phát hiện | Cách xử lý |
|---|---|---|
| 1 | `/me/journal` không có giới hạn tần suất, mỗi request đọc O(N) dòng, dùng chung pool DB | Mỗi tài khoản chỉ một request journal chạy cùng lúc (singleflight theo userID). Kết quả cache 5 giây; cache bị bỏ khi tài khoản có cá lên bờ. Ghi vào mục 10: tài khoản có rất nhiều bản ghi vẫn có thể chạm timeout 2 giây; tối ưu bằng SQL để sau |
| 2 | Áp `cmdJournal` tốn O(N) trên goroutine của tick | Loader dựng sẵn `Journal` **ngoài tick** từ các bản ghi có `caught_at` trước lúc chỗ ngồi join, vì những con này không thể nằm trong backlog. Tick chỉ hợp phần còn lại với backlog |
| 3 | Loader cũ không bị hủy; join/leave liên tục tạo loader không giới hạn | Mỗi player có context con, `remove` thì hủy. Singleflight loader theo userID: một tài khoản chỉ có một lần nạp đang chạy, và chỗ ngồi mới dùng lại kết quả của nó |
| 4 | Gửi lại `CatchNews` khi resume mà client không khử trùng được; `lastNews` chỉ giữ một tin | Thêm `uint64 catch_tick = 6` (tick server lúc cá lên bờ) vào `CatchNews`. Client khử trùng theo `catch_tick`. Server giữ `lastNews` dạng danh sách tối đa 8 tin, gửi lại những tin trong ngưỡng resume |
| 5 | Trạng thái `failed` chỉ được nạp lại khi resume | Nạp lại khi có con cá tiếp theo lên bờ, với khoảng cách tối thiểu 60 giây giữa các lần thử. Vẫn chỉ một loader cho mỗi player |
| 6 | Lock chặn nhầm: ngưỡng lớp thấp nhất (= `minG`); `species` ↔ `speciesAll` gồm đúng loài đó; mọi lần tăng `weightKg[1]` bị chặn trong khi `weightKg` còn `assumed` | Bỏ kiểm ngưỡng của lớp thấp nhất. Coi `species: X` và `speciesAll: [X]` là tương đương. Ghi rõ cái giá: tăng `weightKg[1]` làm ngưỡng Đẹp/Cúp tăng nên bị chặn; trước khi có người chơi thật, siết qua `/decision` gần như không tốn gì (sửa tay lock trong cùng thay đổi) |
| 7 | Tỉ lệ 27 % là cộng dồn; nhánh abort của `CatchWriter` không xóa `pending`; luật `journalHints` chỉ ở JS; tiêu chí bot 8 giờ thiếu | Test tỉ lệ tính **chính xác** trên phân bố gram làm tròn: "Đẹp trở lên" 27 % ± 1, "Cúp" 7 % ± 0,5 (reviewer đo: 27,0–27,1 % và 7,08–7,11 %). Mọi nhánh kết thúc của `run`, kể cả abort, đều xóa khỏi `pending`. Luật `journalHints` chỉ ở JS là lệch có chủ ý so với đặc tả v2, vì server không dùng gợi ý; ghi vào đặc tả. Tiêu chí bot 8 giờ giao cho qa-engineer ở bước 8 |

## 12. Lệch so với v1.1 khi implement (ghi sau review code, 2026-12-03)

- `cmdJournal` khớp theo `userID` + trạng thái `loading` + đúng flight, không theo `playerID`: một lần nạp có thể được chỗ ngồi mới của cùng tài khoản dùng lại. Flight đã bị hủy thì kết quả luôn bị bỏ và nạp lại cho chỗ ngồi mới (sửa sau review).
- Nạp lỗi (`failed`) chỉ thử lại khi có cá lên bờ (cách lần trước ≥ 60 giây) hoặc khi có chỗ ngồi mới; **không** nạp lại khi resume. Thay cho câu "lần resume sau sẽ nạp lại" ở mục 5 và mục 11 #5.
- Tin gửi muộn được gửi ngay khi xử lý `cmdJournal`, không chờ `step` sau.
- Cá lên bờ không có `CatchID` (không có catch sink) vẫn vào sổ nhưng không khử trùng được.
- Endpoint sổ cá chỉ dùng chung lần đọc đang chạy khi cùng thế hệ cache; `/me/catches` cũng gộp bản ghi đang chờ ghi (sửa sau review).

## 13. Kiểm trên trình duyệt với server thật (2026-12-14)

- Chrome headless, server thật, tài khoản mới, chạy `fishing-real.mjs --plan=journal,land,land,land,journal`.
- Sổ cá cập nhật trong trận:
  - trước: 0/3 loài;
  - sau: chép có 1 con 3,32 kg, nhận dấu "First Common Carp", có dòng Recent.
- Kết quả xem bằng ảnh chụp. Phần script đọc DOM của sổ cá lần đầu trả về 0 ô do thời điểm, nhưng ảnh đúng.
- Còn nợ: người thật thấy và nghe.
- Lỗi phát hiện: gợi ý theo buổi hiện bằng tiếng Việt trong giao diện tiếng Anh. Nguyên nhân: `zones.json` chỉ có `periodHintVi`, mà UI tiếng Anh theo mục 2. Đã sửa cùng ngày: thêm `periodHintEn`, sổ cá hiện "Feeds little at night".
