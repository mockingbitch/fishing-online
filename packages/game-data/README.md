# @ufj/game-data

Dữ liệu game dùng chung cho server và client. Không con số cân bằng nào được nằm trong code (CLAUDE.md, bất biến 7).

| File | Nội dung |
|---|---|
| `data/species.json` | Ba loài cá của MVP: thông số fight, hành vi và tín hiệu phao |
| `data/gear.json` | Cần, máy, dây, lưỡi, mồi và bộ đồ mặc định |
| `data/fishing.json` | Hằng số của mô hình câu cá: fight, tín hiệu cắn, ném cần, số bước mô phỏng mỗi giây |
| `data/zones.json` | Khu vực câu của MVP, gồm `maxPlayers` và `journalHints` (gợi ý nơi sống trong sổ cá). Khu vực của các phase sau nằm trong `docs/content/backlog.md` |
| `data/progression.json` | Hạng cỡ (`weightClasses`) và dấu mốc của sổ cá (`stamps`), Phase 5 |
| `progression.lock.json` | Bản chụp điều kiện của hạng cỡ và dấu mốc; xem mục "Điều kiện chỉ được nới" |
| `validate.mjs` | Kiểm tra kiểu và miền giá trị của mọi trường, từ chối khóa lạ, kiểm tra tham chiếu chéo; không cần thư viện ngoài |
| `check.mjs` | Chạy bộ kiểm tra trên dữ liệu đang có, kiểm `progression.lock.json`, và thoát mã khác 0 nếu sai; `npm run build` gọi nó. `--update-rules-lock` ghi lại `rules.lock.json` |
| `datahash.mjs` | Hash phiên bản của 5 file dữ liệu (byte thô), client gửi trong `JoinSession.game_data_sha256`; server Go (`gamedata.HashFiles`) tính cùng giá trị, kiểm bằng `testdata/datahash-vectors.json` (`docs/design/phase-7-game-data-version.md`) |
| `rules.lock.json`, `rules-lock.mjs` | Khóa code luật dùng chung client cũng chạy (`movement.mjs`, `geometry.mjs`, `bell.mjs` và file cục bộ chúng import) bằng sha256, cùng phiên bản protocol; đổi code luật mà không tăng `ProtocolVersion` thì `npm test` fail. Dữ liệu không bị khóa (hash dữ liệu lo phần đó) |

Mỗi file có trường `balanceStatus`: `assumed` (giả định) hoặc `playtested`. Hiện tất cả là `assumed`; giá trị lấy từ prototype Phase −1 và chưa qua playtest. Khi chuyển sang `playtested` phải thêm `playtestedOn` dạng `YYYY-MM-DD`.

Cỡ lưỡi (`hooks[].size`) không đến từ prototype, chỉ là giữ chỗ và chưa có tác động nào trong game.

Độ hấp dẫn của mồi (`baits[].attraction`, trong [0, 1]) là xác suất một con cá của loài đó chịu ăn loại mồi này (luật B1′, `docs/content/fish-ai/phase-3-fish-ai.md`). `zones[].baits` (tùy chọn) liệt kê mồi một lượt ném được mang ở khu vực; mồi đầu tiên phải là `defaultLoadout.bait` với hệ số 1 cho mọi loài, thiếu khóa thì chỉ có mồi mặc định. Dữ liệu thật chỉ có mồi cám (hệ số 1), nên luật không làm gì với hồ thật; ngô chỉ có trong fixture `bait-probe` (`docs/content/equipment/species-baits.md`).

Thời gian chờ cá cắn không còn là dữ liệu: nó là kết quả của hành vi cá (khối `ai` của từng loài, `habitats` của khu vực, `fishAi` trong `fishing.json`), thiết kế ở `docs/content/fish-ai/phase-3-fish-ai.md`. Mục tiêu thời gian chờ được kiểm bằng bài đo tự động ở server.

Chưa có code nào đọc các file này. Dự kiến server Go sẽ đọc trực tiếp file JSON và client sẽ import qua `@ufj/game-data/species`; cách đưa file dữ liệu vào image Docker của server chưa được quyết định.

```bash
npm test -w @ufj/game-data          # test của bộ kiểm tra
npm run validate -w @ufj/game-data  # kiểm tra dữ liệu đang có
```

## Vùng đi được

Mỗi khu vực có `world` với đúng một trong hai dạng (Phase 6, `docs/design/phase-6-river-step0.md`):

