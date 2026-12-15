# Hồ dịch vụ: dãy chòi câu đánh số (`service_pond_01`), v1

> Ghi chú 2026-12-12: tên "P8" trong tài liệu này là luật bù cá thả nháp của ao. Luật P8 chính thức của Fish AI là "nước chung hồi lại" (`docs/content/fish-ai/crowding.md`), áp cho mọi khu vực. Khi làm lại ao, đổi tên luật bù cá thả.

- **Loại:** khu vực.
- **Phạm vi:** sau phát hành (người dùng chuyển khỏi Phase 6 ngày 2026-12-15, PLAN.md mục 16 dòng "Phạm vi Phase 6"); viết cho Phase 6 (PLAN.md mục 15 "Commercial pond"; mục 2.2, 7.4, 11.3, 16). Người mới vẫn vào hồ tự nhiên. Không có thi đấu hay bảng xếp hạng, vì cả hai bị chặn theo mục 12.4.
- **Trạng thái:** đề xuất v1 (2026-12-11), do agent `game-designer` soạn. Đã review đối kháng với hai reviewer cùng ngày: 0 BLOCKER, 14 MAJOR. Người dùng tạm dừng ao ngày 2026-12-11, chờ trả nợ Phase 4 và sửa tranh cá cho mọi khu vực.
- **Phát hiện (1) bị review bác ở cách hiểu.** Chờ lâu khi đông người là luật tranh cá chủ đích (PLAN 16, T34), và hồ thật cũng có. P8 thiên lệch (đẩy số cá lên trên E kể cả khi một người). Có lỗi P3 ở bờ thẳng. Xem backlog.
- **Số liệu:** mọi số là `assumed`, trừ chỗ ghi "đo". Các bài thử chạy trên một bản sao repo trong scratchpad, không phải code repo.

## 0. Ba phát hiện đã đo

### (1) Fish AI hiện tại làm cạn cá khi đông người, dù P6 hứa "không cạn"

Cách đo:

- Ao kênh phẳng 108 × 32 m, ba dải mật độ.
- 24 mồi xếp một hàng, cách nhau 4,5 m.
- Bot giật hoàn hảo, nghỉ 30 s rồi ném lại.
- 3 seed × 2 giờ.

| Độ sâu phao | Một người | 24 người, luật hiện tại | 24 người, mật độ ×3 | 24 người, luật bù P8 (τ 20 s) |
|---|---|---|---|---|
| Mép (n 4 m) | 15,5 s | 201 s | 73 s | 16,5 s |
| Giữa (n 14 m) | 31 s | 85 s | 35,5 s | 35,5 s |
| Phía xa (n 24 m) | 39,5 s | 240 s | 97,5 s | 43 s |

Nguyên nhân:

- P1 và P3 chỉ sinh cá ở phần đĩa không trùng đĩa của mồi khác. 24 đĩa bán kính 14 m chồng lên nhau, nên cá chỉ vào được từ biên cả cụm.
- Trong khi đó, cú cắn, S1 và S2 liên tục rút cá ra.

Hệ quả và cách sửa không được:

- Tỉ lệ loài bị đảo: ở mép, một mình thì 91 % là rô phi, đông người thì chép chiếm đa số; ở phía xa, trắm giảm từ 51 % xuống 14 %.
- Tăng mật độ không sửa được: người câu một mình nhanh hơn 2–3 lần, và loài vẫn lệch.

### (2) Luật bù P8: chờ gần như không phụ thuộc số người, và không bơm cá được

Bản thử P8 cho kết quả:

- 24 người chờ lâu hơn một mình 1,07–1,25 lần.
- Các chòi gần như bằng nhau.
- Tỉ lệ loài gần với khi câu một mình.

Ném lại ở chòi 12 khi ao đầy chậm hơn để yên phao (trung vị chờ):

| Độ sâu | Để yên | Ném lại mỗi 30 s | Ném lại mỗi 15 s |
|---|---|---|---|
| n 14 m | 37 s | 57,5 s | 116 s |
| n 24 m | 40,5 s | 115 s | 434 s |

Giới hạn: chỉ đo buổi cơ sở, bot giật hoàn hảo; P8 chưa có trong repo.

### (3) Băng thông: đủ cho 24 người mà không cần interest management ở Phase 6

Đo bằng cách mã hóa `WorldSnapshot` thật:

| Số người | Byte/tick | KB/s mỗi client (30 Hz) |
|---|---|---|
| 8 người | 471 | 14,1 |
| 24 người, không ai câu | 566 | 17,0 |
| 24 người: 18 chờ, 2 cắn, 2 kéo, 1 ném | 1306 | 39,2 |
| 24 người: 12 chờ, 4 cắn, 6 kéo | 1483 | 44,5 |

