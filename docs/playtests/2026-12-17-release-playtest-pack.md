# Gói playtest trước phát hành: gộp các kịch bản còn nợ

Ngày soạn: 2026-12-17 (người dùng yêu cầu gộp cùng ngày).
Trạng thái: **chưa thực hiện**. Tài liệu này không có kết quả hay số đo của người chơi nào.

Gói này quy định chạy phần nào, theo thứ tự nào, với ai và trên cấu hình server nào. Nội dung từng phần (lời dặn, câu hỏi, ngưỡng) vẫn nằm ở kịch bản gốc. Gói chỉ trỏ tới mục gốc và chỉ viết lại những chỗ phải đổi vì gộp. Các kịch bản gốc chưa được sửa.

Mọi thời lượng lấy từ kịch bản gốc; con số nào không có trong kịch bản gốc thì ghi **(ước lượng)**. Mọi ngưỡng là `assumed`, như ở kịch bản gốc.

## Viết tắt

| Mã | File |
|---|---|
| FEEL | `docs/playtests/2026-12-01-feel-prototype-script.md` (Phase −1, prototype) |
| FIGHT | `docs/playtests/2026-12-03-fight-fish-ai-script.md` (Phase 2–3; tự ghi là đã thay bằng 3S) |
| 3S | `docs/playtests/2026-12-09-three-species-script.md` (ba loài, fight, câu đáy, bóng cá, âm thanh, góc nhìn thứ nhất, mồi ngô) |
| CL | `docs/playtests/2026-12-09-snakehead-script.md` (cá lóc) |
| DN | `docs/playtests/2026-12-16-day-night-script.md` (ngày/đêm đồng hồ thật, mưa) |
| CK | `docs/playtests/2026-12-09-facilitator-checklist.md` (dựng máy, `pt_data`, lưu log) |
| LOG | `docs/playtests/2026-12-09-bite-logger.js` (bộ ghi lượt câu dán vào DevTools) |
| CROWD | `docs/content/fish-ai/crowding.md`, mục "Tiêu chí playtest" |
| J5 | `docs/content/progression/phase-5-journal-and-hooks.md`, mục 7 "Quan sát người thật" |

Mã người chơi: **N1–N5** cho nhóm chính (giữ như 3S, CL), **P1–P3** cho nhóm ngày/đêm (giữ như DN). Tên thật không ghi vào repo.

Mã cấu hình server: K1–K6 giữ như 3S. Cấu hình của CL và DN được đổi tên để không trùng với mã người chơi: D, L, T, N của CL thành **CL-D, CL-L, CL-T, CL-N**; N1, N2, N3 của DN thành **DN-1, DN-2, DN-3**. Nội dung không đổi.

## 0. Việc người dùng phải chốt trước buổi đầu tiên

Chốt trước để không chỉnh theo kết quả.

1. **Các điểm còn mở của kịch bản gốc** (gói không tự chốt):
   - 3S mục 0: ngưỡng ở 3S mục 8; người chơi có phải người ngoài đội không; các phần dùng fixture có được tính cho ba tiêu chí mục 3.3 không (3S đề xuất: không, chỉ A và B).
   - DN mục 7: Q5 (phân biệt gợn mưa với lăn tăn) chưa có ngưỡng số.
   - CL mục 0 đã chốt ngày 2026-12-11, không cần chốt lại.
2. **Phase −1 có cần chạy riêng trên prototype không.** Tài liệu không nói rõ:
   - FIGHT (dòng 8) nói buổi fight **không thay** playtest Phase −1, và việc tính kết quả của người ngoài đội làm bằng chứng cho Phase −1 "là quyết định của bạn".
   - 3S (dòng 11–13 và mục 0 điểm 3) liệt kê Phase −1 trong các nợ mà nó trả, với điều kiện người chơi là người ngoài đội.
   - PLAN.md mục 15 Phase −1 và mục 16 không có dòng nào chốt. CLAUDE.md chỉ ghi Phase −1 còn nợ "playtest với người thật".
   - Hai nhánh:
     - **(a)** Tính phần A, B, C của B1 với người ngoài đội làm bằng chứng cho ba tiêu chí của Phase −1. Không chạy prototype.
     - **(b)** Chạy FEEL trên `prototypes/feel/`, khoảng 20 phút mỗi người (FEEL mục 4). Mục 3.4 nêu chỗ đặt và cái giá.
3. **Số người.** Gói đề xuất 8 người ngoài đội, chia hai nhóm (mục 2.1). Nếu chỉ có 5 người thì dùng phương án thiếu người ở mục 2.1.
4. **Giờ trong ngày của phần đông người G1** (mục 3.5): ban ngày ghim bằng K1 (đề xuất), hay ban đêm, nơi đuôi chờ nặng nhất trong bài đo.
5. **Thứ tự bỏ phần khi thiếu giờ giữa các kịch bản** (mục 6.2). Thứ tự trong từng kịch bản giữ như gốc. Thứ tự giữa các kịch bản là đề xuất của gói.
6. **Câu "muốn câu tiếp" của nhóm ngày/đêm** (thêm ở B3, mục 3.4) có được tính vào tiêu chí "đa số muốn câu tiếp" của PLAN.md mục 3.3 không. Đề xuất: ghi riêng, không gộp, vì nhóm này vào hồ lúc đêm.

## 1. Nợ playtest và nơi trả

### 1.1. Theo cổng (CLAUDE.md, mục Trạng thái)

| Nợ | Nguồn câu hỏi | Trả ở |
|---|---|---|
| Phase −1: cảm giác với người thật, ba tiêu chí PLAN.md mục 3.3 | FEEL | Nhánh (a): B1 phần A, B, C. Nhánh (b): khối P0 (mục 3.4) |
| Phase 2–3: cảm giác fight, khác biệt ba loài | FIGHT, thay bằng 3S | B1 (A, B, C) |
| Phase 4: hai người thật cùng hồ (PLAN.md mục 3.3); FPS trên GPU thật | PLAN.md mục 15 Phase 4; `docs/design/phase-4-multiplayer.md` mục 19 | B4 phần G1. FPS: B0 và mọi buổi |
| Phase 5: sổ cá chưa playtest, âm thanh chưa ai nghe | J5 | B3 phần A (chính); B1 A, B, E (chỉ ghi khi người chơi tự mở J) |
| Phase 6: ngày/đêm | DN | B3 |
| Phase 6: câu đáy P1–P6 | 3S (D, E, F, G) | B1 |
| Phase 6: góc nhìn thứ nhất | 3S | B1 A, E |
| Phase 6: cá lóc P-L1…P-L6, T12d | CL | B2 (phần 1–3), B4 phần G2 (nhóm) |
| Phase 6: mồi theo loài P-B1 | 3S phần I | B2, cuối buổi |
| Phase 6: âm thanh chuông và mưa | 3S, DN | B0 (người điều phối nghe trước), B1 D, F, G, B3 B, D |
| Phase 6: cá vẽ ra đứng im ở bờ (PLAN.md mục 16.1) | 3S mục 1, "Cá lúc kéo vào bờ" | B1 (câu hỏi sau lượt 1), ghi thêm ở mọi buổi |
| Tranh cá: đuôi chờ khi cả nhóm ném lại sau 45–60 s, chấp nhận tạm 2026-12-17 | CROWD; PLAN.md mục 16 dòng "Cá trong hồ" | B4 phần G1. Chu kỳ ném lại khi câu một mình: log của B1, B2, B3 |

