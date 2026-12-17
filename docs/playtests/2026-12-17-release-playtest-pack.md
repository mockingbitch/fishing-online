# Gói playtest trước phát hành: gộp các kịch bản còn nợ

Ngày soạn: 2026-12-17 (người dùng yêu cầu gộp cùng ngày). Người dùng chốt các điểm mở cùng ngày (mục 0; PLAN.md mục 16, dòng "Gói playtest trước phát hành").
Trạng thái: **chưa thực hiện**. Tài liệu này không có kết quả hay số đo của người chơi nào.

Gói này quy định chạy phần nào, theo thứ tự nào, với ai và trên cấu hình server nào. Nội dung từng phần (lời dặn, câu hỏi, ngưỡng) vẫn nằm ở kịch bản gốc. Gói chỉ trỏ tới mục gốc và chỉ viết lại những chỗ phải đổi vì gộp. Ba kịch bản gốc (3S, CL, DN) chỉ được thêm một dòng trỏ về mục 0 của gói; ngoài dòng đó, nội dung không đổi.

Mọi thời lượng lấy từ kịch bản gốc; con số nào không có trong kịch bản gốc thì ghi **(ước lượng)**. Mọi ngưỡng là `assumed`, như ở kịch bản gốc.

## Viết tắt

| Mã | File |
|---|---|
| FEEL | `docs/playtests/2026-12-01-feel-prototype-script.md` (Phase −1, prototype; không chạy, mục 0 điểm 1) |
| FIGHT | `docs/playtests/2026-12-03-fight-fish-ai-script.md` (Phase 2–3; tự ghi là đã thay bằng 3S) |
| 3S | `docs/playtests/2026-12-09-three-species-script.md` (ba loài, fight, câu đáy, bóng cá, âm thanh, góc nhìn thứ nhất, mồi ngô) |
| CL | `docs/playtests/2026-12-09-snakehead-script.md` (cá lóc) |
| DN | `docs/playtests/2026-12-16-day-night-script.md` (ngày/đêm đồng hồ thật, mưa) |
| CK | `docs/playtests/2026-12-09-facilitator-checklist.md` (dựng máy, `pt_data`, lưu log) |
| LOG | `docs/playtests/2026-12-09-bite-logger.js` (bộ ghi lượt câu dán vào DevTools) |
| CROWD | `docs/content/fish-ai/crowding.md`, mục "Tiêu chí playtest" |
| J5 | `docs/content/progression/phase-5-journal-and-hooks.md`, mục 7 "Quan sát người thật" |

Mã người chơi: **N1–N5**, dùng ở mọi buổi, kể cả B3 (DN gốc dùng P1…). Tên thật không ghi vào repo.

Mã cấu hình server: K1–K6 giữ như 3S. Cấu hình của CL và DN được đổi tên để không trùng với mã người chơi: D, L, T, N của CL thành **CL-D, CL-L, CL-T, CL-N**; N1, N2, N3 của DN thành **DN-1, DN-2, DN-3**. Nội dung không đổi.

## 0. Đã chốt 2026-12-17 (người dùng: "làm theo đề xuất, dùng phương án 5 người")

Ghi vào PLAN.md, CLAUDE.md và backlog do phiên điều phối làm, không thuộc tài liệu này.

| # | Điểm | Đã chốt | Cái giá |
|---|---|---|---|
| 1 | Phase −1 có chạy riêng trên prototype không | **Nhánh (a).** Phần A, B, C của B1, chơi bởi người ngoài đội, là bằng chứng cho ba tiêu chí của Phase −1. Không chạy FEEL trên `prototypes/feel/` | Không có dữ liệu trên prototype. Câu "còn giống cảm giác prototype không" của FIGHT bị bỏ (mục 1.3). Người chơi phải là người ngoài đội (mục 2.1) |
| 2 | Số người | **Phương án 5 người.** N1–N5 chơi mọi buổi theo thứ tự B1 → B3 → B2 → B4. Không có nhóm ngày/đêm riêng | Xem bảng ngay dưới |
| 3 | Giờ trong ngày của G1 | **Ban ngày, ghim bằng K1** | Đuôi chờ ban đêm khi đông người, nặng nhất trong bài đo, không được đo (mục 1.3) |
| 4 | Ngưỡng và cách tính | Ngưỡng 3S mục 8 như đề xuất (`assumed`). Tiêu chí "cá đầu tiên trong 3 phút" và "muốn câu tiếp" của PLAN.md mục 3.3 chỉ lấy từ A và B (dữ liệu thật); tiêu chí "phân biệt ba loài" lấy từ C (đoán mù trên fixture cân bằng loài ở bến), gắn nhãn "fixture" trong báo cáo. Các phần fixture khác không tính cho mục 3.3. Q5 của DN đọc theo đề xuất của DN: đa số lần người chơi nói "cá" rơi vào lúc có dấu hiệu thật trên nước. Không có ngưỡng số; vẫn là `assumed` | Cách đọc tiêu chí 1 người dùng xác nhận 2026-12-17 (đoạn ngay dưới) |
| 5 | Thứ tự bỏ phần | Thứ tự giữa các kịch bản (mục 6.2) và thứ tự bỏ phần của CL (mục 3.3) chấp nhận như đề xuất | |
| 6 | Câu "muốn câu tiếp" ở B3 | Ghi riêng, không gộp vào tiêu chí "đa số muốn câu tiếp" của PLAN.md mục 3.3 | Với phương án 5 người, người trả lời không còn là người mới (đã chơi B1 khoảng 100 phút), nên câu trả lời chỉ để tham khảo |

**Cái giá của phương án 5 người (điểm 2).** Kiểm lại mọi ràng buộc thứ tự và thử mù với thứ tự B1 → B3 → B2:

