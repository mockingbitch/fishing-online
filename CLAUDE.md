# Ultimate Fishing Journey

Game mô phỏng câu cá 3D chạy trên trình duyệt. Client là React + TypeScript + Babylon.js, server là Go.

`PLAN.md` là nguồn sự thật duy nhất về thiết kế, phạm vi và kiến trúc. Đọc mục liên quan trong PLAN.md trước khi làm bất cứ việc gì.

## Trạng thái

Phase hiện tại: **Phase 7 – Optimization & Release** (người dùng xác nhận qua cổng Phase 6 ngày 2026-12-15). Thứ tự: hạ tầng trước (FPS trên GPU thật, tương thích trình duyệt, security review, build Docker, monitoring, deploy, hash `game-data`); chống bot, load test và tối ưu mạng sau buổi playtest fight và buổi playtest ba loài (PLAN.md mục 15 Phase 7, mục 16 dòng "Thứ tự Phase 7").

Nợ từ Phase 6: chưa có playtest nào (ngày/đêm, câu đáy P1–P6, góc nhìn thứ nhất, cá lóc, mồi theo loài P-B1), âm thanh chuông và mưa chưa ai nghe, FPS trên GPU thật mới đo headless (GTX 1080, driver NVIDIA, 2026-12-18: 60 FPS ở bốn cảnh Low và High, bỏ khóa nhịp 304–560 FPS), chưa đo có cửa sổ. Sông Bước 1 chưa làm, ra khỏi cổng, làm sau buổi playtest ba loài. Cá lóc và mồi ngô chỉ có qua fixture; T12d (84,9–89,2 %) và D5 của cá lóc còn KNOWN GAP (cổng 95 %). Cá vẽ ra đứng im ở bờ được tạm chấp nhận tới playtest ba loài (PLAN.md mục 16.1). C1/C1t/C1r của tranh cá đã đo lại sau bản sửa P4 (2026-12-16, đạt mục tiêu, cổng `-fish.crowd.gate`); đuôi chờ khi cả nhóm ném lại sau 45–60 s (13,7–34,1 % ở 12 m) người dùng chấp nhận tạm 2026-12-17, kiểm lại ở playtest đông người. Danh sách nợ chuẩn bị phát hành ở `docs/content/backlog.md`, mục "Nợ đưa sang chuẩn bị phát hành".

Nợ từ Phase 5: sổ cá đã được thấy cập nhật trên trình duyệt với server thật ngày 2026-12-17 (`fishing-real.mjs --plan=journal,land×5,journal`: rô phi 0,51 kg lên bờ, sổ đổi 15 → 16 con, 14,3 → 14,8 kg, dòng mới đầu danh sách gần đây; chưa thấy ô loài mới hay dấu mới vì tài khoản đã có loài đó), âm thanh chưa ai nghe, chưa playtest. Tiến trình chỉ giữ chân khoảng 1–1,5 giờ (mô phỏng); economy, nâng cấp thiết bị, hộp lưỡi, bảng xếp hạng đã dời.

Nợ từ Phase 4: cổng chưa qua vì chưa có hai người thật chơi cùng hồ đối chiếu PLAN.md mục 3.3, chưa đo FPS có cửa sổ trên GPU thật (script `two-players.mjs` đã chạy lại 2026-12-17 trên bản hiện tại: `--one-browser` 20 ĐẠT / 0 KHÔNG ĐẠT, các mục mất mạng và ẩn tab chưa kiểm được vì FPS khoảng 1; hai Chrome riêng 34 ĐẠT / 0 KHÔNG ĐẠT, chỉ còn FPS của B, đo trên SwiftShader nên không tính; 2026-12-18 bản sao chạy headless trên GTX 1080 driver NVIDIA: 31–32 ĐẠT / 0 KHÔNG ĐẠT, FPS của B 60, mục FPS vẫn chưa có ngưỡng). Người dùng cho đi tiếp sang Phase 5 khi các khoản này còn nợ.

Nợ từ Phase 2–3: cổng chưa qua vì chưa có playtest nội bộ cho cảm giác fight và sự khác biệt giữa ba loài (kịch bản: `docs/playtests/2026-12-03-fight-fish-ai-script.md`). Người dùng cho đi tiếp sang Phase 4 khi khoản này còn nợ.

