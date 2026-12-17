# ULTIMATE FISHING JOURNEY
## Product Vision, Game Design & Technical Architecture
**Version:** 1.23  
**Platform:** Browser-based 3D Game  
**Status:** Project Blueprint

---

# 1. Tổng quan dự án

## 1.1. Giới thiệu

**Ultimate Fishing Journey** là game mô phỏng câu cá 3D trực tuyến, tập trung vào trải nghiệm chân thực của một chuyến đi câu.

Người chơi có thể:
- Khám phá các địa điểm câu cá khác nhau.
- Lựa chọn cần câu, máy câu, dây câu, lưỡi câu và mồi.
- Thực hiện các kỹ thuật câu cá khác nhau.
- Quan sát hành vi của cá trong môi trường nước.
- Cảm nhận lực kéo, độ căng dây, độ cong cần và phản ứng của cá.
- Câu cá cùng những người chơi khác.
- Thu thập, lưu trữ và phát triển bộ sưu tập cá.
- Tham gia các hoạt động câu cá cạnh tranh.

Trọng tâm của trò chơi không phải là chiến đấu hay hành động tốc độ cao, mà là **mô phỏng trải nghiệm câu cá có chiều sâu, thư giãn nhưng vẫn có tính kỹ thuật và thử thách**.

## 1.2. Định hướng sản phẩm

| Hạng mục | Định hướng |
|---|---|
| Tên game | Ultimate Fishing Journey |
| Thể loại | 3D Fishing Simulator |
| Nền tảng | Web Browser |
| Thiết bị đầu tiên | Desktop |
| Đồ họa | Realistic-lite |
| Camera | Third-person (MVP), First-person (sau MVP) |
| Thế giới | Hybrid – nhiều khu vực độc lập |
| Multiplayer | Online-first |
| Server | Authoritative Game Server |
| Backend | Go |
| Frontend | React + TypeScript |
| 3D Engine | Babylon.js |
| Physics | Mô hình gameplay scalar trên server (Go) + XPBD hiển thị trên client |

## 1.3. Nguyên tắc thiết kế

1. Gameplay phải có chiều sâu, không chỉ là nhấn nút để bắt cá.
2. Mỗi loài cá có hành vi và phản ứng khác nhau.
3. Thiết bị câu cá ảnh hưởng trực tiếp đến trải nghiệm.
4. Người chơi cần hiểu và kiểm soát lực kéo khi câu.
5. Môi trường nước phải tạo cảm giác sống động.
6. Multiplayer phải có tương tác thực chất.
7. Server chịu trách nhiệm xác nhận các kết quả gameplay quan trọng.
8. Game phải chạy được trên trình duyệt desktop phổ thông, có nhiều mức chất lượng đồ họa.

## 1.4. Định vị

Game trình duyệt không cạnh tranh với các game câu cá cài đặt trên PC về độ sâu mô phỏng và đồ họa. Lợi thế của sản phẩm là:

- Không cần cài đặt, vào chơi bằng một đường link.
- Dễ rủ người khác vào cùng hồ.
- Một chu kỳ câu cá có cảm giác tốt, dù phạm vi nội dung nhỏ.

Mọi quyết định về phạm vi phải ưu tiên các lợi thế này trước độ chân thực.

---

# 2. Game Design Document (GDD)

## 2.1. Core Gameplay Loop

Vòng lặp gameplay chính:

1. Chọn địa điểm câu.
2. Chuẩn bị thiết bị.
3. Chọn kỹ thuật câu.
4. Chọn mồi và vị trí câu.
5. Ném cần.
6. Chờ cá tiếp cận mồi.
7. Quan sát tín hiệu cá ăn mồi.
8. Giật cần đúng thời điểm.
9. Điều khiển lực kéo và thu dây.
10. Làm cá kiệt sức.
11. Đưa cá lên bờ.
12. Xác nhận kết quả và lưu thành tích.

Điểm quan trọng nhất là quá trình từ lúc cá ăn mồi đến khi đưa cá lên bờ phải tạo cảm giác khác biệt theo từng loài cá.

## 2.2. Các khu vực câu cá

Thế giới game được tổ chức theo nhiều khu vực độc lập, có thể mở rộng dần.

| Khu vực | Đặc điểm | Gameplay |
|---|---|---|
| Hồ tự nhiên | Nước tương đối tĩnh, nhiều vùng sâu | Câu phao, câu đáy |
| Suối | Dòng chảy mạnh, địa hình hẹp | Câu kỹ thuật |
| Sông | Dòng chảy thay đổi, nhiều vùng nước | Câu đáy, câu phao |
| Hồ dịch vụ | Có quản lý loài cá và mật độ cá | Câu giải trí, thi đấu |
| Khu thi đấu | Luật chơi và thời gian giới hạn | Competitive Fishing |
| Biển | Sóng, dòng chảy và loài cá biển | Sea Fishing |

Không triển khai tất cả khu vực ngay từ đầu. MVP chỉ cần một hồ nước ngọt.

Sức chứa người chơi được cấu hình theo từng khu vực, không hardcode. Hồ dịch vụ là khu vực đông người nhất: tối đa 24 người/hồ. Hồ dịch vụ cần đủ 24 vị trí câu (chòi/ô câu).

## 2.3. Camera

MVP dùng Third-person làm camera chính, kèm hai camera hỗ trợ là camera zoom phao và camera fight. First-person bổ sung sau MVP.

### First-person (sau MVP)

- Góc nhìn từ nhân vật.
- Quan sát cần câu và phao.
- Tập trung vào cảm giác trực tiếp khi câu.
- Có thể zoom hoặc điều chỉnh góc nhìn.

### Third-person (MVP)

- Quan sát toàn bộ nhân vật.
- Nhìn thấy tư thế cầm cần.
- Quan sát hoạt ảnh ném cần và kéo cá.
- Phù hợp với multiplayer và khám phá.

### Camera zoom phao (MVP)

- Phao ở khoảng cách ném 20–30 m chỉ còn vài pixel trên màn hình, nên cần một góc nhìn phóng to vào phao.
- Tự bật khi đang chờ cá, người chơi có thể tắt.
- Là camera chính để đọc tín hiệu ăn mồi.

### Camera fight (MVP)

- Bật khi cá mắc câu.
- Khung hình giữ được cả cần câu, dây câu và vị trí cá.
- Cho thấy rõ độ cong cần và hướng cá chạy.

Sau MVP, người chơi có thể chuyển đổi giữa First-person và Third-person trong quá trình chơi.

## 2.4. Hệ thống thiết bị

### Cần câu

Các thông số:
- Length.
- Power.
- Action.
- Max Line Weight.
- Durability.

### Máy câu

Các thông số:
- Gear Ratio.
- Max Drag.
- Retrieve Speed.
- Spool Capacity.
- Durability.

### Dây câu

Các thông số:
- Material.
- Diameter.
- Length.
- Breaking Strength.
- Stretch.
- Visibility.

### Lưỡi câu

Các thông số:
- Hook Size.
- Hook Type.
- Sharpness.
- Strength.

### Mồi câu

Các thông số:
- Bait Type.
- Attractiveness.
- Target Species.
- Scent.
- Durability.
- Degradation Time.

Thiết bị phải ảnh hưởng đến gameplay thực tế, không chỉ là vật phẩm trang trí.

### Chỉ số dùng trong MVP

Danh sách trên là thiết kế đầy đủ. MVP chỉ dùng 5 chỉ số có tác động người chơi cảm nhận được:

| Chỉ số | Tác động |
|---|---|
| Rod Power | Độ cong cần và lực ép lên cá |
| Max Drag | Lực hãm tối đa khi cá kéo |
| Breaking Strength | Ngưỡng đứt dây |
| Hook Size | Loài và cỡ cá mắc câu được |
| Bait Type | Loài cá bị thu hút |

Chỉ thêm một chỉ số khi nó tạo ra khác biệt người chơi nhận thấy được.

## 2.5. Các kỹ thuật câu cá

MVP chỉ triển khai câu phao. Câu đáy bổ sung ở Phase 6 (người dùng duyệt 2026-12-09), vì tín hiệu đầu cần khó đọc trên màn hình và cần bộ chỉ báo riêng: bộ chỉ báo là đầu cần trên cọc gác, chuông ở ngọn và inset đầu cần. Đề xuất đầy đủ: `docs/content/techniques/bottom-fishing.md`.

**Float Fishing – Câu phao (MVP)**
- Có phao nổi trên mặt nước.
- Cá tiếp cận và ăn mồi.
- Phao rung, chìm hoặc di chuyển.
- Người chơi quan sát và giật cần.

**Bottom Fishing – Câu đáy (Phase 6)**
- Mồi nằm dưới đáy hồ; người chơi gác cần lên cọc.
- Cá tiếp cận và ăn mồi theo đúng luật Fish AI của câu phao (không có hệ số theo kỹ thuật).
- Tín hiệu thể hiện qua đầu cần và chuông ở ngọn, không qua dây (dây quá mảnh để đọc và chỉ để vẽ). Mỗi loài một nhịp chuông; cửa sổ giật bằng câu phao của cùng loài.
- Người chơi nghe hoặc nhìn tín hiệu để giật cần. Cái giá: không thấy dấu hiệu báo cá đang tới mồi như inset phao.

Các kỹ thuật khác sẽ bổ sung trong những phiên bản sau.

## 2.6. Nhịp chơi

- Thời gian chờ cá cắn: trung vị 20–45 giây ở các chỗ câu thông thường, cần cân bằng lại qua playtest. Bến xuất phát được phép nhanh hơn (trung vị 12–20 giây) để người mới sớm có cá; nước sâu ít cá được phép chậm hơn, nhưng ít nhất 80% lần ném phải có cá cắn trong 180 giây. Từ Phase 3, thời gian chờ là kết quả của hành vi cá và vị trí ném, không còn là một con số trong dữ liệu.
- Trong lúc chờ, người chơi phải có việc để làm: thả thính, đổi vị trí, đọc dấu hiệu trên mặt nước (bọt tăm, cá quẫy).
- Người chơi mới phải câu được con cá đầu tiên trong vòng 3 phút.

---

# 3. MVP Scope

## 3.1. Mục tiêu MVP

Xây dựng một phiên bản có thể chơi thực tế trên trình duyệt, chứng minh được hệ thống mô phỏng câu cá và multiplayer.

MVP không hướng đến số lượng bản đồ hoặc vật phẩm lớn. Ưu tiên chất lượng trải nghiệm của một chu kỳ câu cá hoàn chỉnh.

## 3.2. Phạm vi MVP

| Thành phần | Số lượng |
|---|---:|
| Bản đồ | 1 hồ nước ngọt |
| Loài cá | 3 |
| Nhân vật | 1 |
| Camera | Third-person + zoom phao + fight |
| Kỹ thuật câu | 1 (câu phao) |
| Người chơi/phòng | Mục tiêu 8 |
| Hệ thống cần câu | Cơ bản |
| Hệ thống máy câu | Cơ bản |
| Hệ thống dây câu | Có mô phỏng |
| Fish AI | Có |
| Multiplayer | Có |
| Persistence | Có |

### Ba loài cá đầu tiên

1. Common Carp – Cá chép.
2. Grass Carp – Cá trắm cỏ.
3. Tilapia – Cá rô phi.

Mỗi loài cần có:
- Trọng lượng và kích thước.
- Tốc độ di chuyển.
- Sức bền.
- Khả năng chống cự.
- Khả năng phát hiện mồi.
- Thói quen ăn mồi.
- Phản ứng khi mắc câu.

Khác biệt giữa các loài không được chỉ nằm ở con số trong file cấu hình. Mỗi loài được thiết kế quanh một kiểu tín hiệu phao và một khoảnh khắc đặc trưng:

| Loài | Tín hiệu phao | Khoảnh khắc đặc trưng |
|---|---|---|
| Cá rô phi | Rỉa nhanh, phao nhấp liên tục | Hay trộm mồi, giật sớm hoặc muộn đều trượt |
| Cá chép | Nâng phao rồi kéo đi | Những đợt chạy dài, kéo dây ra khỏi máy |
| Cá trắm cỏ | Kéo phao đi ngang, đều | Vào bờ ngoan rồi bùng nổ khi tới gần vợt |

Phase 6 thêm loài thứ tư (ngoài phạm vi MVP, mục 16 dòng "Cá lóc (Phase 6)"):

| Loài | Khoảnh khắc đặc trưng | Cảm giác fight |
|---|---|---|
| Cá lóc | Phao mất hút không báo trước; chờ phao nổi lại mới giật (mép sậy, chạng vạng và rạng sáng) | Quẫy mặt nước liên hồi kể cả khi còn xa, có pha lao về phía người câu; trận ngắn |

## 3.3. MVP Acceptance Criteria

MVP được xem là đạt yêu cầu khi:

- Người chơi có thể đăng nhập.
- Hai phiên trình duyệt khác nhau có thể vào cùng một hồ.
- Người chơi nhìn thấy nhân vật của người chơi khác.
- Người chơi có thể di chuyển.
- Người chơi có thể ném cần.
- Dây câu được mô phỏng.
- Cá có thể phát hiện và tiếp cận mồi.
- Phao có tín hiệu khi cá ăn.
- Người chơi có thể giật cần.
- Cá phản kháng khi mắc câu.
- Người chơi có thể điều khiển lực kéo và thu dây.
- Cá có thể thoát hoặc được đưa lên bờ.
- Server xác nhận kết quả bắt cá.
- Kết quả được lưu vào database.

Tiêu chí về trải nghiệm, đo bằng playtest:

- Người chơi thử phân biệt được ba loài cá chỉ qua tín hiệu phao và cảm giác kéo.
- Người chơi mới câu được con cá đầu tiên trong vòng 3 phút.
- Đa số người chơi thử muốn câu tiếp sau con cá đầu tiên.

---

# 4. Core Fishing Simulation

Đây là thành phần quan trọng nhất của sản phẩm.

Không nên biến câu cá thành một hệ thống animation đơn thuần. Các chuyển động phải được dẫn dắt bởi trạng thái mô phỏng.

## 4.1. Fishing State Machine

Luồng trạng thái:

```text
IDLE
  |
  v
PREPARING
  |
  v
CASTING
  |
  v
WAITING_FOR_BITE
  |
  v
FISH_APPROACHING
  |
  v
BITE
  |
  v
HOOKING
  |
  v
FIGHTING
  |
  v
EXHAUSTED
  |
  v
LANDING
  |
  v
CAUGHT
```

Các nhánh phụ:

```text
WAITING_FOR_BITE -> RETRIEVING
BITE -> MISSED_HOOK
HOOKING -> HOOK_FAILED
FIGHTING -> LINE_BREAK
FIGHTING -> HOOK_LOST
FIGHTING -> FISH_ESCAPED
LANDING -> CATCH_FAILED
```

## 4.2. Fishing Line Physics

Dây câu là một trong những yếu tố tạo nên cảm giác chân thực.

Dây câu có hai lớp tách biệt:

- **Lớp gameplay (server, Go):** mô hình scalar gồm lực căng, chiều dài dây đã nhả, độ giãn và ngưỡng đứt. Đây là nguồn duy nhất quyết định kết quả.
- **Lớp hiển thị (client):** mô hình PBD/XPBD (Position-Based Dynamics / Extended Position-Based Dynamics) để vẽ hình dạng dây. Lớp này nhận lực căng từ server và không được dùng constraint của XPBD để tính ngược lại lực căng.

Phần dưới đây mô tả lớp hiển thị.

Dây câu được mô hình hóa thành chuỗi các segment:

```text
Rod Tip
   |
 Segment 1
   |
 Segment 2
   |
 Segment 3
   |
   ...
   |
 Hook
   |
  Fish
```

Mỗi segment có:
- Position.
- Previous Position.
- Mass.
- Length.
- Constraint.

Các yếu tố mô phỏng:

- Rope Length.
- Rope Tension.
- Stretch.
- Breaking Strength.
- Collision.
- Water Resistance.
- Rod Tip Movement.

### Yêu cầu

- Dây không được xuyên qua địa hình.
- Dây có độ võng khi chùng.
- Dây căng khi cá kéo.
- Dây có thể đứt khi vượt giới hạn.
- Độ căng phải tác động đến cần câu và cá.

Việc đứt dây và tác động của độ căng lên cá do mô hình scalar trên server quyết định; client chỉ thể hiện lại. Client không gửi vị trí các segment lên server.

## 4.3. Rod Physics

Không cần mô phỏng vật liệu cần câu quá phức tạp trong MVP.

Có thể dùng mô hình độ cong dựa trên lực:

```text
Rod Bend = f(
    Line Tension,
    Rod Power,
    Rod Action,
    Rod Length
)
```

Khi lực kéo tăng:
- Đầu cần cong nhiều hơn.
- Độ cong thay đổi theo hướng lực.
- Có giới hạn biến dạng.
- Có thể gãy nếu vượt giới hạn thiết kế.

Hình ảnh cần câu được cập nhật dựa trên kết quả mô phỏng.

## 4.4. Reel Mechanics

Các thông số:

- Gear Ratio.
- Max Drag.
- Retrieve Speed.
- Spool Radius.
- Line Capacity.
- Current Spool Length.

Lực hãm của máy câu ảnh hưởng trực tiếp đến:
- Lực cá kéo.
- Tốc độ nhả dây.
- Nguy cơ đứt dây.
- Khả năng làm cá kiệt sức.

## 4.5. Fish Fighting System

Cá không nên chỉ chạy theo một đường chuyển động ngẫu nhiên.

Các hành vi:

- Swim Away.
- Dive.
- Turn Left.
- Turn Right.
- Rush.
- Change Direction.
- Resist.
- Rest.
- Exhaust.

Lực chống cự phụ thuộc vào:

```text
Fish Force = f(
    Species,
    Weight,
    Stamina,
    Fear,
    Direction,
    Depth,
    Water Resistance
)
```

Mỗi loài cá phải có profile riêng.

Ví dụ:
- Cá chép có thể tạo các đợt kéo mạnh.
- Cá trắm cỏ có thể sử dụng sức bền và các pha di chuyển dài.
- Cá rô phi có thể chống cự ngắn hơn nhưng thay đổi hướng liên tục.

Các giá trị cụ thể cần được cân bằng bằng playtest, không cố định theo một mô hình vật lý duy nhất.

### Kênh phản hồi cho người chơi

Trình duyệt không có rung phản hồi lực, nên cảm giác kéo phải truyền qua hình ảnh và âm thanh:

- Âm thanh: tiếng drag rít khi cá kéo dây, tiếng nước, tiếng giật cần. Âm thanh là hạng mục bắt buộc của Phase 2, không phải phần trang trí làm sau.
- Độ cong cần.
- Thanh lực căng trên HUD.
- Rung nhẹ camera khi lực căng gần ngưỡng đứt.

## 4.6. Bite Detection

Cá không được tự động cắn mồi ngay khi người chơi ném cần.

Quá trình:

1. Cá phát hiện mồi.
2. Cá kiểm tra mức độ hấp dẫn.
3. Cá tiến lại gần.
4. Cá kiểm tra mồi.
5. Cá quyết định ăn hoặc bỏ đi.
6. Phát sinh Bite Event.
7. Cập nhật tín hiệu phao hoặc đầu cần.

Các yếu tố ảnh hưởng:
- Loài cá.
- Loại mồi.
- Vị trí mồi.
- Thời gian.
- Mật độ cá.
- Môi trường.
- Độ hấp dẫn của mồi.

---

# 5. Fish AI

## 5.1. Kiến trúc

Sử dụng Finite State Machine kết hợp Steering Behaviors.

Các trạng thái chính:

```text
ROAMING
  |
  v
SEARCHING_FOOD
  |
  v
APPROACHING_BAIT
  |
  v
INSPECTING_BAIT
  |
  v
FEEDING
  |
  v
HOOKED
  |
  v
FIGHTING
  |
  v
EXHAUSTED
  |
  v
LANDED
```

Có thể chuyển sang trạng thái khác khi cá phát hiện nguy hiểm hoặc mất hứng thú với mồi.

## 5.2. AI theo khoảng cách

Fish AI chạy trên server (Go). Không mô phỏng từng con cá trong cả hồ.

Sử dụng hai cấp độ:

| Level | Phạm vi | Mô phỏng |
|---|---|---|
| Vùng | Toàn hồ | Mật độ cá theo vùng và theo loài, không có cá thể |
| Cá thể | Gần mồi hoặc đang mắc câu | FSM + Steering đầy đủ, và Fishing Simulation khi mắc câu |

Server sinh một cá thể từ mật độ của vùng khi có mồi ở gần, và hủy cá thể khi nó bỏ đi.

Chỉ bổ sung thêm cấp độ khi benchmark cho thấy cần.

## 5.3. Fish Configuration

Dữ liệu cá nên được cấu hình riêng, không hardcode trong gameplay.

Ví dụ:

```json
{
  "id": "common_carp",
  "name": "Common Carp",
  "movement": {
    "cruiseSpeed": 1.2,
    "burstSpeed": 3.5,
    "turnSpeed": 1.8
  },
  "combat": {
    "strength": 0.7,
    "stamina": 0.8,
    "aggression": 0.5,
    "escapeChance": 0.2
  },
  "feeding": {
    "foodInterest": 0.8,
    "baitSensitivity": 0.7
  }
}
```

Các giá trị trên chỉ là dữ liệu minh họa, cần được cân bằng qua thử nghiệm.

---

# 6. Water & Environment Simulation

## 6.1. Water Rendering

Sử dụng shader để tạo hiệu ứng nước.

Các thành phần:

- Water Surface.
- Normal Maps.
- Fresnel.
- Reflection.
- Refraction.
- Wave Animation.
- Ripple.
- Splash.
- Underwater Fog.

## 6.2. Water Behavior

Mỗi khu vực có cấu hình môi trường riêng:

- Water Depth.
- Water Current.
- Water Temperature.
- Water Clarity.
- Wave Strength.
- Visibility.
- Bottom Terrain.

Môi trường phải ảnh hưởng đến hành vi cá và gameplay.

## 6.3. Weather & Time

**Phase 6 (2026-12-03):** ngày/đêm và thời tiết theo `docs/content/world/day-night-weather.md` (v2.1) và `docs/design/phase-6-day-night-weather.md`. Ngày 40 phút dùng chung, cá đổi chỗ theo buổi, thời tiết v1 chỉ để nhìn và nghe.


Các phiên bản sau có thể bổ sung:

- Day/Night Cycle.
- Sunny.
- Cloudy.
- Rain.
- Wind.
- Fog.
- Seasonal Changes.

Không cần triển khai toàn bộ hệ thống thời tiết trong MVP.

---

# 7. Multiplayer Architecture

## 7.1. Nguyên tắc

Game sử dụng mô hình **Server Authoritative**.

Client chịu trách nhiệm:
- Rendering.
- Input.
- Camera.
- Animation.
- Local Prediction (chỉ cho di chuyển nhân vật).
- Interpolation.
- Hiệu ứng hình ảnh.
- XPBD dây câu (chỉ để hiển thị).

