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
           snakehead-lake,weather-clear snakehead-lake,ten-minute-day; do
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

Bảng cấu hình nằm ở từng kịch bản: K1–K5 cho buổi ba loài, D, L, T và N cho buổi cá lóc.

1. [ ] **Lưu log** của người chơi đang chơi (bước 6), vì trang sẽ tải lại.
2. [ ] Dừng server và Vite bằng Ctrl+C ở terminal của chúng. Kiểm hai cổng đã trống: `ss -ltn | grep -E ':(18097|5215)\b'` không in gì.
3. [ ] Terminal 1, sinh dữ liệu. Ví dụ K1:

   ```bash
   pt_data long-day-clear 0.175
   ```

4. [ ] Terminal 1, ngay sau đó, chạy server. Đây là `make server` với database fixture, dữ liệu fixture và cổng riêng; log lưu thêm vào file:

   ```bash
   mkdir -p "$PT/logs"
   DATABASE_URL="$PT_DB" GAME_DATA_DIR="$PT/data" SERVER_ADDR=127.0.0.1:18097 \
   WS_ALLOWED_ORIGINS=http://localhost:5215,http://127.0.0.1:5215 \
     make server 2>&1 | tee "$PT/logs/server-$(date +%H%M%S).log"
   ```

   - Dòng log đầu phải là `msg="game data loaded" dir=<$PT/data>`.
   - **Không bao giờ** chạy fixture mà thiếu `DATABASE_URL="$PT_DB"`. Fixture cá lóc ghi cá lóc và dấu mốc vào database.
5. [ ] Terminal 2, Vite thứ hai, cùng dữ liệu với server:

   ```bash
   cd apps/web-game && UFJ_GAME_DATA_DIR="$PT/data" UFJ_SERVER=http://127.0.0.1:18097 UFJ_PORT=5215 \
     npx vite --config scripts/vite-alt.config.mjs
   ```

   Phải in `[vite-alt] game data from <$PT/data>`. Khởi động lại Vite ở mỗi cấu hình, kể cả khi chỉ đổi mốc giờ. Không chắc Vite tự đọc lại file dữ liệu nằm ngoài repo.
6. [ ] Terminal 3, kiểm tra:

   ```bash
   curl -s 127.0.0.1:18097/readyz          # {"status":"ok","db":"ok"}
   curl -s 127.0.0.1:18097/api/v1/version  # "phase":"6"
   curl -s localhost:5215/api/v1/version   # giống dòng trên: Vite proxy đúng server
   ```

7. [ ] Người chơi bấm F5 ở `http://localhost:5215`, rồi dán lại bộ ghi lượt câu (bước 5).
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

## 5. Bộ ghi lượt câu (`window.__ufjDebug`)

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

## 6. Lưu log

Trước mỗi lần đổi cấu hình, và cuối mỗi phần:

```js
__ptlog.player = 'N1'; __ptlog.part = 'A+B+E/K1';
copy(JSON.stringify(__ptlog, null, 1))
```

Rồi dán vào file mới, đúng tên ở bước 7.

Cuối buổi, xuất thêm cá đã lên bờ từ database fixture. Đây là bằng chứng phía server; chỉ có cá lên bờ, không có cú trượt:

```bash
docker compose exec -T db psql -U ufj -d ufj_fixture -c \
  "SELECT u.username, c.fish_species_id, c.weight, c.fishing_method, c.caught_at
     FROM catch_records c JOIN users u ON u.id = c.player_id
    WHERE c.caught_at > now() - interval '1 day' ORDER BY c.caught_at" > "$PT/catches-$(date +%F).txt"
```

## 7. Nơi lưu kết quả

Dùng mã người chơi (N1…), không tên thật.

```
docs/playtests/2026-12-09-results/
  three-species/
    build.txt                 # git rev, số file đổi, sha256sum $PT/data/*.json của từng cấu hình
    N1-notes.md               # bảng mục 6 của kịch bản, ghi chú quan sát, câu trả lời
    N1-K1.json, N1-K2.json…   # log bộ ghi lượt câu, mỗi cấu hình một file
    catches.txt               # xuất từ database (bước 6)
  snakehead/
    …                         # cùng cấu trúc; nhóm P-L5/P-L6: group-N-<người>.json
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
  - bộ ghi lượt câu ghi được một lượt `RETRIEVED`.
- Lệnh ở bước 2–6, chạy đúng như ghi (`pt_data`, `make server` với `DATABASE_URL="$PT_DB"`, Vite qua `npx`):
  - server nạp đúng thư mục;
  - tài khoản mới được tạo trong `ufj_fixture`, không phải `ufj`;
  - trang mở được, sổ cá 3 ô.
- Server (binary build từ cùng mã) nạp được và `/readyz` ok với K5 (0,74, đêm mưa), T (`snakehead-lake,weather-clear` ở 0,525, ngày 2 400 s), N (`snakehead-lake,ten-minute-day` ở 0,40, ngày 600 s) và L. Chưa mở trang trình duyệt với K5, T, N, L.

Chưa kiểm:
- Chrome có GPU thật, FPS thật, âm thanh trên loa;
- Vite mở ra mạng LAN cho P-L5 (buổi cá lóc, phần nhóm).