Nợ từ Phase −1: cổng Phase −1 chưa qua vì chưa có playtest với người thật. Ngày 2026-12-02 người dùng yêu cầu đi tiếp sang các phase sau trong khi playtest còn nợ. Kết quả playtest vẫn phải có trước khi cân bằng mô hình fight ở Phase 2. Bằng chứng sẽ lấy từ phần A, B, C của buổi ba loài trên game thật với người ngoài đội, không chạy prototype riêng (người dùng chốt 2026-12-17; các playtest còn nợ gộp vào `docs/playtests/2026-12-17-release-playtest-pack.md`, phương án 5 người, PLAN.md mục 16 dòng "Gói playtest trước phát hành").

Chỉ skill `/phase-gate` được đổi dòng này, và chỉ sau khi người dùng xác nhận.

## Bất biến kiến trúc

Vi phạm một trong các điều sau là lỗi chặn, không phải góp ý:

1. Simulation gameplay (lực căng, drag, stamina cá, chiều dài dây, Fish AI) chỉ viết một lần, bằng Go, trên server.
2. Client không tự tính kết quả câu cá. Nó gửi input và nội suy trạng thái từ server.
3. XPBD trên client chỉ để vẽ dây. Không lấy lực căng từ constraint của XPBD.
4. Client prediction chỉ áp dụng cho di chuyển nhân vật.
5. Client không gửi trường kết quả như `fish_weight`, `catch_success`, loài cá, phần thưởng.
6. Simulation dùng fixed timestep và tách khỏi rendering.
7. Dữ liệu cá, thiết bị, môi trường nằm trong `packages/game-data`, không hardcode trong logic.
8. Backend là một service Go duy nhất. Không thêm service, Redis, physics engine đa dụng hay WebGPU trước phase mà PLAN.md quy định. Công cụ vận hành ngoài đường đi của request (Prometheus, Alertmanager trong profile compose `monitoring`) không tính là service của backend (PLAN.md mục 16, dòng "Monitoring").
9. React không quản lý từng frame. HUD thay đổi mỗi frame cập nhật qua DOM ref hoặc Babylon GUI.

Ngoại lệ duy nhất: Phase −1 là prototype bỏ đi, nằm trong `prototypes/feel/`, được phép chạy mô hình fight bằng TypeScript trên client và không có server.

## Quy trình làm việc

1. **Xác định phạm vi.** Việc thuộc phase nào, mục nào trong PLAN.md. Việc ngoài phase hiện tại thì không làm; nội dung mới ghi vào `docs/content/backlog.md`.
2. **Thiết kế trước khi viết** nếu việc chạm tới interface giữa client và server, protocol, schema database hoặc mô hình simulation: dùng agent `game-architect`.
3. **Implement** bằng agent đúng chuyên môn (bảng bên dưới).
4. **Kiểm chứng.** Build và test phải chạy thật. Gameplay phải được chạy thật trên trình duyệt, không chỉ đọc code.
5. **Review đối kháng** bằng `/adversarial-review`. Bắt buộc khi thay đổi chạm tới: mô hình simulation, protocol, schema database, một quyết định trong PLAN.md mục 16, nội dung game mới, hoặc khi qua cổng phase.
6. **Ghi quyết định** bằng `/decision` nếu thay đổi làm lệch PLAN.md.

## Agents

| Agent | Dùng khi |
|---|---|
| `game-architect` | Thiết kế interface, kiểm tra thay đổi so với bất biến và PLAN.md. Chỉ đọc. |
| `adversarial-reviewer` | Phản biện độc lập một diff, thiết kế hoặc tài liệu. Chỉ đọc. Gọi qua `/adversarial-review`. |
| `game-designer` | Thiết kế nội dung: loài cá, thiết bị, khu vực, chế độ chơi, cân bằng. |
| `simulation-engineer` | Mô hình câu cá và Fish AI trong Go. |
| `server-engineer` | Vòng tick, WebSocket, protocol, session, auth, database. |
| `web-game-engineer` | Babylon.js, camera, XPBD hiển thị, HUD, âm thanh. |
| `asset-engineer` | Sinh, dọn, tối ưu, render ảnh xem trước và kiểm tra asset 3D. Gọi qua `/asset-gen`. |
| `qa-engineer` | Viết và chạy test, benchmark, kiểm chứng tiêu chí nghiệm thu. |