Server chịu trách nhiệm:
- Player State.
- Session State.
- Fishing State.
- Fishing Simulation (lực căng, drag, stamina cá, chiều dài dây).
- Fish State.
- Fish AI.
- Bite Validation.
- Hook Validation.
- Catch Validation.
- Inventory.
- Economy.
- Persistence.

Simulation gameplay chỉ được viết một lần, bằng Go, trên server. Client không có bản simulation thứ hai và không dự đoán trước kết quả câu cá; nó nội suy trạng thái nhận từ server. Câu cá là gameplay nhịp chậm nên độ trễ 50–100 ms trên thanh lực căng chấp nhận được.

Không được tin tưởng dữ liệu kết quả gameplay gửi từ client.

Ví dụ, client không được tự quyết định:
- Loài cá bắt được.
- Trọng lượng cá.
- Kết quả bắt cá.
- Vật phẩm nhận được.
- Số tiền nhận được.

## 7.2. Network Protocol

Sử dụng:

- WebSocket cho kết nối realtime.
- Protocol Buffers cho binary messages.

Lý do chính để dùng Protocol Buffers là có một hợp đồng kiểu dữ liệu chung giữa Go và TypeScript, không phải tiết kiệm băng thông.

Các message chính:

```text
Client -> Server

PlayerMove
CastRequest
ReelInput
RodInput
ChangeCamera
JoinSession
LeaveSession

Server -> Client

PlayerState
FishState
BiteEvent
FishingState
CatchResult
SessionEvent
PlayerJoined
PlayerLeft
```

Từ Phase 4, protocol là V2 (chi tiết ở `docs/design/phase-4-multiplayer.md`):
- `JoinSession` không còn chở tên; tên hiển thị lấy từ tài khoản. Có cờ `no_takeover` cho kết nối lại tự động.
- `ReelInput` theo hợp đồng lease: máy chỉ quay khi server đang nhận `PlayerMove` của người chơi đó.
- `FishingResult` có thêm `OUTCOME_ABANDONED`, dùng khi người chơi rời hoặc vắng quá thời gian giữ chỗ trong lúc cá đang mắc câu.
- `JoinRejected` có thêm `REASON_ALREADY_PLAYING`.
- Mã đóng kết nối mới: 4004 (bị thay bởi kết nối khác của cùng tài khoản), 4005 (đã đăng xuất), 4006 (hết thời gian giữ chỗ).
- Phase 6 (chỉ thêm field, vẫn V2): `Welcome` mang `WorldClock` (pha ngày tính bằng tick, không có số âm) và `WeatherState`; message `WorldClock` khi server hiệu chỉnh đồng hồ và `WeatherChanged` khi thời tiết đổi. Không gửi tên buổi hay dự báo. Câu đáy: enum `FishingMethod`, `CastRequest.method` (ý định; UNSPECIFIED đọc là phao), `FishingState.method` và `FishingState.tip_dy` (tư thế ngọn cần của tick hiện tại, chỉ khi BITING và câu đáy), lý do từ chối `REASON_METHOD_NOT_ALLOWED`. Mồi theo loài (thăm dò): `CastRequest.bait_id` (trường 4, ý định; rỗng là mồi đầu tiên của khu vực; chỉ bản dev gửi giá trị) và lý do từ chối `REASON_BAIT_NOT_ALLOWED`. Cá lóc: `FishingResult.missed_species_id` (trường 8), chỉ cho MISS_EARLY/MISS_LATE và chỉ trong bản gửi chủ phao.
- Phase 7: **V3**. `JoinSession.game_data_sha256` (trường 5, bắt buộc): hash sha256 của 5 file game-data mà client nhúng lúc build; server so với hash của dữ liệu nó nạp và từ chối bằng `REASON_GAME_DATA_MISMATCH` (6) khi lệch hoặc rỗng. Thứ tự kiểm: phiên bản, hash, khu vực, đều trước khi động tới chỗ của tài khoản. Client V2 cũ nhận `REASON_PROTOCOL_VERSION`. Hash giữ client trung thực nhất quán với server, không phải biện pháp chống gian lận. Đổi luật dùng chung mà client cũng chạy (di chuyển, hình học, chuông) phải tăng phiên bản protocol, khóa bằng `packages/game-data/rules.lock.json`. Thiết kế: `docs/design/phase-7-game-data-version.md`.

## 7.3. Tick Rate

Mục tiêu ban đầu:

| Thành phần | Tần suất mục tiêu |
|---|---:|
| Game Server Tick | 30 Hz |
| Player State | Theo nhu cầu |
| Fish State | Chỉ cá thể gần mồi hoặc đang mắc câu |
| Critical Events | Event-driven |
| Client Rendering | 60 FPS mục tiêu |

Các con số này là mục tiêu thiết kế, cần benchmark để xác định cấu hình thực tế.

## 7.4. Multiplayer Session

MVP:
- Một hồ nước.
- Một phòng tối đa mục tiêu 8 người.
- Người chơi có thể nhìn thấy nhau.
- Đồng bộ vị trí và trạng thái.
- Hiển thị hoạt động câu cá.
- Đồng bộ các sự kiện bắt cá quan trọng.
- Nghiệm thu MVP với 2 người chơi; 8 người là mục tiêu sức chứa, không phải điều kiện nghiệm thu.
- MVP không làm tính năng xã hội (chat, bạn bè, câu lạc bộ).

Không cần xây dựng matchmaking phức tạp ngay từ đầu.

Sau MVP – Hồ dịch vụ:
- Tối đa 24 người/hồ.
- Sức chứa là tham số cấu hình của khu vực (`maxPlayers`), server từ chối JoinSession khi hồ đầy.
- Server tick và FPS client phải đạt mục tiêu ở mục 11.1 với đủ 24 người.
- Ở quy mô này cần giảm tần suất cập nhật và giảm chi tiết dây câu, animation của người chơi ở xa.

---

# 8. Technical Architecture

## 8.1. Công nghệ chính

### Frontend

| Công nghệ | Vai trò |
|---|---|
| React | UI Framework |
| TypeScript | Programming Language |
| Vite | Build Tool |
| Babylon.js | 3D Engine |
| WebGL2 | Rendering chính |
| WebGPU | Bổ sung ở Phase 7 |
| Custom XPBD | Hiển thị dây câu (không authoritative) |
| Protobuf | Network Protocol |

### Backend

| Công nghệ | Vai trò |
|---|---|
| Go | Backend Language, Fishing Simulation, Fish AI |
| WebSocket | Realtime Communication |
| PostgreSQL | Primary Database |
| Redis | Sau MVP, khi chạy nhiều instance server |
| Protocol Buffers | Binary Protocol |

### Infrastructure

MVP:
- Docker.
- Docker Compose.
- CI (lint, test, build).
- Logging.

Sau MVP, khi chuẩn bị phát hành:
- Nginx hoặc reverse proxy tương đương.
- CDN.
- S3-compatible Object Storage.
- CD.
- Monitoring.

Không dùng physics engine đa dụng (Rapier, Havok) trong MVP. Nhân vật di chuyển trên bờ bằng truy vấn heightmap và vài collider đơn giản.

## 8.2. Vì sao chọn Babylon.js?

Các lựa chọn đã xem xét:

| Engine | Ưu điểm | Nhược điểm |
|---|---|---|
| Babylon.js | Nhiều tính năng game engine, hỗ trợ WebGPU/WebGL | Cần làm quen hệ sinh thái |
| Three.js | Linh hoạt, hệ sinh thái lớn | Phải tự xây nhiều thành phần game |
| PlayCanvas | Có editor và workflow tốt | Phụ thuộc nhiều hơn vào workflow của nền tảng |

**Lựa chọn đề xuất: Babylon.js + TypeScript.**

Lý do:
- Phù hợp với game 3D chạy trên trình duyệt.
- Có scene, camera, material, animation.
- Hỗ trợ WebGPU và WebGL.
- Có tích hợp các công cụ phục vụ phát triển game.
- Phù hợp với định hướng phát triển lâu dài.

## 8.3. System Overview

```text
                    WEB CLIENT
              React + TypeScript
                       |
                  Babylon.js
                       |
          +------------+------------+
          |                         |
      Game Logic                UI Layer
          |                         |
          +------------+------------+
                       |
                 WebSocket
                       |
                 GO BACKEND
                       |
          +------------+------------+
          |            |            |
       API Server  Game Server  Session
          |            |            |
          +------------+------------+
                       |
             +---------+---------+
             |                   |
        PostgreSQL             Redis
```

Trong MVP, API Server, Game Server và Session là các module trong cùng một process Go. Presence và session nằm trong bộ nhớ của process đó; Redis chưa được dùng.

## 8.4. Backend Architecture

Đề xuất bắt đầu với Modular Monolith thay vì microservices ngay lập tức.

Các module:

```text
Auth
Player
Profile
Inventory
Equipment
Fishing
Fish
World
Session
Matchmaking
Economy
Tournament
Social
```

Game Server có thể được triển khai thành process riêng khi cần, nhưng vẫn chia sẻ các package và domain logic.

Không nên chia quá nhiều service khi gameplay chưa được kiểm chứng.

Danh sách trên là tầm nhìn dài hạn. MVP chỉ có các module: Auth, Session, Fishing, Fish, World và lớp lưu trữ.

---

# 9. Database Design

## 9.1. Các nhóm dữ liệu

### User & Player

```text
users
player_profiles
player_statistics
player_settings
```

### Equipment & Inventory

```text
items
item_definitions
player_inventory
player_equipment
equipment_definitions
```

### Fishing

```text
fishing_sessions
fishing_records
fishing_gear_snapshots
catch_records
```

### Fish

```text
fish_species
fish_spawn_zones
fish_population
fish_records
```

### World

```text
worlds
world_zones
fishing_spots
environment_configs
```

### Multiplayer

```text
game_sessions
session_players
session_events
```

### Economy

```text
wallets
wallet_transactions
marketplace_listings
```

Các nhóm trên là thiết kế dài hạn. MVP chỉ triển khai ba bảng: `users`, `game_sessions` và `catch_records`. Từ Phase 7 (migration 0003), `game_sessions.game_data_sha256` ghi hash game-data của lần chạy phòng; dòng trước đó để NULL. Đăng nhập không có bảng phiên: phiên là cookie ký HMAC, thu hồi bằng cột `users.session_epoch`. Dữ liệu loài cá, thiết bị và môi trường nằm trong file cấu hình, chưa đưa vào database.

## 9.2. Catch Record

Một bản ghi bắt cá nên lưu:

```text
id
player_id
session_id
catch_id          -- server sinh lúc cá lên bờ, UNIQUE, chống ghi trùng
fish_species_id
weight_g          -- gram, số nguyên
bait_id
rod_id
reel_id
line_id
hook_id
fishing_method    -- lấy từ methods của khu vực trong zones.json
location_id
caught_at
validation_status -- chỉ có 'validated' (kết quả do simulation của server sinh ra)
```

Không lưu chiều dài: dữ liệu loài chỉ có cân nặng, nên chiều dài chỉ là hàm của cân nặng. Nếu sổ cá cần hiển thị chiều dài thì tính lúc đọc từ hệ số theo loài trong game-data (phải qua `/content-design`). Kết quả bỏ cuộc (`OUTCOME_ABANDONED`) không được ghi.

Server phải xác thực kết quả trước khi ghi nhận thành tích.

---

# 10. Client Architecture

## 10.1. Nguyên tắc

Tách biệt các phần:

- Rendering.
- Gameplay.
- Simulation.
- Network.
- UI.
- Assets.
- Configuration.

Không để React quản lý trực tiếp từng frame của game loop.

Babylon.js nên quản lý vòng đời scene và rendering; React quản lý menu, inventory, HUD và các giao diện khác.

Các phần tử HUD thay đổi mỗi frame, như thanh lực căng, được cập nhật trực tiếp qua DOM ref hoặc Babylon GUI, không đi qua React state.

