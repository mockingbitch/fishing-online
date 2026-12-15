# Ghềnh đá ven biển theo con nước (`sea_rocks_01`), v1 — HOÃN

**Trạng thái: hoãn (2026-12-14), sau một vòng review đối kháng với hai người.** Không có BLOCKER; lõi đứng được trên bài đo, khác với suối. Nhưng có nhiều MAJOR đã xác nhận, và cả người thiết kế lẫn hai người phản biện đều đề nghị hoãn. Các MAJOR được ghi lại dưới đây, không sửa vào bản v1, vì sửa bây giờ là làm trên dữ liệu fight và tín hiệu chưa qua playtest. Mã đo và fixture `sea-probe` nằm trong scratchpad của phiên (`sea/`, `searevA/`, `revB-sea/`), có thể đã bị dọn; mục 14 có cách sinh lại.

## Review đối kháng 2026-12-14

| Phát hiện | Mức | Phán quyết | Hành động |
|---|---|---|---|
| Theo con nước không được thêm cá, chỉ đổi cá đối lấy chẽm. Đo lại 24 seed: theo con nước 0,741 cá/phút, ném cố định `n` 6 được 0,726, `n` 8,5 được 0,724; chẽm 1,45 lần. Sau khi sửa SE3 bằng dữ liệu, ném cố định `n` 8,5 còn nhiều cá hơn (0,761 so với 0,753). Giá trị của lõi nằm hết ở việc người chơi muốn chẽm, mà đề xuất không cho lý do săn chẽm sau con đầu tiên (không có `trophy_*`) | MAJOR | Xác nhận (đo lại) | Khi mở lại: SE1 báo cả tổng cá mỗi phút; thêm dấu mốc Cúp chẽm; PB hỏi sở thích loài |
| Khoảnh khắc của chẽm ("nhảy lắc đầu sát bờ") chỉ có ở 9 % trận khi móc ở `n` 22 (nước ròng và nước xuống, nửa ngày); ở `n` 3,5–8,5 thì 100 %. Trung vị số cú nhảy ở xa bằng chép | MAJOR | Xác nhận theo cơ chế TELL + bolt 9 m (số của reviewer, 150 trận mỗi ô) | Khi mở lại: mục tiêu tần suất khoảnh khắc theo chỗ câu (ví dụ ≥ 70 %) |
| "Miệng mềm" của cá đối không mềm hơn rô phi: ngừng thu 2 s thì rô phi tuột 27–44 %, cá đối 0–10 %. Tuột lưỡi là thời gian lực căng < 2 N, mà cá đối không lao về phía người câu nên dây ít chùng | MAJOR | Xác nhận theo `fight.go` (số của reviewer) | Bỏ tuyên bố trong v1; muốn có thì cần hành vi `toward: true` hoặc cơ chế khác |
| Hai loài là ghép từ loài đã có: chẽm = fight chép + lắc đầu cá lóc + phao `plunge` gần y hệt cá lóc (`snakehead.md`: "riêng tiếng bụp đã đủ để nhận ra cá lóc"); cá đối = rô phi chậm hơn. PB5 (đoán đối hay chẽm) không phát hiện được | MAJOR | Xác nhận | Cần người dùng chốt: luật "khác các loài còn lại" tính trong khu vực hay toàn game. Thêm bài đoán loài toàn game; cân nhắc `yank` ngay ở bản nhỏ nhất. PLAN.md mục 16 dòng "Cá lóc" cấm loài khác chìm quá ngưỡng "bụp", nên dùng `plunge` cho chẽm cần `/decision` |
| Con nước khóa với ngày nên về cơ chế là P7 theo buổi; người chơi học "chạng vạng thì ném sát chân đá" rồi đọc giờ qua bầu trời, bọt thành thừa | MAJOR | Xác nhận | Khi mở lại: cân nhắc nhánh (b), con nước trôi so với ngày (+1 ngày, thêm một message) |
| PB1 và PB2 đạt với người không bao giờ đổi tầm ném (luôn ném xa nhất: PB1 2,06, PB2 56 s); buổi PB chạy ngày 20 phút, lõi yếu hơn (chậm 120 s: 1,22–1,26) mà ngưỡng không chỉnh | MAJOR | Xác nhận (số của reviewer) | Khi mở lại: so PB với mô hình rỗng; PB2 tính mọi lần dời; chạy PB với ngày thật hoặc ghi rõ độ lệch |
| SE3 đo trên fixture có cá khế (16–34 % cú cắn ở chỗ xa lúc nước lớn, không phải "khoảng 1 %"). Bỏ cá khế: ≤ 180 s còn 54–62 % ở `n` 19,5–23 lúc nước lớn, và 77 % ở `n` 23 lúc nước lên (không được báo) | MAJOR | Xác nhận (hai reviewer đo độc lập) | Sửa được bằng dữ liệu cá đối (hai reviewer: 92–98 %, lõi 1,56–1,57); đo lại khi mở |
| SE10 thực ra hỏng: ném lại mỗi 30 s cho chẽm thêm 5,5 % (288 seed) và 5,6–7,5 % qua năm bộ seed; thu cần khi thấy tín hiệu cá đối (đúng điều PB5 mong) thêm 7–10 %; bot không chậm hơn người 1,22 lần | MAJOR | Xác nhận (số của reviewer) | Đưa vào quyết định T12d/R4; thêm chính sách "thu khi thấy loài không muốn" |
| Bản nhỏ nhất vẫn gồm sóng lừng, rủi ro đọc được lớn nhất mà lõi không cần. Bản rẻ hơn: thử client bọt và mực nước trên `flat-channel` với loài sẵn có (ước 4–6 ngày) trước mọi việc server | MAJOR | Xác nhận | Điều kiện mở lại (5) |
| Đề xuất nới luật `bottomBite` | MINOR | **Bác bỏ:** loader chỉ đòi `bottomBite` khi khu vực có câu đáy (`gamedata.go:261-266`, `validate.mjs`); fixture bỏ mọi `bottomBite` vẫn nạp được | Bỏ khỏi chi phí và backlog |
| Fight lên cạn chỉ 0 % khi ném vuông góc; gộp mọi góc \|yaw\| ≤ 1 rad thì chẽm 24 %, cá đối 12 %; đứng lùi 8 m, chính sách thả dây, đoạn đứng im 26,8 s | MINOR | Xác nhận (số của reviewer) | Báo số gộp khi mở lại |
| Đông người lúc nước lớn (dồn vào chân đá): 8 người cách 4,5 m trung vị 1,89 lần một mình; cách 2,5 m, chờ quá 180 s 9–20 % | MINOR | Ghi lại | SE5 báo theo từng pha |
| Thiếu luật "mỗi pha ≥ 2 × `fishBlendS`"; bọt trượt qua rãnh `gutter` khi chuyển pha; animation nhảy theo loài cần biết loài trong lúc fight (protocol chưa có); enum `kind` đã có `sea`; sóng chỉ làm khó người, bot đọc `float_dy` sạch; ước chi phí thiếu hạng mục (cá lóc V1 một mình đã khoảng 14 ngày) | MINOR | Ghi lại | Xử lý khi mở lại |

**Phần đứng vững:** tỉ số chẽm 1,45–1,58 tái lập được và bền với các núm (bỏ cá khế, ngày 2 400 s, bán kính để ý 5,5–6 m); không có tầm ném cố định nào ngang người theo con nước về chẽm, tức không lặp lỗi của suối; phiên 60 phút ở mọi giờ lệch ±2–3 %; không vi phạm bất biến kiến trúc, "không đổi protocol" đứng được vì client đã suy ra buổi từ `WorldClock` và dữ liệu chung; tài khoản phụ không kéo được cá theo con nước; `Pond.Step` 8 mồi 19 µs/bước.

**Điều kiện mở lại:** (1) có kết quả buổi playtest ba loài, gồm đoán loài toàn game; (2) có playtest fight và đã cân bằng lại fight; (3) đã chọn `plunge` hay `yank` cho chẽm, kèm `/decision` cho câu "không loài nào khác chìm quá ngưỡng bụp"; (4) đã sửa lỗi lực ném phụ thuộc FPS; (5) thử client bọt và mực nước trên `flat-channel` cho thấy người chơi nhận ra con nước; (6) người chơi có lý do muốn chẽm (dấu mốc Cúp hoặc khác biệt rõ khi kéo). Khi mở lại, sửa các MAJOR trên rồi chạy lại toàn bộ S0.

---

Bản v1 nguyên văn bên dưới.


