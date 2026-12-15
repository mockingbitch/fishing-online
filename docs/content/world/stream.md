# Khe suối có vực (`stream_pools_01`), v2 — HOÃN

> **Trạng thái (2026-12-12): hoãn sau hai vòng review đối kháng. Ngày 2026-12-15 người dùng chuyển suối khỏi Phase 6 sang sau phát hành (PLAN.md mục 16 dòng "Phạm vi Phase 6").** Không implement, không đưa vào `game-data`. Mở lại theo các điều kiện ở dòng "Suối" của `docs/content/backlog.md`.
>
> Phần dưới khung này là đề xuất v2 nguyên văn do `game-designer` viết. Các test overlay và fixture tạm mà v2 nhắc tới nằm trong scratchpad của phiên làm việc và **không được giữ lại**: số "đo (v2)" và số của review là kết quả của các lần chạy đó, đã được chạy lại một lần ngoài reviewer (bài fight theo bề rộng, bài tán cây, bài fight sông), nhưng không còn mã nguồn trong repo để chạy lại.

## Review đối kháng vòng hai (2026-12-12): vì sao hoãn

Vòng một (hai reviewer, trên v1) tìm 1 BLOCKER: vực trong khe 12 m là quần thể cá đóng, vì P3 sinh cá trên chu vi bán kính 14 m mà chu vi đó nằm trên bờ hoặc ghềnh. v2 sửa được lỗi này bằng hình học (khe 14 m, vực 28 m, ghềnh là hành lang cá đi qua); vòng hai chạy lại và xác nhận. Nhưng vòng hai tìm lỗi chặn mới ở lõi thay thế của v2.

| Phát hiện vòng hai | Mức | Phán quyết |
|---|---|---|
| Lõi "tầm với" không đạt. Với fixture có tán cây, chép mỗi phút: thả trôi vào dưới tán 0,90–0,91; ném thẳng ngay mép vùng `noCast` 0,99–1,01; ném thẳng vào đầu vực 1,00–1,01; thềm hồ 0,59. Tán chỉ đạt khoảng 0,9 lần chỗ ném được tốt nhất (SU3 cần ≥ 1,3); bỏ hết thời gian trôi cũng chỉ 1,21. Nguyên nhân: lề `noCast` 1 m nhỏ hơn bán kính để ý 7 m của chép và đĩa 14 m. Muốn SU3 và SU6 (≤ 1,1 lần hồ) cùng đạt thì mọi chỗ ném được trên suối phải cho chép mỗi phút ≤ khoảng 0,85 lần hồ | BLOCKER | Xác nhận (chạy lại) |
| "Tán tự chống phá" sai: chép có bán kính té nước 4 m, phao dưới tán chỉ cách điểm ném hợp lệ 3,1 m. Bị phá mỗi 2 s: trung vị chờ khoảng 1,4 lần, p90 51–60 s thành 136–145 s, chép trong cú cắn đầu 65–68 % còn 43–46 % | MAJOR | Xác nhận theo số của reviewer |
| Nhánh "chỉ rô phi" không đo được lõi: rô phi không sợ té nước, để ý mồi 4 m, và mật độ dưới tán thấp nhất | MAJOR | Xác nhận |
| Phát hiện chéo cho sông nặng hơn v2 ghi: trên kênh 28 m, ở chỗ phao trôi xong quét về bờ gần (ds 24, n 3), 90 % trận chép (nhả khi máy rít) và 92–95 % trận trắm có lúc cá ra ngoài nước, vượt xa nhất 31 m. Kế hoạch sông đã duyệt ghi "fight không đổi" | MAJOR | Xác nhận (chạy lại); đưa vào PLAN.md mục 16.1 |
| Đường ra rẻ cho fight ở nước hẹp mà v2 bỏ sót: `FishX/FishZ` chỉ để vẽ (server chỉ ghi log và gửi, không kết quả nào phụ thuộc), nên có thể giữ `D` và đổi phương vị khi chiếu ra thế giới cho cá chạy dọc khe. Chưa biết trông có tự nhiên không | MAJOR | Xác nhận về code (`fishing/angler.go:551-555`); cần thử trên trình duyệt và `/decision` |
| Số "hồi 73 %" thiếu đối chứng không phá; có đối chứng thì phần còn lại sau phá là 0,91 (hồ 0,97). Kết luận "vực hồi cá" vẫn đứng | MINOR | Xác nhận |
| Fixture vi phạm luật kiểm số 3 của chính v2 (ô chảy nối liền ô chảy) | MINOR | Xác nhận |
| Đoạn "phao đập cành rồi rơi" mâu thuẫn với W8 (lượt ném bị từ chối trước khi bay, chỉ có dòng chữ HUD) | MINOR | Xác nhận |
| Mọi số Fish AI chỉ đo giữa ban ngày, với mật độ chưa hạ cho SU6 | MINOR | Xác nhận |

**Phần đứng vững sau hai vòng:** quãng trôi chỉ ở server, hàm thuần, không rút số ngẫu nhiên; phao trôi trong pha WAITING (như sông D1) với mồi chỉ vào Fish AI khi phao dừng là an toàn với code hiện có; `noCast` không lộ thông tin; tách điểm té nước giữ hồ từng bit; hình học khe 14 m × vực 28 m hồi cá gần như hồ; không vượt phạm vi đã chốt.

**Kết luận:** chưa có lõi nào của suối vừa nhận ra được vừa đạt bài đo với luật Fish AI hiện có. Ém tiếng (v1) mất tác dụng khi vực hồi cá; tầm với (v2) thua ném thẳng. Hoãn.

---

## Đề xuất v2 (nguyên văn)

- **Loại:** khu vực
- **Phạm vi:** sau MVP. PLAN.md mục 15 dòng "Stream", mục 2.2 dòng "Suối".
- **Trạng thái:** đề xuất v2 (2026-12-12). Sửa theo review đối kháng v1 của hai reviewer độc lập: 1 BLOCKER, 9 MAJOR, 5 MINOR đã được xác nhận. Không sửa file nào trong repo.
- **Số liệu:**
  - Mọi giá trị cân bằng là `assumed`.
  - Số ghi "đo (v2)" là tôi đo bằng test Go thật chạy qua `-overlay` trên một fixture tạm. Test và fixture nằm ở `/tmp/claude-1000/s/539459523033/scratchpad/v2/`, liệt kê ở mục 14.
  - Bot giật hoàn hảo, chưa có playtest.
  - Số ghi "ước lượng" là tính tay.

## Kết luận v2, nói thẳng: kết luận đã đổi

1. **BLOCKER (vực là quần thể cá đóng) sửa được bằng hình học.** Bản sửa:
   - khe rộng 14 m;
   - vực dài 28 m;
   - ghềnh có mật độ "cá đi qua" vừa phải;
   - phao dừng ở đầu vực.

   Đo (v2), so với thềm hồ:

   | | Suối v2 | Thềm hồ |
   |---|---|---|
   | Chép trong 7 m hồi lại sau khi ngừng phá | 73 % | 74 % |
   | Lượt không cắn trong 600 s | 0 % | 0 % |
   | Kẻ phá ném mỗi 2 s (mồi không bao giờ đủ tuổi 6 s): trung vị chờ so với không bị phá | 1,6 lần | 1,7 lần |
   | Ném lại sau 60 s, so với để yên | +0,3 % | |

   Với hình học này SU7 hết lỗi cấu trúc.