- Tính cả overhead: mỗi client khoảng 45–50 KB/s; server gửi ra khoảng 1,1 MB/s cho mỗi ao.
- Fish AI với 24 mồi: 0,13 ms mỗi bước, tệ nhất 0,93 ms. Máy bận nên chỉ tham khảo.

## 1. Ba phương án

| | A. Ao chung, đi tự do | **B. Dãy chòi đánh số (chọn)** | C. Ao thả cá theo lịch |
|---|---|---|---|
| Cảm giác | Đông vui, ai cũng dồn về chỗ tốt | Hàng xóm sát bên, chỗ nào cũng công bằng, nhịp cắn đều | Hồi hộp theo đợt, chen chúc |
| Hệ thống mới | P8 | P8, làn câu, gán chòi | Mật độ theo thời gian, sự kiện, lịch bí mật |
| Rủi ro | Ném phao lên phao người khác (backlog Phase 3: 94 → 83 %), tranh chỗ | Ít nhất | Bot canh giờ thả; cần chống bot (12.4) |

Lý do chọn B:

- Đúng hình ảnh ao câu dịch vụ Việt Nam: chòi đánh số, sào tre ranh làn.
- Làn chặn đúng kiểu phá người khác đã biết.
- Gán chòi bỏ chuyện tranh chỗ.
- Hình học dùng lại kênh của Bước 0 sông.

C để sau Phase 7.

## 2. Trải nghiệm

Người chơi chọn thẻ có ảnh dãy chòi. Họ đứng trong chòi số 13, hai bên là chòi 12 và 14 có người, hai cây sào tre đánh dấu làn của họ.

- **Ném:** ném lệch sang làn bên thì cần không vung, kèm dòng "Ném trong làn của chòi mình".
- **Loài theo độ xa:** gần thì rô phi, giữa ao thì chép, sát bờ bên kia thì trắm.
- **Xung quanh:** thấy hàng xóm kéo cá; có lúc vệt bọt tăm đi về phía phao bên cạnh.
- **Nhịp:** mười phút có 3–6 con cỡ vừa, đều tay. Muốn Cúp thì về hồ.

## 3. Khác biệt và lý do chọn mỗi khu vực

| | Hồ tự nhiên | Sông | Ao dịch vụ |
|---|---|---|---|
| Nhìn | Bờ cong, sậy | Nước chảy, kè | Bờ thẳng, chòi đánh số, sào ranh làn, quạt nước |
| Người | Tối đa 8, rải rác | Tối đa 8 | Tới 24, sát nhau |
| Đi lại | Đi tìm chỗ, đọc nước | Chọn đường trôi | Ngồi trong chòi, chọn độ xa để chọn loài |
| Nhịp cắn | Theo chỗ và buổi | Theo dòng | Đều ở mọi chòi, mọi buổi (ao có đèn) |
| Cá | Có Cúp | Có Cúp | Đều cỡ, không Cúp |

- **Hồ** giữ các dấu mốc Cúp và việc đọc nước.
- **Sông** giữ phao trôi.
- **Ao** cho người muốn cá liên tục và có bạn bên cạnh (PLAN 1.4).
- **Người mới** vẫn vào hồ.

## 4. Cơ chế

### 4.1. Hình học

- Dùng `world.channel` của Bước 0, `kind: "service_pond"` (validator JS và Go phải nhận).
- Hai dãy chòi đối diện để Bước 2.

### 4.2. Chòi (server quyết định)

- Chòi chính là `spawnPoints`. `room.freeSpawn()` gán điểm trống đầu tiên; thứ tự điểm trong dữ liệu xếp từ giữa ra hai đầu.
- Số trên biển do client suy theo thứ tự x.
- Không có tranh chỗ. Chọn chòi để Bước 2.
- Giữ chỗ theo luật hiện có.

### 4.3. Làn câu (server kiểm trong luồng kiểm `CastRequest`)

- Ném hợp lệ khi người chơi đứng cách điểm chòi dưới `castFromSeatM`, và điểm rơi có `|s − s_chòi| ≤ laneHalfWidthM`.
- Không hợp lệ thì trả `REASON_OUTSIDE_SWIM = 7`.
- Client: sào là gợi ý; thanh ngắm đổi màu khi điểm rơi ra ngoài làn. Client chỉ hiển thị, server quyết.

### 4.4. Cá

**P8, bù cá thả.** Chỉ chạy ở khu vực có `stocking.refillS`; hồ giữ từng bit.