Chỉ chia việc cho nhiều agent khi interface giữa các phần đã rõ.

## Skills

| Skill | Mục đích |
|---|---|
| `/adversarial-review [đối tượng]` | Công kích, bảo vệ, phán quyết cho một thay đổi hoặc tài liệu. |
| `/phase-gate` | Kiểm tra deliverables của phase hiện tại và quyết định có sang phase sau không. |
| `/content-design <ý tưởng>` | Phát triển một nội dung game mới thành đề xuất có thể phản biện. |
| `/decision <quyết định>` | Ghi một quyết định vào PLAN.md và sửa mọi chỗ liên quan. |
| `/playtest` | Chuẩn bị kịch bản playtest và phân tích kết quả theo tiêu chí trải nghiệm. |
| `/asset-gen <id\|all\|check>` | Chạy quy trình asset 3D tự động và dựng trang duyệt. Thuộc Phase 1. |

## Quy ước

- Tài liệu viết bằng tiếng Việt. Code, tên biến, tên file, commit message viết bằng tiếng Anh.
- Không tạo placeholder để giả vờ hoàn thành gameplay. Phần chưa làm thì nói rõ là chưa làm.
- Không báo hoàn thành khi chưa build và test. Test fail thì báo fail kèm output.
- Không bịa kết quả playtest hay số liệu benchmark. Thiếu dữ liệu thì hỏi người dùng.
- Mỗi con số cân bằng (tốc độ, lực, thời gian) phải nằm trong file cấu hình và ghi rõ là giả định hay đã qua playtest.
- Một chỉ số hay cơ chế chỉ được thêm khi nêu được người chơi sẽ cảm nhận nó như thế nào.

## Lệnh build và test

Chạy từ thư mục gốc:

```bash
make install    # npm install cho workspaces (apps/*, packages/*)
make db-up      # PostgreSQL 18 trong Docker, cổng 5433
make server     # server Go ở 127.0.0.1:8080 (khóa dev chỉ được nhận qua Makefile, AUTH_ALLOW_DEV_KEY=1); DATABASE_URL đã có mặc định trong Makefile
make web        # client ở http://localhost:5173, proxy /healthz /readyz /api /ws sang :8080
make lint       # go vet + eslint + tsc
make test       # go test -race -count=1 + bài đo Fish AI (không race, một đến hai phút) + vitest + node --test; cần db-up để các test PostgreSQL không bị bỏ qua
make build      # binary server + bản build client
make check      # lint, test, build
make measure    # các cổng cân bằng Phase 6 nằm ngoài make test (D3, D4/D5, R13b đầy đủ, cá lóc), khoảng 15 phút; chạy trước cổng phase và sau mọi thay đổi làm đổi thứ tự rút số ngẫu nhiên của Fish AI
```

Chạy riêng một phần:

