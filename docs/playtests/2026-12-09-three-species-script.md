# Kịch bản playtest – Ba loài, fight, câu đáy và Phase 6

Ngày soạn: 2026-12-09
Trạng thái: **chưa thực hiện**. Chưa có kết quả nào trong tài liệu này.
Thay cho: `docs/playtests/2026-12-03-fight-fish-ai-script.md` (bản đó viết cho bản build Phase 3; giữ lại làm lịch sử).
Đi kèm:
- Checklist dựng máy: `docs/playtests/2026-12-09-facilitator-checklist.md`.
- Bộ ghi lượt câu dán vào DevTools: `docs/playtests/2026-12-09-bite-logger.js`.
- Buổi sau (chạy SAU buổi này): `docs/playtests/2026-12-09-snakehead-script.md`.

Buổi thử trả nợ playtest của ba cổng (CLAUDE.md, mục Trạng thái):

- Phase −1: cảm giác với người thật.
- Phase 2–3: cảm giác fight và sự khác biệt ba loài.
- Phase 6: câu đáy P1–P6 (`docs/content/techniques/bottom-fishing.md` mục 8), bóng cá ban ngày âm u và mưa (`docs/design/phase-6-readability.md`), âm thanh nghe lần đầu.

Kết quả buổi này cũng là điều kiện để cá lóc vào hồ thật (PLAN.md mục 16, dòng "Cá lóc (Phase 6)", nhánh a). Buổi cá lóc dùng nó làm mốc so sánh cho P-L1.

## 0. Việc phải chốt trước buổi thử

**Đã chốt 2026-12-17** (người dùng: "làm theo đề xuất, dùng phương án 5 người"): các điểm của mục này được chốt trong `docs/playtests/2026-12-17-release-playtest-pack.md`, mục 0.

Các điểm dưới đây là đề xuất của người soạn. Người dùng chốt trước buổi, để không chỉnh theo kết quả.

1. Ngưỡng ở mục 8.
2. Bỏ phần nào nếu thiếu giờ. Thứ tự ưu tiên đề xuất:
   1. A, B (ba tiêu chí mục 3.3);
   2. C (đoán loài khi câu phao);
   3. D (P1 câu đáy);
   4. E (P2, dùng cả hai kỹ thuật);
   5. H (bóng cá);
   6. G (P5, đêm mưa);
   7. F (P6, tắt tiếng);
   8. I (thăm dò mồi, không phải cổng; bỏ đầu tiên khi thiếu giờ).
3. Người chơi có phải người ngoài đội không. Phase −1 cần người ngoài đội; Phase 2–3 nhận playtest nội bộ.
4. Các phần dùng fixture (C, D, F, G, H, I) có được tính là bằng chứng cho ba tiêu chí mục 3.3 không. Đề xuất: **không**. Ba tiêu chí chỉ lấy từ phần A và B, chạy trên dữ liệu thật.

## 1. Câu hỏi cần trả lời

### PLAN.md mục 3.3

Ba tiêu chí trải nghiệm. Chỉ tính phần A, B, chạy trên dữ liệu thật:

1. Phân biệt được ba loài qua tín hiệu phao và cảm giác kéo. Đo ở phần C, cùng buổi, nhưng trên fixture cân bằng loài.
2. Người mới câu được con cá đầu tiên trong vòng 3 phút.
3. Đa số muốn câu tiếp sau con cá đầu tiên.

### Fight (Phase 2)

- Giằng co với cá qua server có vui không?
- Người chơi có hiểu vì sao mình mất cá không (đứt dây, tuột lưỡi)?
- Có tự tìm ra cách chỉnh hãm không?

### Ba loài và Fish AI (Phase 2–3)

Câu hỏi:
- Có phân biệt được rô phi, chép, trắm cỏ qua phao, dấu hiệu mặt nước và cảm giác kéo không?
- Có nhận ra dấu hiệu mặt nước (gợn lăn tăn, bọt tăm, xoáy) và dùng chúng để chọn chỗ ném không?
- Có thấy mỗi chỗ có loài khác nhau không?

Mục tiêu tham chiếu (PLAN.md mục 2.6):
- Thời gian chờ cắn: trung vị 20–45 s; ở bến 12–20 s.
- Bài đo Go ở bến lúc ban ngày cho trung vị 15 s.

### Câu đáy (Phase 6, `bottom-fishing.md` mục 8)

Làm được trong buổi này:
- **P1:** đoán loài chỉ bằng chuông, inset tắt, ≥ 9 cú cắn mỗi người, trên fixture cân bằng loài. So sánh với đọc phao ở phần C.
- **P2:** chơi tự do có cả hai kỹ thuật; ai dùng cả hai, và vì sao.
- **P3:** ở mỗi cú giật trúng, ghi inset bật hay tắt, ngọn cần có trong khung hình không, và độ trễ từ tiếng "keng" đầu tiên tới lúc giật. Bộ ghi lượt câu ghi tự động.
- **P4:** tỉ lệ giật sớm khi trắm "cạch" giảm từ nửa đầu sang nửa sau. Chỉ ghi lại, tính từ log của phần D.
- **P5:** đêm mưa lớn so với ngày quang, inset tắt (phần G).
- **P6:** tắt tiếng; so tỉ lệ trúng của câu đáy với câu phao (phần F).