Loại: khu vực (kèm hai loài cá mới, chỉ phác ở mức cần để đo lõi)
Phạm vi: sau phát hành (người dùng chuyển khỏi Phase 6 ngày 2026-12-15, PLAN.md mục 16 dòng "Phạm vi Phase 6"); viết cho Phase 6 (PLAN.md mục 15 dòng "Sea fishing"; mục 2.2 dòng "Biển | Sóng, dòng chảy và loài cá biển | Sea Fishing")

- **Trạng thái:** đề xuất v1 (2026-12-14) do `game-designer` soạn. Chưa review đối kháng, chưa được người dùng duyệt. Tôi không sửa file nào trong repo.
- **Số liệu:**
  - Mọi giá trị cân bằng là `assumed`.
  - Số ghi **"đo"** là kết quả test Go thật chạy trên bản sao code ở HEAD `daa5b61`, với fixture tạm, bot giật hoàn hảo, chưa có playtest. Cách tái lập ở mục 14.
  - Số ghi **"tính"** là tính tay. Số ghi **"ước"** là phỏng đoán (chủ yếu chi phí).
  - Không số nào ở đây đã qua người chơi.

## 0. Kết luận trước

1. **Biển đáng làm khác hồ và sông ở một điểm đo được: con nước.** Nước lên xuống theo đồng hồ chung. Dải bọt sóng vỡ dời từ mép rạn vào chân đá rồi ra lại. Cá chẽm săn trong dải bọt. Người chơi đọc nước và bọt để chọn tầm ném. Không có dòng chảy, không có mồi trôi.
2. **Lõi này qua được bài đo sớm với luật Fish AI hiện có, khác với suối.**
   - Đo: số cá chẽm mỗi phút của người theo con nước gấp 1,53 lần người ném cố định ở tầm tốt nhất.
   - Nếu người chơi nhận ra con nước đổi chậm 120 s thì còn 1,41 lần; chậm 180 s còn 1,32 lần.
   - Không cần đổi P1–P8, không cần mồi di động, không phụ thuộc sông Bước 1.
3. **Fight không ra khỏi nước theo kiểu suối.** Bờ thẳng, nước một phía.
   - Đo: khi ném vuông góc từ mép đá, điểm thô của cá không lần nào lên cạn. Lùi 2–4 m thì gặp lại đúng trường hợp (a) của hồ (PLAN.md 16.1, "Cá vẽ ra đứng im ở bờ").
   - Đề xuất đặt điểm xuất hiện ở mép đá.
4. **Biển không có loài mới thì không đáng làm.** Chép hay trắm ở biển phá cảm giác. Bản "chỉ rô phi ở đầm nước lợ" quá nghèo. Bản tối thiểu cần hai loài: cá đối và cá chẽm. Cá khế (fight chạy dài) để sau, vì với bộ đồ mặc định nó đứt vì hết cuộn ở 76 % trận (đo).
5. **Khuyến nghị: hoãn**, giữ đề xuất này làm thiết kế sẵn sàng. Lý do (mục 12):
   - Hai loài mới phụ thuộc buổi playtest ba loài (đọc tín hiệu phao, cách vẽ cá ở bờ). Chúng cũng phụ thuộc buổi playtest fight và lần cân bằng lại fight còn nợ từ Phase 2.
   - Nếu chẽm dùng lại `plunge` thì còn phụ thuộc playtest cá lóc.
   - Phần client lớn và rủi ro đọc được chưa đo: sóng lừng, bọt, phao trong bọt.
   - Tổng khoảng 24–33 ngày người (ước), trong khi các khoản nợ playtest của Phase 2–5 còn treo.

## 1. Ba phương án

| | **A. Ghềnh đá theo con nước (chọn)** | B. Bãi cát ném xa vượt sóng | C. Cầu cảng thả đứng theo tầng nước |
|---|---|---|---|
| Người chơi thấy | Đứng trên phiến đá ướt. Biển mở tới chân trời, sóng lừng nâng phao lên xuống. Một dải bọt trắng chỗ sóng vỡ: lúc nước ròng ở ngoài mép rạn, nước lên thì dời vào, nước lớn thì vỗ ngay chân đá. Mực nước dâng lên ngập dần các tảng đá | Bãi cát dài, ba lớp sóng vỡ, giữa hai doi cát có một dải nước sẫm (rãnh). Cần cắm trên giá ba chân, ngọn gật theo từng con sóng | Đứng trên cầu gỗ giữa nước sâu, cột cầu đầy hà. Thả mồi thẳng xuống |
| Làm gì khác hồ | **Đọc con nước để chọn tầm ném**, theo dải bọt; giữ dây căng với cá đối miệng mềm | Ném thật xa tới rãnh, rồi chờ chuông | Chọn tầng nước (mặt, giữa, đáy) |
| Lõi nằm ở server | Mật độ cá đổi theo pha triều (P7 dùng lại) | Tầm ném 40–60 m, cuộn dây, khoảng cách fight | Trục độ sâu mới trong Fish AI, hình học đi được giữa nước |
| Nhận ra không cần tên hay số | Rõ: nước dâng, bọt dời, tiếng sóng gần lại | Rõ | Rất rõ |
| Kỹ thuật | Chỉ câu phao | Chỉ câu đáy | Kỹ thuật mới (thả đứng) |
| Giá | Vừa (mục 10) | Cao: tầm ném vượt 25 m phá inset và cổng đọc được, cần thiết bị mới (cần và máy ném xa); câu đáy thụ động, rủi ro "chờ chán" | Rất cao: kỹ thuật mới, trục độ sâu, va chạm cột cầu trong fight (fight biết vật cản, sau playtest fight) |
| Kết luận | **Chọn** | Bỏ khỏi Phase 6, ghi backlog | Bỏ khỏi Phase 6, ghi backlog |

**Lý do chọn A:**

- Sóng và thủy triều là thứ người chơi gắn với biển ngay khi mở link.
- A biến thủy triều thành một quyết định lặp lại, ném gần hay ném xa, dựa trên thứ nhìn thấy được.
- A dùng lại gần hết hệ thống:
  - hình học kênh của sông Bước 0, với một bờ rất xa;
  - cơ chế mật độ theo buổi (P7);
  - câu phao;
  - các kiểu tín hiệu phao có sẵn.
- A không cần mồi trôi, nên không chờ sông Bước 1.

**"Dòng chảy" trong mục 2.2 của PLAN.md:** bản này không làm. Dòng chảy ven bờ (phao trôi dọc bờ) là cùng hạ tầng với sông Bước 1, nên chỉ xét sau khi sông có kết quả playtest.

## 2. Trải nghiệm người chơi

Huy mở `…/?zone=sea_rocks_01` lúc gần trưa của ngày game. Anh đứng trên một phiến đá đen ướt, trước mặt là biển mở tới chân trời. Sóng lừng chậm rãi nâng cả mặt nước lên rồi hạ xuống. Tiếng sóng ầm ì từ xa. Cách bờ chừng hai mươi mét có một vệt bọt trắng chạy dọc bờ, chỗ sóng gặp mép rạn thì vỡ. Mấy tảng đá gần chân đứng nhô cao, rêu khô.

Huy ném gần, ngay trước mặt. Phao nhấp nhô theo sóng, nhưng trong khung zoom thì phao đứng yên so với mặt nước quanh nó. Chừng nửa phút sau phao nhích xuống một chút, rồi lại một chút, đều như nhịp thở, rồi chìm hẳn. Anh giật: một con cá đối nhỏ quẫy nhanh. Anh nới tay để nghỉ thì dây chùng và cá tuột mất.

Huy ném lại, lần này ra tới dải bọt. Phao lẫn trong bọt trắng. Bỗng phao mất hút, chừng một giây sau trồi lên rồi lao đi. Anh giật: cá chẽm. Khi bị kéo gần bờ nó nhảy khỏi mặt nước lắc đầu. Huy nhả hãm kịp và giữ được.

Hai mươi phút sau, Huy để ý tiếng sóng gần hơn hẳn. Nước đã ngập nửa tảng đá trước mặt, và dải bọt đã dời vào chỉ còn cách bờ chừng mười mét. Anh tiếp tục ném chỗ cũ ngoài xa nhưng chỉ còn cá đối, có lúc chờ rất lâu. Anh thu ngắn tầm ném vào chỗ bọt mới và chẽm lại cắn. Lúc chạng vạng sóng vỗ ngay chân đá. Mấy người câu cạnh anh đều ném sát chân đá, phao chỉ cách bờ vài mét.

## 3. Điểm khác biệt

**Khu vực:**