```bash
cd services/server && DATABASE_URL=postgres://ufj:ufj_dev_password@127.0.0.1:5433/ufj?sslmode=disable go test -race -count=1 ./...   # thiếu DATABASE_URL thì test store bị bỏ qua mà vẫn báo ok
npm run test -w @ufj/web-game
npm test -w @ufj/game-data
npm run smoke -w @ufj/web-game     # mở client trên Chrome headless (cần `make web`; có `make server` thì kiểm cả vào phòng và đi bộ); bị server từ chối thì in lý do và thoát 1 ngay
cd apps/web-game && node scripts/smoke.mjs <url> --expect-reject=game-data-mismatch   # Phase 7: client có dữ liệu khác server phải bị từ chối, có biểu ngữ và nút Reload (exit 0 khi đúng như vậy)
node tools/assets/cli.mjs publish --to apps/web-game/public/assets --include-checked   # sinh đồ vật 3D cho client
cd services/server && go run ./cmd/wsprobe -scenario fish   # lái server thật qua WebSocket (demo, burst, fish, fishburst, castspam, bottom...; -method=float|bottom)
cd services/server && go test -count=1 ./internal/session -run TestJourneyMeasure -v   # Phase 5: thời gian tới con Cúp đầu tiên, tỉ lệ hạng trên cá lên bờ (bot giật hoàn hảo, là cận dưới)
cd services/server && go test -count=1 -timeout 30m ./internal/session -run TestJourneyMeasure -v -journey.start=night -journey.seeds=1000   # như trên nhưng vào hồ lúc khác (noon|dawn|day|dusk|night = giữa phần đã ổn định của buổi, hoặc phân số của ngày), thêm bảng tới con cá đầu tiên và độ trải p10–p90; không có cờ thì giữ nguyên bảng lúc trưa
cd services/server && go test -count=1 ./internal/fish -run 'TestPeriodTrack|TestRecastAroundPeriodChange' -v   # Phase 6: D4/D5 chuyển buổi (không nằm trong make test, ~3 phút)
cd services/server && go test -count=1 -timeout 30m -run TestJourneyD3 ./internal/session -v -journey.d3seeds=100   # Phase 6 D3: buổi câu 60 phút ở mọi giờ chênh ≤ 10 % (cần ≥ 80 lượt, ~5 phút)
cd services/server && go test -count=1 -timeout 180m ./internal/fish -run TestCrowdMeasure -v -fish.crowd=c1,c1r,c1k,bay,c3,c4,c5,cpu -fish.crowd.periods=day,dusk,night -fish.crowd.seeds=48 [-fish.crowd.gate]   # Phase 6 P8 tranh cá khi đông người (docs/content/fish-ai/crowding.md); không nằm trong make test; thêm -fish.crowd=snake -data.fixture=snakehead-lake cho cá lóc; -fish.crowd.gate làm test fail khi một dòng P8 trượt mục tiêu (bảng crowdTargets, theo mục "Mục tiêu sau khi cài", assumed), không có cờ thì chỉ in; workflow measure.yml chạy c1,c1r,c4 với cờ này
SERVER_ADDR=127.0.0.1:18089 make server-short-day   # server với ngày 2 phút (fixture, ghi vào .cache/game-data/short-day), để thử ngày/đêm nhanh; client phải dùng Vite alt với UFJ_GAME_DATA_DIR=$PWD/.cache/game-data/short-day, nếu không server từ chối vì lệch hash game-data
SERVER_ADDR=127.0.0.1:18096 make server-fixture FIXTURE=snakehead-lake[,ten-minute-day]   # server với fixture ghép được (database riêng ufj_fixture; dữ liệu ở .cache/game-data/<FIXTURE>, client trỏ UFJ_GAME_DATA_DIR vào đó); cá lóc chỉ có trong hồ qua fixture cho tới sau playtest ba loài
SERVER_ADDR=127.0.0.1:18099 WS_ALLOWED_ORIGINS=http://localhost:5216,http://127.0.0.1:5216 make server-fixture FIXTURE=flat-channel   # khu vực kênh phẳng (Bước 0 sông, chỉ có ở fixture); client dùng Vite alt với UFJ_GAME_DATA_DIR=$PWD/.cache/game-data/flat-channel (đường tuyệt đối từ gốc repo) rồi mở ?zone=channel_flat_01
cd apps/web-game && node scripts/smoke.mjs <url> --zone=channel_flat_01   # smoke một khu vực khác hồ; --zone và --bottom exit 2 khi trận kéo cần kiểm không xảy ra trong 300 s
SERVER_ADDR=127.0.0.1:18096 make server-fixture FIXTURE=bait-probe,long-day-clear   # Phase 6 thăm dò mồi (K6 của playtest): thêm ngô; client là Vite alt với UFJ_GAME_DATA_DIR=$PWD/.cache/game-data/bait-probe,long-day-clear (đường tuyệt đối), bản dev chọn mồi bằng ?bait=corn (dữ liệu thật từ chối mồi khác mồi cám)
cd services/server && go test -count=1 -timeout 240m ./internal/fish -run TestBaitMeasure -v -fish.bait=tb1,tb3,tb4,tb5 -fish.bait.blocks=10   # bài đo TB1–TB5 của mồi (docs/content/equipment/species-baits.md), không nằm trong make test
cd services/server && go test -count=1 ./internal/fish -run TestMeasurements -v -data.fixture=snakehead-lake   # bài đo trên fixture (T10e dùng mục tiêu trắm của snakehead.md mục 5); flag -data.fixture chỉ có ở các gói fishing, fish, session (không dùng với ./...)
cd services/server && go test -count=1 ./internal/fish -run TestSnakeheadMeasurements -v -data.fixture=snakehead-lake   # bài đo riêng cá lóc (T10e theo buổi, T12d, nhiều mồi), ~2 phút
cd services/server && go test -count=1 ./internal/fishing -run TestFishOnWaterChannelR13b -v -fishing.r13b.full   # Phase 6 R13b: cá hiển thị luôn ở trong nước trên kênh fixture, không nhảy quá điểm thô (lưới đầy đủ, ba kiểu chơi); make test chạy lưới nhỏ
cd services/server && go test -count=1 ./internal/fishing -run TestFishOnWaterLakeFights -v -fishing.lakereport [-data.fixture=snakehead-lake]   # báo cáo hồ: tỉ lệ tick cá được đưa về nước, bước nhảy mỗi tick, đoạn cá đứng yên ở bờ khi đứng lùi 0,5–13 m
cd services/server && go test -run xxx -bench ViewFishDry ./internal/fishing   # chi phí View khi điểm thô của cá nằm trên bờ
cd services/server && go test -count=1 -timeout 90m ./internal/session -run TestJourneySnakeheadGates -v -journey.snakehead=400   # cổng trắm tức thời ≥ 0,80, J1 (~1,5 phút, không nằm trong make test)
WS_ALLOWED_ORIGINS=http://localhost:5199,http://127.0.0.1:5199 SERVER_ADDR=127.0.0.1:18089 make server-short-day   # như trên, cho client tạm ở :5199 (thiếu biến này thì đăng nhập bị 403 origin_not_allowed)
cd apps/web-game && UFJ_GAME_DATA_DIR=$PWD/../../.cache/game-data/short-day UFJ_SERVER=http://127.0.0.1:18089 UFJ_PORT=5199 npx vite --config scripts/vite-alt.config.mjs   # Vite thứ hai trỏ vào server ngày ngắn, cùng dữ liệu, cache riêng
cd apps/web-game && node scripts/smoke.mjs http://localhost:5199/ --day-cycle   # smoke chu kỳ ngày với server ngày ngắn
cd apps/web-game && node scripts/contrast-shots.mjs <thư mục> [--quality=low,high] [--objects=float,bite,dimples,bubbles,swirl,shadow,tip,tipbite,plunge,surface] [--tip-hold=0.05] [--conditions=night/clear,...] [--seed=N | --dayfracs=0.2,0.5 --weathers=clear,rain:0.4]   # Phase 6: đo độ đọc được các buổi × thời tiết; cổng là ≥ 20 pixel trong ROI có |ΔL*| ≥ 3 sau khi trừ nhiễu (phao ở cảnh chính chỉ báo cáo; tipbite ở cảnh chính và góc nhìn thứ nhất được gate, mặc định giữ ngọn cần ở cú ngậm nông nhất của species.json; bóng cá không gate khi tối: đêm hẳn hoặc nền dưới 0,016), p95 và tỉ số so với ngày/quang chỉ báo cáo; --seed sinh tập giữ lại (cần make web; Low + High 24 điều kiện mất khoảng 1,5 giờ trên SwiftShader)
DATABASE_OPTIONAL=1 make server                         # chỉ để kiểm server khởi động khi database không trả lời; từ Phase 4 không đăng nhập hay vào phòng được (auth và /ws trả 503)
cd apps/web-game && node scripts/fishing-real.mjs <thư mục ảnh> --plan=land,early [--account=real01]   # câu trọn vòng trên Chrome headless với server thật; exit 2 = có bước của plan không xảy ra (không có trận kéo, không thấy cá lao phao...), danh sách ở summary.json "unchecked"
cd apps/web-game && node scripts/fps.mjs <thư mục> [--mode=headed|headless-gpu|swiftshader] [--quality=low,high] [--seconds=20] [--size=1920x1080] [--fps-min=N]   # Phase 7: FPS bốn cảnh (bờ, chờ phao, đêm mưa, fight) trên server giả (cần make web); exit 2 = không đo được (vẽ bằng phần mềm, trang ngừng vẽ, thiếu cảnh); máy này dùng driver NVIDIA từ 2026-12-18; `--mode=headed` cần màn hình mở khóa và sáng, không thì trang ngừng vẽ
cd apps/web-game && node scripts/two-players.mjs <thư mục ảnh> [--offline-s=8] [--hidden-s=30] [--skip=offline,hidden] [--fps-min=N]   # hai người chơi cùng hồ (cần db-up, server Phase 4, web); exit 1 = có KHÔNG ĐẠT, 2 = còn CHƯA KIỂM CHỨNG
# Tài khoản thử của script tự tạo lần đầu; mật khẩu dev ở apps/web-game/scripts/lib/account.mjs. Chờ ≥ 25 s sau two-players rồi mới chạy smoke (chỗ của tài khoản cũ còn được giữ).
cd services/server && env -u DATABASE_URL go test -race -count=1 ./...   # test Go khi không có PostgreSQL (test của store sẽ bỏ qua)
PLAYTEST_RECORD_DIR=$PT/record make server   # Phase 7: server ghi số liệu playtest (đường dẫn tuyệt đối, chỉ khi cookie không Secure); người điều phối ghi dấu bằng `cd services/server && go run ./cmd/ptmark -dir=$PT/record` (p <người> <tài khoản> <phần> [cấu hình] trước khi người chơi đăng nhập, g/G <loài> [[<phần>]#<lượt>], f, o/h/n <chữ>, e); mỗi trạm một thư mục ghi
cd services/server && go run ./cmd/ptreport -dir=$PT/record -db="$DATABASE_URL" [-tables=summary,casts,guess,3s,bottom,cl,snakehead,t12d,period,crowd,bait,partc,notes,positions] [-parts=…] [-configs=…] [-crowd-gap-s=30] [-t12d-arc=200,219] [-out=report.md]   # các bảng [server] của gói playtest (mục 5) theo từng phần, từ bản ghi server và dấu; database của trạm đó, chỉ đọc, để đổi tên đăng nhập sang id; cột [client] vẫn cần bộ ghi DevTools
```

