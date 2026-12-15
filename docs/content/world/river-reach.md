# Khu vực sông: quãng sông đồng bằng có kè đá (`river_reach_01`), v2

- **Loại:** khu vực.
- **Phạm vi:** Phase 6 (PLAN.md mục 15, dòng "River"; mục 2.2, dòng "Sông").
- **Phiên bản:**
  - v1 (2026-12-11) do agent `game-designer` soạn.
  - v2 cùng ngày, sau review đối kháng hai reviewer: 0 BLOCKER, 8 MAJOR, 9 MINOR/NIT.
- **Trạng thái:** người dùng duyệt v2 và cách chia ba bước ngày 2026-12-11 (PLAN.md mục 16, dòng "Khu vực sông (Phase 6)"). Bước 0 đã implement 2026-12-11 (commit `9a666bc`): hình học dùng chung, sổ chỗ ngồi toàn server, chọn khu vực qua `?zone=`, kênh phẳng chỉ ở fixture `flat-channel`. Hồ giữ từng bit (R0). Bước 1 chờ kết quả buổi playtest ba loài.
- **Số liệu:** mọi số là `assumed`.
- **Cách đọc tài liệu:**
  - Phần "v2" (mục A–G) thay thế mọi chỗ mâu thuẫn ở bản v1 phía dưới.
  - Bản v1 giữ lại để thấy lý do và các phần không đổi: ba phương án, trải nghiệm, rủi ro.

## A. Chia ba bước

| Bước | Gồm | Khi nào | Công (ngày người, `assumed`) |
|---|---|---|---|
| 0. Hạ tầng | Interface hình học Go + TS (ellipse nguyên văn, giữ bit hồ; channel); vùng `strip`/`rect`; khối rắn; di chuyển trên kênh; sổ chỗ ngồi toàn server (đặt chỗ dưới khóa `Manager`, phòng cũ xác nhận đuổi trước `Welcome`, nhả khi hết giữ chỗ); gỡ phần client gắn cứng vào hồ (`startGame.ts:329`, `signIntake.ts:147-149`, `placement.ts`, fake server/bot, test prediction); đổi khu vực bằng tải lại trang với `?zone=`; R0, R12. Chưa có sông thật trong `zones.json`; kiểm bằng một kênh phẳng chỉ ở fixture | Ngay; dùng lại được cho hồ dịch vụ | 11,5–14 |
| 1. Sông graybox | Trường dòng, phao trôi D1–D7, Fish AI F1–F2, ba loài, client graybox, `contrast-shots` cho sông, R1–R15 | Sau kết quả buổi playtest ba loài (sông đọc lại tín hiệu phao và fight còn nợ playtest; C′ P2 chưa có) | 15,5–21 (+2–3 nếu cần F3) |
| 2. Hoàn thiện | Asset (tre, kè, bãi bồi), âm thanh đầy đủ, tab sổ cá | Sau buổi playtest sông riêng (PR1–PR7, 45–60 phút/người, ≥ 5 người); dừng nếu PR1–PR3 hỏng | 4–6 |

`river_reach_01` chỉ vào `zones.json` thật sau khi R0–R15 đạt, hoặc khi người dùng chấp nhận lệch.

## B. Trường dòng và phao trôi (sửa v1 mục 4.1–4.2)

**Trường dòng:**

- Liên tục và không âm: `profile` theo `n` (nội suy tuyến tính).
- `pockets` là các vũng lặng: nhân tốc độ với `factor`, nối mềm ra ngoài trong dải `blendM`.
- **Bỏ nước quẩn ngược và ô lệch dòng.** Trường có đảo chiều luôn có điểm tốc độ 0 giữa nước, tức có "khựng giả".
- Kè nằm trong vũng lặng.
- `InWater`, `RegionAt` và `ShoreDistM` loại khối rắn. Hai đầu kênh là giới hạn; ném ra ngoài bị từ chối như ném lên đất.

**Phao trôi** (hàm thuần, bước cố định, không rút RNG; trạng thái `drifting → swinging → resting`):

- **D1.** `pos += floatFactor × v(pos) × dt`. Va chạm trượt từng trục như `world.Step`.
- **D2.** `drifting` kết thúc khi xảy ra một trong bốn điều sau:
  - khoảng cách tới người ≥ `lineLimitM` (dây căng);
  - đã trôi `maxDriftS`;
  - tới gần đầu kênh;
  - độ dời thật trong 1 s < `stuckM`.

  Khi kết thúc: ở nước chậm (< `restMaxWaterMs`) thì `resting` tại chỗ. Ngược lại phao `swinging` về phía bờ gần với tốc độ `swingMs`, rồi `resting` ở nước chậm.
- **D3.** Khi cá cắn, hành vi theo `float.biteDrift` của loài:
  - `hold` (chép, trắm): gốc phao đứng yên.
  - `carry` (rô phi): gốc phao vẫn trôi.

  Tín hiệu phát quanh gốc phao. Trên sông, dấu `side` (rút như cũ) được đặt lại để Dx chỉ ngược dòng, nên kéo đi hay trôi ngang không bao giờ trông như phao trôi tiếp.
- **D4.** Không lộ trước cú cắn (R6).
- **D5.** Câu đáy không trôi. Độ cong sẵn của ngọn cần chỉ cộng vào phần vẽ, không vào `tip_dy` hay luật chuông (R14).
- **D6.** Đặt lại đầu vào fight lúc giật trúng, chỉ trên khu vực có `current`: `yaw = atan2(phao − người)`, `distanceM = hypot(...)`, trước `NewFight`. Mô hình fight không đổi. Luật `lineLimitM ≤ castDistanceM[1] < spoolCapacityM`. Đo bằng R13.
- **D7.** Hồ không chạy D1–D6; giữ từng bit (R0).

