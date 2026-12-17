# Checklist người điều phối – playtest 2026-12-09

Dùng cho hai buổi:
- `docs/playtests/2026-12-09-three-species-script.md` (chạy trước);
- `docs/playtests/2026-12-09-snakehead-script.md` (chạy sau).

Mọi lệnh chạy từ thư mục gốc của repo, trừ khi ghi khác. Cổng 18097 (server) và 5215 (Vite) dành cho buổi thử. Không đụng tới server :8080 và Vite :5173 đang dùng cho phát triển.

Khâu dựng máy đã chạy thử ngày 2026-12-09 trên Chrome headless (SwiftShader), xem mục cuối. Cảm giác, âm thanh và FPS trên GPU thật thì chưa ai kiểm.

## 1. Một lần, trước ngày thử

- [ ] `make install`.
- [ ] `make db-up`, rồi `docker compose ps` thấy `ufj-db-1` healthy.
- [ ] Tạo database riêng cho fixture nếu chưa có. Đây là đúng lệnh của `make server-fixture`:

  ```bash
  docker compose exec -T db psql -U ufj -d ufj -tAc "SELECT 1 FROM pg_database WHERE datname = 'ufj_fixture'" | grep -q 1 \
    || docker compose exec -T db createdb -U ufj ufj_fixture
  ```

- [ ] Kiểm mọi fixture hợp lệ. Mỗi dòng phải in `make-fixture: ... written to ...`:

  ```bash
  for f in long-day-clear three-species-balanced,long-day-clear \
           three-species-balanced,long-day-clear,weather-overcast \
           three-species-balanced,long-day-clear,weather-heavy-rain \
           snakehead-lake,snakehead-d,long-day-clear snakehead-lake,snakehead-l,long-day-clear \
           snakehead-lake,weather-clear snakehead-lake,ten-minute-day \
           bait-probe,long-day-clear; do
    node packages/game-data/make-fixture.mjs "$f" "$(mktemp -d)" || echo "HỎNG: $f"
  done
  ```

- [ ] Máy chơi:
  - `chrome://gpu` ghi "WebGL2: Hardware accelerated".
  - Có loa hoặc tai nghe.
  - Màn hình đủ lớn để dán giấy che dòng kết quả (kịch bản ba loài, mục 7).
- [ ] Tắt container Docker nặng của dự án khác.
- [ ] Ghi bản build vào file kết quả (bước 7):

  ```bash
  git rev-parse --short HEAD; git status --short | wc -l
  ```

## 2. Lệnh dùng chung (dán vào mỗi terminal)

```bash
export PT="$HOME/ufj-playtest"                      # dữ liệu fixture sinh ra; không nằm trong repo
export PT_DB='postgres://ufj:ufj_dev_password@127.0.0.1:5433/ufj_fixture?sslmode=disable'
mkdir -p "$PT"
# pt_data <fixture>[,<fixture>...] <phần của ngày 0..1 | none>
#   Sinh dữ liệu vào $PT/data. Với một số trong [0, 1): ghi originUnixS sao cho NGAY LÚC NÀY
#   là phần đó của ngày (đồng hồ chạy theo giờ thật; ngày 7 200 s của long-day-clear,
#   600 s của ten-minute-day, 2 400 s của dữ liệu thật). Khởi động server ngay sau đó.
pt_data() {
  rm -rf "$PT/data" && node packages/game-data/make-fixture.mjs "$1" "$PT/data" || return 1
  [ "$2" = none ] && return 0
  node -e 'const fs=require("fs"),f=process.argv[1]+"/fishing.json",d=JSON.parse(fs.readFileSync(f,"utf8")),c=d.worldClock,frac=Number(process.argv[2]);if(!(frac>=0&&frac<1))throw new Error("frac in [0,1)");c.originUnixS=Math.floor(Date.now()/1000)-Math.round(frac*c.dayLengthS);fs.writeFileSync(f,JSON.stringify(d,null,2)+"\n");const p=c.periods.filter(x=>x.startFrac<=frac).pop();console.log(`originUnixS=${c.originUnixS}: now at ${frac} of a ${c.dayLengthS} s day (period ${p.id})`)' "$PT/data" "$2"
}
```