| Hệ quả | Vì sao | Cách xử lý trong gói |
|---|---|---|
| **Q4 không đo được, còn nợ.** Q4 là "người mới vào hồ lúc đêm có cá đầu tiên trong 3 phút" | Không còn ai là người mới khi vào B3 | Vẫn bấm giờ tới con cá đầu tiên ở B3 A, ghi riêng, không dùng làm bằng chứng cho Q4 |
| Q1 đo trên người đã chơi B1, phải phân tích riêng | DN mục 3 cho phép người đã chơi buổi khác, với điều kiện tách riêng | Ngoài ra ghi: người đó có mở sổ cá J ở B1 không. Sổ cá hiện gợi ý theo buổi ("Feeds little at night"…) cho cả ô đã bắt lẫn ô chưa bắt (`journalModel.ts`), nên đọc sổ ở B1 là đã thấy gợi ý về Q1 |
| B3 phải đứng trước B2 | CL-T (B2 phần 3) cho thấy cá đổi ở mép sậy lúc chạng vạng, và sẽ lộ Q1. CL-N (G2) và câu P-L5 hỏi thẳng về chạng vạng | Mục 2.3 |
| Q3 và câu S4 của DN đo trên người đã bị gợi ý | B1 G là đêm mưa to, và câu 12 của 3S hỏi gần đúng chữ của Q3 ("tối quá", "mưa không thấy gì") | Ghi lại, tách riêng khi phân tích Q3 |
| Q5 đo trên người đã câu trong mưa | B1 H2 (mưa to ban ngày) và G (đêm mưa) có trước B3 C | Ghi lại khi phân tích. DN C vẫn chạy trước DN B như gốc |
| Q2 có thêm hiệu ứng quen tay | Người chơi đã câu đêm mưa ở B1 G. DN mục 7 đã nêu hiệu ứng thứ tự | Ghi lại khi phân tích |
| Mốc so sánh của P-L1 lệch | P-L1 so độ chính xác ba loài cũ ở CL phần 1 với 3S C của chính người đó. Giữa hai lần đo, B3 thêm khoảng 60 phút câu ba loài không che dòng kết quả. Người chơi có thể giỏi lên, làm P-L1 dễ đạt hơn | Ghi khoảng cách thời gian giữa B1 C và B2 phần 1. Khi phân tích, nêu rằng P-L1 có thể bị đánh giá lạc quan |
| Tiêu chí 1 của J5 gần như chắc không đo được | Tiêu chí: "người chưa bắt được trắm ra mép sậy trong 10 phút sau khi đọc gợi ý". Sau B1 B (mép sậy, khoảng 60 % trắm) và B1 C (khoảng 1/3 trắm), gần như ai cũng đã bắt được trắm, và đã biết trắm ở sậy | Vẫn ghi lúc mở J ở B3 A. Ghi "không đo được" nếu không còn ai chưa bắt được trắm |
| Sổ cá không trống ở B3 | DN mục 3 muốn tài khoản mới, sổ trống. Gói dùng `n1`…`n5` ở mọi buổi | Ghi lại. Chọn tài khoản mới cho B3 cũng không gỡ được: người chơi vẫn nhớ những gì đã thấy ở B1 |
| P-L5 đo trên người đã bị hỏi về buổi trong ngày | DN S2 ở B3 hỏi thẳng "lúc trời tối và lúc chiều thì sao" | Ghi lại khi phân tích P-L5 |
| Mỗi người chơi thêm 62–70 phút | Thời lượng của B3 (DN mục 4) | Mục 6.1 |

**Cách đọc tiêu chí 1 (người dùng xác nhận 2026-12-17, "làm theo đề xuất").** Phần A và B không có đoán mù (người chơi đọc được tên loài ở dòng kết quả), nên tiêu chí "phân biệt ba loài" lấy từ phần C, như 3S mục 1, và gắn nhãn "fixture" trong báo cáo. Hai tiêu chí còn lại lấy từ A và B. Cách đọc này cũng áp cho bằng chứng Phase −1 (điểm 1: A, B, C).

## 1. Nợ playtest và nơi trả

### 1.1. Theo cổng (CLAUDE.md, mục Trạng thái)

| Nợ | Nguồn câu hỏi | Trả ở |
|---|---|---|
| Phase −1: cảm giác với người thật, ba tiêu chí PLAN.md mục 3.3 | FEEL | B1 phần A, B, C (mục 0 điểm 1) |
| Phase 2–3: cảm giác fight, khác biệt ba loài | FIGHT, thay bằng 3S | B1 (A, B, C) |
| Phase 4: hai người thật cùng hồ (PLAN.md mục 3.3); FPS trên GPU thật | PLAN.md mục 15 Phase 4; `docs/design/phase-4-multiplayer.md` mục 19 | B4 phần G1. FPS: B0 và mọi buổi |
| Phase 5: sổ cá chưa playtest, âm thanh chưa ai nghe | J5 | B1 A, B, E và B3 A (chỉ ghi khi người chơi tự mở J). Tiêu chí 1 của J5 gần như chắc không đo được (mục 0) |
| Phase 6: ngày/đêm | DN | B3. **Q4 còn nợ** (mục 0) |
| Phase 6: câu đáy P1–P6 | 3S (D, E, F, G) | B1 |
| Phase 6: góc nhìn thứ nhất | 3S | B1 A, E |
| Phase 6: cá lóc P-L1…P-L6, T12d | CL | B2 (phần 1–3), B4 phần G2 (nhóm) |
| Phase 6: mồi theo loài P-B1 | 3S phần I | B2, cuối buổi |
| Phase 6: âm thanh chuông và mưa | 3S, DN | B0 (người điều phối nghe trước), B1 D, F, G, B3 B, D |
| Phase 6: cá vẽ ra đứng im ở bờ (PLAN.md mục 16.1) | 3S mục 1, "Cá lúc kéo vào bờ" | B1 (câu hỏi sau lượt 1), ghi thêm ở mọi buổi |
| Tranh cá: đuôi chờ khi cả nhóm ném lại sau 45–60 s, chấp nhận tạm 2026-12-17 | CROWD; PLAN.md mục 16 dòng "Cá trong hồ" | B4 phần G1, ban ngày. Chu kỳ ném lại khi câu một mình: log của B1, B3, B2 |

### 1.2. Từng câu hỏi và tiêu chí của kịch bản gốc

**FEEL (Phase −1).** Nội dung đã nằm trọn trong 3S; khác biệt duy nhất là bản build (prototype grey-box so với game thật). FEEL không chạy (mục 0 điểm 1).

| Mục FEEL | Nơi trả | Ghi chú |
|---|---|---|
| Ba tiêu chí mục 3.3 (FEEL mục 1, 7) | B1 A (cá đầu tiên, muốn câu tiếp), B1 C (phân biệt loài) | Ngưỡng ở 3S mục 8, giống FEEL mục 7 trừ vế "tất cả, nếu chỉ có 3 người". Tính cho Phase −1 (mục 0 điểm 1). Tiêu chí 1 đo trên fixture: xem điểm cần xác nhận ở mục 0 |
| Phần A, chơi tự do và các quan sát | B1 A | 3S A giữ đủ các quan sát của FEEL A |
| Phần B, từng loài, mỗi loài ít nhất hai lần | B1 B và C | Game thật không có phím cố định loài. Gói thêm điều kiện "mỗi loài ≥ 2 cú" vào phần C (mục 3.2) |
| Phần C, thử mù, đoán sau phao và sau fight | B1 C | Thử mù bằng giấy che (3S mục 7) thay cho phím B, R của prototype |
| Câu hỏi 1–9 | B1, câu hỏi 3S mục 5 | 1→1; 2, 3→2; 4, 5, 7→6; 6→8; 8, 9→14 |
| Bảng thống kê Tab, chép JSON | Thay bằng LOG và bộ ghi phía server (mục 5) | Game thật không có bảng này |