**Phân biệt cuối đường trôi với cá giữ phao:**

| | Cá giữ | Cuối đường trôi |
|---|---|---|
| Chuyển động | Đứng ngay giữa làn đang chạy, rồi nâng hoặc kéo ngược dòng | Quét chéo về bờ mình |
| Chỗ đứng | Nước chạy | Luôn ở nước chậm |
| Vệt V | Có | Không, khi đã đứng |

- Vệt V do client tính từ độ lệch vận tốc phao (snapshot) so với vận tốc nước (dữ liệu), ngưỡng `wakeMinMs`. Client không đọc phase.
- Rô phi (`carry`) không tạo vệt V.
- Cú giữ tách rô phi khỏi hai loài kia ngay từ tick đầu. Đây là mở rộng của nợ bot "hình dạng phao lộ loài"; ghi backlog.

## C. Fish AI với mồi di động, bản nhỏ (thay v1 mục 4.3)

- **F1.** `Pond.MoveBait(owner, x, z)`:
  - gọi ở mỗi bước AI (2 Hz), chỉ trên khu vực có `current`, chỉ cập nhật `b.x/z`;
  - `approach()` đã nhắm lại mồi ở mỗi bước, nên không phải sửa;
  - cá INSPECTING đi theo mồi, giữ `inspectDistM` (vì `decide()` không kiểm khoảng cách).
- **F2.** Hai đồng hồ:
  - `age` (từ lúc chạm nước) giữ nguyên cho B1, S1 và `onDecision`;
  - `stillAge` chỉ cho stillBait ở B4, chỉ đặt lại trong `MoveBait` khi mồi nhanh hơn `stillSpeedMs`. Ở hồ, `stillAge ≡ age` từng bit.
  - Hệ quả: phao trôi vẫn được cá để ý sau 6 s lắng, còn trắm gần như chỉ ăn mồi đang nằm yên.
- **F3 (có điều kiện).** Lấy mẫu phần đĩa mới quét qua. Chỉ làm nếu R9 cho thấy cuối lượt trôi còn dưới 70 % tích phân mật độ (+2–3 ngày).
- **Dấu hiệu:** nhánh G1 của chủ phao (`floatViewM` 6 m) đi theo phao trôi. Đo số dấu hiệu bằng R15.

## D. Dữ liệu v2 (sửa v1 mục 6, `assumed`)

**Hình học và di chuyển:**

- `castDistanceM` [6, 25].
- Kênh `originX` −100, `lengthM` 200, `widthM` 28.
- Kè `sM` [72, 75], `nM` [0, 7].
- Spawn x = −70, −52, −34, −16, 2, 20, 38, 56 (cách đều 18 m, z 8), `minSpawnSpacingM` 15. Spawn cách hai đầu kênh ≥ `lineLimitM`.

**`current`:**

- `floatFactor` 0,8; `lineLimitM` 25; `maxDriftS` 75; `endMarginM` 8; `stuckM` 0,05; `restMaxWaterMs` 0,12; `swingMs` 0,4; `stillSpeedMs` 0,08; `wakeMinMs` 0,15.
- `profile` (`nM`: `speedMs`): 0: 0,02 · 4: 0,08 · 6: 0,30 · 10: 0,50 · 14: 0,85 · 20: 0,85 · 23: 0,30 · 25: 0,08 · 28: 0,02.
- `pockets`: `groyne_pocket`, rect `sM` [66, 92], `nM` [0, 9], `factor` 0,1, `blendM` 3.

**Habitat:**

- Ràng buộc: mật độ chép ở mọi vùng sông ≤ mức tốt nhất của hồ cùng buổi (ngày 1,0; chạng vạng 1,2; đêm 1,2).

| Vùng | Ở đâu | Rô phi | Chép (ngày / chạng vạng / đêm) | Trắm |
|---|---|---:|---|---:|
| `groyne_pocket` | rect s 66–92, n 0–9 | 0,4 (đêm 0,25) | 1,0 / 1,2 / 1,2 | 0,6 |
| `slack_margin` | n 0–4,6 | 1,4 (đêm 0,8) | 0,25 / 0,8 / 0,6 | 0,3 |
| `seam` | n 4,6–10 | 0,2 | 1,0 / 1,0 / 0,85 | 0,15 |
| `main_current` | n 10–23 | 0,02 | 0,35 | 0,03 |
| `far_bamboo` | n 23–28 | 0,1 | 0,3 | 1,4 |

- Bán kính để ý (4/7/9 m) lớn hơn bề rộng làn, nên các làn trộn loài; tỉ lệ thật đo bằng R5.

**`species.json`:** thêm `float.biteDrift`: rô phi `carry`, chép và trắm `hold`. Validator chỉ bắt buộc field này với loài nằm trong khu vực có `current`.

**Tốc độ phao (tính tay):**

| Làn | Tốc độ |
|---|---|
| Ven bờ | 0,016–0,09 m/s |
| Đường ranh | khoảng 0,10–0,40 m/s |
| Lòng sông | 0,40–0,68 m/s (ném thẳng khoảng 30 s tới lúc dây căng; ném chếch 45° khoảng 55 s) |

**Validator:**

- `lake`/`channel` loại trừ nhau.
- `kind: river` ⇔ có `current`.
- `profile` phủ `[0, widthM]`, mọi tốc độ ≥ 0.
- `pockets` trong kênh, `0 < factor ≤ 1`.
- `lineLimitM ≤ castDistanceM[1]`.
- Khoảng cách spawn và spawn cách hai đầu kênh.
- Khối rắn nằm trong nước chậm.
- Kiểm trôi trên lưới (R11).

**Protocol:** chỉ sửa chú thích `float_x/z` và `float_dx`.

