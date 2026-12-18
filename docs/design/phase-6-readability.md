# Phase 6: độ đọc được ngày/đêm/thời tiết (client), bản gọn

- **Trạng thái:** v1 (2026-12-04). Thay bản v0 (cơ chế bù theo nền đo trên GPU). v0 bị review đối kháng bác vì ba lẽ:
  - nó chuẩn hóa độ sáng vật theo nền, nên phép đo đạt theo cách dựng chứ không chứng minh người chơi đọc được;
  - nó trái với chân thực: phải làm mờ que phát sáng, còn vật đổi sáng theo hướng camera;
  - tốn 9–11 ngày.
- **Quyết định nền** (PLAN.md mục 16, người dùng chốt 2026-12-04):
  - ~~tiêu chí một chiều: tương phản ≥ 0,8 lần ngày/quang~~ — **thay cùng ngày (v1.1):** ánh sáng đúng vật lý cho tỉ số âm u/mưa ban ngày chỉ 0,1–0,3, nên cổng đổi thành sàn tuyệt đối: ~~phân vị 95 của |ΔL\*| trong ROI ≥ 3~~ — **từ 2026-12-08:** ít nhất 20 pixel trong ROI có |ΔL\*| ≥ 3 (`assumed`, sàn kỹ thuật) ở mọi buổi × thời tiết, phao đứng yên ở cảnh chính chỉ báo cáo; thêm sàn ánh sáng chạng vạng (spec mục 7); tỉ số chỉ báo cáo; bóng cá ban đêm không gate;
  - ưu tiên chân thực, không chuẩn hóa độ sáng vật theo nền, không trợ giúp phi vật lý.
- **Tiêu chí:** `docs/content/world/day-night-weather.md` mục 7 (v2.4).
- **v1.1 (2026-12-04):** sửa theo review đối kháng — nhất quán năng lượng dưới mây (`weather.transmission`), thích nghi kẹp ≥ 1, bóng cá chọn lớp theo glint so với nước, dấu hiệu bỏ emissive. Các mục 3 và 4 bên dưới đọc theo cổng mới: "tỉ số ≥ 0,8" ở đó chỉ còn là chỉ số báo cáo.

## 1. Nguyên tắc

Mọi thay đổi phải có lý do vật lý hoặc quang học độc lập với phép đo. Không có hệ số nào chỉnh theo từng giờ hay từng thời tiết để khớp số đo.

## 2. Thay đổi

### 2.1. Gỡ đường cong cũ

- Xóa `sky/readability.ts`, `sky/readabilityCurves.ts` và test của chúng, cùng `SkyLook.readability`.
- `AnglerRig.setNight`, `SurfaceSigns.setBrightness` và `RemotePlayers` quay về tham số vật lý: trạng thái đêm và mức sáng cảnh. Không còn hệ số khớp.
- Giữ bản sửa lỗi probe dùng nhầm camera (`skyLighting.ts`).

### 2.2. Dây câu đi chung một đường xử lý ảnh ở Low và High

- **Hiện trạng:** `LinesMesh` dùng shader "color", có fog nhưng không có image processing. Ở Low dây không qua exposure và ACES; ở High pipeline áp chúng bằng post-process. Cùng một màu ra hai kết quả.
- **Sửa:** dây phải đi qua cùng exposure và tone mapping với phần còn lại của cảnh ở cả hai preset.
  - Cách 1: vật liệu có image processing.
  - Cách 2: tính sẵn màu theo exposure hiện hành.
- **Màu dây:** dây cước phản chiếu bầu trời, nên lấy màu từ độ sáng bầu trời hoặc môi trường hiện hành nhân một hệ số phản xạ cố định (assumed). Không dùng màu trắng unlit cố định.
- **Một hệ số cho mọi giờ:** hệ số phản xạ chọn một lần, sao cho cắn câu lúc trưa quang vẫn đọc được. Sàn tuyệt đối cho cắn câu lúc trưa quang: ΔL\* trung bình trên ROI ≥ giá trị đo hiện tại × 0,8, ghi là assumed. Lý do: tiêu chí chỉ ràng buộc tỉ số nên không bắt được việc trưa khó hơn hôm nay.

### 2.3. Exposure theo thời tiết (thích nghi của mắt)

