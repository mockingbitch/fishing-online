# Backlog nội dung

Nội dung ngoài phạm vi phase hiện tại. Không đưa vào `packages/game-data` cho tới khi tới phase tương ứng và đã qua `/content-design`.

| Tên | Loại | Phase dự kiến | Phụ thuộc | Trạng thái |
|---|---|---|---|---|
| Hồ dịch vụ (`service_pond`) | Khu vực | Phase 6 | Interest management, 24 vị trí câu, quản lý loài và mật độ cá | Đã chốt sức chứa tối đa 24 người/hồ (PLAN.md mục 2.2, 7.4, 16); chưa thiết kế |
| Cá lóc (`snakehead`) | Loài cá | Phase 6 | Kiểu phao `plunge`, dấu hiệu `none`, báo loài khi giật trượt (protocol); nhánh (a): chỉ vào `zones.json` thật sau buổi playtest ba loài | Đề xuất v2 đã qua review đối kháng và được người dùng duyệt 2026-12-09 (V1, nhánh a), đang làm: `docs/content/species/snakehead.md` |
| Cá lóc: mục tiêu T10e2 (chép ở mép sậy) khi có cá lóc | Cân bằng / đo | Phase 6, trước khi cá lóc vào hồ thật | Quyết định của người dùng hoặc game-designer | Review đối kháng 2026-12-12: cá lóc lấy phần của cả ba loài theo tỉ lệ, không chỉ của trắm, nhưng đặc tả chỉ đổi mục tiêu T10e. Lúc chạng vạng chép 24,6 % (cận 23 %); cá lóc lên trên khoảng 25,6 % (vẫn trong 18–28 % của đặc tả) thì T10e2 hỏng. Hướng: chuẩn hóa `chép / (1 − cá lóc)` trong 23–39. `TestMeasurements` trên fixture có in dòng chuẩn hóa này (chỉ báo cáo) |
| Đầu cần `snatch` cho cá lóc ("keng, im, keng") | Tín hiệu câu đáy | Sau playtest | Luật chuông mới (phá luật "keng là giật"), nhánh mới trong `actionTickS` | Bỏ khỏi cá lóc v2 2026-12-09; V1 dùng `pull` với `knocks [0,0]` |
| Cá thua được trong fight (cá lóc văng lưỡi khi lao vào) | Cơ chế | Sau playtest fight | Cân bằng fight sau playtest Phase −1 | Bỏ khỏi cá lóc v2 2026-12-09: với v1, 15 % số cá văng lưỡi dù người chơi kéo đúng |
| Bỏ `species_id` khỏi bản public của kết quả tuột (LINE_BREAK, HOOK_LOST, ABANDONED) | Protocol | Phase 6 hoặc 7 | Sinh lại golden phòng | Review đối kháng 2026-12-09: wire vẫn mang loài của cá tuột cho người xem, PLAN 16 "tuột cá không thông báo" chỉ được giữ ở UI |
| Ném lại có lợi với loài thưa (T12d, D5 của cá lóc) | Cân bằng / Fish AI | Phase 6, trước khi cá lóc vào hồ thật | Quyết định của người dùng | Đo 2026-12-09 trên fixture `snakehead-lake`: ném lại mỗi 30 s nhanh hơn để yên 9–11 %. Ba phương án dữ liệu đều không đạt (splash 2,5; chance 0,3; radius 5 + chance 0,25). Hướng sửa: luật P1/B1 cho loài thưa, nới mục tiêu, hoặc núm mới. Người dùng chốt 2026-12-11: chờ kết quả playtest cá lóc (phần quan sát ném lại) rồi mới quyết |
| Khu vực sông (`river_reach_01`) | Khu vực | Phase 6 | Bước 0 hạ tầng (hình học, sổ chỗ ngồi toàn server, `?zone=`); Bước 1 sau playtest ba loài; quyết định T12d/R4 | Đề xuất v2 đã qua review đối kháng và được người dùng duyệt 2026-12-11; Bước 0 đang làm: `docs/content/world/river-reach.md` |
| Suối (`stream_pools_01`) | Khu vực | Hoãn (Phase 6 hoặc sau) | (1) quyết định fight ở nước hẹp (đã chốt 2026-12-14, PLAN.md mục 16; còn mở: cá vẽ ra đứng im ở bờ, mục 16.1); (2) playtest fight và cân bằng lại fight; (3) một lõi mới đạt SU3 ≥ 1,3 cùng SU6 ≤ 1,1 trên bài đo trước S0, với luật Fish AI hiện có hoặc sau khi sông Bước 1 sửa P3/S1; (4) chọn loài (chỉ rô phi để thăm dò cảm giác trôi, chép khi có fight dọc khe, hoặc loài suối riêng) | **Hoãn 2026-12-12** sau hai vòng review đối kháng: `docs/content/world/stream.md`. Ém tiếng (v1) mất tác dụng khi vực hồi cá (1,10 lần); tầm với dưới tán (v2) thua ném thẳng ở mép tán (0,9 lần). Giữ được: quãng trôi ở server trong pha WAITING, khe 14 m × vực 28 m hồi cá như hồ. Nếu làm thì sau sông Bước 1 để dùng lại client |
| Ghềnh đá ven biển (`sea_rocks_01`) | Khu vực | Hoãn (Phase 6 hoặc sau) | Buổi playtest ba loài (gồm đoán loài toàn game); playtest fight và cân bằng lại fight; chọn `plunge`/`yank` cho chẽm (`/decision`); sửa lực ném phụ thuộc FPS (đã sửa 2026-12-14); thử client bọt và mực nước trên `flat-channel`; lý do muốn chẽm | **Hoãn 2026-12-14** sau một vòng review đối kháng (0 BLOCKER, 9 MAJOR): `docs/content/world/sea-shore.md`. Lõi đứng được (chẽm 1,45–1,58 lần khi theo con nước) nhưng tổng cá không tăng, khoảnh khắc riêng của hai loài chưa đạt, hai loài ghép từ loài đã có |
| Cá đối, cá chẽm | Loài cá | Cùng khu vực biển | Như dòng trên | Dữ liệu nháp trong `sea-shore.md` mục 5; khoảnh khắc "miệng mềm" và "nhảy sát bờ" chưa đạt (review 2026-12-14) |
| Cá khế: fight chạy dài, cần cuộn lớn | Loài cá và thiết bị | Sau biển | Thiết bị theo khu vực | Đo 2026-12-14: hết cuộn ở 76 % trận với bộ đồ mặc định |
| Bãi cát ném xa vượt sóng | Khu vực và thiết bị | Loại khỏi Phase 6 | Tầm ném > 25 m, cần và máy ném xa, câu đáy | Phương án B của đề xuất biển 2026-12-14 |
| Cầu cảng thả đứng theo tầng nước | Khu vực và kỹ thuật | Loại khỏi Phase 6 | Trục độ sâu trong Fish AI, hình học đi được giữa nước, fight biết vật cản | Phương án C của đề xuất biển 2026-12-14 |
| Fight ở nước hẹp: cá ra khỏi nước | Simulation / hiển thị | Phase 6, trước graybox sông Bước 1 | — | **Đã chốt và cài 2026-12-14** (PLAN.md mục 16, dòng "Fight ở nước hẹp"): chiếu `FishX/FishZ` về điểm nước gần nhất trên server, kết quả không đổi; kiểm bằng R13b của sông. Hồ thật đo 2026-12-14 (`TestFishOnWaterLakeFights -fishing.lakereport`, 4 chỗ × 81 trận): không hiếm như ước; đứng lùi 4 m thì 65–70 % trận và 6–13 % tick có cá được đưa về nước, đứng lùi 0,5 m thì 4–19 % trận; mọi điểm xuất hiện của hồ cách mép nước 4,0–5,0 m. Còn mở: cá vẽ ra đứng im ở bờ khi thu dây (PLAN.md mục 16.1, dòng "Cá vẽ ra đứng im ở bờ"). Còn lại trong backlog: fight biết bờ (bờ chặn cá, đổi mô hình), chỉ xét sau playtest fight. Số đo gốc 2026-12-12: kênh 28 m, phao dừng gần bờ mình, 90 % trận chép và 92–95 % trận trắm có lúc cá ra ngoài nước (vượt tới 31 m); khe 12–20 m: chép 64–91 %; rô phi không bị |
| Loài suối nhỏ (cá chát, cá sỉnh), chạy ngắn | Loài cá | Sau khi mở lại suối | `/content-design`, `/decision` (loài thứ năm) | Từ đề xuất suối: cá chạy ngắn thì ở được trong khe; bán kính để ý phải nhỏ hơn lề `noCast` nếu dùng lõi tầm với |
| Suối săn mồi bằng mồi giả (lure) | Kỹ thuật + loài | Sau Phase 6 | `/decision` (kỹ thuật và loài mới), Fish AI mồi di động | Phương án C của đề xuất suối; loại khỏi Phase 6 |
| Cá lăng | Loài cá | Sau Bước 1 sông và playtest ba loài | Sông, `/content-design` riêng | Chỉ phác trong đề xuất sông |
| Sông: fight theo dòng, ghìm phao, nước quẩn ngược, kè đứng được, khúc sông cong, thời tiết dùng chung giữa khu vực, F3 lấy mẫu phần quét | Cơ chế | Sau playtest sông | Sông Bước 1 | Để sau theo đề xuất sông v2 |
| Sông: dây câu không xuyên kè (va chạm dây với `solids`) | Hiển thị (client) | Sông Bước 1 | Kè có trong dữ liệu khu vực (`world.solids`); dây chỉ chạm `groundHeight`, kè không nằm trong địa hình | Nghi vấn từ review đối kháng diff client Bước 0 (2026-12-11): XPBD của dây chỉ va chạm với `groundHeight`, nên dây từ người đứng sau kè ra nước có thể vẽ xuyên khối kè, trái `.claude/rules/client.md` ("dây không xuyên địa hình"). Chưa có ảnh xác nhận; không sửa ở Bước 0 |
| Hồ dịch vụ (`service_pond_01`) | Khu vực | Phase 6 | Luật P8 (tranh cá, 2026-12-12) phải đạt đuôi chờ ở hàng 24 người; sửa lỗi P3 ở bờ thẳng; nợ Phase 4 (hai người thật, FPS trên GPU thật) | Đề xuất v1 đã review đối kháng 2026-12-11: `docs/content/world/service-pond.md`. **Người dùng tạm dừng ngày 2026-12-11:** quay lại sau khi trả nợ Phase 4 (hai người thật cùng hồ, FPS trên GPU thật) và sửa xong tranh cá. Luật P8 chung đã chốt 2026-12-12 (`docs/content/fish-ai/crowding.md`); luật "P8, bù cá thả" trong đề xuất ao là bản nháp cũ, phải đổi tên khi làm lại |
| Fish AI: đông người đứng gần nhau ở một chỗ làm chờ lâu gấp 3–4 lần và đảo tỉ lệ loài, kể cả trên hồ thật | Cân bằng / Fish AI | Phase 6 | Người dùng chốt 2026-12-11: sửa cho mọi khu vực (hồ, sông, ao); golden câu phao sinh lại có chủ đích. 2026-12-12: chốt luật P8 "nước chung hồi lại" (τ 20 s, mồi đã lắng), T34 ≥ 1,1, chấp nhận lợi thế tài khoản phụ; đang cài (`docs/content/fish-ai/crowding.md`) | Review đối kháng 2026-12-11 đo trên hồ thật, phao cách nhau khoảng 2,9 m, bot giật hoàn hảo, nghỉ 30 s. Ở 6 m: chờ 1 / 2 / 4 / 8 người là 25 / 34 / 104 / 76,5 s. Với 4 người, rô phi từ 73 % xuống 43 %; với 8 người, trắm từ 2 % lên 59 %. PLAN 16 có chủ đích cho tranh cá (T34 đòi ≥ 1,3 lần), nhưng T33/T34 chỉ đo cú cắn đầu tiên trên hồ mới, không đo lúc câu liên tục |
| Fish AI: P3 dư cá khi đĩa gần chạm bờ thẳng | Lỗi Fish AI | Phase 6, sông Bước 1 | — | Review 2026-12-11 ước dư 2,5–3 lần; đo lại 2026-12-11 (640 lượt × 10 phút, B1 và S1 tắt) chỉ còn +10,9 % tổng (rô phi +30 %) khi đĩa tiếp tuyến đúng bờ thẳng của kênh fixture, cách 13 m hoặc 15 m thì không lệch; hồ thật (bờ cong) không có lỗi. Bản sửa thử ở P4 (bước bị chặn vì đất ở ngoài đĩa thì tính là cá đã rời đĩa) đưa kênh về +2,6 % nhưng làm hồ thật thiếu thêm khoảng 3 điểm và đổi luồng ngẫu nhiên của người câu một mình, nên bị bỏ khỏi thay đổi P8 theo review; tìm cách sửa khác khi làm sông Bước 1 |
| Fish AI P8: lợi thế tài khoản phụ | Lạm dụng | Khi có kinh tế hoặc bảng xếp hạng | Kinh tế, bảng xếp hạng (đã dời) | Người dùng chấp nhận 2026-12-12: tài khoản phụ hoặc bot ném lại liên tục cạnh người câu làm người đó nhanh hơn khoảng 10 % (đo trên code thật 2026-12-12: nhỏ nhất 0,897 lần; lúc chốt ước 11–13 %) theo trung bình (luật cũ: không có lợi). Phương án đã thử: mồi phải nằm ≥ 30 s mới tính vào nước chung thì hết lợi thế nhưng đám đông ném lại sớm quay về chết chỗ. Xem lại cùng PLAN mục 12.4 |
| Fish AI P8: đuôi chờ ở hàng 24 người | Cân bằng | Trước sông Bước 1 và ao dịch vụ | — | Người dùng chấp nhận cho kênh fixture 2026-12-12, phải đạt trước khi làm sông Bước 1 hoặc ao. Kênh 24 người cách 4,5 m, phao 14 m: người giữa hàng chờ quá 3 phút ở khoảng 17–23 % lượt (một mình 3,3 %). Đo trên code thật 2026-12-12: kênh 14 m khoảng 22 %; hồ 12 m 8 người để mồi yên 12,5–13,3 %; hồ 12 m 8 người cùng ném lại sau 45–60 s không cắn 21–27 % (một mình 1–2 %). Cùng lúc: tối ưu tính O (lưới chỉ số vùng tính sẵn, cụm lớn tới khoảng 2,2 ms mỗi bước) vì mồi trôi trên sông làm O đổi mỗi bước. **Thử sửa 2026-12-14, bị chặn sau review đối kháng** (`docs/content/fish-ai/crowding.md`, mục cuối): bù nhanh hơn ở nước dưới ≥ 3 đĩa đưa kênh về 13–15 % nhưng tạo đường bơm cá theo nhóm 3–4 tài khoản cách 10–12 m (0,94–0,96 lần một mình) và làm rô phi lấn chép ban đêm. **Người dùng chọn 2026-12-14:** đặt lại mục tiêu đuôi bằng dữ liệu playtest (chu kỳ ném lại thật, mức chờ người chơi chịu được; đã thêm vào kịch bản playtest ba loài, mục 8 và 9) rồi mới sửa tiếp; vẫn là điều kiện trước sông Bước 1 và ao. Hướng sửa để dành: chặn tốc độ bù không vượt dòng vào P3 của một đĩa đứng một mình và bù trung tính theo loài |
| Fish AI P8: hồ thật, đám đông ném lại sau 45–60 s | Cân bằng | Phase 6, trước playtest đông người | Playtest (chu kỳ ném lại thật của người chơi) | Đo trên code thật 2026-12-12: hồ 12 m, 4–8 người cách 2,9 m, ai cũng ném lại sau 45–60 s không cắn thì ghế trong chờ quá 3 phút ở 21–27 % lượt (một mình 1–2 %; luật cũ 62–81 %). Để mồi yên thì 8–13 %. Chưa được người dùng chốt chấp nhận |
| Câu đáy | Kỹ thuật câu | Phase 6 | Bộ chỉ báo tín hiệu đầu cần; loader nhiều method; playtest ba loài (cho C+) | Đề xuất v2 (C′: chuông + đầu cần, Fish AI không đổi) đã qua review đối kháng và được người dùng duyệt 2026-12-09, đang làm: `docs/content/techniques/bottom-fishing.md`. Để sau: C+ (lọc loài theo cá thể ở B1), chạm dây, đi lại khi gác cần, chuông có vị trí |
| Hộp lưỡi: lưỡi chuyên dụng đổi loài cắn (tác động của cỡ lưỡi) | Thiết bị | Sau playtest | Fish AI: cá nhớ mồi đã chê hoặc lọc ở bước phát hiện; lưỡi phải có cái giá lên chính loài mục tiêu | Bản v1 bị review bác 2026-12-03 (lưỡi to vẫn 57 % rô phi ở bến, lưỡi cơ bản bị lấn át, lưỡi nhỏ xóa khoảnh khắc của rô phi); xem `docs/content/progression/phase-5-journal-and-hooks.md` mục 8. 2026-12-12: luật B1′ của mồi đã là "lọc ở bước phát hiện"; nếu làm lưỡi thì lưỡi phải tác động trục khác loài (cỡ cá, cửa sổ giật), không thì trùng với mồi |
| Economy, cửa hàng, bán cá, nâng cấp thiết bị | Tiến trình | Sau Phase 7 | Chống bot (PLAN 12.4); fight có thể thua | Dời khỏi Phase 5 theo quyết định người dùng 2026-12-03 |
| Bảng kỷ lục của hồ, bảng xếp hạng | Tiến trình | Sau Phase 7 | Chống bot | Dời khỏi Phase 5 |
| Thành tích kỹ năng (đỡ cú bùng nổ của trắm, giật trúng liên tiếp) | Tiến trình | Sau playtest | Ghi sự kiện ngoài lúc cá lên bờ; fight cân bằng lại | Chưa thiết kế |
| Mồi theo loài | Thiết bị | Phase 6 | Playtest ba loài (phần I) | Đề xuất v2.1 `docs/content/equipment/species-baits.md`. Người dùng chọn bản thăm dò D 2026-12-12: luật B1′, `CastRequest.bait_id`, chỉ ngô, chỉ qua fixture `bait-probe`. Bản đầy đủ (HUD, chọn mồi) chỉ khi P-B1 đạt, P-B3 có lý do chơi rõ, và TB4′ đạt sau khi cân bằng fight (hiện TB4′ không đạt ở bến ban đêm và mép nông lúc chạng vạng). Mồi chuyên không dùng được ở chỗ đông (nhóm 4–6 người câu ngô ở bến chờ 67–86 s); "P8 theo lớp" quyết sau playtest |
| Lá sắn (mồi cho trắm) | Thiết bị | Sau thăm dò mồi | Thiết kế lại | Loại khỏi bản thăm dò 2026-12-12: ở sậy trung vị chờ 57,5–61 s (PLAN 2.6 đòi 20–45 s); chỗ khác chỉ 50–68 % lượt có cắn trong 180 s (T6 đòi ≥ 80 %); fight dài thì lá ở sậy cho trắm mỗi phút 1,03–1,13 lần mồi cám; trên fixture cá lóc, lá xóa cá lóc (19 → 0 %) |
| Mồi sống (cá lóc) | Thiết bị | Sau playtest cá lóc và quyết định T12d | Cá lóc vào hồ thật | Đo 2026-12-12 trên fixture: cá lóc 59 % ở mép sậy lúc chạng vạng nhưng trung vị chờ 103 s, chỉ 64 % lượt có cắn trong 180 s, cá lóc mỗi phút +20 % so với mồi cám (áp đảo) |
| Việc làm trong lúc chờ cắn (thả thính, đổi vị trí, đọc bọt tăm) | Cơ chế | Phase 3 | Mật độ cá theo vùng | Chưa thiết kế |
| Thả thính: điểm tụ cá tạm thời do người chơi tạo | Cơ chế | Sau Phase 3 | vùng `circle` trong `habitats` của Fish AI; input và vật phẩm mới | Chưa thiết kế; ý tưởng từ `docs/content/fish-ai/phase-3-fish-ai.md` |
| Chỉnh độ sâu phao (rô phi ăn lửng, chép ăn đáy) | Cơ chế | Sau MVP | Tầng nước theo loài, UI chỉnh phao | Chưa thiết kế; ý tưởng từ `docs/content/fish-ai/phase-3-fish-ai.md` |
| Mật độ cá đổi theo buổi và thời tiết | Cân bằng | Phase 6 | Weather & Time (PLAN.md mục 6.3), `habitats` của Fish AI | Chưa thiết kế; ý tưởng từ `docs/content/fish-ai/phase-3-fish-ai.md` |
| Mật độ cá cạn theo áp lực câu rồi hồi lại | Cân bằng | Sau MVP | Fish AI Phase 3; quyết định cá chung hay riêng (PLAN.md mục 16.1) | Chưa thiết kế; Phase 3 cố ý không làm |
| Vùng lặng: chỗ vừa giật hoặc vừa kéo cá im một lúc | Cơ chế | Sau playtest | Fish AI Phase 3 | Cắt khỏi Fish AI Phase 3 (v3, 2026-12-02); xét lại sau playtest |
| Trận kéo cá làm hoảng cá gần đó | Cơ chế | Sau playtest | Fish AI Phase 3 | Cắt khỏi Fish AI Phase 3 (v3, 2026-12-02); xét lại sau playtest |
| Rô phi đi theo đàn, cắn theo đợt | Loài cá | Sau playtest | Fish AI Phase 3 | Cắt khỏi Fish AI Phase 3 (v3, 2026-12-02); xét lại sau playtest |
| Gốc cây chìm: điểm có tên nhiều cá chép | Khu vực | Sau playtest | Fish AI Phase 3; client đặt đồ vật theo dữ liệu | Cắt khỏi Fish AI Phase 3 (v3, 2026-12-02); xét lại sau playtest |
| Cá không theo mồi ra vùng nước nó không ưa (`suitability`) | Cân bằng | Sau playtest | Fish AI Phase 3 | Cắt khỏi Fish AI Phase 3 (v3, 2026-12-02); xét lại sau playtest |
| Cá chép cũng nghi mồi vừa ném | Cân bằng | Sau playtest | Fish AI Phase 3 | Cắt khỏi Fish AI Phase 3 (v3, 2026-12-02); xét lại sau playtest |
| Dấu hiệu khi cá chê mồi và khi cá bắt đầu kiểm tra mồi; ba mức cường độ | Cơ chế | Sau playtest | Dấu hiệu mặt nước của Phase 3 | Cắt khỏi Fish AI Phase 3 (v3, 2026-12-02); xét lại sau playtest |
| Cá nhớ mồi đã chê, cá thể được giữ lại sau khi thu cần, chọn mồi theo độ hấp dẫn và khoảng cách | Cơ chế | Sau playtest | Fish AI Phase 3; mồi theo loài | Cắt khỏi Fish AI Phase 3 (v3, 2026-12-02); xét lại sau playtest |