## E. Bài đo (thay v1 mục 10)

| # | Đo | Mục tiêu |
|---|---|---|
| R0 | Hồ: hai golden, vector fight, đầu cần, di chuyển, T1–T22, D3, D4/D5, J1 | Trùng từng bit, không sinh lại |
| R1 | Chờ cắn với chì đáy: vũng kè, ranh, ven bờ, lòng sông | Trung vị 25–45 / 25–45 / 15–30 / 45–90 s |
| R2 | Phao trôi ở ranh, ném chếch 30°, trôi hết rồi ném lại | Trung vị 25–60 s; P(có cắn trong một lượt) 30–60 % |
| R3 | Cắn mỗi phút: phao trôi (R2) so với chì đáy ở điểm tốt nhất | Tỉ số 0,8–1,25 (quyết định F3 cùng R9) |
| R4 | Ném lại sau 8/15/25 s so với trôi hết | ≤ +5 %, có đường ra (dưới bảng) |
| R5 | Tỉ lệ loài theo vùng × kỹ thuật | Trắm trên phao trôi ≤ 5 %; trắm ở bờ tre hoặc đáy vũng ≥ 30 %; chép ở ranh ≥ 55 % |
| R6 | Không lộ | `FloatX/Z` trùng tới tick cắn |
| R7 | D3 trên sông | ≤ 10 % |
| R8 | J1 phao: con chép Cúp đầu tiên | 0,9–1,3 lần hồ |
| R8b | J1 chì đáy ở vũng kè | ≥ 0,9 lần chỗ chép tốt nhất của hồ |
| R9 | Số cá trong đĩa trôi ở cuối lượt | ≥ 70 %; hỏng thì làm F3 |
| R10 | Mồi đáy của người bên cạnh khi có phao trôi qua | ≥ 0,85 lần (theo mức chấp nhận của nợ Phase 3) |
| R11 | Trường dòng trên lưới | Mọi đường trôi kết thúc trong nước và trong thời gian giới hạn; 0 lần đứng ở nước chạy khi chưa có cắn; 0 lần kẹt |
| R12 | Sổ chỗ ngồi | Join khi đang chơi, khi giữ chỗ, khi tab ẩn; Leave tới muộn; hai Join song song; khi đang fight; `no_takeover`: luôn đúng một chỗ |
| R13 | Tick FIGHTING đầu tiên | `fish_x/z` cách phao < 0,5 m; \|Phi\| ≤ `maxPhiRad` |
| R13b | Mọi tick FIGHTING, chép, trắm và rô phi, ở mọi chỗ phao dừng | `fish_x/z` trong nước ở 100 % tick; trên vùng nước lồi, độ dời mỗi tick của điểm hiển thị ≤ độ dời của điểm thô; gần khối rắn, độ dời có giới hạn theo cỡ khối; lực căng, stamina và kết quả trùng từng bit với bản không chiếu |
| R14 | Chuông khi ngọn cần cong sẵn | 0 tiếng |
| R15 | Dấu hiệu mỗi phút với phao trôi | Báo cáo, so với 8–12/phút ở hồ |

**Đường ra của R4 nếu hỏng** (cùng cơ chế P1 với T12d của cá lóc). Người dùng chọn trong cùng lần quyết định T12d:

- (a) Đổi mục tiêu: ở sông, ném lại khi hết đường trôi là vòng chơi; chỉ cấm ném lại sớm dưới 15 s nhanh hơn quá 5 %.
- (b) Làm F3.
- (c) Luật P1′ cho mồi trên khu vực có dòng chảy (đổi luật Fish AI, cần `/decision`).

Người thiết kế nghiêng về (a), cộng (b) nếu R9 hỏng.

## F. Cổng đọc được và playtest

**Cổng đọc được:**

- Thêm phao đang trôi ở inset, vệt V và vệt bọt đường ranh vào `contrast-shots`.
- Gate ≥ 20 px ở mọi buổi × thời tiết, Low và High. **Không miễn gate lúc tối.**
- Nếu hỏng, chỉnh trong phạm vi vật lý.

**Playtest:** buổi sông riêng, sau Bước 1, ít nhất 5 người, 45–60 phút mỗi người.

| # | Đo | Đạt khi |
|---|---|---|
| PR1 | Điểm rơi ở phút 10–20 | Rơi vào ranh và vũng kè ≥ 1,5 lần phần diện tích; ≥ 40 % lần ném vào làn nhanh là ném chếch lên |
| PR2 | "Làm sao biết cá cắn khi phao đang trôi?" | ≥ 4/5 người nói "phao đứng lại" hoặc "đi ngược dòng" |
| PR3 | "Phao dạt vào bờ rồi đứng, có phải cá không?" | ≥ 4/5 người trả lời đúng; số lần giật chỉ báo cáo |
| PR4 | "Ở sông dùng phao hay đáy, vì sao?" | ≥ 3/5 người nêu lý do gắn với dòng nước hoặc chỗ cá |
| PR5 | Chọn khu vực tự do 15 phút | Mỗi khu vực ≥ 30 % người chọn |
| PR6 | "Chờ chán" (1–5) | Sông không tệ hơn hồ |
| PR7 | Bài phân biệt loài trên phao trôi | Không thấp hơn hồ quá 15 điểm; tách riêng chép và trắm kéo ngược dòng |

## G. Review đối kháng v1 → v2