- **Hồ** (`lake`): một ellipse, người chơi đi trên một dải rộng `shoreBandM` mét quanh hồ. Một điểm đi được khi nó nằm trên hoặc ngoài đường bờ, và trên hoặc trong mép ngoài của dải. Nước là phần trong đường bờ.
- **Kênh** (`channel`): đoạn thẳng theo trục x, tọa độ `s = x − originX` (0 → `lengthM`, xuôi dòng) và `n = z − originZ` (0 ở bờ gần, `widthM` ở bờ xa). Người chơi đi ở `s ∈ [0, lengthM]`, `n ∈ walkNM` (`n0 < n1 ≤ 0`). Nước là `0 < s < lengthM`, `0 < n < widthM`, trừ các khối rắn `solids` (kè, hình chữ nhật đóng). Vùng habitat của kênh là `strip { nM }` và `rect { sM, nM }`, nửa mở; các `strip` phủ kín `[0, widthM]` và vùng cuối là `strip`. Kênh không có `features.reedArcs`. Chưa có kênh trong `data/`; chỉ có trong fixture `fixtures/flat-channel.patch.json`.

Định nghĩa chuẩn là `isWalkable`, `inWater`, `worldBounds`, `channelCoords` trong `geometry.mjs` (`validate.mjs` export lại); server Go (`gamedata/geometry.go`) phải cho cùng kết quả từng bit, kiểm bằng `testdata/geometry-vectors.json`.

`movement` chứa tốc độ đi bộ và chạy (m/s). `spawnPoints` phải đi được và có ít nhất `maxPlayers` điểm.

## Di chuyển

`movement.mjs` là bản tham chiếu cho một bước di chuyển trong một tick: kẹp hướng về độ dài tối đa 1, bước đủ nếu điểm đến đi được, nếu không thì thử riêng trục x, rồi riêng trục z, nếu không thì đứng yên. Client dùng module này để dự đoán di chuyển của chính người chơi; server Go viết lại cùng luật và là bên quyết định.

`testdata/movement-vectors.json` (hồ `freshwater_lake_01`), `testdata/movement-vectors-channel.json` (kênh `channel_flat_01` của fixture `flat-channel`) và `testdata/geometry-vectors.json` được sinh từ bản tham chiếu (`node make-movement-vectors.mjs`; file nào còn qua `--check` thì được giữ nguyên từng byte). Test của server Go chạy lại các vector này, nhờ đó hai bản cài đặt không lệch nhau. Sửa luật di chuyển thì phải sinh lại vector và sửa cả hai phía trong cùng thay đổi.

`testdata/bottom-tip-vectors.json` (Phase 6, câu đáy) thì ngược lại: do server Go sinh (`cd services/server && GEN_BOTTOM_VECTORS=1 go test -count=1 ./internal/fishing -run TestBottomTipVectors`). Tín hiệu đầu cần chỉ viết bằng Go; phía JavaScript chỉ đọc file này để kiểm luật chuông. Đổi `bottomBite`, `fishing.bite.leadInS` hoặc `settleS` thì phải sinh lại trong cùng thay đổi.

`bell.mjs` (export `@ufj/game-data/bell`) là hàm thuần biến chuỗi `tip_dy` thành tiếng chuông (`light`, `heavy`, `clunk`), chỉ để trình bày; client đưa vào đó mỗi tick server một mẫu (`bellTrack.ts`). `bell.test.mjs` chạy luật M1, bộ phân loại M2 (`docs/design/phase-6-bottom-fishing.md` mục 5) và quỹ phản xạ theo chuông (≥ 0,4 s mỗi loài, `assumed`) trên vector trên. Phần luật chuông kiểm được trên dữ liệu thuần (độ sâu và tốc độ của cú gõ, nhích, đoạn bật, đoạn nhả so với `heavyM` và `clunkSpeedMs`) nằm trong `validate.mjs` (`bellCadenceProblems`), nên `npm run validate` bắt được trước khi sinh lại vector; loader Go bỏ qua `bell` nên không kiểm phần này. Hai chỗ đã chốt khi cài đặt: tiếng `clunk` không bị trần `maxStrokesPerS` bỏ (mỗi chuỗi đi lên nhanh chỉ có một), và các luật im lặng của trắm bỏ qua một tick sát biên đoạn, vì server lấy mẫu theo tick nên đoạn bắt đầu giữa tick đã làm mẫu của tick trước nhích.

## Hạng cỡ và dấu mốc

Thiết kế: `docs/design/phase-5-journal.md` mục 2 và 3. Hạng của một con cá tính theo gram: `minG = round(weightKg[0]·1000)`, `maxG = round(weightKg[1]·1000)`, `frac = (w − minG)/(maxG − minG)` kẹp vào [0, 1], lấy lớp cao nhất có `fromFrac ≤ frac`. Bản tham chiếu là `classIndexOf` và `classFloorG` trong `validate.mjs`; server Go (`gamedata.ClassOf`, `gamedata.ClassFloorG`) làm cùng phép tính. Client không tính hạng, chỉ hiện id do server gửi.