P5 và P6 làm được nhưng cỡ mẫu nhỏ (khoảng 8–10 cú mỗi người mỗi điều kiện). Kết quả chỉ là tín hiệu, không phải phép đo đủ mạnh.

### Bóng cá lúc kéo, ban ngày âm u và mưa (phần H)

- Lượt đo tương phản 2026-12-09 còn một dòng hỏng: High, buổi sáng âm u, 18 px.
- Người dùng chấp nhận dòng này và để buổi thử quyết định có cần bóng cá đậm hơn không (`phase-6-readability.md`, "Bóng cá, sửa và đo lại 2026-12-09").
- Câu hỏi: lúc kéo cá ban ngày âm u và mưa, nhất là buổi sáng, người chơi có thấy lưng cá tối dưới nước không? Có cần thấy không?

### Cá lúc kéo vào bờ (thêm 2026-12-14)

- Từ 2026-12-14 cá không còn được vẽ trên cạn. Khi người chơi đứng lùi khỏi mép nước, cuối trận cá vẽ ra đứng ở mép nước trong lúc vẫn thu dây (trung vị khoảng 0,5 s, có lúc 10–17 s), rồi mới lên tay. Mọi điểm xuất hiện của hồ cách mép nước 4–5 m, nên đa số người chơi sẽ gặp (PLAN.md mục 16.1, dòng "Cá vẽ ra đứng im ở bờ").
- Không nhắc trước. Người điều phối ghi lại nếu người chơi tự nói gì về lúc cá tới bờ ("cá kẹt", "lag", "sao không vào"), hoặc đi sát mép nước để kéo.
- Câu hỏi sau lượt 1 (mục 5, cuối câu 6): "Lúc cá tới gần bờ, có chỗ nào trông lạ không?"

### Âm thanh (nghe lần đầu)

Chưa ai từng nghe âm thanh của game. Gồm:
- tiếng hãm;
- tiếng `plip` của phao;
- tiếng dấu hiệu mặt nước;
- chuông câu đáy (tinh, keng, cạch);
- tiếng chì rơi;
- âm nền ngày và đêm, mưa;
- hạ âm nền 4 dB khi chuông kêu.

Câu hỏi: âm nào giúp ích, âm nào khó chịu, âm nào không nghe thấy. Người điều phối nghe trước một vòng một mình (checklist, bước 4) và ghi lỗi âm thanh tách khỏi dữ liệu người chơi.

### Góc nhìn thứ nhất (phím V)

- Có ai dùng không? Dùng lúc nào? Có quay lại góc nhìn thứ ba không?
- Chỉ quan sát, không có ngưỡng.

### Không kiểm trong buổi này

- Hai người cùng hồ (nợ Phase 4).
- Sổ cá với server thật (nợ Phase 5): người chơi có thể mở sổ (J) ở phần A, B; ghi lại nếu họ tự mở.
- Tiêu chí playtest ngày/đêm ở `day-night-weather.md` mục 11, như "sau 40 phút nói được chiều tối chép vào bờ". Buổi này ghim giờ, nên không đo được. Việc đó cần một buổi riêng trên đồng hồ thật.

## 2. Bản build

Chi tiết từng lệnh ở checklist. Tóm tắt:

- **Server:** chạy bằng `make server`, nhưng trỏ sang:
  - database `ufj_fixture`;
  - thư mục dữ liệu do `make-fixture.mjs` sinh ra (`GAME_DATA_DIR`), kèm `GAME_DATA_ALLOW_FIXTURE=1` vì từ 2026-12-15 server từ chối dữ liệu fixture khi thiếu cờ này;
  - cổng 18097.
  Không bao giờ chạy fixture trên database dev `ufj`.
- **Client:** Vite thứ hai `scripts/vite-alt.config.mjs` ở cổng 5215, `UFJ_GAME_DATA_DIR` trỏ vào cùng thư mục dữ liệu, để client thấy cùng dữ liệu với server. Người chơi mở `http://localhost:5215`.
- **Kiểm tra trước mỗi người:**
  - `curl -s 127.0.0.1:18097/readyz` trả `{"status":"ok","db":"ok"}`.
  - `curl -s 127.0.0.1:18097/api/v1/version` có `"phase":"6"`, `gameDataSha256` và `gameDataFixtures` (tên các fixture đang chạy, từ 2026-12-15). Xác nhận thêm bằng dòng log đầu của server, `msg="game data loaded" dir=<thư mục dữ liệu>`, và dòng `[vite-alt] game data from <thư mục>` của Vite. Hai thư mục phải trùng nhau.
- **Ghi bản build** (dán vào đầu file kết quả):
  - `git rev-parse --short HEAD` (lúc soạn: `b0a9bb9`, cây làm việc có thay đổi chưa commit);
  - `git status --short | wc -l`;
  - `sha256sum $PT/data/*.json`.
- **Cấu hình cân bằng:** mọi giá trị trong `packages/game-data/data/` và trong các fixture đều là `assumed`.
- **Máy:**
  - Chrome trên GPU thật. `chrome://gpu` phải ghi "WebGL2: Hardware accelerated". SwiftShader không dùng được cho buổi thử.
  - Toàn màn hình, có chuột.
  - Chất lượng **High** nếu máy chạy nổi (bảng Status, "Quality"). Dòng bóng cá hỏng là ở High.
  - FPS ở góc trái trên phải ổn định trên 30. Dưới 20 thì ghi lại và đổi máy, vì cảm giác fight sẽ sai.
  - Tắt các container Docker nặng của dự án khác.