**FIGHT (Phase 2–3).** Đã được 3S bao trùm. Đối chiếu từng mục:

| Mục FIGHT | Trong 3S | Khác biệt |
|---|---|---|
| Câu hỏi 1 (fight vui không, hiểu vì sao mất cá) | mục 1 "Fight"; A; câu 1, 2, 6 | Không |
| Câu hỏi 1, vế "còn giống cảm giác prototype không" | Không có | Chỉ trả lời được nếu người chơi từng chơi prototype. 3S ghi cột "từng chơi prototype". Bỏ (mục 1.3) |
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
| Ném lại khi chưa có cá cắn (dữ liệu P8, 3S mục 8 dòng cuối) | Log của B1, B3, B2 (mục 5) |
| Sổ cá J (3S mục 1, "Không kiểm trong buổi này") | B1 A, B, E (chỉ ghi lại; ghi thêm để phân tích Q1, mục 0) |

**CL (cá lóc).**

| Câu hỏi | Nơi trả |
|---|---|
| P-L1, P-L3, P-L4 | B2 phần 1 (CL-D). Mốc của P-L1 lệch vì B3 chen giữa (mục 0) |
| P-L2, P-L4 | B2 phần 2 (CL-L) |
| T12d | B2 phần 3 (CL-T) |
| P-L5, P-L6 | B4 phần G2 (CL-N). P-L5 đo trên người đã bị hỏi về buổi ở B3 (mục 0) |
| Quan sát thêm: tiếng "bụp" và "lóc", vòng nước lúc phao chìm, fight quẫy lặp | B2 phần 1, 2; câu hỏi CL mục 5 |
| Câu hỏi CL mục 5: câu 1–6, 8 | Cuối B2, trước phần I |
| Câu hỏi CL mục 5: câu 7 (phần nhóm) | B4, sau G2 |

**DN (ngày/đêm).**

| Câu hỏi | Nơi trả |
|---|---|
| Q1 (tự nhận ra cá đổi theo buổi) | B3 A, phân tích riêng (mục 0) |
| Q4 (người mới vào lúc đêm có cá trong 3 phút) | **Không đo được, còn nợ** (mục 0). B3 A vẫn bấm giờ, ghi riêng |
| Q5 (gợn mưa hay lăn tăn) | B3 C. Cách đọc đã chốt ở mục 0 điểm 4 |
| Q2 (tỉ lệ giật trúng đêm, mưa so với ngày quang), Q3 (không ai nói "tối quá") | B3 A, B, D. Q3 bị gợi ý bởi 3S câu 12 (mục 0) |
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
| 1. 3–8 người thật ngồi cách nhau 6–12 m trong 20 phút; không ai nói "hết cá" hay bỏ chỗ vì chờ quá 3 phút; ≥ 2/3 nhận ra ngồi xa thì nhanh hơn | B4 G1 (5 người, ban ngày) |
| 2. Log server: ghế giữa chờ quá 180 s ≤ 12 % số lượt | B4 G1, từ cột [server] (mục 5) |
| 3. Không ai tìm ra cách ném lại hay đứng cụm để câu nhanh hơn câu một mình | B4 G1 quan sát; so với log câu một mình ở B1, B3 |
| Chu kỳ ném lại thật, dùng để đặt lại mục tiêu đuôi (CROWD mục "Đuôi chờ khi đông", hướng đã chọn 2026-12-14) | Lượt `RETRIEVED` không có cắn ở B1, B3, B2, B4 |

**J5 (sổ cá, Phase 5).**

| Quan sát | Nơi trả |
|---|---|
| ≥ 50 % người chưa bắt được trắm ra mép sậy trong 10 phút sau khi đọc gợi ý trong sổ | Gần như chắc không đo được (mục 0). Ghi lúc mở J ở B1 và B3 |
| Khi hỏi vì sao muốn chơi tiếp, đa số nhắc tới ô trống hoặc ô Cúp | Mã hoá câu trả lời câu 1 của B1 và S1 của B3; không thêm câu hỏi |
| Sau bao lâu người chơi thấy "đã xong" sổ cá | **Gần như chắc không đo được.** Tiến trình kéo dài khoảng 1–1,5 giờ (mô phỏng, CLAUDE.md). Dữ liệu thật chỉ có ở B1 lượt 1, B3 và G1. Phần còn lại chạy trên fixture có ô cá lóc. Chỉ ghi nếu người chơi tự nói |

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
| FEEL trên prototype | Không chạy (mục 0 điểm 1) |
| FIGHT C, tự chọn chỗ khi đoán loài | 3S thay bằng fixture cân bằng để đủ ba loài |
| FIGHT, "còn giống cảm giác prototype không" | Không ai được dự kiến là đã chơi prototype, và prototype không chạy |
| DN Q4 (người mới vào hồ lúc đêm) | Phương án 5 người: không còn người mới khi vào B3. Còn nợ |
| Phase 4, mất mạng giữa trận với người thật | Đã kiểm tự động; khó làm an toàn trên máy người chơi |
| J5, tiêu chí 1 (ra mép sậy sau khi đọc gợi ý) | Gần như mọi người đã bắt được trắm ở B1 (mục 0) |
| J5, "đã xong sổ cá sau bao lâu" | Thời lượng chơi dữ liệu thật quá ngắn |
| Đuôi chờ ban đêm khi đông người | G1 chạy ban ngày (mục 0 điểm 3). Nhánh đêm chưa đo: dữ liệu thật, `pt_data weather-clear 0.75`, tức khoảng 10 phút đêm, 6 phút bình minh, 4 phút ngày. Bài đo cho thấy đêm, 8 người, ném lại sau 45 s là nặng nhất (CROWD, dòng C1r) |
| Hiệu chỉnh sàn 20 px bằng người nhìn (backlog, "Từ review đối kháng cổng đọc được") | Đây là bài thử phát hiện bắt buộc chọn trên ảnh crop, không phải playtest chơi game. Chưa có kịch bản |
| Mưa vừa, sương | DN mục 7: chỉ thử mưa to |

## 2. Tổ chức

### 2.1. Người chơi