2. **Sửa BLOCKER làm mất cơ chế "ém tiếng" của v1.** Khi vực hồi cá như hồ, dẫn phao không té nước chỉ cho chép mỗi phút gấp **1,10 lần** chính sách ném thẳng tốt nhất (1,053 so với 0,961, tính từ lúc thả nút ném, đo v2). Mức đó không nhận ra được.
   - Ém tiếng mạnh và chống phá yếu thật ra là **cùng một núm**: cá bị S1 đuổi đi lâu quay lại thì chỗ đó cũng dễ bị phá.
   - Muốn ém tiếng mạnh mà không mở cửa cho kẻ phá thì phải đổi luật S1, tức đổi Fish AI. Theo mục 12 của chính v1, việc đó phải dời sau sông Bước 1.
3. **Fight một chiều đưa chép ra khỏi khe.** Đo (v2), 300 trận mỗi ô, hai kiểu người kéo:

   | Bề rộng | Kiểu kéo | Trận chép có lúc cá vượt vách bên kia | Vượt xa nhất | Tick cá còn trong nước |
   |---|---|---|---|---|
   | 12–20 m | "nhả khi máy rít" | 64–91 % | 31–34 m | 47–66 % |
   | 12–20 m | "luôn thu" | 21–59 % | 6–12 m | |

   - SU12 (≥ 99 % tick trong nước) không đạt được ở bất kỳ bề rộng khe nào. Kẹp vị trí vẽ sẽ làm khoảng một nửa trận chép trông như cá dí vào vách.
   - Rô phi luôn ở trong nước: 100 % tick ở mọi bề rộng.
   - **Phát hiện chéo cho sông:** ở 28 m, 0–71 % trận chép có lúc cá ở sau bờ tre, tùy kiểu kéo và chỗ dừng. Đề xuất sông v2 chưa đo điều này.
4. **Do đó suối B không làm được ở Phase 6 với luật hiện có, và không nên làm trước sông Bước 1.** v1 khuyến nghị ngược lại; v2 đảo khuyến nghị đó.
   - Khuyến nghị: **hoãn suối** và ghi backlog với ba điều kiện mở lại:
     - (a) đã có playtest fight và cân bằng lại fight. Độ dài pha chạy của chép sẽ đổi, nên số ở điểm 3 còn đổi;
     - (b) có quyết định về fight ở nước hẹp. Quyết định này dùng chung với sông, nên đưa vào Bước 1 của sông một bài đo như SU12;
     - (c) chọn loài cho suối.
   - Sau đó làm S1 **sau** sông Bước 1, để dùng lại phần client của sông.
5. **v2 vẫn đáng giữ làm thiết kế sẵn sàng.** Lõi được viết lại:
   - Bỏ "ém tiếng" làm lõi.
   - Lõi mới là **"tầm với"**: chỗ tốt nhất nằm dưới tán cây bờ bên kia. Ném vào đó thì vướng cành; chỉ thả phao theo làn ghềnh mới trôi tới được.
   - Lõi phụ là đầu vực: chỗ ghềnh đổ vào là chỗ cá ăn.
   - Ném thẳng thì té nước. Phần này giữ như hồ, chỉ là gia vị.
   - Tầm với **không** đổi luật Fish AI. Nó cũng tự chống phá, vì kẻ phá không ném vào dưới tán được.

---

## 1. Ba phương án (giữ từ v1, cập nhật đánh giá)

| | A. Ghềnh thả trôi nhanh | **B. Khe suối có vực (giữ, lõi viết lại)** | C. Suối săn mồi (lure) |
|---|---|---|---|
| Cá cắn khi phao chạy | Có | Không bao giờ | Có |
| Điều mới cho người chơi | "Khựng" trên nước xiết | **Thả trôi tới chỗ ném không tới** (dưới tán); đầu vực; nước trắng/lặng | Ném và thu liên tục |
| Đụng simulation | Như sông Bước 1 và hơn | Quãng trôi trong WAITING, không RNG; vùng cấm ném | Kỹ thuật mới, mồi di động, loài săn mồi |
| Vướng fight nước hẹp | Có | **Có (chép)** | Có |
| Kết luận | Bỏ | Giữ làm thiết kế, **hoãn** theo kết luận 4 | Bỏ khỏi Phase 6 |

**Vì sao không giữ "ém tiếng" làm lõi:**

- Với vực hồi cá đúng P6, lợi thế chỉ +10 % (đo v2).
- Kéo lợi thế lên ≥ 1,3 cần S1 mạnh hơn. Lúc đó kẻ phá cũng mạnh hơn đúng như vậy (xem v1: 40 % lượt chết khi vực đóng).

---

## 2. Trải nghiệm người chơi

Minh mở `…/?zone=stream_pools_01`. Khe suối rộng chừng mười bốn mét, nước tạo từng bậc: ghềnh trắng rì rào, rồi một vực dài tối và phẳng. Bờ bên kia có một cây sung sà cành xuống sát mặt vực.

Minh ném thẳng vào chỗ dưới tán. Phao đập vào cành và rơi tõm xuống ngay trước mặt, kèm dòng "Vướng cành". Cậu thử ném lên ghềnh, lệch về phía bờ bên kia. Phao rơi vào bọt, xoay tròn, bị dòng cuốn men theo bờ đá bên kia, chui vào dưới tán rồi giảm tốc và lặng hẳn. Inset bám theo phao suốt quãng đó. Khoảng nửa phút sau, phao nâng lên rồi bị kéo đi.

Lần khác Minh ném vào giữa làn ghềnh. Phao trôi xuống và dừng ở đầu vực, cách bọt vài mét. Ở đây cá ăn đều.

Có lần phao rơi sai làn. Minh bấm thu dây ngay khi phao còn đang trôi, không phải chờ.

---

## 3. Điểm khác biệt

| Thứ người chơi nhận ra | Không cần đọc tên hay số vì |
|---|---|
| Nước hai trạng thái: ghềnh trắng thì chảy, vực tối thì lặng | Nhìn và nghe |
| **Khoảnh khắc đặc trưng:** phao men theo bờ bên kia, chui vào dưới tán rồi lặng | Chỉ có ở suối; ném thẳng không làm được ("vướng cành") |
| Đầu vực, chỗ ghềnh đổ vào, ăn nhanh hơn giữa vực | Nhịp cắn |
| Ném thẳng vào vực đôi khi làm cá chạy (G5) | Gia vị như hồ, không phải bài học chính |

So với hồ: phao tự đi, và có chỗ chỉ tới được bằng dòng nước. So với sông Bước 1: cá không bao giờ cắn khi phao đang trôi, và không có cú "khựng".

---

## 4. Cơ chế

### 4.1. "Câu kỹ thuật"

Không có kỹ thuật câu mới (`methods: ["float"]`), không có chỉ số thiết bị mới. Mọi thứ dùng input có sẵn:

| Kỹ năng | Thao tác | Quyết định | Tín hiệu đọc | Cảm nhận |
|---|---|---|---|---|
| **Thả tới chỗ khó** | Hướng ngắm + lực ném | Làn nào trên ghềnh dẫn vào dưới tán; đứng ở đâu để cả điểm rơi và điểm dừng ở trong tầm dây | Vệt bọt theo làn; tán cây; "vướng cành" khi ném thẳng | "Chỗ ngon nhất phải thả trôi mới vào được" |
| **Đầu vực** | Ném vào ghềnh phía trên | Đầu vực (nhanh hơn) hay giữa vực | Nhịp cắn | Thả vào ghềnh là phao tự về chỗ cá ăn |
| **Thu sớm** | `Retrieve` khi phao đang trôi | Phao sai làn: thu ngay hay để trôi | Phao lệch làn | Có việc làm trong đoạn trôi |
| Ném thẳng | Như hồ | Nhanh nhưng có thể té nước làm cá chạy | Xoáy G5 | Gia vị |