- **Hiện trạng:** exposure chỉ đi theo buổi (đêm 1,85, ngày 0,92).
- **Sửa:** thêm phần thích nghi theo độ rọi cảnh, gồm thời tiết và độ cao mặt trời, theo cách mắt và máy ảnh làm.
  - Trời âm u thì độ rọi thấp hơn, exposure tăng vừa phải, nhưng chưa bù hết.
  - Hệ số thích nghi: một hằng số duy nhất, assumed, ví dụ bù 50 % chênh lệch log độ rọi.
  - Lọc thời gian τ khoảng 3 s, đủ chậm để không nhấp nháy.
- **Tác dụng mong đợi:** nước lúc âm u bớt sáng gần trắng so với dây và dấu hiệu, vì exposure tính theo độ rọi toàn cảnh chứ không theo nền ROI.

### 2.4. Ban đêm

- **Thân phao:** chỉ được chiếu sáng (ánh trăng, fill), không có emissive.
- **Que phát sáng:** emissive thật cộng quầng; độ sáng chọn một lần theo que phát sáng thật (assumed). Đây là nguồn tương phản ban đêm và được phép rõ hơn ban ngày.
- **Bóng cá ban đêm:** vệt sáng ánh trăng, độ sáng tỉ lệ với cường độ ánh trăng.
  - Lý do của chọn lựa: hiện bóng cá nội suy màu từ tối sang sáng, nên ở chạng vạng đi qua điểm tương phản bằng 0.
  - Chọn lớp tối hoặc lớp sáng theo dấu của (ánh sáng phản chiếu nước so với ánh trăng), không theo nhãn buổi. Có thể có hai lớp không chồng nhau, mỗi lớp độ đục cố định.

### 2.5. Dấu hiệu mặt nước

- Dùng vật liệu có chiếu sáng cộng một lượng emissive nhỏ cố định, theo spec mục 7. Không có hệ số theo giờ.
- Sương và mưa phủ dấu hiệu theo vật lý; nếu bình minh mưa còn hỏng cận dưới thì xem 2.6.

### 2.6. Sương

- Kiểm fog tuyến tính bình minh khi mưa (5,4–67,5 m). Đó là sương dày, trái với "sương mỏng" ở spec mục 2.
- Nếu sửa thì sửa theo tầm nhìn chân thực: fog EXP, density = 3,912 / tầm nhìn; mist có tầm nhìn ≥ 1 km, mưa nhẹ 4–10 km.
- Sửa kèm dòng `fogEnd ≥ 60 m` trong spec mục 7 và thiết kế Phase 6 dòng 167, và duyệt bằng ảnh.
- Đây là việc tùy chọn: chỉ làm khi bình minh mưa còn dưới 0,8 sau 2.2–2.5.

### 2.7. Giữ nguyên

- FXAA ở High.
- Torus làm vòng gợn.
- Không nhân đôi mesh theo camera.
- Không đọc ngược GPU.

### 2.8. Nhiễu khi render lặp ở High (chặn phép đo bóng cá ở High)

- Thêm hook debug render lặp cùng một khoảnh khắc, rồi bisection theo thứ tự:
  1. probe đang làm dở: thêm `SkyLighting.idle` và giữ probe trong lúc chụp cặp;
  2. hạt mưa GPU animate ở mỗi lần render: tạm dừng theo `clockPaused`;
  3. shadow map;
  4. pipeline;
  5. SwiftShader không tất định.
- **Đạt:** noiseC ≤ 10 % C.
- Dòng không đạt ngưỡng ghi CHƯA KIỂM CHỨNG; không được tính là đạt hay hỏng.

### 2.9. Smoke

- **Kiểm tra nhân vật:**
  - dừng vòng render, chụp cùng một khoảnh khắc ba lần: có nhân vật, không, rồi không lần nữa;
  - pixel tính là đổi khi |ΔL\*| ≥ 2;
  - đạt khi tỉ lệ đổi ≥ 0,3 và tỉ lệ đổi giữa hai ảnh không-nhân-vật ≤ 0,02;
  - vật liệu PBR của nhân vật phải `isReady`.
  - Phép kiểm "có được vẽ không" giữ nguyên mục đích: ngưỡng 90 cũ chỉ để chống nhiễu khi vòng render vẫn chạy.
- **Probe đầu ở High:**
  - hoãn tạo `ShadowGenerator` và bật bloom cho tới khi môi trường sẵn sàng hoặc tối đa 2,5 s; tone mapping trong vật liệu vẫn có;
  - giới hạn 2 s giữ nguyên;
  - nếu vẫn quá thì báo KHÔNG ĐẠT kèm load average; bằng chứng cuối đo trên GPU thật.

## 3. Kiểm chứng

### Script `contrast-shots.mjs`