| Thứ người chơi nhận ra | Vì sao không cần tên hay số |
|---|---|
| Biển mở, sóng lừng nâng mọi thứ lên xuống, tiếng sóng | Nhìn và nghe ngay khi vào |
| **Nước lên xuống.** Mực nước trên đá đổi, dải bọt dời vào rồi ra, tiếng sóng gần lại hay xa ra | Thấy trên thế giới; không có đồng hồ thủy triều trên HUD |
| **Chẽm theo bọt.** Ném vào bọt thì có chẽm; ném chỗ bọt đã rời đi thì toàn cá đối | Loài cắn đổi theo |
| Cả phòng cùng một con nước | Đồng hồ chung. Lúc nước lớn, mọi người cùng dồn vào ném sát chân đá: một "sự kiện chung" như chạng vạng ở hồ |

**Hai loài** (mỗi loài một tín hiệu phao, một khoảnh khắc, một kiểu fight):

| Loài | Tín hiệu phao | Khoảnh khắc đặc trưng | Fight |
|---|---|---|---|
| **Cá đối** (`flathead_mullet`) | Nhích nhẹ, chậm và đều: 4–8 lần, mỗi lần cách 0,7–1,2 s, sâu 2,5–4 cm, rồi chìm 10 cm. Rô phi ở hồ nhấp nhanh hơn hai lần | **Miệng mềm:** để dây chùng quá 1 s là tuột | Ngắn và nhanh: lao ngắn đổi hướng. Đo: trung vị 16 s, bằng khoảng 1,5 lần rô phi |
| **Cá chẽm** (`barramundi`) | Phao mất hút trong bọt, nằm dưới 0,6–0,9 s, trồi lên rồi lao đi; cửa sổ mở lúc trồi. Dùng lại kiểu `plunge` (mục 4.3) | **Nhảy lắc đầu sát bờ:** trong 9 m, trước mỗi cú bùng nổ cá vọt khỏi nước lắc đầu 0,6 s (pha TELL có sẵn); không nới hãm thì dây căng vọt | Dài và nặng, ngang chép: đo trung vị 62 s, chép ở hồ cũng 62 s. Khác chép ở các cú nhảy và nhịp lắc |

**So với hồ và sông:**

- Hồ: chỗ cá đứng yên, chỉ đổi theo buổi.
- Sông: phao trôi, "khựng" giữa dòng.
- Biển: chỗ cá dời theo con nước nhìn thấy được, và phao trong khung zoom cưỡi trên sóng lừng.

## 4. Cơ chế

### 4.1. Hình học (dùng lại sông Bước 0)

- Một kênh thẳng (`world.channel`) rộng 120 m. Bờ "xa" nằm ngoài mọi tầm ném và mọi trận fight; client vẽ biển kéo tới chân trời.
- Người đứng trên phiến đá `walkNM [-10, -0.5]`.
- **Điểm xuất hiện ở mép đá (`n = -0.5`):** đo cho thấy ném vuông góc từ đó thì cá không lần nào ra khỏi nước (mục 9.3).
- `castDistanceM [4, 25]`, như hồ:
  - người theo con nước ném xa nhất tới `n = 22`, tức 22,5 m từ mép đá;
  - không cần tầm ném mới, không đụng inset hay đọc phao ở khoảng cách mới.
- Habitat là các dải `strip` theo `n`, tính từ chân đá:

| Vùng | `n` (m) | Đọc thế nào |
|---|---|---|
| `wash` | 0–5 | Chân đá, sóng vỗ lúc nước lớn |
| `flat` | 5–12 | Bãi rạn, bọt lúc nước lên |
| `gutter` | 12–18 | Rãnh giữa, không bao giờ có bọt; ít chẽm |
| `edge` | 18–26 | Mép rạn, bọt lúc nước ròng và nước xuống |
| `deep` | 26–120 | Nước sâu ngoài rạn |

**Vì sao có `gutter`:** đo với ba dải liền nhau thì người ném cố định ở ranh `flat`/`edge` vẫn hứng được chẽm của hai pha, và lợi thế theo con nước chỉ còn 1,31–1,40 lần (mục 9.1). Khoảng trống 6 m giữa hai dải đẩy lợi thế lên 1,53 lần.

### 4.2. Con nước (server quyết định)

**Pha triều là bảng buổi riêng của khu vực trên cùng đồng hồ ngày.** Mỗi ngày game có một con nước. Mỗi pha ứng với một bộ mật độ, và pha đổi bằng blend của P7 như buổi đổi ở hồ.

| Pha | `startFrac` | Trùng với buổi | Bọt ở | Chẽm ở |
|---|---|---|---|---|
| `low` (nước ròng) | 0,00 | Bình minh, đầu ngày | `edge` | `edge` |
| `flood` (nước lên) | 0,25 | Giữa ngày | `flat` | `flat` |
| `high` (nước lớn) | 0,50 | Chiều, chạng vạng | `wash` | `wash` |
| `ebb` (nước xuống) | 0,75 | Ban đêm | `edge` | `edge` |

- **Server:** pond của khu vực dùng `zones[].fishPeriods` thay cho `worldClock.periods` khi khu vực có khóa này. Luật P1–P8, B, S, G không đổi một dòng.
- **Client:** suy ra pha triều từ `WorldClock` đang có và dữ liệu khu vực. Không đổi protocol, vì chu kỳ triều bằng đúng độ dài ngày. Client vẽ:
  - mực nước trên đá (`levelM`, nội suy liên tục);
  - vị trí dải bọt (`foamNM` của pha, dời trong đúng `blendS` như mật độ);
  - tiếng sóng theo khoảng cách tới dải bọt.

  Vị trí bọt là thông tin công khai, giống cung sậy ở hồ. Nó không lộ gì về cá thể hay cú cắn.
- **Cá ở biển không theo buổi ngày/đêm trong v1**, chỉ theo con nước. Chỉ một trục đổi thì D3 dễ giữ và người chơi chỉ phải học một quy luật.
  - Vì con nước gắn với ngày nên "nước lớn lúc chạng vạng" luôn đúng. Lore này khớp với thực tế: chẽm ăn mạnh lúc chiều tối nước lớn.

**Nhánh phụ thuộc người dùng:**

| Nhánh | Mô tả | Cái giá |
|---|---|---|
| (a) Chọn | Một con nước mỗi ngày game, khóa với ngày | Không đổi protocol |
| (b) | Con nước trôi so với ngày, ví dụ 2 480 s (đo dùng số này) | Thêm `TideClock` vào protocol, +1 ngày (ước); kết quả đo gần như không đổi vì chu kỳ chỉ lệch 3 % |
| (c) | Hai con nước mỗi ngày (1 200 s), thật hơn | Đo với chu kỳ 1 240 s: chậm 120 s thì lợi thế còn 1,14 lần, tức người chơi phải để ý quá sát. Không chọn |

### 4.3. Tín hiệu và sóng lừng

**Tín hiệu phao: chỉ dữ liệu, không thêm kiểu mới.**

- Cá đối dùng `nibble`, chẽm dùng `plunge`. Trong một khu vực hai kiểu này khác hẳn nhau.
- Cái giá: người đã biết cá lóc ở hồ sẽ thấy chẽm "giống cá lóc" ở phao.
- Nếu người dùng muốn mỗi loài một kiểu phao riêng trên toàn game, thêm kiểu `yank` (phao bị giật ngang và chìm, cửa sổ mở ngay), +3–4 ngày (ước, theo phần `plunge` của cá lóc).
- Quyết định này nên chờ phần playtest cá lóc: "chờ phao nổi lại" có vui không.

**Sóng lừng chỉ là lớp hiển thị.**

- `FloatDy/Dx/Tilt` của server không chứa sóng.
- Client cộng độ cao sóng (hàm thuần của thời gian, vị trí và `sea.swell` của khu vực) vào phao, dây, nước và camera.
- Camera zoom phao bám độ cao mặt nước tại phao. Trong khung zoom phao đứng yên so với mặt nước quanh nó; chân trời và mặt biển xa mới bập bềnh.
- Cue âm (`plip`, `bụp`) vẫn tính từ tín hiệu của server, không từ tổng có sóng.
- Lý do (tính): nhích của cá đối 2,5–4 cm, sóng lừng cao 0,35 m. Nếu sóng nằm trong tín hiệu hoặc khung zoom không bám mặt nước thì tỉ số chỉ 0,07–0,11, không đọc được. Đây là tính tay, chưa đo trên ảnh (mục 9.6).
- Sóng không theo thời tiết trong v1, vì thời tiết v1 chỉ để nhìn và nghe. Sóng to khi mưa là đổi độ khó đọc, cần quyết định riêng.

**Không có câu đáy ở biển v1** (`methods: ["float"]`):

- Câu đá thật cũng là câu phao.
- Nhờ vậy mỗi loài chỉ cần tín hiệu phao.
- Loader hiện bắt mọi loài có `bottomBite` riêng và khớp cửa sổ, kể cả loài không ở khu vực nào có câu đáy (đo: fixture bị từ chối). Đề xuất nới luật: chỉ bắt khi loài nằm trong một khu vực có `bottom`. Công 0,5 ngày, Go và JS.