| # | Mức | Phát hiện | Sửa |
|---|---|---|---|
| 1 | MAJOR | Fight neo vào điểm rơi và hướng ném | D6 đặt lại `yaw`/`distanceM` lúc giật trúng; `lineLimitM ≤ castDistanceM[1]`; R13 |
| 2 | MAJOR | Một đồng hồ `age` cho cả B1 và stillBait | F2: `age` và `stillAge`; ở hồ bằng nhau từng bit |
| 3 | MAJOR | Vệt V báo giả; vệt V theo phase thành đèn báo chung; miễn gate lúc tối; Dx trùng trục dòng | Cuối đường trôi quét về bờ và nghỉ ở nước chậm; vệt V theo độ lệch vận tốc; rô phi `carry`; Dx ngược dòng; không miễn gate |
| 4 | MAJOR | Trường đảo dấu tạo khựng giả; phao kẹt; `restSpeedMs` vô dụng | Trường liên tục, không âm, có vũng; va chạm trượt từng trục; D2 theo độ dời thật và thời gian; R11 |
| 5 | MAJOR | Chi phí thiếu và cộng sai | 11,5–14 / 15,5–21 / 4–6 ngày, đã gồm các khoản thiếu |
| 6 | MAJOR | Chỗ quẩn đông chép hơn hồ | Ràng buộc mật độ; R8b |
| 7 | MAJOR | Không ghép được vào buổi ba loài | Chia ba bước; playtest sông riêng |
| 8 | MAJOR (nghi vấn) | R4 gần như chắc trượt, không có lối ra | Ba đường ra, gắn với quyết định T12d |
| 9–17 | MINOR/NIT | Tốc độ sai; spawn; Leave/Join trên cùng socket; tầm ném; ném chếch không có lợi; R3/R5/R10; quét đè đĩa người khác; độ cong sẵn ngọn cần; nhịp `MoveBait`, `floatViewM` | Đã sửa ở các mục B–F |

---

# Bản v1 (giữ để tham chiếu; mục A–G ở trên thay mọi chỗ mâu thuẫn)


- **Loại:** khu vực.
- **Phạm vi:** Phase 6 (PLAN.md mục 15, dòng "River"; mục 2.2, dòng "Sông").
- **Trạng thái:** đề xuất v1 (2026-12-11), do agent `game-designer` soạn. Chưa review đối kháng, chưa được người dùng duyệt.
- **Số liệu:** mọi số là `assumed`.

## 0. Hiện trạng code liên quan

- **Server đã có nhiều phòng theo khu vực.**
  - `session.Manager` tạo một `Session` cho mỗi zone; `JoinSession.zone_id`, `Welcome.zone_id` và `REASON_UNKNOWN_ZONE` đã có.
  - Lỗ hổng: tài khoản chỉ bị kiểm trùng trong một phòng (`room.findUser`). Khi có hai khu vực, một tài khoản có thể câu ở cả hai cùng lúc.
- **Hình học hồ là ellipse, cứng ở cả hai phía.**
  - Go: `gamedata.World.ShoreDistM/AngleDeg/PointAt`, cung sậy theo độ, hộp bao của G2, `world/movement.go` cùng vector dùng chung.
  - Client: `terrain.ts` dựng lưới cực; `lakeScene.buildWater` là hình chữ nhật bao ellipse.
  - Đây là khoản tốn nhất.
- **Phao chưa từng di chuyển.** `Angler.floatX/Z` gán một lần; `Pond.AddBait` giữ mồi cố định; `remoteFishing.ts` gán thẳng `floatX`, không nội suy. Ngược lại, `FishingState.float_x/z` đã gửi mỗi snapshot.
- **Fight là mô hình một chiều.**
- **Bảng `game_sessions.location_id` đã có**, nên không cần migration.
- **Nước ở client** là một mặt phẳng PBR với normal map trôi theo một hướng chung.

## 1. Ba phương án

| | **A. Sông lớn đồng bằng, câu thả trôi (chọn)** | B. Quãng sông ghềnh đá | C. Nhánh sông lặng |
|---|---|---|---|
| Người chơi thấy | Sông đục phù sa rộng khoảng 28 m. Giữa dòng chảy nhanh có vệt bọt, ven bờ lặng, đường ranh ở giữa. Kè đá với chỗ nước quẩn phía sau; bờ tre | Đá, nước trắng, túi nước nhỏ | Gần như hồ dài |
| Làm gì khác | Đọc làn nước, ném chếch thượng nguồn để phao trôi qua chỗ cá, chờ phao "khựng"; chọn phao trôi hay chì giữ đáy | Ném chính xác vào túi nước; phao trôi rất nhanh | Như hồ |
| Khác hồ, nhận ra không cần đọc tên | Rất rõ | Rất rõ | Yếu |
| Đụng simulation | Có | Có, nặng hơn | Không |
| Kết luận | **Chọn** | Bỏ: đây là khu vực "Suối", đắt, tín hiệu khó đọc | Bỏ: đắt mà gần như không mới; phần nước lặng đã có trong A |

**Lý do chọn A:** dòng chảy là khác biệt người chơi cảm nhận ngay, và A biến nó thành quyết định: làn nào, ném lên bao xa, phao hay đáy. A cũng cho câu đáy C′ lý do chọn mà nó còn thiếu (`bottom-fishing.md` mục 0.2): phao trôi đi tìm cá, chì giữ một chỗ.

## 2. Trải nghiệm

Lan vào bờ sông qua link `…/?zone=river_reach_01`. Sông nâu đục, giữa sông có vệt bọt trôi nhanh từ trái sang phải, sát bờ nước gần như đứng, giữa hai bên là một đường gợn mảnh. Hơi xuôi về bên phải có một kè đá, sau kè nước quẩn thành vũng.

Lan ném thẳng ra như ở hồ: phao bị cuốn nhanh, khoảng 20 s sau đứng lại ở cuối đường trôi, dây căng, không có cá. Lần sau cô ném chếch lên thượng nguồn và ngắn hơn. Phao rơi vào đường ranh, trôi chậm ngang trước mặt, inset bám theo. Một vệt bọt tăm đuổi theo phao. Phao bỗng **khựng lại giữa dòng**, chân phao có vệt chữ V, rồi phao nâng lên và kéo đi: cá chép, đúng tín hiệu cô đã biết ở hồ.