Kiến trúc hiện có: `docs/ARCHITECTURE.md`.

Vector kiểm thử dùng chung (sinh lại khi đổi luật hoặc dữ liệu, trong cùng thay đổi với code hai phía):

```bash
node packages/game-data/make-movement-vectors.mjs                                   # luật di chuyển và hình học (hồ, kênh fixture flat-channel; vector của hồ không đổi)
cd prototypes/feel && GEN_VECTORS=1 npx vitest run scripts/make-fight-vectors.test.ts   # mô hình fight và tín hiệu cắn
cd services/server && GEN_BOTTOM_VECTORS=1 go test -count=1 ./internal/fishing -run TestBottomTipVectors   # tín hiệu đầu cần câu đáy (Go sinh, bell.test.mjs đọc)
```

Golden trace câu phao (bằng chứng câu phao không đổi khi sửa code; chỉ sinh lại khi cố ý đổi cân bằng hoặc dữ liệu, và nói rõ trong thay đổi):

```bash
cd services/server && GEN_FLOAT_GOLDEN=1 go test -count=1 ./internal/fishing -run TestFloatGolden
cd services/server && GEN_FLOAT_GOLDEN=1 go test -count=1 ./internal/session -run TestFloatGoldenRoom
```

Prototype Phase −1, chạy trong `prototypes/feel/` (không thuộc workspaces):