Độ chính xác cần: làn dưới tán rộng 4 m; lệch ±50 ms ở thanh lực ≈ ±0,45 m (theo reviewer). Rủi ro thấp, miễn là lỗi lực ném phụ thuộc FPS được sửa.

### 4.2. Nước chảy và vùng cấm ném (dữ liệu, server quyết định)

- **`flow.cells`:** hình chữ nhật nước chảy, mỗi ô một `alongMs > 0`, **chỉ xuôi dòng** (`vn = 0`, v2 bỏ `towardNM`/`pullPerS`). Đường trôi là một chiều theo từng làn, nên tính được bằng công thức đóng. Phao giữ nguyên `n` lúc rơi, tức mỗi người chọn làn của mình: không có phễu dồn mọi phao về một điểm.
- **Nước lặng:** mọi chỗ trong nước không thuộc ô chảy nào.
- **`noCast`:** hình chữ nhật dưới tán. Lượt ném rơi vào đây bị server từ chối với lý do "vướng cành". Phao vẫn trôi vào, dừng lại và có cá ở đây được.
- **`lineLimitM`:** khoảng cách tối đa từ người tới phao khi phao trôi. Luật kiểm: `lineLimitM ≤ castDistanceM[1] ≤ 25`. Reviewer đo được 0 % đứt dây vì hết cuộn khi trận bắt đầu ở ≤ 25 m.

### 4.3. Quãng trôi

Viết bằng Go trong `fishing`: hàm thuần, bước cố định, không rút RNG. **Phao trôi trong pha WAITING, như sông D1.**

- **W1.** Hết pha bay, `Angler` vào WAITING như hiện nay; client phát cue chạm nước tại điểm rơi.
  - Điểm rơi ở nước lặng: mồi vào Pond ngay ở tick này. Hồ luôn thuộc trường hợp này, nên giữ từng bit.
  - Điểm rơi ở nước chảy: phao ở trạng thái **đang trôi**; Pond **chưa có mồi**.
- **W2 (té nước).**
  - Rơi vào nước lặng: S1 xét ở điểm rơi và ngay lúc rơi, như hiện nay.
  - Rơi vào nước chảy: **không có S1**, vì ghềnh át tiếng phao.

  Luật này gọn hơn v1 và bỏ được vấn đề S1 trễ 3–21 s (MINOR). Tham số mới là cờ `splash` của `AddBaitKind`; Pond đã có `noSplash`.
- **W3.** Đang trôi: mỗi tick `s += alongMs(s, n) × dt`. Ra khỏi ô chảy vào nước lặng thì giảm tốc đều trong `settleInM` rồi dừng. Lúc dừng: mồi vào Pond tại điểm dừng, không té nước. `syncBait` đổi điều kiện từ "CASTING → WAITING" thành "mồi sẵn sàng".
- **W4.** Đang trôi mà khoảng cách tới người vượt `lineLimitM` thì lượt kết thúc như thu cần, với lý do "hết dây". Pond không có gì thay đổi.
- **W5.** Vượt `maxSweepS` thì dừng tại chỗ. Đây chỉ là chốt phòng thủ; dữ liệu hợp lệ không chạm tới (SU1).
- **W6.** Khi đang trôi:
  - `Strike` là giật khi chưa có cá (S3);
  - `Retrieve` là thu cần;
  - cả hai đều hợp lệ vì đang ở WAITING, nên PS3 đo được;
  - không có cú cắn nào, vì Pond không có mồi;
  - không có G1 qua nhánh "quanh phao của mình".
- **W7.** Chỉ khi thật sự có quãng trôi, lúc dừng mới đặt lại `distanceM` và `yaw` theo điểm dừng. Lượt không trôi giữ nguyên giá trị cũ, nên không lệch bit (MINOR).
- **W8.** Lượt ném rơi vào `noCast` bị từ chối trước khi bay, như ném lên đất, nhưng với lý do riêng.

**Câu hỏi cho `game-architect`:**

1. `View` thêm `BaitReady` (hoặc tương đương) để `syncBait` biết lúc mồi vào Pond?
2. Client có chỗ nào giả định phao đứng yên trong WAITING không? Ứng viên: `remoteFishing.ts` gán thẳng `floatX`; bán kính G1 của `signIntake`; inset.
3. Lý do từ chối "vướng cành": thêm giá trị enum mới hay dùng lại `CastTargetNotWater`?
4. "Hết dây" (W4) dùng lại kết quả thu cần hay thêm lý do mới?
5. Chú thích `float_x/z` trong proto.

Pha CASTING giữ đúng nghĩa cũ.

### 4.4. Phân quyền

- **Server quyết định:** điểm rơi, từ chối vì vướng cành, đường trôi, điểm dừng, té nước, hết dây, mồi đã lắng chưa, cú cắn, kết quả.
- **Client gửi:** như hiện nay (hướng, lực, `method`, `bait_id`; `Retrieve`, `Strike`).
- **Client vẽ:**
  - nội suy `float_x/z` trong WAITING;
  - inset bám phao;
  - phao đối thủ mờ đi trong inset, vì hai người có thể dừng phao gần nhau;
  - nước chảy/lặng và bọt theo dữ liệu;
  - tán cây;
  - tiếng ghềnh.

### 4.5. Tín hiệu và độ đọc được

- **Không có tín hiệu cắn trên nước chảy.** Tín hiệu phao và G3/G4 không đổi một bit, không có vector mới.
- **Khoảng cách tới bọt:** điểm dừng cách mép ghềnh `settleInM` = 3 m, so với 1,5 m ở v1. Mép bọt vẫn có thể lọt vào khung inset, nên phải qua gate `contrast-shots`:
  - phao ở đầu vực khi có ghềnh trong khung;
  - phao dưới tán, tối hơn vì bóng cây;
  - phao đang trôi ở inset;
  - vệt bọt làn.

  Mỗi đối tượng ≥ 20 px ở mọi buổi × thời tiết, Low và High. **Không miễn gate lúc tối.** Phao dưới tán lúc đêm là ca khó nhất; nếu hỏng thì chỉnh trong phạm vi vật lý (que sáng đã có).
- **Âm:** tiếng ghềnh có thể lấn tiếng phao. Kiểm bằng PS9 với số lượt cố định. Đường ra là hạ âm nền khi có tín hiệu, cần `/decision`.

### 4.6. Fight trong nước hẹp: lỗi chặn với chép

Đo (v2), test `zz_v2_fightwidth_test.go`: cá tính theo `originX + D·sin(yaw + Phi)` như `angler.go:553`, người đứng ở `n = −1,5`, 300 trận mỗi ô. Trước khi cá còn cách dưới 3,5 m, cá ở sau bờ mình cũng tính là ra ngoài.

| Loài | Kiểu kéo | Rộng 12 | Rộng 16 | Rộng 20 | Rộng 28 (sông) |
|---|---|---|---|---|---|
| Chép | nhả khi rít | 47 % tick trong nước, 73 % trận có lúc ra | 55–57 %, 64–91 % | 66 %, 82 % | 77–79 %, 46–71 % |
| Chép | luôn thu | 92 %, 41 % | 78–97 %, 21–59 % | 88 %, 45 % | 91–100 %, 0–25 % |
| Rô phi | cả hai | 100 %, 0 % | 100 % | 100 % | 100 % |