Bạn cô chọn câu đáy. Chì nằm im sau kè, ngọn cần cong sẵn vì nước kéo dây, chuông im. Bạn cô ít phải làm gì nhưng chỉ chờ được một chỗ; Lan phải ném lại liên tục nhưng phao đi qua nhiều chỗ.

## 3. Điểm khác biệt

| Thứ nhận ra | Vì sao không cần tên hay số |
|---|---|
| Phao tự trôi; mỗi làn một tốc độ | Thấy phao đi, thấy vệt bọt |
| **Khựng giữa dòng là cá cắn** (khoảnh khắc đặc trưng) | Phao đang đi bỗng đứng, có vệt chữ V; chỉ có ở nước chảy |
| Cuối đường trôi: phao đứng, dây căng | Đứng ở chỗ cố định, không có vệt V |
| Chỗ quẩn sau kè | Phao trôi ngược về chân kè |
| Chì giữ đáy | Cần cong mà chuông không kêu |
| Âm thanh | Tiếng sông khác tiếng hồ; gần kè có tiếng nước óc ách |

Hồ vẫn có lý do để chọn:

| Hồ | Sông |
|---|---|
| Khu vực mặc định cho người mới; cá đầu tiên dưới 3 phút | Không phải nơi bắt đầu |
| Mép sậy chắc trắm (mồi nằm yên) | Trắm hiếm, chỉ có ở chỗ quẩn và bờ tre bên kia |
| Đọc nước tĩnh | Chủ động hơn: ném, trôi, ném lại |

Thời gian tới Cúp ở sông không được ngắn hơn hồ (R8). Người muốn thư giãn chọn hồ; người muốn bận tay chọn sông.

## 4. Cơ chế

### 4.1. Hình học: đoạn sông thẳng (`world.channel`)

- Hình chữ nhật trong hệ `(s, n)`:
  - `s` dọc dòng chảy, 0 → `lengthM`, xuôi dòng theo +x;
  - `n` ngang sông, 0 ở bờ gần, `widthM` ở bờ xa;
  - người chơi đứng ở `n ∈ walkNM`, quay về +z, nước chảy từ trái sang phải;
  - `shoreDistM = min(n, widthM − n)`.
- Bờ xa chỉ là phông cảnh. Kè đá là khối rắn.
- Vùng habitat kiểu `strip {nM}` và `rect {sM, nM}`.
- **Interface hình học dùng chung Go và TS:** `ShoreDistM`, `InWater`, `RegionAt`, `Bounds`, `ClampWalk`. Có hai bản cài: ellipse (hồ, giữ nguyên từng bit) và channel.

### 4.2. Dòng chảy (server quyết định, client chỉ vẽ)

- `current.profile`: tốc độ xuôi dòng theo `n`, nội suy tuyến tính.
- `current.cells`: các ô ghi đè, ô đầu tiên khớp thắng. Bản nhỏ nhất có `deflect` (trước kè) và `eddy` (sau kè, dòng ngược −0,12 m/s).

Luật trôi, là hàm thuần chạy theo bước cố định, không rút số ngẫu nhiên:

- **D1.** Từ tick đầu WAITING, mỗi tick: `pos += floatFactor × v(pos) × dt`. Phao không ra khỏi nước và không vào khối rắn.
- **D2.** Phao dừng khi đã trôi đủ `maxDriftM`, hoặc khi tốc độ < `restSpeedMs`.
- **D3.** Từ tick cá cắn, phao dừng tại chỗ. Tín hiệu `FloatDy/Dx/Tilt` của loài phát quanh vị trí dừng, như ở hồ.
- **D4.** Không lộ gì trước cú cắn: đường trôi chỉ phụ thuộc điểm rơi, dữ liệu dòng công khai và thời gian. Có test riêng (R6).
- **D5.** Câu đáy không trôi.
- **D6.** Khu vực không có `current` thì không có đường code mới. Hồ đứng yên từng bit; golden giữ nguyên.

Phân quyền:

- **Server quyết định:** vị trí phao, phao đã lắng chưa, mồi có nằm yên không, cú cắn, cửa sổ, kết quả.
- **Client gửi:** như hiện nay, không gửi vị trí phao.
- **Client vẽ:**
  - nội suy `float_x/z` giữa các snapshot, không dự đoán đường trôi (bất biến 4);
  - inset bám phao;
  - vệt chữ V khi vận tốc phao lệch xa vận tốc nước tại chỗ;
  - dây võng về hạ lưu (XPBD chỉ để vẽ);
  - ngọn cần câu đáy cong sẵn theo tốc độ nước, không bao giờ vượt ngưỡng chuông;
  - normal map trôi theo làn, vệt bọt dọc đường ranh.

### 4.3. Fish AI với mồi di động

`Pond.MoveBait(owner, x, z)`, chỉ gọi ở khu vực có `current`.

- **M1.** Phần đĩa mới mà mồi quét qua được lấy mẫu như P1 (Poisson theo `dmax` × diện tích quét). Cá ở lại phía sau bị P5 xóa. Số cá kỳ vọng trong đĩa bằng tích phân mật độ (R9).
- **M2.** Cá APPROACHING được cộng thêm độ dời của mồi trong bước đó, rồi mới tiến `approachSpeedMs × dt`. Cá INSPECTING giữ khoảng cách với mồi.
- **M3.** "Mồi nằm yên" tính theo vận tốc: tuổi mồi đếm từ lần cuối mồi nhanh hơn `stillSpeedMs`. Ở hồ, giá trị này giống hệt hiện nay. Hệ quả: trắm gần như không ăn phao đang trôi, nhưng ăn phao đã nằm yên và ăn chì đáy.
- **M4.** `landingSettleS` không đổi. S1 chỉ áp ở điểm rơi.

