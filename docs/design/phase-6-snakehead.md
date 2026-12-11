# Phase 6 – Cá lóc V1: thiết kế interface

- **Nguồn:** agent `game-architect`, 2026-12-09.
- **Đề xuất:** `docs/content/species/snakehead.md` v2.
- **Quyết định:** PLAN.md mục 3.2 và 16, dòng "Cá lóc (Phase 6)".
- **Trạng thái:** review đối kháng protocol xong 2026-12-09: 0 BLOCKER, 1 MAJOR, 5 MINOR, 1 NIT. Đã sửa trong tài liệu này (mục 8).

## 1. Báo loài khi giật trượt (protocol)

Chọn phương án (iii): thêm `FishingResult.missed_species_id = 8`.

- Chỉ có giá trị cho `OUTCOME_MISS_EARLY` và `OUTCOME_MISS_LATE`, và chỉ trong bản gửi cho chủ phao. Mọi người khác nhận cùng kết quả với trường này rỗng.
- Không có giá trị cho BAIT_STOLEN, RETRIEVED hay các kết quả đã mắc câu (`species_id` giữ nguyên nghĩa "đã mắc câu").

Vì sao không chọn hai phương án kia:

- (i) dùng `species_id` cho MISS:
  - broadcast tới người xem, lệch PLAN 16;
  - đổi hash của hai golden;
  - phá bất biến "`species_id` ⇒ đã mắc câu" mà test và client đang dựa vào.
- (ii) message riêng: một sự kiện thành hai message, và resume phải lưu thêm một frame.

Thông tin lộ ra:

- Frame được phát trong tick mà `pond.EndBite` thả cá, nên loài không lộ trước khi cá rời mồi.
- Giật ở tick 0 vẫn lộ loài, nhưng người chơi mất con cá. Chấp nhận.
- BAIT_STOLEN ở V1 không báo loài; để mở.

Phía server:

- `fishing.Result.MissedSpeciesID`, điền trong `judgeStrike`.
- `session.resultFrames(p, res) (public, own []byte)`; `p.lastResult = own`.
- `events` trong `room.step` thành `[]outFrame{all, owner, own}`; `remove()` (Abandon) dùng cùng helper.

Test riêng tư bắt buộc (review: golden không ghi trường 8, và `checkVisibility` không phân biệt người nhận, nên hai thứ đó không bắt được rò rỉ):

- `checkVisibility` viết lại theo người nhận. Tên loài chỉ được có trong frame `FishingResult` có outcome MISS_EARLY/MISS_LATE **và** `player_id == người nhận`, ở trường 8. Danh sách loài lấy từ `data.Species`, không hardcode.
- Test hai người: chủ phao MISS_EARLY và MISS_LATE ở cùng tick với một sự kiện của người xem. Giải mã frame người xem: không có trường 8, và trùng byte với bản trước thay đổi.
- Kiểm đường `remove()` và đường resume của cả chủ phao lẫn người xem.
- Chạy thêm trên fixture `snakehead-lake`, để có MISS thật của cá lóc.
- Thêm `ufj.v1.FishingResult.missed_species_id` vào allowlist của `TestProtocolHasNoFieldForHiddenKnowledge`, kèm lý do.

Nhận xét chống gian lận (review): bot giật ở tick đầu để dò loài gần như không được gì. Kiểu phao vốn ứng 1–1 với loài, và pose được broadcast cho cả hồ. Vì vậy "người xem không bao giờ nhận" chủ yếu giữ quyết định UI của PLAN 16, không phải biện pháp chống gian lận.

Lỗi có từ trước: `species_id` của LINE_BREAK, HOOK_LOST, ABANDONED vẫn broadcast cho người xem, chỉ UI là không hiển thị (`remoteActivity.ts:29`). Như vậy PLAN 16 "tuột cá không thông báo" hiện chỉ được giữ ở mức UI. Bỏ `species_id` khỏi bản public sẽ làm đổi golden phòng, nên không làm trong thay đổi này; đã ghi backlog.