### 4.4. Fight

- Mô hình không đổi; mỗi loài chỉ là dữ liệu.
- Chẽm dùng pha `TELL` có sẵn (như trắm) với `boltDistanceM` 9. Client vẽ TELL của chẽm thành cú nhảy lắc đầu, là animation riêng theo loài.
- Cá đối có `hookHoldS` 1,0 (rô phi 1,8). Đây là "miệng mềm" người chơi cảm nhận được (đo ở mục 9.4).
- Chiếu vị trí cá về nước (PLAN.md 16, "Fight ở nước hẹp") áp như mọi khu vực.

### 4.5. Phân quyền

| Bên | Việc |
|---|---|
| Server quyết định | Pha triều theo đồng hồ; mật độ; cú cắn; cửa sổ; fight; kết quả |
| Client gửi | Như hiện nay: hướng, lực, `method` (luôn là `float`), `bait_id` rỗng |
| Client vẽ | Mực nước, bọt, sóng lừng, tiếng sóng, cú nhảy của chẽm. Tất cả suy ra từ đồng hồ và dữ liệu |

### 4.6. Việc làm trong lúc chờ

- Nhìn dải bọt và mực nước để đoán bao giờ phải dời tầm ném.
- Nhìn vòng xoáy (`swirl`) của chẽm và lăn tăn (`dimples`) của đàn đối.
- Đi dọc phiến đá tránh chỗ đông.

## 5. Dữ liệu cấu hình nháp

Dữ liệu chỉ ở fixture `sea-rocks.patch.json` cho tới khi qua playtest, theo tiền lệ cá lóc. Mọi số `assumed`.

**Khu vực:**

```json
{
  "id": "sea_rocks_01", "nameVi": "Ghềnh đá ven biển", "kind": "sea_shore", "inMvp": false, "maxPlayers": 8,
  "methods": ["float"], "species": ["flathead_mullet", "barramundi"], "castDistanceM": [4, 25],
  "world": {
    "channel": { "originX": -100, "originZ": 10, "lengthM": 200, "widthM": 120 },
    "walkNM": [-10, -0.5], "solids": [],
    "spawnPoints": [ { "x": -77, "z": 9.5, "yaw": 0 }, { "x": -55, "z": 9.5, "yaw": 0 }, { "x": -33, "z": 9.5, "yaw": 0 }, { "x": -11, "z": 9.5, "yaw": 0 },
                     { "x": 11, "z": 9.5, "yaw": 0 }, { "x": 33, "z": 9.5, "yaw": 0 }, { "x": 55, "z": 9.5, "yaw": 0 }, { "x": 77, "z": 9.5, "yaw": 0 } ]
  },
  "movement": { "walkSpeedMs": 1.4, "runSpeedMs": 3.0 },
  "fishPeriods": [
    { "id": "low",   "nameVi": "Nước ròng",  "startFrac": 0.0,  "fish": "base",  "foamNM": [18, 26], "levelM": -0.8 },
    { "id": "flood", "nameVi": "Nước lên",   "startFrac": 0.25, "fish": "flood", "foamNM": [5, 12],  "levelM": 0.0 },
    { "id": "high",  "nameVi": "Nước lớn",   "startFrac": 0.5,  "fish": "high",  "foamNM": [0, 5],   "levelM": 0.8 },
    { "id": "ebb",   "nameVi": "Nước xuống", "startFrac": 0.75, "fish": "ebb",   "foamNM": [18, 26], "levelM": 0.0 }
  ],
  "fishBlendS": 60,
  "sea": { "swell": { "heightM": 0.35, "periodS": 7, "fromDeg": 0 } },
  "journalHints": {
    "flathead_mullet": { "hintVi": "Đàn đối ăn quanh bãi rạn; giữ dây căng kẻo tuột", "hintEn": "Grazes over the reef flat; keep the line tight or it tears free", "region": "flat" },
    "barramundi": { "hintVi": "Săn trong bọt sóng; bọt dời theo con nước", "hintEn": "Hunts in the white water, which moves with the tide", "region": "edge", "periodHintVi": "Nước lớn lúc chiều thì vào sát chân đá" }
  },
  "habitats": { "regions": [
    { "id": "wash",   "nameVi": "Chân đá",    "strip": { "nM": [0, 5] },    "density": { "flathead_mullet": 0.2,  "barramundi": 0.0 },
      "densityAt": { "flood": { "flathead_mullet": 0.9, "barramundi": 0.1 },  "high": { "flathead_mullet": 1.0, "barramundi": 1.0 },  "ebb": { "flathead_mullet": 0.4, "barramundi": 0.0 } } },
    { "id": "flat",   "nameVi": "Bãi rạn",    "strip": { "nM": [5, 12] },   "density": { "flathead_mullet": 0.8,  "barramundi": 0.05 },
      "densityAt": { "flood": { "flathead_mullet": 0.9, "barramundi": 1.0 },  "high": { "flathead_mullet": 0.7, "barramundi": 0.15 }, "ebb": { "flathead_mullet": 0.9, "barramundi": 0.05 } } },
    { "id": "gutter", "nameVi": "Rãnh giữa",  "strip": { "nM": [12, 18] },  "density": { "flathead_mullet": 0.6,  "barramundi": 0.05 },
      "densityAt": { "flood": { "flathead_mullet": 0.2, "barramundi": 0.1 },  "high": { "flathead_mullet": 0.15, "barramundi": 0.02 }, "ebb": { "flathead_mullet": 0.4, "barramundi": 0.05 } } },
    { "id": "edge",   "nameVi": "Mép rạn",    "strip": { "nM": [18, 26] },  "density": { "flathead_mullet": 0.6,  "barramundi": 1.0 },
      "densityAt": { "flood": { "flathead_mullet": 0.2, "barramundi": 0.1 },  "high": { "flathead_mullet": 0.15, "barramundi": 0.02 }, "ebb": { "flathead_mullet": 0.4, "barramundi": 1.0 } } },
    { "id": "deep",   "nameVi": "Ngoài rạn",  "strip": { "nM": [26, 120] }, "density": { "flathead_mullet": 0.05, "barramundi": 0.1 },
      "densityAt": { "flood": { "flathead_mullet": 0.05, "barramundi": 0.05 }, "high": { "flathead_mullet": 0.05, "barramundi": 0.02 }, "ebb": { "flathead_mullet": 0.05, "barramundi": 0.1 } } }
  ] }
}
```

**Loài** (phần `species.json`; hai khối `bottomBite` không cần nếu nới luật ở mục 4.3):

```json
{ "id": "flathead_mullet", "nameVi": "Cá đối", "nameEn": "Flathead Grey Mullet",
  "weightKg": [0.4, 1.6], "forcePerKgN": 18, "enduranceS": 10, "hookHoldS": 1.0, "boltDistanceM": 5,
  "bolt": { "mult": [0.9, 1.1], "durS": [0.5, 0.9], "tellS": 0 }, "docileUntilBolt": false, "docileBehaviors": [],
  "behaviors": [
    { "name": "DART",  "weight": 3,   "mult": [0.85, 1.0], "durS": [0.4, 0.9], "toward": false, "lateral": "flip" },
    { "name": "RUN",   "weight": 1.5, "mult": [0.8, 1.0],  "durS": [1.0, 2.0], "toward": false, "lateral": "random" },
    { "name": "PAUSE", "weight": 1.5, "mult": [0.05, 0.15], "durS": [0.2, 0.5], "toward": false, "lateral": "none" } ],
  "bite": { "kind": "nibble", "nibbles": [4, 8], "gapS": [0.7, 1.2], "nibbleDepthM": [0.025, 0.04], "nibbleWidthS": 0.25,
            "takeDepthM": 0.1, "takeHoldS": 0.45, "takeRampS": 0.25, "releasePopDelayS": 0.15, "releasePopHeightM": 0.02 },
  "ai": { "cruiseSpeedMs": 0.7, "notice": { "radiusM": 4, "chancePerS": 0.2 }, "approachSpeedMs": 0.7,
          "inspect": { "durationS": [2, 5], "takeChance": 0.7 }, "spook": { "splashRadiusM": 3, "strikeRadiusM": 6 },
          "signs": { "kind": "dimples", "ambientPerFishPerMin": 0.25, "approach": { "mode": "once", "chance": 0.5, "distM": [0.8, 2.5] } } } }
```