`pt_data` không sửa gì trong repo. Nó chỉ ghi vào `$PT/data`, rồi ghi một số nguyên vào `fishing.json` ở đó. `originUnixS` là trường dữ liệu có sẵn, validation nhận mọi số nguyên.

## 3. Dựng một cấu hình (mỗi lần đổi phần hay đổi người)

Bảng cấu hình nằm ở từng kịch bản: K1–K6 cho buổi ba loài, D, L, T và N cho buổi cá lóc. Phần I (K6) có các bước riêng ở mục 5b.

1. [ ] **Lưu log** của người chơi đang chơi (bước 6), vì trang sẽ tải lại.
2. [ ] Dừng server và Vite bằng Ctrl+C ở terminal của chúng. Kiểm hai cổng đã trống: `ss -ltn | grep -E ':(18097|5215)\b'` không in gì.
3. [ ] Terminal 1, sinh dữ liệu. Ví dụ K1:

   ```bash
   pt_data long-day-clear 0.175
   ```

4. [ ] Terminal 1, ngay sau đó, chạy server. Đây là `make server` với database fixture, dữ liệu fixture và cổng riêng; log lưu thêm vào file:

   ```bash
   mkdir -p "$PT/logs"
   DATABASE_URL="$PT_DB" GAME_DATA_DIR="$PT/data" GAME_DATA_ALLOW_FIXTURE=1 SERVER_ADDR=127.0.0.1:18097 \
   WS_ALLOWED_ORIGINS=http://localhost:5215,http://127.0.0.1:5215 PLAYTEST_RECORD_DIR="$PT/record" \
     make server 2>&1 | tee "$PT/logs/server-$(date +%H%M%S).log"
   ```

   - `PLAYTEST_RECORD_DIR` bật bộ ghi số liệu của server (gói playtest mục 5.0). Phải có dòng WARN `PLAYTEST_RECORD_DIR is set` kèm `path=$PT/record/server-….jsonl`. Mỗi trạm một thư mục `$PT/record`, giữ nguyên qua mọi cấu hình; không xóa giữa các buổi.

   - Dòng log đầu phải là `msg="game data loaded" dir=<$PT/data>`, kèm `sha256=…` và `fixtures=[…]` đúng tên fixture của cấu hình.
   - Từ 2026-12-15 server từ chối khởi động trên dữ liệu fixture nếu thiếu `GAME_DATA_ALLOW_FIXTURE=1` ("fixture data (…): refused"). Thư mục `$PT/data` phải là đường dẫn tuyệt đối.
   - **Không bao giờ** chạy fixture mà thiếu `DATABASE_URL="$PT_DB"`. Fixture cá lóc ghi cá lóc và dấu mốc vào database.
5. [ ] Terminal 2, Vite thứ hai, cùng dữ liệu với server:

   ```bash
   cd apps/web-game && UFJ_GAME_DATA_DIR="$PT/data" UFJ_SERVER=http://127.0.0.1:18097 UFJ_PORT=5215 \
     npx vite --config scripts/vite-alt.config.mjs
   ```

   Phải in `[vite-alt] game data from <$PT/data>`. Client và server phải dùng cùng thư mục: lệch một byte thì server từ chối người chơi với biểu ngữ "The game was updated…" (`docs/design/phase-7-game-data-version.md`). Khởi động lại Vite ở mỗi cấu hình, kể cả khi chỉ đổi mốc giờ. Không chắc Vite tự đọc lại file dữ liệu nằm ngoài repo.
