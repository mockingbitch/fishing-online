# Kịch bản playtest ngày/đêm với đồng hồ thật (2026-12-16)

Trạng thái: **đã soạn, chưa chạy.** File này không chứa kết quả. Kết quả ghi vào `docs/playtests/2026-12-16-day-night-results/` và báo cáo `2026-12-16-day-night-report.md`, chỉ sau khi có người chơi thật.

**Đã chốt 2026-12-17** (người dùng: "làm theo đề xuất, dùng phương án 5 người"): người chơi, cách đọc Q5 và Q4 còn nợ được chốt ở `docs/playtests/2026-12-17-release-playtest-pack.md`, mục 0. File này không có mục 0, nên dòng này đặt ở đầu.

Vì sao cần buổi riêng:
- Kịch bản ba loài (`2026-12-09-three-species-script.md`) ghim giờ bằng fixture `long-day-clear`, nên không kiểm tiêu chí ngày/đêm.
- `docs/content/world/day-night-weather.md` mục 11 có năm tiêu chí chưa ai kiểm.

Buổi này dùng ngày 40 phút của dữ liệu thật: mật độ cá theo buổi đúng như người chơi sẽ gặp khi phát hành.

## 1. Câu hỏi cần trả lời

Lấy từ `day-night-weather.md` mục 11. Mọi con số là `assumed`.

| # | Câu hỏi | Ngưỡng | Đo bằng |
|---|---|---|---|
| Q1 | Người chơi tự nhận ra cá đổi theo buổi không? | Không được dặn trước, sau 40 phút **≥ 50 %** người chơi tự nói được "chiều tối chép vào bờ" hoặc "đêm rô phi im" (hoặc ý tương đương) | Câu hỏi S2 sau phần A, ghi nguyên văn |
| Q2 | Đêm và mưa có làm giật trúng khó hơn hẳn không? | Tỉ lệ giật trúng ban đêm và khi mưa chênh **≤ 10 điểm** so với ban ngày quang | Bộ ghi lượt câu, tách theo `period` và `weather` (mục 6.2) |
| Q3 | Có ai thấy không đọc được không? | **Không ai** nói "tối quá" hay "mưa không thấy gì" (hoặc ý tương đương), cả lúc chơi lẫn lúc hỏi | Ghi chú quan sát (mục 6.3), câu S4 |
| Q4 | Người mới vào lúc ban đêm có cá sớm không? | Con cá đầu tiên trong **3 phút** | Bấm giờ ở đầu phần A |
| Q5 | Phân biệt được gợn mưa với lăn tăn của rô phi không? | Chưa có ngưỡng số trong thiết kế. Đề xuất đọc: đa số lần người chơi nói "cá" là lúc thật sự có dấu hiệu trên nước | Phần C (mục 4.3) |

Q4 có số mô phỏng làm đối chiếu (bot giật hoàn hảo, là cận dưới): ở bến, 99,7–99,9 % lượt có cá trong 3 phút, median 0,6 phút, p90 1,8 phút. Số mô phỏng không thay cho người thật.

Ngoài phạm vi buổi này:
- cảm giác fight;
- phân biệt ba loài (buổi ba loài);
- câu đáy;
- góc nhìn thứ nhất;
- cá lóc.

Người chơi dùng được mọi thứ có trong game. Thấy gì liên quan thì ghi chú, nhưng không hỏi riêng.

## 2. Bản build

Dùng hạ tầng của buổi ba loài. Các lệnh `pt_data`, biến `$PT` và `$PT_DB` nằm ở `docs/playtests/2026-12-09-facilitator-checklist.md`, mục 1–3.

- **Server:**
  - như checklist mục 3 bước 4: database `ufj_fixture`, `GAME_DATA_ALLOW_FIXTURE=1`, cổng 18097;
  - log `tee` vào `$PT/logs/`.
- **Client:** Vite alt ở cổng 5215, `UFJ_GAME_DATA_DIR="$PT/data"` (checklist mục 3 bước 5).
  - Bản dev là bắt buộc, vì bộ ghi lượt câu đọc `window.__ufjDebug`.
- **Dữ liệu:** dữ liệu thật, chỉ ghim thời tiết. Đồng hồ giữ ngày 2 400 s của dữ liệu thật, **không** dùng `long-day-clear`.