### 1.2. Từng câu hỏi và tiêu chí của kịch bản gốc

**FEEL (Phase −1).** Nội dung đã nằm trọn trong 3S; khác biệt duy nhất là bản build (prototype grey-box so với game thật).

| Mục FEEL | Nơi trả | Ghi chú |
|---|---|---|
| Ba tiêu chí mục 3.3 (FEEL mục 1, 7) | B1 A (cá đầu tiên, muốn câu tiếp), B1 C (phân biệt loài) | Ngưỡng ở 3S mục 8, giống FEEL mục 7 trừ vế "tất cả, nếu chỉ có 3 người". Tính cho Phase −1 hay không: mục 0 điểm 2 |
| Phần A, chơi tự do và các quan sát | B1 A | 3S A giữ đủ các quan sát của FEEL A |
| Phần B, từng loài, mỗi loài ít nhất hai lần | B1 B và C | Game thật không có phím cố định loài. Gói thêm điều kiện "mỗi loài ≥ 2 cú" vào phần C (mục 3.2) |
| Phần C, thử mù, đoán sau phao và sau fight | B1 C | Thử mù bằng giấy che (3S mục 7) thay cho phím B, R của prototype |
| Câu hỏi 1–9 | B1, câu hỏi 3S mục 5 | 1→1; 2, 3→2; 4, 5, 7→6; 6→8; 8, 9→14 |
| Bảng thống kê Tab, chép JSON | Thay bằng LOG và bộ ghi phía server (mục 5) | Game thật không có bảng này |

**FIGHT (Phase 2–3).** Đã được 3S bao trùm. Đối chiếu từng mục:

| Mục FIGHT | Trong 3S | Khác biệt |
|---|---|---|
| Câu hỏi 1 (fight vui không, hiểu vì sao mất cá) | mục 1 "Fight"; A; câu 1, 2, 6 | Không |
| Câu hỏi 1, vế "còn giống cảm giác prototype không" | Không có | Chỉ trả lời được nếu người chơi từng chơi prototype. 3S ghi cột "từng chơi prototype". Nhánh (b) ở mục 3.4 cũng không trả lời được, vì prototype chơi sau |
| Câu hỏi 2 (ba loài) | C | FIGHT C cho người chơi tự chọn chỗ và không bảo đảm đủ loài. 3S C dùng fixture cân bằng ở bến. Phương án tự chọn chỗ bị bỏ |
| Câu hỏi 3 (dấu hiệu mặt nước, thời gian chờ, loài theo chỗ, 7–13 dấu hiệu mỗi phút) | A, B; câu 3, 4, 5 | Không |
| Câu hỏi 4 (câu đáy P1, bóng cá) | D, H | 3S mở rộng thành P1–P6 |
| Phần A, B | 3S A, B | 3S thêm quan sát B, V, J |
| Câu hỏi 1–11 | 3S câu 1–14 | Đủ cả 11 |
| Bảng số liệu, ngưỡng | 3S mục 6, 8 | 3S có đủ các cột và các ngưỡng, thêm P1–P6 |

Kết luận: FIGHT không cần chạy riêng. Nó bị bỏ đúng hai điểm: phần C tự chọn chỗ, và câu "giống prototype không" với người chưa chơi prototype.

**3S (ba loài).** Mọi phần đều có chỗ:

| Phần hoặc mục 3S | Nơi trả |
|---|---|
| A, B, E; câu hỏi sau lượt 1 (câu 1–7) | B1 lượt 1 |
| C, D, F, H, G; câu hỏi cuối (câu 8–14) | B1 lượt 2 |
| I (thăm dò mồi, P-B1, P-B3) | B2, cuối buổi (chuyển chỗ, mục 3.3) |
| "Cá lúc kéo vào bờ" | B1 lượt 1, câu 6 |
| Âm thanh nghe lần đầu | B0 (người điều phối), B1 câu 10 |
| Góc nhìn thứ nhất | B1 A, E; câu 7 |
| Ném lại khi chưa có cá cắn (dữ liệu P8, 3S mục 8 dòng cuối) | Log của B1, B2, B3 (mục 5) |
| Sổ cá J (3S mục 1, "Không kiểm trong buổi này") | B1 A, B, E (chỉ ghi lại); quan sát chính ở B3 |

**CL (cá lóc).**

| Câu hỏi | Nơi trả |
|---|---|
| P-L1, P-L3, P-L4 | B2 phần 1 (CL-D) |
| P-L2, P-L4 | B2 phần 2 (CL-L) |
| T12d | B2 phần 3 (CL-T) |
| P-L5, P-L6 | B4 phần G2 (CL-N) |
| Quan sát thêm: tiếng "bụp" và "lóc", vòng nước lúc phao chìm, fight quẫy lặp | B2 phần 1, 2; câu hỏi CL mục 5 |
| Câu hỏi CL mục 5: câu 1–6, 8 | Cuối B2, trước phần I |
| Câu hỏi CL mục 5: câu 7 (phần nhóm) | B4, sau G2 |

**DN (ngày/đêm).**

| Câu hỏi | Nơi trả |
|---|---|
| Q1 (tự nhận ra cá đổi theo buổi), Q4 (người mới vào lúc đêm có cá trong 3 phút) | B3 A |
| Q5 (gợn mưa hay lăn tăn) | B3 C |
| Q2 (tỉ lệ giật trúng đêm, mưa so với ngày quang), Q3 (không ai nói "tối quá") | B3 A, B, D |
| S1–S6 | B3, đúng chỗ như DN mục 5 |
| "Ban đêm dễ hơn một cách phi lý không" (PLAN.md mục 15 Phase 6; `day-night-weather.md` mục 10) | B3, câu thêm S5b (mục 3.4). DN chưa có câu này |

**Phase 4 (hai người cùng hồ).** Không có kịch bản người thật. Gói viết phần G1 (mục 3.5) từ các deliverable của PLAN.md mục 15 Phase 4 và các mục kiểm của `apps/web-game/scripts/two-players.mjs`:

| Tiêu chí | Nơi trả |
|---|---|
| Hai phiên trình duyệt khác nhau vào cùng một hồ (PLAN.md mục 3.3) | B4 G1, mỗi người một máy |
| Nhìn thấy nhau, thấy tên hiển thị | B4 G1, quan sát và câu hỏi |
| Thấy hoạt động câu của người khác (phao, dây, trận kéo, thông báo hồ khi có cá lên bờ) | B4 G1 |
| Kết quả do server xác nhận và được lưu | B4 G1: xuất `catch_records`; mỗi người mở sổ cá J |
| FPS trên GPU thật | B0 và cột FPS ở mọi buổi |
| Có nên cho ân hạn sau khi tab hiện lại không (`phase-4-multiplayer.md` mục 19, cuối) | B4 G1, bước tuỳ chọn |
| Mất mạng giữa trận | **Không làm với người thật.** Rút mạng trên máy người chơi khó kiểm soát; `two-players.mjs` đã kiểm mục này (hai Chrome riêng, 34 ĐẠT / 0 KHÔNG ĐẠT, SwiftShader) |