```json
{ "id": "barramundi", "nameVi": "Cá chẽm", "nameEn": "Barramundi",
  "weightKg": [1.5, 6], "forcePerKgN": 14, "enduranceS": 24, "hookHoldS": 2.0, "boltDistanceM": 9,
  "bolt": { "mult": [1.0, 1.2], "durS": [1.0, 1.8], "tellS": 0.6 }, "docileUntilBolt": false, "docileBehaviors": [],
  "behaviors": [
    { "name": "RUN",    "weight": 3, "mult": [0.85, 1.0], "durS": [2, 4],     "toward": false, "lateral": "random" },
    { "name": "SHAKE",  "weight": 2, "mult": [0.5, 0.8],  "durS": [0.3, 0.6], "toward": false, "lateral": "flip" },
    { "name": "RESIST", "weight": 2, "mult": [0.4, 0.6],  "durS": [1.5, 3],   "toward": false, "lateral": "random" },
    { "name": "REST",   "weight": 1, "mult": [0.05, 0.15], "durS": [0.5, 1.5], "toward": false, "lateral": "none" } ],
  "bite": { "kind": "plunge", "plungeS": 0.1, "plungeDepthM": 0.5, "underS": [0.6, 0.9], "underDriftM": 0.2,
            "riseS": 0.2, "runS": 1.2, "runDistM": 1.5, "runDepthM": 0.15, "runTilt": 0.8 },
  "ai": { "cruiseSpeedMs": 0.6, "notice": { "radiusM": 4.5, "chancePerS": 0.2 }, "approachSpeedMs": 1.0,
          "inspect": { "durationS": [1, 3], "takeChance": 0.75 }, "spook": { "splashRadiusM": 0, "strikeRadiusM": 6 },
          "signs": { "kind": "swirl", "ambientPerFishPerMin": 0.3, "approach": { "mode": "once", "chance": 0.6, "distM": [1.5, 4] } } } }
```

**Cách đọc số:**

- Chẽm không sợ phao rơi (`splashRadiusM` 0): tiếng sóng át tiếng phao.
- Bán kính để ý 4–4,5 m, nhỏ hơn chép và trắm, để dải bọt không bị trộn ra ngoài. Đây là núm chính làm lõi đo được: bán kính lớn thì các dải lẫn vào nhau, như sông v2 đã gặp.
- Nhảy của chẽm: `tellS` 0,6 trong 9 m.

**Thêm vào chỗ khác:**

- `gear.json`: `basic_bait.attraction` thêm hai loài, hệ số 1.
- `progression.json`: dấu mốc `first_flathead_mullet` và `first_barramundi`; cập nhật lock. `journal_complete` giữ nguyên ba loài của hồ.

**Luật kiểm mới:**

1. `fishPeriods`:
   - giống luật `worldClock.periods`: `startFrac` tăng dần, bắt đầu ở 0;
   - mỗi bộ mật độ của khu vực được một pha dùng;
   - khu vực có `fishPeriods` thì không bắt bộ của nó phải được `worldClock` dùng.
2. `kind: sea_shore` ⇔ có `fishPeriods` và `sea`, và hình học là kênh. Khu vực này không có `current`.
3. `foamNM` nằm trong `[0, widthM]`. Mỗi pha có `foamNM` trùng một vùng có mật độ chẽm lớn nhất của pha đó (kiểm cho bọt khỏi lệch với cá).
4. `bottomBite` chỉ bắt buộc với loài nằm trong khu vực có `bottom` (nới luật).

## 6. Tương tác với nội dung đang có

| Nội dung | Ảnh hưởng |
|---|---|
| **Hồ** | Không có `fishPeriods`, nên pond dùng `worldClock` như cũ. Hai golden, vector, T1–T36, D3, J1 phải trùng từng bit (SE0, cổng chặn) |
| **Hồ có thành vô dụng không** | Không về tiến trình: chưa có kinh tế hay bảng xếp hạng, Cúp tính theo loài, chẽm không thay Cúp chép. Về nhịp cá, đo (mục 9.2): người theo con nước được chẽm 0,451 con/phút, chép ở thềm hồ 0,450 (1,00 lần). Tổng cá mỗi phút ở biển 0,74, nằm giữa thềm hồ 0,58 và bến hồ 1,46. Bến hồ vẫn là chỗ nhanh nhất cho người mới. Biển không nên là khu vực mặc định |
| **Sông** | Độc lập về logic: biển không có mồi trôi. Dùng chung hạ tầng Bước 0 (kênh, `?zone=`, sổ chỗ ngồi). Làm sau sông Bước 1 thì dùng lại được vật liệu nước theo khu vực, màn chọn khu vực, `contrast-shots` theo khu vực (ước tiết kiệm 2–3 ngày). Lỗi backlog "P3 dư cá khi đĩa gần chạm bờ thẳng" (+10,9 % ở 13–15 m) có thể chạm biển khi mồi ở `n` khoảng 14, nằm trong `gutter`. Ảnh hưởng nhỏ vì người theo con nước không câu ở đó; vẫn phải đo lại khi sông sửa P3 |
| **Cá lóc** | Chẽm dùng lại `plunge`. Nếu playtest cá lóc cho thấy "chờ nổi lại" gây bực thì chẽm cũng hỏng theo |
| **Câu đáy** | Không có ở biển v1. Người thích câu đáy không có lý do ra biển; chấp nhận |
| **Ngày/đêm** | Con nước gắn với ngày; cá biển không theo buổi. Đêm vẫn chịu cổng đọc được, không miễn |
| **Thời tiết** | Chỉ nhìn và nghe; sóng không đổi theo thời tiết (mục 4.3) |
| **Mồi theo loài** | Biển chỉ có mồi mặc định. Mồi sống cho chẽm để sau, vì cùng rủi ro như mồi sống cá lóc (áp đảo) |
| **P8** | Áp như mọi khu vực. Đông người dồn vào cùng dải bọt là chuyện tất yếu (mục 9.5) |
| **Câu hỏi mở 16.1** | Không giải quyết câu nào; xem các nhánh dưới bảng |

**Các nhánh phụ thuộc câu hỏi mở 16.1:**

- **"Độ trong của nước":**
  - nhánh đục: biển ven đá đục cát, giữ như hồ;
  - nhánh trong: vật liệu nước phải có tham số theo khu vực (+0,5 ngày, ước) và biển vẫn phải đục trong dải bọt và quanh phao, nếu không thấy được cá.
- **"Cá vẽ ra đứng im ở bờ":** biển thừa hưởng trường hợp (a). Điểm xuất hiện ở mép đá làm nó hiếm hơn hồ, nhưng người chơi vẫn lùi được tới 10 m. Hướng sửa nào được chọn sau buổi playtest ba loài thì áp nguyên cho biển.
- **"Cổng đọc được với vật lớn"** (đã chốt 2026-12-15: giữ cách đếm 20 px, PLAN.md mục 16): dải bọt là vật lớn, đếm 20 px như mọi vật. Phao trong bọt là vật nhỏ, đo như phao thường.

## 7. Chi phí (ngày người, ước, `assumed`)

| Hạng mục | Làm trước sông Bước 1 | Sau sông Bước 1 |
|---|---:|---:|
| Server: `fishPeriods` (Go và JS, `fish.NewConfig`, phòng truyền pha), test chuyển pha như D4/D5, SE0 | 1,5–2,5 | 1,5–2,5 |
| Validator: `kind: sea_shore`, `sea`, `foamNM`, nới `bottomBite` | 1 | 1 |
| Dữ liệu hai loài, dấu mốc, lock, gợi ý sổ cá, fixture | 2–3 | 2–3 |
| Bài đo SE (chuyển test scratch vào repo), golden fixture biển | 2–3 | 2–3 |
| Client: cảnh biển graybox (nước tới chân trời, phiến đá dùng lại địa hình kênh, đá CC0) | 3–4 | 2–3 |
| Client: mực nước, dải bọt theo pha (shader và hạt sóng vỡ), mốc nước trên đá | 3–4 | 3–4 |
| Client: sóng lừng (dịch đỉnh lưới nước, phao, dây), camera zoom bám mặt nước | 2–3 | 2–3 |
| Client: chẽm nhảy lúc TELL; hai model cá qua quy trình asset | 1,5–2,5 | 1,5–2,5 |
| Âm: sóng theo khoảng cách tới bọt, chim biển | 1 | 1 |
| `contrast-shots` cho biển: phao trong bọt, sóng lừng trong cặp nhiễu, bọt ban đêm; chưa tính giờ chạy (khoảng 1,5 giờ mỗi lượt SwiftShader) | 1,5–2 | 1–1,5 |
| QA trình duyệt, review đối kháng, sửa | 3–4 | 3–4 |
| **Tổng S1 (graybox, fixture)** | **22–31** | **20–28,5** |
| S2: art hoàn thiện, vào `zones.json` thật | 3–5 | 3–5 |
| Kiểu phao `yank` riêng cho chẽm (tùy chọn) | +3–4 | +3–4 |
| Cá khế (khi có thiết bị theo khu vực) | Chưa ước được | |

