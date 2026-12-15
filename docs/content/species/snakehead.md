# Cá lóc (`snakehead`), v2

- **Loại:** loài cá.
- **Phạm vi:** Phase 6 (PLAN.md mục 15, "New fish species"), trong hồ hiện có `freshwater_lake_01`.
- **Phiên bản:**
  - v1 do agent `game-designer` soạn ngày 2026-12-09.
  - v2 cùng ngày, sau review đối kháng hai reviewer: 0 BLOCKER, 5 MAJOR, 9 MINOR, 1 NIT. Bảng sửa ở mục 9.
- **Trạng thái:** người dùng duyệt V1 ngày 2026-12-09 (PLAN.md mục 16, dòng "Cá lóc (Phase 6)"), theo nhánh (a). Đã implement 2026-12-09 (commit `dea6e2d`); cá lóc chỉ có trong hồ qua fixture `snakehead-lake`.
- **Số liệu chưa chốt:** T12d và D5 KHÔNG ĐẠT trên fixture với cả ba phương án mục 3. Đo được:
  - T12d: ném lại mỗi 30 s nhanh hơn để yên 9–11 % lúc chạng vạng và đêm (91,0 % / 89,5 %); ban đêm ném lại mỗi 15 s là 94,9 %.
  - D5: một phao lúc chạng vạng 92,8 %, ban đêm 94,2 %.
  - **Đo lại 2026-12-14 sau bản sửa luật P4** (cá quay ngược hướng khi bước bị từ chối, `docs/content/fish-ai/phase-3-fish-ai.md`). Ném lại càng có lợi hơn; để mồi yên chờ cá lóc đầu tiên lâu hơn (chạng vạng 205,9 → 217,0 s, đêm 417,1 → 426,0 s). Chưa rõ cơ chế: số cá lóc trong đĩa (T13c-sn) dao động khoảng ±13 % ở cả hai luật nên không giải thích được.
    - T12d chạng vạng: mỗi 15 s 99,5 → 89,2 %, mỗi 30 s 91,0 → 84,9 %;
    - T12d đêm: mỗi 15 s 94,9 → 89,1 %, mỗi 30 s 89,5 → 86,3 %;
    - D5 chạng vạng: +60 s thành 93,5 % (trước đạt), +120 s 92,8 → 94,6 %; đêm −60 s 94,2 → 95,9 % (giờ đạt).
  - Nền số của quyết định T12d đã dời; danh sách known gap trong test đã cập nhật theo.
  - Nguyên nhân khả dĩ: mỗi lần ném lại, P1 rút lại vị trí cá quanh mồi, và với loài thưa thì việc này có lợi hơn chờ cá bơi tới.
  - Số hiện tại là tạm. Chưa sinh golden `.snakehead-lake`. Chờ người dùng quyết định: đổi luật P1/B1 cho loài thưa, nới mục tiêu cho cá lóc, hoặc thêm núm mới.
- **Ghi chú giật trượt có tên loài** chỉ hiện khi loài có `earlyMissVi/En` trong zone hiện tại. Hồ thật (ba loài) không đổi với người chơi; server vẫn gửi `missed_species_id` cho chủ phao với mọi loài.
- **Số liệu:** mọi số là `assumed`.
  - "Đo (review)" là số reviewer đo trên bản sao có dữ liệu nháp v1.
  - "Tính thô" là tính tay.
  - Các số đổi trong v2 chưa đo lại; T12d, F1–F4, T10e và J1 phải đo trước khi chốt.

## 0. Phương án và lựa chọn

| | **A. Cá lóc, phục kích lúc chạng vạng (chọn)** | B. Cá trê, cá đêm ăn đáy | C. Cá mương/thiểu, đàn nhỏ ăn mặt |
|---|---|---|---|
| Khoảnh khắc mới | Phao mất hút không báo trước; chờ phao nổi lại rồi mới giật | Phao rung rồi chìm thẳng thật chậm | Phao lướt mặt, cá cắn theo đợt |
| Giờ, chỗ | Chạng vạng và rạng sáng, mép sậy | Ban đêm, thềm và nước sâu | Ban ngày, bến và mép nông |
| Fight | Quẫy lặp suốt trận, kể cả khi cá còn xa | Ghì đáy, gần RESIST của chép | Gần như không có |
| Làm loài khác yếu đi | Trắm ở sậy mất một phần cú cắn lúc chạng vạng và đêm, có cổng giới hạn (mục 5) | Lấn chép đêm | Loãng rô phi ở bến, hại "cá đầu tiên trong 3 phút" |