## Vấn đề cân bằng đã biết (chờ playtest, chưa sửa)

Phát hiện bởi review đối kháng của Phase 2, ngày 2026-12-02. Mọi con số cân bằng vẫn ở trạng thái `assumed`.

| Vấn đề | Bằng chứng | Hướng xử lý dự kiến |
|---|---|---|
| Một chính sách một dòng thắng mọi trận | "Thu dây trừ khi hãm đang trượt" bắt được 400/400 con ở cả ba loài | Cân bằng lại sau playtest của Phase −1 |
| Khoảnh khắc đặc trưng của trắm cỏ bỏ qua được | Không thu dây cho tới khi cá kiệt sức rồi mới kéo: 104/114 con lên bờ mà không có lần bùng nổ nào | Cá ngoan không nên tự cạn sức; xét lại thứ tự "kiệt sức" và "bùng nổ" |
| Fight cá rô phi không có quyết định | Mọi mức hãm cho cùng kết quả | Có thể chấp nhận nếu rô phi là cá "dễ" |
| Cân nặng cá nhẹ suy ra được từ lực căng đầu trận | Ước lượng đúng trong 5 g ở 157/157 con rô phi | Chấp nhận, hoặc bỏ phụ thuộc cân nặng trong lực giật |

## Nợ thiết kế về bot (chấp nhận tới khi có economy hoặc bảng xếp hạng, PLAN.md mục 12.4)