**Năm người, N1–N5**, chơi B1 → B3 → B2 → B4.
- **Người ngoài đội.** Nhánh (a) của Phase −1 chỉ tính người ngoài đội, và FEEL mục 3 cần tối thiểu 3 người như vậy. Nếu có người trong đội, kết quả của họ vẫn ghi nhưng không tính cho Phase −1. Còn dưới 3 người ngoài đội thì Phase −1 không có đủ bằng chứng.
- **Đủ 5 người** vì P1–P6 của câu đáy cần ≥ 5 (`bottom-fishing.md` mục 8).
- Hồ sơ theo 3S mục 3, cộng các câu của DN mục 3 (mục 5.2).
- Người mới đúng một lần, ở B1 A. Các hệ quả nằm ở mục 0.

### 2.2. Các buổi

| Buổi | Ai | Thời lượng | Máy | Cấu hình |
|---|---|---|---|---|
| B0. Chuẩn bị | Người điều phối, một mình | khoảng 20 phút (CK mục 4), cộng phần thêm ở mục 3.1 (ước lượng 60–90 phút) | Mọi máy chơi | K1, K5, CL-D; mở thử CL-L, CL-T, CL-N, DN-1, DN-2; K1 qua LAN |
| B1. Ba loài | Từng người, một mình | khoảng 100 phút, cộng nghỉ ≥ 10 phút (3S mục 4) | Một máy GPU | K1 → K2 → K3 → K4 → K5 |
| B3. Ngày/đêm | Từng người, một mình | khoảng 70 phút, 62 phút nếu bỏ D (DN mục 4) | Một máy GPU | DN-1 → DN-2 → (DN-3) |
| B2. Cá lóc và mồi | Từng người, một mình | 45–65 phút (CL mục 3) cộng khoảng 20 phút phần I (3S mục 4) | Một máy GPU | CL-D → CL-L → CL-T → K6 |
| B4. Nhóm | Cả 5 người cùng lúc, sau khi ai cũng xong B2 | 20 phút G1 (CROWD) cộng 20 phút G2 (CL), cộng dựng LAN, đổi cấu hình và câu hỏi (ước lượng 25–35 phút) | 5 máy GPU (tối thiểu 3, mục 3.5) | K1 → CL-N |

Tên buổi giữ như bản trước của gói (B2 là cá lóc, B3 là ngày/đêm), nên thứ tự chơi là B1 → B3 → B2 → B4.

### 2.3. Thứ tự bắt buộc

| Ràng buộc | Lý do |
|---|---|
| B1 trước mọi buổi khác | B1 A là lần duy nhất người chơi còn là người mới; ba tiêu chí mục 3.3 lấy từ đó (3S mục 0) |
| B3 trước B2, với từng người | CL-T (B2 phần 3) cho thấy cá đổi ở mép sậy lúc chạng vạng, sẽ lộ Q1 |
| B3 trước B4 | CL-N (G2) và câu P-L5 hỏi thẳng về chạng vạng, sẽ lộ Q1 |
| B1 trước B2 | CL mục "Chạy SAU buổi ba loài": P-L1 so với 3S C của chính người đó |
| B2 phần 1 trước mọi lần người đó thấy cá lóc mà không che dòng kết quả (B2 phần 2, 3; B4 G2) | P-L1, P-L3 là thử mù bốn loài. B1 và B3 chạy dữ liệu không có cá lóc, nên không lộ |
| B4 sau cùng | G2 cần mọi người đã xong B2 phần 1 và B3 |
| Trong B1: A, B trước C, D, G | Có chủ ý trong 3S: người chơi học loài qua dòng kết quả ở A, B, rồi mới đoán mù |
| Trong B3: A → C → B cố định | DN mục 4. Lý do "A là lần đầu người chơi thấy game" không còn đúng; giữ thứ tự vì C phải chạy trước khi người chơi câu trong mưa ở B3 B |
| Trong B2: phần 1 → 2 → 3 → I | CL mục 4: phần 2 dạy cách câu cá lóc. I ở cuối để bỏ được đầu tiên |

### 2.4. Quy tắc chung (giữ nguyên các kịch bản gốc)

- **Không hướng dẫn trước.** Chỉ nói đúng câu mà kịch bản gốc cho phép: 3S E bước 1, 3S D bước 2, CL "Hồ hôm nay có thêm một loài cá mới", DN A bước 4. Kẹt quá 2 phút ở cùng một việc thì gợi ý đúng một câu, và ghi lại câu đó.
- **Thử mù đoán loài** bằng giấy che dòng kết quả (3S mục 7). Che ở 3S C, D, G và CL phần 1. Nhắc không mở sổ cá J ở các phần đó.
- **Bấm giờ tới con cá đầu tiên** ở B1 A (3S A bước 2). Ở B3 A (DN 4.1 bước 5) vẫn bấm, nhưng ghi riêng (mục 0).
- **Mỗi loài ít nhất hai cú** trong phần đoán loài câu phao (mục 3.2).
- **Quan sát lúc chán, bối rối, kêu lên, ngả người ra sau** ở mọi phần. Ghi phút và nguyên văn.
- **Thêm do gộp:**
  - Người đang chờ không xem màn hình người khác chơi.
  - Dặn mọi người không kể cho nhau về game cho tới khi xong B4. Năm người không đi cùng nhịp: người đã chơi B2 không được kể cho người chưa chơi về loài cá mới hay chạng vạng.
  - Mỗi người dùng một tài khoản ở mọi buổi: `n1`…`n5` trên `ufj_fixture` (3S mục 3). Tài khoản thử của người điều phối không đăng nhập khi B4 đang chạy, để G1 chỉ có người chơi thật trong hồ.

### 2.5. Lịch mẫu (ước lượng)

Một người điều phối, một máy chơi cho các buổi cá nhân:

| Ngày | Việc | Thời gian của người điều phối (ước lượng) |
|---|---|---|
| 1 | B0; B1 với N1, N2 | khoảng 1,5–2 giờ cộng 2 × 2 giờ |
| 2 | B1 với N3, N4, N5 | 3 × 2 giờ |
| 3 | B3 với N1–N5 | 5 × 67–75 phút (cả dựng DN-1 ngay trước người chơi) |
| 4 | B2 với N1–N5 | 5 × 65–85 phút |
| 5 | B4 | 65–75 phút |

