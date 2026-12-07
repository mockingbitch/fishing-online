# Phase 6: độ đọc được ngày/đêm/thời tiết (client), bản gọn

- **Trạng thái:** v1 (2026-12-04). Thay bản v0 (cơ chế bù theo nền đo trên GPU). v0 bị review đối kháng bác vì ba lẽ:
  - nó chuẩn hóa độ sáng vật theo nền, nên phép đo đạt theo cách dựng chứ không chứng minh người chơi đọc được;
  - nó trái với chân thực: phải làm mờ que phát sáng, còn vật đổi sáng theo hướng camera;
  - tốn 9–11 ngày.
- **Quyết định nền** (PLAN.md mục 16, người dùng chốt 2026-12-04):
  - ~~tiêu chí một chiều: tương phản ≥ 0,8 lần ngày/quang~~ — **thay cùng ngày (v1.1):** ánh sáng đúng vật lý cho tỉ số âm u/mưa ban ngày chỉ 0,1–0,3, nên cổng đổi thành sàn tuyệt đối: phân vị 95 của |ΔL\*| trong ROI ≥ 3 (`assumed`) ở mọi buổi × thời tiết; tỉ số chỉ báo cáo; bóng cá ban đêm không gate;
  - ưu tiên chân thực, không chuẩn hóa độ sáng vật theo nền, không trợ giúp phi vật lý.
- **Tiêu chí:** `docs/content/world/day-night-weather.md` mục 7 (v2.3).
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

### Tiêu chí đạt

- Calib (24 điều kiện) và tập giữ lại, ở Low và High, mọi đối tượng: tỉ số ≥ 0,8.
- Tính theo khoảng tin cậy: dòng đạt khi tỉ số − nhiễu ≥ 0,8; dòng không đạt khi tỉ số + nhiễu < 0,8; còn lại ghi CHƯA KIỂM CHỨNG.
- Báo thêm các dòng có tỉ số > 2 để người dùng thấy ban đêm dễ đọc hơn bao nhiêu (không gate).
- Kiểm thêm:
  - sàn đêm 0,016;
  - sàn ΔL\* của cắn câu lúc trưa quang;
  - `make check`;
  - main chunk < 2000 kB;
  - smoke.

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