**Đường ra:**

- (a) Kẹp vị trí vẽ. **Bác:** nửa trận chép trông như cá dí vào vách, đúng trong buổi playtest quyết định.
- (b) Fight biết bờ: góc và hướng chạy bị chặn bởi hình học khu vực. Đây là thay đổi mô hình simulation, phải chờ playtest fight, cần `/decision` và review đối kháng. Sông cũng cần.
- (c) Loài của suối chỉ gồm cá có fight ở trong nước (SU12 theo loài):
  - chỉ rô phi: rẻ, nhưng nghèo;
  - một loài suối nhỏ, chạy ngắn (ví dụ cá chát hoặc cá sỉnh): loài thứ năm, cần `/content-design` và `/decision`.

---

## 5. Loài cá

| Nhánh | Loài | Được gì | Giá | Khi nào |
|---|---|---|---|---|
| (c1) Thăm dò | Chỉ rô phi | Đo được tầm với, đầu vực, cảm giác trôi | Nghèo: một loài, không có sổ cá mới. Chỉ dùng cho fixture và playtest, không cho người chơi | Bất cứ lúc nào sau điều kiện mục 11 |
| (b) Có chép | Rô phi + chép | Hai loài quen; chép dưới tán | Phải có fight biết bờ | Sau playtest fight và `/decision` |
| (c2) Loài suối | Rô phi + loài suối nhỏ | Suối có "hồn"; fight ngắn ở trong khe | Như cá lóc: tín hiệu phao riêng, khoảnh khắc, fight, dấu mốc; khoảng 10–14 ngày (ước, theo cá lóc V1) | Sau playtest ba loài, `/content-design`, `/decision` |

- Người thiết kế nghiêng (c2) cho bản thật, (c1) cho buổi PS đầu.
- Không có trắm, không có cá lóc.
- Fixture đo dưới đây vẫn có chép, chỉ để đo hồi cá. Đó không phải đề xuất cho người chơi.

**Sổ cá:** gợi ý chỉ nói **chỗ**, không nói **cách**. Ví dụ: "Nằm dưới tán cây bờ bên kia", không viết "đừng ném thẳng" như v1. Vì `journalModel.ts:84` hiện gợi ý cho loài chưa bắt, kit PS ghi lại người chơi có mở sổ hay không.

---

## 6. Dữ liệu cấu hình nháp

Đây là fixture `stream-pools.patch.json`, chưa vào `zones.json` thật, mọi số `assumed`. Hình học và mật độ dưới đây khớp phần `habitats` của fixture đo `gd/fixtures/stream-v2.patch.json`, trừ hai chỗ: tán cây và lý do vướng cành chưa nằm trong fixture đo (loader chưa có `flow`/`noCast`), và vực giữa đã hạ rô phi từ 1,6 xuống 1,1 sau khi đo.

**Bố cục** (khe dài 160 m, rộng 14 m; x = −80 + s, z = 10 + n):

```
s: 0────12  12──20  20─────────────48  48──56  56─────────84  84──92  92────────────120  120─128  128──────160
   đuôi vực  ghềnh1  VỰC 1 (chép)        ghềnh2  VỰC 2 (rô phi)  ghềnh3  VỰC 3 (chép)       ghềnh4   bãi cuối
   trên              đầu 20–28                   đầu 56–64               đầu 92–100
                     làn xa 20–26 (n10–14)                               làn xa 92–98 (n10–14)
                     dưới tán 26–38 (n10–14)                             dưới tán 98–110 (n10–14)
```

```json
{
  "note": "Fixture only (stream proposal v2, 2026-12-12). Flow cells move a float downstream only (vn = 0); water not in a cell is still. noCast rects (overhanging branches) refuse a cast landing in them but floats may drift in and rest there. lineLimitM ends a drift that takes the float too far from the angler. Species: measurement fixture keeps common_carp only to measure refill; a player-facing stream needs the fight decision or a stream species first (proposal section 5). All numbers assumed.",
  "zones": { "zones": { "$byId": { "stream_pools_01": {
    "nameVi": "Khe suối có vực (fixture)", "kind": "stream", "inMvp": false, "maxPlayers": 4,
    "methods": ["float"], "species": ["tilapia", "common_carp"], "castDistanceM": [4, 16],
    "world": {
      "channel": { "originX": -80, "originZ": 10, "lengthM": 160, "widthM": 14 },
      "walkNM": [-8, -0.5],
      "solids": [],
      "noCast": [
        { "id": "canopy_p1", "rect": { "sM": [24, 40],  "nM": [9, 14] } },
        { "id": "canopy_p3", "rect": { "sM": [96, 112], "nM": [9, 14] } }
      ],
      "spawnPoints": [ { "x": -56, "z": 8, "yaw": 0 }, { "x": -20, "z": 8, "yaw": 0 }, { "x": 16, "z": 8, "yaw": 0 }, { "x": 52, "z": 8, "yaw": 0 } ]
    },
    "movement": { "walkSpeedMs": 1.6, "runSpeedMs": 3.6 },
    "flow": {
      "maxSweepS": 18, "settleInM": 3, "lineLimitM": 16,
      "cells": [
        { "id": "far_lane_p1", "rect": { "sM": [20, 26],  "nM": [10, 14] }, "alongMs": 1.5 },
        { "id": "far_lane_p3", "rect": { "sM": [92, 98],  "nM": [10, 14] }, "alongMs": 1.5 },
        { "id": "riffle_1",    "rect": { "sM": [12, 20],  "nM": [0, 14] },  "alongMs": 1.3 },
        { "id": "riffle_2",    "rect": { "sM": [48, 56],  "nM": [0, 14] },  "alongMs": 1.3 },
        { "id": "riffle_3",    "rect": { "sM": [84, 92],  "nM": [0, 14] },  "alongMs": 1.3 },
        { "id": "riffle_4",    "rect": { "sM": [120, 128],"nM": [0, 14] },  "alongMs": 1.3 }
      ]
    },
    "journalHints": {
      "tilapia":     { "hintVi": "Đông ở vực giữa, chỗ ghềnh đổ vào", "hintEn": "Crowds the middle pool where the riffle pours in", "region": "p2_head", "periodHintVi": "Ban đêm ít ăn" },
      "common_carp": { "hintVi": "Nằm dưới tán cây bờ bên kia", "hintEn": "Lies under the overhanging tree on the far bank", "region": "canopy_p1" }
    },
    "habitats": { "regions": [
      { "id": "canopy_p1", "nameVi": "Dưới tán cây", "rect": { "sM": [26, 38],  "nM": [10, 14] }, "density": { "tilapia": 0.4, "common_carp": 2.0 } },
      { "id": "canopy_p3", "nameVi": "Dưới tán cây", "rect": { "sM": [98, 110], "nM": [10, 14] }, "density": { "tilapia": 0.4, "common_carp": 2.0 } },
      { "id": "top_tail",  "nameVi": "Đuôi vực trên", "rect": { "sM": [0, 12],    "nM": [0, 14] }, "density": { "tilapia": 0.6, "common_carp": 0.6 } },
      { "id": "p1_head",   "nameVi": "Đầu vực 1", "rect": { "sM": [20, 28],   "nM": [0, 14] }, "density": { "tilapia": 0.4, "common_carp": 1.6 } },
      { "id": "p1_body",   "nameVi": "Vực 1",     "rect": { "sM": [28, 48],   "nM": [0, 14] }, "density": { "tilapia": 0.6, "common_carp": 0.9 } },
      { "id": "p2_head",   "nameVi": "Đầu vực 2", "rect": { "sM": [56, 64],   "nM": [0, 14] }, "density": { "tilapia": 1.1, "common_carp": 0.5 } },
      { "id": "p2_body",   "nameVi": "Vực 2",     "rect": { "sM": [64, 84],   "nM": [0, 14] }, "density": { "tilapia": 1.2, "common_carp": 0.4 } },
      { "id": "p3_head",   "nameVi": "Đầu vực 3", "rect": { "sM": [92, 100],  "nM": [0, 14] }, "density": { "tilapia": 0.4, "common_carp": 1.6 } },
      { "id": "p3_body",   "nameVi": "Vực 3",     "rect": { "sM": [100, 120], "nM": [0, 14] }, "density": { "tilapia": 0.6, "common_carp": 0.9 } },
      { "id": "tail",      "nameVi": "Bãi cuối",  "rect": { "sM": [128, 160], "nM": [0, 14] }, "density": { "tilapia": 1.4, "common_carp": 0.3 } },
      { "id": "run",       "nameVi": "Ghềnh (cá đi qua)", "strip": { "nM": [0, 14] }, "density": { "tilapia": 0.3, "common_carp": 0.8 },
        "densityAt": { "twilight": { "common_carp": 1.0 }, "night": { "tilapia": 0.2 } } }
    ] }
  } } } }
}
```