**CROWD (tranh cá).**

| Tiêu chí playtest của CROWD | Nơi trả |
|---|---|
| 1. 3–8 người thật ngồi cách nhau 6–12 m trong 20 phút; không ai nói "hết cá" hay bỏ chỗ vì chờ quá 3 phút; ≥ 2/3 nhận ra ngồi xa thì nhanh hơn | B4 G1 |
| 2. Log server: ghế giữa chờ quá 180 s ≤ 12 % số lượt | B4 G1, từ cột [server] (mục 5) |
| 3. Không ai tìm ra cách ném lại hay đứng cụm để câu nhanh hơn câu một mình | B4 G1 quan sát; so với log câu một mình ở B1, B3 |
| Chu kỳ ném lại thật, dùng để đặt lại mục tiêu đuôi (CROWD mục "Đuôi chờ khi đông", hướng đã chọn 2026-12-14) | Lượt `RETRIEVED` không có cắn ở B1, B2, B3, B4 |

**J5 (sổ cá, Phase 5).**

| Quan sát | Nơi trả |
|---|---|
| ≥ 50 % người chưa bắt được trắm ra mép sậy trong 10 phút sau khi đọc gợi ý trong sổ | B3 A (mục 3.4). Không đo ở B1, vì ở B1 B người điều phối chỉ chỗ sậy |
| Khi hỏi vì sao muốn chơi tiếp, đa số nhắc tới ô trống hoặc ô Cúp | Mã hoá câu trả lời S1 của B3 và câu 1 của B1; không thêm câu hỏi |
| Sau bao lâu người chơi thấy "đã xong" sổ cá | **Gần như chắc không đo được.** Tiến trình kéo dài khoảng 1–1,5 giờ (mô phỏng, CLAUDE.md), còn B3 A chỉ có 40 phút dữ liệu thật. B1 và B2 chạy trên fixture có ô cá lóc. Chỉ ghi nếu người chơi tự nói |

**Nợ phụ khác** (backlog, Phase 3 và cổng đọc được):

| Việc | Nơi trả |
|---|---|
| 8–12 dấu hiệu mặt nước mỗi phút có quá dày không | B1 câu 4 |
| Gợn lăn tăn ở xa trên GPU thật | B1 A (quan sát dấu hiệu) |
| Ném phao lên phao người khác để phá | B4 G1: chỉ quan sát, không gợi ý |
| Bóng cá ban ngày âm u và mưa | B1 H |

### 1.3. Bị bỏ hoặc chưa có chỗ

| Mục | Lý do |
|---|---|
| FIGHT C, tự chọn chỗ khi đoán loài | 3S thay bằng fixture cân bằng để đủ ba loài |
| FIGHT, "còn giống cảm giác prototype không" | Không ai trong nhóm chính được dự kiến là đã chơi prototype |
| Phase 4, mất mạng giữa trận với người thật | Đã kiểm tự động; khó làm an toàn trên máy người chơi |
| J5, "đã xong sổ cá sau bao lâu" | Thời lượng chơi dữ liệu thật quá ngắn |
| Hiệu chỉnh sàn 20 px bằng người nhìn (backlog, "Từ review đối kháng cổng đọc được") | Đây là bài thử phát hiện bắt buộc chọn trên ảnh crop, không phải playtest chơi game. Chưa có kịch bản |
| Mưa vừa, sương | DN mục 7: chỉ thử mưa to |
| Đuôi chờ ban đêm khi đông người | Chỉ đo được nếu người dùng chọn nhánh đêm cho G1 (mục 0 điểm 4) |

## 2. Tổ chức

### 2.1. Người chơi: hai nhóm

Hai kịch bản đều cần **người mới**, mà một người chỉ mới được một lần:
- 3S A đo "người mới có cá đầu tiên trong 3 phút" ban ngày (ghim bằng K1).
- DN A đo cùng tiêu chí khi vào hồ lúc đêm (Q4), và cần người chưa từng được gợi ý về giờ trong ngày (Q1).

Vì vậy gói chia hai nhóm:

| Nhóm | Số người | Điều kiện | Chơi các buổi |
|---|---|---|---|
| Chính, N1–N5 | ≥ 5 (P1–P6 của câu đáy cần ≥ 5, `bottom-fishing.md` mục 8) | Người ngoài đội nếu muốn tính cho Phase −1 (mục 0 điểm 2). Hồ sơ theo 3S mục 3 | B1 → B2 → B4 |
| Ngày/đêm, P1–P3 | ≥ 3 người ngoài đội, 4–6 thì tốt hơn (DN mục 3) | Chưa chơi game này lần nào; không dự B1, B2 | B3 → B4 |

Tổng cộng **8 người ngoài đội**, tối thiểu.

**Phương án thiếu người (chỉ có 5 người).** Năm người làm B1 → B3 → B2 → B4. B3 đặt trước B2 vì CL-T và CL-N cho thấy cá đổi lúc chạng vạng, và sẽ lộ Q1. Cái giá:
- Q4 không đo được, vì không ai còn là người mới.
- Q1 đo trên người đã chơi B1; DN mục 3 cho phép, nhưng phải tách riêng khi phân tích.
- Mỗi người chơi thêm khoảng 70 phút (thời lượng của DN).

### 2.2. Các buổi

| Buổi | Ai | Thời lượng | Máy | Cấu hình |
|---|---|---|---|---|
| B0. Chuẩn bị | Người điều phối, một mình | khoảng 20 phút (CK mục 4), cộng phần thêm ở mục 3.1 (ước lượng 60–90 phút) | Mọi máy chơi | K1, K5, CL-D; mở thử CL-L, CL-T, CL-N, DN-1; K1 qua LAN |
| B1. Ba loài | Từng người N1–N5, một mình | khoảng 100 phút, cộng nghỉ ≥ 10 phút (3S mục 4) | Một máy GPU | K1 → K2 → K3 → K4 → K5 |
| B2. Cá lóc và mồi | Từng người N1–N5, một mình | 45–65 phút (CL mục 3) cộng khoảng 20 phút phần I (3S mục 4) | Một máy GPU | CL-D → CL-L → CL-T → K6 |
| B3. Ngày/đêm | Từng người P1–P3, một mình | khoảng 70 phút, 62 phút nếu bỏ D (DN mục 4) | Một máy GPU | DN-1 → DN-2 → (DN-3) |
| B4. Nhóm | Mọi người đã xong buổi cá nhân, cùng lúc | 20 phút G1 (CROWD) cộng 20 phút G2 (CL), cộng dựng LAN, đổi cấu hình và câu hỏi (ước lượng 25–35 phút) | ≥ 3 máy GPU, mỗi máy một người | K1 (hoặc nhánh đêm) → CL-N |

### 2.3. Thứ tự bắt buộc giữa các buổi