| Cấu hình | Fixture | Mốc giờ khi khởi động | Dùng cho |
|---|---|---|---|
| N1 | `weather-clear` | 0,80 (đêm, giữa phần đã ổn định) | A |
| N2 | `weather-heavy-rain` | 0,25 (ngày) | C, rồi B |
| N3 (tuỳ chọn) | `weather-heavy-rain` | 0,80 (đêm) | D |

- `weather-clear` và `weather-heavy-rain` chỉ đổi xích thời tiết. Thời tiết không tác động lên cá (`day-night-weather.md` mục 3.3).
- Trong N1, mọi khác biệt về cá giữa các buổi là của dữ liệu thật.

Lệnh, ví dụ N1:

```bash
pt_data weather-clear 0.80
# rồi chạy server và Vite như checklist mục 3, bước 4–6
```

`pt_data` in `originUnixS=…: now at 0.8 of a 2400 s day (period night)`. Dòng này phải ghi `2400 s` và `night`.

Ở ngày 2 400 s, từ mốc 0,80 phần A đi qua các buổi sau (`fishing.json`, `worldClock.periods`):

| Phút của phần A | Buổi | `dayFrac` |
|---|---|---|
| 0–8 | đêm | 0,80–1,00 |
| 8–14 | bình minh | 0,00–0,15 |
| 14–30 | ngày | 0,15–0,55 |
| 30–36 | chạng vạng | 0,55–0,70 |
| 36–40 | đêm | 0,70–0,80 |

Mỗi lần chuyển buổi có `blendS` 120 s.

Phần A **phải** khởi động lại server đúng lúc người chơi bắt đầu: chậm 2 phút là mất 2 phút đêm đầu.

**Kiểm tra trước mỗi người** (checklist mục 3 bước 6):
- `/readyz` trả `{"status":"ok","db":"ok"}`;
- `/api/v1/version` có `gameDataFixtures` đúng tên fixture của cấu hình;
- dòng `[vite-alt] game data from …` của Vite trùng thư mục với dòng `game data loaded` của server.

Thêm một kiểm tra cho buổi này, gõ ở Console sau khi vào hồ:

```js
__ufjDebug.sky()   // period, dayFrac, serverWeather phải khớp cấu hình
```

**Ghi bản build** vào đầu file kết quả:
- `git rev-parse --short HEAD`;
- `git status --short | wc -l`;
- `sha256sum $PT/data/*.json`.

**Máy:**
- Chrome trên GPU thật: `chrome://gpu` ghi "WebGL2: Hardware accelerated". SwiftShader không dùng được.
- Toàn màn hình, có chuột.
- Chất lượng High nếu máy chạy nổi. Ghi lại chất lượng đã dùng.
- FPS ở góc trái trên ổn định trên 30. Dưới 20 thì ghi lại và đổi máy.
- Độ sáng màn hình để mặc định. Ghi lại loại màn hình và phòng sáng hay tối, vì Q3 phụ thuộc vào đó.
- Loa hoặc tai nghe, Sound "On": ban đêm người chơi dựa thêm vào âm thanh (`day-night-weather.md` mục 7).

**Mỗi người một mình trong hồ.** Hai người cùng lúc thì chung đồng hồ, nhưng tranh cá (P8) làm lệch tỉ lệ cắn. Nếu buộc phải chạy song song, ghi rõ ai chơi cùng ai.

## 3. Người chơi

- Ít nhất **3 người ngoài đội phát triển**. Muốn đọc được Q1 (≥ 50 %) thì nên có 4–6 người.
- **Chưa chơi game này lần nào**, vì Q4 là người mới. Ai đã dự buổi ba loài hay buổi cá lóc thì vẫn chơi được, nhưng ghi lại và tách riêng khi phân tích Q1 và Q4.
- Mỗi người một tài khoản mới, để sổ cá trống.
- Ghi cho từng người:
  - có đi câu thật chưa, bao lâu một lần;
  - có chơi game câu cá chưa, game nào;
  - có biết cá chép và rô phi ngoài đời ăn theo giờ không. Hỏi **sau** buổi chơi, để không gợi ý Q1.

## 4. Kịch bản

Tổng khoảng 70 phút một người:
- A: 40 phút;
- đổi cấu hình: 1 phút;
- C: 3 phút;
- B: 10 phút;
- D (tuỳ chọn): 8 phút;
- câu hỏi: 10 phút.

Thứ tự A → C → B là cố định: A là lần đầu người chơi thấy game.

### 4.1. Phần A – Đêm tới chạng vạng, chơi tự do (N1, 40 phút)