6. [ ] Terminal 3, kiểm tra:

   ```bash
   curl -s 127.0.0.1:18097/readyz          # {"status":"ok","db":"ok"}
   curl -s 127.0.0.1:18097/api/v1/version  # "phase":"6"
   curl -s localhost:5215/api/v1/version   # giống dòng trên: Vite proxy đúng server
   ```

   Từ 2026-12-15: `gameDataSha256` của server phải trùng hash của trang. Mở `http://localhost:5215`, trong console gõ `__ufjDebug.gameDataSha256` (bản dev in cả dòng cảnh báo có hash lúc tải). Lệch thì người chơi sẽ bị từ chối với biểu ngữ "The game was updated…": kiểm lại `UFJ_GAME_DATA_DIR` của Vite.

7. [ ] Ở terminal `ptmark` (mục 5.1), gõ `p <người> <tài khoản> <phần> <cấu hình>` của phần sắp chơi, **trước khi** người chơi bấm F5 hay đăng nhập. Rồi người chơi bấm F5 ở `http://localhost:5215`, và dán lại bộ ghi lượt câu (mục 5.2).
8. [ ] Mở bảng Status, xem "Quality" và "Sound" đúng như phần yêu cầu.

Giờ trong ngày và thời tiết lúc đó đọc ở DevTools: `__ufjDebug.sky()`, các trường `period`, `dayFrac`, `serverWeather`. Bộ ghi lượt câu cũng ghi chúng.

## 4. Kiểm tra trước buổi (một mình, khoảng 20 phút)

- [ ] Dựng K1 (bước 3). Đăng nhập bằng một tài khoản thử, không phải tài khoản người chơi.
- [ ] FPS góc trái trên ở High và Low. Ghi cả hai.
- [ ] **Nghe một vòng**, Sound "On". Ghi riêng mọi lỗi âm thanh; đó không phải dữ liệu người chơi:
  - [ ] ném phao, ném chì (B);
  - [ ] phao `plip` khi cắn;
  - [ ] tiếng hãm khi kéo;
  - [ ] chuông câu đáy (tinh, keng, cạch);
  - [ ] âm nền ngày;
  - [ ] dấu hiệu mặt nước, nếu nghe được.
- [ ] Dựng K5 (đêm mưa). Nghe mưa và âm nền đêm, xem phao và ngọn cần có đọc được không.
- [ ] Dán thử bộ ghi lượt câu, câu một lượt, `__ptlog.summary()` phải in một dòng.
- [ ] Dán giấy che dòng kết quả. Chụp màn hình để chắc giấy che đúng chỗ.
- [ ] Với buổi cá lóc: dựng D, đi tới mép sậy tây nam, mở sổ cá (J). Phải có 4 ô: rô phi, chép, trắm, cá lóc.

## 5. Bộ ghi số liệu

Hai bộ ghi chạy song song, cả hai đều cần:
- **Bộ ghi của server** (`PLAYTEST_RECORD_DIR`, mục 3 bước 4) ghi mọi cột [server] của gói playtest mục 5: lượt ném, chỗ đứng, điểm phao rơi, cắn, loài (cả lượt mất mồi), cú giật so với cửa sổ, kết quả, cân, vị trí 5 s một lần, dấu hiệu gửi cho người chơi.
- **Bộ ghi lượt câu trên DevTools** (mục 5.2) cho các cột [client]: inset, ngọn cần trong khung, keng → giật (`heavyToStrikeMs`), FPS, tắt tiếng, góc nhìn.

### 5.1. Dấu của người điều phối (`ptmark`)

Một terminal riêng, mở suốt buổi, trên máy của người điều phối, **không phải máy của người chơi** (dòng in lại có tên loài; ở 3S C, D, G và CL phần 1 người chơi không được thấy). Chạy qua SSH vào máy chạy server để dấu và sự kiện cùng một đồng hồ:

```bash
ssh -t <máy server> 'cd <repo>/services/server && go run ./cmd/ptmark -dir=<$PT của máy server>/record'   # đường tuyệt đối trên máy server
```

Không SSH được thì chạy `ptmark` trên máy thứ hai, ghi vào thư mục của trạm, sau khi kiểm `timedatectl` trên cả hai máy báo `System clock synchronized: yes` (NTP).