| Ràng buộc | Lý do |
|---|---|
| B1 trước B2, với từng người N | CL mục "Chạy SAU buổi ba loài": P-L1 so với độ chính xác của chính người đó ở 3S C |
| B2 phần 1 trước mọi lần người đó thấy cá lóc mà không che dòng kết quả (B2 phần 2, 3; B4 G2) | P-L1, P-L3 là thử mù bốn loài |
| B3 trước B4, với từng người P | G2 cho thấy cá đổi lúc chạng vạng, và câu P-L5 hỏi thẳng về chạng vạng; như vậy lộ Q1 |
| Nhóm P không dự hay xem B1, B2 | Họ phải còn là người mới khi vào B3 |
| B4 sau cùng | G2 cần mọi người N đã xong B2 phần 1, mọi người P đã xong B3 |
| Trong B1: A, B trước C, D, G | Có chủ ý trong 3S: người chơi học loài qua dòng kết quả ở A, B, rồi mới đoán mù |
| Trong B3: A → C → B cố định | DN mục 4: A là lần đầu người chơi thấy game; C kiểm Q5 trước khi người chơi câu trong mưa |
| Trong B2: phần 1 → 2 → 3 | CL mục 4: phần 2 dạy cách câu cá lóc |

### 2.4. Quy tắc chung (giữ nguyên các kịch bản gốc)

- **Không hướng dẫn trước.** Chỉ nói đúng câu mà kịch bản gốc cho phép: 3S E bước 1, 3S D bước 2, CL "Hồ hôm nay có thêm một loài cá mới", DN A bước 4. Kẹt quá 2 phút ở cùng một việc thì gợi ý đúng một câu, và ghi lại câu đó.
- **Thử mù đoán loài** bằng giấy che dòng kết quả (3S mục 7). Che ở 3S C, D, G và CL phần 1. Nhắc không mở sổ cá J ở các phần đó.
- **Bấm giờ tới con cá đầu tiên** ở B1 A (3S A bước 2) và B3 A (DN 4.1 bước 5).
- **Mỗi loài ít nhất hai cú** trong phần đoán loài câu phao (mục 3.2).
- **Quan sát lúc chán, bối rối, kêu lên, ngả người ra sau** ở mọi phần. Ghi phút và nguyên văn.
- **Thêm do gộp:**
  - Người đang chờ không xem màn hình người khác chơi.
  - Dặn mọi người không kể cho nhau về game cho tới khi xong B4. Hai nhóm dự chung B4, và nhóm P không được biết trước về loài, chỗ hay buổi.
  - Mỗi tài khoản chỉ dùng cho một người: `n1`…`n5` (3S mục 3), `p1`…`p3` (mới, theo DN mục 3). Tài khoản thử của người điều phối không bao giờ đăng nhập khi B4 đang chạy: phòng chỉ có 8 chỗ, đúng bằng 8 người chơi.

### 2.5. Lịch mẫu (ước lượng)

Một người điều phối, một máy chơi cho các buổi cá nhân:

| Ngày | Việc | Thời gian của người điều phối (ước lượng) |
|---|---|---|
| 1 | B0; B1 với N1, N2 | khoảng 1,5–2 giờ cộng 2 × 2 giờ |
| 2 | B1 với N3, N4, N5 | 3 × 2 giờ |
| 3 | B2 với N1–N5 | 5 × 65–85 phút cộng thời gian dựng giữa hai người |
| 4 | B3 với P1–P3; B4 | 3 × khoảng 70 phút cộng 65–75 phút |

- Mỗi người N đến **3 lần** (B1, B2, B4), hoặc **2 lần** nếu B1 và B2 cùng ngày với một khoảng nghỉ dài (ước lượng ≥ 60 phút; kịch bản gốc không nói).
- Mỗi người P đến **1 lần** nếu B3 và B4 cùng ngày, với B3 làm trước.
- Có hai người điều phối và hai máy chơi thì chạy hai trạm song song, còn khoảng 2–3 ngày. Trạm thứ hai cần:
  - server, Vite và thư mục dữ liệu riêng, ví dụ `PT=$HOME/ufj-playtest-2`, cổng 18098 và 5216;
  - tốt nhất một database riêng (`ufj_fixture2`). Hai server trên cùng `ufj_fixture` **chưa chạy thử**.
  - Mỗi người N làm B1 và B2 ở cùng một trạm, để tài khoản và sổ cá của họ ở cùng database.

## 3. Từng buổi

### 3.1. B0. Chuẩn bị (người điều phối, một mình)

Như CK mục 1 (một lần) và CK mục 4 (trước buổi). Thêm do gộp:

1. **Kiểm fixture.** Vòng lặp ở CK mục 1 thiếu cấu hình của DN. Thêm `weather-clear` và `weather-heavy-rain` vào danh sách.
2. **Thử LAN cho B4. Bắt buộc, vì chưa ai chạy cấu hình này** (CL phần nhóm, bước 1):
   - Vite có `--host 0.0.0.0`.
   - `WS_ALLOWED_ORIGINS` có địa chỉ IP của máy chủ.
   - Mỗi máy chơi mở `http://<IP-máy-chủ>:5215`, đăng nhập bằng một tài khoản thử, và thấy nhân vật của nhau.
   - Dán LOG trên một máy từ xa, câu một lượt, `__ptlog.summary()` in một dòng.
   - Đăng xuất mọi tài khoản thử khi xong.
3. **FPS trên GPU thật:**
   - Trên máy có repo: `cd apps/web-game && node scripts/fps.mjs <thư mục> --mode=headed --quality=low,high` (cần `make web`).
   - Trên các máy chỉ có trình duyệt: đọc ô FPS ở góc trái trên khi đứng ở bờ, khi chờ phao, ở K5 (đêm mưa) và trong một trận kéo; ghi Low và High.
   - Ghi kết quả vào `docs/playtests/2026-12-17-results/setup/`.
4. **Nghe** theo CK mục 4: chuông (tinh, keng, cạch), mưa, âm nền đêm. Thêm tiếng "bụp" và "lóc" của cá lóc ở CL-D. Lỗi âm thanh ghi riêng, không phải dữ liệu người chơi.
5. **Mở trang một lần với các cấu hình chưa ai mở trên trình duyệt.** CK (mục cuối) ghi: chưa mở trang với K5, CL-T, CL-N, CL-L; DN không ghi lần chạy thử nào. Với mỗi cấu hình CL-L, CL-T, CL-N, DN-1, DN-2: dựng, mở trang, kiểm `__ufjDebug.sky()` khớp bảng mục 4, câu một lượt. Dùng tài khoản thử.
6. **Dán giấy che** theo 3S mục 7, chụp màn hình kiểm.

### 3.2. B1. Ba loài (N1–N5, từng người)

Chạy đúng 3S mục 4, lượt 1 và lượt 2, với cấu hình K1 → K2 → K3 → K4 → K5 (3S mục 2) và bảng câu hỏi 3S mục 5. Thay đổi do gộp:

- **Phần I chuyển sang cuối B2.** Lý do: B1 đã khoảng 100 phút; I là phần ưu tiên thấp nhất của 3S (mục 0) và không phải cổng; K6 là dữ liệu thật, không lộ gì cho phần đoán mù.
- **Phần C: mỗi loài ít nhất hai cú.** 3S C chỉ đòi "ít nhất 6 lượt". Gói thêm điều kiện của FEEL C: chơi tới khi có ≥ 6 lượt **và** mỗi loài ≥ 2 cú cắn, trần 10 phút như 3S C bước 4. Người điều phối theo dõi loài trên màn hình của mình, bằng `__ptlog.summary()` hoặc bộ ghi phía server khi có. Hết 10 phút mà vẫn thiếu thì ghi số thật.
- **Đặt nhãn LOG** theo dạng `__ptlog.player = 'N1'; __ptlog.part = 'B1-A/K1';`, để log của mọi buổi đọc chung được.
- **Phase −1, nhánh (a):** ghi rõ người đó có phải người ngoài đội không (cột hồ sơ ở mục 5.2).