- Mỗi người đến **4 lần** theo lịch trên (B1, B3, B2, B4).
- Có thể gộp B3 và B2 vào một lần đến, B3 trước, nghỉ dài ở giữa (ước lượng ≥ 30 phút; kịch bản gốc không nói). Khi đó mỗi người đến **3 lần**. Nhưng một ngày của người điều phối sẽ có 5 lần "B3 + B2", tức khoảng 11–13 giờ, nên phải dàn ra hai ngày.
- B4 có thể ghép vào cuối ngày 4 nếu B2 kết thúc sớm.
- Có hai người điều phối và hai máy chơi thì chạy hai trạm song song, còn khoảng 3 ngày. Trạm thứ hai cần:
  - server, Vite và thư mục dữ liệu riêng, ví dụ `PT=$HOME/ufj-playtest-2`, cổng 18098 và 5216;
  - tốt nhất một database riêng (`ufj_fixture2`). Hai server trên cùng `ufj_fixture` **chưa chạy thử**.
  - Mỗi người làm B1, B3, B2 ở cùng một trạm, để tài khoản và sổ cá ở cùng database.
  - B4 chạy trên một server duy nhất. Nếu người chơi đến từ hai database khác nhau, ở B4 họ cần tài khoản trên database của trạm chạy B4. Sổ cá ở B4 khi đó chỉ có cá của B4. Phép kiểm "cá được lưu" ở G1 không bị ảnh hưởng.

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
5. **Mở trang một lần với các cấu hình chưa ai mở trên trình duyệt.** CK (mục cuối) ghi: chưa mở trang với K5, CL-T, CL-N, CL-L; DN không ghi lần chạy thử nào. Với mỗi cấu hình CL-L, CL-T, CL-N, DN-1, DN-2:
   - dựng cấu hình, mở trang;
   - kiểm `__ufjDebug.sky()` khớp bảng mục 4;
   - câu một lượt.
   Dùng tài khoản thử.
6. **Dán giấy che** theo 3S mục 7, chụp màn hình kiểm.

### 3.2. B1. Ba loài (từng người)

Chạy đúng 3S mục 4, lượt 1 và lượt 2, với cấu hình K1 → K2 → K3 → K4 → K5 (3S mục 2) và bảng câu hỏi 3S mục 5. Thay đổi do gộp:

- **Phần I chuyển sang cuối B2.** Lý do: B1 đã khoảng 100 phút; I là phần ưu tiên thấp nhất của 3S (mục 0) và không phải cổng; K6 là dữ liệu thật, không lộ gì cho phần đoán mù.
- **Phần C: mỗi loài ít nhất hai cú.** 3S C chỉ đòi "ít nhất 6 lượt". Gói thêm điều kiện của FEEL C: chơi tới khi có ≥ 6 lượt **và** mỗi loài ≥ 2 cú cắn, trần 10 phút như 3S C bước 4.
  - Người điều phối theo dõi loài trên màn hình của mình, bằng `__ptlog.summary()`.
  - Hết 10 phút mà vẫn thiếu thì ghi số thật.
- **Đặt nhãn LOG** theo dạng `__ptlog.player = 'N1'; __ptlog.part = 'B1-A/K1';`, để log của mọi buổi đọc chung được.
- **Ghi** người đó có phải người ngoài đội không (cột hồ sơ ở mục 5.2), và lúc nào họ tự mở sổ cá J (dùng cho Q1, mục 0).

### 3.3. B2. Cá lóc và mồi (từng người, sau B3)

Thứ tự trong buổi:

1. **CL phần 1** (CL-D), như CL mục 4. Nói trước đúng một câu: "Hồ hôm nay có thêm một loài cá mới."
2. **CL phần 2** (CL-L).
3. **CL phần 3** (CL-T), dựng đúng lúc người chơi sẵn sàng (CL phần 3, bước 1).
4. **Câu hỏi CL mục 5**, câu 1–6 và 8. Câu 7 chuyển sang B4.
5. **3S phần I** (K6), như 3S phần I và CK mục 5b. Người lẻ dùng mồi cám trước, người chẵn dùng ngô trước.
6. Câu hỏi của 3S phần I (bước 4–6).

Thay đổi do gộp:
- **Phần nhóm của CL chuyển sang B4 (G2).** Lý do: mọi người phải xong phần 1 trước khi thấy cá lóc mà không che dòng kết quả, và G2 cần ≥ 2 người cùng lúc.
- **Phần I ở cuối buổi**, để bỏ được đầu tiên khi thiếu giờ.
- **Ghi ngày giờ của B1 C và của B2 phần 1**, để báo cáo P-L1 nêu được khoảng cách và lượng chơi xen giữa (mục 0).
- Nếu B2 cùng ngày với B3: nghỉ dài giữa hai buổi (ước lượng ≥ 30 phút).

**Thứ tự bỏ phần của B2 (đã chốt 2026-12-17; CL gốc không có):**
1. Bỏ I trước.
2. Rồi rút phần 2 về đúng 18 phút thay vì trần 30 phút, và ghi số cú cá lóc thật.
3. Phần 1 và phần 3 giữ: P-L1, P-L3 có ngưỡng, còn T12d chặn việc đưa cá lóc vào hồ thật.

### 3.4. B3. Ngày/đêm (từng người, sau B1, trước B2)

Chạy đúng DN mục 4: A (DN-1, 40 phút) → đổi cấu hình → C (DN-2, 3 phút) → B (DN-2, 10 phút) → D (DN-3, tuỳ chọn, 8 phút) → câu hỏi DN mục 5. Mỗi người một mình trong hồ (DN mục 2). DN-1 dựng ngay trước khi người chơi ngồi vào máy.

Thay đổi do phương án 5 người:
- **Người chơi** là N1–N5, đăng nhập lại tài khoản `n1`…`n5` của mình. DN 4.1 bước 2 ("tự đăng ký tài khoản mới") không áp dụng.
- **Nhãn LOG:** `__ptlog.player = 'N1'; __ptlog.part = 'B3-A/DN-1';`.
- **Câu dặn ở DN 4.1 bước 4 giữ nguyên chữ.** Người chơi đã biết game, nhưng câu dặn không nói gì về giờ, loài hay dấu hiệu, nên không lộ Q1.
- **Q4:** vẫn bấm giờ tới con cá đầu tiên (DN 4.1 bước 5), ghi riêng, không tính cho Q4 (mục 0).
- **S6** ("ngoài đời có biết cá ăn theo giờ không") vẫn hỏi cuối cùng.

Thêm do gộp, mỗi điểm đều không đổi lời dặn của DN:
- **Muốn câu tiếp (PLAN.md mục 3.3).** Ngay sau con cá đầu tiên ở phần A, hỏi như 3S A bước 4: "Bạn có muốn câu tiếp không?" Ghi riêng, không gộp vào PLAN.md mục 3.3: người trả lời đã chơi B1 và không còn là người mới (mục 0 điểm 6).
- **Sổ cá (J5).** Trong phần A, ghi lúc người chơi tự mở J, và họ có đọc gợi ý theo buổi không. Không gợi ý mở sổ. Tiêu chí 1 của J5 chỉ đo được nếu người chơi vẫn chưa bắt được trắm (mục 0).
- **Câu S5b**, hỏi sau S5: "So với ban ngày, ban đêm câu dễ hơn, khó hơn hay như nhau? Có chỗ nào bạn thấy không hợp lý không?" Ghi nguyên văn. Câu này lấy từ `day-night-weather.md` mục 10 ("playtest phải hỏi người chơi có thấy ban đêm 'dễ hơn' một cách phi lý không").