## 10.2. Game Loop

Sử dụng Fixed Timestep cho simulation:

```text
Input
  |
  v
Game Update
  |
  v
Physics Update
  |
  v
Fishing Simulation
  |
  v
Fish AI
  |
  v
Network Update
  |
  v
Render
```

Rendering và simulation cần được tách biệt để đảm bảo tính ổn định khi FPS thay đổi.

Trên client, hai bước "Fishing Simulation" và "Fish AI" chỉ gồm nội suy trạng thái từ server và XPBD hiển thị dây câu. Simulation authoritative chạy trong vòng tick của server.

## 10.3. Asset Pipeline

Sử dụng:

- GLB/glTF cho model.
- KTX2/Basis cho texture.
- Draco hoặc Meshopt để tối ưu geometry.
- LOD cho model.
- Texture atlasing khi phù hợp.
- Instancing cho các đối tượng lặp lại.

Không tải toàn bộ tài nguyên thế giới cùng lúc.

---

# 11. Performance & Optimization

## 11.1. Performance Targets

| Hạng mục | Mục tiêu |
|---|---|
| Desktop FPS | 60 FPS |
| Laptop phổ thông | 30–60 FPS |
| Server Tick | 30 Hz mục tiêu |
| Multiplayer MVP | 8 người/phòng |
| Hồ dịch vụ (sau MVP) | 24 người/hồ |
| Bootstrap Assets | Mục tiêu dưới 15 MB |

Các con số là mục tiêu ban đầu, không phải cam kết trên mọi thiết bị hoặc mạng.

## 11.2. Rendering Optimization

- Frustum Culling.
- Occlusion Culling.
- LOD.
- Instancing.
- Texture Compression.
- Shadow Quality Levels.
- Dynamic Resolution.
- Asset Streaming.

## 11.3. Network Optimization

- Binary Protocol.
- Delta Compression (sau MVP).
- Interest Management (sau MVP, cần cho hồ dịch vụ 24 người).
- State Interpolation.
- Client Prediction.
- Event-driven Updates.
- Không gửi dữ liệu không cần thiết.
- Giảm tần suất cập nhật đối tượng ở xa.

## 11.4. Progressive Rendering

WebGL2 là nền rendering chính; mọi shader và hiệu ứng phải chạy đúng trên WebGL2 trước.

WebGPU được bổ sung ở Phase 7 như một tùy chọn nâng cao, vì cảnh hồ ít draw call nên lợi ích không lớn so với chi phí kiểm thử hai backend.

Không được bắt buộc người chơi phải sử dụng WebGPU.

---

# 12. Anti-cheat & Game Integrity

Đây là thành phần quan trọng vì game có thể có kinh tế, bảng xếp hạng và giải đấu.

## 12.1. Nguyên tắc

Client chỉ gửi input và ý định hành động.

Server xác thực và quyết định kết quả.

Ví dụ:

```text
Client:
CastRequest(position, direction, power)

Server:
- Validate player state
- Validate equipment
- Validate cast range
- Validate fishing location
- Calculate cast result
- Update fishing session
- Broadcast event
```

## 12.2. Các dữ liệu phải authoritative

- Vị trí gameplay quan trọng.
- Trạng thái cần câu.
- Trạng thái dây câu.
- Cá đang mắc câu.
- Thời điểm ăn mồi.
- Kết quả giật cần.
- Kết quả bắt cá.
- Trọng lượng cá.
- Giờ trong ngày và thời tiết (từ Phase 6: server giữ đồng hồ và lịch thời tiết, client chỉ hiển thị).
- Inventory.
- Economy.

## 12.3. Các biện pháp bảo vệ

- Input validation.
- Rate limiting.
- Server-side simulation.
- Replay detection.
- Session validation.
- Inventory transaction validation.
- Audit logs.
- Catch anomaly detection.

Không nên để client gửi trực tiếp `fish_weight`, `catch_success` hoặc các trường kết quả tương tự.

## 12.4. Bot

Server authoritative chặn được việc giả kết quả nhưng không chặn được bot, vì bot chỉ gửi input hợp lệ. Câu cá là thể loại dễ tự động hóa: chỉ cần phản xạ theo tín hiệu ăn mồi.

MVP chưa xử lý vấn đề này. Phải có biện pháp chống bot trước khi mở economy, bảng xếp hạng hoặc giải đấu.

---

# 13. Project Structure

Đề xuất Monorepo:

```text
ultimate-fishing-journey/
│
├── CLAUDE.md
│
├── apps/
│   ├── web-game/
│   │   └── src/
│   │       ├── app/
│   │       ├── game/
│   │       │   ├── engine/
│   │       │   ├── world/
│   │       │   ├── player/
│   │       │   ├── camera/
│   │       │   ├── fishing/
│   │       │   ├── fish/
│   │       │   ├── equipment/
│   │       │   ├── environment/
│   │       │   ├── physics/
│   │       │   └── multiplayer/
│   │       ├── ui/
│   │       └── assets/
│   │
│   └── admin/
│
├── services/
│   └── server/
│       ├── cmd/
│       └── internal/
│           ├── auth/
│           ├── session/
│           ├── fishing/
│           ├── fish/
│           ├── world/
│           └── store/
│
├── packages/
│   ├── game-protocol/
│   └── game-data/
│
├── assets/
│   ├── environments/
│   ├── fish/
│   ├── characters/
│   ├── equipment/
│   ├── textures/
│   ├── audio/
│   └── animations/
│
├── infrastructure/
│   ├── docker/
│   ├── deployment/
│   └── monitoring/
│
├── docs/
│   ├── GDD.md
│   ├── ARCHITECTURE.md
│   ├── GAMEPLAY.md
│   ├── FISHING_PHYSICS.md
│   ├── FISH_AI.md
│   ├── MULTIPLAYER.md
│   ├── DATABASE.md
│   ├── API.md
│   └── ROADMAP.md
│
└── docker-compose.yml
```

Ghi chú về cấu trúc:

- Backend là một service Go duy nhất. Fishing Simulation và Fish AI nằm trong `services/server/internal/fishing` và `fish`, không có bản TypeScript.
- `game-protocol` chứa file `.proto` và code sinh ra cho cả Go lẫn TypeScript.
- `game-data` chứa file cấu hình cá, thiết bị và môi trường, dùng chung cho server và client.
- `apps/admin` chưa tạo trong MVP.
- `prototypes/feel/` chứa prototype bỏ đi của Phase −1; không được import vào `apps/` hay `services/`.
- `docs/content/` chứa đề xuất nội dung và `backlog.md`; `docs/playtests/` chứa kịch bản và báo cáo playtest.
- Chỉ tách thêm service hoặc package khi có nhu cầu thực tế.

---

# 14. Claude Code Development Workflow

## 14.1. Vai trò Agent

Có thể tổ chức công việc theo các vai trò:

| Agent | Trách nhiệm |
|---|---|
| Game Architect | Thiết kế interface, giữ bất biến kiến trúc (chỉ đọc) |
| Adversarial Reviewer | Phản biện độc lập code, thiết kế, nội dung (chỉ đọc) |
| Game Designer | Nội dung game: loài cá, thiết bị, khu vực, chế độ chơi, cân bằng |
| Simulation Engineer | Mô hình câu cá và Fish AI trong Go |
| Server Engineer | Vòng tick, WebSocket, protocol, session, auth, database |
| Web Game Engineer | Babylon.js, camera, XPBD hiển thị, HUD, âm thanh |
| Asset Engineer | Quy trình asset 3D tự động: sinh bằng AI, dọn, tối ưu, render xem trước, kiểm tra |
| QA Engineer | Test, benchmark, kiểm chứng tiêu chí nghiệm thu |

Fish AI gộp vào Simulation Engineer và multiplayer gộp vào Server Engineer, vì cả hai đều chạy trong cùng một service Go.

Không nhất thiết phải chạy tất cả agent cùng lúc. Chỉ phân chia công việc khi các module đã có interface rõ ràng.

## 14.2. Claude Code Project Files

```text
CLAUDE.md
.claude/
├── agents/
│   ├── game-architect.md
│   ├── adversarial-reviewer.md
│   ├── game-designer.md
│   ├── simulation-engineer.md
│   ├── server-engineer.md
│   ├── web-game-engineer.md
│   ├── asset-engineer.md
│   └── qa-engineer.md
│
├── rules/
│   ├── assets.md
│   ├── prototype.md
│   ├── client.md
│   ├── simulation.md
│   ├── server.md
│   ├── protocol.md
│   └── game-data.md
│
└── skills/
    ├── adversarial-review/
    ├── phase-gate/
    ├── content-design/
    ├── decision/
    ├── playtest/
    └── asset-gen/
```

Vai trò của từng lớp:

- `CLAUDE.md`: phase hiện tại, bất biến kiến trúc, quy trình làm việc. Luôn được nạp.
- `rules/`: quy tắc theo đường dẫn, tự nạp khi làm việc với file thuộc khu vực tương ứng.
- `agents/`: các vai trò chuyên môn ở mục 14.1.
- `skills/`: các quy trình gọi bằng lệnh.

| Skill | Mục đích |
|---|---|
| `/adversarial-review` | Công kích độc lập, bảo vệ có bằng chứng, phán quyết |
| `/phase-gate` | Kiểm chứng deliverables và quyết định chuyển phase |
| `/content-design` | Phát triển nội dung game mới thành đề xuất đã qua phản biện |
| `/decision` | Ghi quyết định vào tài liệu này và sửa mọi chỗ liên quan |
| `/playtest` | Chuẩn bị kịch bản và phân tích kết quả playtest |
| `/asset-gen` | Chạy quy trình asset 3D tự động và dựng trang duyệt (từ Phase 1) |

Review đối kháng là bắt buộc khi thay đổi chạm tới mô hình simulation, protocol, schema database, một quyết định ở mục 16, nội dung game mới, hoặc khi qua cổng phase.

## 14.3. Quy tắc phát triển

1. Đọc tài liệu kiến trúc trước khi sửa code.
2. Không tự ý thay đổi công nghệ cốt lõi.
3. Không tạo placeholder để giả vờ hoàn thành gameplay.
4. Tách simulation khỏi rendering.
5. Tách domain logic khỏi UI.
6. Sử dụng fixed timestep.
7. Data-driven cho fish, equipment và environment.
8. Server authoritative cho gameplay quan trọng.
9. Có test cho các thành phần simulation.
10. Cập nhật tài liệu khi thay đổi kiến trúc.
11. Không báo hoàn thành nếu chưa build và test.
12. Không triển khai microservices không cần thiết.
13. Simulation gameplay chỉ viết bằng Go trên server; client không tự tính kết quả câu cá.

---

# 15. Development Roadmap

## Phase −1 – Feel Prototype

**Mục tiêu:** Kiểm chứng giả định quan trọng nhất trước khi đầu tư hạ tầng: giằng co với cá bằng chuột và bàn phím trên trình duyệt có vui không.

Thời lượng: 1–2 tuần.

Công việc:
- Cảnh grey-box: mặt nước phẳng, một cái phao, một cần câu đơn giản.
- Tín hiệu phao cho ba loài cá.
- Mô hình fight scalar: lực căng, drag, stamina cá.
- Thanh lực căng.
- Âm thanh drag và nước.
- Playtest với vài người ngoài đội phát triển.

Không có server, database, nhân vật hay asset hoàn chỉnh. Code của phase này được phép bỏ đi.

Deliverables:
- Một bản chơi được trên trình duyệt.
- Kết quả playtest.
- Quyết định tiếp tục, điều chỉnh thiết kế hoặc dừng.

## Phase 0 – Foundation