### 4.4. Fight

Không đổi ở bản nhỏ nhất. Dòng chảy kéo cá để sau playtest fight.

**Đã chốt 2026-12-14 (PLAN.md mục 16, dòng "Fight ở nước hẹp"):** mô hình fight một chiều đưa cá ra khỏi nước trên kênh 28 m (review đối kháng đề xuất suối, 2026-12-12: phao dừng gần bờ mình thì 90 % trận chép và 92–95 % trận trắm có lúc cá ở ngoài nước, vượt tới 31 m). Cách xử lý: mô hình và kết quả giữ nguyên, `FishX/FishZ` được chiếu về điểm nước gần điểm thô nhất trên server (không giữ `D`), cá trượt dọc bờ. Kiểm bằng R13b. Fight biết bờ để sau playtest fight.

### 4.5. Chọn và đổi khu vực

- **Client:**
  - màn chọn chỗ câu có thẻ Hồ / Sông (ảnh và một dòng mô tả, không có số);
  - tham số URL `?zone=`;
  - menu "Đổi chỗ câu": gửi `LeaveSession` rồi `JoinSession(zone_id)` và dựng cảnh mới;
  - người mới mặc định vào hồ.
- **Server:**
  - sổ chỗ ngồi cấp `Manager` (`userID → zoneID`), mỗi tài khoản một chỗ trên toàn server;
  - vào khu vực khác khi chỗ cũ còn sống thì dùng luật tiếp quản: mã 4004, cá đang mắc thành `OUTCOME_ABANDONED`.

### 4.6. Sổ cá

- Kỷ lục theo loài dùng chung mọi khu vực.
- Gợi ý theo khu vực đang đứng, có tab theo khu vực.
- `journal_complete` giữ nguyên.

## 5. Loài cá

Bản nhỏ nhất dùng lại ba loài MVP; chỉ habitat là mới.

| Vùng | Ở đâu | Rô phi | Chép | Trắm | Đọc thế nào |
|---|---|---:|---:|---:|---|
| `groyne_eddy` | rect s 65–80, n 0–8 | 0,4 | 1,6 | 0,8 | Chỗ "đẹp" duy nhất |
| `seam` | n 5–10 | 0,2 | 1,1 | 0,15 | Đường ranh, cho phao trôi |
| `slack_margin` | n 0–5 | 1,4 | 0,25 | 0,3 | Rô phi ven bờ |
| `main_current` | n 10–21 | 0,02 | 0,35 | 0,03 | Nhanh, ít cá |
| `far_bamboo` | n 21–28 (cần lực ném ≥ khoảng 0,85) | 0,1 | 0,3 | 1,4 | Chỗ của trắm |

- Ban đêm theo luật của hồ: chép vào ven bờ, rô phi giảm.
- **Loài mới chỉ phác** (phải qua `/content-design` riêng): cá lăng ở lòng sông, ăn đáy, mạnh ban đêm, đầu cần "cắm" xuống, fight ghì đáy. Không vào khu vực thật trước buổi playtest ba loài, theo tiền lệ cá lóc.
- Cá lóc không ở sông, vì là cá nước đứng.

## 6. Dữ liệu nháp (`zones.json`, phần thêm vào mảng `zones`, `assumed`)

```json
{
  "id": "river_reach_01", "nameVi": "Quãng sông kè đá", "kind": "river", "inMvp": false, "maxPlayers": 8,
  "methods": ["float", "bottom"], "species": ["tilapia", "common_carp", "grass_carp"], "castDistanceM": [10, 25],
  "world": {
    "channel": { "originX": -80, "originZ": 10, "lengthM": 160, "widthM": 28 },
    "walkNM": [-14, -0.5],
    "solids": [ { "id": "groyne_01", "rect": { "sM": [62, 65], "nM": [0, 7] } } ],
    "spawnPoints": [ { "x": -60, "z": 8, "yaw": 0 }, { "x": -40, "z": 8, "yaw": 0 }, { "x": -20, "z": 8, "yaw": 0 }, { "x": 0, "z": 8, "yaw": 0 },
                     { "x": 20, "z": 8, "yaw": 0 }, { "x": 30, "z": 8, "yaw": 0 }, { "x": 45, "z": 8, "yaw": 0 }, { "x": 60, "z": 8, "yaw": 0 } ]
  },
  "movement": { "walkSpeedMs": 1.6, "runSpeedMs": 3.6 },
  "current": {
    "floatFactor": 0.8, "maxDriftM": 16, "restSpeedMs": 0.02, "stillSpeedMs": 0.08,
    "profile": [ { "nM": 0, "speedMs": 0.03 }, { "nM": 5, "speedMs": 0.12 }, { "nM": 10, "speedMs": 0.55 }, { "nM": 14, "speedMs": 0.9 },
                 { "nM": 21, "speedMs": 0.9 }, { "nM": 24, "speedMs": 0.25 }, { "nM": 28, "speedMs": 0.03 } ],
    "cells": [ { "id": "deflect", "rect": { "sM": [56, 62], "nM": [0, 7.5] }, "alongMs": 0.1, "acrossMs": 0.3 },
               { "id": "eddy", "rect": { "sM": [65, 80], "nM": [0, 8] }, "alongMs": -0.12, "acrossMs": 0 } ]
  },
  "journalHints": {
    "tilapia": { "hintVi": "Rỉa ven bờ chỗ nước lặng", "hintEn": "Nibbles in the slack water by the bank", "region": "slack_margin", "periodHintVi": "Ban đêm ít ăn" },
    "common_carp": { "hintVi": "Nằm sau kè và dọc đường ranh nước, phao đang trôi thì khựng lại", "hintEn": "Holds behind the groyne and along the seam; a drifting float stops dead", "region": "groyne_eddy" },
    "grass_carp": { "hintVi": "Chỉ ăn mồi nằm yên: bờ tre bên kia hoặc chân kè", "hintEn": "Takes only a still bait: the far bamboo bank or the foot of the groyne", "region": "far_bamboo" }
  },
  "habitats": { "regions": [
    { "id": "groyne_eddy", "nameVi": "Chỗ quẩn sau kè", "rect": { "sM": [65, 80], "nM": [0, 8] }, "density": { "tilapia": 0.4, "common_carp": 1.6, "grass_carp": 0.8 }, "densityAt": { "night": { "tilapia": 0.25 } } },
    { "id": "slack_margin", "nameVi": "Ven bờ nước lặng", "strip": { "nM": [0, 5] }, "density": { "tilapia": 1.4, "common_carp": 0.25, "grass_carp": 0.3 }, "densityAt": { "twilight": { "common_carp": 0.8 }, "night": { "tilapia": 0.8, "common_carp": 0.6 } } },
    { "id": "seam", "nameVi": "Đường ranh nước", "strip": { "nM": [5, 10] }, "density": { "tilapia": 0.2, "common_carp": 1.1, "grass_carp": 0.15 }, "densityAt": { "night": { "common_carp": 0.85 } } },
    { "id": "main_current", "nameVi": "Lòng sông", "strip": { "nM": [10, 21] }, "density": { "tilapia": 0.02, "common_carp": 0.35, "grass_carp": 0.03 } },
    { "id": "far_bamboo", "nameVi": "Bờ tre bên kia", "strip": { "nM": [21, 28] }, "density": { "tilapia": 0.1, "common_carp": 0.3, "grass_carp": 1.4 } }
  ] }
}
```