**Thời gian trôi** (công thức đóng, đường trôi một chiều; thời gian giảm tốc là `2 × settleInM / v`):

| Đường | Tính | Tổng |
|---|---|---|
| Ghềnh tới đầu vực, rơi giữa ghềnh | 4 / 1,3 + 2 × 3 / 1,3 | khoảng 7,7 s |
| Ghềnh tới đầu vực, rơi ở đầu ghềnh | 8 / 1,3 + 4,6 | khoảng 10,8 s |
| Tới dưới tán, rơi giữa ghềnh | 3,1 + 6 / 1,5 + 2 × 3 / 1,5 | khoảng 11,1 s |
| Tới dưới tán, tệ nhất | 6,15 + 4 + 4 | khoảng 14,2 s |

`maxSweepS` = 18 (dư 3,8 s). Mọi đường trôi đều kết thúc trong vực của chính ghềnh đó; không còn làn "mép" chạy qua vực như v1.

**Khoảng cách** (ước lượng): đứng ở (s 24, n −1,5):

- tới điểm rơi ở ghềnh (16, 11): khoảng 14,8 m, trong `castDistanceM[1]` 16;
- tới điểm dừng dưới tán (29, 12): khoảng 14,4 m, trong `lineLimitM` 16.

Đứng xa hơn thì W4 cắt lượt ("hết dây"). Người chơi phải chọn chỗ đứng, và đó là một phần của kỹ năng.

**Luật kiểm** (JS và Go dùng cùng công thức đóng; riêng Go thêm một lần kiểm theo tick thật qua `fishing.NewConfig`, theo gợi ý của reviewer):

1. `kind: stream` ⇔ có `flow`. `flow` và `noCast` chỉ dùng cho kênh.
2. Ô chảy: `alongMs > 0`; không chạm `s = lengthM`; không giao khối rắn.
3. Mỗi lối ra khỏi một làn chảy phải có ≥ `settleInM` nước lặng theo `s`, trước ô chảy kế, khối rắn hay đầu kênh.
4. Thời gian trôi tệ nhất, làm tròn lên theo tick, ≤ `maxSweepS − 1 s`.
5. `lineLimitM ≤ castDistanceM[1] ≤ 25`.
6. `noCast` nằm trong nước. Với `Cast` thì `noCast` không phải nước; với trôi, dừng và cá thì vẫn là nước.

---

## 7. Tương tác với nội dung đang có

- **Hồ và `flat-channel`:** không có `flow` hay `noCast`. W1 luôn đi nhánh nước lặng, W7 không chạy, S1 như cũ. Phải trùng từng bit (SU0, cổng chặn).
- **Sông:**
  - Cùng phát hiện fight nước hẹp: ở 28 m, 0–71 % trận chép có lúc cá ở sau bờ tre. Nên đưa một bài đo như SU12 vào R13 của sông Bước 1.
  - Suối làm sau sông thì dùng lại phần client của sông: nội suy phao trong WAITING, inset bám phao, vật liệu nước theo dữ liệu, tham số khu vực của `contrast-shots`.
  - v1 nói làm suối trước "bớt 3–4 ngày cho sông". Đó là phồng; bỏ.
- **P8:**
  - Sửa câu sai ở v1: hai điểm dừng đầu vực 1 và đầu vực 2 cách nhau 36 m, nên hai đĩa 14 m không chồng.
  - Hai người cùng một vực thì chia cá theo P8.
  - Kẻ phá ném liên tục có mồi không bao giờ đủ tuổi, nên P8 không bật cho mồi đó. Đo v2: trung vị chờ khi bị phá gấp 1,6 lần (hồ 1,7 lần), 0 % lượt không cắn.
  - Dưới tán không ném vào được, nên kẻ phá chỉ té nước được từ ngoài tán. Chưa đo; SU11.
- **Cá lóc, T12d:** SU7 đạt trên hình học v2 (đo), nên không còn phụ thuộc đường ra của T12d.
- **Tỉ lệ Cúp mỗi con:** không đổi, vì cân nặng rút theo loài. Thời gian tới Cúp bị chặn bởi SU6.
  - Đo v2: đầu vực có 1,87 con chép trong 7 m, gấp khoảng 2 lần thềm hồ (0,90). Có nguy cơ chép nhanh hơn hồ.
  - Hạ mật độ trong bước S0 cho tới khi SU6 đạt.
  - Chỉ áp dụng khi suối có chép (nhánh b).

---

## 8. Chi phí (ngày người, ước lượng, `assumed`)

| Hạng mục | Làm trước sông Bước 1 | Làm sau sông Bước 1 |
|---|---:|---:|
| Schema `flow`/`noCast`/`lineLimitM`, validator công thức đóng JS + Go, kiểm theo tick ở Go, loader, fixture | 2–2,5 | 2–2,5 |
| Go: W1–W8 trong `Angler`, `syncBait` theo mồi sẵn sàng, cờ té nước của Pond, lý do vướng cành và hết dây, test bảng, SU0 | 3–4 | 2,5–3,5 |
| Protocol: enum lý do (nếu kiến trúc sư chọn), chú thích, sinh lại code | 0,5 | 0,5 |
| Đo S0 và SU (harness Go, overlay) | 3–4 | 3–4 |
| Client: vật liệu nước chảy/lặng/bọt (plugin cho `PBRMaterial` hiện là một normal map) | 3–4 | 0,5–1 (dùng lại của sông) |
| Client: nội suy phao trong WAITING, inset bám, phao đối thủ mờ trong inset, cue, tán cây graybox, thông báo vướng cành và hết dây | 2–3 | 1–1,5 |
| Âm ghềnh | 0,5–1 | 0,5 |
| `contrast-shots`: tham số khu vực, kịch bản trôi trong `fakeFishing.ts` (nước đứng yên khi chụp), bốn đối tượng; chưa tính thời gian chạy (khoảng 1,5 giờ một lượt SwiftShader) | 1,5–2 | 0,5–1 |
| Kit PS, log điểm rơi, điểm dừng, giật lúc trôi, thu sớm, mở sổ | 1–1,5 | 1–1,5 |
| QA trình duyệt, review đối kháng, sửa | 2–3 | 2–3 |
| **Tổng S1 (graybox, fixture, nhánh c1)** | **19–26** | **13,5–19** |
| Nhánh (b): fight biết bờ | Chưa ước được; thay đổi simulation dùng chung với sông | |
| Nhánh (c2): loài suối | 10–14 (ước theo cá lóc V1) | |
| S2: asset (cây, đá suối, bọt), âm hoàn thiện, vào `zones.json` thật | 3–5 | 3–5 |