**Không cần:** service mới, Redis, physics engine, WebGPU, đổi protocol (nhánh a), đổi luật Fish AI, đổi mô hình fight.

## 8. Rủi ro và cách lạm dụng

| Rủi ro hoặc lạm dụng | Mức | Xử lý |
|---|---|---|
| Người chơi không nhận ra con nước; dải bọt chỉ là cảnh | **Cao** | Đây là rủi ro lớn nhất. Bọt dời trong 60 s là chuyển động nhìn thấy được, kèm mực nước và tiếng sóng. PB1, PB2 là cổng; hỏng hai lần thì bỏ lõi (mục 12) |
| Nhận ra muộn thì mất lợi thế | Trung bình | Đo: chậm 180 s vẫn còn 1,32 lần. Chu kỳ ngắn hơn làm tệ hơn nhiều (nhánh c) |
| Không đọc được phao vì sóng hoặc trong bọt | **Cao** | Sóng chỉ ở lớp hiển thị; camera zoom bám mặt nước; cổng `contrast-shots` có sóng trong cặp nhiễu, không miễn lúc tối; PB6 |
| Bot theo con nước hoàn hảo | Chấp nhận | Con nước công khai; người đọc bọt cũng biết. Bot hơn người khoảng mức "chậm 120 s": 0,451 so với 0,417 chẽm/phút (đo), tức khoảng 8 %. Không có kinh tế hay bảng xếp hạng (PLAN 12.4) |
| Ném lại mỗi 30 s để lọc cá đối, giữ chẽm | Thấp, theo dõi | Đo: chẽm mỗi phút +4,8 % (0,477 so với 0,455), cá đối −20 %, tổng cá −5 %. Sát ngưỡng +5 % của R4/T12. Cùng họ với nợ bot "chọn loài" |
| Ném lại mỗi 15 s | Không lợi | Đo: chẽm −6 %, cá đối −58 % |
| Đông người dồn vào cùng dải bọt | Trung bình | Đo với 8 người cách 4,5 m cùng theo con nước, ghế giữa: trung vị chờ 37,0 s so với 21,5 s một mình (1,72 lần), > 180 s 1,4 % (một mình 1,0 %), tỉ lệ loài lệch ≤ 3 điểm. Spawn cách 22 m, dài 200 m |
| Tài khoản phụ kích P8 cạnh người câu | Chấp nhận | Như hồ, khoảng 10 % (PLAN 16) |
| Phá bằng cách ném vào dải bọt cạnh người khác | Thấp | Chẽm không sợ phao rơi (`splashRadiusM` 0); cá đối 3 m. Chưa đo trên biển |
| Cá đối miệng mềm làm người mới bực | Trung bình | Đo: chơi thụ động (không thu 60 s) thì tuột 100 %. Gợi ý trong sổ cá; PB8 theo dõi học được hay không; nới `hookHoldS` nếu cần |
| Cá ra khỏi nước khi đứng lùi xa | Như hồ | Thừa hưởng 16.1; spawn ở mép đá |
| Hai tab hai khu vực | Đã chặn | Sổ chỗ ngồi toàn server (Bước 0) |

## 9. Số đo sớm (bài học từ suối)

Mọi số dưới đây là **đo** trên bản sao, với fixture `sea-probe` (mục 14). Fixture đo có thêm cá khế với mật độ rất thấp (≤ 1 % cú cắn ở chỗ theo con nước); bỏ cá khế thì số đổi khoảng 1 % (ước).

Đo dùng `castDistanceM [4, 30]` và chu kỳ triều 2 480 s, giả lập bằng `worldClock` của fixture. Đề xuất dùng [4, 25] và 2 400 s gắn với ngày; người theo con nước không cần quá 22,5 m.

Phí sau mỗi cú cắn bằng trung vị fight đo được cộng 3 s ném lại: đối 16 s, chẽm 62 s, rô phi 11 s, chép 62 s, trắm 94 s.

### 9.1. Lõi: theo con nước có đáng không (SE1)

96 seed × 2 giờ mỗi chính sách. Thu cần sau 120 s không có cắn.

| Chính sách | Đối / chẽm mỗi phút | Ghi chú |
|---|---|---|
| Theo con nước (`n` 22 / 8,5 / 3,5 / 22) | 0,283 / **0,451** | Trung vị chờ 21,5 s |
| Cố định tốt nhất cho chẽm (`n` 22) | 0,215 / 0,295 | |
| Cố định `n` 8,5 | 0,522 / 0,215 | Nhiều cá nhất nhưng chủ yếu cá đối |
| Theo con nước, chậm 60 / 120 / 180 s | chẽm 0,438 / 0,417 / 0,388 | |

**Tỉ số chẽm mỗi phút** so với cố định tốt nhất: **1,53** (chậm 60 s 1,48; chậm 120 s 1,41; chậm 180 s 1,32).

**Các biến thể đã đo trên đường tới đây:**

| Biến thể | Tỉ số (lý tưởng; chậm 120 s; chậm 180 s) |
|---|---|
| Ba dải liền nhau, chu kỳ 1 240 s, phí cố định 30 s | 1,40; 1,14; 1,00 |
| Ba dải liền nhau, chu kỳ 2 480 s, phí đo được | 1,31; 1,22; 1,18 |
| Thêm `gutter` 12–18 m (bản đề xuất) | 1,53; 1,41; 1,32 |

Kết luận: lõi chỉ đạt khi các dải cách nhau rõ, bán kính để ý nhỏ, và mỗi pha dài khoảng 10 phút.

### 9.2. Nhịp so với hồ (SE2, SE3, SE4)

| Đo | Kết quả |
|---|---|
| Chẽm mỗi phút khi theo con nước, so với chép mỗi phút ở thềm hồ 12 m (cùng vòng lặp, cùng cách tính phí) | 0,451 / 0,450 = **1,00** |
| Tổng cá mỗi phút | Biển 0,74; thềm hồ 0,58; bến hồ 1,46; sậy hồ 0,48 |
| Phiên 60 phút từ 8 thời điểm bắt đầu (kiểu D3), chẽm mỗi phút | 0,445–0,463, lệch ±2 % |

**Chờ cú cắn đầu ở các chỗ theo con nước** (1 500 lần ném mỗi ô, ao mới):

| Pha | Chỗ | Trung vị chờ | ≤ 180 s | Chẽm |
|---|---|---:|---:|---:|
| Ròng | `n` 23 | 21,5 s | 99 % | 67 % |
| Lên | `n` 7–10 | 21,5–22 s | 99–100 % | 54–58 % |
| Lớn | `n` 4 | 23 s | 99 % | 53 % |
| Xuống | `n` 23 | 23,5 s | 99 % | 73 % |

**Hỏng trên dữ liệu nháp:** lúc nước lớn, chỗ xa (`n` ≥ 16) chỉ 61–78 % lượt có cắn trong 180 s (trung vị 85–130 s). PLAN 2.6 đòi ≥ 80 %. Sửa bằng dữ liệu: tăng cá đối ở `edge` và `deep` lúc nước lớn. Chưa đo lại.

### 9.3. Fight ra khỏi nước trên bờ thẳng (SE7)

Bot "careful", ném câu phao, 96–120 trận mỗi ô. "Điểm thô" là `origin + D·(sin, cos)(yaw + Phi)`.

| Loài | Hướng ném so với pháp tuyến bờ | Đứng ở mép đá (0,5 m) | Lùi 2 m | Lùi 4 m |
|---|---|---|---|---|
| Chẽm | 0 rad | 0 % trận | 39 % trận, đứng im ≥ 1 s dài nhất 3,1 s | 98 % trận, dài nhất 11,1 s |
| Chẽm | 1,0 rad (ném chéo dọc bờ) | 38 % trận | 90 % | 98 % |
| Cá đối | 0 rad | 0 % | 30 % | 100 % |

- Lùi 4 m gần giống hồ thật (đứng lùi 4 m: dài nhất 12,2 s).
- Điểm hiển thị luôn ở trong nước nhờ phép chiếu đã cài; test dừng ngay nếu có tick nào ở ngoài, và không tick nào dừng.
- So với suối: kênh 12–20 m cho 64–91 % trận chép ra ngoài bờ xa, vượt 31–34 m. Biển không có bờ xa trong tầm fight.

### 9.4. Kết cục fight với bộ đồ mặc định (SE6)