Lý do chọn A: đây là loài duy nhất có đủ ba thứ.

- **Quyết định dựa trên nhận ra loài:** thấy phao mất hút thì không giật, trái phản xạ với rô phi.
- **Một giờ riêng cả phòng cùng thấy:** đồng hồ dùng chung, nên chạng vạng thành sự kiện chung.
- **Nhịp fight khác hẳn chỉ bằng dữ liệu.**

| Bản | Gồm | Công | Đánh giá |
|---|---|---|---|
| V0 | Phao dùng `nibble` với `nibbles [0,0]`; phao biến mất và cửa sổ mở ngay | khoảng 7 ngày | Mất khoảnh khắc "chờ"; hình dạng gần rô phi. Không chọn |
| **V1 (chọn)** | Phao kiểu mới `plunge`; đáy dùng `pull` với `knocks [0,0]`; fight quẫy lặp, không văng lưỡi; dấu hiệu `none`; báo loài khi giật trượt; chỉ thêm dấu mốc | khoảng 14 ngày | Giữ khoảnh khắc ở câu phao; chuông đáy giữ luật chung "keng là giật" |
| V2 | V1 cộng dấu hiệu `gulp` (cá đớp khí) | thêm 2,5 ngày | Chỉ làm nếu playtest thấy chờ ở mép sậy không có việc gì làm |
| `snatch` (v1) | Đầu cần "keng, im, keng" | thêm khoảng 1,5 ngày | Không làm, ghi backlog |

Vì sao đáy dùng `pull` thay `snatch`:

- `snatch` phá luật nền của chuông. Với ba loài hiện có, "keng" luôn nghĩa là "giật được rồi", và không có "keng" nào trước cửa sổ.
- `snatch` làm `bell.test.mjs:321-333` fail, cần một nhánh mới cho `actionTickS`.
- Các luật s3, s5, s6 của `snatch` chỉ đứng được nhờ dung sai 1 tick.

Với `pull` không có gõ, chuông của cá lóc là "keng bất ngờ, không một tiếng tinh dài nào trước", và cửa sổ mở ngay ở tiếng keng. Khoảnh khắc "chờ" chỉ có ở câu phao; mỗi kỹ thuật giữ ngôn ngữ nhất quán của riêng nó.

## 1. Trải nghiệm người chơi

Chạng vạng, Lan câu trắm ở cung sậy tây nam. Phao đứng im, không một nhấp. Bỗng "bụp": phao và cả que sáng biến mất, mặt nước sủi một vòng. Cô giật theo phản xạ và hụt. Dòng kết quả báo **"Giật sớm: cá lóc chưa nuốt mồi"**.

Mười phút sau lại "bụp". Lần này cô ghìm tay. Khoảng một giây sau có tiếng "lóc" nhỏ: phao bật lên, đứng thẳng, rồi bị kéo nghiêng chạy ngang, kèm tiếng "plip" và gợn nước. Cô giật. Mặt nước nổ tung; con cá cứ khoảng bốn giây lại quẫy tung bọt, kể cả khi còn xa. Có lúc nó lao về phía cô làm dây võng, rồi dây căng lại khi cô quay máy. Khoảng 20 giây sau nó đuối hẳn.

Cả hồ thấy dòng "Lan: Cá lóc 2,6 kg". Người câu đáy bên cạnh nghe chuông im phắc, rồi một tràng "keng" dồn ngay, không có tiếng "tinh" lẻ nào trước. Anh giật ngay và dính.

## 2. Điểm khác biệt