**Điều kiện trước, chưa tính vào bảng:** lỗi lực ném phụ thuộc FPS (backlog, chưa rõ nguyên nhân).

---

## 9. Rủi ro và cách lạm dụng

| Rủi ro hoặc lạm dụng | Mức | Xử lý |
|---|---|---|
| **Chép ra khỏi khe khi fight** | Chặn | Mục 4.6; hoãn tới khi có (b) hoặc (c) |
| Tầm với không ai phát hiện | Cao | Câu "vướng cành" là lời dạy tại chỗ; PS1/PS2; quy tắc bỏ ở mục 12 |
| Chỗ dưới tán thành chỗ duy nhất đáng câu; bốn người tranh hai tán | Trung bình | `maxPlayers` 4, hai tán, P8. SU5/SU6: tán ≥ 1,3 lần chỗ ném được tốt nhất nhưng ≤ 1,1 lần thềm hồ về chép mỗi phút |
| Hai phao dừng trùng nhau (cùng làn) | Thấp | Phao đối thủ mờ trong inset. SU15 báo cáo khoảng cách nhỏ nhất |
| **Bot:** lực ném do client gửi, server chỉ kẹp, nên bot luôn trúng làn và luôn lấy được chỗ dưới tán. Nợ bot (PLAN 12.4) ở suối lớn hơn ở hồ | Chấp nhận tới Phase 7 | Không có kinh tế hay bảng xếp hạng. Ghi thêm vào bảng nợ bot của backlog |
| Phá: té nước cạnh tán hoặc vào đầu vực của người khác | Trung bình | Đo v2 ở đầu vực: 1,6 lần (hồ 1,7 lần), 0 % lượt chết. SU11 cho tán |
| Ném lại để rút lại cá | Thấp | Đo v2: sau 60 s +0,3 %, sau 30 s chậm hơn 25 % |
| Đoạn trôi dài (11–14 s) thành đoạn phim | Trung bình | Thu sớm được; đoạn trôi đúng làn tới đầu vực chỉ khoảng 7,7 s; PS7 |
| Phao dưới tán lúc đêm khó đọc | Trung bình | Gate không miễn tối |
| Tiếng ghềnh che tiếng phao | Trung bình | PS9 |
| Hai tab ở hai khu vực | Đã chặn | R12 |

---

## 10. Bài đo và playtest

### 10.1. S0: đo trước, cổng trước mọi code quãng trôi và client

- **Cách đo:** `AddBait` tại điểm dừng tính tay, trên fixture chỉ có hình học và vùng (loader hiện có). Công: 0,5–1 ngày, phần lớn đã làm ở v2.
- **Đã đo (v2):**
  - hồi cá có S1;
  - đuôi chờ và lượt chết theo vực;
  - kẻ phá có mồi không đủ tuổi;
  - ém tiếng so với ném thẳng tốt nhất (tính từ lúc thả nút ném);
  - SU7;
  - SU12 (fight).
- **Còn phải đo trong S0:**
  - chép và rô phi mỗi phút dưới tán, so với chỗ ném được tốt nhất và so với thềm hồ (SU5, SU6);
  - SU11 cho tán;
  - lặp lại mọi thứ với nhánh loài được chọn.

### 10.2. Bài đo

Mục tiêu đều `assumed`. 10 khối seed, ngưỡng cách ≥ 2 SE. Đồng hồ luôn tính từ lúc thả nút ném.

| # | Đo | Mục tiêu | Đã có số (v2) |
|---|---|---|---|
| SU0 | Hồ và `flat-channel`: golden, vector, T1–T36, D3, D4/D5, J1 | Trùng từng bit | — |
| SU1 | Thời gian trôi tệ nhất (công thức đóng + tick) | ≤ `maxSweepS − 1`; 0 lần chạm W5 | Tính tay: 14,2 s ≤ 17 |
| SU2 | Chờ cắn ở điểm dừng đầu vực và dưới tán | Trung vị 20–45 s, p90 ≤ 90 s, ≥ 80 % lượt có cắn trong 180 s; vực rô phi 20–30 s | Đầu vực 1: trung vị 33,9 s, p90 56,4 s (tính cả 7,9 s trôi). Vực 2 (rô phi 1,6): 26,4 s, sẽ đo lại với 1,1 |
| SU3 | Thả trôi tới tán so với chính sách ném thẳng **tốt nhất** | Cá mục tiêu mỗi phút ≥ 1,3 lần | Đầu vực, thả trôi so với ném thẳng tốt nhất: 1,10 lần (vì vậy ém tiếng không còn là lõi). Tán: chưa đo |
| SU4 | Xoáy G5 khi ném thẳng vào nước lặng | Chỉ báo cáo (gia vị) | Đầu vực 55 %, giữa vực 35–36 %, vực rô phi 15–23 % |
| SU5 | Tỉ lệ loài cú cắn đầu | Tán và đầu vực chép: loài mục tiêu ≥ 60 %. Vực rô phi: rô phi ≥ 75 % (sửa mục tiêu sai của v1) | Đầu vực 1 thả trôi: chép 67 % |
| SU6 | Thời gian tới Cúp và cá mục tiêu mỗi phút so với hồ | J1 0,9–1,3 lần; mỗi phút ≤ 1,1 lần thềm hồ | Nguy cơ: chép trong 7 m gấp 2 lần hồ |
| SU7 | Ném lại sau 15/30/60 s, so với để yên | ≤ +5 % | Đạt: 60 s +0,3 %; 30 s chậm 25 %; 15 s chậm gần 4 lần |
| SU8 | Hồi cá sau phá, có S1 (thay "B1, S1 tắt" của v1) | Số cá trong 7 m sau 380–480 s ≥ 0,7 lần lúc đầu, cùng mức với hồ | Đạt: 0,73 (hồ 0,74) |
| SU9 | Buổi 60 phút mọi giờ (D3) | Chênh ≤ 10 % | — |
| SU10 | Đông người: hai người cùng vực; bốn người bốn vực | 1,1–1,8 lần; ≤ 1,1 lần; đuôi > 180 s ≤ 10 % | — |
| SU11 | Kẻ phá ném mỗi 2 s, mồi không đủ tuổi: ở đầu vực và cạnh tán | Lượt không cắn trong 600 s ≤ 2 %; trung vị ≤ 1,8 lần | Đầu vực: 0 %, 1,6 lần (hồ 0 %, 1,7 lần) |
| SU12 | Tick fight có cá trong nước, **theo loài của suối** | ≥ 99 % mỗi loài | Rô phi 100 %. Chép 47–97 % theo bề rộng và kiểu kéo: hỏng |
| SU13 | Không lộ | `FloatX/Z` trùng tới tick dừng; không G1 nhánh phao trước dừng | — |
| SU14 | Tick server, 4 người | Trong ngân sách | — |
| SU15 | Khoảng cách nhỏ nhất giữa hai phao dừng cùng vực, bốn bot | Báo cáo | — |
| SU-V | `contrast-shots` (mục 4.5) | ≥ 20 px, mọi điều kiện, không miễn tối | — |