Phía client: `hudModel.resultText` chỉ nêu tên loài khi loài có `earlyMissEn/Vi` trong `journalHints` của zone hiện tại; nếu không, giữ câu cũ không có tên loài. Sửa sau review diff 2026-12-09: bản trước nêu tên cả ba loài cũ trên hồ thật, làm đổi trải nghiệm và làm lệch buổi playtest ba loài, vì người chơi được báo đáp án mỗi lần giật trượt.

## 2. Game-data

**Phao `plunge`:**

- Khóa: `plungeS`, `plungeDepthM`, `underS` (khoảng), `underDriftM`, `riseS`, `runS`, `runDistM`, `runDepthM`, `runTilt`. Cửa sổ = `runS`.
- Luật:
  - mọi đoạn ≥ 3 tick;
  - `underS[0]` ≥ 0,6 (`PLUNGE_MIN_UNDER_S`, `assumed`);
  - `plungeDepthM` ≥ `plungeCueDepthM` + 0,1;
  - `surfaceCueM` < `plungeCueDepthM`;
  - **không loài nào không phải `plunge` xuống dưới `plungeCueDepthM` vào bất kỳ lúc nào.** Chặt hơn đề xuất, vì client kêu "bụp" bất cứ khi nào `dy` qua ngưỡng.
- Luật "≥ 0,45 vì que sáng" chuyển thành một vitest ở client, vì 0,42 m là hình học của client.
- Go:
  - `BitePlunge` trong `gamedata/fishing.go`, cùng các trường mới;
  - `readBite` và `(*Bite).WindowS` thêm case `plunge`;
  - `(*Bite).CheckFloatTicks` gọi trong `fishing.NewConfig`.

**Ngưỡng cue:** `fishing.json` `methods.float.plungeCueDepthM` 0,3 và `surfaceCueM` 0,02, bắt buộc ở JS. Go `readMethods` phải `ignore` hai khóa này; thiếu thì server không khởi động.

**`signs.kind: none`:**

- `none` đòi ambient 0 và approach `none`; luật 9 bỏ qua `none`.
- Sửa ở: `validate.mjs`, Go `ai.go` (`SignNone`), `gamedata.go:288-293`, `fish/pond.go` (`SignNone SignKind = 0`, phòng thủ trong `addSign`).
- Thứ tự rút RNG ở G2/G3 không đổi. G5 vẫn tạo `swirl`.

**`journalHints.<loài>.earlyMissVi/En`:** tùy chọn, có đủ cả hai hoặc không có cả hai.

**Progression:** thêm `first_snakehead`, `trophy_snakehead`, `journal_complete_snakehead`; cập nhật lock bằng `check.mjs --update-lock`.

## 3. Nhánh (a): dữ liệu đặt ở đâu

- `snakehead` vào `species.json`, `gear.json` và `progression.json` thật ngay. `zones.json` thật không đổi.
- Loader, angler, pond và hai golden chỉ dùng loài của zone. Vì vậy **hai golden câu phao phải trùng từng bit mà không sinh lại.** Đây là L5, thay cho fixture `golden-3species`.
- Hệ quả phải xử lý trong cùng thay đổi:
  - `TestBottomTipVectors` duyệt mọi loài, nên vector đáy thêm cá lóc; phải sinh lại.
  - Bộ phân loại M2 trong `bell.test.mjs` phải có lớp thứ tư ngay, nếu không `make test` fail.
  - Các test duyệt `data.Species` phải kiểm lại.
  - Sổ cá ở client phải lọc dấu mốc theo loài của zone (`zoneStamps`).
- **Fixture:**
  - Merge patch mở rộng với `"$byId"` cho mảng các object có `id`, cùng luật ở JS (`fixtures.mjs`) và Go (`gamedatatest.MergePatch`), với bộ ca thử chung.
  - Fixture ghép được (`make-fixture.mjs a,b`).
  - `fixtures/snakehead-lake.patch.json`, `fixtures/ten-minute-day.patch.json`.
  - Make `server-fixture FIXTURE=...` dùng **database riêng** (`ufj_fixture` trên cùng PostgreSQL :5433). Lý do (review): fixture giữ zone id của hồ thật, nên cá lóc câu trên fixture sẽ ghi vào database dev và cho tài khoản dấu mốc `first_snakehead` vĩnh viễn.
  - Vite alt có biến `UFJ_GAME_DATA_DIR` để client thấy dữ liệu fixture.
