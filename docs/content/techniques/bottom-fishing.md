# Câu đáy có chuông đầu cần (`bottom`), v2

- **Loại:** kỹ thuật câu.
- **Phạm vi:** Phase 6 – World Expansion (PLAN.md mục 15, dòng "Bottom fishing"; backlog dòng "Câu đáy").
- **Phiên bản:**
  - v1 (2026-12-09) do agent `game-designer` soạn.
  - v2 cùng ngày, sau review đối kháng hai reviewer: 0 BLOCKER, 13 MAJOR (trùng một phần giữa hai reviewer), khoảng 13 MINOR. Bảng sửa ở cuối tài liệu.
- **Trạng thái:** người dùng duyệt C′ ngày 2026-12-09, và duyệt làm song song với playtest ba loài (PLAN.md mục 16). Protocol chờ `game-architect` duyệt.
- **Bản tối thiểu cho Phase 6:** C′. C+ là bước sau, có điều kiện (mục 0.3).
- **Số liệu:** mọi con số là `assumed`. Chưa mô phỏng, chưa playtest. Ước lượng pixel là tính tay, phải đo bằng `contrast-shots.mjs`.

## 0. Phương án

### 0.1. So sánh

| | A. Đầu cần cầm tay, chỉ nhìn | B. Bite alarm, cá tự mắc | C. Chuông + `methodFactor` ở B4 (v1) | **C′. Chuông + đầu cần, Fish AI không đổi (chọn)** | C+. C′ + lọc theo cá thể ở B1 (sau) |
|---|---|---|---|---|---|
| Kênh đọc | Inset đầu cần | Âm thanh, phản xạ | Chuông, đầu cần, inset | Chuông, đầu cần, inset | Như C′ |
| Giật đúng lúc | Có | Không (tự mắc) | Có | Có; cửa sổ bằng câu phao | Như C′ |
| Khác loài khi câu đáy | Không | Không | Có nhưng loãng: đo thật bến vẫn 76 % rô phi, sậy chỉ giảm khoảng 7 điểm | Không | Có, không loãng |
| Câu phao còn lý do dùng | Có | Có | Không chắc: chép trội ở đáy, nhất là đêm | Theo tình huống và sở thích (0.2) | Theo loài, chỗ và tình huống |
| Đụng Fish AI, D3, `/decision` luật cá | Không | Có | Có (B4) | **Không** | Có (B1) |
| Công (ngày) | khoảng 7 | khoảng 15+ | khoảng 12 | **khoảng 13** | C′ + 2–3 |
| Kết luận | Bỏ: bản phao nghèo hơn | Bỏ: mất kỹ năng giật, ba loài chung một tín hiệu, bot treo máy dễ | **Bác:** cơ chế loãng, câu phao thua | **Chọn** | Để sau, có điều kiện |

Vì sao C bị loãng:

- Ở B4, cá chê không sinh tín hiệu nào: `pond.go` `decide` gọi `refuse`, cá về ROAMING rồi thử lại ngay (B6 không có trí nhớ).
- Hạ `takeChance` chỉ làm loài đó chậm lại vài giây kiểm mồi, không loại nó khỏi cuộc đua.
- Hộp lưỡi v1 bị bác vì đúng lý do này (`docs/content/progression/phase-5-journal-and-hooks.md` mục 8).

### 0.2. Với C′, người chơi có gì để chọn

Nói thẳng: **C′ không tạo lý do chọn theo loài hay chiến thuật.** Lý do chỉ là tình huống và sở thích. Lý do đó có thật nhưng nhỏ.

- **Phao cho thấy cá đang tới.** Inset phao chiếu mặt nước quanh mồi, nên thấy vệt bọt và vòng xoáy (G4) 10–30 s trước cú cắn: kỹ năng "đọc nước" (G7). Câu đáy nghe được cú cắn nhưng mù lúc cá tới, vì inset chiếu đầu cần trên nền trời, còn ở 20–25 m dấu hiệu trong cảnh chính gần như không thấy.
- **Đáy cho phép nhìn đi chỗ khác:** dõi dấu hiệu ở xa (G2) để chọn chỗ ném sau, xem người bên cạnh, xem trời. Đây không phải hành động mới, vì di chuyển vẫn khóa khi đang câu. Chỉ là tự do của sự chú ý.
- **Ban đêm:** chuông nghe như nhau ở mọi buổi. Lý do này yếu: đo tương phản (một lượt, Low, 2026-12-14) cho phao phát sáng ban đêm ở inset rõ hơn ban ngày (đêm mưa 719 px so với 190 px ngày quang), nên phao không khó đọc hơn ban đêm và câu đáy không có lợi thế đọc ban đêm. Ban đêm dễ đọc hơn là đánh đổi đã chấp nhận (PLAN.md mục 16, 2026-12-04). Review đối kháng cổng Phase 6, 2026-12-15.
- **Phao cũng có tiếng:** phao đã có tiếng `plip` (`fishingSession.ts`). Phao cho một tiếng mỗi lần chìm; chuông mã hóa cả nhịp lẫn biên độ.

Nếu playtest P2 cho thấy người chơi chỉ dùng một kỹ thuật, hoặc không nói được lý do, thì làm C+.

### 0.3. C+: khác biệt theo loài không bị loãng (bước sau)