**Mục tiêu:** Xây nền tảng kỹ thuật.

Công việc:
- Tạo monorepo.
- Khởi tạo React + TypeScript + Vite.
- Tích hợp Babylon.js.
- Tạo Go backend.
- Cấu hình PostgreSQL.
- Cấu hình Docker Compose.
- Thiết lập cấu trúc package.
- Viết tài liệu kiến trúc.
- Thiết lập lint, test và build.

Deliverables:
- Project build thành công.
- Web app mở được.
- Babylon.js render được scene cơ bản.
- Go API hoạt động.
- Database kết nối thành công.
- Docker Compose chạy được.

**Chưa triển khai gameplay trong phase này.**

## Phase 1 – 3D World

**Mục tiêu:** Tạo môi trường hồ câu có thể di chuyển và quan sát.

Công việc:
- Tạo hồ nước.
- Tạo địa hình.
- Tạo bờ hồ.
- Tạo cây cối và môi trường.
- Tạo nhân vật.
- Third-person camera.
- Player movement.
- Basic animation.
- Water rendering.
- Khung WebSocket + Protobuf và vòng tick của server.
- Đồng bộ vị trí người chơi qua server local.

Deliverables:
- Người chơi có thể di chuyển trong hồ.
- Vị trí người chơi đi qua server, kể cả khi chơi một mình.
- Môi trường 3D hoạt động ổn định.

## Phase 2 – Fishing Simulation

**Mục tiêu:** Hoàn thiện cơ chế câu cá cơ bản.

Simulation được viết bằng Go và chạy trên server ngay từ phase này, kể cả khi chơi một mình với server local. Trong phase này cá chỉ là nguồn sinh lực theo profile của loài; hành vi bơi và ăn mồi thuộc Phase 3.

Công việc:
- Fishing state machine.
- Rod system.
- Reel system.
- Mô hình lực căng scalar trên server.
- Fishing line XPBD (hiển thị trên client).
- Casting.
- Float fishing.
- Bite indicator.
- Hooking.
- Fish fighting.
- Landing.
- Camera zoom phao (dời từ Phase 1 sang, vì cần có phao để nhắm).
- Camera fight.
- Âm thanh phản hồi (drag, nước, giật cần).

Deliverables:
- Người chơi có thể ném cần.
- Dây câu hoạt động.
- Phao có thể phản ứng.
- Có thể giật cần.
- Có thể kéo cá lên bờ.

## Phase 3 – Fish AI

**Mục tiêu:** Cá có hành vi tự nhiên.

Fish AI được viết bằng Go và chạy trên server.

Công việc:
- Fish movement.
- Fish FSM.
- Feeding behavior.
- Bait detection.
- Species configuration.
- Hooked behavior.
- Fish fighting profiles.
- Fish spawning theo mật độ vùng.

Deliverables:
- Ba loài cá có hành vi khác nhau.
- Cá có thể phát hiện mồi.
- Cá có thể ăn mồi.
- Cá phản kháng khi mắc câu.

## Phase 4 – Multiplayer

**Mục tiêu:** Nhiều người chơi cùng câu cá.

Khung WebSocket, Protobuf và simulation trên server đã có từ Phase 1–3. Phase này bổ sung đăng nhập, phòng chơi nhiều người, hiển thị người chơi khác và lưu kết quả.

Công việc:
- Authentication.
- Player profile.
- Game session.
- WebSocket.
- Protobuf protocol.
- Player replication.
- Fishing state synchronization.
- Server-authoritative catch.
- Reconnect handling.

Deliverables:
- Hai người chơi có thể vào cùng hồ.
- Nhìn thấy nhau.
- Thấy hoạt động câu cá.
- Kết quả bắt cá được server xác nhận.
- Có thể lưu thành tích.

## Phase 5 – Progression

**Mục tiêu:** Tạo động lực chơi lâu dài.

Công việc (thu hẹp theo quyết định của người dùng ngày 2026-12-03, sau review đối kháng; chi tiết ở `docs/content/progression/phase-5-journal-and-hooks.md`):
- Fish journal (sổ cá): gợi ý nơi sống, mở loài, hạng cỡ Thường / Đẹp / Cúp theo ngưỡng trên phân bố cân nặng hiện có.
- Player statistics và fishing records: kỷ lục cá nhân theo loài, thống kê suy từ `catch_records`.
- Achievements: gộp vào dấu mốc của sổ cá.

Dời ra khỏi Phase 5:
- Economy, inventory mua bán, equipment upgrades "mạnh hơn": chỉ mở khi đã có chống bot (mục 12.4, Phase 7) và fight đã cân bằng lại tới mức có thể thua.
- Lưỡi câu chuyên dụng (hộp lưỡi): chờ Fish AI có cơ chế cá nhớ mồi đã chê hoặc lọc ở bước phát hiện, và chờ playtest. Bản thiết kế đầu bị review bác vì người chơi không nhận ra tác dụng.
- Bảng kỷ lục của hồ, bảng xếp hạng: chờ chống bot.

Với 3 loài cá và fight hiện tại, tiến trình này giữ chân khoảng 1 giờ, chưa đạt "động lực lâu dài".

## Phase 6 – World Expansion

**Mục tiêu:** Mở rộng thế giới.

Thứ tự (người dùng chốt ngày 2026-12-03): làm **ngày/đêm và thời tiết** trên hồ hiện có trước. Đặc tả: `docs/content/world/day-night-weather.md` (v2.1, đã qua hai lượt review đối kháng). Tóm tắt:
- Ngày dài 40 phút thật, dùng chung cho mọi phòng, đồng hồ do server giữ.
- Cá đổi chỗ theo buổi, bám sinh học thật: chép vào sát bờ lúc chạng vạng và ban đêm, rô phi nghỉ ban đêm. Không buổi nào làm tăng tỉ lệ cá Cúp của mỗi con.
- Thời tiết ở bản đầu chỉ để nhìn và nghe (trời quang / âm u / mưa theo xích Markov), không tác động lên cá.
- Ban đêm có trăng và phao phát sáng. Bóng tối và mưa không được che thông tin gameplay. Ban đêm được phép dễ đọc hơn ban ngày vì que phát sáng là nguồn sáng thật (người dùng chốt 2026-12-04, mục 16 dòng "Độ đọc được theo buổi và thời tiết"); playtest hỏi người chơi có thấy ban đêm dễ hơn một cách phi lý không.
- Trời thủ tục theo vật lý; ưu tiên độ chân thực.
- Thi đấu vẫn chặn theo mục 12.4.

Công việc (trạng thái ghi ngày 2026-12-14; chi tiết ở mục 16 và `docs/content/backlog.md`):
- River: Bước 0 (hạ tầng, kênh phẳng chỉ có ở fixture) đã làm. Bước 1 (sông graybox) chờ buổi playtest ba loài và mục tiêu đuôi chờ P8 đặt lại bằng dữ liệu playtest; Bước 1 không thuộc cổng Phase 6 mà là nợ mang sang (người dùng chốt 2026-12-15, mục 16 dòng "Phạm vi Phase 6").
- Stream: **chuyển sang sau phát hành** (mục 19; người dùng chốt 2026-12-15). Trước đó hoãn (2026-12-12) theo khuyến nghị sau hai vòng review đối kháng. Đề xuất ở `docs/content/world/stream.md`; điều kiện mở lại ở dòng "Suối" của backlog.
- Commercial pond: **chuyển sang sau phát hành** (mục 19; người dùng chốt 2026-12-15). Trước đó người dùng tạm dừng (2026-12-11), chờ trả nợ Phase 4 (hai người thật cùng hồ, FPS trên GPU thật) và sửa xong đuôi chờ của tranh cá. Đề xuất ở `docs/content/world/service-pond.md`.
- Fishing competition: **chuyển sang sau phát hành** (mục 19; người dùng chốt 2026-12-15); vẫn chặn theo mục 12.4 cho tới khi có chống bot (Phase 7).
- Sea fishing: **chuyển sang sau phát hành** (mục 19; người dùng chốt 2026-12-15). Trước đó hoãn (2026-12-14) theo khuyến nghị sau một vòng review đối kháng. Đề xuất ở `docs/content/world/sea-shore.md`; điều kiện mở lại ở dòng "Ghềnh đá ven biển" của backlog.
- Weather, Day/night: đã làm (`docs/content/world/day-night-weather.md`).
- New fish species: cá lóc đã làm nhưng chỉ có qua fixture; vào hồ thật sau buổi playtest ba loài và sau quyết định T12d.
- New equipment: mồi theo loài dạng thăm dò, chỉ có trong fixture `bait-probe` cho tới khi buổi playtest đạt P-B1.
- Bottom fishing: đã làm. Cổng "cắn ở cảnh chính" đóng ngày 2026-12-15 (mục 16 dòng "Câu đáy"): M4 đo với cú ngậm thật 5 cm của rô phi đạt ở 24 điều kiện × Low/High, và `tipbite/main`, `tipbite/first` nằm trong tập được gate của `contrast-shots.mjs`. Người chơi có kịp nhận ra cú ngậm hay không vẫn do P1, P3 của playtest.
- First-person camera: đã làm.

Cổng Phase 6 xét phạm vi còn lại: ngày/đêm, thời tiết, câu đáy, góc nhìn thứ nhất, sông Bước 0, cá lóc và mồi theo loài (mục 16, dòng "Phạm vi Phase 6"). Sông Bước 1 không thuộc cổng: là nợ, làm sau buổi playtest ba loài (người dùng chốt 2026-12-15).

## Phase 7 – Optimization & Release

**Mục tiêu:** Chuẩn bị phát hành.

Công việc:
- Performance profiling.
- Browser compatibility.
- Network optimization.
- Anti-cheat và chống bot.
- Security review.
- Load testing.
- Analytics.
- Monitoring.
- Production deployment.
- WebGPU.
- Redis, CDN, object storage khi cần mở rộng.

Thứ tự (người dùng chốt 2026-12-15, mục 16 dòng "Thứ tự Phase 7"): làm **hạ tầng trước**: đo FPS trên GPU thật, tương thích trình duyệt, security review, build Docker, monitoring, production deployment, và hash phiên bản `game-data` giữa client và server (nợ ở `docs/content/backlog.md`, mục "Nợ đưa sang chuẩn bị phát hành"). Chống bot, load test và tối ưu mạng làm **sau** buổi playtest fight và buổi playtest ba loài, vì cách người thật chơi quyết định bot trông khác người ở đâu và tải thật ra sao. Các playtest còn nợ từ Phase −1 đến Phase 6 vẫn phải có trước khi phát hành. Các playtest này chạy theo một gói chung (mục 16, dòng "Gói playtest trước phát hành").

---

# 16. Các quyết định kỹ thuật quan trọng