Xác nhận bởi hai vòng review đối kháng của Phase 2, ngày 2026-12-02. Server chặn được việc giả kết quả và việc đoán trước, nhưng không chặn được một bot chỉ phản ứng với thứ nó thấy.

| Vấn đề | Bằng chứng |
|---|---|
| Đọc phao quá dễ với máy | Bot dùng ba ngưỡng đơn giản trên tư thế phao giật trúng 100% cả ba loài với độ trễ tới 0,5 giây; chỉ rô phi phạt phản ứng chậm hơn |
| Chọn loài gần như miễn phí | Hình dạng chuyển động của phao lộ loài trước cửa sổ giật; thu cần về chỉ tốn khoảng nghỉ 1 giây |
| Chọn cân nặng rẻ với cá nhẹ | Lực căng ở tick đầu của trận lộ cân nặng; nới hết hãm và không thu dây là bỏ được con cá sau vài giây |
| Bot chọn cá nặng để săn Cúp | Lực căng tick đầu lộ cân nặng rô phi; dây kéo ra lộ cân nặng chép sau vài giây; bỏ cá thường tiết kiệm ~40 s mỗi con chép. Chỉ lợi cho chính tài khoản đó (review Phase 5) |
| Bot đặt được mức hãm tối ưu mỗi tick | Giới hạn nấc hãm tính theo message, không theo thời gian |