- **Loa hoặc tai nghe là bắt buộc**, Sound "On", trừ phần F.

### Cấu hình server theo phần

Mỗi lần đổi cấu hình phải:
1. lưu log của người chơi;
2. dừng server và Vite;
3. sinh lại dữ liệu;
4. chạy lại cả hai;
5. người chơi bấm F5.

Mất khoảng 30 s. Tài khoản và sổ cá vẫn giữ, vì cùng database `ufj_fixture`.

| Cấu hình | Fixture (theo thứ tự) | Mốc giờ khi khởi động | Dùng cho |
|---|---|---|---|
| K1 | `long-day-clear` | 0,175 (sáng, đầu buổi ngày) | A, B, E |
| K2 | `three-species-balanced,long-day-clear` | 0,175 | C, D, F |
| K3 | `three-species-balanced,long-day-clear,weather-overcast` | 0,16 (sáng sớm, mặt trời thấp) | H1 |
| K4 | `three-species-balanced,long-day-clear,weather-heavy-rain` | 0,175 | H2 |
| K5 | `three-species-balanced,long-day-clear,weather-heavy-rain` | 0,74 (đêm hẳn) | G |
| K6 | `bait-probe,long-day-clear` | 0,175 | I (thêm 2026-12-12) |

K6 không ghép `three-species-balanced`, vì các số đo của phần I lấy trên dữ liệu thật. Ở K6 server ghi `bait_id` vào log khi nhận lượt ném; sau mỗi lượt của phần I, đối chiếu `catch_records.bait_id` trong `ufj_fixture` để chắc ngô đang có hiệu lực.

### Kiểm soát giờ trong ngày và thời tiết

Vấn đề:
- Đồng hồ thế giới dùng chung, một ngày 40 phút theo giờ thật. Ban ngày chỉ chiếm 16 phút.
- Thời tiết theo xích Markov.
- Một người chơi 40 phút sẽ đi qua mọi buổi. Ở bến, ban đêm tỉ lệ chép gấp đôi (bài đo Go: 22 % so với 12 %), và trời tối khó đọc hơn.
- Vì vậy "cá đầu tiên trong 3 phút" và phần so sánh giữa các người sẽ lệch theo giờ họ chơi.

Cách ghim:
- **Fixture `long-day-clear`:**
  - ngày dài 7 200 s, mức tối đa validation cho phép;
  - tỉ lệ các buổi giữ nguyên, nên buổi ngày kéo dài 48 phút, với đúng mật độ cá `base` của dữ liệu thật;
  - thời tiết là xích một trạng thái "trời quang".
  - Nó không đổi con số nào của cá.
- **Mốc giờ:** đồng hồ chạy theo giờ thật, nên fixture tĩnh không ghim được giờ. Trước khi khởi động server, người điều phối ghi `originUnixS` vào `fishing.json` vừa sinh, bằng lệnh `pt_data` ở checklist, sao cho lúc đó là 0,175 của ngày. Từ đó còn khoảng 45 phút cá ban ngày, và mặt trời còn khoảng 53 phút. Mỗi người khởi động lại ở K1 thì có đủ giờ cho A, B, E.
- **Fixture `weather-overcast`, `weather-heavy-rain`:** ghim thời tiết khác, ghép sau `long-day-clear`. Thời tiết không tác động lên cá.
- **Phần C, D, F, G, H dùng `three-species-balanced`:** mật độ ở bến bỏ `densityAt`, nên không đổi theo giờ. Bài đo Go xác nhận tỉ lệ loài như nhau ở ngày, chạng vạng và đêm (mục 2.1).
- **Nếu không ghim được:** ví dụ người dùng không duyệt fixture, hay server phải chạy đồng hồ thật. Khi đó ghi buổi và thời tiết ở mỗi lượt (bộ ghi lượt câu ghi `period`, `dayFrac`, `weather` cho từng lượt). Khi phân tích, tách theo buổi.

### 2.1. Số đo của fixture (Go, 2026-12-09, mọi số `assumed`)

Cách đo:
- Bài đo `TestPlaytestMix` (`services/server/internal/fish/playtest_mix_test.go`), chỉ chạy khi có flag `-fish.playtest`.
- Người chơi mô hình:
  - giật ngay mọi cú cắn;
  - 25 s sau mới có phao mới trên nước (kéo cá, mồi lại, ném);
  - ném vào điểm ngẫu nhiên của chỗ câu.
- 2 000 phiên 12 phút mỗi buổi, seed 20261209.
- Câu phao và câu đáy dùng chung Fish AI (C′), nên tỉ lệ đúng cho cả hai.