- **Luật B1′:**
  - Lần đầu một cá thể ROAMING xét một mồi đáy, server rút một lần `U(0,1) < ai.bottomEligibility` của loài và ghi kết quả vào cá thể đó (cờ "ăn đáy").
  - Cá không có cờ bỏ qua mọi mồi đáy. Cá có cờ đi theo B1–B8 như cũ.
- **Không loãng:** cá không có cờ không bao giờ tới hay thử lại mồi đáy, nên mật độ hiệu dụng nhân đúng với hệ số.
- **Hệ số chỉ ≤ 1:** câu đáy lọc bớt loài, không đẩy nhanh loài nào. Số chép mỗi giờ gần bằng câu phao.
- **Câu phao giữ bit-for-bit:** chỉ rút số khi hồ có mồi đáy.
- **Dấu hiệu:** cá không có cờ vẫn lượn và phát G3, nhưng không tới mồi nên không có G4 sát mồi. Đo với luật B1′ của mồi (2026-12-12): lăn tăn của loài bị lọc trong 2 m quanh mồi chỉ còn khoảng 0,3–0,4 lần, tức mặt nước quanh mồi yên hơn, không có cảnh "lượn mà không ăn".
- **Cơ chế chung với mồi (2026-12-12):** luật B1′ của mồi theo loài (`docs/content/equipment/species-baits.md`) là cùng cơ chế, cờ theo loại mồi. Nếu sau này làm C+ thì dùng chung cơ chế đó. Mồi không thay được C+, vì mồi áp như nhau cho phao và đáy; điều kiện để làm C+ dưới đây giữ nguyên.
- **Ước lượng thô:** muốn bến còn khoảng 60/40 thì hệ số rô phi khoảng 0,2. Tốc độ cắn ở bến khi đó còn khoảng 30 %, trung vị chờ khoảng 50 s. Đây là cái giá thật, phải đo.
- **Chi phí:** 0,5–1 ngày code, 1–2 ngày đo theo buổi và chạy lại D3, cộng `/decision` sửa B1.
- **Điều kiện để làm:**
  1. playtest phân biệt ba loài ở câu phao đã qua (nợ Phase 2–3);
  2. P1 câu đáy đạt;
  3. P2 cho thấy C′ thiếu lý do chọn.
- **Phương án thay thế:** "cá nhớ mồi đã chê" nặng hơn, không đề xuất.

## 1. Trải nghiệm người chơi

Chạng vạng, Minh ở thềm dốc. Cậu bấm B: phao biến khỏi dây, hòn chì thế chỗ, chì rơi "tõm" nặng hơn tiếng phao. Nhân vật cắm cần lên hai cọc, ngọn cần sơn cam trắng ngẩng lên trời, chuông lủng lẳng. Camera trượt sang một bên để thấy cây cần theo chiều ngang. Inset chiếu ngọn cần trên nền trời.

Minh xoay camera ra giữa hồ, thấy vòng xoáy ở mép sậy và ghi nhớ cho lần ném sau. Chuông "tính… tính", hai cú gõ nhỏ. Rồi "tinh tinh tinh" dày dần, chuyển sang "keng keng" trầm khi ngọn cần cong xuống. Cậu giật: chép chạy dài.

Lần sau chỉ có một tiếng "cạch" rồi im, ngọn duỗi thẳng ra. Minh chờ. Chuông lại reo dồn, cậu giật trúng con trắm.

Ở bến, chuông lăn tăn từng chuỗi ngắn, rồi bỗng một "keng" và im bặt, ngọn ghì xuống: rô phi đã ngậm mồi. Giật muộn thì nghe "cạch": mồi đã mất.

Người bạn ngồi cạnh câu phao. Anh thấy vệt bọt tiến về phao từ nửa phút trước; Minh thì không thấy.

## 2. Điểm khác biệt

Không cần đọc tên hay số vẫn nhận ra:

- không có phao, cần nằm trên cọc, tiếng chì rơi khác;
- tín hiệu đến qua nhịp chuông;
- mất phần báo trước "cá đang tới".

| Loài | Đầu cần | Chuông | Lúc cửa sổ mở |
|---|---|---|---|
| Rô phi (`tap`) | Gõ 1,2–1,8 cm từng cú; ghì 5 cm, giữ 0,5 s; bật lên (mất mồi) | Chuỗi "tinh" ngắn; một "keng" trầm; im; "cạch" | Cùng lúc với "keng" đầu tiên |
| Chép (`pull`) | 1–2 cú gõ; cong dần 12 cm; ghì 0,6 s; giật tới 22 cm | Vài tiếng lẻ; "tinh" dồn thành "keng"; im; "keng" dồn dập | Khi chuông vừa chuyển sang "keng" |
| Trắm (`dropback`) | Nhích, nghỉ; bật lên 5 cm (dây chùng), giữ 0,5 s; kéo xuống 10 cm, ghì | Một "tinh"; im; "cạch"; im; "tinh" dồn thành "keng"; im ở cuối | Lúc chuông kêu lại sau khoảng im |

Chép và trắm phân biệt bằng phần mở đầu (gõ, so với "cạch" rồi im) và phần kết (réo, so với im). Tốc độ tiếng khi kéo gần nhau (khoảng 25 so với 31 tiếng/s), nên không dùng làm dấu hiệu.

## 3. Cơ chế (C′)

### 3.1. Chọn kỹ thuật

- Ở phase Idle, phím B hoặc nút HUD đổi phao ↔ đáy. Vào phòng mặc định là phao.
- Client gửi lựa chọn kèm mỗi `CastRequest.method`. Server từ chối nếu `zones[].methods` không có kỹ thuật đó.
- Đổi kỹ thuật phải thu cần và ném lại, chịu cooldown và `landingSettleS`, nên không khai thác được.