- **Golden thứ hai:** `testdata/float-golden.snakehead-lake.json`, qua flag `-data.fixture`. Chỉ sinh sau khi số liệu cá lóc đã chốt.

## 4. Server: `plunge` trong `MakeBiteScript`

- Thêm `case gamedata.BitePlunge` ngay trong `MakeBiteScript`. Các kiểu cũ không đổi lượt rút nào, nên vector của prototype vẫn đúng.
- `default` đổi thành `case BiteDrift` tường minh.
- Thứ tự rút: `side` (đã có), rồi `underS`.

```
t0 = leadInS; pe = t0+PlungeS; ue = pe+underS; riseEnd = ue+RiseS; runEnd = riseEnd+RunS
keys: {T:t0}
      {T:pe,      Dy:-PlungeDepthM, Dx:UnderDriftM*side}
      {T:ue,      Dy:-PlungeDepthM, Dx:UnderDriftM*side}
      {T:riseEnd, Dy:0,             Dx:UnderDriftM*side}
      {T:runEnd,  Dy:-RunDepthM,    Dx:RunDistM*side, Tilt:RunTilt}
      {T:runEnd+settleS,            Dx:RunDistM*side}
WindowStart = riseEnd; WindowEnd = runEnd
```

**Lệch đề xuất, bắt buộc:** phần trôi ngang dời vào đoạn lặn và giữ yên trong đoạn under. Nếu phao trôi trong suốt đoạn under thì độ dốc `float_dx` ở hai tick đầu cho biết `underS`, tức lộ trước thời điểm cửa sổ mở.

Test:

- `TestPlungeScript`.
- `TestPlungeUnderHidesItsLength`: hai script cùng `side`, khác `underS`, cho pose giống hệt nhau tới khi đoạn under ngắn hơn kết thúc.
- L1–L3, và test không lộ tick sau.

## 5. Client

- **`FloatCueTrack`** (`fishing/floatCueTrack.ts`, sửa sau review diff 2026-12-09). Cách làm giống `BellTrack` của câu đáy:
  - Mỗi snapshot của server là một mẫu `float_dy`. Thời điểm cắt ngưỡng nội suy giữa hai tick. Cue phát ở frame đầu tiên mà đồng hồ vẽ đã tới thời điểm đó: phao mình dùng `tickNow − 1`, người khác dùng tick trễ của họ.
  - Có ba cue: `'plip'`, `'plunge'` (qua `−plungeCueDepthM`) và `'surface'` (qua `−surfaceCueM` sau một plunge).
  - Cue quá `cueStaleS` (0,25 s, `assumed`) bị bỏ, nhưng không bao giờ bỏ `'surface'` mới nhất (đó là tín hiệu giật) hay `'plunge'` mới nhất khi cú cắn còn đang diễn ra.
  - Có mẫu ngoài BITING thì mọi `'surface'` chưa phát bị bỏ, nên không kêu "lóc" sau khi cửa sổ đã đóng.
  - Plip trong cùng cú lặn (`plipSuppressS` 0,1 s trước plunge) bị bỏ; plip đã phát thì audio cắt.
  - Lý do: bản theo frame vẽ (`floatCues`) mất cue hoặc kêu "lóc" sau khi cửa sổ đã đóng khi FPS dưới khoảng 3–3,5.
- **Ghi chú giật trượt:** chỉ nêu tên loài khi loài có `earlyMissEn/Vi` trong zone hiện tại (mục 1). `earlyMissNote(speciesId, zoneId)` bắt buộc có zone.
- **`ringsFor(cue)` và `haloVisible(floatY, waterLevel)`** là hàm thuần. Halo so với đỉnh que sáng (`floatTopM(true)`).
- **`zoneStamps`**; `maxFloatDriftM(zoneId)`; `loadDefaultGear(zone.id)`.
- **`STORAGE_KEY`** của gợi ý không đổi ở V1.
- **R1 trong `contrast-shots.mjs`:**
  - `--objects=plunge,surface` so cùng pose khi có và khi ẩn vòng nước. Cặp nhiễu render cùng một thời điểm hai lần, nên không bắt được thứ đổi theo thời gian.
  - Đã gate.
  - Thử ở Low, day/clear và dusk/clear: 8/8 đạt. Vòng sủi ở cảnh chính 38 px, sát sàn. Chưa đo đủ 24 điều kiện và chưa chạy High.