| Kênh | Cá lóc | So với ba loài hiện có |
|---|---|---|
| Phao, trước cú cắn | Không có gì | Rô phi nhấp 3–6 lần; chép chạm 1–2 lần; trắm nhích ngang |
| Phao, cú cắn | **Mất hút** sâu 0,5 m, cả que sáng ban đêm cũng chìm; "bụp" và vòng sủi. Ở dưới 0,7–1,3 s (ngẫu nhiên). Rồi **nổi hẳn**: tiếng "lóc" và vòng gợn đúng lúc cửa sổ mở; chạy ngang 1,4 s, "plip" ở đầu đoạn chạy | Không loài nào xuống quá 0,3 m trước cửa sổ của nó (sâu nhất 0,2 m, và chỉ trong cửa sổ) |
| Chuông (câu đáy) | Im, rồi khoảng 3 "tinh" trong 0,05 s lẫn ngay vào tràng "keng"; cửa sổ mở ngay | Chép có 1–2 cú gõ (mỗi cú khoảng 5 "tinh"), rồi kéo "tinh" khoảng 0,3 s mới sang "keng" |
| Dấu hiệu mặt nước | Không có dấu hiệu riêng | Lăn tăn, bọt, xoáy |
| Fight | Quẫy ngay khi mắc câu rồi khoảng mỗi 4 s; có pha lao về phía người câu (dây võng, không văng lưỡi). Trận 21–24 s (đo, review) | Trắm bùng một lần gần vợt; chép chạy dài; rô phi nhẹ |
| Giờ, chỗ | Mép sậy; chạng vạng và rạng sáng nhiều nhất, đêm vừa, ngày gần như không | Không loài nào có giờ riêng |

**Khoảnh khắc đặc trưng:** "phao mất hút, đừng giật; nghe phao nổi lại mới giật". Riêng tiếng "bụp" đã đủ để nhận ra cá lóc. Đó là chủ đích, nên bài kiểm đo **hành động đúng** (có chờ hay không), không đo "đoán tên".

## 3. Cơ chế

### Câu phao: kiểu mới `plunge` (server)

Thứ tự rút số ngẫu nhiên: `side`, rồi `underS`.

```
t0 = leadInS
plunge: t0 → t0+plungeS                 Dy → −plungeDepthM
under:  → +U(underS)                     Dy, Dx giữ (phần trôi ngang xảy ra trong đoạn plunge; trôi trong đoạn under sẽ lộ underS qua độ dốc float_dx — thiết kế docs/design/phase-6-snakehead.md mục 4)
rise:   → +riseS = riseEnd               Dy → 0 (phao nổi hẳn), Dx giữ, Tilt 0
run:    → riseEnd+runS = runEnd          Dy → −runDepthM, Dx → runDistM·side (tổng), Tilt → runTilt
settle: → runEnd+settleS                 Dy 0, Dx giữ
WindowStart = riseEnd; WindowEnd = runEnd  (1,4 s; cộng grace 0,1 s)
```

- Giật lúc phao đang chìm, ở dưới nước hoặc đang trồi tính là `MISS_EARLY`.
- `runDistM` tổng 1,0 m, bằng trắm, nên inset của mọi loài không đổi.

### Câu phao: cue ở client, suy từ `float_dy` công khai

- **"bụp" và vòng sủi:** khi `dy` vượt xuống dưới `−plungeCueDepthM` (0,3 m). Trong cùng cú lặn, "bụp" thay cho "plip": "plip" bị nén nếu "bụp" tới trong 0,1 s sau.
- **"lóc" và vòng gợn:** khi `dy` vượt lên trên `−surfaceCueM` (0,02 m), sau khi đã xuống dưới `−plungeCueDepthM`. Cue rơi vào [`WindowStart` − 1 tick, `WindowStart` + 0,1 s].
- **"plip"** ở đầu đoạn chạy, theo cơ chế hiện có.
- Hai ngưỡng đặt trong `packages/game-data/data/fishing.json`, mục `methods.float`, để validator đọc được: `"plungeCueDepthM": 0.3, "surfaceCueM": 0.02`.

### Câu đáy: `pull` với `knocks [0,0]` (code Go có sẵn)

- Kéo 0,12 m trong 0,3 s (0,4 m/s). "Tinh" đầu ở khoảng 0,01 s, "keng" đầu ở khoảng 0,076 s.
- `windowDelayS` 0,16 nằm trong [0,142; 0,208], khớp `pullHeavyProblem`.
- Ghì 0,6 s; chạy tới 0,27 m trong 0,66 s.
- Cửa sổ 0,3 + 0,6 + 0,66 − 0,16 = 1,4 s, bằng câu phao.
- Không cần luật chuông mới. Bộ phân loại M2 thêm lớp thứ tư.

### Fish AI (không đổi luật)