- Đổi điều kiện đạt thành tỉ số ≥ 0,8, đúng spec v2.2.
- Thêm `--dayfracs`, `--weathers` (có cường độ mưa) và `--seed`, gộp từ bản sao ở scratchpad `tune/contrast-heldout.mjs`.
- **Tập giữ lại:**
  - sinh bằng seed ghi trước, từ 8 dayFrac và 2 kiểu thời tiết ngẫu nhiên;
  - loại mọi điểm cách các điểm đã xem (0,05 / 0,12 / 0,45 / 0,60 / 0,67 / 0,78 và 16 điểm calib) dưới 0,02;
  - có thay đổi code sau khi xem kết quả thì tăng seed và ghi lại số lần thử.
  - Không làm thêm chỗ đứng: hook `placePlayer` chưa có, ghi là giới hạn.

### Tiêu chí đạt (v2.4, 2026-12-08)

- Cổng xem `day-night-weather.md` mục 7 v2.4 và PLAN.md mục 16:
  - **Đạt:** trong ROI có ít nhất 20 pixel với |ΔL\*| ≥ 3 sau khi trừ cặp nhiễu.
  - **Không đạt:** số pixel cộng nhiễu vẫn dưới 20.
  - **Chưa kiểm chứng:** mọi trường hợp còn lại.
- Đối tượng gate: phao inset, cắn inset, cắn cảnh chính, ba loại dấu hiệu, bóng cá. Bóng cá được miễn khi trời tối hẳn.
- Chỉ báo cáo: phao ở cảnh chính, p95 và tỉ số so với ngày/quang.
- Dòng gate dưới 40 px bị gắn cờ "sát sàn" và chuyển sang playtest.
- Tiêu chí tỉ số ≥ 0,8 (v2.2) đã bỏ.
- Kiểm thêm:
  - sàn đêm 0,016;
  - `make check`;
  - main chunk < 2000 kB;
  - smoke thường, `--first-person` và `--day-cycle`.

### Kết quả đo 2026-12-08 (sau khi sửa sàn hoàng hôn và nâng fill đêm; SwiftShader, 1280×720)

| Lượt | Low: đạt / hỏng | High: đạt / hỏng | Dòng sát sàn (Low / High) |
|---|---|---|---|
| Calib (24 điều kiện) | 158 / 1 | 156 / 3 | 1 / 1 |
| Seed 5 (giữ lại, luật v5) | 125 / 2 | 122 / 5 | 6 / 1 |
| Hố cũ seed 4 (0,0585 và 0,6215) | 49 / 0 | 48 / 1 | 4 / 0 |
| Dải hoàng hôn giữ lại (seed 20261208, ghi trước khi đo) | 146 / 1 | 144 / 3 | 14 / 8 |

- Không có dòng nào chưa kiểm chứng.
- **Mọi dòng hỏng đều là bóng cá ở cảnh chính.** Chúng rơi vào hai vùng:
  - rạng đông hoặc hoàng hôn dưới mây và mưa: 0–19 px; ở t 0,0305 và 0,613 đã chạm sàn nền tối (BG_FLOOR);
  - ban ngày mưa ở High: 12–19 px.
- Trước bản sửa review, bóng cá được miễn khi `night > 0`, nên các dòng hoàng hôn này không bị tính.
- Các dòng sát sàn phần lớn là gợn lăn tăn và bóng cá dưới mây và mưa lúc hoàng hôn (20–39 px).
- Hố tối ở t 0,0585 (seed 4) đã hết: phao, cắn và dấu hiệu đều đạt.
- Sàn đêm (rain, t 0,99) thấp nhất là 0,01609 ở Low và 0,01641 ở High; ngưỡng là 0,016.
- Lúc hoàng hôn, trời quang hiện tối hơn trời âm u (0,0146–0,0153 so với 0,026–0,028). Đây là giới hạn đã biết, xem backlog.
- Người dùng chốt ngày 2026-12-09: bóng cá được miễn gate khi tối (đêm hẳn hoặc nước dưới BG_FLOOR); ban ngày, kể cả âm u và mưa, vẫn gate.

### Bóng cá, sửa và đo lại 2026-12-09 (chỉ đo bóng cá)

Lượt đo 2026-12-08 lộ ra hai lỗi trình bày:

1. **Dưới mây game vẫn vẽ lớp lấp lánh.** Ban ngày âm u và mưa, game chọn lớp lấp lánh (+5–9 mã sRGB), mà lớp này lẫn vào nước mưa sáng ở High.
   - Sửa: lấp lánh nhân (1 − độ phủ mây), vì không có tia nắng thì nước vỡ không lấp lánh (`assumed`).