- Mỗi bước AI, với mỗi mồi và mỗi loài: E là tích phân mật độ trên đĩa, C là số cá đang ở trong đĩa.
- Nếu C < E: rút K ~ Poisson(dt/τ × (E − C)) điểm theo mật độ, sinh cá ROAMING qua P2.
- E tính một lần khi mồi chạm nước, tính lại khi P7 đổi mật độ.
- Cần `/decision`, vì Fish AI có thêm luật.

**Cá đều cỡ.**

- `stocking.weightFrac[loài] = [lo, hi]`, với hi < `trophy.fromFrac` (0,929), nên ao không bao giờ có Cúp.
- Với [0,2; 0,8] thì khoảng 12 % là hạng Đẹp.

**Loài và buổi.**

- Ba loài MVP; cá lóc không vào ao.
- Ba bộ mật độ giống nhau cho mọi buổi (ao có đèn).

**Dấu hiệu.** G1 giữ nguyên. Nếu quá dày (đo S6) thì ghi đè `viewM` theo khu vực.

### 4.5. Phản hồi

- Ở ao, thông báo "cả hồ" chỉ hiện trên đầu người trong ±3 chòi, không có dòng chung. Đây là lọc phía client.
- Âm thanh: quạt nước, tiếng hàng xóm kéo cá có vị trí.

### 4.6. Interest management và hiển thị

- **Phase 6 không lọc theo khoảng cách.** Ao chỉ dài 108 m, và lọc biến một lần mã hóa thành 24 lần.
- **Phase 6 bắt buộc đo:**
  - băng thông thật bằng `wsprobe -scenario fish -anglers 23`;
  - hàng đợi gửi với kịch bản `slow`.
- **Để Phase 7** (đều đổi protocol): `PlayerState` chỉ gửi khi đổi, `FishingState` lúc chờ ở 10 Hz, nén delta.
- **Client: rủi ro lớn nhất là FPS.**
  - 23 người khác, mỗi người khoảng 30 mesh, tức khoảng 650 draw call.
  - Phải làm: gộp mesh mannequin; instance chòi, sào, biển; LOD (dây thẳng ngoài 30 m, bỏ bảng tên ngoài 40 m, không đổ bóng ngoài 20 m).
  - Nợ Phase 4 (chưa đo FPS trên GPU thật) thành điều kiện chặn.

## 5. Dữ liệu nháp (`zones.json`, `assumed`)

```json
{
  "id": "service_pond_01", "nameVi": "Ao câu dịch vụ", "kind": "service_pond", "inMvp": false, "maxPlayers": 24,
  "methods": ["float", "bottom"], "species": ["tilapia", "common_carp", "grass_carp"], "castDistanceM": [6, 25],
  "world": {
    "channel": { "originX": -54, "originZ": 10, "lengthM": 108, "widthM": 32 },
    "walkNM": [-6, -0.5], "solids": [],
    "spawnPoints": "24 điểm x = -51.75 + 4.5 i, z = 8, yaw 0, xếp từ giữa ra: i = 11, 12, 10, 13, …, 0, 23"
  },
  "seating": { "castFromSeatM": 1.5, "laneHalfWidthM": 2.25 },
  "stocking": { "refillS": 20, "weightFrac": { "tilapia": [0.2, 0.8], "common_carp": [0.2, 0.8], "grass_carp": [0.2, 0.8] } },
  "habitats": { "regions": [
    { "id": "near", "strip": { "nM": [0, 8] }, "density": { "tilapia": 1.8, "common_carp": 0.3, "grass_carp": 0.05 } },
    { "id": "middle", "strip": { "nM": [8, 20] }, "density": { "tilapia": 0.3, "common_carp": 1.0, "grass_carp": 0.2 } },
    { "id": "far", "strip": { "nM": [20, 32] }, "density": { "tilapia": 0.05, "common_carp": 0.3, "grass_carp": 2.0 } }
  ] }
}
```

`spawnPoints` trong nháp là mô tả cách sinh; bản thật liệt kê đủ 24 điểm.

**Validator** (JS và Go, mỗi luật test cả hai phía):

- `kind` hợp lệ.
- `seating` chỉ có ở `service_pond`, và bắt buộc ở đó.
- Các làn không chồng nhau.
- `refillS` trong [5, 300].
- `0 ≤ lo < hi < trophy.fromFrac`.

**Protocol:** thêm `REASON_OUTSIDE_SWIM = 7`; Bước 2 thêm `JoinSession.seat_hint = 5`. Database không đổi.

## 6. Tương tác với nội dung đang có