## Nợ từ review Phase 3 (2026-12-02)

- `fishAi.roamTurnEveryS`, `cruiseSpeedMs`, `approachSpeedMs`: đổi 25–40 % không làm đỏ mục tiêu đo nào. Cần nêu người chơi cảm nhận chúng thế nào và thêm mục tiêu, hoặc bỏ tham số.
- Phá người khác bằng cách ném phao lên phao họ mỗi 2 giây: tỉ lệ chép cắn trong 180 s ở thềm giảm từ 94 % xuống 83 %, trắm ở mép sậy từ 99 % xuống 89 %. Thiết kế đang coi là chấp nhận được; xem lại khi có nhiều người chơi thật (Phase 4).
- Người đang câu nhận 8–12 dấu hiệu mặt nước mỗi phút; chưa có playtest để biết có quá dày không.
- Gợn lăn tăn ở xa khó thấy trên ảnh chụp headless; cần người thật nhìn trên GPU thật.
- Mô hình làm phẳng tương phản mật độ gần ranh vùng: loài chủ của vùng ít hơn dữ liệu khoảng 10 % (chép ở thềm −10,6 %, trắm ở mép sậy −10,3 %), loài phụ nhiều hơn 7–14 %; tổng ba loài bù trừ nên T13 vẫn đạt. Có từ bản đầu của Fish AI, cơ chế chưa xác nhận (nghi bước đổi hướng P4). Sửa P4 hoặc ghi sai số này vào thiết kế trước khi cân bằng tỉ lệ loài.
- **Đã sửa 2026-12-14:** lực ném phụ thuộc FPS (QA cổng Phase 3, 2026-12-03: ở 1–2,6 FPS giữ 250–450 ms gửi `power 0`; ở khoảng 4 FPS giữ 1000 ms ra 0,68–0,89). Nguyên nhân: thanh lực cộng dồn theo bước cố định, nên nhấn và nhả trong cùng một bước cho 0, và frame bị kẹp 0,25 s làm mất thời gian. Giờ lực tính theo thời gian giữ thật từ `event.timeStamp` (`fishingInput.ts`, `fishingSession.ts`). Đo lại trên Chrome headless với server thật (`fishing-real.mjs --hold`): 2,6 FPS giữ 400 ms ra 0,442 (lý thuyết 0,364); 1,9 FPS giữ 1000 ms ra 0,984 và 0,911 (lý thuyết 0,909). Phần lệch còn lại khoảng một frame, do trình duyệt giao sự kiện trễ khi luồng chính bận. Chưa đo trên GPU thật ở 60 FPS.