## 6. Bài đo (trên fixture `snakehead-lake`)

| Bài | Nơi |
|---|---|
| L1–L3, F1–F4 | `internal/fishing` |
| T12d, T10e (một và nhiều mồi), T5, T7, T11, T13, T36 | `fish/measure_test.go` |
| D4, D5 | `fish/period_test.go` |
| D3 (báo cáo), J1, cổng trắm tức thời | `session/journey_measure_test.go`, `TestJourneySnakeheadGates` |
| L4 | `bell.test.mjs` |
| L5 | Hai golden hiện có, trên dữ liệu thật |

Flag `-data.fixture` chỉ được khai báo ở các gói `fishing`, `fish`, `session`. Lệnh phải ghi đường dẫn gói, ví dụ `go test ./internal/fish -run TestMeasurements -data.fixture=snakehead-lake`; `go test ./... -data.fixture=…` sẽ fail. Chỉ dùng kèm `-run` cho test đo và golden.

Test phải sửa khi thêm loài thứ tư vào `species.json` (review đã thử với một loài ngoài zone):

- `gamedata`: `TestLoadRealFishingData` (`len(data.Species) != 3`) và `TestFishingFilesRejectInvalid`.
- `session`: `TestEveryOutcomeReachesTheWire`, `TestNothingLeaksBeforeTheResult`, `TestBiteOfferRevealsNothing` (`speciesIDs` hardcode).
- `fishing`: `TestBottomTipVectors`.
- JS: `bell.test.mjs` (1500 → 2000 cú; quỹ phản xạ ≥ 0,4 s phải qua cho cá lóc).

Sửa cho đúng nghĩa, không nới luật.

## 7. Thứ tự

1. Fixture `$byId`, `gamedatatest.DataDir`, flag `-data.fixture`, `make server-fixture`, alias Vite.
2. Game-data (`plunge`, ngưỡng cue, `none`, `earlyMiss*`), loader Go, dữ liệu cá lóc, fixture, M2 bốn lớp, sinh lại vector đáy. **Cổng: hai golden không đổi.**
3. `plunge` trong `MakeBiteScript`, `CheckFloatTicks`, `SignNone`, `Result.MissedSpeciesID`, test.
4. Proto trường 8, `resultFrames`, test riêng tư và resume. Làm sau khi review protocol xong.
5. Đo và chỉnh số liệu; sinh golden `.snakehead-lake`.
6. Client.
7. QA trên server fixture.
8. Review đối kháng diff.

## 8. Review đối kháng protocol (2026-12-09)

| Phát hiện | Mức | Phán quyết | Hành động |
|---|---|---|---|
| Test liệt kê không bắt được rò rỉ trường 8 cho người xem | MAJOR | Xác nhận | Test riêng tư bắt buộc (mục 1) |
| `species_id` của kết quả tuột vẫn broadcast; PLAN 16 chỉ giữ ở UI | MINOR | Xác nhận (lỗi có từ trước) | Ghi rõ ở mục 1; backlog |
| Danh sách test phải sửa còn thiếu | MINOR | Xác nhận (reviewer đã thử) | Liệt kê ở mục 6 |
| Cá câu trên fixture ghi vào database dev | MINOR | Xác nhận | `server-fixture` dùng database riêng |
| `maxFloatDriftM` lấy theo mọi loài | MINOR | Xác nhận | Lọc theo `zone.species` |
| Đề xuất còn mô tả Dx trôi khi under | MINOR | Xác nhận | Sửa đề xuất |
| Flag `-data.fixture` chỉ có ở vài gói | NIT | Xác nhận | Ghi lệnh cụ thể |