### 3.3. B2. Cá lóc và mồi (N1–N5, từng người)

Thứ tự trong buổi:

1. **CL phần 1** (CL-D), như CL mục 4. Nói trước đúng một câu: "Hồ hôm nay có thêm một loài cá mới."
2. **CL phần 2** (CL-L).
3. **CL phần 3** (CL-T), dựng đúng lúc người chơi sẵn sàng (CL phần 3, bước 1).
4. **Câu hỏi CL mục 5**, câu 1–6 và 8. Câu 7 chuyển sang B4.
5. **3S phần I** (K6), như 3S phần I và CK mục 5b. Người lẻ dùng mồi cám trước, người chẵn dùng ngô trước.
6. Câu hỏi của 3S phần I (bước 4–6).

Thay đổi do gộp:
- **Phần nhóm của CL chuyển sang B4 (G2).** Lý do: mọi người N phải xong phần 1 trước khi thấy cá lóc mà không che dòng kết quả; nhóm P vào được cùng lúc.
- **Phần I ở cuối buổi**, để bỏ được đầu tiên khi thiếu giờ.
- Nếu B2 cùng ngày với B1: nghỉ dài giữa hai buổi (ước lượng ≥ 60 phút).

CL không có thứ tự bỏ phần. Đề xuất của gói, cần người dùng chốt: bỏ I trước, rồi rút phần 2 về đúng 18 phút thay vì trần 30 phút (ghi số cú cá lóc thật). Phần 1 và phần 3 giữ, vì P-L1, P-L3 có ngưỡng, còn T12d chặn việc đưa cá lóc vào hồ thật.

### 3.4. B3. Ngày/đêm (P1–P3, từng người)

Chạy đúng DN mục 4: A (DN-1, 40 phút) → đổi cấu hình → C (DN-2, 3 phút) → B (DN-2, 10 phút) → D (DN-3, tuỳ chọn, 8 phút) → câu hỏi DN mục 5. Mỗi người một mình trong hồ (DN mục 2). DN-1 dựng ngay trước khi người chơi ngồi vào máy.

Thêm do gộp, mỗi điểm đều không đổi lời dặn của DN:

- **Muốn câu tiếp (PLAN.md mục 3.3).** Ngay sau con cá đầu tiên ở phần A, hỏi như 3S A bước 4: "Bạn có muốn câu tiếp không?" Ghi riêng khỏi B1, vì nhóm này vào hồ lúc đêm (mục 0 điểm 6).
- **Sổ cá (J5).** Trong phần A, ghi:
  - lúc người chơi tự mở J;
  - họ có đọc gợi ý nơi sống không;
  - nếu chưa bắt được trắm: trong 10 phút sau khi đọc gợi ý, họ có ra mép sậy không (vị trí theo mục 5.3).
  Không gợi ý mở sổ.
- **Câu S5b**, hỏi sau S5: "So với ban ngày, ban đêm câu dễ hơn, khó hơn hay như nhau? Có chỗ nào bạn thấy không hợp lý không?" Ghi nguyên văn. Câu này lấy từ `day-night-weather.md` mục 10 ("playtest phải hỏi người chơi có thấy ban đêm 'dễ hơn' một cách phi lý không").
- **Nhãn LOG:** `__ptlog.player = 'P1'; __ptlog.part = 'B3-A/DN-1';`.

**Phase −1 nhánh (b), khối P0 (chỉ khi người dùng chọn).** FEEL mục 4, khoảng 20 phút mỗi người, chạy trên `prototypes/feel/`, không cần server. Đặt ở đâu:
- **Với ≥ 3 người ngoài đội mới**, không thuộc N hay P: lúc nào cũng được, trên máy riêng. Thêm 3 người, mỗi người khoảng 20 phút.
- **Với người N:** chỉ đặt ở cuối B2, sau mọi phần đoán mù. FEEL B cho thấy tên loài với loài cố định, và tín hiệu cắn của game thật được kiểm bằng vector sinh từ prototype (`make-fight-vectors`), nên hai bên cho cùng kiểu tín hiệu phao. Đặt trước sẽ tập cho người chơi trước 3S C và CL phần 1. Cái giá: lúc đó họ không còn là người mới, nên "cá đầu tiên trong 3 phút" của FEEL không còn ý nghĩa; chỉ còn câu "vui không" và đoán mù trên prototype.

### 3.5. B4. Nhóm (mọi người, cùng lúc)

Cần ≥ 3 máy GPU, mỗi máy một người, loa hoặc tai nghe riêng (nên dùng tai nghe vì ngồi chung phòng). LAN như đã thử ở B0. Mỗi máy dán LOG. Nhiều hơn số máy thì chia thành lượt, mỗi lượt ≥ 3 người. Ghi ai chơi lượt nào.

#### G1. Hai người trở lên cùng hồ, và đông người (Phase 4, CROWD), 20 phút

Đây là phần mới. Không kịch bản gốc nào có nó.

Cấu hình: **K1** (dữ liệu thật, ban ngày ghim), dựng bằng `pt_data long-day-clear 0.175`. Nhánh đêm, nếu người dùng chọn (mục 0 điểm 4): `pt_data weather-clear 0.75`, dữ liệu thật với ngày 2 400 s. Khi đó 20 phút của G1 gồm khoảng 10 phút đêm, 6 phút bình minh và 4 phút ngày (các mốc buổi ở DN mục 2).

1. Mỗi người đăng nhập tài khoản của mình trên máy mình. Kiểm cả nhóm ở cùng một phòng: mỗi người thấy nhân vật của những người kia.
2. Người điều phối chỉ chỗ ngồi: dọc một đoạn bờ, cách nhau 6–12 m (CROWD tiêu chí 1). Ghi toạ độ từng chỗ và ai ngồi giữa.
3. Nói đúng một câu: "Mỗi người câu ở chỗ của mình 20 phút, như bình thường." Không nói gì về tranh cá, về ném lại hay về người bên cạnh.
4. Quan sát và ghi:
   - **Phase 4:**
     - có ai nhìn, chỉ tay hay nói về người khác, về phao, dây hay trận kéo của họ;
     - có ai nhắc tới dòng thông báo khi người khác kéo được cá;
     - có ai ném phao lên phao người khác (backlog Phase 3; không gợi ý).
   - **CROWD:**
     - câu "hết cá", "không có cá", "hỏng", hoặc ý tương đương, kèm phút;
     - có ai bỏ chỗ, và vì sao;
     - có ai đứng dồn lại gần nhau, hay ném lại dồn dập.