- Bán kính để ý nhỏ, lao tới nhanh, kiểm mồi ngắn; T7 vẫn giữ (sớm nhất khoảng 7,3 s).
- **T12d (ném lại để gặp cá lóc):** review đo ném lại nhanh hơn để yên 10–14 %, ở cả `cruiseSpeedMs` 0,45 lẫn 0,7. Lập luận `cruiseSpeedMs` của v1 bị bỏ.
  - Phương án đầu tiên phải đo: `splashRadiusM` 2,5 (< bán kính để ý 3,5).
  - Nếu vẫn hỏng, thử theo thứ tự: `notice.chancePerS` 0,3; rồi `radiusM` 5 với `chancePerS` 0,25.
  - **Chỉ chốt khi T12d đạt ở cả chạng vạng và đêm.**
  - Hệ quả: G5 phát `swirl` khi cá lóc bị đuổi. Đó là dấu hiệu chung "cá chạy" (`pond.go:487`). Chấp nhận.

### Dấu hiệu `none`

- `none` đòi `ambientPerFishPerMin` = 0 và `approach.mode` = `none`.
- Luật 9 bỏ qua `none`.
- Pond không phát G2–G4 cho loài này.
- Phải sửa ở: `validate.mjs`, Go loader (`gamedata.go:288-293`), danh sách kind (`ai.go:14-16`), `fish.NewConfig` (`pond.go:131-141`).

### Fight (chỉ dữ liệu)

- `boltDistanceM` 30: tell và bolt lặp khoảng mỗi 4 s, dừng khi cá kiệt.
- `CHARGE.mult` [0,3; 0,45]: vận tốc cuối khoảng 2,3–2,5 m/s, dưới tốc độ thu dây khi dây chùng (2,7 m/s).
- `hookHoldS` 1,8, như rô phi (review đo rô phi: 0/2 000 con văng lưỡi).
- **Cá thua được trong fight không thuộc V1.** Đó là nhánh `/decision` sau playtest fight (backlog; nợ Phase −1).

### Báo loài khi giật trượt

- Server gắn loài vào kết quả `MISS_EARLY` và `MISS_LATE`. Hiện `angler.go:626` không có loài.
- Client hiện ghi chú `journalHints.<loài>.earlyMissVi/En`, nếu có.
- Không lộ thêm cho bot: cá đã rời mồi, loài đã lộ qua hình dạng tín hiệu.
- Protocol, để `game-architect` chọn:
  - (i) `FishingResult.species_id` cho kết quả trượt: message này broadcast cả phòng, lệch tinh thần PLAN 16 "tuột cá không thông báo".
  - (ii) trường `missed_species_id` trong message riêng chỉ gửi cho chủ phao (như `personal_best` của Phase 5). Người thiết kế nghiêng về (ii).

### Phân quyền

- **Server quyết định:** mật độ theo buổi, cá thể, cú cắn, `Dy`, cửa sổ, kết quả, fight, cân nặng, hạng, dấu mốc, loài khi trượt.
- **Client gửi:** không có gì mới.
- **Client tự suy ra:** các cue "bụp", "lóc", "plip" và tiếng chuông.

## 4. Dữ liệu nháp (`assumed`)

`species.json`:

```json
{
  "id": "snakehead", "nameVi": "Cá lóc", "nameEn": "Snakehead",
  "weightKg": [0.8, 3.0], "forcePerKgN": 22, "enduranceS": 12, "hookHoldS": 1.8, "boltDistanceM": 30,
  "bolt": { "mult": [1.0, 1.2], "durS": [0.5, 0.9], "tellS": 0.4 },
  "docileUntilBolt": false, "docileBehaviors": [],
  "behaviors": [
    { "name": "SHAKE",  "weight": 3,   "mult": [0.5, 0.8],   "durS": [0.2, 0.4], "toward": false, "lateral": "flip" },
    { "name": "CHARGE", "weight": 1.5, "mult": [0.3, 0.45],  "durS": [0.4, 0.8], "toward": true,  "lateral": "none" },
    { "name": "DIVE",   "weight": 2,   "mult": [0.8, 1.0],   "durS": [0.6, 1.2], "toward": false, "lateral": "random" },
    { "name": "REST",   "weight": 0.5, "mult": [0.05, 0.15], "durS": [0.3, 0.6], "toward": false, "lateral": "none" }
  ],
  "bite": { "kind": "plunge", "plungeS": 0.1, "plungeDepthM": 0.5, "underS": [0.7, 1.3], "underDriftM": 0.15,
            "riseS": 0.2, "runS": 1.4, "runDistM": 1.0, "runDepthM": 0.1, "runTilt": 0.8 },
  "bottomBite": { "kind": "pull", "knocks": [0, 0], "knockS": 0.3, "knockDepthM": 0.02, "knockGapS": [0.8, 1.5],
                  "pullS": 0.3, "pullDepthM": 0.12, "holdS": 0.6, "runS": 0.66, "runDepthM": 0.27,
                  "windowDelayS": 0.16, "releaseS": 0.15 },
  "ai": { "cruiseSpeedMs": 0.7, "notice": { "radiusM": 3.5, "chancePerS": 0.6 }, "approachSpeedMs": 1.2,
          "inspect": { "durationS": [0.8, 1.5], "takeChance": 0.85 },
          "spook": { "splashRadiusM": 2.5, "strikeRadiusM": 0 },
          "signs": { "kind": "none", "ambientPerFishPerMin": 0, "approach": { "mode": "none" } } }
}
```