Prototype Phase −1 (khối P0) không chạy (mục 0 điểm 1).

### 3.5. B4. Nhóm (cả 5 người, cùng lúc)

Cần 5 máy GPU, mỗi máy một người, loa hoặc tai nghe riêng (nên dùng tai nghe vì ngồi chung phòng). LAN như đã thử ở B0. Mỗi máy dán LOG.
- Chỉ có 3–4 máy: chạy G1 một lần với số người bằng số máy, tối thiểu 3 (CROWD tiêu chí 1). Những người còn lại không chơi G1, chờ ở chỗ không thấy màn hình. G2 chạy với số máy có, ≥ 2 người.
- Ghi ai chơi phần nào.

#### G1. Hai người trở lên cùng hồ, và đông người (Phase 4, CROWD), 20 phút

Đây là phần mới. Không kịch bản gốc nào có nó.

Cấu hình: **K1** (dữ liệu thật, ban ngày ghim), dựng bằng `pt_data long-day-clear 0.175` (mục 0 điểm 3).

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

Thay đổi do gộp: mọi người đã bị hỏi về buổi trong ngày ở B3 (DN S2), và đã đi qua chạng vạng ở mép sậy trong CL phần 3. Báo cáo P-L5 phải nêu cả hai điều này (mục 0).

## 4. Cấu hình server theo thứ tự dùng

Mỗi lần đổi cấu hình làm theo CK mục 3, khoảng 30 s cộng thời gian dán lại LOG. Mọi cấu hình chạy trên database `ufj_fixture` (hoặc database riêng của trạm hai), với `GAME_DATA_ALLOW_FIXTURE=1`.

| # | Buổi, phần | Mã | Dữ liệu (`pt_data`) | Mốc giờ | Đồng hồ, thời tiết |
|---|---|---|---|---|---|
| 1 | B0 | K1 | `long-day-clear` | 0,175 | Ngày 7 200 s, quang |
| 2 | B0 | K5 | `three-species-balanced,long-day-clear,weather-heavy-rain` | 0,74 | Đêm, mưa to |
| 3 | B0 | CL-D | `snakehead-lake,snakehead-d,long-day-clear` | 0,175 | Kiểm sổ cá có 4 ô |
| 4 | B0 | CL-L, CL-T, CL-N, DN-1, DN-2 | như các dòng 15, 16, 19, 10, 11 | như các dòng đó | Mở thử trên trình duyệt (mục 3.1 bước 5) |
| 5 | B0 | K1 qua LAN | `long-day-clear` | 0,175 | Thử LAN (mục 3.1 bước 2) |
| 6 | B1 lượt 1 (A, B, E) | K1 | `long-day-clear` | 0,175, dựng lại cho từng người | Dữ liệu thật, ngày, quang |
| 7 | B1 C, D, F | K2 | `three-species-balanced,long-day-clear` | 0,175 | Ngày, quang |
| 8 | B1 H1 | K3 | `three-species-balanced,long-day-clear,weather-overcast` | 0,16 | Sáng sớm, âm u |
| 9 | B1 H2 | K4 | `three-species-balanced,long-day-clear,weather-heavy-rain` | 0,175 | Ngày, mưa to |
| 10 | B1 G | K5 | `three-species-balanced,long-day-clear,weather-heavy-rain` | 0,74 | Đêm, mưa to |
| 11 | B3 A | DN-1 | `weather-clear` | 0,80, dựng ngay trước khi người chơi ngồi | Ngày 2 400 s của dữ liệu thật, bắt đầu lúc đêm |
| 12 | B3 C, B | DN-2 | `weather-heavy-rain` | 0,25 | Ngày, mưa to |
| 13 | B3 D (tuỳ chọn) | DN-3 | `weather-heavy-rain` | 0,80 | Đêm, mưa to |
| 14 | B2 phần 1 | CL-D | `snakehead-lake,snakehead-d,long-day-clear` | 0,175 | Ngày, quang |
| 15 | B2 phần 2 | CL-L | `snakehead-lake,snakehead-l,long-day-clear` | 0,175 | Ngày, quang |
| 16 | B2 phần 3 | CL-T | `snakehead-lake,weather-clear` | 0,525, dựng đúng lúc người chơi sẵn sàng | Ngày 2 400 s, khoảng 1 phút trước chạng vạng |
| 17 | B2 phần I | K6 | `bait-probe,long-day-clear` | 0,175 | Ngày, quang; mồi qua `?bait=` |
| 18 | B4 G1 | K1 qua LAN | `long-day-clear` | 0,175 | Như dòng 6 |
| 19 | B4 G2 | CL-N qua LAN | `snakehead-lake,ten-minute-day` | 0,40 | Ngày 600 s, chạng vạng sau khoảng 90 s; thời tiết theo xích thật |

Dòng 4 trỏ tới số dòng của bảng này: CL-L là dòng 15, CL-T dòng 16, CL-N dòng 19, DN-1 dòng 11, DN-2 dòng 12.

Số lần đổi cấu hình trong mỗi buổi: B1 có 5, B3 có 2 hoặc 3, B2 có 4, B4 có 2. Gộp không thêm lần đổi nào so với các kịch bản gốc. Phần nhóm của CL chỉ chuyển sang chạy chung với G1.

## 5. Số liệu

Nhãn nguồn của mỗi cột:
- **[server]**: server có dữ liệu này (cast, kỹ thuật, mồi, cắn, loài, kết quả, thời điểm, buổi, thời tiết, vị trí người chơi, lúc mở cửa sổ giật, dấu hiệu nó gửi). `ptreport` dựng các cột này từ bản ghi server (mục 5.0).
- **[client]**: chỉ trình duyệt biết (camera, góc nhìn, inset, ngọn cần trong khung, tiếng chuông đã kêu, tắt tiếng, chất lượng, FPS, mở sổ cá). Đến từ LOG.
- **[quan sát]**: người điều phối ghi (đoán loài, câu trả lời, cảm nhận, hành vi).

### 5.0. Ghi số liệu tự động

Server tự ghi các cột [server]; người điều phối đánh dấu phần và câu đoán bằng `ptmark`; `ptreport` dựng bảng sau buổi. Chi tiết lệnh: `services/server/README.md`, mục "Ghi số liệu playtest".

