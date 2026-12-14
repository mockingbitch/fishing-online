# Fish AI Phase 3: nơi cá ở, cách cá tới mồi, dấu hiệu mặt nước

**v3 – lean, decisions applied** (2026-12-02)

Loại: khu vực + loài cá (hành vi trước khi cắn) + cân bằng. Phạm vi: MVP, Phase 3.

Mọi con số cân bằng là **giả định (`assumed`)**. Trong tài liệu:

- **"tính"** = tôi tính từ hình học của `zones.json` hoặc chạy một script bỏ đi cài đúng các luật ở mục 3 trên ellipse thật, một mồi, 4 000 lần ném mỗi kịch bản. Không phải code Go, không phải playtest.
- **"mục tiêu"** = khoảng mà bài đo của bản cài đặt Go phải rơi vào.

Kiến trúc cố định: Fish AI chạy trên server Go; mật độ theo vùng không có cá thể; cá thể chỉ tồn tại quanh mồi; cá là thực thể chung của phiên hồ (phương án tạm, PLAN.md mục 16.1); tín hiệu phao, luật giật, mô hình fight không đổi.

## 1. Thay đổi so với v2

| Bỏ | Thay bằng |
|---|---|
| Vùng lặng (`quietS`, `maxQuietZones`) | S2: kết thúc một cú cắn chỉ xóa cá thể trong bán kính; cá trở lại theo dòng vào P3 |
| Kéo cá làm hoảng cá khác (`spook.fight`) | Không có gì: trận kéo cá không ảnh hưởng cá khác |
| Đàn (`school`) | Mọi con cá độc lập |
| `sunken_log`, `features.sunkenLogs` | Không có; đặc điểm chỉ còn cung sậy |
| `suitability` | Không có; tỉ lệ loài chỉ đến từ mật độ tại chỗ con cá |
| Hệ số mồi nằm yên của chép | Chỉ trắm có (`inspect.stillBait`) |
| Dấu hiệu chê mồi, dấu hiệu lúc kiểm tra, ba mức `intensity` | Hai mức: bình thường và hoảng |
| `ignoreAfterRefusalS`, `despawnGraceS`, chọn mồi theo `attraction / khoảng cách²` | Cá chê xong có thể để ý lại ngay; cá thể bị xóa khi mồi rời nước; cá tới mồi gần nhất; `attraction` chỉ nhân vào xác suất ăn |
| Luật kiểm tra dữ liệu trên lưới (13, 14, 16, 17, 19, 20 của v2) | Bài đo tự động trong Go (mục 7) |

| Đổi | v2 | v3 |
|---|---|---|
| `shelf` | 8–16 m | 8–22 m |
| `open_water` | trên 16 m | trên 22 m |
| Mật độ `landing_bay` (rô phi / chép / trắm) | 1,5 / 0,2 / 0,05 | 1,8 / 1,0 / 0,05 |
| Mật độ `margin` | 1,5 / 0,1 / 0,05 | 1,2 / 0,1 / 0,05 |
| Mật độ `reed_edge` | 0,15 / 0,1 / 1,8 | 0,05 / 0,1 / 2,8 |
| Mật độ `shelf` | 0,1 / 1,4 / 0,1 | 0,08 / 1,0 / 0,1 |
| Mật độ `open_water` | 0,04 / 0,25 / 0,06 | 0,03 / 0,25 / 0,06 |
| Rô phi `notice` | 6 m, 0,20 mỗi giây | 4 m, 0,30 mỗi giây (bỏ `suitability` thì rô phi phải nhìn gần hơn, nếu không nó cắn trước ở mọi nơi) |
| Trắm `notice.chancePerS` | 0,10 | 0,12 |
| Chép: khoảng cách giữa hai cụm bọt khi tới mồi | 5–9 giây | 3–5 giây |
| `signs.viewM` | 45 m, phát cho cả phiên | 30 m, chỉ gửi cho người trong tầm |
| `signs.jitterM` | 1,5 m | 0,5 m (1,5 m làm vệt bọt không còn "tiến về phao") |
| Thu cần hoặc giật khi chưa có cắn | Tính như phao rơi | Không ảnh hưởng gì |
| Phao rơi | Đuổi cả cá đang tới mồi | Chỉ đuổi cá ROAMING |

## 2. Hồ: đặc điểm và habitat

Tọa độ (từ `world.lake` của khu vực):

- `shoreDistM(p)` = `shoreR(θ) − |p − tâm|`, với `θ = atan2(z − centerZ, x − centerX)` và `shoreR(θ) = radiusX·radiusZ / hypot(radiusZ·cos θ, radiusX·sin θ)`. Âm hoặc bằng 0 là ngoài nước.
- Góc của p = θ đổi ra độ trong [0, 360). 0° là đầu đông, 90° bờ bắc, 270° bờ nam (spawn).

**Đặc điểm.** Sáu cung sậy (client vẽ sậy sát bờ trong các cung này, thay cho hàm đặt sậy hiện tại): 347°–19°, 40°–60°, 93°–112°, 147°–165°, 200°–219°, 310°–326°. (Sửa ngày 2026-12-03: cung đông nam trước đây bắt đầu ở 296°, nhưng hình tròn `landing_bay` đứng trước `reed_edge` nên chiếm dải 0–14 m của cung này tới 308,37° (tính), tức 21 % diện tích dải sậy của cung (tính) và 4/135 bụi sậy client vẽ nằm trong bến (số của review đối kháng); người chơi ném trước đám sậy gần spawn nhất chỉ gặp cá của bến. Điểm đầu dời lên 310° = làm tròn lên 309° cộng 1° biên an toàn, khoảng hở với bến 1,26 m. Bến giữ nguyên nên các mục tiêu đo của bến không đổi. Giá trị vẫn là `assumed`.)

**Habitat.** Xét theo thứ tự, cái khớp đầu tiên thắng. Mật độ: con trên 100 m².

| # | `id` | Ở đâu | Rô phi | Chép | Trắm |
|---|---|---|---:|---:|---:|
| 1 | `landing_bay` | Hình tròn tâm (0, 24), bán kính 26 m | 1,8 | 1,0 | 0,05 |
| 2 | `reed_edge` | `shoreDistM` 0–14, góc trong một cung sậy | 0,05 | 0,1 | 2,8 |
| 3 | `margin` | `shoreDistM` 0–8 | 1,2 | 0,1 | 0,05 |
| 4 | `shelf` | `shoreDistM` 8–22 | 0,08 | 1,0 | 0,1 |
| 5 | `open_water` | Phần còn lại | 0,03 | 0,25 | 0,06 |

Diện tích trong vành cách bờ 0–25 m (tính, 7 268 m²; cập nhật 2026-12-03 sau khi dời cung đông nam): `shelf` 34 %, `reed_edge` 23 % (trước: 24 %), `margin` 19 % (trước: 18 %), `landing_bay` 17 %, `open_water` 7 %. Dải sậy thật của cung đông nam: 202 m² (trước: 288 m² danh nghĩa nhưng 21 % trong số đó thuộc bến).

**Thanh lực rơi vào đâu** (tính: ném vuông góc với bờ, từng độ quanh hồ trừ đoạn trước bến; quãng ném 10–25 m):