### 3.2. Server: tín hiệu đầu cần

`MakeBiteScript(sp, method, …)` thêm ba nhánh, chỉ dùng trục `Dy` (độ lệch ngọn cần, m; âm là bị kéo xuống). `StrikeAt`, `strikeGraceS` và luật "chỉ lộ tư thế của tick hiện tại" giữ nguyên.

```go
case gamedata.BottomTap: // tilapia
	n := randInt(rng, b.Taps)
	for i := 0; i < n; i++ {
		d := randRange(rng, b.TapDepthM)
		keys = append(keys, Keyframe{T: t}, Keyframe{T: t + b.TapDownS, Dy: -d}, Keyframe{T: t + b.TapDownS + b.TapUpS})
		t += b.TapDownS + b.TapUpS + randRange(rng, b.GapS)
	}
	windowStart = t
	windowEnd = t + b.TakeRampS + b.TakeHoldS // 0.6 s, as the float
	keys = append(keys, Keyframe{T: t}, Keyframe{T: t + b.TakeRampS, Dy: -b.TakeDepthM}, Keyframe{T: windowEnd, Dy: -b.TakeDepthM},
		Keyframe{T: windowEnd + b.ReleaseS, Dy: b.ReleaseKickM}, // bait gone: the tip springs up
		Keyframe{T: windowEnd + b.ReleaseS + settleS})
case gamedata.BottomPull: // common carp
	n := randInt(rng, b.Knocks)
	for i := 0; i < n; i++ {
		keys = append(keys, Keyframe{T: t}, Keyframe{T: t + b.KnockS/2, Dy: -b.KnockDepthM}, Keyframe{T: t + b.KnockS})
		t += b.KnockS + randRange(rng, b.KnockGapS)
	}
	pullEnd := t + b.PullS
	holdEnd := pullEnd + b.HoldS
	runEnd := holdEnd + b.RunS
	windowStart = t + b.WindowDelayS // when the bell turns heavy; the validator checks it
	windowEnd = runEnd               // 2.0 s, as the float
	keys = append(keys, Keyframe{T: t}, Keyframe{T: pullEnd, Dy: -b.PullDepthM}, Keyframe{T: holdEnd, Dy: -b.PullDepthM},
		Keyframe{T: runEnd, Dy: -b.RunDepthM}, Keyframe{T: runEnd + b.ReleaseS}, Keyframe{T: runEnd + b.ReleaseS + settleS})
case gamedata.BottomDropback: // grass carp
	keys = append(keys, Keyframe{T: t}, Keyframe{T: t + b.TwitchS/2, Dy: -b.TwitchM}, Keyframe{T: t + b.TwitchS})
	t += b.TwitchS + randRange(rng, b.PauseS)
	slackEnd := t + b.RiseS + b.SlackS
	pullEnd := slackEnd + b.PullS
	windowStart = slackEnd        // the bell starts again after the silence
	windowEnd = pullEnd + b.HoldS // 1.8 s, as the float
	keys = append(keys, Keyframe{T: t}, Keyframe{T: t + b.RiseS, Dy: b.RiseM}, Keyframe{T: slackEnd, Dy: b.RiseM},
		Keyframe{T: pullEnd, Dy: -b.PullDepthM}, Keyframe{T: windowEnd, Dy: -b.PullDepthM},
		Keyframe{T: windowEnd + b.ReleaseS}, Keyframe{T: windowEnd + b.ReleaseS + settleS})
```

- **Cửa sổ thật** (cộng `strikeGraceS` 0,1 s) bằng câu phao: rô phi 0,7 s, chép 2,1 s, trắm 1,9 s. Đây là độ dài cửa sổ bằng nhau, chưa phải độ khó bằng nhau: người chơi nghe chuông và nhìn ngọn, không nhìn phao, nên câu đáy dễ hay khó hơn với người là việc của playtest (mục 8).
- **Cửa sổ của trắm** cố ý mở khi chuông kêu lại, không mở giữa khoảng im. Khoảng im chỉ để dạy "đừng giật ngay khi nghe cạch".
- **Mọi đoạn ≥ 0,1 s** (≥ 3 tick ở 30 Hz). Luật kiểm chạy trên chuỗi đã lấy mẫu 30 Hz ở nhiều pha, đúng như client thấy.

### 3.3. Luật chuông (trình bày, kiểm được)

Một hàm thuần `bell.mjs` trong `packages/game-data`, dùng chung cho validator và client, giống `movement.mjs`. Đầu vào là chuỗi `Dy` client nội suy từ các tick của server. Hằng số đặt ở `fishing.json` `methods.bottom.bell`.

- **Tiếng gõ:** cộng dồn quãng đường ngọn cần đi; mỗi `strokeM` (4 mm) một tiếng, trừ đoạn đi lên nhanh hơn `clunkSpeedMs`. Đứng yên thì im, kể cả khi cần đang cong.
- **Âm sắc:** |Dy| < `heavyM` (3 cm) ra "tinh" (nhẹ, tắt nhanh); ≥ `heavyM` ra "keng" (trầm, ngân). Độ lớn tỉ lệ tốc độ ngọn cần.
- **"Cạch":** đoạn đi lên với tốc độ ≥ `clunkSpeedMs` (0,3 m/s) phát đúng một tiếng ở đầu đoạn.
- **Trần:** `maxStrokesPerS` 45. Tiếng được lên lịch bằng thời điểm WebAudio, không phụ thuộc FPS.