5. **Tuỳ chọn, Phase 4 (ân hạn khi tab hiện lại).** Một lần trong G1, khi một người đang kéo cá, người điều phối nhờ người đó chuyển sang tab khác khoảng 10 s (ước lượng; `two-players.mjs` dùng 30 s) rồi quay lại. Hỏi ngay: "Lúc quay lại, bạn thấy có công bằng không?" Ghi kết quả của trận đó.
6. Hết 20 phút, mỗi người lưu LOG. Hỏi riêng từng người, ghi nguyên văn:
   - "So với lúc câu một mình, câu cạnh người khác nhanh hơn, chậm hơn hay như nhau?" (CROWD tiêu chí 1: ≥ 2/3 trả lời "chậm hơn" hoặc ý tương đương.)
   - "Có lúc nào bạn nghĩ hết cá không?"
   - "Bạn thấy những người khác đang làm gì không? Thấy lúc ai đó kéo được cá không?"
7. Mỗi người mở sổ cá J, xem cá vừa bắt ở G1 có trong sổ không. Cuối B4, người điều phối xuất `catch_records` (CK mục 6).

Ngưỡng: CROWD tiêu chí 1–3. Phase 4 không có ngưỡng người thật; đạt khi mọi mục ở mục 1.2 (bảng Phase 4) được thấy và ghi lại.

#### G2. Chạng vạng với dữ liệu thật (CL phần nhóm, P-L5, P-L6), 20 phút

Chạy đúng CL mục 4, phần nhóm, bước 2–5, với **CL-N** (`pt_data snakehead-lake,ten-minute-day 0.40`). Sau đó hỏi câu 7 của CL mục 5.

Thay đổi do gộp:
- Nhóm P (P1–P3) dự G2. Họ đã bị hỏi về buổi trong ngày ở B3 (S2), nên câu trả lời P-L5 của họ phải tách riêng khi phân tích.
- Nhóm N đã đi qua chạng vạng ở mép sậy trong CL phần 3. Điều này cũng đúng ở CL gốc, vì phần 3 có trước phần nhóm.

## 4. Cấu hình server theo thứ tự dùng

Mỗi lần đổi cấu hình làm theo CK mục 3, khoảng 30 s cộng thời gian dán lại LOG. Mọi cấu hình chạy trên database `ufj_fixture` (hoặc database riêng của trạm hai), với `GAME_DATA_ALLOW_FIXTURE=1`.

| # | Buổi, phần | Mã | Dữ liệu (`pt_data`) | Mốc giờ | Đồng hồ, thời tiết |
|---|---|---|---|---|---|
| 1 | B0 | K1 | `long-day-clear` | 0,175 | Ngày 7 200 s, quang |
| 2 | B0 | K5 | `three-species-balanced,long-day-clear,weather-heavy-rain` | 0,74 | Đêm, mưa to |
| 3 | B0 | CL-D | `snakehead-lake,snakehead-d,long-day-clear` | 0,175 | Kiểm sổ cá có 4 ô |
| 4 | B0 | K1 qua LAN | `long-day-clear` | 0,175 | Thử LAN (mục 3.1 bước 2) |
| 5 | B1 lượt 1 (A, B, E) | K1 | `long-day-clear` | 0,175, dựng lại cho từng người | Dữ liệu thật, ngày, quang |
| 6 | B1 C, D, F | K2 | `three-species-balanced,long-day-clear` | 0,175 | Ngày, quang |
| 7 | B1 H1 | K3 | `three-species-balanced,long-day-clear,weather-overcast` | 0,16 | Sáng sớm, âm u |
| 8 | B1 H2 | K4 | `three-species-balanced,long-day-clear,weather-heavy-rain` | 0,175 | Ngày, mưa to |
| 9 | B1 G | K5 | `three-species-balanced,long-day-clear,weather-heavy-rain` | 0,74 | Đêm, mưa to |
| 10 | B2 phần 1 | CL-D | `snakehead-lake,snakehead-d,long-day-clear` | 0,175 | Ngày, quang |
| 11 | B2 phần 2 | CL-L | `snakehead-lake,snakehead-l,long-day-clear` | 0,175 | Ngày, quang |
| 12 | B2 phần 3 | CL-T | `snakehead-lake,weather-clear` | 0,525, dựng đúng lúc người chơi sẵn sàng | Ngày 2 400 s, khoảng 1 phút trước chạng vạng |
| 13 | B2 phần I | K6 | `bait-probe,long-day-clear` | 0,175 | Ngày, quang; mồi qua `?bait=` |
| 14 | B3 A | DN-1 | `weather-clear` | 0,80, dựng ngay trước khi người chơi ngồi | Ngày 2 400 s của dữ liệu thật, bắt đầu lúc đêm |
| 15 | B3 C, B | DN-2 | `weather-heavy-rain` | 0,25 | Ngày, mưa to |
| 16 | B3 D (tuỳ chọn) | DN-3 | `weather-heavy-rain` | 0,80 | Đêm, mưa to |
| 17 | B4 G1 | K1 qua LAN (hoặc nhánh đêm) | `long-day-clear` (hoặc `weather-clear`) | 0,175 (hoặc 0,75) | Như dòng 5 (hoặc ngày 2 400 s, bắt đầu lúc đêm) |
| 18 | B4 G2 | CL-N qua LAN | `snakehead-lake,ten-minute-day` | 0,40 | Ngày 600 s, chạng vạng sau khoảng 90 s; thời tiết theo xích thật |

Số lần đổi cấu hình trong mỗi buổi: B1 có 5, B2 có 4, B3 có 2 hoặc 3, B4 có 2. Đây cũng là số của các kịch bản gốc. Gộp không thêm lần đổi nào; phần nhóm của CL chỉ chuyển sang chạy chung với G1.

## 5. Số liệu

Nhãn nguồn của mỗi cột:
- **[server]**: server có dữ liệu này (cast, kỹ thuật, mồi, cắn, loài, kết quả, thời điểm, buổi, thời tiết, vị trí người chơi, lúc mở cửa sổ giật, dấu hiệu nó gửi). Bộ ghi phía server có ghi cột đó hay không tuỳ thiết kế đang làm.
- **[client]**: chỉ trình duyệt biết (camera, góc nhìn, inset, ngọn cần trong khung, tiếng chuông đã kêu, tắt tiếng, chất lượng, FPS, mở sổ cá). Đến từ LOG.
- **[quan sát]**: người điều phối ghi (đoán loài, câu trả lời, cảm nhận, hành vi).

### 5.0. Ghi số liệu tự động

Một bộ ghi phía server đang được thiết kế song song để tự điền các cột [server]. Lệnh bật và lệnh xuất sẽ được bổ sung vào mục này khi bộ ghi xong.

Trong lúc đó các công cụ cũ vẫn dùng được, và đủ cho mọi buổi:
- LOG (dán vào DevTools theo CK mục 5) điền gần hết các cột [server] và mọi cột [client].
- Log server của K6 có `bait_id` và loài của mọi cú cắn (CK mục 5b).
- `catch_records` xuất theo CK mục 6.

Khi đã có bộ ghi phía server, **vẫn phải dán LOG**: các cột [client] chỉ LOG có.

Giới hạn của LOG mà bộ ghi phía server sẽ gỡ được:
- LOG không có loài của cú cắn bị mất mồi (`BAIT_STOLEN`).
- LOG mất dữ liệu nếu quên dán lại sau F5.
- Ở B4, người điều phối phải dán LOG trên từng máy.

