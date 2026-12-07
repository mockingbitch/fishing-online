# Feel Prototype (Phase −1)

Prototype bỏ đi để trả lời một câu hỏi: **giằng co với cá bằng chuột và bàn phím trên trình duyệt có vui không?**

Không có server, database, nhân vật hay asset. Mọi âm thanh được tổng hợp bằng Web Audio. Code ở đây không được import vào `apps/` hay `services/`.

## Chạy

```bash
npm install
npm run dev        # mở địa chỉ Vite in ra, mặc định http://localhost:5173
npm test           # test mô hình fight, tín hiệu phao và báo cáo cân bằng
npm run balance    # in bảng kết quả của các kiểu người chơi giả lập
npm run typecheck
npm run build
```

## Điều khiển

| Phím | Tác dụng |
|---|---|
| Chuột trái hoặc Space | Giữ rồi thả để ném; nhấn để giật cần; giữ để thu dây |
| Lăn chuột, W/S hoặc ↑/↓ | Siết và nới hãm (drag) |
| Tab | Bật tắt bảng thống kê phiên chơi |
| C | Chép thống kê dạng JSON vào clipboard |
| B | Bật tắt thử mù (ẩn tên loài và cân nặng) |
| R | Hiện tên loài khi đang thử mù |
| H | Bật tắt gợi ý trên màn hình |
| 1 / 2 / 3 / 0 | Cố định loài: rô phi / chép / trắm cỏ / ngẫu nhiên |
| M | Tắt tiếng |

## Ba loài cá

| Loài | Tín hiệu phao | Khi fight |
|---|---|---|
| Cá rô phi | Phao nhấp nhanh nhiều lần rồi chìm hẳn trong nửa giây | Yếu, giật liên tục, hay lao về phía người câu làm chùng dây; phải thu dây đều tay |
| Cá chép | Chạm nhẹ một hai lần, phao nâng lên nằm ngang rồi bị kéo đi | Những đợt chạy dài kéo dây ra khỏi máy; ngừng thu khi cá chạy |
| Cá trắm cỏ | Phao trôi ngang đều rồi chìm dần | Vào bờ rất ngoan, quẫy mặt nước báo hiệu rồi bùng nổ ở gần bờ; phải nới hãm kịp |

## Luật của mô hình fight

- Lực căng vượt mức hãm thì máy nhả dây. Hãm càng cao, cá càng nhanh mệt nhưng càng dễ đứt dây.
- Thu dây trong lúc cá đang chạy ra làm dây yếu dần (vùng đỏ trên thanh lực căng lan sang trái). Kéo một con cá nặng không chạy thì hãm có thể trượt nhưng dây không mòn; khi đó cần siết hãm.
- Dây chùng quá lâu thì cá sổng lưỡi. Dây chùng trong 1,5 giây đầu sau khi giật không bị tính.
- Cá chỉ mệt khi nó vùng vẫy dưới lực căng; dây chùng thì cá hồi sức.
- Chỉ kéo được cá lên bờ khi nó đã kiệt sức.
- Hết dây trong máy thì hãm không nhả được nữa và dây đứt.

## Cấu trúc

| File | Vai trò |
|---|---|
| `src/config.ts` | Toàn bộ con số cân bằng. Tất cả đang là giả định, chưa qua playtest. |
| `src/sim/fight.ts` | Mô hình fight scalar, hàm thuần, `dt` cố định. Sẽ được chuyển sang Go ở Phase 2. |
| `src/sim/bite.ts` | Kịch bản tín hiệu phao theo loài và cửa sổ giật cần. |
| `src/game.ts` | Luồng phiên chơi và thống kê. Không phụ thuộc Babylon hay DOM. |
| `src/main.ts` | Cảnh Babylon.js, camera zoom phao, camera fight, input. |
| `src/audio.ts`, `src/hud.ts` | Âm thanh tổng hợp và HUD. |

## Tham số debug trên URL

`?look=0` tắt lớp hình ảnh mới, về cảnh grey-box · `?skyrot=90` xoay bầu trời (độ) · `?bot=1` người chơi tự động · `?speed=3` tua nhanh · `?wait=2` thời gian chờ cắn tính bằng giây · `?seed=5` · `?species=common_carp` · `?autostart=1` bỏ màn hình bắt đầu (không có tiếng).

## Lớp hình ảnh (look-dev)

Bật mặc định; nằm riêng trong `src/look.ts` và không đụng tới mô phỏng.

- Ánh sáng từ ảnh HDR, bầu trời từ ảnh toàn cảnh cùng nguồn (Poly Haven `delta_2`, CC0).
- Nước là vật liệu PBR phản chiếu bầu trời, gợn sóng bằng normal map sinh từ code.
- Nền bờ dùng texture quét (Poly Haven `brown_mud_leaves_01`, CC0).
- Tone mapping ACES, bloom, khử răng cưa, bóng đổ từ mặt trời.
- Đồ vật 3D lấy từ `public/assets/index.json` do quy trình asset xuất ra (`tools/assets`, lệnh `publish`).

Thư mục `public/env` nặng khoảng 7 MB và `public/assets` là sản phẩm của quy trình asset; cả hai không được tối ưu cho phát hành.

## Giới hạn đã biết

- Thời gian chờ cắn là 10–25 giây, ngắn hơn mục tiêu 20–60 giây của PLAN.md, để buổi playtest gọn. Chỉnh ở `session.waitS`.
- Chưa có việc gì để làm trong lúc chờ (thả thính, đổi vị trí).
- Không có nhân vật; góc nhìn là qua vai với một cây cần.
- Dây câu vẽ bằng đường parabol, chưa dùng XPBD.
- Người chơi tự động `?bot=1` phản xạ trong một bước mô phỏng. Nó chỉ để kiểm tra luồng chạy, không đại diện cho người thật; báo cáo cân bằng dùng người chơi giả lập có độ trễ 0,3 giây.
- Fight cá rô phi không có quyết định nào ngoài việc giữ thu dây; mức hãm không ảnh hưởng tới kết quả.
- Một vài hằng số về hình dạng tín hiệu phao còn nằm trong `src/sim/bite.ts` thay vì `config.ts`.
- Vân mặt nước trong khung zoom gần như không thấy, nên phao trôi ngang thiếu điểm tham chiếu.
- Gói build khoảng 7 MB vì import nguyên gói Babylon.js. Không tối ưu vì đây là code bỏ đi.