| Chỗ, dữ liệu | Rô phi | Chép | Trắm | Chờ (trung vị, p90) | Cú cắn / 12 phút (p10 / trung vị / p90) |
|---|---|---|---|---|---|
| Bến, dữ liệu thật, ngày | 88,1 % | 11,7 % | 0,2 % | 15,0 s; 31,5 s | 15 / 17 / 18 |
| Bến, dữ liệu thật, đêm | 77,4 % | 22,4 % | 0,3 % | 18,0 s; 35,5 s | 14 / 16 / 17 |
| Bến, `three-species-balanced`, ngày / chạng vạng / đêm | 33,3–33,7 % | 32,7–32,8 % | 33,5–34,0 % | 30,0–30,5 s; 43 s | 12 / 13 / 14 |
| Như trên, có thêm `long-day-clear`, ngày (500 phiên) | 33,8 % | 32,3 % | 33,9 % | 30,0 s; 43 s | 12 / 13 / 14 |

Với 12 s giữa hai cú cắn (giật trượt nhanh, không fight), fixture cân bằng cho 16 / 17 / 18 cú mỗi 12 phút.

Lệnh tái lập:

```bash
cd services/server && go test -count=1 ./internal/fish -run TestPlaytestMix -v \
  -data.fixture=three-species-balanced -fish.playtest=bay -fish.playtest.minutes=12
```

### Những điều người điều phối cần biết (không nói cho người chơi)

**Điều khiển:**

| Việc | Phím |
|---|---|
| Đi bộ | W A S D hoặc phím mũi tên; Shift để chạy |
| Quay camera | Kéo chuột |
| Ném | Giữ chuột trái hoặc Space lấy lực, thả để ném |
| Giật | Bấm chuột trái hoặc Space |
| Fight | Giữ để thu dây; lăn chuột hoặc Q / E chỉnh hãm |
| Thu cần | R |
| Bật/tắt inset (phao hoặc ngọn cần) | Z |
| Đổi câu phao / câu đáy (khi chưa ném) | B |
| Góc nhìn thứ nhất / thứ ba | V |
| Sổ cá | J |

**Cách game báo loài:**
- Tên loài chỉ hiện ở dòng kết quả giữa phía dưới màn hình, khi bắt được, đứt dây, sổng, và trong ghi chú giật trượt.
- Sổ cá (J) cũng lộ loài vừa bắt. Ở phần C, D, nhắc người chơi không mở J.

**Dấu hiệu mặt nước (đáp án):**
- rô phi: gợn lăn tăn;
- chép: vệt bọt tăm tiến về phao;
- trắm: vòng xoáy gần phao.
- Người câu đáy không nhận dấu hiệu "quanh phao của mình"; vẫn nhận dấu hiệu trong vòng 20 m.

**Chuông câu đáy (đáp án, `bottom-fishing.md` mục 2):**
- Rô phi: chuỗi "tinh" ngắn, một "keng", rồi im.
- Chép: vài tiếng lẻ, "tinh" dồn thành "keng".
- Trắm: một "tinh", im, "cạch", im, rồi "tinh" dồn thành "keng". Giật lúc "cạch" là giật sớm.

**Chỗ câu ở phần B, theo dữ liệu thật:**
- bến: rô phi khoảng 88 %;
- trước bãi sậy: trắm khoảng 60 %;
- thềm dốc: chép khoảng 65–75 %.

## 3. Người chơi

- **Tối thiểu 5 người.** P1–P6 cần ≥ 5 người (`bottom-fishing.md` mục 8). Nên dùng chính những người này cho buổi cá lóc, vì P-L1 so với độ chính xác của từng người ở buổi này.
- Ghi mỗi người bằng mã N1…N5. Tên thật không ghi vào repo. Với mỗi người:
  - đã đi câu thật chưa;
  - đã chơi game câu cá chưa;
  - có hay chơi game bằng chuột và bàn phím không;
  - đã chơi prototype Phase −1 chưa;
  - đã đọc thiết kế chưa (người trong đội);
  - nghe rõ không (âm thanh là kênh chính của câu đáy).
- Mỗi người một tài khoản mới tạo ngay trên màn hình đăng nhập của cổng 5215 (database `ufj_fixture`), tên `n1`…`n5`. Sổ cá trống, nên họ là "người mới".
- Mỗi lần chỉ một người chơi.

## 4. Kịch bản

Thời lượng thực tế mỗi người khoảng 100 phút, tính cả đổi cấu hình và câu hỏi. Nên chia hai lượt:

- **Lượt 1** (khoảng 50 phút): K1 với A, B, E, rồi câu hỏi sau lượt 1.
- **Nghỉ** ít nhất 10 phút.
- **Lượt 2** (khoảng 50 phút): K2 với C, D, F; rồi K3, K4 với H; K5 với G; rồi câu hỏi cuối.
- **Phần I** (khoảng 20 phút, tùy chọn): K6, sau câu hỏi cuối của lượt 2 hoặc thành lượt 3 riêng. Bỏ đầu tiên khi thiếu giờ.

Thiếu giờ thì bỏ theo thứ tự ưu tiên ở mục 0.

Quy tắc chung:
- Người điều phối ngồi cạnh, bấm giờ, quan sát, không giải thích.
- Kẹt quá 2 phút ở cùng một việc thì được gợi ý đúng một câu, và ghi lại câu đó.
- Sau mỗi lần trang tải lại, dán lại bộ ghi lượt câu (checklist, bước 5). Trước mỗi lần đổi cấu hình, lưu log.

### Phần A – Chơi tự do, không hướng dẫn (K1, 10 phút)