### 5.1. Bản build và cấu hình (một dòng mỗi lần dựng)

| Thời điểm dựng [server] | Buổi, phần [quan sát] | Mã cấu hình [quan sát] | `gameDataFixtures`, `gameDataSha256` [server] | `git rev-parse --short HEAD`, số file đổi [quan sát] | `originUnixS`, mốc giờ [server] |
|---|---|---|---|---|---|

Server biết lúc khởi động và dữ liệu đang chạy. Nó không biết đang ở phần nào của kịch bản, nên người điều phối ghi mốc giờ bắt đầu mỗi phần, hoặc đặt `__ptlog.part`.

### 5.2. Hồ sơ người chơi (một dòng mỗi người)

| Cột | Nguồn |
|---|---|
| Mã (N…, P…), nhóm, tài khoản | [quan sát] |
| Người ngoài đội; đã đọc thiết kế | [quan sát] |
| Đi câu thật (bao lâu một lần); game câu cá (game nào); hay chơi bằng chuột và bàn phím | [quan sát] |
| Từng chơi prototype Phase −1 | [quan sát] |
| Nghe rõ không | [quan sát] |
| Màn hình, phòng sáng hay tối | [quan sát] |
| GPU (`chrome://gpu`), chất lượng đã dùng, FPS Low / High | [client] |
| Biết cá ăn theo giờ ngoài đời (DN S6, chỉ nhóm P, hỏi cuối) | [quan sát] |

Gộp từ: 3S mục 6 "Tổng hợp theo người" (các cột hồ sơ), DN 6.1, FEEL mục 3, CL mục 6 "Có ở buổi ba loài" (suy từ nhóm).

### 5.3. Từng lượt câu (một dòng mỗi lần ném, mọi buổi)

Một bảng thay cho bảng "từng lượt" của 3S, CL, FIGHT và dữ liệu lượt của DN 6.2.

| Cột | Nguồn | Ghi chú |
|---|---|---|
| Người | [server] | Server biết tài khoản; đổi sang mã người qua bảng `users` |
| Buổi, phần | [quan sát] | Theo mốc giờ ở 5.1 hoặc `__ptlog.part` |
| Mã cấu hình | [server] | Theo thời điểm, đối chiếu 5.1 |
| Thời điểm ném | [server] | |
| Vị trí đứng (x, z) và chỗ (bến, mép sậy, thềm, mép nông…) | [server] | Chỗ suy từ vùng của khu vực |
| Điểm phao rơi, khoảng cách tới mép nước | [server] | Kiểm 3S B "ném dưới 14 m" |
| Kỹ thuật (phao, đáy) | [server] | |
| Mồi (`bait_id`) | [server] | |
| Buổi trong ngày, `dayFrac` | [server] | |
| Thời tiết | [server] | |
| Chờ (s), từ phao chạm nước tới cắn | [server] | |
| Loài cắn, kể cả mất mồi và giật trượt | [server] | LOG chỉ có loài khi giật trượt hoặc có kết quả |
| Kết quả (`LANDED`, `LINE_BREAK`, `HOOK_LOST`, `MISS_EARLY`, `MISS_LATE`, `BAIT_STOLEN`, `RETRIEVED`, `ABANDONED`) | [server] | |
| Thu cần không có cắn: thời gian từ lúc ném tới lúc thu | [server] | Dữ liệu P8 và T12d; LOG tính bằng `tResult − tCast` |
| Thời điểm giật, so với cửa sổ (sớm, đúng, muộn) | [server] | |
| Cá lóc: giật lúc phao chìm, sau khi nổi lại, hay muộn; nổi lại → giật (ms) | [server] | Server đo từ lúc cửa sổ mở, theo giờ server. LOG đo từ tiếng "lóc" (`surfaceToStrikeMs`), theo giờ client |
| Fight (s), cân nặng | [server] | |
| Dấu hiệu mặt nước server gửi cho người này trước cú cắn, theo loại | [server] | Server biết đã gửi gì, không biết người chơi có thấy không |
| Người chơi có nhìn, chỉ hay nói về dấu hiệu | [quan sát] | |
| Keng đầu tiên → giật (ms) | [client] | Luật chuông chạy ở client trên tín hiệu ngọn cần của server (`bell.mjs`); `heavyToStrikeMs` của LOG |
| Inset lúc giật; ngọn cần trong khung lúc giật; góc nhìn lúc giật | [client] | P3; góc nhìn thứ nhất |
| Âm thanh bật hay tắt; chất lượng; FPS | [client] | P6 (phần F); FPS dưới 20 thì ghi và đổi máy |
| Đoán loài ngay sau tín hiệu (phao hoặc chuông) | [quan sát] | 3S C, D, G; CL phần 1 |
| Đoán loài sau fight | [quan sát] | |
| "Vì mình hay vì game" | [quan sát] | CL P-L4 |
| Giật vì tưởng nghe chuông (âm nền, mưa) | [quan sát] | 3S G bước 3; server chỉ biết có cú giật lúc không có cắn |

### 5.4. Vị trí theo thời gian

| Thời điểm | Người | x, z, chỗ | Phase câu (chờ, cắn, kéo) | Buổi, thời tiết | FPS |
|---|---|---|---|---|---|
| [server] | [server] | [server] | [server] | [server] | [client] |

Dùng cho: P-L6 (ai ở mép sậy lúc chạng vạng), T12d (lọc lượt ở mép sậy), DN Q1 (đứng đâu, ném xa hay gần lúc chạng vạng; DN mục 7), J5 (ra mép sậy trong 10 phút sau khi đọc gợi ý), CROWD (toạ độ chỗ ngồi, ai ở giữa). Thay cho `__ptlog.track` và bảng phút của CL phần nhóm. Người điều phối vẫn ghi tay mỗi phút ở G2, như CL bước 4, cho tới khi bộ ghi server xong.

### 5.5. Quan sát và câu trả lời (nguyên văn)

| Người | Buổi, phần | Phút | Buổi trong ngày, thời tiết | Làm gì | Nói gì (nguyên văn) | Câu hỏi số (3S, CL, DN, G1) |
|---|---|---|---|---|---|---|
| [server] | [quan sát] | [server] | [server] | [quan sát] | [quan sát] | [quan sát] |

Gộp DN 6.3 và phần ghi chú của 3S, CL. Tách điều người chơi **làm** khỏi điều họ **nói** (DN 6.3). Gồm cả:
- [client] lúc tự bấm B, V, J (người điều phối thấy trên màn hình);
- [quan sát] lúc cá đứng ở mép nước, lúc chán hay bối rối.

### 5.6. Phần C của B3 (gợn mưa hay lăn tăn)

Giữ đúng DN 6.4 và bộ đánh dấu DN 4.5. Nguồn:
- mỗi lần nói "cá": [quan sát] (người điều phối bấm Insert);
- số dấu hiệu đang hiện, theo hình dạng: [client] (`__dnmarks`). Server biết dấu hiệu đã gửi, nhưng không biết lúc người điều phối bấm phím.

### 5.7. Chỉ số theo người (tính khi phân tích, không điền lúc chơi)