- `nameEn` là "Snakehead", vì thông báo cả hồ dùng `nameEn`.
- Các khóa `knock*` của `pull` vẫn phải có theo schema, dù `knocks` là 0.

Luật validator cho `plunge`:

- `plungeDepthM` ≥ `plungeCueDepthM` + 0,1;
- `plungeDepthM` ≥ 0,45, vì đỉnh que sáng cao 0,42 m;
- `underS` min ≥ 0,6;
- không loài nào khác xuống dưới `plungeCueDepthM` vào bất kỳ lúc nào (thiết kế mục 2);
- cửa sổ phao = `runS`.

`zones.json`:

- `species` thêm `snakehead`.
- `reed_edge`: `density.snakehead` 0,015; `densityAt.twilight.snakehead` 0,24; `densityAt.night`: `grass_carp` 2,4 và `snakehead` 0,12.
- Các vùng khác: `snakehead` 0.
- `journalHints.snakehead`:

  | Khóa | Tiếng Việt | Tiếng Anh |
  |---|---|---|
  | `hintVi/En` | "Rình sát bãi sậy; phao bị lôi tuột không báo trước" | "Lurks by the reeds; the float is dragged under without warning" |
  | `periodHintVi/En` | "Ra ăn lúc chạng vạng và rạng sáng, đêm thưa" | "Feeds at dusk and dawn; few at night" |
  | `earlyMissVi/En` | "Giật sớm: cá lóc chưa nuốt mồi" | "Too early: the snakehead had not swallowed yet" |

- Gợi ý trong sổ cá không còn đọc to lời giải; lời giải đến qua ghi chú khi giật trượt.

Các file khác:

- `gear.json`: `basic_bait.attraction.snakehead: 1`.
- `progression.json`: thêm `first_snakehead`, `trophy_snakehead`, `journal_complete_snakehead` ("Đủ mặt bốn loài").
- `journal_complete` giữ nguyên cả điều kiện lẫn tên.
- Ngưỡng hạng: Đẹp từ 2 406 g, Cúp từ 2 844 g.

## 5. Tương tác với nội dung đang có

**T10e (mép sậy)**, mục tiêu khớp với chặn trên của trắm, 60,8·(1 − phần cá lóc):

| Buổi | Cá lóc | Trắm |
|---|---|---|
| Ngày | ≤ 4 % | 52–68 % |
| Chạng vạng | 18–28 % | ≥ 43 % |
| Đêm | 9–18 % | ≥ 48 % |

**Bảo vệ trắm:**

- **Cổng tức thời:** số trắm lên bờ mỗi phút ở mép sậy, trong từng buổi, ≥ 0,80 lần cùng buổi khi không có cá lóc. Review ước khoảng 0,86 lúc chạng vạng; mật độ 0,24 có thể sát ngưỡng.
- D3 chỉ còn báo cáo.
- Cổng tức thời hỏng thì hạ mật độ cá lóc; không miễn D3 cho trắm.

**Đông người:** trắm hoảng trong 6 m (phao rơi) và 12 m (giật); cá lóc chỉ 2,5 m và 0 m. Đo T10e với 3–4 mồi kiểu T33/T34; mục tiêu cá lóc lúc chạng vạng ≤ 35 %.