| Loài | Careful | Passive (không thu 60 s) | Slack (nhả hết hãm, bỏ máy 3 s, để chùng 30 s) | Trung vị / p90 fight (careful) |
|---|---|---|---|---|
| Cá đối | 100 % lên bờ | 100 % tuột lưỡi | 100 % tuột lưỡi | 16 / 25 s |
| Chẽm | 97 % lên, 3 % hết cuộn | 97 % tuột lưỡi | 89 % lên, 11 % hết cuộn | 62 / 123 s |
| Cá khế (phác) | 24 % lên, **76 % hết cuộn** | 71 % hết cuộn | 78 % hết cuộn | 21 / 101 s |

- Cá khế không làm được với cuộn dây 50 m. Nó cần thiết bị theo khu vực, nên để sau.
- Tham chiếu hồ, careful: rô phi 11 s, chép 62 s, trắm 94 s (trung vị).
- Mọi số fight này còn đổi khi cân bằng lại fight. Vấn đề "một chính sách một dòng thắng mọi trận" trong backlog vẫn còn.

### 9.5. Đông người (SE5)

Mọi người theo con nước, thu cần sau 180 s không cắn, 48 seed × 2 giờ, bỏ 10 phút đầu. Số liệu của ghế giữa.

| Bố trí | Trung vị chờ | p90 | > 180 s | Đối / chẽm | Chẽm mỗi phút |
|---|---:|---:|---:|---|---:|
| Một mình | 21,5 s | 70,5 s | 1,0 % | 38 / 61 % | 0,453 |
| 2 × 4,5 m | 26,0 s | 88,5 s | 1,4 % | 41 / 58 % | 0,403 |
| 4 × 6 m | 29,5 s | 92,0 s | 1,4 % | 41 / 58 % | 0,387 |
| 4 × 12 m | 22,5 s | 71,0 s | 0,8 % | 38 / 61 % | 0,449 |
| 8 × 9 m | 25,5 s | 79,0 s | 0,7 % | 40 / 59 % | 0,425 |
| 8 × 4,5 m | 37,0 s | 104 s | 1,4 % | 40 / 59 % | 0,369 |

- Thu cần sau 50 s, 8 × 4,5 m: chẽm mỗi phút 0,358 so với 0,469 một mình (0,76 lần).
- **Chưa đo đúng chỉ số đuôi C1r của `crowding.md`** (thời gian tới cú cắn tính qua nhiều lần ném lại). Đuôi của kênh 24 người là điều kiện trước sông và ao, không trực tiếp cho biển 8 người. Phải đo lại khi chốt mục tiêu đuôi bằng dữ liệu playtest.

### 9.6. Chưa đo

| Việc | Vì sao chưa |
|---|---|
| Đọc phao có sóng lừng và trong bọt | Cần client; chỉ có tính tay ở mục 4.3 |
| CPU tick với hộp G2 200 × 120 m (hồ 140 × 100) | Chưa đo |
| D4/D5 cho chuyển pha triều | Chưa đo |
| P3 dưới tán đá sát bờ | Chỉ đo gián tiếp: ở `n` 4 lúc nước lớn, chờ 23 s và 99 % lượt có cắn trong 180 s, nên không có quần thể đóng như suối v1 |

## 10. Bài đo và mục tiêu (`assumed`)

| # | Đo | Mục tiêu | Số đo trên nháp |
|---|---|---|---|
| SE0 | Hồ, kênh fixture, cá lóc fixture: golden, vector, T1–T36, D3, J1 | Trùng từng bit | Chưa (chưa có code) |
| SE1 | Chẽm mỗi phút: theo con nước so với cố định tốt nhất | ≥ 1,3; chậm 120 s ≥ 1,25 | 1,53; 1,41 |
| SE2 | Chẽm mỗi phút theo con nước so với chép ở thềm hồ | 0,9–1,1 | 1,00 |
| SE2b | Tổng cá mỗi phút ở chỗ tốt nhất của biển so với bến hồ | ≤ 1,0 | 0,51 |
| SE3 | Chỗ theo con nước: trung vị chờ 20–45 s; mọi chỗ trong tầm ném, mọi pha: ≥ 80 % lượt có cắn trong 180 s | Như PLAN 2.6 | 21,5–23,5 s; **hỏng** lúc nước lớn ở `n` ≥ 16 (61–78 %) |
| SE4 | Phiên 60 phút mọi thời điểm bắt đầu | ±10 % | ±2 % |
| SE5 | 8 × 4,5 m ghế giữa: trung vị chờ; > 180 s; tỉ lệ loài | ≤ 1,9 lần; ≤ 5 %; lệch ≤ 10 điểm | 1,72; 1,4 %; ≤ 3 |
| SE6 | Chẽm careful với bộ đồ mặc định | Lên bờ ≥ 90 %, hết cuộn ≤ 10 % | 97 %, 3 % |
| SE7 | R13b cho biển: điểm hiển thị trong nước mọi tick; đoạn đứng im báo cáo | 100 %; báo cáo | 100 %; dài nhất 11,1 s ở lùi 4 m |
| SE8 | Cân nặng theo loài không đổi theo pha triều | Theo cấu trúc | — |
| SE9 | `contrast-shots`: phao trong bọt, phao có sóng lừng (sóng nằm trong cặp nhiễu), bọt, mọi buổi × thời tiết, Low và High | ≥ 20 px, không miễn lúc tối | Chưa đo |
| SE10 | Ném lại sau 15 / 30 / 60 s so với để yên | ≤ +5 % chẽm mỗi phút | −6 % / **+4,8 %** / +2,4 % (biên mỏng) |
| SE11 | Luật kiểm `foamNM` khớp vùng chẽm cao nhất mỗi pha | Đúng 100 % | — |

## 11. Tiêu chí playtest (buổi PB)

- **Khi nào:** sau buổi ba loài và sau khi cân bằng lại fight.
- **Cỡ mẫu và cách chạy:** ≥ 8 người, 30–40 phút ở biển sau khi đã câu ở hồ, không giải thích trước về con nước. Ngày game rút còn 20 phút qua fixture, để mỗi người gặp ít nhất một vòng triều; mục tiêu chậm 120 s tính lại theo tỉ lệ.
- **Log là chỉ số chính.**

| # | Đo | Đạt | Vùng xám | Hỏng |
|---|---|---|---|---|
| PB1 (log) | Sau phút 10: phần lần ném rơi vào dải bọt hiện tại, so với phần diện tích dải bọt trong tầm ném | ≥ 2 lần, ở ≥ 60 % người | 1,3–2 lần hoặc 40–60 % người | < 1,3 lần |
| PB2 (log) | Thời gian từ lúc bọt bắt đầu dời tới lần ném đầu tiên vào chỗ bọt mới | Trung vị ≤ 120 s | 120–240 s | > 240 s |
| PB3 | "Cá chẽm ở đâu, vì sao chỗ đó đổi?" | ≥ 70 % nói về bọt, sóng vỡ hay nước lên xuống | 40–70 % | < 40 % |
| PB4 | "Biển khác hồ ở đâu?" | ≥ 70 % nêu con nước hay bọt, không chỉ cảnh | 50–70 % | < 50 % |
| PB5 | Đoán loài (đối hay chẽm) chỉ bằng phao và fight | ≥ 80 % đúng | 65–80 % | < 65 % |
| PB6 (log) | Giật sớm hoặc muộn ở biển so với hồ, cùng người | Chênh ≤ 10 điểm | 10–20 | > 20 |
| PB6b | "Sóng làm khó đọc phao" (4–5 trên thang 5) | ≤ 25 % | 25–40 % | > 40 % |
| PB7 | Chờ chán (1–5) | Biển ≤ hồ | Hơn 0,5 | Hơn ≥ 1 |
| PB8 (log) | Cá đối tuột lưỡi, 10 phút đầu so với 10 phút sau | Giảm ≥ 30 % | 10–30 % | Không giảm |
| PB9 | Chọn khu vực tự do 15 phút | Mỗi khu vực ≥ 30 % | 20–30 % | < 20 % |

**Luật vùng xám:**

- PB1 hoặc PB2 ở vùng xám thì làm rõ cue (âm sóng, mốc nước), rồi chạy một buổi nhỏ.
- Chỉ số nào hỏng hai lần thì áp mục 12.

## 12. Phụ thuộc, bản nhỏ nhất và đề nghị hoãn

### Phụ thuộc