| Bờ | Đứng | `margin` | `reed_edge` | `shelf` | `open_water` |
|---|---|---:|---:|---:|---:|
| Không sậy | Sát mép nước | 0 % | 2 % | 71 % | 27 % |
| Không sậy | Lùi 4 m | 11 % | 4 % | 83 % | 2 % |
| Không sậy | Lùi 10 m | 50 % | 4 % | 45 % | 0 % |
| Trong cung sậy | Sát mép nước | 0 % | 20 % | 53 % | 27 % |
| Trong cung sậy | Lùi 4 m | 1 % | 44 % | 53 % | 2 % |
| Trong cung sậy | Lùi 10 m | 3 % | 81 % | 16 % | 0 % |

Từ sát mép nước, lực 0–0,73 rơi vào `shelf`; lực tối đa rơi cách bờ 25 m, ngoài `shelf` 3 m. `margin` chỉ trúng được khi lùi hơn 2 m hoặc ném chéo; chấp nhận vì rô phi đã có ở bến.

**Từ điểm spawn** (tính, cả 8 điểm, mọi lực): ném lệch tới ±20° so với `yaw` của spawn thì 100 % rơi trong `landing_bay`; lệch tới ±45° thì 98,2 %.

## 3. Luật

### Định nghĩa

- **Bước AI:** Fish AI chạy `fishAi.stepHz` lần mỗi giây; `dt = 1 / stepHz`. Tần số tick của server phải chia hết cho `stepHz`. Một xác suất "c mỗi giây" áp dụng mỗi bước là `1 − (1 − c)^dt`.
- **Mồi:** tồn tại từ tick phao chạm nước (hết pha ném) tới tick lần ném kết thúc (có kết quả, cá mắc câu, hoặc người chơi rời phiên). **Tuổi mồi** là số giây từ lúc chạm nước. Mồi **đã lắng** khi tuổi ≥ `landingSettleS`.
- **Đĩa của mồi:** hình tròn bán kính `R = activeRadiusM` quanh phao.
- **`density_s(p)`:** mật độ loài s của habitat chứa p; 0 nếu p ngoài nước. `dmax_s` là mật độ lớn nhất của loài s trong khu vực.
- **Trạng thái cá thể:** ROAMING, APPROACHING, INSPECTING, FEEDING. **Đã khóa** = ba trạng thái sau, luôn gắn với đúng một mồi.
- `U(a, b)`: số ngẫu nhiên đều trong [a, b). Mọi ngẫu nhiên lấy từ luồng `Rand` của phòng.

### Quần thể

**P1. Lấy mẫu khi phao chạm nước.** Với mỗi loài s: rút K ~ Poisson(`dmax_s / 100 × π R²`) điểm đều trong đĩa của mồi mới. Giữ điểm p nếu p không nằm trong đĩa của mồi nào khác đang ở dưới nước và `U(0,1) < density_s(p) / dmax_s`. Mỗi điểm giữ lại thành một cá thể ROAMING, hướng `U(0, 2π)`, cân nặng `U(weightKg)` của loài. Sau đó áp dụng S1.

**P2. Trần.** Trước khi tạo một cá thể (P1 hoặc P3), nếu số cá thể trong đĩa của mồi đó đã bằng `maxFishPerBait` thì bỏ cá thể đó.

**P3. Dòng vào.** Mỗi bước AI, với mỗi mồi và mỗi loài s: rút K ~ Poisson(`dt × cruiseSpeedMs_s × 2R × dmax_s / 100`) điểm, mỗi điểm ở góc φ = `U(0, 2π)` trên đường tròn của đĩa. Giữ điểm p nếu p không nằm trong đĩa của mồi khác và `U(0,1) < density_s(p) / dmax_s`. Cá thể mới là ROAMING, hướng `φ + π + asin(2·U(0,1) − 1)` (hướng vào trong, phân bố theo thông lượng), cân nặng như P1. Đây là thông lượng `n·v/π` trên mỗi mét biên của một quần thể bơi đẳng hướng có mật độ n, nên số cá kỳ vọng trong đĩa đứng yên ở mức tích phân mật độ.