### 10.3. Playtest PS

- **Cỡ mẫu:** ≥ 8 người. Với 5 người, mọi câu hỏi chỉ được coi là định tính.
- **Cách chạy:** sau buổi ba loài, 25–30 phút trên suối sau khi đã câu ở hồ, không giải thích trước. **Chỉ số chính là log**; câu hỏi chỉ là phụ.

| # | Đo | Đạt | Vùng xám | Hỏng |
|---|---|---|---|---|
| PS1 (log) | Phút 10–25: phần lượt câu kết thúc dưới tán, trong số lượt sau lần "vướng cành" đầu tiên | ≥ 50 % người có ≥ 1 lượt thả tới tán trước phút 15, và ≥ 40 % số lượt dừng dưới tán | 25–50 % người: thêm 10 phút rồi đo lại một lần | < 25 % người |
| PS2 | "Làm sao vào được dưới tán?" | ≥ 70 % nói "thả trôi theo dòng" | 40–70 %: xét cùng PS1 | < 40 % |
| PS3 (log) | Giật khi phao đang trôi, sau phút 5 | Trung bình ≤ 0,5 lần/người | 0,5–1 | > 1 |
| PS4 | "Suối khác hồ ở đâu?" | ≥ 70 % nói về dòng nước hay tầm với | 50–70 % | < 50 % |
| PS5 | Chờ chán (1–5) | Trung vị suối ≤ hồ | Suối hơn hồ 0,5 | Hơn ≥ 1 |
| PS6 | Chọn khu vực tự do 15 phút | Mỗi khu vực ≥ 30 % | 20–30 % | < 20 % |
| PS7 | Cảm giác đoạn trôi | ≥ 60 % tích cực | 40–60 % | < 40 %: làm "hãm phao" hoặc rút ngắn làn |
| PS8 | Bực khi ném chính xác (4–5 trên thang 5) | ≤ 25 % | 25–40 % | > 40 % |
| PS9 | Bài nghe: mỗi người 20 lượt ở hồ và 20 lượt cạnh ghềnh, đoán có cắn | Chênh ≤ 15 điểm | 15–25 | > 25 |

**Luật vùng xám:**

- Hai chỉ số chính (PS1, PS3) ở vùng xám thì chạy thêm một buổi nhỏ sau khi chỉnh.
- Bất kỳ chỉ số nào hỏng hai lần thì áp mục 12.

---

## 11. Phụ thuộc, phiên bản nhỏ nhất và thứ tự

### Phụ thuộc

| Thứ | Trạng thái |
|---|---|
| Hạ tầng Bước 0 (kênh, vùng, `?zone=`, chỗ ngồi) | Có |
| Sông Bước 1 | Không bắt buộc về logic, nhưng làm sau sông thì rẻ hơn 5,5–7 ngày (mục 8). Khuyến nghị: sau |
| Playtest ba loài | Trước (tín hiệu phao, fight) |
| Playtest fight và cân bằng lại fight | Trước nhánh (b), và trước khi chốt SU12 cho mọi nhánh |
| Quyết định fight nước hẹp | Chung với sông. `/decision` |
| Quyết định loài suối | `/content-design` + `/decision` (nhánh c2) |
| Lỗi lực ném FPS | Trước S1 |
| T12d/R4 | Không còn cần (SU7 đạt trên v2) |
| Câu hỏi mở 16.1 | Không giải quyết câu nào; không phụ thuộc |

### Phiên bản nhỏ nhất (khoảng 80 % giá trị khi đã mở lại)

Giá trị nằm ở ba thứ:

- nước chảy/lặng nhìn là biết;
- chỗ chỉ thả trôi mới tới (tán);
- đầu vực.

**S1 gồm:**

- một khe, ba vực, hai tán;
- W1–W8;
- nhánh loài đã chọn;
- graybox;
- SU0–SU15, SU-V;
- chỉ qua fixture.

**Ngoài S1:** hãm phao, câu đáy ở suối, khe cong, đá đứng được, asset hoàn thiện.

### Thứ tự

1. Người dùng quyết **hoãn** (khuyến nghị) và ghi backlog với điều kiện mở lại. Nếu không hoãn thì chạy nhánh (c1) như một thăm dò.
2. Khi điều kiện mở lại đã đủ: chạy phần còn lại của S0 (mục 10.1) với nhánh loài đã chọn. Hỏng thì dừng.
3. `game-architect` trả lời năm câu hỏi ở mục 4.3.
4. Server: dữ liệu, rồi W1–W8, rồi SU0, SU1.
5. Client, dùng lại phần của sông.
6. Chạy các bài SU, rồi review đối kháng.
7. Chạy PS. Đạt thì làm S2 và đưa vào `zones.json` thật.

---

## 12. Rủi ro lớn nhất và khi nào bỏ

- **Rủi ro lớn nhất bây giờ là fight ở nước hẹp.**
  - Đã đo: với mô hình fight hiện tại, chép không ở được trong khe 12–20 m.
  - Suối hoặc phải đợi một thay đổi simulation chưa ai thiết kế, hoặc phải có loài riêng.
  - Đây là lý do chính để hoãn.
- **Rủi ro thứ hai là khả năng nhận ra.**
  - v1 đặt cược vào "ném thẳng làm cá chạy", nhưng tín hiệu đó yếu: G5 chỉ hiện ở 35–55 % lượt ném thẳng vào vực chép, ngay cả trên hình học v1 có tới 27–39 % cú cắn đầu ở vực chép là rô phi, và ở vực rô phi ném thẳng lại là đúng.
  - v2 đổi sang "vướng cành", một lời dạy rõ ràng, không cần thống kê. Nhưng chưa có người thật nào thử.

**Bỏ ý tưởng nếu:**

1. S0 (phần còn lại) cho tán **< 1,3 lần** chỗ ném được tốt nhất, mà muốn đạt thì phải đổi dữ liệu loài dùng chung với hồ.
2. **SU12 < 99 %** với mọi loài khả dĩ, và (b) bị từ chối.
3. **SU7 hoặc SU11 hỏng** ở hình học cuối (hiện đạt), mà muốn đạt thì phải đổi luật Fish AI.
4. **PS1 hoặc PS2 hỏng hai lần.** Người chơi không phát hiện thả trôi, nên suối chỉ còn là hồ nhỏ có nước chảy để nhìn.
5. **PS4 hỏng hai lần.**
6. Lỗi lực ném FPS không sửa được trong Phase 6.

## 13. Đề xuất ghi backlog

Không sửa repo; agent chính hoặc người dùng ghi.

| Tên | Loại | Phụ thuộc |
|---|---|---|
| **Khu vực suối (`stream_pools_01`) v2, hoãn** | Khu vực | Playtest fight; quyết định fight nước hẹp; loài suối; sau sông Bước 1 |
| **Fight ở nước hẹp: cá vượt bờ xa** | Simulation | Đo 2026-12-12: chép ở 28 m (sông) 0–71 % trận có lúc ra sau bờ, ở 12–20 m 21–91 %. Thêm một bài đo như SU12 vào R13 của sông Bước 1 |
| Loài suối nhỏ, fight ngắn (cá chát/cá sỉnh) | Loài cá | `/content-design`, `/decision` |
| Bot luôn thả trúng làn khó (lực ném client gửi) | Nợ bot | PLAN 12.4 |
| Suối: hãm phao; câu đáy ở suối; khe cong | Cơ chế | Sau PS |