- [ ] **`p N1 n1 B1-A K1`** trước khi người chơi đăng nhập, ở mỗi phần (tên phần ở gói playtest mục 5.0). Hết phần mà không sang phần khác: `e`.
- [ ] **Đoán loài:** `g <loài>` ngay sau tín hiệu, `G <loài>` sau fight, `?` là không biết. Gõ được phần đầu tên (`g ti`). Gõ `G` trước khi người chơi ném lại. Báo cáo nói một dấu không gán được thì gõ lại `G <loài> <phần>#<số lượt>`, ví dụ `G gr B1-C#2` (cột # của bảng từng lượt); gõ lúc nào cũng được, kể cả cuối ngày sau `e`. `#2` không kèm phần là lượt 2 của phần đang chạy.
- [ ] **Ghi chú:** `o <nguyên văn người chơi>`, `h <gợi ý đã nói>`, `n <ghi chú>`. B3 C: `f` mỗi lần người chơi nói "cá" (nguồn phụ; nguồn chính là phím Insert của bộ đánh dấu DN 4.5).
- [ ] B4: `p` cho từng người, rồi `@N3 G tilapia` cho người không phải người hiện tại.
- Mỗi dòng gõ xong được in lại kèm giờ; dòng bắt đầu bằng `!` là bị từ chối, gõ lại.

### 5.2. Bộ ghi lượt câu (`window.__ufjDebug`)

- File: `docs/playtests/2026-12-09-bite-logger.js`. Chỉ đọc `window.__ufjDebug`, không gửi gì lên server.
- `__ufjDebug` chỉ có ở bản dev (Vite). Bản build production không có.
- Cách dán:
  - Mở DevTools (F12). Tách ra cửa sổ riêng, đặt ở màn hình của người điều phối, để người chơi không thấy.
  - Tab Console, dán toàn bộ nội dung file, Enter. Phải thấy `[ptlog] logging`.
  - Dán lại sau **mỗi** lần trang tải lại (F5, đổi cấu hình), vì tải lại là mất log.
  - Nhanh hơn: lưu file thành một Snippet (Sources → Snippets), rồi chạy bằng Ctrl+Enter.
- Ghi gì:
  - `__ptlog.casts`: mỗi lượt có kết quả (`LANDED`, `LINE_BREAK`, `HOOK_LOST`, `MISS_EARLY`, `MISS_LATE`, `BAIT_STOLEN`, `RETRIEVED`), với:
    - `method`, `period`, `dayFrac`, `weather`, `fps`, `muted`, vị trí;
    - `waitS` (phao chạm nước → cắn);
    - `tStrike`, inset (`insetAtStrike`), ngọn cần trong khung (`tipInViewAtStrike`), `cameraModeAtStrike`;
    - `heavyToStrikeMs` (keng đầu tiên → bấm giật, câu đáy);
    - `tPlunge`, `tSurface`, `surfaceToStrikeMs` (bụp, lóc của cá lóc);
    - loài, hoặc `missedSpeciesId` khi giật trượt.
  - `__ptlog.events`: đổi phase.
  - `__ptlog.track`: mỗi 5 s, vị trí, phase, buổi, thời tiết, FPS.
- Thời gian đo bằng `performance.now()` của trang, bước 30 ms. Độ trễ "keng → giật" là theo lúc client nhận trạng thái, không theo giờ server.
- Wire-tap (`apps/web-game/scripts/lib/wire-tap.mjs`) chỉ cài được từ script puppeteer trước khi trang tải, nên không dùng được với Chrome của người chơi. Buổi thử không cần nó.

## 5b. Phần I – thăm dò mồi (K6)

Kịch bản: `docs/playtests/2026-12-09-three-species-script.md`, phần I. Hai lượt 8 phút, câu phao ở bến. Mồi chỉ đổi qua `?bait=` trên URL, và chỉ bản dev (Vite) đọc tham số này.

**Server ghi gì.** Chỉ ở khu vực có hơn một mồi (K6; mọi cấu hình khác không có các dòng này):
- `msg="cast accepted"` mỗi lượt ném được nhận, có `player_id`, `user_id`, `method`, `bait_id`.
- `msg=bite` mỗi cú cắn bắt đầu, có `player_id`, `user_id`, `species`, `bait_id`. Có cả cú cắn người chơi để mất mồi (`BAIT_STOLEN`) hay giật trượt. Loài ở dòng này không gửi xuống client, nên bộ ghi lượt câu không có loài của lượt mất mồi. **Để chấm P-B1, đếm loài từ log server, không từ `__ptlog`.**

**Các bước.**

1. [ ] Lưu log phần trước của người chơi (mục 6).
2. [ ] Dựng K6 theo mục 3, bước 2–6, với dữ liệu:

   ```bash
   pt_data bait-probe,long-day-clear 0.175
   ```

   Log server phải được `tee` vào `$PT/logs/` như ở mục 3, bước 4. Các lệnh dưới đọc từ đó.
3. [ ] Lượt đầu, mở đúng URL (toàn màn hình bằng F11 của trình duyệt, không che dòng kết quả):
   - người lẻ (N1, N3, N5), mồi cám: `http://localhost:5215/`
   - người chẵn (N2, N4), ngô: `http://localhost:5215/?bait=corn`
4. [ ] Dán bộ ghi lượt câu (mục 5.2). Ở Console, `__ptlog.bait` phải là `null` (cám) hoặc `"corn"`.
5. [ ] **Sau lượt ném đầu tiên của lượt**, kiểm server nhận đúng mồi:

   ```bash
   grep -h 'msg="cast accepted"' "$(ls -t "$PT"/logs/server-*.log | head -1)" | tail -1
   ```

   Dòng cuối phải có `bait_id=basic_bait` (lượt cám) hoặc `bait_id=corn` (lượt ngô). Không có dòng nào: server không chạy K6, dừng lại và dựng lại. Mồi sai: kiểm URL.
6. [ ] Hết 8 phút: người chơi thu cần. Lưu log của lượt, trước khi tải lại trang:

   ```js
   __ptlog.player = 'N1'; __ptlog.part = 'I-cám';   // hoặc 'I-ngô'
   copy(JSON.stringify(__ptlog, null, 1))
   ```

   Dán vào `N1-I-cam.json` (hoặc `N1-I-ngo.json`), xem mục 7.
7. [ ] Đổi mồi **từ DevTools trên màn hình người điều phối**, không thoát toàn màn hình, không gõ vào thanh địa chỉ trước mặt người chơi. Ở Console:

   ```js
   location.search = '?bait=corn'   // sang ngô
   location.search = ''             // về cám
   ```

   Trang tải lại. Dán lại bộ ghi lượt câu, kiểm `__ptlog.bait`, rồi người chơi ném mới. Lặp bước 5 và 6 cho lượt hai.
   - Chưa kiểm trên máy chơi: toàn màn hình F11 có còn sau khi trang tải lại hay không. Nếu mất, bấm lại F11 trước khi người chơi ném.
8. [ ] Cuối phần I của mỗi người, đếm cú cắn theo người, mồi và loài từ log server:

   ```bash
   docker compose exec -T db psql -U ufj -d ufj_fixture -tA -F' ' -c "SELECT id, username FROM users" \
     | LC_ALL=C sort > "$PT/users.txt"
   cat "$PT"/logs/server-*.log \
     | sed -nE 's/.* msg=bite .* user_id=([^ ]+) species=([^ ]+) bait_id=([^ ]+) .*/\1 \3 \2/p' \
     | LC_ALL=C sort | LC_ALL=C join - "$PT/users.txt" \
     | awk '{print $4, $2, $3}' | LC_ALL=C sort | uniq -c | tee "$PT/bait-bites-$(date +%F).txt"
   ```

   Bảng "Theo mồi" của `ptreport` (mục 6) cho cùng số theo mã người, phần và mồi; lệnh dưới vẫn dùng được để đối chiếu.

   Mỗi dòng in ra có dạng `<số cú cắn> <tài khoản> <mồi> <loài>`. Ví dụ `7 n1 basic_bait tilapia` là bảy cú cắn rô phi ở lượt cám của tài khoản `n1`. Đây là số "rô phi, chép" của mỗi lượt trong bảng thăm dò mồi của kịch bản. Bỏ qua dòng của tài khoản thử của người điều phối.
   - Lệnh đếm mọi cú cắn trong mọi file log ở `$PT/logs/`. Một tài khoản chỉ câu K6 ở phần I, nên mồi tách được hai lượt. Nếu một người chơi phần I hai lần, tách theo file log hoặc theo `server_tick`.
9. [ ] Xuất `catch_records` có cột `bait_id` (mục 6), đối chiếu: cá lên bờ ở lượt ngô phải có `bait_id = corn`.

## 6. Lưu log

Trước mỗi lần đổi cấu hình, và cuối mỗi phần:

```js
__ptlog.player = 'N1'; __ptlog.part = 'A+B+E/K1';
copy(JSON.stringify(__ptlog, null, 1))
```

Rồi dán vào file mới, đúng tên ở bước 7.

Cuối buổi, xuất thêm cá đã lên bờ từ database fixture. Đây là bằng chứng phía server; chỉ có cá lên bờ, không có cú trượt. Cột `bait_id` là mồi của lượt ném (`basic_bait` ở mọi cấu hình trừ lượt ngô của phần I):

```bash
docker compose exec -T db psql -U ufj -d ufj_fixture -c \
  "SELECT u.username, c.fish_species_id, c.weight_g, c.bait_id, c.fishing_method, c.caught_at
     FROM catch_records c JOIN users u ON u.id = c.player_id
    WHERE c.caught_at > now() - interval '1 day' ORDER BY c.caught_at" > "$PT/catches-$(date +%F).txt"
```

Cuối mỗi ngày (hoặc cuối buổi), dựng báo cáo từ bản ghi server, với database của trạm đó:

```bash
mkdir -p docs/playtests/2026-12-17-results/record/tram1
cd services/server && go run ./cmd/ptreport -dir="$PT/record" -db="$PT_DB" -out=../../docs/playtests/2026-12-17-results/record/tram1/report.md
```

Chỉ `report.md` vào repo. **Không chép `server-*.jsonl` hay `marks.jsonl` vào repo**: chúng có id tài khoản, vị trí người chơi theo thời gian và nguyên văn lời người chơi. Bản ghi thô ở lại `$PT/record` trên máy của trạm, thư mục quyền 0700 (`chmod 700 "$PT/record"`), để dựng lại báo cáo khi cần. Xóa `$PT/record` khi các báo cáo `/playtest phân tích` của mọi phần dùng nó đã viết xong và người dùng đã chấp nhận.

Đọc mục "Cảnh báo chất lượng dữ liệu" của báo cáo ngay: dấu `p` gõ trễ, dấu đoán không gán được, server khởi động lại giữa phần. Sửa dấu đoán còn kịp khi người chơi vẫn nhớ: gõ lại `G <loài> <phần>#<số lượt>` (mục 5.1), rồi chạy lại `ptreport`.

## 7. Nơi lưu kết quả

Dùng mã người chơi (N1…), không tên thật.

```
docs/playtests/2026-12-09-results/
  three-species/
    build.txt                 # git rev, số file đổi, sha256sum $PT/data/*.json của từng cấu hình
    N1-notes.md               # bảng mục 6 của kịch bản, ghi chú quan sát, câu trả lời
    N1-K1.json, N1-K2.json…   # log bộ ghi lượt câu, mỗi cấu hình một file
    N1-I-cam.json, N1-I-ngo.json  # phần I, mỗi lượt một file (mục 5b)
    catches.txt               # xuất từ database (bước 6), có cột bait_id
    bait-bites.txt            # cú cắn theo người, mồi, loài từ log server (mục 5b, bước 8)
  snakehead/
    …                         # cùng cấu trúc; nhóm P-L5/P-L6: group-N-<người>.json
```

Báo cáo `ptreport` của mọi buổi nằm chung một chỗ, mỗi trạm một thư mục (mục 6). Bản ghi thô (`server-*.jsonl`, `marks.jsonl`) không vào repo; nó ở `$PT/record` trên máy của trạm, quyền 0700, tới khi phân tích xong (mục 6):

```
docs/playtests/2026-12-17-results/record/
  tram1/
    report.md                 # ptreport, chỉ mã người chơi
```

Sau đó chạy `/playtest phân tích docs/playtests/2026-12-09-results/three-species/`, và tương tự cho `snakehead/`.

## 8. Dọn dẹp

- Ctrl+C server và Vite. Kiểm `ss -ltn | grep -E ':(18097|5215)\b'` không còn gì.
- `$PT/data` để lại cũng được: nó không nằm trong repo và không được server dev đọc.
- Database `ufj_fixture` giữ tài khoản người chơi và cá của buổi thử. Không xóa trước khi đã xuất log ở bước 6.

## Đã chạy thử khâu dựng (2026-12-09, không phải playtest)

Trên máy phát triển, Chrome headless SwiftShader, server và Vite ở 18097 và 5215:
- Tám tổ hợp fixture ở bước 1 đều hợp lệ.
- `fixtures/snakehead-d.patch.json` dùng một mình thì bị từ chối đúng như mong đợi: "snakehead is not a species of this zone".
- K-tương đương `three-species-balanced,long-day-clear,weather-overcast` ở mốc 0,175:
  - server log `game data loaded dir=…`; `/readyz` ok; `/api/v1/version` có `"phase":"6"`;
  - client nhận `period: day`, `serverWeather: overcast`, `dayFrac` 0,186 sau khoảng 1,5 phút;
  - một lượt câu đáy và một lượt câu phao được bộ ghi lượt câu ghi đủ (keng → giật 295 ms);
  - sổ cá 3 ô.
- `snakehead-lake,snakehead-d,long-day-clear`:
  - sổ cá 4 ô;
  - `fishing-real.mjs --walk=-57.1,27.05 --yaw=1.047` đi tới mép sậy tây nam; 6 lượt có một cá lóc lên bờ;
  - từ commit 259fd87 (lực ném theo thời gian giữ thật), giữ mặc định 800 ms ném xa 21–22 m, ra khỏi mép sậy, nên phải thêm `--hold=450` (phao rơi 12–15 m); lần chạy 2026-12-15 với `--yaw=1.0 --hold=450` trên `snakehead-lake,snakehead-d`: 10 lượt, hai cá lóc lên bờ, một `MISS_EARLY` có ghi chú cá lóc;
  - bộ ghi lượt câu ghi được một lượt `RETRIEVED`.
- Lệnh ở bước 2–6, chạy đúng như ghi (`pt_data`, `make server` với `DATABASE_URL="$PT_DB"`, Vite qua `npx`):
  - server nạp đúng thư mục;
  - tài khoản mới được tạo trong `ufj_fixture`, không phải `ufj`;
  - trang mở được, sổ cá 3 ô.
- Server (binary build từ cùng mã) nạp được và `/readyz` ok với K5 (0,74, đêm mưa), T (`snakehead-lake,weather-clear` ở 0,525, ngày 2 400 s), N (`snakehead-lake,ten-minute-day` ở 0,40, ngày 600 s) và L. Chưa mở trang trình duyệt với K5, T, N, L.

Chưa kiểm:
- Chrome có GPU thật, FPS thật, âm thanh trên loa;
- Vite mở ra mạng LAN cho P-L5 (buổi cá lóc, phần nhóm).