**P4. Bơi lang thang.** Mỗi bước AI, mỗi cá thể ROAMING: với xác suất `dt / roamTurnEveryS` đổi hướng thành `U(0, 2π)`; tính p' = p + `cruiseSpeedMs × dt` theo hướng hiện tại; nếu `U(0,1) < density_s(p') / density_s(p)` thì dời tới p', nếu không thì đứng yên và quay ngược hướng (hướng + π).
  - **Vì sao quay ngược (sửa 2026-12-14):**
    - **Lỗi của bản đầu:** bản đầu đổi sang `U(0, 2π)` khi bị từ chối. Vì cá giữ hướng giữa các lần đổi, đó không phải Metropolis đối xứng: cá ở phía đông quay ra ranh, bị từ chối, rồi một nửa số lần lại quay ra ranh, nên mỗi lần chạm ranh vượt qua với xác suất 2q/(1+q) thay vì q (q là tỉ số mật độ, mô hình 1D). Trong T13 (tắt B1 và S1), loài chủ của vùng thiếu 10–13 % ở gần ranh (chép ở thềm ban ngày −10,9 %, trắm ở mép sậy −10,2 đến −12,6 % ở cả ba buổi), loài phụ dư 5–15 %. Khi mồi nằm yên 20–40 phút mà không có cá cắn, trắm ở mép sậy thiếu tới −37 %; lúc chơi thật mồi ở đó có cá cắn sau trung vị khoảng 40 s, nên con số này không mô tả trải nghiệm.
    - **Luật mới:** quay ngược khi bị từ chối là chuỗi Metropolis "lifted"; cùng bước đổi hướng ngẫu nhiên, nó giữ đúng phân bố mật độ × hướng đều.
    - **Đo lại:** T13 theo loài, loài chủ của thềm và mép sậy −7,5 đến +1,9 % ở ba buổi (300 lượt, cùng seed với số ở trên), các loài khác trong khoảng sai số lấy mẫu. Probe 1000 lượt: phần lớn các ô lệch −2 đến −4 % (trùng với hiệu ứng P3/P5 khoảng −2,6 % ghi trong backlog), bến dư khoảng +2,7 %; không còn mẫu loài chủ thiếu, loài phụ dư.
    - **Cổng giữ bản sửa:** `TestRefusedStepTurnsAround` (luật tất định); T13b-own và T13c-own trong `TestMeasurements` (loài chủ trong ±9 %; luật cũ không đạt).
    - **Các bài đo khác:**
      - Dữ liệu thật đạt hết: T1–T16 ở ba buổi, D3, D4/D5, J1, `TestJourneyMeasure`.
      - Fixture cá lóc: T12d xa ngưỡng hơn (xem `docs/content/species/snakehead.md`), danh sách known gap của T12d và D5 đã cập nhật.
      - Bài đo đông người: tài khoản phụ C4 từ ×0,897 thành ×0,857 (xem `crowding.md`; người dùng chấp nhận 2026-12-14).
      - Bài đo mồi: TB3 thành biên mỏng (xem `species-baits.md`; người dùng chấp nhận 2026-12-14).

**P5. Xóa.** Cuối mỗi bước AI, cá thể ROAMING không nằm trong đĩa của mồi nào đang ở dưới nước bị xóa. Hệ quả: khi mồi rời nước, cá thể quanh nó (không nằm trong đĩa mồi khác) biến mất trong vòng một bước AI.

**P6. Không cạn, không bơm được.** Ngoài P1–P5, P7 (`day-night-weather.md`) và P8, không gì khác thay đổi quần thể. Mỗi lần ném lại nhận một mẫu Poisson mới có kỳ vọng bằng đúng tích phân mật độ (trừ phần S1 xóa), tức bằng kỳ vọng quanh một mồi nằm yên; ném lại không bao giờ làm tăng số cá kỳ vọng. Bài đo T12 kiểm điều này.

**P8. Nước chung hồi lại (thêm 2026-12-11, `docs/content/fish-ai/crowding.md`, người dùng chốt).** Mồi được tính là mồi đã lắng (tuổi ≥ `landingSettleS`). O là phần nước nằm dưới ít nhất hai đĩa của mồi được tính. Mỗi bước AI, sau P3, với mỗi loài s: C là số cá loài s trong O (mọi trạng thái), E là tích phân mật độ hiện tại (đã gồm P7) trên O, tính trên lưới 1 m và chỉ tính lại khi tập mồi được tính đổi.
- C < E: sinh cá với kỳ vọng `dt × (E − C) / crowdBalanceTauS`, đặt theo mật độ bằng phép tỉa Poisson trên đĩa các mồi (mỗi điểm chỉ tính cho mồi rơi sớm nhất phủ nó). Cá mới là ROAMING, hướng ngẫu nhiên, cân nặng như P1.
- C > E: mỗi cá ROAMING loài s trong O bị xóa với xác suất `min(1, dt × (C − E) / (crowdBalanceTauS × R_s))`, R_s là số cá ROAMING loài s trong O. Xóa im lặng, không có G5.
- Không đụng cá đã khóa (B2, B8). Không có O thì không rút số ngẫu nhiên nào, nên người câu một mình không đổi từng bit.

Lý do: trước P8, cú cắn, S1 và S2 rút cá khỏi nước chung mà dòng vào P3 chỉ đi qua mép ngoài, nên đông người đứng gần nhau thì nước chung cạn dần: 4–8 người cách 3 m chờ 3–4 lần một mình (ghế giữa tới 400 s) và tỉ lệ loài bị đảo. P8 cài vế "không cạn" của P6 cho nước chung. Đánh đổi người dùng đã chấp nhận: tổng cá lấy ra từ một vùng nước tăng theo số mồi, tác dụng S1/S2 lên người bên cạnh chỉ còn khoảng τ khi có O, và một tài khoản phụ ném lại liên tục cạnh người câu làm người đó nhanh hơn khoảng 10 % (đo trên code thật 2026-12-12: nhỏ nhất 0,897 lần; lúc chốt ước 11–13 %) (mục 8).

### Từ để ý tới cắn

**B1. Để ý.** Mỗi bước AI, mỗi cá thể ROAMING xét mồi **đã lắng gần nó nhất** (của bất kỳ ai). Nếu khoảng cách < `notice.radiusM` thì với xác suất `notice.chancePerS` mỗi giây nó chuyển sang APPROACHING, khóa vào mồi đó.

**B1′. Mồi theo loài (thêm 2026-12-12, `docs/content/equipment/species-baits.md`).** Mỗi lượt ném mang một loại mồi k. Lần đầu một cá thể ROAMING ở trong `notice.radiusM` của một mồi đã lắng loại k mà `attraction[k][loài] < 1`, nó rút một lần `U(0,1) < attraction` và nhớ kết quả theo loại mồi (không theo từng mồi). Cá không chịu ăn loại k bỏ qua mọi mồi loại k. B1 xét mồi đã lắng gần nhất mà cá chịu ăn. Hệ số 1 thì không rút số nào, nên với dữ liệu thật (chỉ có mồi cám, hệ số 1 với mọi loài) B1 không đổi từng bit.

**Mồi trùng điểm (thêm sau review ngày 2026-12-02).** Khi nhiều mồi cách đều một con cá (hai phao rơi đúng một tọa độ), cá chọn theo `id mod số mồi hòa`, theo thứ tự rơi, không rút thêm số ngẫu nhiên. Ở P3, điểm dòng vào nằm trên biên chung của nhiều đĩa chỉ tính một lần, cho phao rơi trước. Nhờ đó hai phao trùng điểm không làm tăng quần thể và không phao nào bị bỏ đói.

**B2. Khóa.** Cá thể đã khóa chỉ theo mồi của nó; mồi khác rơi gần hơn không đổi được điều đó.

**B3. Tiếp cận.** Mỗi bước AI, cá thể APPROACHING tiến thẳng về mồi `approachSpeedMs × dt`. Khi khoảng cách còn lại ≤ `inspectDistM` nó đứng ở cách mồi `inspectDistM` và chuyển sang INSPECTING với thời lượng `U(inspect.durationS)`.

**B4. Quyết định.** Khi hết thời lượng: `p = min(1, inspect.takeChance × still)`. Từ 2026-12-12 `attraction` không còn nhân ở đây mà lọc ở B1′ (nhân ở B4 bị loãng vì cá chê rồi thử lại). `still` = 1 nếu loài không có `inspect.stillBait`; nếu có: `still = minFactor + (1 − minFactor) × min(1, tuổi mồi / fullAfterS)`.

**B5. Ăn.** Với xác suất p, và nếu mồi chưa có cá thể FEEDING: chuyển sang FEEDING và bắt đầu tín hiệu phao hiện có của loài đó với cân nặng của con cá đó. Nếu mồi đã có cá thể FEEDING thì coi như B6.

**B6. Chê.** Ngược lại: về ROAMING, hướng thẳng ra xa mồi. Không có trí nhớ; B1 áp dụng lại từ bước sau.

**B7. Mồi rời nước.** Cá thể FEEDING của mồi đó: nếu mắc câu thì thuộc về trận kéo cá và bị xóa khi trận kết thúc; nếu không thì bị xóa ngay. Cá thể khác đang khóa vào mồi đó về ROAMING (rồi P5 áp dụng).

**B8. Cú cắn bất khả xâm phạm.** Từ lúc FEEDING, tín hiệu phao, cửa sổ giật và kết quả chỉ phụ thuộc vào người chơi sở hữu mồi. Không luật nào dưới đây xóa hay đổi một cá thể FEEDING của mồi khác.

### Làm cá chạy

**S1. Phao rơi.** Lúc phao chạm nước, mọi cá thể **ROAMING** nằm trong `spook.splashRadiusM` của chính loài nó quanh điểm rơi bị xóa. Cá thể đã khóa (vào mồi của bất kỳ ai) không bị ảnh hưởng.

**S2. Kết thúc một cú cắn.** Khi một cú cắn kết thúc (giật trúng, giật sớm, giật muộn, thu cần giữa lúc đang cắn, hoặc mất mồi): mọi cá thể không FEEDING nằm trong `spook.strikeRadiusM` của chính loài nó quanh phao bị xóa, trừ cá đang tiến tới, đang kiểm tra hoặc đang ăn mồi của người chơi khác (phán quyết review ngày 2026-12-02: một cú giật không được phá cú cắn sắp tới của người bên cạnh).

**S3. Thu cần hoặc giật khi chưa có cắn** là thu cần thường: chỉ B7 và P5, không xóa gì khác.

**S4. Trận kéo cá** không ảnh hưởng tới cá thể nào khác.

**S5. Người chơi rời phiên:** mồi của họ rời nước (B7); cá đang mắc câu của họ bị xóa. Không có tác dụng nào khác.

### Dấu hiệu mặt nước

**G1. Sự kiện.** `{x, z, kind, intensity}`, chỉ gửi cho người chơi cách (x, z) dưới `signs.viewM`, hoặc có phao của chính mình đang trên mặt nước cách (x, z) dưới `signs.floatViewM` (thêm ngày 2026-12-02: ném xa hơn `viewM` thì vẫn phải thấy dấu hiệu quanh phao của mình). Nhánh "phao của chính mình" chỉ áp dụng khi lượt ném là câu phao (2026-12-09): người câu đáy không có inset nhìn mặt nước quanh mồi, nên không nhận dấu hiệu qua nhánh này mà chỉ nhận theo `viewM` như mọi người; đây là cái giá về cảm nhận của câu đáy đã duyệt ở PLAN.md mục 2.5 và 16, không phải biện pháp chống gian lận (ném gần thì dấu hiệu quanh mồi vẫn tới qua `viewM`). Phao đang bay không tính; phao còn được tính ở đúng tick cú cắn kết thúc. Mỗi dấu hiệu tới một người nhiều nhất một lần. `kind` là `signs.kind` của loài; `intensity` là `signs.normalIntensity`, trừ G5.

**G2. Xa mồi (thống kê).** Mỗi bước AI, mỗi loài s: rút K ~ Poisson(`dt / 60 × ambientPerFishPerMin_s × dmax_s / 100 × diện tích hình chữ nhật bao hồ`) điểm đều trong hình chữ nhật bao ellipse. Phát dấu hiệu tại p nếu `U(0,1) < density_s(p) / dmax_s`, p không nằm trong đĩa của mồi nào, và có ít nhất một người chơi cách p dưới `viewM`. Không gắn với cá thể nào, không để lại trạng thái.

**G3. Cá thật đang lang thang.** Mỗi bước AI, mỗi cá thể ROAMING phát dấu hiệu với xác suất `dt / 60 × ambientPerFishPerMin`, tại vị trí của nó lệch theo G6.

**G4. Cá thật đang tới mồi**, theo `signs.approach` của loài:
- `none`: không phát.
- `once`: lúc khóa mồi, rút `U(0,1) < chance` để quyết định có phát, và rút ngưỡng `U(distM)`. Nếu có phát: phát một lần ở bước AI đầu tiên mà khoảng cách tới mồi ≤ ngưỡng.
- `trail`: lúc khóa mồi rút một khoảng chờ `U(everyS)`; hết khoảng chờ thì phát và rút khoảng chờ mới; dừng khi sang INSPECTING.

**G5. Cá chạy.** Mỗi cá thể bị xóa bởi S1 hoặc S2 phát một `swirl` với `signs.spookIntensity` tại vị trí của nó; nhiều nhất `maxSpookSignsPerEvent` dấu hiệu cho một sự kiện, lấy các con gần phao nhất.

**G6. Lệch vị trí.** Dấu hiệu của G3, G4, G5 đặt tại vị trí cá cộng một điểm đều trong hình tròn bán kính `signs.jitterM`.

**G7. Dấu hiệu gần mồi lộ loài trước khi phao động; đó là chủ đích.** Vệt bọt tiến về phao báo chép sắp cắn 10–30 giây trước tín hiệu phao; đây là kỹ năng "đọc nước". Hệ quả với bot: bot thu cần ngay khi thấy dấu hiệu của loài không muốn. Chấp nhận là nợ bot; cái giá cho bot là thời gian ném lại cộng `landingSettleS`.

### Server

**D1.** Server quyết định mọi thứ ở trên. Client chỉ nhận sự kiện G1. Client không nhận habitat của điểm phao, số cá, trạng thái cá. Input không đổi.

## 4. Tham số theo loài

| Tham số | Rô phi | Chép | Trắm | Người chơi nhận ra |
|---|---:|---:|---:|---|
| `cruiseSpeedMs` | 0,6 | 0,4 | 0,45 | Chỗ đang vắng thì bao lâu có cá đi ngang |
| `notice.radiusM` | 4 | 7 | 9 | Phao cách chỗ cá ở bao xa thì cá vẫn tới; rô phi ở mép nông không ra tới giữa thềm |
| `notice.chancePerS` | 0,30 | 0,15 | 0,12 | Rô phi cắn gần như ngay; trắm lâu |
| `approachSpeedMs` | 0,8 | 0,35 | 0,30 | Từ dấu hiệu gần phao tới lúc phao động |
| `inspect.durationS` | 1–3 | 4–10 | 6–14 | Khoảng im trước khi phao động |
| `inspect.takeChance` | 0,9 | 0,7 | 0,6 | Cá tới mà không cắn |
| `inspect.stillBait` | không | không | `minFactor` 0,2; `fullAfterS` 60 | Trắm chỉ ăn mồi đã nằm yên |
| `spook.splashRadiusM` | 0 | 4 | 6 | Đôi khi phao vừa rơi thì nước quẫy cách đó vài mét |
| `spook.strikeRadiusM` | 0 | 8 | 12 | Người bên cạnh giật thì cá đang tới phao mình cũng mất |
| `signs.kind` | `dimples` | `bubbles` | `swirl` | Ba hình khác nhau |
| `signs.ambientPerFishPerMin` | 0,2 | 0,29 | 0,34 | Mặt hồ có động |
| `signs.approach` | `once`, 0,5, 0,6–2 m | `trail`, 3–5 giây | `once`, 0,6, 3–5 m | Vệt bọt tiến về phao; một vòng xoáy gần phao |

## 5. Dữ liệu cuối cùng

Trạng thái: `assumed` (theo `balanceStatus` sẵn có của từng file). Chép nguyên văn.

### 5.1. `zones.json`: thêm vào `freshwater_lake_01`

```json
"features": {
  "reedArcs": [
    { "id": "reeds_east", "fromDeg": 347, "toDeg": 19 },
    { "id": "reeds_northeast", "fromDeg": 40, "toDeg": 60 },
    { "id": "reeds_north", "fromDeg": 93, "toDeg": 112 },
    { "id": "reeds_northwest", "fromDeg": 147, "toDeg": 165 },
    { "id": "reeds_southwest", "fromDeg": 200, "toDeg": 219 },
    { "id": "reeds_southeast", "fromDeg": 310, "toDeg": 326 }
  ]
},
"habitats": {
  "regions": [
    {
      "id": "landing_bay",
      "nameVi": "Bến câu",
      "circle": { "x": 0, "z": 24, "radiusM": 26 },
      "density": { "tilapia": 1.8, "common_carp": 1.0, "grass_carp": 0.05 }
    },
    {
      "id": "reed_edge",
      "nameVi": "Trước bãi sậy",
      "shoreBand": { "distM": [0, 14], "reedArcsOnly": true },
      "density": { "tilapia": 0.05, "common_carp": 0.1, "grass_carp": 2.8 }
    },
    {
      "id": "margin",
      "nameVi": "Mép nông",
      "shoreBand": { "distM": [0, 8], "reedArcsOnly": false },
      "density": { "tilapia": 1.2, "common_carp": 0.1, "grass_carp": 0.05 }
    },
    {
      "id": "shelf",
      "nameVi": "Thềm dốc",
      "shoreBand": { "distM": [8, 22], "reedArcsOnly": false },
      "density": { "tilapia": 0.08, "common_carp": 1.0, "grass_carp": 0.1 }
    },
    {
      "id": "open_water",
      "nameVi": "Nước sâu",
      "shoreBand": { "distM": [22, null], "reedArcsOnly": false },
      "density": { "tilapia": 0.03, "common_carp": 0.25, "grass_carp": 0.06 }
    }
  ]
}
```

Cách đọc: `reedArcs` đi từ `fromDeg` tới `toDeg` theo chiều góc tăng, gồm cả hai đầu; `fromDeg` > `toDeg` là đi qua 0°. `shoreBand.distM` là [dưới, trên) theo `shoreDistM`; trên `null` là tới tâm hồ; `reedArcsOnly: true` chỉ khớp điểm có góc trong một cung sậy. `circle` khớp điểm cách tâm dưới `radiusM`.

Xóa khỏi `freshwater_lake_01`: `"biteWaitS"`.

### 5.2. `species.json`: thêm khối `ai` vào từng loài

`tilapia`:

```json
"ai": {
  "cruiseSpeedMs": 0.6,
  "notice": { "radiusM": 4, "chancePerS": 0.3 },
  "approachSpeedMs": 0.8,
  "inspect": { "durationS": [1, 3], "takeChance": 0.9 },
  "spook": { "splashRadiusM": 0, "strikeRadiusM": 0 },
  "signs": {
    "kind": "dimples",
    "ambientPerFishPerMin": 0.2,
    "approach": { "mode": "once", "chance": 0.5, "distM": [0.6, 2] }
  }
}
```

`common_carp`:

```json
"ai": {
  "cruiseSpeedMs": 0.4,
  "notice": { "radiusM": 7, "chancePerS": 0.15 },
  "approachSpeedMs": 0.35,
  "inspect": { "durationS": [4, 10], "takeChance": 0.7 },
  "spook": { "splashRadiusM": 4, "strikeRadiusM": 8 },
  "signs": {
    "kind": "bubbles",
    "ambientPerFishPerMin": 0.29,
    "approach": { "mode": "trail", "everyS": [3, 5] }
  }
}
```

`grass_carp`:

```json
"ai": {
  "cruiseSpeedMs": 0.45,
  "notice": { "radiusM": 9, "chancePerS": 0.12 },
  "approachSpeedMs": 0.3,
  "inspect": {
    "durationS": [6, 14],
    "takeChance": 0.6,
    "stillBait": { "minFactor": 0.2, "fullAfterS": 60 }
  },
  "spook": { "splashRadiusM": 6, "strikeRadiusM": 12 },
  "signs": {
    "kind": "swirl",
    "ambientPerFishPerMin": 0.34,
    "approach": { "mode": "once", "chance": 0.6, "distM": [3, 5] }
  }
}
```

Xóa khỏi cả ba loài: `"spawnWeight"`.

### 5.3. `fishing.json`: thêm khối `fishAi`

```json
"fishAi": {
  "stepHz": 2,
  "activeRadiusM": 14,
  "maxFishPerBait": 40,
  "landingSettleS": 6,
  "inspectDistM": 0.6,
  "roamTurnEveryS": 8,
  "crowdBalanceTauS": 20,
  "signs": {
    "viewM": 20,
    "floatViewM": 6,
    "jitterM": 0.5,
    "normalIntensity": 0.6,
    "spookIntensity": 1.0,
    "maxSpookSignsPerEvent": 2
  }
}
```

### 5.4. Danh sách khóa

| Khối | Khóa |
|---|---|
| `zones[].features` | `reedArcs[]`: `id`, `fromDeg`, `toDeg` |
| `zones[].habitats` | `regions[]`: `id`, `nameVi`, `density{<loài>}`, và đúng một trong `circle{x, z, radiusM}`, `shoreBand{distM[dưới, trên hoặc null], reedArcsOnly}` |
| `species[].ai` | `cruiseSpeedMs`; `notice{radiusM, chancePerS}`; `approachSpeedMs`; `inspect{durationS[min, max], takeChance, stillBait?{minFactor, fullAfterS}}`; `spook{splashRadiusM, strikeRadiusM}`; `signs{kind, ambientPerFishPerMin, approach}` với `approach` là `{mode: "none"}`, `{mode: "once", chance, distM[min, max]}` hoặc `{mode: "trail", everyS[min, max]}` |
| `fishing.fishAi` | `stepHz`, `activeRadiusM`, `maxFishPerBait`, `landingSettleS`, `inspectDistM`, `roamTurnEveryS`, `crowdBalanceTauS` (P8, > 0), `signs{viewM, floatViewM, jitterM, normalIntensity, spookIntensity, maxSpookSignsPerEvent}` |

`inspect.stillBait` là khóa tùy chọn duy nhất.

### 5.5. Khóa bị xóa và những gì gãy theo

Xóa `zones[].biteWaitS` và `species[].spawnWeight`. Phải sửa trong cùng thay đổi:

| Chỗ | Việc |
|---|---|
| `packages/game-data/validate.mjs`, `validate.test.mjs` | Bỏ hai khóa; thêm bốn khối mới và luật mục 6 |
| `packages/game-data/README.md` | Bỏ đoạn về `biteWaitS`; `attraction` nay có tác dụng (B4) |
| `services/server/internal/gamedata/gamedata.go` | Trường `BiteWaitS`, trường thô `biteWaitS`, câu lỗi "species, biteWaitS and castDistanceM are required", lời gọi `span(..., "biteWaitS")` |
| `services/server/internal/gamedata/fishing.go` | Trường `SpawnWeight` và dòng đọc `spawnWeight` |
| `services/server/internal/gamedata/fishing_test.go` | Fixture `zoneFishingFields`; kiểm tra `BiteWaitS != {20, 60}`; hai ca dùng `spawnWeight` làm ví dụ sai kiểu và khóa lạ (đổi sang khóa khác); các ca "missing wait", "zero wait" (xóa); mọi fixture có `"biteWaitS":[2,4]` |
| `services/server/internal/fishing/angler.go` | Dòng rút thời gian chờ từ `BiteWaitS` và dòng `pickWeighted` theo `SpawnWeight`: `Angler` chờ tới khi Fish AI báo B5 (loài, cân nặng) |
| `services/server/internal/fishing/angler_test.go` | Test đọc `cfg.zone.BiteWaitS` (hai chỗ), `TestSpeciesSelectionFollowsSpawnWeights` (xóa; thay bằng T10) |
| `services/server/internal/fishing/doc.go` | "Waiting lasts a random time in the zone's biteWaitS"; phần "What may be shown" phải nói dấu hiệu gần mồi lộ loài trước cú cắn (G7) |
| `services/server/internal/wsapi/wsapi_test.go` | Chỗ gán `BiteWaitS = {0.2, 0.4}` để ép cắn nhanh: thay bằng fixture dưới đây |
| `services/server/cmd/wsprobe` (kịch bản `fish`, `fishburst`) | Chờ cắn giờ theo Fish AI: chạy với dữ liệu thật thì chấp nhận chờ tới 100 giây; muốn nhanh thì chạy server với fixture |
| `apps/web-game/scripts/fishing-real.mjs` | Hạn chờ cắn 100 giây vẫn đủ ở bến với dữ liệu thật (tính: 100 % có tín hiệu trong 60 giây); ghi rõ nó phải ném từ spawn |
| `docs/ARCHITECTURE.md` | Bước "Chờ và cắn"; mục "Việc Phase 3 phải dựng" |
| `packages/game-data/testdata/fight-vectors.json`, `prototypes/feel/` | Không đổi: vector không chứa hai khóa; prototype có cấu hình riêng |

**Ép cắn nhanh trong test đầu-cuối:** dùng một bộ dữ liệu fixture, không có công tắc ẩn trong server. Test Go sửa bản sao dữ liệu trong bộ nhớ như `wsapi_test.go` đang làm; script chạy server thật trỏ `GAME_DATA_DIR` tới một thư mục fixture. Fixture khác dữ liệu thật ở: một vùng `shoreBand [0, null]` duy nhất với mật độ rô phi 5 và hai loài kia 0,01 (luật 6 đòi lớn hơn 0); `landingSettleS` 0; rô phi `notice` 13 m và 1,0 mỗi giây, `approachSpeedMs` 2, `inspect.durationS` [0,1; 0,2], `takeChance` 1. Mọi giá trị đó phải hợp lệ theo mục 6.

## 6. Luật kiểm tra dữ liệu (chỉ cấu trúc)

1. `features.reedArcs[]`: `id` duy nhất; `fromDeg`, `toDeg` trong [0, 360) và khác nhau; các cung không chồng nhau.
2. `habitats.regions[]`: không rỗng; `id` duy nhất; đúng một trong `circle`, `shoreBand`; `density` có đủ và chỉ các loài trong `species` của khu vực, mỗi giá trị trong [0, 10].
3. `circle`: tâm trong nước; `radiusM` trong [2, 60]. `shoreBand.distM`: 0 ≤ dưới < trên, hoặc trên là `null`.
4. Vùng cuối cùng là `shoreBand` với `reedArcsOnly: false` và trên là `null`; không vùng nào khác có trên là `null`. (Nhờ đó mọi điểm trong nước thuộc một vùng.)
5. Vùng có `reedArcsOnly: true` đòi `features.reedArcs` không rỗng.
6. Mỗi loài trong `species` của một khu vực có mật độ > 0 ở ít nhất một vùng của khu vực đó.
6b. (Thêm ngày 2026-12-03.) Không vùng nào đứng trước một vùng `reedArcsOnly: true` được chiếm phần nào của dải `distM` của vùng đó trên một cung sậy (luật khớp đầu tiên sẽ lặng lẽ thay habitat sậy bằng vùng kia). Vùng `shoreBand` đứng trước: khoảng `distM` không được giao nhau (kiểm chính xác). Vùng `circle` đứng trước: quét góc của từng cung với bước 0,05°; ở mỗi góc dải là một đoạn thẳng theo bán kính và khoảng cách từ tâm hình tròn tới đoạn được tính chính xác; đoạn phải cách hình tròn thêm ít nhất độ dịch lớn nhất của hai đầu đoạn giữa hai mẫu kề nhau (khoảng 0,06 m với hồ MVP), nên luật chỉ có thể sai về phía từ chối. Biên này có test riêng ở cả hai phía (`the reed band check catches a circle that touches the band only between two sweep samples` trong `validate.test.mjs`, `TestReedShadowSafetyMargin` trong Go): một hình tròn 2 m cắt vào dải 0,03 mm đúng giữa hai mẫu quét, mọi mẫu đều cách hình tròn hơn bán kính, nên chỉ biên an toàn mới từ chối được; bỏ biên (`gap < 0`) thì test fail. Cài ở `validate.mjs` (`checkReedBandsNotShadowed`) và loader Go (`checkReedBandsNotShadowed` trong `internal/gamedata/habitat.go`); dữ liệu cũ 296° bị từ chối, 308° bị từ chối, 309° được nhận. Test Go `TestRegionAtOnTheRealLake` còn kiểm vét cạn rằng mọi điểm của dải 0–14 m trên mọi cung sậy cho ra `reed_edge`.
7. `ai`: `cruiseSpeedMs`, `approachSpeedMs` trong (0, 2]; `notice.radiusM` trong (0, `activeRadiusM`); `notice.chancePerS` trong (0, 1]; `inspect.durationS` có 0 < min ≤ max ≤ 30; `takeChance` trong (0, 1]; `stillBait.minFactor` trong (0, 1], `stillBait.fullAfterS` trong (0, 300]; `splashRadiusM`, `strikeRadiusM` trong [0, 25]; `ambientPerFishPerMin` trong [0, 2]; `signs.kind` thuộc `dimples`, `bubbles`, `swirl`; `signs.approach` có đúng các khóa của `mode` của nó, `chance` trong [0, 1], `distM` và `everyS` có 0 ≤ min ≤ max, `everyS` min ≥ 1; với `mode` `once`, `distM` min ≥ `fishAi.inspectDistM` (thêm ngày 2026-12-02: cá dừng ở `inspectDistM` nên ngưỡng gần hơn không bao giờ thỏa và `chance` không còn đúng nghĩa).
8. Với mỗi loài: `spook.splashRadiusM` < `notice.radiusM` (nếu không, cá sống sót sau phao rơi không bao giờ đủ gần để thấy mồi); `signs.approach.distM` max < `notice.radiusM`.
9. Các loài của một khu vực có `signs.kind` đôi một khác nhau.
10. Mọi loài của khu vực có khối `ai`; mọi mồi trong `gear.json` có `attraction` cho mọi loài đó, trong [0, 1] (từ 2026-12-12; trước là [0, 2]). Mồi đầu tiên trong `zones[].baits` (thiếu khóa này thì là `defaultLoadout.bait`) phải bằng `defaultLoadout.bait` và có hệ số 1 với mọi loài.
11. `fishAi`: `stepHz` nguyên trong [1, 10]; `activeRadiusM` trong [8, 25]; `maxFishPerBait` nguyên trong [8, 500]; `landingSettleS` trong [0, 15]; `inspectDistM` trong (0, 2]; `roamTurnEveryS` trong [1, 60]; `viewM` trong [10, 100]; `floatViewM` trong [0, 15]; `jitterM` trong [0, 3]; hai `intensity` trong (0, 1] và `normalIntensity` < `spookIntensity`; `maxSpookSignsPerEvent` nguyên trong [0, 4].
12. `biteWaitS` và `spawnWeight` bị từ chối như khóa lạ.

Ngoài bộ kiểm tra dữ liệu: `fishing.NewConfig` từ chối khi tần số tick không chia hết cho `fishAi.stepHz`.

## 7. Bài đo tự động và mục tiêu

Mọi bài chạy trên code Go thật với dữ liệu thật, hình học thật, seed cố định, ít nhất 4 000 lần ném mỗi kịch bản, một mồi nếu không nói khác. "Chờ" = từ phao chạm nước tới `EventBiteStarted`. Vị trí kịch bản: `(góc, shoreDistM)`. Cột "tính" là kết quả script nháp của tôi.

### Thời gian chờ

| # | Kịch bản | Mục tiêu trung vị | Tính: trung vị (P10–P90) | Tính: ≤ 60 s / ≤ 180 s |
|---|---|---:|---:|---:|
| T1 | Bến: từ một điểm spawn ngẫu nhiên, ném thẳng, quãng 10–25 m | 12–20 s | 16 s (11–33) | 100 % / 100 % |
| T2 | `margin`: 120–140°, 4–7 m | 20–45 s | 24 s (12–68) | 88 % / 100 % |
| T3 | `shelf` gần: 120–140°, 10–15 m | 20–45 s | 36 s (20–84) | 80 % / 99 % |
| T4 | `shelf` xa: 120–140°, 16–21 m | 20–45 s | 39 s (24–93) | 75 % / 99 % |
| T5 | `reed_edge`: 203–216°, 7–13 m | 20–45 s | 41 s (27–64) | 88 % / 100 % |
| T6 | `open_water`: 120–140° và 65–90°, 24–25 m | ≥ 80 % có tín hiệu trong 180 s | 46–48 s (26–117) | 65 % / 97 % |
| T7 | Mọi kịch bản | Không tín hiệu nào sớm hơn 7 s | Sớm nhất 8,0 s | |
| T8 | Bến, "giật rồi ném lại sau mỗi tín hiệu", phao chạm nước lại 5 s sau tín hiệu | ≥ 5 tín hiệu trong 180 s ở ≥ 90 % lượt | 99,0 % lượt; trung bình 7,3 tín hiệu | |

T2 nằm sát cận dưới (24 s so với 20 s); nếu bản Go ra dưới 20 thì giảm mật độ rô phi của `margin`.

### Tỉ lệ loài của tín hiệu đầu tiên (rô phi / chép / trắm)

| # | Kịch bản | Mục tiêu | Tính |
|---|---|---|---|
| T10a | Bến (như T1) | Rô phi 82–92 %, chép 8–16 % | 88 / 12 / 0 |
| T10b | `margin` (như T2) | Rô phi 65–82 %, chép 14–30 % | 73 / 22 / 5 |
| T10c | `shelf` gần (như T3) | Chép 58–74 %, rô phi 16–32 % | 24 / 66 / 9 |
| T10d | `shelf` xa (như T4) | Chép 70–86 %, rô phi ≤ 18 % | 12 / 78 / 9 |
| T10e | `reed_edge` (như T5) | Trắm 52–68 %, chép 23–39 %, rô phi ≤ 15 % | 9 / 31 / 60 |
| T10f | Ngoài dải sậy: 203–216°, 16–21 m | Chép 42–58 %, trắm 32–48 % | 10 / 50 / 40 |
| T10g | `open_water` (như T6) | Chép 73–88 % | 8 / 81 / 10 |

### Bến và loài thứ hai

| # | Đo | Mục tiêu | Tính |
|---|---|---|---|
| T9a | Phần tín hiệu là chép trong phiên T8 | 8–15 % | 10,9 % |
| T9b | Thời gian tới tín hiệu chép đầu tiên trong phiên T8 kéo dài | Trung vị 110–180 s; ≤ 300 s ở ≥ 70 % lượt | Trung vị 144 s; 59 % trong 180 s; 79 % trong 300 s |

### Chê mồi

| # | Đo | Mục tiêu | Tính |
|---|---|---|---|
| T11a | Rô phi: phần quyết định B4 là chê | 7–13 % | 10 % |
| T11b | Chép | 27–33 % | 30 % |
| T11c | Trắm, tuổi mồi dưới 25 s lúc quyết định | 66–80 % (bản trước ghi 68–82; bài đo trong `measure_test.go` dùng 66–80, đo với mẫu lớn ngày 2026-12-02 được 68,4 %) | 78 % (ít mẫu: 102) |
| T11d | Trắm, tuổi mồi 25–45 s | 52–64 % | 58 % |
| T11e | Trắm, tuổi mồi từ 60 s | 37–43 % | 40 % theo công thức |

Quyết định sớm nhất của trắm là ở tuổi mồi 12 s (6 s lắng + 6 s kiểm tra), nên T11c đo được.

### Quần thể

| # | Đo | Mục tiêu | Tính |
|---|---|---|---|
| T12 | Thời gian trung bình tới tín hiệu đầu tiên với chính sách "chưa cắn sau X giây thì thu cần, phao chạm nước lại sau 2 giây", X = 15, 30, 60, so với để yên; ở T2, T3, và T5 (tính tới tín hiệu **trắm** đầu tiên) | Không X nào nhanh hơn để yên quá 5 % | `shelf`: 45 s để yên; 458 / 89 / 50 s. `margin`: 31; 54 / 37 / 34. Trắm: 83; trên 1 800 / 822 / 94 |
| T13 | Số cá thể trung bình trong đĩa của một mồi nằm yên 10 phút, tắt B1 và S1, so với tích phân mật độ trên đĩa | Trong ±15 % | Bến 17,3 / 17,5; `shelf` 6,5 / 6,7; `reed_edge` 9,8 / 10,8; `margin` 5,2 / 5,4; `open_water` 4,2 / 4,3 |
| T14 | Tần suất P2 chặn một cá thể | Dưới 0,1 % số bước AI | 0 |
| T15 | Số cá thể kỳ vọng lớn nhất trong một đĩa, mọi vị trí trong hồ | ≤ 25 | 17,5 (ở bến) |
| T16 | Ném lại 20 lần liên tiếp cùng chỗ: số cá thể ngay sau mỗi P1 | Trung bình không tăng theo số lần ném | chưa mô phỏng |

### Luật bất biến (mỗi luật một test, đúng 100 %)

| # | Luật | Kiểm |
|---|---|---|
| T17 | B2 | Mồi thứ hai rơi gần một cá thể đã khóa hơn mồi của nó: cá thể vẫn tới mồi cũ |
| T18 | B8 | Phao rơi, giật, thu cần, rời phiên của người khác trong lúc một cú cắn đang diễn ra: tín hiệu phao, cửa sổ giật, kết quả không đổi |
| T19 | S1 | Phao rơi cạnh cá thể APPROACHING hoặc INSPECTING: không con nào bị xóa; cá thể ROAMING trong bán kính của loài nó bị xóa |
| T20 | S3 | Thu cần hoặc giật khi chưa có cắn: không cá thể nào nằm trong đĩa của mồi khác bị xóa; không có dấu hiệu G5 |
| T21 | S4 | Số và trạng thái cá thể quanh một mồi bên cạnh không đổi vì một trận kéo cá |
| T22 | S5 | Người chơi rời phiên khi có cá khóa mồi, đang cắn, đang mắc câu: mồi và cá mắc câu biến mất, không lỗi, không cá thể mồ côi |
| T23 | P5 | Sau khi mồi cuối cùng trong một vùng rời nước, số cá thể ở đó bằng 0 trong vòng một bước AI |
| T24 | G1 | Người chơi cách dấu hiệu từ `viewM` trở lên không nhận sự kiện, trừ khi phao của chính họ đang trên mặt nước và cách dấu hiệu dưới `floatViewM` |
| T25 | G3–G5 | Mọi dấu hiệu trong đĩa của một mồi ứng với một cá thể thật đúng loài, cách vị trí dấu hiệu ≤ `jitterM` |
| T26 | Tính xác định | Cùng seed, cùng chuỗi lệnh: cùng sự kiện, từng bit |

### Dấu hiệu

| # | Đo | Mục tiêu | Tính |
|---|---|---|---|
| T27 | Phần `dimples` xa mồi rơi trong `margin` hoặc `landing_bay` | ≥ 85 % | 92 % |
| T28 | Phần `bubbles` xa mồi, trong vành 25 m tính từ bờ (tầm ném tới được), rơi trong `shelf` hoặc `landing_bay` | ≥ 82 % | 90 % |
| T29 | Phần `swirl` xa mồi rơi trong `reed_edge` | ≥ 85 % | 92 % |
| T30 | Dấu hiệu xa mồi một người đứng yên ở bờ nhận mỗi phút | 2–6 | 3,1–4,3 tại sáu vị trí thử |
| T31 | Ném vào chỗ vừa có dấu hiệu xa mồi so với ném mù cùng habitat | Trung vị chờ và tỉ lệ loài lệch dưới 5 điểm phần trăm | theo cấu trúc (G2 không có trạng thái) |
| T32 | Tín hiệu phao của chép có ít nhất hai `bubbles` của chính con đó trước khi cắn | ≥ 60 % | khoảng 75 % (ước lượng giải tích, chưa mô phỏng) |
| T32b | Cú cắn của trắm ở mép sậy có vòng xoáy tiếp cận của chính con đó trước (G4 `once`) | 50–70 % (`approach.chance` ± 10 điểm; thêm sau review ngày 2026-12-02) | 62,0 % (mô phỏng, 2435 cú cắn) |

### Chưa mô phỏng, là mục tiêu cho bản Go

| # | Đo | Mục tiêu |
|---|---|---|
| T33 | Hai phao cách nhau 3 m ở bến | Trung vị chờ của mỗi người ≤ 1,4 lần một mình |
| T34 | Hai phao cách nhau 3 m ở `shelf` | Trung vị chờ của mỗi người ≥ 1,1 lần một mình, mọi buổi (người dùng chốt 2026-12-12 cùng P8; trước đó ≥ 1,3, chạng vạng ≥ 1,25). Đây là quyết định giảm độ tranh cá giữa hai người cạnh nhau, không phải sửa lỗi |
| T35 | Hai phao cách nhau ≥ 28 m | Như một mình (hai đĩa rời nhau) |
| T36 | Tick server với 8 người, mỗi người một mồi ở bến | Trong ngân sách tick hiện có |

### Chỉ playtest trả lời được

- Người mới bắt được con cá đầu tiên trong 3 phút (T8 chỉ bảo đảm số tín hiệu; còn tùy tỉ lệ giật trúng rô phi).
- Bảng "Người chơi nhận ra gì" (mục 9).
- `viewM` 30 m: với camera hiện tại (FOV 0,9 rad, cao khoảng 3–4 m trên mặt nước) một dấu hiệu rộng 1 m ở 30 m chiếm khoảng 40 × 5 pixel trên màn hình 1080p (tính), ở 45 m chỉ còn khoảng 27 × 2 pixel. **Cần chụp màn hình kiểm chứng** ở mức đồ họa thấp nhất và 720p; nếu không thấy rõ ở 30 m thì giảm `viewM` hoặc tăng cỡ hiệu ứng.
- **Cập nhật 2026-12-02:** đã chụp màn hình kiểm chứng; dấu hiệu chỉ thấy rõ tới khoảng 20 m nên `viewM` giảm còn 20 và `ambientPerFishPerMin` tăng 1,7 lần để giữ T30. Thêm `floatViewM` 6 m cho dấu hiệu quanh phao của chính người chơi. Người đang câu nhận 7,7–12,2 dấu hiệu mỗi phút (đo ở sáu vị trí, phao cách 22 m), cao hơn khoảng 2–6 của T30 vốn tính cho người đứng nhìn; chưa có playtest để biết như vậy có quá dày không.

## 8. Lạm dụng

Thiết kế không giải bài toán bot (PLAN.md mục 12.4).

| Cách khai thác | Điều hạn chế | Còn lại |
|---|---|---|
| Ném liên tục để phá người khác | S1 không đụng cá đã khóa hay đang cắn; S3 không làm gì; B2 không cho cướp cá. Ném liên tục chỉ xóa được chép và trắm ROAMING trong 4 m và 6 m quanh điểm rơi | Đóng |
| Thả mồi chưa lắng cạnh phao người khác để "che" | B1 chỉ xét mồi đã lắng | Đóng |
| Kết thúc cú cắn để xóa cá quanh người khác (S2) | Phải có cú cắn của chính mình, tức không spam được; rô phi có bán kính 0 | Người câu sát bên vẫn làm mất chép trong 8 m và trắm trong 12 m của nhau mỗi lần có cú cắn. Là tương tác chủ đích, không phải lỗ hổng |
| Ném đi ném lại để gieo cá mới | P6; T12 cho thấy ném lại không nhanh hơn để yên quá 1–2 % (ở ven bờ gần như hòa: 99–100 %; ở thềm và mép sậy chậm hơn 3–16 %) | Đóng |
| Tài khoản phụ hoặc bot ném lại liên tục cạnh người câu để kích P8 | Mồi phải lắng (6 s) mới tạo O; ném lại không có lợi cho chính người ném (C5 trong `crowding.md`) | Người được giúp nhanh hơn khoảng 14 % theo trung bình (đo sau bản sửa P4 ngày 2026-12-14: nhỏ nhất 0,857 lần; ngày 2026-12-12 là 0,897, lúc chốt ước 11–13 %). Người dùng chấp nhận 2026-12-12, chấp nhận lại mức mới 2026-12-14, vì chưa có kinh tế hay bảng xếp hạng; xem lại khi làm các phần đó (backlog) |
| Bot thu cần khi thấy dấu hiệu của loài không muốn (G7) | Cái giá: thời gian ném lại cộng 6 giây lắng | Nợ bot, chấp nhận |
| Bot đọc dấu hiệu xa mồi | Chúng chỉ là bản đồ loài | Không đáng kể |
| Đứng xa đọc mặt nước của người khác | G1: ngoài 30 m không nhận | Đóng |
| Cắm ở bến | Bến có chép với mật độ bằng `shelf`, nhưng rô phi cắn trước 88 % số lần | Người không đi bộ vẫn gặp chép sau vài phút; muốn chủ yếu chép thì phải đi |

## 9. Người chơi nhận ra gì

| # | Luật | Câu chứng tỏ họ đã nhận ra |
|---|---|---|
| 1 | Habitat | "Sát bờ và ở bến toàn rô phi; ném ra giữa thì được chép; trắm phải ra trước đám sậy." |
| 2 | P1, B1 (thời gian chờ theo chỗ) | "Rô phi cắn gần như ngay, chép với trắm phải chờ lâu hơn." |
| 3 | `landingSettleS` | "Vừa ném xong thì chưa bao giờ cắn ngay." |
| 4 | G2 | "Thấy bọt là chỗ có chép, lăn tăn là rô phi, xoáy là trắm." |
| 5 | G4 của chép | "Bọt nổi gần dần về phao là sắp có chép cắn." |
| 6 | G4 của trắm | "Có vòng xoáy gần phao, một lúc sau thì trắm cắn." |
| 7 | `stillBait`, tốc độ của trắm | "Câu trắm phải để yên; cứ ném lại là không bao giờ được." |
| 8 | Cá chung (B1, B5, S2) | "Hai người ném sát nhau thì chờ lâu hơn, và người kia giật là cá đang tới phao mình cũng mất." |

Không có câu cho S1 đứng riêng: khi câu một mình nó chỉ lộ ra là đôi khi nước quẫy lúc phao rơi, và người chơi không làm gì khác đi được.

## 10. Phụ thuộc và điểm còn mở

- Cá chung: người dùng chốt ngày 2026-12-03 (PLAN.md mục 16). Nước đục hay trong (PLAN.md mục 16.1) chưa được chốt.
- Các phần bị cắt ở mục 1 đã ghi vào `docs/content/backlog.md` để xét lại sau playtest.