## 14. Cách tái lập số đo v2

Mọi file nằm trong `/tmp/claude-1000/s/539459523033/scratchpad/v2/`. Chạy từ `services/server`, kèm `-overlay <file>`:

| Bài | Overlay | Test | Package |
|---|---|---|---|
| Fight trong khe | `overlay.json` | `TestZZV2FightWidth` | `./internal/fishing` (dùng helper của reviewer) |
| Hồi cá, phá | `overlay2.json` | `TestZZV2PoolRefill` | `./internal/fish` |
| Ém tiếng | `overlay3.json` | `TestZZV2Stealth` | `./internal/fish` |
| Ném lại | `overlay4.json` | `TestZZV2Recast` | `./internal/fish` |

- Fixture tạm: `gd/fixtures/stream-v2.patch.json` (chỉ hình học và vùng; chưa có tán, vì loader chưa có `flow`/`noCast`).
- Dữ liệu: `gd/data` (bản sao `packages/game-data/data`).

---

## Bảng "đã sửa gì" (v1 → v2)

| Phát hiện | Mức | v2 |
|---|---|---|
| Vực là quần thể đóng: P3 lấy cá trên chu vi 14 m, rơi vào ghềnh (0,02–0,03) hoặc bờ; chép sau phá chỉ hồi về 0,12; 3,7 % / 40 % lượt chết; SU7 hỏng vì cấu trúc | BLOCKER | Hình học mới: khe rộng 14 m, vực dài 28 m, điểm dừng ở đầu vực, ghềnh có mật độ "cá đi qua" (chép 0,8). Đo: hồi 0,73 (hồ 0,74), 0 % lượt chết, phá 1,6 lần (hồ 1,7), ném lại sau 60 s +0,3 %. SU8 đổi thành bài hồi cá có S1. **Hệ quả:** ém tiếng chỉ còn 1,10 lần, nên lõi được viết lại |
| 1. Phao dừng ở đầu vực cách bọt 1,5 m; SU3 so với đối chứng dễ; bọt lọt ROI; phao trùng nhau; phễu thành công thức | MAJOR | Đầu vực thành chỗ đích có chủ đích. `settleInM` 3 m. SU3 so với ném thẳng **tốt nhất**, tính từ lúc thả nút, đo được 1,10, nên bỏ ém tiếng khỏi lõi. Bỏ phễu (`vn = 0`), mỗi người giữ làn. Phao đối thủ mờ trong inset; SU15. Lõi mới là tầm với dưới tán |
| 2. Khó nhận ra "ném thẳng làm cá chạy" (G5 45 %, loài lẫn, bài học ngược ở vực rô phi); gợi ý sổ cá lộ lời giải | MAJOR | Ém tiếng thành gia vị (SU4 chỉ báo cáo; số v2 55/35/15–23 %). Bài học chính là "vướng cành", rõ ràng. Gợi ý sổ cá chỉ nói chỗ; kit PS ghi việc mở sổ. Mục 12 nói thẳng rủi ro này |
| 3. Giữ CASTING làm hỏng cue chạm nước, Retrieve, Strike, inset; đổi hợp đồng protocol | MAJOR | Trôi trong **WAITING** như sông D1. Mồi vào Pond khi phao dừng (`syncBait` theo "mồi sẵn sàng"). Không cắn được khi Pond chưa có mồi. Năm câu hỏi cho `game-architect` (mục 4.3) |
| 4. Dữ liệu vi phạm SU1 (21,15 s > 20; 43 điểm chạm W4) | MAJOR | Bỏ kéo ngang, nên đường trôi một chiều và tính được bằng công thức đóng. Bỏ làn mép dài và đá trong ô chảy. Luật: ô không chạm cuối kênh, không giao khối rắn, nước lặng ≥ `settleInM` sau mỗi lối ra, kiểm theo tick ở Go. Tệ nhất 14,2 s ≤ 17 |
| 5. W7 cho trận bắt đầu tới khoảng 40 m; đứt vì hết cuộn 9–24 % | MAJOR | `lineLimitM` 16 và W4 ("hết dây"); luật `lineLimitM ≤ castDistanceM[1] ≤ 25` |
| 6. Fight một chiều trong khe 12 m, SU12 gần như chắc hỏng | MAJOR | Đo bằng Go: chép 21–91 % trận ra ngoài ở 12–20 m; rô phi 0 %. Bác kẹp hình. Ba nhánh loài (mục 5). **Lý do chính để hoãn.** Phát hiện chéo cho sông (28 m: 0–71 %) |
| 7. Chi phí thiếu (`contrast-shots`, vật liệu nước, cue, kẹp, kit PS); khoản "bớt cho sông" phồng | MAJOR | Ước lại: 19–26 ngày nếu trước sông, 13,5–19 nếu sau; thêm các khoản còn thiếu; bỏ khoản "bớt cho sông" và đảo chiều dùng lại |
| 8. Thiếu bước S0 đo trước | MAJOR | Thêm S0 làm cổng trước mọi code (mục 10.1). Phần lớn đã chạy ở v2; nhánh song song cũng phải chờ S0 |
| 9. Tiêu chí PS và tiêu chí bỏ có vùng xám, mẫu 5 người, PS5 và PS9 thiếu ngưỡng hoặc số lượt; mục 12 thiếu SU7, SU11, SU12 | MAJOR | Log là chỉ số chính. ≥ 8 người, hoặc coi là định tính. Bảng đạt / vùng xám / hỏng kèm luật vùng xám. PS5 có ngưỡng; PS9 20 + 20 lượt. Mục 12 có SU7, SU11, SU12 |
| W7 tính lại `yaw`/`distanceM` làm lệch bit khi không trôi | MINOR | W7 chỉ chạy khi thật có quãng trôi |
| S1 xét ở điểm chạm nước nhưng vào lúc phao dừng (trễ) | MINOR | Rơi vào nước lặng thì S1 ngay lúc rơi; rơi vào nước chảy thì không có S1 |
| §7 nói phần chồng P8 nằm ở ghềnh (sai) | MINOR | Sửa: hai điểm dừng đầu vực cách 36 m, đĩa không chồng; nêu rõ trường hợp hai người cùng vực |
| Vực giữa: rô phi 83–88 %, chờ 15,5–18 s, lệch mục tiêu | MINOR | Mục tiêu SU5 cho vực rô phi sửa thành ≥ 75 %; mật độ rô phi đầu vực 2 hạ từ 1,6 xuống 1,1 (đo cũ 26,4 s từ lúc thả với 1,6), sẽ đo lại |
| Lực ném do client gửi: nợ bot lớn hơn ở suối | MINOR | Ghi ở mục 9 và backlog |
| Phần đứng vững: quãng trôi chỉ ở server, hàm thuần, không RNG; SU13; tách té nước giữ hồ từng bit; độ chính xác ném; đoạn trôi đúng làn ngắn; không vượt phạm vi | — | Giữ |
| Kết luận v1 "làm suối trước sông" | — | **Đảo lại:** hoãn; nếu làm thì sau sông Bước 1 và sau quyết định fight nước hẹp |