| Thứ | Biển cần không | Ghi chú |
|---|---|---|
| Sông Bước 0 (kênh, vùng `strip`, `?zone=`, chỗ ngồi) | Có | Đã làm |
| Sông Bước 1 (mồi trôi, trường dòng, `stillAge`) | **Không** | Làm sau thì dùng lại client, tiết kiệm 2–3 ngày |
| Playtest ba loài | Có, cho loài mới | Đọc tín hiệu phao, cách vẽ cá ở bờ (16.1) |
| Playtest fight và cân bằng lại fight | Có, cho dữ liệu fight của hai loài | Số fight ở mục 9.4 sẽ đổi |
| Playtest cá lóc (phần `plunge`) | Có nếu chẽm dùng `plunge` | Hoặc làm `yank` (+3–4 ngày) |
| P8 đuôi chờ | Nhẹ | 8 người ở biển đo đạt; vẫn phải đo C1r khi có mục tiêu đuôi từ playtest |
| T12d/R4 (ném lại có lợi) | Nhẹ | SE10 đang +4,8 %, sát ngưỡng; đi cùng quyết định T12d |
| Lỗi lực ném phụ thuộc FPS | Có | Người theo con nước phải ném đúng tầm 4–22 m. Lỗi này làm tầm ném lệch |
| Câu hỏi mở 16.1 | Không quyết thay | Mục 6 nêu các nhánh |

**Làm được trước sông Bước 1, nếu người dùng muốn:**

- Toàn bộ phần server: `fishPeriods`, validator, fixture biển với hai loài phác, các bài SE.
- Client graybox trên hạ tầng Bước 0.

Không phần nào cần mồi di động.

**Phải chờ:**

- Chốt dữ liệu fight và tín hiệu của hai loài, chờ hai buổi playtest nói trên.
- Đưa biển vào `zones.json` thật, chờ buổi PB.

### Bản nhỏ nhất, khoảng 80 % giá trị

**Giá trị nằm ở ba thứ:**

- vào là biết đang ở biển (sóng, chân trời, tiếng sóng);
- con nước dời chỗ cá, đọc bằng bọt;
- một con cá biển đáng săn.

**S1 gồm:**

- một ghềnh đá thẳng 200 m;
- con nước gắn với ngày, nhánh (a);
- dải bọt, mực nước, sóng lừng chỉ hiển thị;
- hai loài (cá đối, cá chẽm), chỉ câu phao, bộ đồ mặc định;
- graybox;
- SE0–SE11 và PB;
- chỉ qua fixture.

**Ngoài S1:** cá khế và thiết bị theo khu vực; câu đáy hoặc bãi cát ném xa (phương án B); cầu cảng (C); dòng chảy ven bờ; sóng theo thời tiết; mồi sống; thuyền.

**Bản không có loài mới:** không đáng làm cho người chơi.

- Biển với ba loài nước ngọt sai cảm giác.
- "Đầm nước lợ chỉ rô phi" chỉ có một loài.
- Fixture đo lõi bằng loài cũ chỉ dùng được làm thăm dò cho máy, như nhánh (c1) của suối. Nó không dùng được cho buổi PB, vì PB5 cần đúng hai loài.

### Đề nghị: hoãn

**Nói thẳng:**

- Lõi của biển đứng được trên bài đo, khác với suối: 1,53 lần, fight không ra bờ xa, đông người ổn ở 8 người, không cần đổi luật Fish AI.
- Nhưng giá trị của biển nằm ở hai loài mới và một cảnh biển đọc được. Cả hai đều chưa kiểm được lúc này:
  - Loài mới xây trên tín hiệu phao và mô hình fight mà buổi playtest ba loài và buổi playtest fight chưa xác nhận. Làm dữ liệu fight bây giờ thì phải làm lại.
  - Phần client lớn nhất (sóng, bọt, phao trong bọt) có rủi ro đọc được chưa đo.
  - Tổng khoảng 22–31 ngày cho S1 (ước), trong khi các khoản nợ playtest của Phase −1 tới Phase 5 còn treo.
- Theo PLAN.md mục 1.4 và 17.5, một khu vực mới chưa làm cho vòng câu cá hiện có tốt hơn.

**Thứ tự đề xuất:**

1. Người dùng quyết hoãn và ghi backlog với điều kiện mở lại:
   - (1) có kết quả buổi playtest ba loài;
   - (2) có playtest fight và đã cân bằng lại fight;
   - (3) đã chọn `plunge` hay `yank` cho chẽm;
   - (4) đã sửa lỗi lực ném phụ thuộc FPS.

   Khuyến nghị làm sau sông Bước 1 để dùng lại client, nhưng không bắt buộc.
2. Khi mở lại:
   - chạy lại S0 (mục 9) với dữ liệu fight đã cân bằng và tham số loài cuối;
   - sửa SE3 lúc nước lớn;
   - hỏng SE1 thì dừng.
3. `game-architect` duyệt `fishPeriods`, nhánh (a) không đổi protocol, và luật nới `bottomBite`.
4. Server, rồi client graybox, rồi các bài SE, rồi review đối kháng.
5. Chạy buổi PB. Đạt thì làm S2.

**Bỏ ý tưởng nếu:**

1. SE1 < 1,3 với tham số loài cuối, mà muốn đạt thì phải đổi luật Fish AI.
2. PB1 hoặc PB3 hỏng hai lần: người chơi không theo con nước, biển chỉ còn là cảnh.
3. SE9 hoặc PB6 hỏng mà không sửa được trong phạm vi vật lý: sóng làm phao không đọc được.

## 13. Đề xuất ghi backlog

Tôi không sửa repo; agent chính hoặc người dùng ghi.

| Tên | Loại | Phụ thuộc |
|---|---|---|
| Ghềnh đá ven biển (`sea_rocks_01`) v1, hoãn | Khu vực | Mục 12, điều kiện (1)–(4); `/content-design` đã có, cần `/adversarial-review` và `/decision` |
| Cá đối, cá chẽm | Loài cá | Cùng khu vực biển |
| Cá khế: fight chạy dài, cần cuộn lớn | Loài cá và thiết bị | Thiết bị theo khu vực; đo 76 % hết cuộn với bộ đồ mặc định |
| Bãi cát ném xa vượt sóng (phương án B) | Khu vực và thiết bị | Tầm ném > 25 m, cần và máy ném xa, câu đáy |
| Cầu cảng thả đứng theo tầng nước (phương án C) | Khu vực và kỹ thuật | Trục độ sâu trong Fish AI, hình học đi được giữa nước, fight biết vật cản |
| Validator: `bottomBite` bắt buộc cả với loài không ở khu vực nào có câu đáy | Dữ liệu | Phát hiện khi đo; nới khi có loài chỉ câu phao |

## 14. Cách tái lập số đo

Mọi file nằm trong `/tmp/claude-1000/s/539459523033/scratchpad/sea/`:

- bản sao `services/server` và `packages/game-data` ở HEAD `daa5b61`;
- trình sinh fixture `gen/make_fixture.py`, ghi ra `packages/game-data/fixtures/sea-probe.patch.json`;
- test `services/server/internal/fish/zz_sea_load_test.go` và `zz_sea_test.go`;
- test `services/server/internal/fishing/zz_sea_fight_test.go` và `zz_lake_fight_test.go`.

Bản sao không phải repo; scratchpad có thể đã bị dọn.

```bash
cd /tmp/claude-1000/s/539459523033/scratchpad/sea
BANDS=gap TIDE_S=2480 python3 gen/make_fixture.py barramundi.ebb.wash=0 barramundi.ebb.flat=0.05 barramundi.ebb.edge=1.0 barramundi.ebb.deep=0.1 barramundi.low.gap=0.05 barramundi.flood.gap=0.1 barramundi.ebb.gap=0.05
cd services/server
go test -count=1 ./internal/fish -run 'TestZZSeaCycle|TestZZSeaLag' -v -sea.seeds=96          # 9.1, 9.2
go test -count=1 ./internal/fish -run TestZZSeaBands -v -sea.casts=1500                       # 9.2, bảng chờ
go test -count=1 ./internal/fish -run TestZZSeaCrowd -v -sea.seeds=48 -sea.crowd=1:0,2:4.5,4:6,4:12,8:9,8:4.5 -sea.recast=180   # 9.5
go test -count=1 ./internal/fish -run TestZZSeaRecast -v -sea.seeds=96                        # SE10
go test -count=1 ./internal/fish -run TestZZLakeBay -v -sea.seeds=48                          # bến và sậy hồ
go test -count=1 ./internal/fishing -run 'TestZZSeaFights|TestZZFightLengths' -v              # 9.3, 9.4
```

**Ghi chú:**

- Fixture giả lập con nước bằng `worldClock` (`low`=base, `flood`, `high`=bộ `twilight`, `ebb`=bộ `night`). Cách này chỉ dùng để đo; hồ trong fixture đó không dựng được pond.
- `kind` của khu vực đo là `river`, vì validator chưa có `sea_shore`.
- Bài fight chạy trước khi đổi sang dải có `gutter`. Fight không phụ thuộc mật độ.