Kiểm với dữ liệu ở mục 4 (tốc độ đi lên khi gõ: rô phi 0,18, chép 0,13, trắm 0,033 m/s, đều dưới 0,3):

- **Rô phi:** mỗi cú gõ khoảng 7 tiếng "tinh". Cú ngậm chuyển sang "keng" sau 0,06 s rồi im 0,5 s. Bật lên 0,6 m/s ra "cạch".
- **Chép:** kéo 0,1 m/s là 25 tiếng/s, chuyển "keng" ở giây 0,3, cửa sổ mở ở giây 0,4. Lúc ghì thì im. Giật mạnh khoảng 42 tiếng/s "keng".
- **Trắm:** nhích 0,5 cm ra 2–3 tiếng "tinh" (đo trên vector: 289/500 cú cắn 2 tiếng, 211/500 cú 3 tiếng, tiếng thứ ba do tick đầu của đoạn bật lên còn chậm). Bật lên 0,5 m/s ra "cạch", im 0,5 s. Kéo 0,125 m/s là 31 tiếng/s, chuyển "keng" ở giây 0,64. Ghì cuối thì im.

Luật kiểm "đoạn nào kêu, đoạn nào im". Validator chạy trên chuỗi 30 Hz ở 10 pha, pha nào cũng phải đạt:

1. Rô phi và chép: không có "keng" trước `windowStart − 0,1 s`; có ít nhất một "keng" trong 0,3 s đầu cửa sổ. Rô phi: mọi cú gõ có |Dy| lớn nhất < `heavyM`.
2. Trắm: đúng một "cạch" trước cửa sổ; không có tiếng nào trong 0,4 s ngay trước `windowStart`; ≥ 3 tiếng trong 0,3 s đầu cửa sổ; không có tiếng nào trong `HoldS` cuối.
3. Chép: đoạn giật mạnh ≥ 30 tiếng/s, toàn "keng".
4. Mọi loài: không có tiếng nào trong `leadInS`.
5. Bộ phân loại đơn giản theo thời điểm và âm sắc nhận đúng loài ≥ 95 % trên 3 000 cú cắn sinh ngẫu nhiên. Bài này chứng minh thông tin có trong âm thanh; tai người có nghe ra không thì để playtest.

Lẫn với âm nền (giọt mưa 1,8–5,3 kHz 26/s, dế 4,2–4,6 kHz, chim 2,6–4 kHz, đều là tiếng tích):

- Chuông nhẹ khoảng 1,1 kHz, chuông nặng khoảng 0,7 kHz, nằm dưới dải tiếng tích.
- Phổ phụ không hài hòa, ngân 0,3 s (nhẹ) hoặc 0,8 s (nặng). Chuông không có vị trí (ở giữa), âm nền có stereo.
- Hạ âm nền 4 dB trong 1,5 s sau mỗi tiếng chuông. Đây là trợ giúp trộn âm phi vật lý, áp như nhau ngày và đêm, phải qua `/decision`.
- Không đặt cổng bằng OfflineAudioContext: `ambience.ts` lên lịch theo frame và dùng `Math.random`, nên không tái lập được. Kiểm bằng playtest P5. Muốn có bài render tái lập thì cần RNG có seed trong `ambience.ts` (thêm 0,5 ngày, tùy chọn).

### 3.4. Client: cọc, camera, inset (trình bày; số trong `fishingConfig.ts`, `assumed`)

**Cọc và cần:**

- Cọc trước cách người 0,7 m theo hướng ném, cọc sau ở 0,1 m.
- Cần ngẩng 0,6 rad (34°); ngọn ở khoảng 2,5 m phía trước, cao khoảng 2,0 m.
- 30 cm ngọn sơn sọc cam trắng, như ngọn cần thật.

**Inset đầu cần:**

- Camera đặt ở phía tay phải hướng ném: cách ngọn 1,6 m theo chiều ngang, lùi 0,3 m, cao 1,1 m, nhìn lên khoảng 29°.
- Thấy cần theo chiều ngang, nền là trời. Bờ xa chỉ chiếm 6–9°.
- Rộng 0,6 m tại ngọn: high khoảng 640 px/m, low khoảng 512 px/m.
- Ngọn khoảng 4–5 px, cú gõ 6–11 px, chuông khoảng 13 px.
- Người chơi bị loại khỏi inset bằng layer. Ban đêm có que sáng ở ngọn.

**Cảnh chính, góc nhìn thứ ba:**

- Khi cần đã gác (WAITING, câu đáy), camera trượt về framing "chờ đáy", giống cách camera fight tự bật: tâm giữa tay và ngọn (cao khoảng 1,8 m), cách 4,0 m, lệch 70°, pitch 0,04.
- Ngọn cách camera khoảng 4,2 m (khoảng 177 px/m ở 720p). Cú ngậm của rô phi khoảng 9 px, cú kéo của chép và trắm 18–39 px, cú gõ khoảng 2,7 px.
- Người chơi xoay đi lúc nào cũng được.
- Lý do cần framing này: ở framing mặc định (6,5 m, pitch 0,3), ngọn ở khoảng 8,9 m, thấp hơn tầm mắt khoảng 6°, trên nền nước, chỉ khoảng 0,67 px. Không đọc được.

