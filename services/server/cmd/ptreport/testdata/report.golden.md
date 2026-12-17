# Báo cáo playtest từ bản ghi của server

Sinh bởi `cmd/ptreport` từ 2 tệp server và 15 dấu của người điều phối. Giờ theo UTC.

## Định nghĩa

- **Phần:** một dấu `p <người> <tài khoản> <phần> [cấu hình]`, tới dấu `p` hay `e` kế tiếp của cùng người. Mọi bảng tính theo từng phần; dòng "Tất cả" chỉ gộp các phần nêu rõ ở bảng đó. Tên phần theo gói playtest (B1-A, B1-C, B2-1, B3-A, B4-G1…).
- **Trúng:** `LANDED`, `LINE_BREAK`, `HOOK_LOST`. **Hụt:** `MISS_EARLY`, `MISS_LATE`. `ABANDONED` (rời phòng khi đang kéo) và `RETRIEVED` (thu cần) không vào tỉ lệ nào.
- **TL-DN** (DN 6.2, Q2): trúng / (trúng + hụt). `BAIT_STOLEN` không tính. Dưới 10 cú giật ghi "ít dữ liệu".
- **TL-3S** (3S phần F bước 3; P5, P6): trúng / (trúng + hụt + `BAIT_STOLEN`): mồi bị rỉa là một lần hụt.
- **Vào hồ:** lần `join` đầu tiên không phải kết nối lại trong phần; kết nối lại sau khi server khởi động lại không tính lại. Nếu người chơi đã ở trong hồ khi gõ `p`, lấy lần vào trước dấu đó (có cảnh báo). **Ném đầu:** lần ném đầu tiên của phần, kể cả lần bị từ chối (`TARGET_NOT_WATER`…). **Cá đầu tiên:** con `LANDED` đầu tiên của phần.
- **Chờ:** từ lúc phao (chì) chạm nước tới lúc cá cắn, chỉ lượt có cắn (như `waitS` của bộ ghi lượt câu, PLAN.md mục 2.6). **Thu không cắn:** từ lúc phao chạm nước tới lúc thu cần, ở lượt thu cần mà không có cắn và không giật.
- **Chuỗi chờ** (CROWD, P8): từ lúc phao chạm nước ở lượt mở chuỗi (lượt đầu của phần, hoặc lượt đầu sau một lượt có cắn) tới cú cắn kế tiếp, qua mọi lần ném lại không có cắn ở giữa. Chuỗi còn dở lúc hết phần tính tới cuối phần; chuỗi dở dài hơn 180 s vẫn tính là quá 180 s.
- **Giật − đầu cửa sổ:** thời điểm server chấm cú giật trừ đầu cửa sổ giật, theo đồng hồ của cú cắn. Câu đáy kiểu kéo: đầu cửa sổ gần lúc chuông kêu nặng. Cá lóc: lúc phao nổi lại.
- **Cá lóc, giật lúc nào:** trước khi chìm (lúc phao còn yên, trước khi bị kéo xuống); lúc chìm (từ lúc phao bắt đầu chìm tới lúc nổi lại); sau khi nổi lại (trong cửa sổ hoặc ân hạn); muộn.
- **Giật khi không có cắn:** cú giật lúc phao đang nằm chờ (`WAITING`). Server không biết người chơi tưởng nghe chuông hay không.
- **Đoán loài:** `g` gán cho cú cắn bắt đầu trong 20 s trước dấu; khớp hơn một cú thì không gán. `G` xét các lượt có cú cắn bắt đầu trước dấu và kết thúc trong 60 s trước dấu (hoặc chưa kết thúc); khi khớp nhiều lượt thì bỏ qua lượt đã có `G` (trừ khi lượt nào cũng có): còn một lượt thì gán cho lượt đó; nhiều lượt thì gán cho lượt duy nhất đã có fight (lên bờ, đứt dây, sổng), vì `G` là đoán sau fight; không có hoặc có hơn một lượt fight thì không gán. Dấu không gán được ghi ở cảnh báo; khi đó gõ lại với số lượt: `G <loài> <phần>#<số>` (lượt của phần đó, kể cả khi phần đã hết) hoặc `G <loài> #<số>` (phần đang chạy của người đó). Số lượt (#) là thứ tự lượt ném được nhận trong phần, in ở bảng từng lượt. `?` là "không biết": tính vào tổng, không tính là đúng.
- **Buổi:** theo `day_frac` lúc ném và mốc các buổi trong header của tệp server. **Thời tiết:** ô thời tiết của server lúc ném.

## Cảnh báo chất lượng dữ liệu

- Server bỏ 3 sự kiện vì hàng đợi đầy (dòng `dropped`); số trong các bảng có thể thiếu.
- Tệp `server-20261217-020000-111.jsonl` bị cắt ở dòng cuối (server bị dừng đột ngột); dòng đó bị bỏ.
- Phần A của P1 bị cắt bởi lần khởi động lại server (2 tệp server).
- 1 tài khoản khai ở dấu `p` không có trong database (sai tên đăng nhập, hoặc chạy không có `-db`); phần đó không có số liệu.
- 1 tài khoản có sự kiện nhưng không có dấu `p` nào (tài khoản thử của người điều phối?); không tính.
- Dấu đoán P2 `G tilapia` lúc 02:12:30 không khớp cú cắn nào; không tính.
- Giờ của dấu lấy từ máy chạy `ptmark`, giờ sự kiện từ máy chạy server; hai máy khác nhau thì phải đồng bộ giờ.

## Bản build và cấu hình (một dòng mỗi lần chạy server)

| Khởi động | Tệp | Fixture | game-data sha256 | Revision (vcs) | Commit / version | `originUnixS`, độ dài ngày | Khu vực |
|---|---|---|---|---|---|---|---|
| 2026-12-17 02:00:00 | `server-20261217-020000-111.jsonl` | — | `0000000000000000000000000000000000000000000000000000000000000000` | testdata | — / — | 0 (1970-01-01 00:00:00), ngày 2400 s | freshwater_lake_01 |
| 2026-12-17 02:10:00 | `server-20261217-021000-222.jsonl` | — | `0000000000000000000000000000000000000000000000000000000000000000` | testdata | — / — | 0 (1970-01-01 00:00:00), ngày 2400 s | freshwater_lake_01 |

## Các phần

| Người | Phần | Cấu hình | Dấu `p` (ngày giờ) | Vào hồ | Kết thúc | Thời lượng | Lượt ném | Ném bị từ chối | Tệp server |
|---|---|---|---|---|---|---|---|---|---|
| P1 | A | K1 | 2026-12-17 02:00:10 | 02:00:20 (+0:10) | 02:11:00 | 10:50 | 4 | 0 | 2 |
| P2 | C | K2 | 2026-12-17 02:11:05 | 02:11:10 (+0:05) | 02:12:45 | 1:40 | 0 | 0 | 1 |
| P3 | C | K2 | 2026-12-17 02:11:06 | — | chưa kết thúc | — | 0 | 0 | 0 |

## Tổng hợp theo phần

| Người | Phần | Cấu hình | Vào hồ → cá đầu tiên | Ném đầu → cá đầu tiên | Lần ném đầu | Lượt ném | Bị từ chối | Lên bờ | Đứt dây | Sổng | Giật sớm | Giật muộn | Mất mồi | Thu cần | Bỏ dở | Giật khi không có cắn | TL-DN | TL-3S | Chờ trung vị (s) | Thu không cắn, trung vị (s) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| P1 | A | K1 | 0:43 | 0:33 | vào nước | 4 | 0 | 1 | 0 | 0 | 1 | 0 | 1 | 1 | 0 | 1 | 50 % (1/2) ít dữ liệu | 33 % (1/3) | 20,0 (n=3) | — |
| P2 | C | K2 | — | — | — | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | — | — | — | — |
| P3 | C | K2 | — | — | — | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | — | — | — | — |

## Từng lượt

Đứng: vị trí người chơi lúc ném. Phao: chỗ phao (chì) chạm nước, vùng và khoảng cách tới bờ. Dấu hiệu: số dấu hiệu mặt nước server gửi cho người này từ lúc phao chạm nước tới lúc cắn (server không biết người chơi có thấy không).

| Người | Phần | # | Lúc | Đứng (x; z) | Vùng phao | Phao (x; z) | Phao cách bờ (m) | Kỹ thuật | Mồi | Buổi / thời tiết | Chờ (s) | Thu không cắn (s) | Dấu hiệu trước cắn | Kết quả | Loài | Cân (kg) | Fight (s) | Giật − đầu cửa sổ (ms) | Giật so với cửa sổ | Đoán sau tín hiệu | Đoán sau fight |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| P1 | A | 1 | +0:20 | 0,0; -20,0 | shallows | 0,0; -10,0 | 6,0 | float | basic_bait | day / clear | 10,0 | — | — | LANDED | tilapia | 0,30 | 20,0 | 300 | trong cửa sổ | tilapia | common_carp |
| P1 | A | 2 | +1:00 | 0,0; -20,0 | reeds | 3,0; -8,0 | 4,0 | float | basic_bait | day / clear | 30,0 | — | — | MISS_EARLY | common_carp | — | — | -300 | sớm | ? | — |
| P1 | A | 3 | +1:40 | 0,0; -20,0 | deep | 0,0; 5,0 | 15,0 | bottom | basic_bait | day / clear | 20,0 | — | — | BAIT_STOLEN | grass_carp | — | — | — | — | — | — |
| P1 | A | 4 | +10:10 | 0,0; -20,0 | shallows | 0,0; -10,0 | 6,0 | float | basic_bait | dusk / rain 0,8 | — | — | — | RETRIEVED (giật lúc WAITING) | — | — | — | — | — | — | — |

## Đoán loài

Mỗi phần, mỗi kỹ thuật một dòng; chỉ các phần có dấu đoán. Cột loài: sau tín hiệu; sau fight. Dòng "Tất cả" gộp các phần cùng tên.

| Người | Phần | Cấu hình | Kỹ thuật | Cú cắn | Sau tín hiệu: đúng / tổng | Sau fight: đúng / tổng | Cú cắn chưa đoán (tín hiệu; fight) | tilapia | common_carp | grass_carp | snakehead |
|---|---|---|---|---|---|---|---|---|---|---|---|
| P1 | A | K1 | float | 2 | 1 / 2 (1 không biết) | 0 / 1 | 0; 1 | 1 / 1; 0 / 1 | 0 / 1 (1 không biết); — | — | — |
| Tất cả | A |  | float | 2 | 1 / 2 (1 không biết) | 0 / 1 | 0; 1 | 1 / 1; 0 / 1 | 0 / 1 (1 không biết); — | — | — |

## 3S: cá đầu tiên và thời gian chờ (B1-A, B1-B)

Ngưỡng 3S mục 8: ≥ 4/5 người có cá trong 3 phút tính từ lần ném đầu (A); trung vị chờ mọi lượt của A, B trong 20–45 s.

Không có dữ liệu.

## Câu đáy (3S D, E, F, G)

P1: đoán sau tín hiệu (`g`) ở B1-D, bỏ 180 s đầu (học), chỉ người có ≥ 9 cú cắn được tính. P4: `MISS_EARLY` của trắm ở nửa đầu / nửa sau B1-D. P5, P6 dùng **TL-3S**. P5: giật khi không có cắn ở B1-G, số lần và số lần mỗi 10 phút. P3 (inset, ngọn cần, keng → giật) chỉ bộ ghi lượt câu ở trình duyệt có.

Không có dữ liệu.

Ngưỡng 3S mục 8: P1 trung vị ≥ 70 %; P5 đêm mưa không thấp hơn ngày quang quá 15 điểm, giật nhầm do âm nền ≤ 1 lần mỗi người mỗi 10 phút (server chỉ đếm cú giật khi không có cắn; vì sao giật thì người điều phối ghi); P6 đáy không thấp hơn phao quá 10 điểm.

## Cá lóc: P-L1, P-L2, P-L3 (B1-C, B2-1, B2-2)

P-L1: đoán ba loài cũ sau fight (`G`), B2-1 so với B1-C của cùng người; khoảng cách tính từ dấu `p` của B1-C tới dấu `p` của B2-1. P-L3: đoán đúng cá lóc sau fight trên các cú cá lóc của B2-1. P-L2: chỉ phần B2-2, từ cú cá lóc thứ 7 của phần, chỉ người có ≥ 10 cú cá lóc trong phần; dính = `LANDED`, `LINE_BREAK`, `HOOK_LOST` (không tính `ABANDONED`).

Không có dữ liệu.

Ngưỡng CL mục 8: P-L1 chênh không thấp hơn −10 điểm (trung vị); P-L2 giật sớm ≤ 35 % và dính ≥ 50 % (gộp); P-L3 ≥ 80 %. P-L1 có thể bị đánh giá lạc quan vì người chơi đã câu ba loài ở B3 giữa hai lần đo (gói mục 0).

## Cá lóc: giật lúc nào (`snakehead`)

Mỗi phần có cú cá lóc một dòng. Chỉ xếp loại cú cắn ở câu phao (lao phao, chìm, nổi lại); cú cắn ở câu đáy đếm riêng, không xếp. Nổi lại → giật: giật trừ lúc phao nổi lại (đầu cửa sổ), theo giờ server; bộ ghi lượt câu đo `surfaceToStrikeMs` theo tiếng "lóc" ở client.

Không có dữ liệu.

## T12d (B2-3)

Lượt ném trong buổi dusk, night, phao rơi ở vùng reed_edge. Kịch bản CL phần 3 định nghĩa mép sậy bằng chỗ đứng (cung 200–219° quanh tâm hồ (0; 60)); báo cáo lọc theo vùng phao rơi, nên lượt đứng đúng cung mà phao rơi ra ngoài vùng bị bỏ (cột "Bỏ: phao ngoài vùng"). Lọc thêm theo chỗ đứng: `-t12d-arc=200,219`. Bỏ lượt kết thúc vì giật khi không có cắn. Thu cần không cắn: `RETRIEVED` không có cắn và không giật; thời gian tính từ lúc phao chạm nước. Chỉ quan sát, không có ngưỡng.

Không có dữ liệu.

## Theo buổi và thời tiết (TL-DN)

Một dòng mỗi phần × buổi × thời tiết. Các dòng Q2 gộp mọi người, chỉ các phần B3-A, B3-B, B3-D (DN 6.2), kèm chênh so với day / clear. Cường độ là trung bình của các lượt.

| Người | Phần | Buổi | Thời tiết | Cường độ | Lượt ném | Giật | Trúng | Hụt sớm | Hụt muộn | Mồi bị rỉa | TL-DN | Chênh so với day / clear | Lên bờ |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| P1 | A | day | clear | 0,00 | 3 | 2 | 1 | 1 | 0 | 1 | 50 % (1/2) ít dữ liệu | — | tilapia 1 |
| P1 | A | dusk | rain | 0,80 | 1 | 0 | 0 | 0 | 0 | 0 | — | — | — |

Ngưỡng DN Q2: đêm và mưa chênh ≤ 10 điểm so với ngày quang.

## Đông người: chuỗi chờ (B4-G1, CROWD)

Chuỗi chờ như định nghĩa ở trên. Quá 180 s / tổng: chuỗi xong dài hơn 180 s, cộng chuỗi dở đã dài hơn 180 s, trên tổng chuỗi xong cộng các chuỗi dở đó (chuỗi dở ngắn hơn chưa biết kết cục, không tính); đây là số chính, đúng định nghĩa của bài đo. Đứng: trung vị vị trí lúc ném. Người điều phối ghi ai ngồi giữa (gói G1 bước 2). Ngưỡng: ghế giữa quá 180 s ≤ 12 %.

Bài đo cho bot ném lại ngay; người thật có lúc để phao trên bờ. Không phao: tổng thời gian trong các chuỗi từ lúc thu dây tới lúc phao sau chạm nước. Chuỗi có khoảng > 30 s: số chuỗi có ít nhất một khoảng không phao dài hơn 30 s (`-crowd-gap-s`, giả định). Các chuỗi này dài ra vì người chơi, không vì cá; đọc số chính cùng hai cột này.

Không có dữ liệu.

## Theo mồi

Cá cắn gồm cả cú mất mồi và giật trượt (loài của cú cắn).

| Người | Phần | Cấu hình | Mồi | Lượt ném | Cá cắn | Cắn theo loài | Lên bờ theo loài |
|---|---|---|---|---|---|---|---|
| P1 | A | K1 | basic_bait | 4 | 3 | tilapia 1, common_carp 1, grass_carp 1 | tilapia 1 |

## Phần C của DN (B3-C): nói "cá", nguồn phụ

**Nguồn chính của Q5 là bộ đánh dấu DN 4.5 (`__dnmarks`, phím Insert, cùng đồng hồ với trang).** Bảng này chỉ là ước lượng phụ: dấu `f` gõ ở terminal chậm hơn lời người chơi, còn vòng nhỏ chỉ hiện 1,25 s. Mỗi dấu `f` được lùi 0,0 s (`-mark-lag-s`). Vòng nhỏ = lăn tăn trong 1,25 s trước đó, hoặc cá quẫy mạnh (cường độ ≥ 0,85) trong 0,9 s; vòng rộng = cá quẫy trong 2,8 s; bọt hiện 2,7 s (thời gian hiện theo `signField.ts`).

| Người | Phần | Số lần nói "cá" | Lúc đó có vòng nhỏ | Chỉ có vòng rộng | Chỉ có bọt | Không có dấu hiệu nào | Giây có dấu hiệu / thời lượng phần |
|---|---|---|---|---|---|---|---|
| P2 | C | 5 | 2 | 1 | 1 | 1 | 10 / 100 |

## Ghi chú (dấu `o`, `h`, `n`)

| Người | Phần | Lúc | Buổi / thời tiết | Loại | Nội dung |
|---|---|---|---|---|---|
| P1 | A | +1:20 | day / clear | người chơi nói | phao nhích nhẹ |

## Vị trí theo phút

Vị trí (x; z, mét) và pha câu ở lần ghi đầu tiên (5 s một lần) trong mỗi phút kể từ dấu `p`, theo từng tên phần.

### Phần A

| Phút | Buổi / thời tiết | P1 |
|---|---|---|
| 1 | day / clear | 0,0; -20,0 (FIGHTING) |
| 2 | — | — |
| 3 | day / clear | 0,0; -20,0 (IDLE) |

### Phần C

| Phút | Buổi / thời tiết | P2 | P3 |
|---|---|---|---|
| 1 | dusk / rain 0,8 | 10,0; -20,0 (IDLE) | — |
| 2 | dusk / overcast | 12,0; -19,5 (IDLE) | — |