Luật kiểm thêm:

- `world.lake` và `world.channel` loại trừ nhau.
- `profile` sắp theo `nM` và phủ `[0, widthM]`.
- Ô dòng nằm trong lòng sông.
- Kiểm trôi trên lưới điểm rơi mỗi 0,5 m (R11).
- `kind: river` thì phải có `current`; hồ thì không được có.

Cách đọc các con số:

- Đường ranh trôi khoảng 0,3–0,45 m/s, nên 16 m mất 35–55 s.
- Lòng sông khoảng 0,72 m/s, nên mỗi lượt khoảng 22 s, ít cá.

**Protocol:** không cần thay đổi.

- Phao trôi đi qua `float_x/z`.
- Chọn khu vực dùng `JoinSession.zone_id`.
- Tiếp quản dùng mã 4004 và `REASON_ALREADY_PLAYING`.
- Tùy chọn thêm `GET /api/zones` cho sĩ số.

## 7. Tương tác với nội dung đang có

- **Golden câu phao:** hồ không có `current` nên D6 không thêm đường code nào. Refactor hình học phải giữ hồ từng bit. R0 là cổng chặn.
- **Câu đáy:** sông tạo lý do chọn kỹ thuật. Kết quả P2 trên sông có thể làm C+ bớt cần; người dùng quyết.
- **Cá lóc và fixture:** fixture vá theo id khu vực, nên thêm sông không ảnh hưởng. Phải kiểm loader fixture khi có hai khu vực.
- **Thời tiết:** salt theo `zone.ID`, nên sông và hồ có thể mưa khác nhau. Có thể thêm `weatherZone` để dùng chung; người dùng chọn.
- **Cổng đọc được:** thêm phao trôi ở inset, vệt V, vệt bọt đường ranh.
  - Vệt bọt là vật lớn, đếm 20 px như mọi vật (chốt 2026-12-15, PLAN.md mục 16 dòng "Độ đọc được theo buổi và thời tiết").
  - Nếu hỏng lúc tối: vẽ dày hơn hoặc miễn gate lúc tối.
- **Độ trong của nước:** sông đục phù sa ở cả hai nhánh của câu hỏi 16.1. Nếu hồ chọn nước trong thì vật liệu nước cần tham số theo zone (+0,5 ngày).
- **Rủi ro làm nội dung khác vô dụng:** phao trôi áp đảo chì (chặn bằng R3); sông nhanh tới Cúp hơn hồ (chặn bằng R8).

## 8. Chi phí (`assumed`)

| Hạng mục | Ngày |
|---|---:|
| Interface hình học Go và TS, vùng `strip`/`rect`, validator, kiểm trôi | 4–5 |
| Di chuyển trên bờ sông, sinh lại vector | 1,5 |
| Trôi phao trong `Angler` (D1–D6), test | 2–3 |
| Fish AI M1–M3, `MoveBait`, đo R1–R9 | 4–5 |
| Sổ chỗ ngồi toàn server, đổi khu vực, test race | 1,5–2 |
| Client chọn khu vực, `?zone=`, dựng cảnh theo khu vực, sổ cá theo tab | 2–3 |
| Client sông graybox: địa hình kênh, nước theo làn (shader WebGL2), nội suy phao, inset bám phao, vệt V, dây võng | 4–5 |
| Asset: tre, kè (từ đá có sẵn), bãi bồi | 2–3 |
| Âm thanh sông | 1–1,5 |
| QA | 2–3 |
| **Tổng bản đầy đủ** | **24–32** |

Phần hạ tầng (hình học tách interface, chọn và đổi khu vực, sổ chỗ ngồi toàn server, sổ cá nhiều khu vực) khoảng 9–11 ngày, dùng lại được cho hồ dịch vụ.