**Góc nhìn thứ nhất:** khi gác cần, pitch trượt về −0,05. Ngọn nằm ở 10–16° trên chân trời, trong phần ba trên của khung. Ở khoảng 287 px/m, cú gõ khoảng 4 px, cú ngậm khoảng 14 px.

**Cổng "cắn ở cảnh chính" (PLAN 16):** đã đóng ngày 2026-12-15 (người dùng chốt, PLAN.md mục 16 dòng "Câu đáy"): M4 đạt ở mọi điều kiện với cú ngậm 5 cm, nên hai nhánh dưới đây không dùng tới. Thiết kế ban đầu:

- Gate chuyển động cắn (rô phi ngậm, chép và trắm kéo), không gate cú gõ.
- Đo ở framing "chờ đáy" và ở góc nhìn thứ nhất.
- Nếu không đạt sau khi đã thử khoảng cách 3 m, còn hai nhánh cho `/decision`, không tự chọn:
  - (a) đếm cả cần lẫn chuông đang lắc;
  - (b) chuông thay cho gate hình ở cảnh chính khi tắt inset.

**Còn lại:**

- Dây từ ngọn xuống chì, tia nước khi chì rơi.
- Cần của người khác hiện trên cọc; chuông của người khác tắt.
- Động tác nhấc cần khi giật chỉ để nhìn, không làm chậm `StrikeRequest`. Fight giữ nguyên.

### 3.5. Server và client

- **Server quyết định:**
  - kỹ thuật có hợp lệ không;
  - điểm chì rơi;
  - Fish AI (không đổi ở C′);
  - hình dạng tín hiệu và `Dy` từng tick;
  - cửa sổ giật và kết quả;
  - fight.
- **Client gửi:** `CastRequest{yaw, power, method}`, cùng strike, retrieve, reel. `method` là ý định chọn đồ câu, cùng loại với `yaw`.
- **Client tự suy ra:** tiếng chuông và độ cong cần, từ `Dy` qua `bell.mjs`.

### 3.6. Quyết định mở ở mục 16.1

- **Nước đục hay trong:**
  - nước đục: không ảnh hưởng;
  - nước trong: lý do "phao thấy cá đang tới" mạnh hơn ở vùng nông.
- **Cổng cho vật lớn:** đã chốt 2026-12-15, giữ cách đếm 20 px (PLAN.md mục 16 dòng "Độ đọc được theo buổi và thời tiết"); đầu cần đo như trên.

## 4. Dữ liệu nháp (`assumed`)

`species.json` (C′):

```json
// tilapia
"bottomBite": { "kind": "tap", "taps": [3, 6], "tapDownS": 0.1, "tapUpS": 0.1, "tapDepthM": [0.012, 0.018], "gapS": [0.2, 0.45],
  "takeRampS": 0.1, "takeDepthM": 0.05, "takeHoldS": 0.5, "releaseS": 0.1, "releaseKickM": 0.01 }
// common_carp
"bottomBite": { "kind": "pull", "knocks": [1, 2], "knockS": 0.3, "knockDepthM": 0.02, "knockGapS": [0.8, 1.5],
  "pullS": 1.2, "pullDepthM": 0.12, "holdS": 0.6, "runS": 0.6, "runDepthM": 0.22, "windowDelayS": 0.4, "releaseS": 0.15 }
// grass_carp
"bottomBite": { "kind": "dropback", "twitchS": 0.3, "twitchM": 0.005, "pauseS": [0.6, 1.0],
  "riseS": 0.1, "riseM": 0.05, "slackS": 0.5, "pullS": 1.2, "pullDepthM": 0.10, "holdS": 0.6, "releaseS": 0.15 }
```

Chỉ ở C+: `"ai": { "bottomEligibility": … }`. Nháp: rô phi 0,2, chép 1,0, trắm 0,4, đều ≤ 1, phải đo trước khi chốt.

`fishing.json`:

```json
"methods": {
  "float":  { "nameVi": "Câu phao" },
  "bottom": { "nameVi": "Câu đáy", "maxTipDeflectM": 0.3,
    "bell": { "strokeM": 0.004, "heavyM": 0.03, "clunkSpeedMs": 0.3, "maxStrokesPerS": 45 } }
}
```

`zones.json`:

```json
"methods": ["float", "bottom"]
```

Mặc định là phần tử đầu tiên. Có thể thêm khóa `defaultMethod`; `game-architect` quyết.

`gear.json`: không thêm. Chì, chuông và cọc không có tác động người chơi cảm nhận ngoài hình dáng.

Luật kiểm dữ liệu:

- `kind` thuộc `tap`, `pull` hoặc `dropback`, và có đúng bộ khóa của kiểu đó.
- Mọi đoạn ≥ 3 tick.
- `|Dy|` ≤ `maxTipDeflectM`.
- Cửa sổ (chưa tính grace) bằng cửa sổ phao của cùng loài, sai lệch ±0,05 s. Đây là luật của C′; bỏ luật này phải có quyết định riêng.
- Các luật chuông ở 3.3.
- Loài thuộc khu vực có `bottom` thì bắt buộc có `bottomBite`.
- `bottomEligibility` (C+) nằm trong (0, 1].

Cấu hình client:

```
restElevationRad 0.6, frontRestM 0.7, paintedTipM 0.3
tipInset { sideM 1.6, backM 0.3, heightM 1.1, widthM 0.6 }
waitView { distanceM 4.0, yawOffsetRad 1.22, pitch 0.04, targetHeightM 1.8 }
firstPersonWaitPitch -0.05
bell { lightHz 1100, heavyHz 700, lightDecayS 0.3, heavyDecayS 0.8, duckDb -4, duckS 1.5 }
otherBellsEnabled false
```