## Sau ngày/đêm và thời tiết v1 (Phase 6, 2026-12-03)

| Tên | Phụ thuộc | Ghi chú |
|---|---|---|
| Thời tiết tác động lên cá | `weatherSalt` phải là bí mật cấu hình ngoài repo; đo lại 4 buổi × 3 thời tiết | v1 cố ý không làm |
| Gió làm phao trôi | Sửa simulation phao | |
| Sương dày, bão, sấm | | |
| Mùa | | |
| Ghi buổi vào `catch_records` | Sửa schema, `/decision` | Sổ cá ghi "bắt lúc chạng vạng" |
| Dự báo thời tiết | Lịch phải bí mật nếu thời tiết tác động lên cá | |
| Mây thể tích, hạt mưa ở Low, âm thanh thu thật, pha mặt trăng, đèn đội đầu | | Ngoài bản nhỏ của v1 |
| ~~Gợi ý buổi trong sổ cá lẫn tiếng Việt giữa UI tiếng Anh~~ | | **Đã sửa 2026-12-14:** thêm `periodHintEn` (đi cặp với `periodHintVi`, như `earlyMissVi/En`), client hiện bản tiếng Anh; đã xem trên trình duyệt với server thật. Đề xuất nháp sông, suối, biển còn ghi `periodHintVi` một mình; thêm bản tiếng Anh khi đưa vào dữ liệu |