**Ba loài cũ:** rô phi và chép không đổi về thiết kế. T1, M1, T10a–d, T10f–g, T9 giữ mục tiêu cũ.

**J1 (chạy sớm, trước phần client):**

- Cúp trắm không chậm hơn 37,4 phút quá 20 %. Review ước 43–45 phút, sát ngưỡng.
- Cá lóc đầu tiên, giờ bắt đầu ngẫu nhiên ở mép sậy: trung vị ≤ 20 phút.
- Cúp cá lóc chỉ báo cáo.

**Học cách chờ:** tính thô khoảng 2,5 lần gặp mỗi ngày game 40 phút, tức gặp đủ 6 lần cần khoảng 100 phút ở mép sậy. Ghi chú khi giật trượt giúp rút ngắn. Đây là rủi ro thật; đo bằng P-L2.

**Câu đáy:** Fish AI không đổi, chuông giữ luật chung. Cổng "cắn ở cảnh chính" của C′ đóng 2026-12-15 (PLAN.md mục 16 dòng "Câu đáy"); cú `pull` của cá lóc (ghì 0,12 m) sâu hơn cú ngậm 0,05 m của rô phi đã dùng để đo, nhưng nhanh hơn (0,3 s) và chưa đo riêng.

**Golden trace:**

- Pond không rút RNG cho loài có mật độ 0 (`pond.go:505-507`, `630-633`, `746-748`).
- Cá lóc có `dmax` 0,24 > 0 nên làm đổi `TestFloatGoldenRoom`. `TestFloatGolden` cũng đổi vì chia kịch bản theo số loài.
- Bằng chứng thay thế:
  1. Hai test golden nhận thư mục dữ liệu (hiện cứng `testConfig`/`gameDataDir`).
  2. Fixture `golden-3species` đóng băng: dữ liệu hiện tại, bỏ mọi chỗ nhắc `snakehead`.
  3. Trước khi sinh lại, chạy với fixture: hash phải trùng từng bit với bản đang commit.
  4. Fixture không kiểm nhánh `plunge`/`none`; hai nhánh này có test đơn vị riêng và golden thứ hai trên dữ liệu thật.
  5. Kèm bảng T1–T36 theo buổi, cũ và mới.

## 6. Chi phí (`assumed`)

| Việc | Ngày |
|---|---|
| game-data: loài, khu vực, mồi, tiến trình, lock; validator `plunge`, ngưỡng cue, `none`, ghi chú khi trượt; phân loại 4 lớp | 1,5 |
| Go loader: `plunge`, `none` (gamedata, ai.go, `fish.NewConfig`), khóa gợi ý mới, test | 1 |
| Go: `plunge`, test cửa sổ, giật sớm, không lộ tick sau; vector chỉ viết bằng Go | 0,75 |
| Protocol, server, client cho loài khi giật trượt | 0,5 |
| Golden: test nhận thư mục dữ liệu, fixture ba loài, sinh lại | 1 |
| Đo và chỉnh: T12d, T10e (cả nhiều mồi), T5, T7, T11, T13, cổng trắm tức thời, D3, D4, D5, T36 | 3 |
| Fight F1–F4 | 0,5 |
| J1 | 0,5 |
| Client: âm "bụp" và "lóc", vòng nước, nén "plip", ghi chú khi trượt, `hintEn`, `STORAGE_KEY` (`hintSetting.ts:4`), sổ cá 4 ô | 1,5 |
| `contrast-shots.mjs`: phao chìm và phao nổi lại, inset và cảnh chính, cả đêm | 0,75 |
| QA: wsprobe, `fishing-real.mjs` với fixture, smoke | 0,75 |
| Fixture playtest (theo tỉ lệ cắn, ngày 10 phút) và kịch bản | 0,75 |
| Review, `/decision`, tài liệu | 1 |
| **Tổng V1** | **khoảng 14** |

Không cần asset, vì game chưa vẽ cá.

## 7. Rủi ro và lạm dụng