Protocol (phác thảo, cần `game-architect` duyệt):

```proto
enum FishingMethod { FISHING_METHOD_UNSPECIFIED = 0; FISHING_METHOD_FLOAT = 1; FISHING_METHOD_BOTTOM = 2; }
message CastRequest { float yaw = 1; float power = 2; FishingMethod method = 3; } // UNSPECIFIED = FLOAT (old clients)
message FishingState { /* 1..21 */ FishingMethod method = 22; }
// CastRejected.Reason: REASON_METHOD_NOT_ALLOWED = 6. An enum value the server does not know -> REASON_INVALID_INPUT.
```

Chọn trường riêng `tip_dy = 23` hay dùng lại `float_dy`, để `game-architect` quyết:

- Dùng lại `float_dy`: không thêm trường và client dùng lại `interpolateFloatPose`, nhưng một trường mang hai nghĩa.
- Trường riêng `tip_dy`: rõ nghĩa, và sau này thêm chạm dây không đụng tới phao, nhưng thêm code ở hai phía.
- Người thiết kế nghiêng về trường riêng.

## 5. Tương tác với nội dung đang có

- **Câu phao:** không đổi một bit. C′ không đụng Fish AI hay phần phao của `fishing.json`. T1–T32 và D3–D5 giữ nguyên.
- **"Chép nâng phao"** (PLAN 3.2) không bị đẩy ra rìa: đáy không bắt chép nhanh hơn, cửa sổ bằng nhau.
- **Ban đêm:** đáy được ưu tiên theo tình huống. Không có hệ số cá nào làm đêm nghiêng thêm.
- **Phase 5:** C′ không đổi thời gian tới con Cúp. C+ phải chạy lại `TestJourneyMeasure`.
- **Góc nhìn thứ nhất:** có pitch riêng khi gác cần.
- **Backlog "Chỉnh độ sâu phao":** ở C+, `bottomEligibility` áp cho mọi mồi nằm đáy, kể cả phao thả đáy.

## 6. Chi phí (`assumed`)

| Việc | Ngày |
|---|---|
| game-data: schema, `bell.mjs`, validator mô phỏng chuông trên chuỗi 30 Hz, test phân loại | 1,5 |
| Loader Go: nhiều method; sửa `gamedata.go:542` và `gamedata_test.go:103-104` | 0,5 |
| Protocol | 0,5 |
| Go: ba kiểu tín hiệu đáy và test; đi `method` qua `Angler.Cast` và room | 2 |
| Client: phím B và HUD, cọc, cần sơn, độ cong, chuông, inset, framing chờ đáy, pitch góc nhìn thứ nhất, dây, tia nước, que sáng, cần người khác | 4 |
| Âm thanh: chuông, hạ âm nền, tiếng chì rơi | 1 |
| Asset: cọc và chuông | 0,5 |
| `contrast-shots.mjs`: thêm `tip` và `tipbite`, hai lượt | 1 |
| QA: `fishing-real.mjs --plan=bottom`, smoke, M1–M3 | 1 |
| Review, `/decision`, tài liệu | 1 |
| **Tổng C′** | **khoảng 13** |
| C+ | thêm 2–3 |

`/decision` cần ghi (C′):

1. PLAN 2.5: nguyên văn là tín hiệu "qua dây câu và đầu cần" và "cần bộ chỉ báo riêng". Thiết kế không dùng dây; bộ chỉ báo là đầu cần, chuông và inset đầu cần.
2. PLAN 16, dòng "MVP Kỹ thuật câu: chỉ câu phao": thêm câu đáy ở Phase 6.
3. `.claude/rules/game-data.md`:
   - "1 kỹ thuật câu" là phạm vi MVP;
   - "tín hiệu phao riêng" thành "tín hiệu riêng cho mỗi kỹ thuật khu vực có".
4. Loader bỏ luật "mỗi zone đúng một method".
5. Test vector tín hiệu đáy chỉ viết bằng Go.
6. Gate "cắn ở cảnh chính" của câu đáy, nếu framing không đạt (không cần: đóng 2026-12-15, framing đạt).
7. Hạ âm nền khi chuông kêu.

C+ thêm một mục: sửa B1 trong `docs/content/fish-ai/phase-3-fish-ai.md`.

## 7. Rủi ro và lạm dụng

- **Bot:** không đổi so với câu phao. Bot đọc ngưỡng trúng gần 100 %, vì `Dy` một trục còn dễ đọc hơn. Đây là nợ PLAN 12.4.
  - C′ không cho thêm lợi thế chọn loài.
  - C+ làm việc chọn loài rẻ hơn, chỉ lợi cho chính tài khoản đó.
- **Đổi kỹ thuật:** không khai thác được.
- **Phụ thuộc chưa kiểm chứng:** playtest phân biệt ba loài qua tín hiệu phao còn nợ (Phase 2–3).
  - Gộp P1 vào cùng buổi với `docs/playtests/2026-12-03-fight-fish-ai-script.md`.
  - Chưa làm C+ khi buổi đó chưa có kết quả. Code C′ có thể làm song song.