1. **Mỗi trạm một thư mục ghi**, ví dụ `$PT/record`, dùng cho mọi buổi của trạm đó. Server của trạm chạy với `PLAYTEST_RECORD_DIR="$PT/record"` (CK mục 3, bước 4). Dòng log WARN đầu tiên in tên file ghi.
2. **Terminal của `ptmark`**, mở suốt buổi, trên máy của người điều phối, chạy qua SSH vào máy server (cùng đồng hồ với sự kiện): `ssh -t <máy server> 'cd <repo>/services/server && go run ./cmd/ptmark -dir=<$PT của máy server>/record'`. Không SSH được thì chạy trên máy thứ hai sau khi kiểm NTP ở cả hai máy (CK mục 5.1). **Không gõ `ptmark` trên máy người chơi** trong các phần thử mù (3S C, D, G, CL phần 1): dòng in lại có tên loài.
3. **Gõ `p` trước khi người chơi đăng nhập**, mỗi lần đổi phần: `p N1 n1 B1-A K1` (người, tài khoản, phần, cấu hình). Tên phần: B1-A, B1-B, B1-E, B1-C, B1-D, B1-F, B1-H1, B1-H2, B1-G; B3-A, B3-C, B3-B, B3-D; B2-1, B2-2, B2-3, B2-I; B4-G1, B4-G2. Hết phần mà không sang phần khác thì gõ `e`. Ở B4 gõ `p` cho từng người, rồi dùng `@N3 …` cho người không phải người hiện tại.
4. **Đoán loài:** `g <loài>` ngay sau tín hiệu, `G <loài>` sau fight; `?` là không biết. Gõ `G` trước khi người chơi ném lại. Báo cáo báo một dấu đoán không gán được thì gõ lại với phần và số lượt: `G <loài> B1-C#2` (cột # của bảng từng lượt), gõ được cả sau khi phần đã hết; `#2` không kèm phần là lượt của phần đang chạy.
5. **Ghi chú:** `o <câu người chơi nói>`, `h <gợi ý đã nói>`, `n <ghi chú>`. B3 C: `f` mỗi lần người chơi nói "cá", nhưng nguồn chính của Q5 vẫn là phím Insert của bộ đánh dấu DN 4.5.
6. **Sau buổi**, mỗi trạm chạy riêng với database của trạm đó: `cd services/server && go run ./cmd/ptreport -dir="$PT/record" -db="$PT_DB" -out=<thư mục kết quả>/report.md`. Đọc mục "Cảnh báo chất lượng dữ liệu" trước mọi bảng; ô cá đầu tiên có nhãn "⚠ dấu p trễ" không dùng làm bằng chứng. Lọc một buổi bằng `-parts=B1-A,B1-B` hoặc `-configs=K2`. Chỉ `report.md` vào repo; bản ghi thô (id tài khoản, vị trí theo thời gian, nguyên văn lời người chơi) ở lại `$PT/record` trên máy trạm, quyền 0700, và xóa khi phân tích các phần dùng nó đã được chấp nhận (CK mục 6).

**Vẫn phải dán LOG** (CK mục 5): các cột [client] (inset, ngọn cần trong khung, keng → giật `heavyToStrikeMs`, FPS, tắt tiếng, góc nhìn, mở sổ cá) chỉ LOG có. Các cột [quan sát] vẫn ghi tay. `catch_records` vẫn xuất theo CK mục 6.

Bộ ghi phía server gỡ được các giới hạn này của LOG:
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
| Mã (N1–N5), tài khoản | [quan sát] |
| Người ngoài đội (tính cho Phase −1 hay không); đã đọc thiết kế | [quan sát] |
| Đi câu thật (bao lâu một lần); game câu cá (game nào); hay chơi bằng chuột và bàn phím | [quan sát] |
| Từng chơi prototype Phase −1 | [quan sát] |
| Nghe rõ không | [quan sát] |
| Màn hình, phòng sáng hay tối | [quan sát] |
| GPU (`chrome://gpu`), chất lượng đã dùng, FPS Low / High | [client] |
| Ngày giờ của từng buổi; khoảng cách từ B1 C tới B2 phần 1 | [server] |
| Đã mở sổ cá J ở B1 không | [client] |
| Biết cá ăn theo giờ ngoài đời (DN S6, hỏi cuối B3) | [quan sát] |

Gộp từ: 3S mục 6 "Tổng hợp theo người" (các cột hồ sơ), DN 6.1, FEEL mục 3, CL mục 6 "Có ở buổi ba loài" (luôn là có).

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

Dùng cho:
- P-L6: ai ở mép sậy lúc chạng vạng;
- T12d: lọc lượt ở mép sậy;
- DN Q1: đứng đâu, ném xa hay gần lúc chạng vạng (DN mục 7);
- J5: ra mép sậy sau khi đọc gợi ý;
- CROWD: toạ độ chỗ ngồi, ai ở giữa.

Bảng này thay cho `__ptlog.track` và bảng phút của CL phần nhóm. `ptreport` dựng nó theo phút (bảng "Vị trí theo phút"); người điều phối vẫn ghi tay chỗ đứng theo tên (bến, mép sậy…) mỗi phút ở G2, như CL bước 4.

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

Đọc Q5 theo mục 0 điểm 4: đạt khi đa số lần người chơi nói "cá" rơi vào lúc có dấu hiệu thật. Không có ngưỡng số; `assumed`.

### 5.7. Chỉ số theo người (tính khi phân tích, không điền lúc chơi)

| Chỉ số | Từ | Nguồn | Ngưỡng |
|---|---|---|---|
| Vào hồ → cá đầu tiên; ném đầu → cá đầu tiên | B1 A | [server] | 3S mục 8 |
| Cá đầu tiên khi vào hồ lúc đêm | B3 A, ghi riêng | [server] | Không tính cho DN Q4 (còn nợ) |
| Muốn câu tiếp sau cá đầu tiên | B1 A | [quan sát] | 3S mục 8 |
| Muốn câu tiếp ở B3 | B3 A, ghi riêng, không phải người mới | [quan sát] | Không gộp vào mục 3.3 |
| Đứt dây, sổng, giật sớm, giật muộn, mất mồi | Mọi buổi | [server] | |
| Đoán loài câu phao: đúng / tổng, theo loài, sau tín hiệu và sau fight | B1 C (fixture) | [quan sát] cộng loài [server] | 3S mục 8; xem điểm cần xác nhận ở mục 0 |
| P1 (chuông), P3, P4 | B1 D | [quan sát], [client], [server] | 3S mục 8 |
| P2 | B1 E | [server] (kỹ thuật), [quan sát] (lý do) | 3S mục 8 |
| P5, P6 | B1 G, F | [server], [client] (tắt tiếng), [quan sát] | 3S mục 8 |
| Bóng cá H1, H2 | B1 H | [quan sát], [client] (FPS) | 3S mục 8 |
| P-L1…P-L4 | B2 phần 1, 2 | [quan sát], [server] | CL mục 8; P-L1 kèm khoảng cách tới B1 C |
| T12d | B2 phần 3 | [server] | Chỉ quan sát |
| P-B1, P-B3 | B2 phần I | [server] (loài theo mồi, từ log server), [quan sát] | 3S phần I |
| DN Q1, Q3 | B3 | [quan sát] | DN mục 1; phân tích riêng (mục 0) |
| DN Q5 | B3 C | [quan sát], [client] | Mục 0 điểm 4 |
| DN Q2: tỉ lệ giật trúng theo buổi và thời tiết | B3 | [server] | DN mục 1, 6.2 |
| J5: lúc mở J; ra mép sậy sau khi đọc gợi ý (nếu còn ai chưa bắt được trắm); lý do muốn chơi tiếp | B1, B3 | [client] (mở J), [server] (vị trí), [quan sát] | J5 |
| P-L5, P-L6 | B4 G2 | [quan sát], [server] (vị trí) | CL mục 8 |
| CROWD: ghế giữa chờ > 180 s; "hết cá"; nhận ra ngồi xa nhanh hơn | B4 G1 | [server]; [quan sát] | CROWD tiêu chí 1–3 |
| Chu kỳ ném lại khi chưa có cắn: phân bố, theo người và theo buổi | B1, B3, B2, B4 | [server] | Chỉ ghi lại (3S mục 8, dòng cuối) |
| Phase 4: thấy nhau, thấy hoạt động, thông báo hồ, cá được lưu, FPS | B4 G1 | [quan sát], [server], [client] | Mục 1.2, bảng Phase 4 |
| Âm thanh giúp ích, khó chịu, không nghe thấy | B1, B3 | [quan sát] | 3S mục 8 |
| Góc nhìn thứ nhất (lúc nào dùng) | B1 | [client] | Chỉ quan sát |

## 6. Thời gian và cắt bớt

### 6.1. Ước lượng

| | Thời lượng | Nguồn |
|---|---|---|
| Mỗi người | B1 khoảng 110 phút (100 + nghỉ 10) + B3 62–70 phút + B2 65–85 phút + B4 65–75 phút = **khoảng 300–340 phút** (5–5,7 giờ), chia 3–4 lần đến | 3S mục 4; DN mục 4; CL mục 3 và 3S mục 4 (phần I); B4 ước lượng |
| B0 | khoảng 20 phút (CK mục 4) + LAN, FPS, mở thử cấu hình, giấy che (ước lượng 60–90 phút) = 80–110 phút | |
| Mỗi lần B1 | khoảng 110 phút + dựng cho người kế (ước lượng 10 phút) = khoảng 120 phút | |
| Mỗi lần B3 | 62–70 phút + dựng DN-1 ngay trước người chơi (ước lượng 5 phút) = 67–75 phút | |
| Mỗi lần B2 | 65–85 phút | |
| B4 | 65–75 phút với 5 máy (ước lượng) | |
| Người điều phối, tổng | 80–110 + 5 × 120 + 5 × (67–75) + 5 × (65–85) + 65–75 phút = **khoảng 1 405–1 585 phút (23,4–26,4 giờ)** với một trạm (ước lượng); khoảng 5 ngày (mục 2.5) | |

So với phương án 8 người của bản trước: mỗi người chơi thêm 62–70 phút (B3). Tổng thời gian người điều phối tăng khoảng 2–2,5 giờ, vì B3 chạy 5 lần thay vì 3.

### 6.2. Bỏ phần nào khi thiếu giờ (đã chốt 2026-12-17)

Trong từng kịch bản, giữ thứ tự gốc:
- **3S** (mục 0): bỏ I trước, rồi F, rồi G, rồi H, rồi E, rồi D, rồi C. A và B không bỏ.
- **DN**: bỏ D (tuỳ chọn). A → C → B là thứ tự cố định, không bỏ.
- **CL**: theo mục 3.3.

Giữa các kịch bản (nguyên tắc: phần trả nợ cổng bỏ sau phần chỉ quan sát):
1. 3S I (không phải cổng; 3S ghi "bỏ đầu tiên").
2. DN D (tuỳ chọn).
3. Bước ẩn tab của G1 (tuỳ chọn).
4. 3S F, G, H, theo thứ tự đó.
5. CL phần 2 rút về 18 phút.
6. G2 (P-L5 có ngưỡng; P-L6 chỉ quan sát).
7. 3S E, D, C, theo thứ tự đó.

Không bỏ:
- B1 A và B: ba tiêu chí mục 3.3, Phase −1 và Phase 2–3.
- B3 A, C, B: cổng ngày/đêm.
- G1: cổng Phase 4.
- CL phần 1 và 3: P-L1, P-L3, và T12d chặn cá lóc vào hồ thật.

Bỏ 3S C thì tiêu chí 1 của mục 3.3 không còn nguồn nào, và P-L1 không còn mốc so sánh.

## 7. Sau buổi thử

Lưu theo thư mục của kịch bản gốc, để `/playtest phân tích` chạy được trên từng thư mục:

| Phần | Thư mục |
|---|---|
| B1; B2 phần I | `docs/playtests/2026-12-09-results/three-species/` (CK mục 7) |
| B2 phần 1–3; B4 G2 (`group-N-<người>.json`) | `docs/playtests/2026-12-09-results/snakehead/` (CK mục 7) |
| B3 | `docs/playtests/2026-12-16-day-night-results/<người>/` (DN 6.5), thư mục theo mã N1–N5 |
| B4 G1; B0 (LAN, FPS, lỗi âm thanh) | `docs/playtests/2026-12-17-results/group/`, `docs/playtests/2026-12-17-results/setup/` |
| `report.md` của `ptreport` (bản ghi thô `$PT/record` không vào repo) | `docs/playtests/2026-12-17-results/record/<trạm>/` (mục 5.0, CK mục 6, 7) |

Phân tích theo thứ tự:
1. `/playtest phân tích` cho `three-species/`. Kết quả quyết định cá lóc có vào hồ thật không (nhánh a), C+, bóng cá, cá đứng ở mép nước, và cổng Phase −1, Phase 2–3, Phase 6 (3S mục 9).
2. `2026-12-16-day-night-results/`. Báo cáo nêu Q4 còn nợ, và Q1, Q3, Q5 đo trên người đã chơi B1 (mục 0).
3. `snakehead/`. Kết quả đưa vào quyết định T12d (CL mục 9). P-L1 kèm khoảng cách tới B1 C.
4. `2026-12-17-results/group/`, cho cổng Phase 4 và mục tiêu đuôi chờ ban ngày của P8.

Mọi thay đổi số liệu hay luật sinh ra từ kết quả đi qua `/decision`.