```bash
npm install
npm run dev        # dev server Vite
npm test           # Vitest: mô hình fight, tín hiệu phao, luồng phiên chơi, báo cáo cân bằng
npm run balance    # in bảng kết quả của các kiểu người chơi giả lập
npm run build      # tsc rồi vite build
```

Kiểm tra prototype không cần thao tác tay: mở `/?bot=1&speed=3&wait=2&species=common_carp`; trạng thái đọc qua `window.__game`.

Quy trình asset, chạy từ thư mục gốc (làm trước Phase 1 theo yêu cầu của người dùng):

```bash
cd tools/assets && npm install && cd ../..
node tools/assets/cli.mjs all <id|all>      # fetch → process → check → render
node tools/assets/cli.mjs review            # dựng assets/_review/index.html
node tools/assets/cli.mjs publish --to prototypes/feel/public/assets --include-checked
```

Protocol: sửa `packages/game-protocol/proto/`, rồi `npm run generate -w @ufj/game-protocol` (sinh code Go vào `services/server/internal/protocol` và TypeScript vào `gen/ts`); `npm test -w @ufj/game-protocol` fail nếu code sinh ra lệch.

CI: `.github/workflows/ci.yml` chạy `make lint`, `make test` (với PostgreSQL 18), `make build` trên GitHub Actions. Viết 2026-12-16, **chưa chạy lần nào** (chưa push). Không gồm smoke trình duyệt và `make measure`.