2. **Màu "lưng tối" cố định bị phơi sáng kéo lên.** Màu (0,01; 0,025; 0,03) đi qua exposure, nên sáng gần bằng nước âm u buổi sáng.
   - Lượt đo seed 6 sau bản sửa 1: buổi sáng âm u chỉ 0–19 px, buổi chiều 167–184 px.
   - Sửa: lưng cá màu đen, tức lấy đi một phần cố định (độ đục) của ánh sáng nước trả về, ở mọi mức sáng.

Kết quả sau cả hai bản sửa (SwiftShader, 1280×720). Mỗi tập giữ lại được rút và ghi lại trước khi đo:

| Lượt | Low: đạt / hỏng | High: đạt / hỏng | Sát sàn (Low / High) |
|---|---|---|---|
| Calib (24 điều kiện) | 13 / 0 | 13 / 0 | 0 / 0 |
| Seed 7 (giữ lại, luật v7) | 13 / 0 | 13 / 0 | 0 / 0 |
| Dải sáng sớm, chạng vạng giữ lại (seed 20261209: 0,0453 / 0,1122 / 0,1205 / 0,1376 / 0,5251 / 0,6455) | 15 / 0 | 14 / **1** | 1 / 0 |
| Seed 6 (đã xem, kiểm hồi quy) | 15 / 0 | 15 / 0 | 0 / 2 |
| Dải chạng vạng 2026-12-08 (đã xem) | 14 / 0 | 14 / 0 | 0 / 0 |

- **Dòng hỏng duy nhất:** High, t 0,1122, âm u, 18 px (Low cùng điều kiện 38 px, sát sàn).
  - Lúc chụp, cá ở khoảng cách trung bình nên độ đục chỉ 0,25, làm nước tối đi khoảng 25 % trên nền nước tối (bgY 0,035), sát ngưỡng ΔL\* 3.
  - Đây là tập giữ lại nên không chỉnh số theo nó.
  - Cách sửa có thể: tăng `shadowMaxAlpha` (0,5) hoặc làm bóng đậm sớm hơn khi cá tới gần. Cả hai là thay đổi độ rõ của bóng cá ở mọi buổi. **Người dùng chốt 2026-12-09: chấp nhận như hiện tại, ghi là giới hạn đã biết, để playtest quyết bóng cá có cần đậm hơn không.**
- **Phần chưa đo lại:** các đối tượng khác (phao, cắn, dấu hiệu) không đo lại; hai bản sửa chỉ đổi lớp bóng cá.

### Đo lại sau bản sửa SH của probe (2026-12-18; SwiftShader, 1280×720)

Bản sửa: ánh sáng khuếch tán của probe trời nay do game tự tính (`probeHarmonics.ts`), vì công cụ của Babylon đọc bốn mặt bên của probe ngược chiều dọc (`phase-6-day-night-weather.md`, mục `skyLighting.ts`; số đo ở `docs/content/backlog.md`, dòng "Ánh sáng nhảy bậc ...", mục (b)). Hồ dưới mây ban ngày sáng thêm ×1,13–1,15, chạng vạng dưới mây ×1,04–1,20, trời quang và đêm ×1,00–1,04. Hệ số hiệu chuẩn mới (đo trên SwiftShader, `assumed` trên GPU khác): `skyConfig.probe.deckMeanShare` 0,455, `glowMeanShare` 0,039, `nightMeanShare` 0,30 (thay `deckUpShare` 0,5, `glowUpShare` 0,029, `nightUpShare` 0,28), `fallbackLevel` 3,93 lúc đêm tới 0,503 lúc trưa (trước 2,379 tới 0,379); `cloudTakeoverFromDeg` giữ −14.

Lượt đo: 24 điều kiện calib × Low và High, đối tượng mặc định cộng `tipbite` (float, bite, dimples, bubbles, swirl, shadow, tipbite; 264 dòng mỗi preset, 59 dòng không gate), trang `?fake`, probe mới. "Trước" là bản HEAD (004fcc8) chạy song song trên cùng máy, "sau" là cây làm việc.

| Lượt | Low: đạt / hỏng / chưa kiểm chứng | High: đạt / hỏng / chưa kiểm chứng | Sát sàn (Low / High) |
|---|---|---|---|
| Trước | 205 / 0 / 0 | 205 / 0 / 0 | 0 / 0 |
| Sau | 205 / 0 / 0 | 205 / 0 / 0 | 8 / 0 |