1. Dựng N1 **ngay trước** khi người chơi ngồi vào máy, để A bắt đầu ở `dayFrac` ≈ 0,80.
2. Mở `http://localhost:5215/`. Người chơi tự đăng ký tài khoản mới.
3. Dán bộ ghi lượt câu `docs/playtests/2026-12-09-bite-logger.js` vào Console khi hồ đã tải xong. Đặt:
   `__ptlog.player = 'P1'; __ptlog.part = 'A/N1';`
   Dán thêm bộ đánh dấu ở mục 4.5.
4. Nói với người chơi đúng một câu: **"Đây là game câu cá. Chơi như bạn muốn, nghĩ gì thì cứ nói thành lời."**
   - Không giải thích điều khiển, buổi trong ngày, loài cá hay dấu hiệu trên nước.
   - Người chơi hỏi thì đáp "bạn thử xem", trừ khi họ kẹt quá 2 phút. Khi đó ghi lại câu hỏi và câu trả lời.
5. **Bấm giờ Q4:**
   - từ lúc vào hồ (nhân vật xuất hiện) tới lúc con cá đầu tiên lên bờ;
   - ghi thêm thời điểm lượt ném đầu tiên và lượt giật đầu tiên;
   - bộ ghi cũng có `tCast`, `tResult`, nên đối chiếu được.
6. Trong 40 phút, người điều phối chỉ quan sát và ghi mục 6.3:
   - Lúc chuyển buổi (khoảng phút 8, 14, 30, 36): người chơi có nhận ra, có nói gì, có đổi chỗ đứng hay hướng ném không. Bộ ghi lưu vị trí 5 s một lần trong `__ptlog.track`.
   - Mọi câu có chữ "tối", "không thấy", "phao đâu", "mưa", "sáng", "cá ít", "cá nhiều", "chép", "rô phi". Ghi nguyên văn kèm phút.
   - Lúc nào người chơi chán, bối rối, hoặc phản ứng mạnh.
7. Hết 40 phút: lưu log (`copy(JSON.stringify(window.__ptlog, null, 1))`) và lưu log đánh dấu.
8. **Hỏi ngay S1–S3** (mục 5), trước khi người chơi thấy mưa. Không cho xem màn hình nữa khi hỏi.

### 4.2. Đổi sang N2

Dựng N2 theo checklist mục 3 (khoảng 30 s), mốc 0,25. Người chơi F5 và đăng nhập lại cùng tài khoản; sổ cá vẫn giữ. Dán lại bộ ghi:

`__ptlog.player = 'P1'; __ptlog.part = 'C/N2';`

### 4.3. Phần C – Gợn mưa hay lăn tăn (N2, 3 phút, trước B)

Mục đích là kiểm Q5 khi người chơi **chưa** được nói rằng mưa và cá trông khác nhau.

1. Đưa người chơi ra mép nông gần bến, nơi ban ngày rô phi hay lăn tăn (`day-night-weather.md` mục 1).
   - Đứng yên, không ném.
   - Nếu 30 s không thấy dấu hiệu nào (`__ufjDebug.game().signs.active` bằng 0), đi dọc bờ tới chỗ có.
2. Nói: **"Trời đang mưa. Mỗi lần bạn nghĩ có cá ở mặt nước thì nói 'cá' và chỉ vào chỗ đó."**
3. Mỗi lần người chơi nói "cá", người điều phối bấm **Insert**. Bộ đánh dấu ghi lúc đó có bao nhiêu dấu hiệu đang hiện, theo hình dạng.
4. Sau 3 phút hỏi: **"Bạn phân biệt hạt mưa với cá bằng cách nào?"** Ghi nguyên văn.

Cách đọc (ghi trong báo cáo, không tự kết luận ở đây):
- Một lần nói "cá" được tính là **trúng** khi `activeByShape[0] > 0`, tức có vòng nhỏ của dấu hiệu đang hiện.
- Vòng nhỏ gồm lăn tăn và chùm vòng nhỏ khi cá to vọt đi.
  - `activeByShape[1] > 0` nghĩa là có vòng rộng (cá to quẫy); tách riêng nhóm này.
  - Đây là ước lượng: bộ đánh dấu không biết người chơi chỉ vào dấu hiệu nào, chỉ biết lúc đó có dấu hiệu.
- Một lần nói "cá" khi không có dấu hiệu nào là **nhầm mưa thành cá**.
- Dấu hiệu hiện mà người chơi im lặng thì không đếm được từng lần. Báo cáo tổng thời gian có dấu hiệu, từ `samples` của bộ đánh dấu.