- **C′ có thể không đủ lý do chọn:** đo bằng P2.
- **Lẫn chuông với tiếng tích của âm nền:** đo bằng P5.
- **Framing chờ đáy chưa đạt gate:** hai nhánh `/decision` ở 3.4.
- **Đi lại khi gác cần, chạm dây, chuông có vị trí:** chưa làm, ghi backlog.

## 8. Tiêu chí

| # | Đo tự động (C′) | Mục tiêu |
|---|---|---|
| M0 | T1–T32, D3, cùng seed, khu vực có thêm `bottom` mà không ai câu đáy | Giống từng bit |
| M1 | Luật chuông và luật cửa sổ | 100 % ở 10 pha lấy mẫu |
| M2 | Bộ phân loại theo tiếng chuông | ≥ 95 % trên 3 000 cú cắn |
| M3 | `TestBottomReactiveBotHookRates`, trễ 1–72 tick (quá cửa sổ dài nhất 63 tick) | Cửa sổ đáy dài bằng cửa sổ phao (±0,05 s) trên script thật; trễ 1 tick ≥ 90 % cả hai kỹ thuật; mọi loài rơi dưới 50 % trước trễ cuối (không bão hòa). In biên trễ của bot proxy, không assert. Đo 2026-12-09, biên ≥ 50 % (phao / đáy): rô phi 19 / 19 tick, chép 55 / 62, trắm 42 / 34. Chênh ở chép và trắm do ngưỡng của bot (bot đáy nhận chép ở `windowStart`, nhận trắm 0,7 s sau khi cửa sổ mở), không phải do tín hiệu người chơi nghe. M3 **không** chứng minh độ khó với người bằng nhau; việc đó do P1, P3, P6 |
| M3b | Quỹ phản xạ theo chuông (`bell.test.mjs`): từ tick nghe được tiếng gọi giật ("keng" đầu tiên ở rô phi và chép; tiếng đầu tiên sau khoảng im ≥ 0,3 s sau "cạch" ở trắm) tới `windowEnd + strikeGraceS` | ≥ 0,4 s mỗi loài (`assumed`), đo theo giờ server. Đo 2026-12-09 trên 500 cú mỗi loài: rô phi nhỏ nhất 0,588 s (trung bình 0,607), chép 2,132 s (2,160), trắm 1,840 s (1,864). Người chơi thực có ít hơn: trừ 1 tick vẽ trễ (chuông và ngọn đi sau trạng thái mới nhất một tick) và RTT giả định 150 ms (`assumed`, chưa đo) thì còn rô phi 0,405 s, chép 1,949 s, trắm 1,656 s; con số sau trừ chỉ báo cáo, không làm cổng |
| M4 | `contrast-shots.mjs`: `tip` ở inset; `tipbite` ở inset, framing chờ đáy, góc nhìn thứ nhất; 24 điều kiện × Low/High | ≥ 20 px \|ΔL\*\| ≥ 3 sau khi trừ nhiễu; dưới 40 px gắn cờ |

**M4 đo 2026-12-15 với cú ngậm thật của rô phi** (`--objects=tipbite --tip-hold=0.05`, tức ngọn cần giữ ở −0,05 m như `tilapia.bottomBite.takeDepthM`, thay cho −0,14 m của bite demo; SwiftShader, 720p, server giả). Low, đủ 24 điều kiện: framing chờ đáy (`tipbite/main`) 419–612 px, thấp nhất ở rạng đông mưa; góc nhìn thứ nhất (`tipbite/first`) từ 682 px trở lên; nhiễu 0 px ở mọi dòng. Mọi dòng trên sàn 20 px ít nhất 20 lần. Ảnh cặp cho thấy ngọn cần hạ và dây đổi góc, mặt nước giữa hai ảnh không đổi. High, đủ 24 điều kiện (chạy thành năm phần vì máy khởi động lại giữa chừng): framing chờ đáy 396–653 px, thấp nhất ở rạng đông mưa; góc nhìn thứ nhất 713–1130 px; nhiễu nhiều nhất 13 px (`tipbite/main` ngày quang, còn 630 px sau khi trừ). Hai con số khác đại lượng: "khoảng 9 px" ở mục 3.4 là quãng ngọn cần dịch, còn cổng đếm số pixel đổi; khi cần cong, cả thân cần và dây dịch theo nên hàng trăm pixel đổi. Vì vậy đạt sàn ở đây chưa chứng minh người chơi nhận ra cú ngậm 5 cm trong cửa sổ 0,7 s; việc đó vẫn do P1, P3 của playtest. Lúc đo, `tipbite` chưa nằm trong tập được gate của script (`GATED`), nên script ghi "not gated"; con số trên đọc từ cột n3 của log. Từ 2026-12-15 `tipbite/main` và `tipbite/first` được gate, và không có `--tip-hold` thì script giữ ngọn cần ở cú ngậm nông nhất trong `species.json` (`takeDepthM` hoặc `pullDepthM`, hiện là 0,05 m của rô phi).

C+ thêm: các bài đo chờ, tỉ lệ loài, chép mỗi giờ có cột theo buổi, chạy lại D3 và `TestJourneyMeasure`. Mục tiêu mẫu:

- bến rô phi 50–70 %;
- sậy trắm thấp hơn câu phao ≥ 10 điểm ở mọi buổi;
- chép mỗi giờ, đáy so với phao, trong khoảng 0,95–1,15.

Playtest với ít nhất 5 người:

- **P1:** cùng buổi với kịch bản 2026-12-03. Một fixture cân bằng loài (kiểu `short-day.patch.json`) để mỗi loài chiếm khoảng 1/3 cú cắn. Người chơi đoán ≥ 9 cú cắn với inset tắt. Đạt khi trung vị độ chính xác ≥ 70 % (ngẫu nhiên là 33 %); so sánh với đọc phao trong cùng buổi.
- **P2:** phiên tự do 20 phút có cả hai kỹ thuật. Ghi số lần ném theo kỹ thuật, hỏi lý do. Làm C+ nếu dưới 40 % người chơi dùng cả hai, hoặc không ai nêu được lý do.
- **P3:** log ở client cho mỗi cú cắn: inset bật/tắt, ngọn cần có trong khung không, độ trễ từ "keng" đầu tiên tới lúc giật. Đạt khi ≥ 50 % người chơi có ít nhất một cú trúng lúc inset tắt và ngọn nằm ngoài khung.
- **P4:** tỉ lệ giật sớm khi nghe "cạch" của trắm giảm từ nửa đầu sang nửa sau phiên.
- **P5:** đêm mưa lớn so với ngày quang, inset tắt. Tỉ lệ trúng không thấp hơn quá 15 điểm. Giật nhầm do tiếng tích của âm nền ≤ 1 lần mỗi người mỗi 10 phút.
- **P6:** tắt tiếng. Tỉ lệ trúng khi câu đáy không thấp hơn câu phao quá 10 điểm.

## 9. Review đối kháng v1 → v2

| # | Phát hiện (mức) | Sửa trong v2 |
|---|---|---|
| 1 | `methodFactor` ở B4 bị loãng: đo thật bến 76 % rô phi, sậy chỉ −7 điểm; lời kể "lanh canh như mưa" sai cơ chế (MAJOR, cả hai reviewer) | Bác C. Chọn C′ không có hệ số. Khác biệt theo loài chuyển sang C+ với B1′ (lọc theo cá thể, hệ số ≤ 1). Viết lại lời kể |
| 2 | Chuông theo một ngưỡng tốc độ: mỗi đoạn tối đa một tiếng; chép và trắm nghe như nhau; cú ngậm của rô phi giống cú gõ (MAJOR, cả hai) | Luật chuông theo quãng đường, âm sắc theo biên độ, "cạch", trần; `bell.mjs` dùng chung; luật kêu/im ở 10 pha; bộ phân loại ≥ 95 % |
| 3 | Đầu cần không nằm trên nền trời; cảnh chính khoảng 0,67 px; inset nhìn xuống (MAJOR) | Đặc tả cọc, cần sơn, inset bên hông nhìn lên, framing "chờ đáy", pitch góc nhìn thứ nhất; hai nhánh `/decision` nếu không đạt gate |
| 4 | Câu đáy trội với chép, nhất là ban đêm; "chép nâng phao" bị đẩy ra rìa (MAJOR) | Cửa sổ bằng câu phao (luật ±0,05 s); Fish AI không đổi; C+ chỉ cho hệ số ≤ 1 và đo theo buổi |
| 5 | Loader ép đúng một method; rules game-data, PLAN 16 chưa có trong danh sách; trích PLAN 2.5 sai (MAJOR) | Danh sách `/decision` đầy đủ; trích đúng nguyên văn |
| 6 | Bộ tín hiệu thứ hai đặt trên nền chưa kiểm chứng (MAJOR) | Nêu phụ thuộc; gộp P1 vào buổi 2026-12-03; C+ chờ kết quả |
| 7 | 11–14 ngày lạc quan; "80 % giá trị" không có cơ sở (MAJOR) | C′ bỏ phần cân bằng và đo Fish AI; ước lượng lại khoảng 13 ngày cho phần còn lại |
| 8 | Âm nền: rủi ro thật là lẫn với tiếng tích, M6 không tái lập được (MAJOR) | Bỏ M6; cao độ chuông dưới dải tiếng tích, ngân dài, hạ âm nền; đo bằng P5 |
| 9 | Mốc `windowDelayS`; cửa sổ trắm mở giữa khoảng im; `tapWidthS` bị tick cắt; cửa sổ chưa tính grace; M5 sai (MINOR) | Hàm keyframe đầy đủ; mọi đoạn ≥ 3 tick; cửa sổ kể cả grace bằng câu phao; M3 mới |
| 10 | UNSPECIFIED, giá trị lạ, mặc định khi vào phòng (MINOR) | UNSPECIFIED = FLOAT; giá trị lạ → `REASON_INVALID_INPUT`; mặc định phao |
| 11 | P1 đạt được nhờ tỉ lệ nền; M3 và P6 cũ không kiểm gì; P3 không có cách đo (MINOR) | Fixture cân bằng loài; bỏ M3 và P6 cũ; P3 đo bằng log; P6 mới là tắt tiếng |
| 12 | "Rảnh mắt" không có hành động đi kèm; "phao là nhìn" nói quá (MINOR, NIT) | Thừa nhận ở 0.2; thêm cái giá có thật: mất báo trước G4 |
| 13 | `tip_dy` trùng vai `float_dy` (NIT) | Nêu hai cách, để `game-architect` quyết |

Đứng vững qua review:

- `method` chỉ là ý định;
- `Dy` chỉ lộ tick hiện tại;
- câu phao giữ bit-for-bit (RNG ở B4 được rút vô điều kiện, `pond.go:907`);
- đổi kỹ thuật không khai thác được;
- que sáng ban đêm hợp lệ;
- hiệu năng không đáng kể.