| Chỉ số | Từ | Nguồn | Ngưỡng |
|---|---|---|---|
| Vào hồ → cá đầu tiên; ném đầu → cá đầu tiên | B1 A; B3 A (Q4) | [server] | 3S mục 8; DN Q4 |
| Muốn câu tiếp sau cá đầu tiên | B1 A; B3 A (tách riêng) | [quan sát] | 3S mục 8 |
| Đứt dây, sổng, giật sớm, giật muộn, mất mồi | Mọi buổi | [server] | |
| Đoán loài câu phao: đúng / tổng, theo loài, sau tín hiệu và sau fight | B1 C | [quan sát] cộng loài [server] | 3S mục 8 |
| P1 (chuông), P3, P4 | B1 D | [quan sát], [client], [server] | 3S mục 8 |
| P2 | B1 E | [server] (kỹ thuật), [quan sát] (lý do) | 3S mục 8 |
| P5, P6 | B1 G, F | [server], [client] (tắt tiếng), [quan sát] | 3S mục 8 |
| Bóng cá H1, H2 | B1 H | [quan sát], [client] (FPS) | 3S mục 8 |
| P-L1…P-L4 | B2 phần 1, 2 | [quan sát], [server] | CL mục 8 |
| T12d | B2 phần 3 | [server] | Chỉ quan sát |
| P-B1, P-B3 | B2 phần I | [server] (loài theo mồi, từ log server), [quan sát] | 3S phần I |
| DN Q1, Q3, Q5 | B3 | [quan sát]; Q5 thêm [client] | DN mục 1 |
| DN Q2: tỉ lệ giật trúng theo buổi và thời tiết | B3 | [server] | DN mục 1, 6.2 |
| J5: ra mép sậy sau khi đọc gợi ý; lý do muốn chơi tiếp | B3 A | [client] (mở J), [server] (vị trí), [quan sát] | J5 |
| P-L5, P-L6 | B4 G2 | [quan sát], [server] (vị trí) | CL mục 8 |
| CROWD: ghế giữa chờ > 180 s; "hết cá"; nhận ra ngồi xa nhanh hơn | B4 G1 | [server]; [quan sát] | CROWD tiêu chí 1–3 |
| Chu kỳ ném lại khi chưa có cắn: phân bố, theo người và theo buổi | B1, B2, B3, B4 | [server] | Chỉ ghi lại (3S mục 8, dòng cuối) |
| Phase 4: thấy nhau, thấy hoạt động, thông báo hồ, cá được lưu, FPS | B4 G1 | [quan sát], [server], [client] | Mục 1.2, bảng Phase 4 |
| Âm thanh giúp ích, khó chịu, không nghe thấy | B1, B3 | [quan sát] | 3S mục 8 |
| Góc nhìn thứ nhất (lúc nào dùng) | B1 | [client] | Chỉ quan sát |

## 6. Thời gian và cắt bớt

### 6.1. Ước lượng

| | Thời lượng | Nguồn |
|---|---|---|
| Mỗi người N | B1 khoảng 110 phút (100 + nghỉ 10) + B2 65–85 phút + B4 65–75 phút = **khoảng 240–270 phút**, chia 2–3 lần đến | 3S mục 4; CL mục 3; 3S mục 4 (phần I); B4 ước lượng |
| Mỗi người P | B3 62–70 phút + B4 65–75 phút = **khoảng 127–145 phút**, 1 hoặc 2 lần đến | DN mục 4; B4 ước lượng |
| B0 | khoảng 20 phút (CK mục 4) + LAN, FPS, mở thử cấu hình, giấy che (ước lượng 60–90 phút) | |
| Mỗi lần B1 | khoảng 110 phút + dựng cho người kế (ước lượng 10 phút) | |
| Mỗi lần B2 | 65–85 phút | |
| Mỗi lần B3 | 62–70 phút + dựng DN-1 ngay trước người chơi (ước lượng 5 phút) | |
| B4 | 65–75 phút với ≥ 3 máy (ước lượng) | |
| Người điều phối, tổng | **khoảng 21–24 giờ** với một trạm (ước lượng: 5 × B1, 5 × B2, 3 × B3, B4, B0) | |

Nhánh (b) của Phase −1 thêm khoảng 20 phút mỗi người làm FEEL (FEEL mục 4).

### 6.2. Bỏ phần nào khi thiếu giờ

Trong từng kịch bản, giữ thứ tự gốc:
- **3S** (mục 0): bỏ I trước, rồi F, rồi G, rồi H, rồi E, rồi D, rồi C. A và B không bỏ.
- **DN**: bỏ D (tuỳ chọn). A → C → B là thứ tự cố định, không bỏ.
- **CL**: không có thứ tự bỏ phần. Đề xuất ở mục 3.3, cần người dùng chốt.

Giữa các kịch bản (đề xuất của gói, cần người dùng chốt; nguyên tắc là phần trả nợ cổng bỏ sau phần chỉ quan sát):
1. 3S I (không phải cổng; 3S ghi "bỏ đầu tiên").
2. DN D (tuỳ chọn).
3. Bước ẩn tab của G1 (tuỳ chọn).
4. 3S F, G, H, theo thứ tự đó.
5. CL phần 2 rút về 18 phút.
6. G2 (P-L5 có ngưỡng; P-L6 chỉ quan sát).
7. 3S E, D, C, theo thứ tự đó.

Không bỏ: B1 A và B (ba tiêu chí mục 3.3, Phase −1 và 2–3), B3 A, C, B (cổng ngày/đêm), G1 (cổng Phase 4), CL phần 1 và 3 (P-L1, P-L3, và T12d chặn cá lóc vào hồ thật).

Thiếu người thì xem phương án thiếu người ở mục 2.1, không bỏ phần.

## 7. Sau buổi thử

Lưu theo thư mục của kịch bản gốc, để `/playtest phân tích` chạy được trên từng thư mục:

| Phần | Thư mục |
|---|---|
| B1; B2 phần I | `docs/playtests/2026-12-09-results/three-species/` (CK mục 7) |
| B2 phần 1–3; B4 G2 (`group-N-<người>.json`) | `docs/playtests/2026-12-09-results/snakehead/` (CK mục 7) |
| B3 | `docs/playtests/2026-12-16-day-night-results/<người>/` (DN 6.5) |
| B4 G1; B0 (LAN, FPS, lỗi âm thanh) | `docs/playtests/2026-12-17-results/group/`, `docs/playtests/2026-12-17-results/setup/` |
| Log của bộ ghi phía server, khi có | Cùng thư mục với phần tương ứng; lệnh bổ sung ở mục 5.0 |

Phân tích theo thứ tự:
1. `/playtest phân tích` cho `three-species/`. Kết quả quyết định cá lóc có vào hồ thật không (nhánh a), C+, bóng cá, cá đứng ở mép nước, và cổng Phase 2–3, Phase 6 (3S mục 9).
2. `snakehead/`. Kết quả đưa vào quyết định T12d (CL mục 9).
3. `2026-12-16-day-night-results/`.
4. `2026-12-17-results/group/`, cho cổng Phase 4 và mục tiêu đuôi chờ của P8.

Mọi thay đổi số liệu hay luật sinh ra từ kết quả đi qua `/decision`.