1. Mở game ở điểm xuất phát. Không nói gì thêm.
2. Bấm hai mốc giờ:
   - từ lúc thấy nhân vật trên hồ tới khi con cá đầu tiên lên bờ;
   - từ lần ném đầu tiên tới khi con cá đầu tiên lên bờ. Bộ ghi lượt câu cũng ghi lúc ném.
3. Quan sát và ghi:
   - tự hiểu cách ném chưa; lần ném đầu rơi xuống nước hay lên bờ;
   - nhìn inset (góc phải trên) hay nhìn phao trong cảnh chính;
   - có nhìn, chỉ tay hay nói về dấu hiệu mặt nước không; có nghe tiếng của chúng không;
   - lần cắn đầu tiên: giật sớm, muộn hay đúng lúc;
   - lần fight đầu tiên:
     - có giữ thu dây suốt không;
     - bao lâu mới hiểu phải ngừng khi cá kéo;
     - có tự tìm ra việc chỉnh hãm không;
   - có tự đi sang chỗ khác không, vì sao;
   - có tự bấm B (câu đáy), V (góc nhìn thứ nhất), J (sổ cá) không. Ghi lúc nào;
   - lúc nào nói thành tiếng, cười, kêu lên, hoặc ngả người ra sau vì chán.
4. Sau con cá đầu tiên, hỏi ngay: "Bạn có muốn câu tiếp không?" Ghi câu trả lời và thái độ.

### Phần B – Ba chỗ câu (K1, 12 phút)

Chỉ chỗ đứng, không nói ở đó có loài gì. Mỗi chỗ khoảng 4 phút, ít nhất hai lượt. Người chơi được đọc dòng kết quả.

1. **Bến câu:** ngay điểm xuất phát, ném vừa phải.
2. **Trước bãi sậy:** đứng cạnh một đám sậy trên bờ, ném gần, dưới 14 m tính từ mép nước. Đám sậy tây nam ở bên trái điểm xuất phát; script kiểm thử đứng ở (x −57, z 27) và ném vào giữa hồ.
3. **Thềm dốc:** bờ trống không có sậy, ném xa vừa, khoảng 8–22 m từ mép nước.

Ghi mỗi lượt: chỗ, thời gian chờ, dấu hiệu thấy trước khi cắn, kết quả, loài, thời gian fight. Bộ ghi lượt câu ghi chờ, kết quả và loài; người điều phối ghi dấu hiệu.

Cuối phần, hỏi: "Ba chỗ vừa rồi khác nhau thế nào?"

### Phần E – Hai kỹ thuật, chơi tự do (P2; K1, 15 phút)

Làm ngay sau B, vẫn ở K1 (dữ liệu thật).

1. Nếu người chơi chưa tự tìm ra, nói đúng một câu: "Phím B đổi giữa câu phao và câu đáy; phím V đổi góc nhìn." Ghi lại là đã gợi ý.
2. Người chơi tự chọn chỗ và kỹ thuật.
3. Ghi:
   - số lần ném theo kỹ thuật (bộ ghi lượt câu có cột `method`);
   - lúc nào đổi kỹ thuật, và đổi ở chỗ nào;
   - có dùng góc nhìn thứ nhất không, lúc nào.
4. Cuối phần, hỏi:
   - "Bạn chọn câu phao hay câu đáy lúc nào, vì sao?"
   - "Góc nhìn nào bạn thích hơn khi chờ cá? Khi kéo cá?"

Đây là lần đầu người chơi gặp câu đáy. Phần D cho học chuông trước khi đoán, nên E không đo độ chính xác.

### Câu hỏi sau lượt 1

Mục 5, câu 1–7. Hỏi ngay khi người chơi còn nhớ.

### Phần C – Đoán loài khi câu phao (K2, 8 phút)

Fixture cân bằng: ở bến, mỗi loài khoảng 1/3 số cú cắn.

1. Che dòng kết quả, xem mục 7. Nhắc: không mở sổ cá (J).
2. Người chơi câu phao ở bến, ngay điểm xuất phát, ném thẳng ra. Inset bật hay tắt tùy ý.
3. Mỗi khi có cá cắn, kể cả khi giật hụt, hỏi hai lần:
   - **Ngay sau tín hiệu phao:** "Bạn đoán là loài nào? Vì sao?"
   - **Sau khi fight xong:** hỏi lại, rồi mới mở giấy xem đáp án.
4. Làm ít nhất 6 lượt. Bài đo cho khoảng 8–9 cú trong 8 phút; người chậm thì kéo dài tới 10 phút.

### Phần D – Đoán loài bằng chuông (P1, P3, P4; K2, 12 phút)

1. Vẫn che dòng kết quả.
2. Nói: "Lần này câu đáy, phím B. Tắt khung nhỏ góc phải bằng phím Z." Ghi lại là đã nói.
3. 3 phút đầu là để học: người chơi được đọc dòng kết quả. Người điều phối mở giấy che sau mỗi lượt. Không tính vào P1.
4. Từ phút thứ 3: che lại. Mỗi cú cắn hỏi một lần, **ngay khi chuông vừa dứt hoặc ngay sau khi giật**: "Loài nào? Vì sao?"
   - Ghi câu trả lời trước khi fight bắt đầu có cảm giác kéo, vì P1 đo đọc chuông, không đo cảm giác kéo.
   - Nếu người chơi chỉ đoán được sau fight, ghi riêng ở cột "sau fight".