### 4.4. Phần B – Câu khi mưa to (N2, 10 phút)

1. `__ptlog.part = 'B/N2'`. Người chơi câu tự do, đứng đâu tùy ý.
2. Mốc 0,25 cho khoảng 12 phút ban ngày, nên B nằm trọn trong buổi ngày. Như vậy so được với phần ngày quang ở A, cùng mật độ cá `base`.
3. Ghi như ở A: câu "không thấy", "mưa", lúc chán, chỗ đứng.
4. Hết 10 phút: lưu log, hỏi S4.

### 4.5. Bộ đánh dấu (dán sau bộ ghi lượt câu)

Chỉ đọc `window.__ufjDebug`. Không gửi gì lên server, không đổi gì trong game. Game không dùng phím Insert và End.

```js
(() => {
  const marks = [], samples = [];
  const snap = () => {
    const g = __ufjDebug.game(), s = __ufjDebug.sky?.();
    return { t: Math.round(performance.now()), active: g?.signs?.active ?? null, byShape: g?.signs?.activeByShape ?? null,
             period: s?.period ?? null, dayFrac: s ? Math.round(s.dayFrac * 1000) / 1000 : null, weather: s?.serverWeather ?? null };
  };
  const onKey = (e) => {
    if (e.code === 'Insert') marks.push({ said: 'fish', ...snap() });
    if (e.code === 'End') marks.push({ said: 'other', ...snap() });   // ghi một câu khác đáng chú ý, kèm ghi chú tay
  };
  addEventListener('keydown', onKey, true);
  const id = setInterval(() => samples.push(snap()), 1000);
  window.__dnmarks = { marks, samples, stop: () => { clearInterval(id); removeEventListener('keydown', onKey, true); } };
})();
// Lưu: copy(JSON.stringify(window.__dnmarks, null, 1))
```

`samples` ghi 1 s một lần lúc đó có bao nhiêu dấu hiệu. Từ đó tính ở phần C có bao nhiêu giây có dấu hiệu.

### 4.6. Phần D – Đêm mưa to (N3, tuỳ chọn, 8 phút)

Chỉ làm khi còn thời gian. Đây là điều kiện khó đọc nhất, dùng cho Q3; ở buổi ba loài nó là K5 nhưng chỉ kiểm bóng cá.

1. Dựng N3 (`weather-heavy-rain`, 0,80). `__ptlog.part = 'D/N3'`.
2. Người chơi câu tự do 8 phút.
3. Ghi mọi câu về độ tối hay không thấy. Hỏi lại S4 cho riêng phần D.

## 5. Câu hỏi sau khi chơi

Hỏi từng người riêng. Ghi nguyên văn. Không gợi ý đáp án.

**Sau phần A** (trước khi thấy mưa):
- **S1.** Bạn có muốn câu tiếp không? Vì sao?
- **S2.** (Q1) "Trong lúc chơi, bạn có thấy cá thay đổi gì không?"
  - Nếu người chơi không nhắc tới giờ trong ngày, hỏi tiếp: "Lúc trời tối và lúc chiều thì sao?"
  - Ghi riêng câu trả lời **trước** và **sau** câu hỏi tiếp.
  - Chỉ câu trả lời **trước** được tính cho Q1.
  - Câu trả lời tính là đạt khi người chơi nói được một trong hai ý, bằng lời của mình:
    - chép vào gần bờ lúc chiều tối hay trời tối;
    - rô phi ít cắn hay mặt nước bớt lăn tăn ban đêm.
- **S3.** Lúc nào hồi hộp nhất? Lúc nào chán nhất? Điều gì khó hiểu?

**Sau phần B** (và D nếu có):
- **S4.** (Q3) "Có lúc nào bạn không nhìn rõ phao hay mặt nước không? Lúc nào?"
  - Ghi cả điều kiện: đêm, mưa, hay đêm mưa.
- **S5.** Bạn biết cá cắn nhờ đâu: nhìn phao, nhìn mặt nước, hay nghe? Đêm và mưa có khác ban ngày không?
- **S6.** Ngoài đời bạn có biết cá chép, rô phi ăn theo giờ không? Hỏi cuối cùng, để tách người biết sẵn khỏi người nhận ra nhờ game.

## 6. Bảng ghi số liệu

### 6.1. Mỗi người