**Để sau, vượt Phase 6:**

- dòng chảy tác động fight (sau playtest fight);
- cá lăng;
- phím ghìm phao;
- kè đứng lên được, khúc sông cong, bờ xa đi được, mực nước lên xuống;
- chống bot (Phase 7);
- 24 người (hồ dịch vụ).

Không cần Redis, service mới, physics engine đa dụng hay WebGPU.

## 9. Phiên bản nhỏ nhất (khoảng 80 % giá trị)

Giá trị của sông nằm ở ba thứ: đọc làn nước và thả phao tới chỗ cá; "khựng" giữa dòng; phao hay chì có lý do.

- **Bước 1, graybox, khoảng 13–16 ngày:**
  - đoạn sông thẳng, một kè, chỗ quẩn;
  - D1–D6 và M1–M3;
  - ba loài cũ;
  - chọn khu vực, `?zone=`, sổ chỗ ngồi toàn server;
  - client graybox với nước theo làn, vệt bọt, vệt V, inset bám phao, tiếng sông;
  - đo R1–R12.
  - Sau đó playtest PR1–PR3. Nếu người chơi không nhận ra làn hay khựng thì dừng trước khi làm art.
- **Bước 2, hoàn thiện, khoảng 8–12 ngày:** asset, âm thanh đầy đủ, contrast-shots, sổ cá theo tab, PR4–PR5.

Đã cân nhắc và bỏ:

- lạch nước chảy vào hồ: đổi hồ, phá golden;
- dùng ellipse dẹt làm sông: habitat sai.

## 10. Bài đo tự động (`assumed`)

| # | Đo | Mục tiêu |
|---|---|---|
| R0 | Hồ không đổi: hai golden, vector fight, vector đầu cần, T1–T22, D3, D4/D5, J1 | Trùng từng bit, không sinh lại |
| R1 | Chờ cắn với mồi đứng yên: chỗ quẩn / ranh / ven bờ / lòng sông | Trung vị 20–40 / 25–45 / 15–30 / 45–80 s |
| R2 | Phao trôi ở đường ranh, chính sách "trôi hết rồi ném lại" | Trung vị 25–50 s; xác suất có cắn trong một lượt trôi 35–60 % |
| R3 | Số cắn mỗi phút, phao trôi so với đáy | Tỉ số 0,8–1,25 |
| R4 | Không bơm được: ném lại sau 8/15/25 s so với trôi hết | Không nhanh hơn quá 5 % |
| R5 | Tỉ lệ loài theo vùng × kỹ thuật | Trắm trên phao trôi ≤ 5 %; chép ở đường ranh ≥ 70 % |
| R6 | Không lộ: cùng điểm rơi, có và không có cá | `FloatX/Z` trùng từng tick tới tick cắn |
| R7 | D3 trên sông | Chênh ≤ 10 % |
| R8 | J1: tới con chép Cúp đầu tiên | 0,9–1,3 lần so với hồ |
| R9 | T13 cho đĩa mồi di động | ±15 % |
| R10 | Người bên cạnh: số cắn của mồi đáy khi một phao khác trôi qua | ≥ 0,85 lần |
| R11 | Kiểm trôi trên lưới | 100 % dừng trong nước, ngoài khối rắn, trong `maxDriftM` |
| R12 | Sổ chỗ ngồi, race test | Luôn chỉ một chỗ; cá ở chỗ cũ thành ABANDONED |

## 11. Rủi ro và lạm dụng

| Rủi ro | Xử lý |
|---|---|
| Hai tab ở hai khu vực, câu gấp đôi | Sổ chỗ ngồi toàn server (R12) |
| Ném ngắn liên tục để quét cá mới | M1; R4 (T12d của cá lóc cho thấy rủi ro này có thật) |
| Bot nhận ra "khựng" | Không mới, là nợ bot PLAN 12.4 |
| Bot tính đường trôi tối ưu | Chấp nhận: đó cũng là kỹ năng của người chơi |
| Thả phao trôi qua chỗ người khác | R10; spawn cách nhau ≥ 15 m; `maxDriftM` 16 m |
| Mọi người dồn về kè | Chỗ quẩn rộng 15 m; có chỗ thay thế; theo dõi khi playtest |
| Phao trôi khó đọc tín hiệu nhỏ (rô phi) | Rô phi ở nước lặng; inset bám phao; PR2 |
| Refactor hình học làm lệch hồ | R0 là cổng chặn |

## 12. Playtest

Không giải thích trước cho người chơi về làn nước.

| # | Đo | Đạt khi |
|---|---|---|
| PR1 | Điểm rơi phao sau 10 phút | Tỉ lệ rơi vào ranh và chỗ quẩn ≥ 1,5 lần phần diện tích tới được; ≥ 50 % lần ném ở phút 10–20 chếch thượng nguồn |
| PR2 | "Làm sao biết cá cắn khi phao đang trôi?" | ≥ 4/5 người tự nói ý "khựng / ngừng trôi" |
| PR3 | Giật nhầm ở cuối đường trôi | ≤ 10 % sau 10 phút |
| PR4 | "Ở sông bạn dùng phao hay đáy, vì sao?" | ≥ 3/5 người nêu lý do gắn với dòng nước hoặc chỗ cá |
| PR5 | Cho chọn khu vực tự do 15 phút | Mỗi khu vực ≥ 30 % người chọn |
| PR6 | Tự đánh giá "chờ chán" | Sông không tệ hơn hồ |
| PR7 | Phân biệt loài trên phao trôi | Không thấp hơn ở hồ quá 15 điểm |

Phụ thuộc playtest còn nợ: PR7 chỉ có nghĩa sau buổi ba loài. Có thể ghép PR1–PR4 vào cuối buổi ba loài.