5. Cần ≥ 9 cú cắn tính vào P1. Bài đo cho khoảng 9–10 cú trong 9 phút; chưa đủ thì kéo dài tới 15 phút. Vẫn chưa đủ thì ghi số thật, không tính người đó vào trung vị P1.
6. Không nói gì nếu người chơi bật lại inset; bộ ghi lượt câu ghi `inset` ở mỗi cú giật.
7. P3 và P4 lấy từ log:
   - P3: cú trúng nào có `insetAtStrike: false` và `tipInViewAtStrike: false`, cùng `heavyToStrikeMs`.
   - P4: các cú `MISS_EARLY` có `missedSpeciesId: grass_carp`, ở nửa đầu so với nửa sau.

### Phần F – Tắt tiếng (P6; K2, 8 phút)

1. Sound "Off" (bảng Status). Che dòng kết quả không cần thiết ở phần này.
2. 4 phút câu đáy, inset bật tùy ý; rồi 4 phút câu phao.
3. Đo từ log: tỉ lệ giật trúng (kết quả không phải `MISS_EARLY`, `MISS_LATE`, `BAIT_STOLEN`) theo kỹ thuật.
4. Bật lại Sound "On" khi xong.

Cỡ mẫu chỉ khoảng 5–8 cú mỗi kỹ thuật mỗi người. Gộp cả nhóm mới đọc được.

### Phần H – Bóng cá ban ngày âm u và mưa (K3 rồi K4, khoảng 5 phút mỗi cấu hình)

1. Chất lượng **High**.
2. Người chơi câu phao ở bến và kéo lên ít nhất 2 con mỗi cấu hình:
   - K3: âm u, sáng sớm;
   - K4: mưa lớn, ban ngày.
3. Không hỏi trước về bóng cá. Quan sát:
   - người chơi có nhìn vào chỗ cá dưới nước lúc kéo không;
   - có nói "thấy cá" không.
4. Sau mỗi cấu hình, hỏi:
   - "Lúc kéo, bạn có thấy con cá ở đâu không? Nhờ cái gì?"
   - Rồi chỉ vào màn hình ở con kế tiếp: "Bạn có thấy mảng tối dưới nước không?"
5. Ghi FPS. Nếu High dưới 30 FPS, ghi lại; vẫn làm, vì dòng hỏng là ở High.

### Phần G – Đêm mưa lớn, câu đáy (P5; K5, 10 phút)

1. Che dòng kết quả, inset tắt, câu đáy ở bến, Sound "On".
2. Hỏi đoán loài như phần D. Tính tỉ lệ giật trúng và độ chính xác, so với phần D (ngày quang, cùng fixture, cùng chỗ).
3. Đếm số lần giật mà không có cá cắn. Ước lượng: lượt `WAITING` mà `strikes` tăng. Bộ ghi lượt câu ghi `tStrike` ngay cả khi chưa có `tBite`. Ghi tay khi người chơi giật vì tưởng nghe chuông (tiếng tích của âm nền, mưa).
4. Hỏi:
   - "Trời tối và mưa có làm bạn khó câu hơn không? Khó ở chỗ nào?"
   - "Có lúc nào bạn tưởng chuông kêu mà không phải không?"

### Câu hỏi cuối

Mục 5, câu 8–14.

### Phần I – Thăm dò mồi ngô (K6, 8 + 8 phút, thêm 2026-12-12)

Câu hỏi: người chơi có nhận ra một mồi làm ít rô phi và nhiều chép hơn không, mà không được báo trước. Đề xuất: `docs/content/equipment/species-baits.md` mục 10 và 12. Không phải cổng.

1. Trình duyệt toàn màn hình (ẩn thanh địa chỉ). Không che dòng kết quả.
2. Câu phao ở bến, 8 phút mỗi lượt. Người lẻ (N1, N3, N5): mồi cám trước; người chẵn: ngô trước. Không nói đổi gì.
3. Giữa hai lượt: người chơi thu cần; người điều phối tải lại trang với hoặc không có `?bait=corn`; người chơi ném mới.
4. Sau lượt hai, hỏi mở trước: "Hai lượt vừa rồi có khác nhau không? Khác thế nào?" Ghi nguyên văn.
5. Rồi hỏi ép chọn, được trả lời "không biết":
   - "Lượt nào ít rô phi hơn?"
   - "Lượt nào nhiều chép hơn?"
6. Cuối cùng: "Nếu được tự chọn mồi, bạn có muốn không? Để làm gì?" (P-B3).

Chấm (một người không biết thứ tự chấm theo các ý trên, viết sẵn trước buổi):
- "Đúng" là khớp với log của chính người đó (số rô phi, số chép của hai lượt), không phải khớp với loại mồi.
- **P-B1 đạt:** trong số người có log chênh lệch thật ở cả hai chiều, ít nhất 4/5 (hoặc toàn bộ nếu ít hơn 5) trả lời đúng cả hai câu ép chọn.
- Ghi riêng người chỉ nói "phao im hơn, thưa hơn" (nhận ra nhịp, không nhận ra chọn loài), và người tự nhắc tới loài ở câu hỏi mở.

## 5. Câu hỏi sau khi chơi

Sau lượt 1:

1. Bạn có muốn chơi tiếp không? Vì sao?
2. Lúc nào hồi hộp nhất? Lúc nào chán nhất?
3. Thời gian chờ cá cắn: quá lâu, vừa, hay quá nhanh?
4. Bạn có thấy gì trên mặt nước ngoài phao không? Những thứ đó cho bạn biết điều gì? Mặt nước có quá nhiều chuyển động, hay quá ít?
5. Bạn chọn chỗ ném dựa vào đâu?
6. Bạn biết cá sắp đứt dây nhờ đâu? Biết cá đang kéo dây ra nhờ đâu? Có lần nào mất cá mà không hiểu vì sao không? Lúc cá tới gần bờ, có chỗ nào trông lạ không?
7. Câu phao và câu đáy: bạn thích cái nào hơn, lúc nào dùng cái nào, vì sao? Có dùng góc nhìn thứ nhất không, vì sao?

Cuối buổi:

8. Ba loài cá khác nhau ở điểm nào: khi câu phao, khi câu đáy, khi kéo?
9. Chuông câu đáy: tiếng nào nghĩa là gì với bạn? Có lần nào giật vì một tiếng rồi mới biết là sai không?
10. Âm thanh nào giúp ích? Âm thanh nào khó chịu? Có âm thanh nào bạn không nghe thấy hay không hiểu không?
11. Khi tắt tiếng, bạn dựa vào gì?
12. Ban đêm và khi mưa có khó hơn ban ngày không? Có lúc nào "tối quá" hay "mưa không thấy gì" không?
13. Lúc kéo cá, bạn có cần thấy con cá dưới nước không?
14. Điều gì khó hiểu nhất? Nếu được đổi một thứ, bạn đổi gì?

## 6. Bảng ghi số liệu

Một bảng cho mỗi người. File log của bộ ghi lượt câu lưu riêng (checklist, bước 7). Các cột "từ log" điền khi phân tích, không điền tay lúc chơi.

### Tổng hợp theo người

| Người | Đi câu thật | Chơi game câu cá | Từng chơi prototype | Đọc thiết kế | FPS (Low / High) | Vào hồ → cá đầu tiên | Ném đầu → cá đầu tiên | Muốn chơi tiếp (sau cá đầu) | Đứt dây | Sổng | Giật sớm | Giật muộn | Mất mồi |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| N1 | | | | | | | | | | | | | |
| N2 | | | | | | | | | | | | | |
| N3 | | | | | | | | | | | | | |
| N4 | | | | | | | | | | | | | |
| N5 | | | | | | | | | | | | | |

### Từng lượt (một dòng mỗi lần ném; phần A, B, C, D, F, G, H)

Bộ ghi lượt câu điền sẵn phần lớn các cột: `method`, `period`, `weather`, `waitS`, `outcome`, loài, `insetAtStrike`, `tipInViewAtStrike`, `heavyToStrikeMs`. Người điều phối thêm các cột tay.