`when` của dấu mốc có đúng một trong `species` hoặc `speciesAll` (danh sách loài cụ thể), `minCount` (mặc định 1) và `minClass` (mặc định lớp thấp nhất).

## Điều kiện chỉ được nới

Sổ cá được tính lại từ `catch_records` và dữ liệu này, nên siết một điều kiện sẽ thu hồi dấu mốc hoặc hạ hạng cá người chơi đã có. `progression.lock.json` lưu thứ tự lớp, ngưỡng gram nhỏ nhất của mỗi lớp cho mỗi loài (`floorsG`) và điều kiện đầy đủ của mỗi dấu mốc. `check.mjs` (tức `npm run build` và `make build`) fail khi:

- một dấu mốc hay một lớp biến mất, hoặc thứ tự các lớp đã khóa đổi;
- tập loài mà một dấu mốc cần có thêm loài không có trong bản đã khóa (`species: X` được coi như `speciesAll: [X]`, nên đổi qua lại giữa hai dạng với cùng loài, hoặc bớt loài, đều qua);
- `minCount` tăng, hoặc `minClass` lên hạng;
- ngưỡng gram của một lớp không phải lớp thấp nhất tăng, ở bất kỳ loài nào (bắt cả việc sửa `weightKg` trong `species.json`). Ngưỡng của lớp thấp nhất chính là `minG`, mọi con cá đều đạt lớp đó, nên không kiểm.

Thêm dấu mốc, thêm lớp xen giữa, đổi tên, hạ ngưỡng đều qua. Sau khi nới, ghi nhận vào lock:

```bash
node packages/game-data/check.mjs --update-lock
```

Lệnh chỉ ghi khi mọi kiểm tra, kể cả kiểm lock, đã qua; nó không thể ghi nhận việc siết. Muốn siết thì sửa tay file lock và phải qua `/decision`.

Cái giá cần biết: `weightKg` vẫn là `assumed`, nhưng tăng `weightKg[1]` (hoặc `weightKg[0]`) của một loài làm ngưỡng Đẹp và Cúp tính bằng gram tăng theo, nên bị chặn. Muốn đổi thì sửa tay `floorsG` trong lock ngay trong cùng thay đổi và qua `/decision`. Trước khi có người chơi thật, việc này gần như không tốn gì; sau đó nó hạ hạng cá người chơi đã bắt. Test Go `TestClassFloorsMatchLock` kiểm ngưỡng tính ở server không cao hơn số trong lock.

Nội dung mới đi qua `/content-design` trước khi thêm vào đây.

## Ngày/đêm và thời tiết (Phase 6)

Đặc tả: `docs/content/world/day-night-weather.md` mục 4. `fishing.json` có `worldClock` (độ dài ngày, các buổi, mỗi buổi trỏ tới một bộ mật độ qua `fish`) và `weather` (xích Markov theo ô `slotS`). Trong `zones.json`, `regions[].densityAt` ghi đè mật độ của một số loài trong từng bộ (`twilight`, `night`); loài không có trong bộ dùng `density` gốc (hàm `densityIn`). `journalHints[loài].periodHintVi` là tùy chọn. Mọi số đều `assumed`.

Fixture kiểm thử là JSON merge patch trong `fixtures/` (`fixtures.mjs`, `make-fixture.mjs`; phía Go là `gamedatatest.FixtureDir`).

- Mở rộng `"$byId"`: `{"$byId": {"<id>": <patch>}}` vá từng phần tử có `id` của một danh sách (null là xóa; id chưa có thì thêm vào cuối, theo thứ tự id tăng dần). Bộ ca thử chung cho JS và Go: `testdata/merge-patch-cases.json`.
- Fixture ghép được, áp theo thứ tự: `node make-fixture.mjs snakehead-lake,ten-minute-day <thư mục>`; Go: `gamedatatest.FixtureDir(tb, realDir, "a", "b")`.
- `short-day`: ngày 120 s, blend 5 s, ô thời tiết 40 s; chạy server bằng `make server-short-day`.
- `ten-minute-day`: ngày 600 s (chạng vạng 90 s), mọi thời lượng đồng hồ và thời tiết nhân 600/2400.
- `snakehead-lake`: đưa cá lóc vào `freshwater_lake_01` với mật độ của đề xuất `docs/content/species/snakehead.md` v2 mục 4. Cá lóc chỉ vào hồ qua fixture này cho tới sau buổi playtest ba loài (PLAN.md mục 16).
- Server trên fixture bất kỳ: `make server-fixture FIXTURE=a[,b]`, dùng database riêng `ufj_fixture`.
- Test Go đọc dữ liệu qua `gamedatatest.DataDir` nhận flag `-data.fixture=a[,b]` (chỉ ở các gói fishing, fish, session; luôn kèm `-run`).