| Người | Đi câu thật | Game câu cá | Đã chơi buổi trước | Màn hình, phòng | Chất lượng, FPS | Cá đầu tiên (phút, loài, `period`) | Ném đầu tiên (phút) | S2 trước gợi ý đạt? | S2 sau gợi ý | Nói "tối quá"/"không thấy" (lúc nào) | Muốn chơi tiếp |
|---|---|---|---|---|---|---|---|---|---|---|---|
| P1 | | | | | | | | | | | |

### 6.2. Lượt câu theo buổi và thời tiết

Lấy từ `__ptlog.casts` của A, B, D. Chỉ tính lượt có cú giật:
- **trúng:** `LANDED`, `LINE_BREAK`, `HOOK_LOST`;
- **hụt:** `MISS_EARLY`, `MISS_LATE`.

`BAIT_STOLEN`, `RETRIEVED`, `ABANDONED` không tính vào tỉ lệ giật trúng. Đếm riêng chúng: nhiều mồi bị rỉa mà không giật cũng là dấu hiệu không đọc được.

Lượt trong 120 s chuyển buổi (`blendS`) xếp theo `period` mà bộ ghi lưu, kèm `dayFrac` để lọc lại khi cần.

| Người | Buổi/thời tiết | Lượt ném | Trúng | Hụt sớm | Hụt muộn | Mồi bị rỉa | Tỉ lệ trúng | Chép | Rô phi | Trắm |
|---|---|---|---|---|---|---|---|---|---|---|
| P1 | ngày/quang (A) | | | | | | | | | |
| P1 | chạng vạng/quang (A) | | | | | | | | | |
| P1 | đêm/quang (A) | | | | | | | | | |
| P1 | bình minh/quang (A) | | | | | | | | | |
| P1 | ngày/mưa to (B) | | | | | | | | | |
| P1 | đêm/mưa to (D) | | | | | | | | | |

Q2 so tỉ lệ trúng gộp mọi người của đêm/quang, ngày/mưa to (và đêm/mưa to nếu có) với ngày/quang.

Mỗi ô cần ít nhất khoảng 10 cú giật thì mới đọc được. Ô ít hơn ghi "ít dữ liệu" thay vì kết luận.

### 6.3. Ghi chú quan sát

| Người | Phút | Buổi/thời tiết | Người chơi làm gì | Người chơi nói gì (nguyên văn) |
|---|---|---|---|---|
| | | | | |

Tách điều người chơi **làm** (đổi chỗ, ném gần bờ hơn, nheo mắt, ghé sát màn hình) khỏi điều người chơi **nói**.

### 6.4. Phần C

| Người | Số lần nói "cá" | Lúc đó có vòng nhỏ | Chỉ có vòng rộng | Không có dấu hiệu nào | Số giây có dấu hiệu trên 180 s | Cách phân biệt (nguyên văn) |
|---|---|---|---|---|---|---|
| P1 | | | | | | |

### 6.5. File

Lưu vào `docs/playtests/2026-12-16-day-night-results/<người>/`:
- `A.json`, `C.json`, `B.json`, `D.json`: log `__ptlog`;
- `A-marks.json`, `C-marks.json`: log `__dnmarks`;
- `server-*.log`;
- `notes.md`: bảng 6.1, 6.3 và câu trả lời S1–S6.

## 7. Giới hạn đã biết trước

- **Thứ tự cố định:** đêm luôn tới trước ngày ở phần A. Người chơi có thể thấy ban ngày dễ hơn chỉ vì đã quen tay. Phần A không tách được ảnh hưởng này. Ghi lại khi phân tích Q2.
- **Mưa chỉ thử ở mức to** (cường độ 0,9–1,0 của fixture). Mưa vừa của xích thời tiết thật không được thử riêng.
- **Phần C chỉ ước lượng** trúng hay nhầm theo thời điểm, không theo vị trí người chơi chỉ.
- **Chép vào bờ lúc chạng vạng chỉ kéo dài 6 phút** trong phần A, nên Q1 có thể trượt vì người chơi không ném gần bờ lúc đó, chứ không phải vì không nhận ra.
  - Bộ ghi lưu vị trí, nên báo cáo phải nêu người chơi đứng đâu, ném xa hay gần, lúc chạng vạng.
- **Tiêu chí Q5 chưa có ngưỡng số** trong `day-night-weather.md`. Nếu cần một ngưỡng để chốt, đề nghị người dùng chốt trước buổi thử hoặc ghi vào báo cáo như một quyết định mở.