| Người | Phần | Cấu hình | Chỗ | Kỹ thuật | Buổi / thời tiết | Chờ (s) | Dấu hiệu thấy trước khi cắn | Kết quả | Loài | Fight (s) | Đoán ngay sau tín hiệu | Đoán sau fight | Inset lúc giật | Ngọn cần trong khung | Keng → giật (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| | | | | | | | | | | | | | | | |

### Đoán loài

| Người | Câu phao (C), sau tín hiệu: đúng / tổng | Câu phao (C), sau fight | Câu đáy (D), chỉ chuông: rô phi | chép | trắm | Tổng D | Dấu hiệu họ dựa vào |
|---|---|---|---|---|---|---|---|
| N1 | | | | | | | |
| N2 | | | | | | | |
| N3 | | | | | | | |
| N4 | | | | | | | |
| N5 | | | | | | | |

### Câu đáy

| Người | P2: số lần ném phao / đáy (E) | P2: lý do nêu được | P3: có cú trúng với inset tắt và ngọn ngoài khung | P4: giật sớm khi trắm "cạch", nửa đầu / nửa sau D | P5: trúng ngày quang (D) / đêm mưa (G) | P5: giật nhầm do âm nền (lần / 10 phút) | P6: trúng khi tắt tiếng, đáy / phao |
|---|---|---|---|---|---|---|---|
| N1 | | | | | | | |
| N2 | | | | | | | |
| N3 | | | | | | | |
| N4 | | | | | | | |
| N5 | | | | | | | |

### Bóng cá, âm thanh, góc nhìn

| Người | H1 âm u sáng sớm: tự nhắc tới cá dưới nước? | H1: thấy mảng tối khi được chỉ? | H2 mưa: tự nhắc? | H2: thấy khi được chỉ? | Chất lượng, FPS lúc H | Âm thanh giúp ích | Âm thanh khó chịu / không nghe thấy | Dùng góc nhìn thứ nhất (lúc nào) |
|---|---|---|---|---|---|---|---|---|
| N1 | | | | | | | | |
| N2 | | | | | | | | |
| N3 | | | | | | | | |
| N4 | | | | | | | | |
| N5 | | | | | | | | |

### Thăm dò mồi (phần I)

| Người | Lượt đầu (cám / ngô) | Rô phi, chép lượt cám | Rô phi, chép lượt ngô | `bait_id` trong `catch_records` khớp | Câu trả lời mở (nguyên văn) | Ít rô phi hơn: chọn / đúng | Nhiều chép hơn: chọn / đúng | Muốn tự chọn mồi? Để làm gì |
|---|---|---|---|---|---|---|---|---|
| N1 | cám | | | | | | | |
| N2 | ngô | | | | | | | |
| N3 | cám | | | | | | | |
| N4 | ngô | | | | | | | |
| N5 | cám | | | | | | | |

## 7. Che dòng kết quả

- Dòng kết quả (`fishing-result`) nằm giữa phía dưới màn hình. Nó hiện tên loài khi bắt được, đứt dây, sổng, và ghi chú giật trượt có tên loài.
- **Làm trước buổi:**
  - cắt một dải giấy bìa tối màu, dán bằng băng dính giấy lên viền màn hình;
  - lật lên được để xem đáp án;
  - chụp một tấm ở chế độ chơi thử để chắc giấy che hết dòng kết quả và **không** che thanh lực căng, cũng không che phần nước giữa màn hình.
- Inset ở góc phải trên không được che.
- Che ở phần C, D, G. Không che ở A, B, E, F, H.
- Sổ cá (J) cũng lộ loài: nhắc không mở ở C, D, G. Nếu người chơi lỡ mở, ghi lại và bỏ lượt đó khỏi phần đoán loài.
- Không có chế độ thử mù trong game. Không thêm chế độ này cho buổi thử; dùng giấy.

## 8. Ngưỡng đánh giá đề xuất

Chốt trước buổi (mục 0).

| Tiêu chí | Đạt khi |
|---|---|
| Phân biệt ba loài, câu phao (C) | Ít nhất 2/3 số lượt đoán sau fight đúng, và không loài nào dưới một nửa |
| Con cá đầu tiên (A) | Ít nhất 4/5 người câu được trong 3 phút tính từ lần ném đầu |
| Muốn câu tiếp (A) | Hơn một nửa trả lời có mà không cần gợi ý |
| Thời gian chờ (A, B) | Trung vị mọi lượt trong 20–45 s, và không quá một người nói "quá lâu" |
| Dấu hiệu mặt nước | Ít nhất một nửa số người tự nhắc tới dấu hiệu mà không được hỏi, và không quá một người nói rối mắt |
| Mất cá có lý do | Ở mọi lần đứt dây hay sổng cá, người chơi giải thích được lý do sau khi đọc dòng kết quả |
| P1 (D) | Trung vị độ chính xác ≥ 70 % (ngẫu nhiên là 33 %), trên những người có ≥ 9 cú |
| P2 (E) | Làm C+ nếu dưới 40 % người chơi dùng cả hai kỹ thuật, hoặc không ai nêu được lý do |
| P3 (D) | ≥ 50 % người chơi có ít nhất một cú trúng khi inset tắt và ngọn cần ngoài khung |
| P4 (D) | Chỉ ghi lại |
| P5 (D so với G) | Tỉ lệ trúng ở đêm mưa không thấp hơn ngày quang quá 15 điểm; giật nhầm do âm nền ≤ 1 lần mỗi người mỗi 10 phút |
| P6 (F) | Tỉ lệ trúng khi câu đáy không thấp hơn câu phao quá 10 điểm |
| Bóng cá (H) | Đề xuất: cần làm bóng đậm hơn nếu ≥ 2 người không thấy mảng tối ngay cả khi được chỉ, hoặc ≥ 2 người nói cần thấy cá mà không thấy |
| Âm thanh | Đề xuất: âm nào bị ≥ 2 người gọi là khó chịu, hoặc không ai nghe thấy, thì đưa vào danh sách sửa |
| Góc nhìn thứ nhất | Chỉ quan sát |
| Ném lại khi chưa có cá cắn (dữ liệu cho P8, thêm 2026-12-14) | Chỉ ghi lại: phân bố thời gian từ lúc ném tới lúc thu phao về mà chưa có cắn (lượt có `outcome` là `RETRIEVED` trong bộ ghi lượt câu, tính `tResult − tCast`; bộ ghi không điền `waitS` cho lượt không có cắn), theo người và theo phần; số lượt chờ quá 180 s và người chơi đó có nói "hết cá", "hỏng" hay bỏ chỗ không. Dùng để đặt mục tiêu đuôi chờ khi đông (`docs/content/fish-ai/crowding.md`, mục cuối) |

## 9. Sau buổi thử

1. Lưu theo checklist bước 7, rồi chạy `/playtest phân tích docs/playtests/2026-12-09-results/three-species/`. Báo cáo lưu ở `docs/playtests/2026-12-09-three-species-report.md`.
2. Kết quả quyết định:
   - cá lóc có vào `zones.json` thật không (nhánh a);
   - có làm C+ không (P2);
   - bóng cá có cần đậm hơn không;
   - có sửa lúc cá đứng ở mép nước không, và theo hướng nào (PLAN.md mục 16.1);
   - mục tiêu đuôi chờ khi đông của P8: người chơi thật ném lại sau bao lâu và chịu chờ tới đâu (backlog "Fish AI P8: đuôi chờ ở hàng 24 người");
   - các cổng Phase 2–3 và Phase 6.
3. Sau đó mới chạy buổi cá lóc.