- **Hồ:** giữ từng bit (R0).
- **Sổ cá:** ao làm các dấu mốc "con đầu tiên" và `journal_complete` dễ hơn, nhất là trắm. Đề xuất chấp nhận; nhánh thay thế là gắn dấu mốc với khu vực (khoảng 1 ngày).
- **Sổ chỗ ngồi:** ao hay đầy, nên trường hợp "bị đuổi khỏi hồ mà ao lại đầy, mất cả hai chỗ" sẽ xảy ra thường. Nâng lên reserve/commit (+0,5 ngày).
- **Câu đáy:** dùng lại nguyên.
- **Nợ bot:** ao không thêm phần thưởng nào.

## 7. Chi phí và các bước (ngày công, `assumed`)

| Bước | Gồm | Khi nào | Công |
|---|---|---|---|
| 0. Server và dữ liệu | P8 có cổng dữ liệu và cache E; `weightFrac`; `kind`, `seating`; kiểm làn và lý do mới trong proto; reserve/commit chỗ ngồi; fixture `service-pond`; đo S1–S8; R0 | Ngay | 6–8 |
| 1. Graybox | Bờ khép kín, chòi, sào, biển số instance; LOD; lọc thông báo; gợi ý làn trên thanh ngắm; smoke `--zone`; đo FPS với 23 bot | Sau Bước 0. Chỉ vào `zones.json` thật sau khi trả nợ Phase 4 (hai người thật cùng hồ, FPS trên GPU thật) và S7 đạt | 6–8 |
| 2. Hoàn thiện | Asset, âm thanh, `contrast-shots` đêm có đèn, chọn chòi, hai dãy chòi | Sau playtest đông người (PP1–PP6) | 5–8 |

Bản nhỏ nhất, khoảng 80 % giá trị, là Bước 0 cộng Bước 1.

## 8. Rủi ro và lạm dụng

| Rủi ro | Xử lý |
|---|---|
| Treo máy giữ chòi | Chấp nhận ở v1 (không có phần thưởng); Phase 7 thêm `idleSeatS` |
| Người thứ 25 bị từ chối | Báo "Ao đã kín chỗ" và đưa về hồ |
| Giật làm cá hàng xóm chạy (trắm 12 m, khoảng 5 làn) | P8 bù sau khoảng τ; đo S3 |
| Bơm cá bằng ném lại | S4 |
| Bạn bè ở chòi kề nhau | Không có lợi |
| Dấu hiệu quá dày | S6 |
| FPS sụp | S7 là cổng; LOD bắt buộc |
| P8 mới là bản thử | S1–S5 phải chạy lại trên code thật, đủ 4 buổi |

## 9. Bài đo tự động (`assumed`)

| # | Đo | Mục tiêu |
|---|---|---|
| S1 | Trung vị chờ khi 24 người ÷ khi một người | ≤ 1,3 |
| S2 | Trung vị mỗi chòi so với trung vị chung | Trong ±15 % |
| S3 | Tỉ lệ loài khi 24 người so với một người | Lệch < 10 điểm |
| S4 | Ném lại mỗi 15/30/60 s so với để yên | Không nhanh hơn quá 5 % |
| S5 | C trong một đĩa đứng yên | Không vượt E + 1; chạm trần P2 < 0,1 % |
| S6 | Số dấu hiệu mỗi phút ở chòi giữa khi ao đầy | ≤ 2 lần hồ |
| S7 | Hiệu năng | Bước AI tệ nhất ≤ 2 ms; tick ≥ 29,5 Hz với 24 kết nối; ≤ 60 KB/s mỗi client; FPS ≥ 60 (desktop GPU) và ≥ 30 (iGPU laptop) với 23 bot ở Low |
| S8 | Kiểm làn | Biên chính xác |
| J-P | `TestJourneyMeasure` cho ao | 0 con Cúp; khoảng 12 % hạng Đẹp |
| R0 | Hồ | Giữ từng bit |

## 10. Playtest

Ít nhất 6 người thật, bù chỗ bằng bot, 30–45 phút.

| # | Đạt khi |
|---|---|
| PP1 | Đa số người chơi nói được ao khác hồ ở chỗ nào |
| PP2 | Không ai thấy chòi của mình kém hơn chòi khác |
| PP3 | Ít nhất một nửa kể lại được chuyện hàng xóm |
| PP4 | Hơn 80 % hiểu luật làn ngay lần bị từ chối đầu |
| PP5 | Lựa chọn giữa hồ và ao chia theo lý do; nếu ao thắng tuyệt đối thì là dấu hiệu hỏng |
| PP6 | FPS thật đủ; thông báo không bị coi là spam |

Phụ thuộc cứng: playtest hai người cùng hồ (Phase 4) và buổi ba loài phải có trước.