- Không có dòng nào đổi kết luận. So với lượt hiệu chuẩn 2026-12-08 (158 / 1 Low, 156 / 3 High, dòng hỏng là bóng cá) thì nay không còn dòng hỏng, nhưng bộ đối tượng khác (thêm `tipbite`, bóng cá đã sửa 2026-12-09) nên không so từng dòng.
- **Dòng đổi quá ±20 % do ánh sáng** (cùng lượt, trước → sau): bọt khí lúc bình minh và hoàng hôn dưới mây Low ×1,62–2,05 (41–58 → 84–96 px), High ×1,30–1,47 (62–77 → 91–100); xoáy hoàng hôn dưới mây Low ×1,81–1,87 (119–124 → 223–224); bóng cá dưới mây và mưa Low ×1,40–1,48 (lúc chuyển buổi), High ×1,39–1,61 (bình minh, chiều sang hoàng hôn), hoàng hôn quang Low ×1,23. Mọi dòng này đều tăng: nước dưới mây sáng hơn nên dấu hiệu và lưng cá tối nổi rõ hơn.
- **Gợn lăn tăn (dimples) đổi theo lượt, không theo bản sửa.** Low sau thấp hơn trước ×0,67–0,82 ở **mọi** điều kiện, kể cả trời quang ban đêm, nơi ánh sáng chỉ đổi ×1,03; High thì ngược lại, ×1,22–1,64 ở mọi điều kiện. Nguyên nhân: `signField` rải các vòng gợn bằng `Math.random`, mà contrast-shots phát một dấu hiệu cho mỗi lượt rồi chụp mọi điều kiện, nên số vòng trong ROI khác nhau giữa các lượt (ảnh cắt đêm quang: lượt trước có hai cụm vòng, lượt sau một cụm). Lặp riêng gợn: ở Low mỗi bên lặp ra gần như cũ (trước 70–76 px lúc đêm, sau 56–57), ở High chính bản trước đã lệch giữa hai lượt (đêm quang 61 → 83 px); trung bình hai lượt ở High, sau / trước là ×0,94–1,10 ở mọi điều kiện. Trừ hệ số chung của lượt (×0,78 ở Low), phần do ánh sáng ở bình minh, hoàng hôn và ban ngày dưới mây nằm trong khoảng ×0,85–1,04.
- **Sát sàn sau sửa (Low):** 8 dòng gợn dưới âm u và mưa ban ngày và chạng vạng, 26–38 px (lặp lại: 38–47 px; cùng lượt trước sửa 41–57). Đều đạt; phần lớn do lượt rải ít vòng hơn. Chuyển sang playtest như các dòng sát sàn khác.
- **`tipbite/first` ở lượt 2026-12-17 (máy tải nặng, load ~75) cho 0 px ở cả 24 điều kiện trong bản trước sửa.** Đó là lỗi đo: script lấy ROI ngọn cần sau một khoảng chờ cố định (3,5 s và 2,5 s) khi camera chờ câu đáy mới chuyển được 0,85 (blend), nên ROI lệch khỏi ngọn cần lúc chụp. Lượt 2026-12-18 blend 0,987–0,994 và mọi dòng `tipbite` đều đạt ở cả hai bản. Script chưa sửa (nên chờ blend ≥ 0,99 thay vì chờ cố định); ghi là rủi ro khi chạy trên máy bận.
- Lỗi console: chỉ có `/readyz` 502 vì Vite trỏ vào cổng không có server (trang `?fake` không cần server).
- **Chưa làm:** tập giữ lại (`--seed`) sau bản sửa; đo trên GPU thật.

### Kiểm bằng mắt

Chụp một tấm ảnh ghép buổi × thời tiết ở Low và High để người dùng duyệt độ chân thực.

## 4. Rủi ro

- Exposure thích nghi đổi cách nhìn toàn cảnh khi trời âm u; cần duyệt bằng ảnh.
- Một hệ số phản xạ cho dây có thể không đạt cận dưới ở bình minh mưa. Khi đó xem lại sương (2.6) trước khi thêm cơ chế khác.
- Ban đêm dễ đọc hơn ban ngày là đánh đổi đã chấp nhận; playtest phải hỏi về điểm này.

## 5. Công

| Việc | Công |
|---|---|
| 2.1–2.5 | 1,5–2 ngày |
| 2.8 | 1 ngày |
| 2.9 | 0,5 ngày |
| Script và đo | 1 ngày |

Tổng khoảng 3–4 ngày.