| Vấn đề | Quyết định |
|---|---|
| Game Engine | Babylon.js |
| Frontend | React + TypeScript + Vite |
| Rendering | WebGL2 trước, WebGPU ở Phase 7 |
| Physics | Mô hình scalar trong Go (authoritative) + XPBD hiển thị trên client; không dùng Rapier trong MVP |
| Backend | Go |
| Database | PostgreSQL |
| Cache | Redis, sau MVP |
| Realtime | WebSocket |
| Protocol | Protocol Buffers |
| Architecture | Modular Monolith ban đầu |
| Multiplayer | Server Authoritative |
| World | Hybrid |
| Camera | MVP: Third-person + zoom phao + fight; First-person sau MVP |
| MVP Kỹ thuật câu | Chỉ câu phao |
| Câu đáy (Phase 6) | Bản C′ (người dùng duyệt 2026-12-09): kỹ thuật `bottom`, cần gác trên cọc, đầu cần và chuông; Fish AI không đổi, cửa sổ giật bằng câu phao cùng loài, nên câu phao giữ nguyên từng bit; một khu vực có thể có nhiều kỹ thuật, vào phòng mặc định là phao; client gửi `method` như một ý định trong `CastRequest`; tín hiệu đáy chỉ viết và kiểm bằng Go (không có vector dùng chung với prototype); hạ âm nền 4 dB khi chuông kêu (trợ giúp trộn âm phi vật lý, như nhau ngày và đêm). Server không gửi dấu hiệu mặt nước qua nhánh "quanh phao của mình" (luật G1) cho lượt câu đáy, vì người câu đáy không có inset nhìn nước; họ vẫn nhận theo tầm nhìn 20 m như mọi người. Đây là cái giá về cảm nhận, không phải biện pháp chống gian lận: ném gần thì client sửa đổi vẫn lấy lại được báo trước, và không chặn được thông đồng (review đối kháng 2026-12-09); ngọn cần đi trong `FishingState.tip_dy` (trường riêng), kỹ thuật trong `FishingState.method`; luật chuông kiểm bằng `bell.mjs` trên vector do Go sinh (thiết kế `docs/design/phase-6-bottom-fishing.md`). Làm song song với playtest ba loài còn nợ; bài thử đoán loài bằng chuông gộp vào buổi playtest 2026-12-03. Bản có hệ số mồi đáy ở B4 bị bác sau review đối kháng: cá chê rồi thử lại nên hệ số bị pha loãng (đo: bến vẫn 76 % rô phi). **Cổng "cắn ở cảnh chính" đóng ngày 2026-12-15 (người dùng chốt):** M4 đo với cú ngậm nông nhất trong dữ liệu (rô phi, ngọn cần giữ ở −0,05 m), 24 điều kiện × Low/High, SwiftShader 720p: framing "chờ đáy" 396–653 px, góc nhìn thứ nhất 682–1130 px, nhiễu ≤ 13 px, mọi dòng trên sàn 20 px nhiều lần. `tipbite/main` và `tipbite/first` vào tập được gate của `contrast-shots.mjs`, mặc định giữ ngọn cần ở cú ngậm nông nhất của `species.json`. Không cần hai nhánh dự phòng (đếm chuông, chuông thay gate hình). Đạt sàn pixel chưa chứng minh người chơi kịp nhận ra cú ngậm trong cửa sổ giật; P1, P3 của playtest xét việc đó |
| Simulation | Viết một lần bằng Go trên server; client chỉ hiển thị |
| Fish AI | Mật độ theo vùng + cá thể gần mồi |
| MVP World | Một hồ nước ngọt |
| Khu vực sông (Phase 6) | Đề xuất `docs/content/world/river-reach.md` v2, người dùng duyệt 2026-12-11. Gồm ba bước. Bước 0, hạ tầng, làm ngay: interface hình học dùng chung Go và TS, trong đó ellipse của hồ chuyển nguyên văn và giữ từng bit (golden và bài đo hồ không sinh lại); kênh thẳng; vùng `strip`/`rect`; khối rắn; mỗi tài khoản một chỗ trên toàn server; đổi khu vực bằng tải lại trang với `?zone=`; chưa có sông trong `zones.json` thật, chỉ kiểm bằng một kênh phẳng ở fixture. Bước 1, sông graybox, làm sau khi có kết quả buổi playtest ba loài: phao trôi theo trường dòng liên tục và không âm; cá lớn giữ phao giữa dòng, rô phi không giữ; Fish AI có mồi di động với `stillAge` riêng; đầu vào fight đặt lại lúc giật trúng, chỉ trên khu vực có dòng chảy. Bước 2, hoàn thiện, làm sau buổi playtest sông riêng. Đường ra của bài đo R4 (ném lại có lợi) quyết cùng T12d của cá lóc |
| Fight ở nước hẹp (Phase 6) | Chiếu vị trí cá ở lớp hiển thị (người dùng chốt 2026-12-14). Mô hình fight một chiều (`D`, `Phi`), lực căng, stamina và kết quả không đổi; chỉ `FishX/FishZ`, vốn chỉ để vẽ, log và gửi cho client, được đưa về mặt nước khi điểm thô `origin + D·(sin, cos)(yaw + Phi)` rơi ra ngoài nước: điểm hiển thị là điểm nước gần điểm thô nhất (cá trượt dọc bờ theo điểm thô), không giữ `D`. Bản đầu giữ `D` và đổi phương vị bị review đối kháng 2026-12-14 bác: trên kênh cá nhảy tới 57–88 m trong một tick khi hướng thô đi qua pháp tuyến của bờ (18 % trận), và không thể liên tục kể cả khi thêm độ trễ; trên hồ, khi người chơi đứng lùi, cá đứng im ở một điểm bờ nhiều giây. Client dựng dây theo khoảng cách hai đầu, nên vẽ gần hơn `D` không làm dây trông chùng. Tính trên server bằng hình học dùng chung, nên mọi người xem cùng một vị trí. Gate là R13b của sông: mọi tick FIGHTING có `fish_x/z` trong nước, và trên vùng nước lồi mỗi tick điểm hiển thị không đi xa hơn điểm thô. Cái giá đã chấp nhận: hướng cá vẽ ra có thể lệch với hướng lực thật, và bờ không chặn được cá. Fight biết bờ (đổi mô hình) để sau playtest fight. Lý do: review đối kháng đề xuất suối 2026-12-12 đo trên kênh 28 m, phao dừng gần bờ mình: 90 % trận chép và 92–95 % trận trắm có lúc cá ở ngoài nước, vượt tới 31 m |
| Mồi theo loài (Phase 6) | Bản thăm dò D (người dùng chọn 2026-12-12, đề xuất `docs/content/equipment/species-baits.md` v2.1, qua hai vòng review đối kháng): Bait Type cài bằng luật B1′ (cá rút một lần theo loại mồi xem có chịu ăn không, hệ số `attraction` trong [0, 1]; hệ số 1 không rút số nào), không phải chỉ số mới. `CastRequest.bait_id` là ý định, server kiểm theo `zones[].baits` và từ chối bằng `REASON_BAIT_NOT_ALLOWED`; rỗng là mồi đầu tiên của khu vực, tức mồi mặc định. Dữ liệu thật chỉ có mồi cám nên hồ thật giữ từng bit; ngô chỉ có trong fixture `bait-probe`, chọn bằng `?bait=corn` ở bản dev, thử trong phần I của buổi playtest ba loài (sau phần G, bỏ đầu tiên khi thiếu giờ). Bản đầy đủ (HUD, chọn mồi cho người chơi) chỉ làm khi P-B1 đạt và đo lại sau khi cân bằng fight. Lá sắn và mồi sống vào backlog; C+ của câu đáy giữ mở. TB3 (ngô ở thềm gần không hơn mồi cám) ghi **biên mỏng** từ 2026-12-14: sau bản sửa luật P4 đo 0,979 ± 0,012 (10 khối), dưới ngưỡng 0,987 nhưng không cách ≥ 2 SE; ngưỡng giữ nguyên (người dùng chấp nhận 2026-12-14) |
| MVP Fish | Carp, Grass Carp, Tilapia |
| Cá lóc (Phase 6) | Bản V1 (người dùng duyệt 2026-12-09, đề xuất `docs/content/species/snakehead.md` v2): Loài và tín hiệu: loài thứ tư của `freshwater_lake_01`, ở mép sậy, đông lúc chạng vạng và rạng sáng. Phao kiểu mới `plunge`: mất hút, ở dưới 0,7–1,3 s, nổi lại thì cửa sổ mở. Câu đáy dùng `pull` với `knocks [0,0]`, giữ luật chuông "keng là giật". Tín hiệu `plunge` chỉ viết và kiểm bằng Go. Fight: chỉ bằng dữ liệu, không văng lưỡi. Cá thua được trong fight để sau playtest fight. Dấu hiệu và phản hồi: dấu hiệu `signs.kind: none`, ngoại lệ của luật mỗi loài một kind. Báo loài khi giật trượt bằng `FishingResult.missed_species_id` (trường 8), chỉ điền cho MISS_EARLY/MISS_LATE và chỉ trong bản gửi chủ phao; người xem không bao giờ nhận. Trong lúc phao ở dưới nước, phao không trôi, để không lộ trước lúc cửa sổ mở. Không loài nào khác được chìm quá ngưỡng cue "bụp" vào bất kỳ lúc nào. Thiết kế: `docs/design/phase-6-snakehead.md`. Cổng đo: T10e mới theo buổi; cổng trắm tức thời ≥ 0,80 lần cùng buổi khi không có cá lóc (D3 chỉ báo cáo cho trắm); T12d phải đạt trước khi chốt số. Sổ cá: chỉ thêm dấu mốc, `journal_complete` giữ nguyên. Thời điểm vào hồ (nhánh a): code và dữ liệu làm ngay, nhưng `snakehead` chỉ vào `zones.json` thật sau buổi playtest ba loài; trước đó chỉ chạy qua fixture. Golden trace: hash ba loài phải trùng từng bit trước khi sinh lại golden. |
| MVP Multiplayer | Mục tiêu 8 người/phòng |
| Hồ dịch vụ | Tối đa 24 người/hồ, cấu hình theo khu vực |
| Phạm vi Phase 6 | Người dùng chốt 2026-12-15: suối, hồ dịch vụ, biển và thi đấu chuyển khỏi Phase 6 sang sau phát hành (mục 19). Phase nhận "sau phát hành" do Claude chọn, vì Phase 7 là chuẩn bị phát hành, và người dùng có thể đổi. Phase 6 giữ ngày/đêm, thời tiết, câu đáy, góc nhìn thứ nhất, sông (Bước 0 đã làm, Bước 1 chờ playtest ba loài), cá lóc và mồi theo loài qua fixture. Lý do: cả ba khu vực đều chờ dữ liệu playtest (fight, ba loài, hai người thật) mà chưa ai có; suối và biển đã được khuyến nghị hoãn sau review đối kháng, ao đã bị người dùng tạm dừng, thi đấu bị chặn theo mục 12.4. Cái giá: Phase 6 giao chủ yếu hệ thống, không có chỗ câu mới trong dữ liệu thật. Đề xuất và điều kiện mở lại giữ ở `docs/content/backlog.md`. **Ngày 2026-12-15, tại cổng Phase 6:** sông Bước 1 ra khỏi cổng, thành nợ làm sau buổi playtest ba loài (như suối, ao, biển, nó chờ dữ liệu playtest chưa có); Phase 6 qua cổng với sông Bước 0 |
| Thứ tự Phase 7 | Người dùng chốt 2026-12-15 khi qua cổng Phase 6: hạ tầng trước (FPS trên GPU thật, tương thích trình duyệt, security review, build Docker, monitoring, deploy, hash `game-data`); chống bot, load test và tối ưu mạng sau buổi playtest fight và buổi playtest ba loài. Lý do: phần hạ tầng không phụ thuộc cân bằng hay cách người chơi chơi, còn chống bot và load test cần biết người thật chơi thế nào, làm trước thì có nguy cơ làm lại. Cái giá: mọi playtest còn nợ dồn vào giai đoạn chuẩn bị phát hành |
| Cá trong hồ | Tài nguyên chung của cả hồ: mỗi phòng một hồ cá, hai mồi gần nhau tranh cùng con cá, một cú giật làm cá quanh đó bỏ đi; mật độ theo vùng không cạn (người dùng chốt 2026-12-03). Nước chung của nhiều mồi đã lắng hồi lại về mật độ trong khoảng τ = 20 s (luật P8, assumed), áp cho mọi khu vực: đông người vẫn chậm hơn một mình nhưng không chết chỗ và không đảo tỉ lệ loài; đuôi chờ khi cả nhóm ném lại sau 45–60 s không cắn trên hồ thật (13,7–34,1 % lượt chờ quá 3 phút ở 12 m, đo 2026-12-16) được người dùng chấp nhận tạm 2026-12-17, kiểm lại bằng chu kỳ ném lại thật ở playtest đông người; hai phao cạnh nhau chậm ≥ 1,1 lần (T34, trước là 1,3); chấp nhận tài khoản phụ ném lại cạnh người câu làm người đó nhanh hơn khoảng 14 % (đo sau bản sửa luật P4 ngày 2026-12-14: nhỏ nhất 0,857 ± 0,027 lần, 48 seed; ngày 2026-12-12 là 0,897, lúc chốt ước 11–13 %) khi chưa có kinh tế hay bảng xếp hạng (người dùng chốt 2026-12-12, chấp nhận lại mức mới 2026-12-14; `docs/content/fish-ai/crowding.md`) |
| Phiên đăng nhập | Cookie httpOnly ký HMAC, `SameSite=Strict`, hạn tuyệt đối 30 ngày; đăng xuất là thoát mọi nơi (tăng `session_epoch`); không có bảng phiên (người dùng chốt 2026-12-03) |
| Tên hiển thị | Tách khỏi tên đăng nhập, chọn lúc đăng ký, không cần duy nhất, chưa đổi được; tên đăng nhập không gửi cho người chơi khác (người dùng chốt 2026-12-03) |
| Chỗ trong hồ | Mỗi tài khoản một chỗ trên toàn server, không chỉ trong một hồ (mở rộng 2026-12-11 khi có khu vực thứ hai: chỗ được đặt dưới khóa của `Manager`, vào khu vực khác thì phòng cũ xác nhận đuổi trước khi phòng mới gửi `Welcome`, cá đang mắc ở phòng cũ thành ABANDONED và không lưu; nếu khu vực mới đầy thì chỗ cũ đã mất; mã 4004 dùng chung cho việc này); kết nối mới của cùng tài khoản tiếp quản chỗ cũ. Mất kết nối: giữ chỗ 20 giây, máy không quay, quá hạn thì bỏ cuộc và không lưu cá, vào lại ở điểm spawn. Tab ẩn mà kết nối còn: giữ chỗ tới 5 phút. Đang kéo cá mà người chơi không điều khiển thì trận kéo cá đóng băng nguyên trạng cho tới khi họ quay lại (người dùng chốt 2026-12-03) |
| Cá người khác bắt được | Cả hồ thấy loài và cân nặng khi cá lên bờ; đứt dây hay tuột cá không thông báo cho người xem (người dùng chốt 2026-12-03) |
| Đăng nhập MVP | Tên đăng nhập + mật khẩu do server Go tự quản lý, không dùng dịch vụ ngoài, không thu email. Mật khẩu băm bằng thuật toán chậm có salt (argon2id), giới hạn số lần đăng nhập sai (người dùng chốt 2026-12-03) |
| Độ đọc được theo buổi và thời tiết | Ánh sáng chân thực (nhất quán năng lượng dưới mây, lấp lánh trăng tỉ lệ cường độ trăng); không chuẩn hóa độ sáng vật theo nền, không thêm trợ giúp phi vật lý. Cổng là **sàn tuyệt đối cảm nhận**: ở mọi buổi × thời tiết, Low và High, ảnh 720p, **ít nhất 20 pixel trong ROI có \|ΔL\*\| ≥ 3** (`assumed`; trừ số pixel đổi giữa cặp ảnh nhiễu) cho phao ở inset (camera zoom phao), cắn câu ở inset và ở cảnh chính (inset tắt được), ba loại dấu hiệu, và bóng cá trừ lúc tối (đêm hẳn, hoặc mặt nước quanh cá tối hơn BG_FLOOR 0,016 Y tuyến tính). Đây là sàn kỹ thuật, chưa hiệu chỉnh bằng người nhìn; dòng dưới 40 px được gắn cờ "sát ngưỡng" và đưa vào playtest. Phao đứng yên ở cảnh chính (25 m) chỉ báo cáo: ở 720p phao chỉ còn 4–24 px kể cả ban ngày; đường đọc phao là inset (mục 2.3). Bóng cá lúc tối không gate (người chơi dựa vào gợn, dây, âm thanh): trên mặt nước gần đen, lưng cá thật cũng không hiện; ban ngày, kể cả âm u và mưa, vẫn gate (người dùng chốt 2026-12-09). Dưới mây không có tia nắng trực tiếp nên nước vỡ quanh cá không lấp lánh: bóng cá là mảng tối. Lúc rạng đông và hoàng hôn, cảnh không tối hơn đêm cùng thời tiết (chạng vạng thật luôn sáng hơn ánh trăng; đêm của game sáng hơn thực tế), phần thiếu bù vào tầng mây khi có mây, vào fill khi trời quang. Tỉ số so với ngày/quang vẫn đo và báo cáo, không gate. Âm u, mưa và đêm khó đọc hơn là độ khó thật, kiểm bằng playtest. Thay quyết định "một chiều ≥ 0,8 lần ngày/quang" cùng ngày, vì mô phỏng đúng vật lý cho tỉ số âm u/mưa ban ngày chỉ 0,1–0,3 (người dùng chốt 2026-12-04). **Ngày 2026-12-08** thay "phân vị 95 của \|ΔL\*\| trong ROI ≥ 3" bằng số pixel: lượt đo đầy đủ đầu tiên cho 51/360 dòng hỏng, trong đó 31 dòng inset có 149–684 px đổi ≥ 3 (nhìn rõ) mà p95 thấp hoặc bằng 0, vì ROI đặt theo cỡ quầng đêm làm pha loãng; phao cảnh chính đạt hay hỏng chỉ do 17 hay 16 px (người dùng chốt 2026-12-08). Cùng ngày, sau review đối kháng: giữ gate cắn câu ở cảnh chính (đạt ở mọi điều kiện), gate bóng cá cả lúc chạng vạng; ba dòng bóng cá High ban ngày âm u/mưa đổi từ hỏng sang đạt theo cách đếm mới (33–156 px). **Ngày 2026-12-09:** lượt đo sau review cho mọi dòng hỏng là bóng cá; ban ngày mưa ở High chỉ 2–19 px vì game vẽ lớp lấp lánh (+5 mã sRGB) cả khi trời phủ mây. Sửa: lấp lánh giảm tuyến tính theo độ phủ mây (`assumed`); miễn gate khi tối như trên. **Ngày 2026-12-15 (người dùng chốt, cổng Phase 6):** vật lớn (bóng cá, xoáy, dải bọt sau này) giữ cách đếm 20 px như mọi vật, không thêm tiêu chí theo tỉ lệ diện tích; dòng dưới 40 px vẫn gắn cờ và đưa vào playtest, người nhìn quyết có cần bóng đậm hơn không. Cùng ngày, đầu cần câu đáy lúc cá ngậm (framing "chờ đáy" và góc nhìn thứ nhất) vào tập được gate (dòng "Câu đáy"). Cái giá: vật lớn đạt sàn dễ hơn vật nhỏ, nên sàn chỉ bắt được trường hợp mất hẳn, không bắt được vật lớn mờ |
| Monitoring | Người dùng chốt 2026-12-17 ("chưa deploy, làm theo đề xuất"): server mở `/metrics` (định dạng text Prometheus tự viết, không thêm thư viện) trên listener riêng `METRICS_ADDR`, tắt mặc định, không đi qua nginx; dòng log `room summary`. Bất biến 8 ("một service Go") nói về backend của game: Prometheus và Alertmanager được chạy cạnh server như công cụ vận hành, ngoài đường đi của request, chỉ trong profile compose tùy chọn `monitoring`, server không gọi tới chúng và game chạy như cũ khi tắt chúng. Giữ số đo 15 ngày (`PROMETHEUS_RETENTION`). Ngưỡng cảnh báo vẫn là giả định. Kênh nhận cảnh báo, dịch vụ bên ngoài (uptime `/healthz`, dead man's switch cho `Watchdog`) và thời gian giữ log để tới lúc deploy (mục 16.1). Thiết kế: `docs/design/phase-7-monitoring.md` |
| Gói playtest trước phát hành | Người dùng chốt 2026-12-17 ("làm theo đề xuất, dùng phương án 5 người"): các playtest còn nợ từ Phase −1 tới Phase 6 chạy theo một gói, `docs/playtests/2026-12-17-release-playtest-pack.md`. (1) Bằng chứng cổng Phase −1 lấy từ phần A, B, C của buổi ba loài trên game thật với người ngoài đội; không chạy prototype `prototypes/feel/` riêng. Câu hỏi của Phase −1 (giằng co bằng chuột và bàn phím có vui không) được hỏi trên cùng mô hình fight, nay chạy trên server; nếu ba tiêu chí mục 3.3 trượt thì việc điều chỉnh là chỉnh mô hình fight trong Go, không quay lại prototype. (2) Phương án 5 người: cùng 5 người ngoài đội chơi ba loài → ngày/đêm → cá lóc và mồi → nhóm. Cái giá: tiêu chí "người mới vào hồ lúc đêm có cá đầu tiên trong 3 phút" (Q4 của kịch bản ngày/đêm) không đo được và còn nợ; Q1 (tự nhận ra cá đổi theo buổi) đo trên người đã chơi buổi ba loài nên phân tích riêng; câu "muốn câu tiếp" ở buổi ngày/đêm ghi riêng, không gộp vào mục 3.3. (3) Phần đông người chạy ban ngày (K1); đuôi chờ ban đêm khi đông người không đo. (4) Ngưỡng theo đề xuất của các kịch bản, vẫn là `assumed`; "cá đầu tiên trong 3 phút" và "muốn câu tiếp" của mục 3.3 chỉ lấy từ phần A và B trên dữ liệu thật; "phân biệt ba loài" lấy từ phần C (đoán mù trên fixture cân bằng loài ở bến, vì A và B không có đoán mù; người dùng xác nhận 2026-12-17), gắn nhãn fixture; các phần fixture khác không tính cho mục 3.3; Q5 (gợn mưa hay lăn tăn) đọc là đa số lần người chơi nói "cá" rơi vào lúc thật sự có dấu hiệu trên nước, không có ngưỡng số. Số liệu phía server do bộ ghi playtest (`PLAYTEST_RECORD_DIR`, `ptmark`, `ptreport`, chỉ dùng khi playtest) ghi; các cột chỉ trình duyệt biết vẫn dùng bộ ghi dán vào DevTools |

## 16.1. Các quyết định còn mở

Các điểm sau chưa được chốt và cần quyết định trước phase tương ứng:

| Vấn đề | Cần chốt trước | Ghi chú |
|---|---|---|
| Độ trong của nước, có nhìn thấy cá dưới nước hay không | Phase 1 | Nếu thấy rõ cá thì việc đọc phao mất ý nghĩa. Phase 1 đang làm theo phương án tạm: nước đục, không thấy cá. Người dùng chưa chốt; đổi được bằng tham số vật liệu nước |
| Phong cách đồ họa và nguồn asset | Phase 1 | "Realistic-lite" đòi hỏi 3D artist; phương án khác là stylized hoặc mua asset pack. Phase 1 đang làm theo phương án tạm đã thử ở prototype: ánh sáng HDR, nước PBR, asset quét CC0 qua quy trình asset, nhân vật dựng bằng hình khối cho tới khi có model. Người dùng chưa chốt |
| Quy mô đội và mốc thời gian từng phase | Phase 0 | Chưa có trong tài liệu này |
| Khôi phục mật khẩu | Trước khi công bố | Đăng nhập bằng tên + mật khẩu không thu email nên chưa có cách lấy lại tài khoản khi quên mật khẩu. MVP chấp nhận mất tài khoản |
| Câu đáy C+: lọc loài theo cá thể ở B1 | Sau playtest ba loài và P1, P2 câu đáy | Chỉ làm nếu P2 cho thấy C′ thiếu lý do chọn; hệ số ≤ 1, đo theo buổi, chạy lại D3 và `TestJourneyMeasure` (`docs/content/techniques/bottom-fishing.md` mục 0.3) |
| Chỗ trong hồ bị chiếm giữ | Trước khi công bố | Dữ liệu thật chỉ có một khu vực, mỗi khu vực một phòng 8 chỗ; chỗ chỉ hết khi không có `PlayerMove` trong 300 s. Tám tài khoản (đăng ký được từ hai IPv4 trong một giờ) gửi một `PlayerMove` vài phút một lần là giữ kín cả game, người thật nhận "đầy" (review bảo mật 2026-12-15, S3, `docs/security/2026-12-15-pre-release-review.md`). Không phải chống bot câu cá (mục 12.4 để sau playtest) mà là tính sẵn sàng. Chọn: nhiều phòng cho một khu vực (đổi mô hình "cá là tài nguyên chung của hồ"); tăng sức chứa; đuổi người đứng yên lâu theo tín hiệu server thấy (không ném, không đi); siết đăng ký hoặc thêm xác minh |
| Monitoring khi deploy: kênh cảnh báo, dịch vụ bên ngoài, giữ log | Trước khi deploy | Cách đọc bất biến 8 và giữ số đo 15 ngày đã chốt (mục 16, dòng "Monitoring"). Còn: (1) kênh nhận cảnh báo của Alertmanager (receiver `default` đang để trống: cảnh báo chỉ hiện trong giao diện); (2) dịch vụ bên ngoài gọi `/healthz` và nhận nhịp `Watchdog` (dead man's switch), vì Prometheus cùng máy không báo được khi máy chết; (3) thời gian giữ log (log có `user_id`, IP); (4) cách chạy server ở production (service `server` của compose hay binary chạy bằng systemd): với binary chạy thẳng, Prometheus của profile `monitoring` chưa scrape được (`docs/deployment/README.md`, mục "Monitoring"). Người dùng nói 2026-12-17: chưa deploy |
| Tên game | Trước khi công bố | Tên gần với một game câu cá đã phát hành; cần kiểm tra nhãn hiệu |
| Cá vẽ ra đứng im ở bờ khi cá thật ở xa hơn mặt nước | Trước khi xong sông Bước 1 | Từ 2026-12-14 cá không còn được vẽ trên cạn mà ở điểm nước gần nhất (mục 16, dòng "Fight ở nước hẹp"). Khi cá thật đi thẳng về phía bờ (người chơi thu dây), điểm nước gần nhất gần như không đổi nên cá vẽ ra đứng im, dù HUD "Line out" vẫn giảm. Hai trường hợp: (a) hồ, người chơi đứng lùi khỏi mép nước, cuối trận khi `D` nhỏ hơn khoảng cách tới nước; cả 8 điểm xuất hiện của hồ thật cách mép nước 4,0–5,0 m nên đây là trường hợp mặc định. Đo 2026-12-14 (`TestFishOnWaterLakeFights -fishing.lakereport`, 4 chỗ × 81 trận, đoạn mà điểm hiển thị đi < 0,3 m trong khi điểm thô đi ≥ 0,3 m): đứng lùi 4 m trung vị 0,5 s, p90 1,6 s, dài nhất 12,2 s; 8 m dài nhất 17,3 s. Review đối kháng (cá dời < 5 cm trong ≥ 1 s khi điểm thô dời ≥ 0,5 m): 13 % trận ở 4 m, 20 % ở 8 m. (b) kênh, cá thật ở xa sau bờ bên kia trong khi người chơi thu dây: 2–5 % trận có đoạn ≥ 3 s, dài nhất 14,5–34 s. Trước 2026-12-14 cá được vẽ kéo lê trên cỏ hoặc bên kia bờ. Không cách vẽ nào chỉ đổi hiển thị mà vừa giữ cá trong nước vừa thể hiện được khoảng cách đó (cách giữ `D` thì nhảy). Chọn: chấp nhận; nén khoảng cách ở dải gần bờ (cá vẫn nhích theo lúc thu dây, đổi cả điểm đang ở trong nước gần bờ); chặn đứng lùi quá xa khi câu (chỉ chữa được a); client vẽ cá đi từ mép nước vào tay lúc lên bờ (chỉ chữa được a); hay fight biết bờ (đổi mô hình, sau playtest fight). Chưa ai xem trên trình duyệt. **Tạm chấp nhận tới buổi playtest ba loài (người dùng chốt 2026-12-14);** buổi thử quan sát lúc kéo cá vào bờ (kịch bản, mục 1 "Cá lúc kéo vào bờ"), rồi chọn hướng sửa |

---

# 17. Rủi ro kỹ thuật và hướng xử lý

## 17.1. Fishing Physics phức tạp

**Rủi ro:** Dây câu, cần câu và lực kéo khó tạo cảm giác thật.

**Hướng xử lý:**
- Tính lực căng bằng mô hình scalar trên server.
- Dùng XPBD chỉ để hiển thị dây trên client.
- Mô phỏng độ cong cần theo lực.
- Không mô phỏng vật liệu phức tạp quá sớm.
- Tách simulation khỏi rendering.
- Viết test cho các tình huống kéo, chùng và đứt dây.

## 17.2. Multiplayer Synchronization

**Rủi ro:** Đồng bộ simulation trên nhiều client có thể tạo sai lệch.

**Hướng xử lý:**
- Server authoritative.
- Client prediction chỉ cho di chuyển nhân vật.
- Simulation câu cá chỉ có một bản, trên server.
- Interpolation.
- Event-driven updates.
- Chỉ đồng bộ trạng thái gameplay cần thiết.
- Không phụ thuộc vào simulation vật lý client để xác nhận kết quả.

## 17.3. Browser Performance

**Rủi ro:** Game 3D có thể nặng trên laptop phổ thông.

**Hướng xử lý:**
- WebGL2 là nền chính; WebGPU bổ sung về sau.
- LOD.
- Texture compression.
- Asset streaming.
- Quality presets.
- Giới hạn shadow và reflection.
- Profile trên nhiều thiết bị thực tế.

## 17.4. Fish AI Cost

**Rủi ro:** Nhiều cá cùng lúc làm tăng chi phí CPU.

**Hướng xử lý:**
- Mật độ cá theo vùng thay cho mô phỏng từng con trong cả hồ.
- Chỉ sinh cá thể khi có mồi ở gần.
- Full simulation chỉ cho cá đang mắc câu.

## 17.5. Scope Creep

**Rủi ro:** Triển khai quá nhiều bản đồ, cá và thiết bị trước khi gameplay cốt lõi hoàn thiện.

**Hướng xử lý:**
- Chỉ làm một hồ trong MVP.
- Chỉ làm ba loài cá.
- Chỉ làm một kỹ thuật câu (câu phao).
- Chỉ dùng 5 chỉ số thiết bị.
- Tập trung vào một chu kỳ câu cá hoàn chỉnh.
- Chỉ mở rộng sau khi gameplay được kiểm chứng.

## 17.6. Cảm giác câu cá chưa được kiểm chứng

**Rủi ro:** Giằng co với cá bằng chuột và bàn phím có thể không đủ hấp dẫn, và chỉ phát hiện ra sau khi đã dựng xong hạ tầng và thế giới 3D.

**Hướng xử lý:**
- Làm Phase −1 trước mọi phase khác.
- Dùng tiêu chí trải nghiệm ở mục 3.3 làm cổng quyết định.
- Đầu tư âm thanh và phản hồi hình ảnh từ sớm.

## 17.7. Asset và âm thanh

**Rủi ro:** Nhân vật, cá, thiết bị, môi trường và âm thanh cần người làm chuyên môn; phong cách realistic-lite trông kém khi làm nửa vời.

**Hướng xử lý:**
- Chốt phong cách đồ họa và nguồn asset trước Phase 1 (mục 16.1).
- Cân nhắc stylized hoặc asset pack có sẵn.
- Giữ số lượng asset tối thiểu: một nhân vật, ba loài cá, một bộ thiết bị.

---

# 18. Definition of Done

Một tính năng chỉ được coi là hoàn thành khi:

- Có implementation thực tế.
- Có xử lý lỗi.
- Có test phù hợp.
- Có tích hợp với hệ thống liên quan.
- Không phá vỡ kiến trúc hiện tại.
- Build thành công.
- Có tài liệu nếu thay đổi interface hoặc kiến trúc.
- Được kiểm tra trên môi trường chạy thực tế.

Đối với gameplay, cần có kiểm thử trực quan và playtest, không chỉ kiểm tra code.

---

# 19. Tầm nhìn dài hạn

Sau MVP, Ultimate Fishing Journey có thể phát triển theo các hướng:

### Fishing Simulation
- Nhiều loài cá.
- Nhiều kỹ thuật câu.
- Mô phỏng thiết bị chuyên sâu.
- Môi trường nước đa dạng.
- Hành vi cá theo thời gian và điều kiện môi trường.

### Multiplayer
- Fishing Club.
- Private Fishing Room.
- Fishing Competition.
- Tournament.
- Leaderboard.
- Co-op Fishing.
- Social Hub.

### Progression
- Fish Collection.
- Equipment Collection.
- Player Ranking.
- Achievements.
- Daily Challenges.
- Seasonal Events.

### World
- Hồ tự nhiên.
- Sông.
- Suối.
- Hồ dịch vụ.
- Biển.
- Các khu vực thi đấu.

Suối, hồ dịch vụ, biển và thi đấu được chuyển về đây từ Phase 6 ngày 2026-12-15 (mục 16, dòng "Phạm vi Phase 6"). Đề xuất và điều kiện mở lại của suối, hồ dịch vụ và biển nằm ở `docs/content/backlog.md`. Thi đấu chưa có đề xuất; nó vẫn chặn theo mục 12.4 cho tới khi có chống bot.

---

# 20. Kết luận và định hướng triển khai

Ultimate Fishing Journey nên được xây dựng theo hướng **Browser-native 3D Multiplayer Game**, sử dụng Babylon.js cho phần game client và Go cho backend.

Điểm khác biệt cốt lõi cần đầu tư là hệ thống mô phỏng câu cá:

1. Dây câu có vật lý.
2. Cần câu phản ứng theo lực.
3. Máy câu có cơ chế drag và retrieve.
4. Cá có hành vi và sức chống cự riêng.
5. Tín hiệu ăn mồi có logic.
6. Multiplayer đồng bộ được các trạng thái quan trọng.
7. Server xác nhận kết quả bắt cá.

Không nên bắt đầu bằng việc xây dựng một thế giới quá rộng hoặc hàng chục loài cá.

**Thứ tự ưu tiên đúng:**

```text
Feel Prototype
    |
    v
Foundation
    |
    v
3D Lake
    |
    v
Fishing Physics
    |
    v
Fish AI
    |
    v
Complete Fishing Loop
    |
    v
Multiplayer
    |
    v
Progression
    |
    v
World Expansion
    |
    v
Production Release
```

Mục tiêu đầu tiên là chứng minh được một tình huống:

> Một người chơi đứng bên hồ, chọn mồi, ném cần, quan sát phao, phát hiện cá ăn mồi, giật cần, cảm nhận lực kéo, điều khiển máy câu và đưa một con cá chép lên bờ. Một người chơi khác ở cùng hồ có thể quan sát toàn bộ quá trình đó.

Nếu trải nghiệm này đủ tốt, đó sẽ là nền tảng để phát triển toàn bộ Ultimate Fishing Journey.