## Từ review đối kháng cổng đọc được (Phase 6, 2026-12-08)

| Việc | Ghi chú |
|---|---|
| Hiệu chỉnh sàn 20 px / ΔL\* 3 bằng người nhìn | Bài thử phát hiện bắt buộc chọn trên các crop sát ngưỡng (25–40 px). Hiện là sàn kỹ thuật; mặt nước có vân sóng che lấp |
| Đo lăn tăn so với mưa | Cặp nhiễu của phép đo không thấy vòng mưa nhấp nháy (mưa đứng yên khi đo). Spec mục 1 đòi lăn tăn phân biệt được với hạt mưa |
| Độ lặp giữa các lượt đo | Hai lượt cùng code lệch tới 2 lần ở dòng sát ngưỡng (vị trí cá, dấu hiệu rút lại). Cần nhiều mẫu mỗi điều kiện |
| Exposure theo độ cao mặt trời lúc chạng vạng | Sau sàn ánh sáng, độ rọi chạng vạng ≥ đêm, nhưng đường exposure lúc chạng vạng (≈ 1,1) thấp hơn đêm (≈ 1,85), nên trên màn hình chạng vạng trời quang vẫn tối hơn đêm. Sửa đường exposure là đổi cách nhìn toàn cảnh; cần duyệt bằng ảnh |
| Đo ở độ phân giải khác 720p và DPR 2, trên GPU thật | Số pixel không bất biến theo độ phân giải |
| Camera góc nhìn thứ nhất: phao ở cảnh chính chưa đo | Inset vẫn có trong góc nhìn thứ nhất |