- **Bot:** đọc `plunge` trúng gần 100 %, chọn được loài và cân nặng. Nợ PLAN 12.4; báo loài khi trượt không cho thêm gì.
- **Ném lại để gặp cá lóc:** chặn bằng `splashRadiusM`/`chancePerS`, kiểm bằng T12d. Chưa có số chứng minh.
- **Đông người ở mép sậy:** đo T10e với nhiều mồi.
- **Học chậm và bức xúc:** xem mục 5; đo bằng P-L2.
- **Phụ thuộc chưa kiểm chứng: chốt nhánh (a).** `snakehead` chỉ vào `zones.json` thật sau khi buổi playtest ba loài có kết quả; trước đó chỉ dùng qua fixture.
- **Quyết định mở 16.1:**
  - nước đục hợp với phục kích;
  - V1 không có vật mới cho cổng vật lớn (cổng giữ 20 px từ 2026-12-15);
  - nếu làm C+, `bottomEligibility` của cá lóc khoảng 0,3.
- **Chân thực:** cá lóc ăn mồi cơ bản là kém chân thực. Mồi sống hay mồi giả để ở backlog "Mồi theo loài".

## 8. Tiêu chí

### Tự động

| # | Đo | Mục tiêu |
|---|---|---|
| L1 | Bot giật ở tick "bụp" và ở mọi tick trước cue "lóc", 2 000 cú cắn | 100 % `MISS_EARLY` |
| L2 | Bot giật sau cue "lóc" với trễ 0,2 / 0,4 / 0,6 / 0,8 s, cộng 1 tick vẽ trễ và RTT 150 ms | ≥ 95 % ở mọi mức; quỹ phản xạ ≥ 0,4 s |
| L3 | Có cue ("lóc" hoặc "plip") trong [`WindowStart` − 1 tick, `WindowStart` + 0,1 s], 10 pha 30 Hz | 100 % |
| L4 | Chuông: luật `pull` hiện có; bộ phân loại 4 lớp | 100 %; ≥ 95 % trên 4 000 cú cắn |
| L5 | Golden ba loài trên fixture | Trùng từng bit |
| L6 | T12d ở chạng vạng và đêm, X = 15/30/60 s | Không X nào nhanh hơn để yên quá 5 % |
| L7 | T10e một mồi và 3–4 mồi; cổng trắm tức thời; T5, T7, T11 (cá lóc chê 12–18 %), T13 ±15 %, D4/D5, T36 | Theo mục 5 |
| F1 | Thời gian trận, trung vị | 15–35 s |
| F2 | Số lần quẫy mỗi trận, trung vị | ≥ 3 |
| F3 | Văng lưỡi, theo chính sách bot | Luôn thu ≤ 0,1 %; thu trừ khi hãm trượt ≤ 0,1 %; ngừng thu khi cá lao vào: không tệ hơn rô phi ngừng thu khi lao vào (DART_IN). Sửa 2026-12-09: đo được cá lóc 9,6 %, rô phi 21,75 %. Dây chùng quá `hookHoldS` làm tuột cá là luật chung của mô hình fight, xảy ra do người chơi ngừng thu, không phải cơ chế mới của cá lóc; mục tiêu cũ ≤ 1 % không khớp với game hiện có |
| F4 | Đứt dây | ≤ 2 % |
| J1 | Như mục 5 | |
| R1 | `contrast-shots`: phao chìm và nổi lại, inset và cảnh chính (tính cả vòng nước), 24 điều kiện × Low/High | ≥ 20 px |

Nếu R1 hỏng ở cảnh chính, có hai nhánh `/decision`: làm vòng nước lớn hơn, hoặc coi cue âm thanh "lóc" là kênh thay cho cổng hình.

### Playtest

Buổi riêng, sau buổi ba loài. Ít nhất 5 người, mỗi người khoảng 45 phút. Che dòng kết quả như kịch bản 2026-12-03 phần C.

| # | Phần | Đạt khi |
|---|---|---|
| P-L1 | Phân biệt (12 phút). Fixture D: mỗi loài 25 ± 3 % **số cú cắn** (đo bằng Go trước buổi); ≥ 16 cú mỗi người | Độ chính xác đoán ba loài cũ không thấp hơn buổi ba loài quá 10 điểm |
| P-L2 | Học (18 phút). Fixture L: cá lóc khoảng 40 % số cú cắn; ≥ 10 cú cá lóc mỗi người, ít hơn thì loại người đó | Từ cú cá lóc thứ 7: giật sớm ≤ 35 % và dính ≥ 50 % |
| P-L3 | Đoán loài sau fight, riêng cá lóc (trong P-L1) | ≥ 80 % |
| P-L4 | Hỏi khi cá lóc thắng: "thua vì mình hay vì game?" | ≥ 70 % trả lời "vì mình" |
| P-L5 | Ngày 10 phút (chạng vạng khoảng 90 s), dữ liệu thật, ≥ 2 người cùng lúc; hỏi "lúc chạng vạng có gì khác?" | ≥ 60 % tự nhắc tới cá lóc hoặc mép sậy |
| P-L6 | Như P-L5: số người ở mép sậy lúc chạng vạng so với ban ngày | Chỉ quan sát |

## 9. Review đối kháng v1 → v2

| # | Phát hiện | Mức | Sửa |
|---|---|---|---|
| 1 | Văng lưỡi do mô hình: CHARGE 3,7–4,2 m/s > thu dây 2,7 m/s; F3 đo 15–20 % kể cả khi làm đúng | MAJOR | `CHARGE.mult` [0,3; 0,45], `hookHoldS` 1,8; F3 bằng mức hiện có; cá thua được để sau playtest fight |
| 2 | Trong cửa sổ không có cue; "bụp" kêu đúng lúc không được giật | MAJOR | Phao nổi hẳn nên đoạn chạy có "plip"; cue "lóc"; L3; R1 tính cả vòng nước |
| 3 | Khó học: ít lần gặp, trượt không báo loài, sổ cá đọc lời giải, thiếu `hintEn` | MAJOR | Báo loài khi trượt (protocol cho `game-architect`); `earlyMiss*`; sổ cá bỏ lời giải; `hintEn`; ước lượng số phút; P-L2 có cỡ mẫu |
| 4 | Playtest không chạy được như mô tả, lẫn bằng chứng ba loài | MAJOR | Chốt nhánh (a); buổi riêng sau buổi ba loài; fixture theo tỉ lệ cắn; ngày 10 phút, ≥ 2 người; cỡ mẫu; bỏ "≥ 85 %" |
| 5 | T12d hỏng ở cả 0,45 và 0,7 | MAJOR | Bỏ lập luận `cruiseSpeedMs`; `splashRadiusM` 2,5 cùng các phương án dự phòng; chốt khi đo đạt |
| 6 | Mật độ thấp hơn mục tiêu; mục tiêu tự mâu thuẫn | MINOR | Mục tiêu khớp nhau; mật độ 0,24/0,12; bỏ cổng "5 điểm" |
| 7 | D3 không bảo vệ trắm | MINOR | Cổng trắm tức thời ≥ 0,80; D3 chỉ báo cáo; chạy D3 và J1 sớm |
| 8 | Ban đêm que sáng không chìm hết | MINOR | `plungeDepthM` 0,5, luật ≥ 0,45; R1 có đêm |
| 9 | Chuông `snatch`: nhịp thưa, mô tả mâu thuẫn, test fail | MINOR | Bỏ `snatch`, dùng `pull` với `knocks [0,0]`; `snatch` vào backlog |
| 10 | Lập luận RNG sai; fixture cần test nhận thư mục | MINOR | Sửa lập luận; thêm công; nói rõ giới hạn của fixture |
| 11 | Chi phí thiếu | MINOR | Bổ sung; tổng từ 10–11 lên khoảng 14 ngày |
| 12 | L1 lặp định nghĩa; L2 không có trễ cuối | MINOR | L1 thành bot giật ở tick "bụp"; L2 với 0,2–0,8 s cộng 1 tick và RTT |
| 13 | Có bản nhỏ hơn | MINOR | `pull` thay `snatch`; không đổi tên `journal_complete`; bảng V0/V1/V2 |
| 14 | Đông người làm trắm hoảng còn cá lóc thì không | Nghi vấn | `splashRadiusM` 2,5; đo T10e với nhiều mồi, ≤ 35 % |
| 15 | "plip" và "bụp" cùng lúc; `nameEn`; mồi kém chân thực | NIT | Nén "plip"; "Snakehead"; mồi theo loài vào backlog |

Đứng vững qua review:

- các ràng buộc 1, 3, 4 của v1;
- tell và bolt lặp khoảng 4 s;
- CHARGE lao về phía người câu có trong mô hình;
- cửa sổ 1,4 s, mọi đoạn ≥ 3 tick;
- luật "không loài nào chìm dưới ngưỡng trước cửa sổ";
- cue suy từ `float_dy`;
- ngưỡng hạng;
- nguyên tắc dùng fixture ba loài.
