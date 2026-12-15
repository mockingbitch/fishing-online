# @ufj/web-game

Client web của Ultimate Fishing Journey: React + TypeScript + Vite, render bằng Babylon.js trên WebGL2.

Trạng thái: **Phase 3 – Fish AI (phần client)**: bãi sậy vẽ theo dữ liệu khu vực và dấu hiệu mặt nước (xem mục "Dấu hiệu mặt nước và bãi sậy"); phần này mới chỉ chạy với server giả. Trước đó, Phase 2 – Fishing Simulation: Có hồ 3D, một nhân vật đi bộ và chạy quanh bờ ở góc nhìn thứ ba, và toàn bộ phần nhìn, nghe, bấm của câu phao: cần, dây, phao, camera zoom phao, camera fight, HUD lực căng, âm thanh. Vị trí nhân vật và **mọi kết quả câu cá do server quyết định**; client chỉ gửi ý định và vẽ lại thứ server gửi.

Phần câu cá được dựng với server giả trong tiến trình (`src/net/testing/`), rồi **đã chạy nhiều vòng câu đầy đủ với server Go thật** bằng `scripts/fishing-real.mjs` (trình duyệt thật, sự kiện chuột và phím thật). Những gì lần chạy đó xác nhận và những gì nó làm lộ ra nằm ở mục "Đã kiểm với server thật".

Chưa có: cá nhìn thấy được, camera first-person, hiển thị người chơi khác (kể cả việc họ câu), đăng nhập, chat, inventory.

Hai thứ đang là **hình thế thân**, không phải nội dung cuối:

- **Nhân vật** là một hình nộm dựng từ khối cơ bản (`src/game/player/mannequin.ts`) với chu kỳ đi và chạy tính bằng công thức (`walkCycle.ts`). Chưa có model nhân vật nào được chọn.
- **Cây và lau sậy** là hình dựng bằng code (`src/game/world/vegetation.ts`), vẽ bằng thin instance. Chưa có asset cây. Hình là thế thân, nhưng **vị trí lau sậy là dữ liệu gameplay** (xem dưới).

Đá, gốc cây, khúc gỗ và xô gỗ là asset scan từ quy trình asset. Chúng đang ở trạng thái `checked`, chưa `approved`; client tạm chấp nhận tải cả hai trạng thái (`LOADABLE_STATUSES` trong `src/game/world/props.ts`).

## Lệnh

Cài dependency từ thư mục gốc của repo (`npm install`), sau đó chạy từ gốc với `-w @ufj/web-game` hoặc chạy ngay trong thư mục này:

```bash
npm run dev        # dev server Vite tại http://localhost:5173
npm run build      # tsc --noEmit rồi vite build, kết quả trong dist/
npm run test       # Vitest (không cần GPU)
npm run lint       # ESLint (flat config)
npm run typecheck  # tsc --noEmit
npm run smoke      # kiểm tra bằng Chrome không giao diện; cần dev server đang chạy
```

Muốn đi lại được thì server Go phải chạy (`make db-up` rồi `make server` ở thư mục gốc). Dùng đúng cổng 5173: server chỉ nhận WebSocket từ origin `http://localhost:5173` và `http://127.0.0.1:5173`.

File trong `public/` không sinh ra từ code:

- `public/env/`: ảnh HDR chiếu sáng, ảnh bầu trời và texture mặt đất (Poly Haven, CC0), chép từ `prototypes/feel/public/env/`.
- `public/assets/`: asset scan, xuất bằng `node tools/assets/cli.mjs publish --to apps/web-game/public/assets --include-checked` từ thư mục gốc. Không chép tay vào đây.

### Smoke

`npm run smoke -- [url] [ảnh.png]` dùng `puppeteer-core` với Google Chrome đã cài sẵn (đặt `CHROME_PATH` nếu Chrome nằm chỗ khác). Nó kiểm tra:

- Đúng một canvas, một engine, một WebGL context và một socket game dưới React StrictMode; scene có được vẽ; canvas đổi kích thước theo cửa sổ; FPS được ghi.
- Nhân vật có được vẽ: chụp hai ảnh, một ảnh ẩn nhân vật, rồi so vùng màn hình nhân vật chiếm.
- **Khi có server:** join được, giữ phím S hai giây bằng sự kiện bàn phím thật, rồi kiểm tra **chính xác** điều quan trọng: mọi input có hướng mà client gửi đều được server xác nhận; quãng đường server báo bằng đúng số input đó nhân một bước (`walkSpeedMs / tick_rate_hz`, sai số 2 mm); server không bỏ input nào trong lúc đi đều (`last_input_seq` không nhảy nhanh hơn số tick); không có lần sửa nào; sau khi dừng, nhân vật được vẽ đúng tại vị trí của server. Smoke **không** so quãng đường với tốc độ nhân thời gian đồng hồ: frame dài hơn 0,25 giây chỉ được mô phỏng 0,25 giây (theo thiết kế của vòng lặp), nên máy chậm gửi ít input hơn đồng hồ gợi ý. Nó in ra số frame, thời gian frame nhỏ nhất/trung bình/lớn nhất, thời gian bị cắt, số input không sinh được vì bị cắt, tỉ lệ thời gian mô phỏng trên thời gian đồng hồ, và cảnh báo (không fail) khi tỉ lệ đó dưới 90 %.
- **Khi không có server:** trạng thái là disconnected, có thông báo và nút Retry, và giữ phím không làm nhân vật nhúc nhích.
- Đổi chất lượng sang Low: được lưu vào `localStorage`, engine vẫn chạy, kết nối không đổi.
- Gỡ và gắn lại game: không thừa engine, context hay socket.
- Gợi ý điều khiển hiện cho người mới, còn đó sau khi mới chỉ đi, biến mất sau khi đã đi và xoay camera, được lưu lại và không hiện lại sau khi gắn lại game.
- **File HDR bị chặn** và **file HDR đến chậm 15 giây** (mỗi trường hợp một trang riêng, mở lần lượt sau khi trang chính đã đóng để các trang không chia nhau CPU của bộ render phần mềm, chặn bằng request interception): lớp phủ "Loading the lake…" phải biến mất, nhân vật (vật liệu PBR như địa hình, nước, cây) phải được vẽ trong lúc HDR chưa có; khi bị chặn phải có thông báo nêu "lighting" và game vẫn chạy; khi chỉ chậm thì không được báo lỗi.
- **Một vòng câu cá đầy đủ với server GIẢ** (trang riêng, `?fake`): không có socket game thật nào được mở; không có `AudioContext` trước thao tác đầu tiên và có đúng một sau đó; kéo chuột không ném; giữ rồi thả thì gửi đúng một `CastRequest`; khung zoom phao ở góc phải trên và phao được vẽ đúng chỗ server đặt; dây không xuống dưới đất hay nước; giữ phím đi lúc đang câu không làm nhân vật nhúc nhích; phao được vẽ chìm và nghiêng khi cắn, dòng nhắc không đổi; giật bằng Space gửi đúng một `StrikeRequest`; giữ Space thì server thu dây và `ReelInput` chỉ gửi khi đổi; gần ngưỡng đứt thì cần cong, dây thẳng, thanh lực căng đỏ, có gợi ý; 6 lần bấm Q thành không quá 3 message; kết quả "Landed: Common Carp, 2.4 kg"; đi lại được sau đó; lệnh ném bị từ chối có lời giải thích; tắt tiếng được lưu; mất kết nối giữa chừng thì mọi thứ của câu cá biến khỏi màn hình.
- **Bãi sậy:** có ít nhất 60 bụi, không bụi nào ngoài cung sậy của khu vực, mỗi cung có ít nhất 8 bụi (đọc qua `window.__ufjDebug.reeds()`).
- **Dấu hiệu mặt nước (server giả):** một `BUBBLES` cạnh phao được vẽ (có bong bóng đang sống trên mặt nước); ba dấu hiệu hỏng (tọa độ NaN, loại 9, điểm trên bờ) được đếm riêng từng cái, không vẽ, không làm mất kết nối.
- **Với server thật:** gửi một lệnh ném. Server chưa có câu cá thì client phải tự bỏ sau vài giây, báo cho người chơi và mở khóa di chuyển; server đã có thì thu dây về và kiểm tra người chơi rảnh lại.
- Console không có lỗi. Chỉ bỏ qua lỗi 5xx của `/readyz` và lỗi mở WebSocket khi server không chạy.
- Cuối cùng cài một hệ thống ném lỗi và kiểm tra game dừng có thông báo thay vì đứng im.

`--cpu-throttle=N` làm chậm CPU của trang chính N lần (throttling của Chrome DevTools) để xem việc đi lại ở FPS rất thấp: `npm run smoke -- http://localhost:5173/ --cpu-throttle=4`.

Phần lớn kiểm tra cần `window.__ufjDebug`, chỉ có trên dev server. Thiếu nó thì smoke báo fail; khi kiểm tra bản build production, thêm `--no-debug-hook` để bỏ qua các kiểm tra đó một cách tường minh: `npm run smoke -- http://localhost:4173/ --no-debug-hook`.

## Điều khiển

| Thao tác | Tác dụng |
|---|---|
| W A S D hoặc phím mũi tên | Đi, theo hướng camera đang nhìn |
| Giữ Shift | Chạy |
| Kéo chuột trên màn hình game | Xoay camera quanh nhân vật |
| Lăn chuột | Phóng to, thu nhỏ trong giới hạn; **trong lúc fight** là núm hãm (lăn lên siết) |
| Giữ chuột trái (không kéo) hoặc Space | Lấy đà ném; thả ra là ném theo hướng camera đang nhìn |
| Bấm chuột trái hoặc Space khi phao đã ở dưới nước | Giật cần |
| Giữ chuột trái hoặc Space khi cá đã mắc câu | Thu dây |
| Q / E | Nới / siết hãm một nấc |
| R hoặc nút "Reel in (R)" | Thu dây về, thôi câu (khi đang chờ) |
| Z | Bật, tắt khung zoom phao |

Bảng gợi ý điều khiển có thêm một dòng về đọc mặt nước ("bubbles: carp · tiny rings: tilapia · a slow swirl by the reeds: grass carp"). Khóa lưu "đã xem" đổi thành `ufj.controlsHintDone.2`, nên người đã tắt bảng cũ sẽ thấy bảng mới đúng một lần.

**Bấm hay kéo.** Chuột trái vừa là thao tác chính vừa xoay camera. Một lần bấm trở thành kéo khi con trỏ đi xa hơn **8 px** (khoảng cách thẳng, tính từ chỗ bấm xuống; `fishingConfig.input.dragThresholdPx`). Đã thành kéo thì không ném và không giật cần; camera cũng chỉ bắt đầu xoay sau đúng ngưỡng đó. Hệ quả: giật cần bằng chuột xảy ra lúc **nhả** nút (Space giật ngay lúc ấn). Trong fight, chuột trái luôn là thu dây dù tay có xê dịch; xoay camera lúc đó dùng nút chuột khác.

Không lấy đà được khi đang giữ phím di chuyển (server chỉ nhận lệnh ném của người đứng yên, và cùng nút đó đang dùng để xoay camera lúc đi). Sau một kết quả, nút chính không làm gì trong 0,8 giây để cú bấm cuối của lần giật không ném luôn lần sau.

Người chơi mới thấy một bảng gợi ý nhỏ ở góc phải dưới. Nó biến mất khi người chơi đã đi **và** đã xoay hoặc zoom camera một lần, hoặc khi bấm "Got it", và không hiện lại trên trình duyệt đó (khóa `ufj.controlsHintDone`, lưu bằng cùng helper có `try/catch` với chất lượng đồ họa).

Không dùng pointer lock. Camera tự rút ngắn khi địa hình chắn giữa nó và nhân vật, và không bao giờ xuống dưới mặt đất hay mặt nước. Camera không tránh cây.

## Kết nối server

Dev server proxy `/healthz`, `/readyz`, `/api` và `/ws` (WebSocket) sang server Go tại `http://localhost:8080`. Bản build production không có proxy: nơi triển khai phải tự chuyển các đường dẫn trên về server.

Có hai kết nối độc lập:

1. **Kiểm tra trạng thái qua HTTP** (từ Phase 0): hỏi `/readyz` rồi `/api/v1/version` mỗi 5 giây. Kết quả nằm ở dòng Server trong phần "Show details".
2. **Kết nối game qua WebSocket `/ws`**: frame nhị phân, mỗi frame một message Protobuf. Kiểu message lấy từ code sinh ra của `@ufj/game-protocol`; client không khai báo lại message nào.

### Vòng đời kết nối game (`src/net/gameClient.ts`)

`idle → connecting → joined | rejected | disconnected`. Không tự kết nối lại: người chơi bấm Retry, và mỗi lần Retry mở một kết nối mới.

| Trạng thái | Khi nào |
|---|---|
| connecting | Đã mở socket, đã gửi `JoinSession` (phiên bản protocol V3, id khu vực, `no_takeover`, `game_data_sha256`: hash của game-data mà bản build nhúng vào) |
| joined | Nhận `Welcome` hợp lệ. `Welcome.players` gồm mọi người trong phiên **kể cả người vừa vào**; client giữ danh sách theo `player_id` nên không ai bị đếm hai lần |
| rejected | Nhận `JoinRejected`: `session-full`, `protocol-version`, `unknown-zone`, `invalid-name`, `already-playing`, `game-data-mismatch`, `unspecified` |
| disconnected | Xem bảng dưới |

| Lý do disconnected | Khi nào |
|---|---|
| `connect-failed` | Socket đóng trước khi server trả lời, hoặc không mở được. Trình duyệt không cho biết lý do socket không mở được, nên server tắt và server từ chối kết nối mới (HTTP 429 hoặc 503) hiện cùng một câu: "It may be down or busy; try again in a moment." |
| `join-timeout` | Quá 6 giây không có `Welcome`/`JoinRejected`, hoặc server đóng với mã 4001 |
| `closed` | Server đóng kết nối sau khi đã join (kể cả mã 1000) |
| `timeout` | Đã join nhưng 5 giây không nhận được trạng thái của **chính mình**. Snapshot không chứa người chơi này không được tính, nên client không thể đứng "Connected" mà đóng băng |
| `protocol-error` | Frame không giải mã được, frame dạng text, `Welcome` có tick rate ngoài 1–240 Hz, thiếu trạng thái của chính mình hoặc sai khu vực, vị trí không hữu hạn |
| `server-shutdown` | Mã đóng 1001 |
| `slow-connection` | Mã đóng 4002 |
| `idle` | Mã đóng 4003: server không nghe thấy gì từ tab này trong 30 giây. Câu hiện ra: "You were away for a while and the server freed your place. Press Retry to come back." |
| `refused-by-server` | Mã đóng 1007, 1008, 1009 |

Message có payload client không biết thì bỏ qua, để server mới hơn không làm hỏng client cũ.

**Phiên bản game-data (Phase 7, `docs/design/phase-7-game-data-version.md`).** Plugin `scripts/gameDataHashPlugin.mjs` tính hash của 5 file game-data mà bundle nhúng vào (qua alias của `vite-alt` nếu có), cung cấp nó qua module ảo `virtual:ufj-game-data-hash` (`src/net/gameDataVersion.ts`) và ghi `dist/game-data.sha256` lúc build để bước deploy so với `GET /api/v1/version` `.gameDataSha256`. Server từ chối hash lệch bằng `game-data-mismatch`. Với `game-data-mismatch` và `protocol-version`, biểu ngữ hiện câu trung tính "The game was updated. Reload the page. If this message comes back, the server is still updating: wait a minute." và nút Reload (điều hướng tới cùng trang kèm `v=<thời điểm>`, giữ các query khác), không có Retry; `Reconnector` thử join lại mỗi 20 giây trong 5 phút (giả định, `reconnectConfig.updateRetryMs`/`updateRetryWindowMs`) rồi dừng. Bản dev in hash bằng `console.warn` và đặt ở `window.__ufjDebug.gameDataSha256`. `vite-alt` chạy với server fixture phải có `UFJ_GAME_DATA_DIR=<thư mục dữ liệu của server, đường tuyệt đối>`.

Sau khi join, client gửi `Ping` mỗi 2 giây bằng timer, không phụ thuộc vòng render. Số "Ping (best)" trên bảng là **giá trị nhỏ nhất của 5 lần đo gần nhất**: một lần đo gồm cả thời gian Pong chờ trang xử lý (tới một frame), nên lấy nhỏ nhất mới gần với phần của mạng. Số này chỉ để hiển thị; không logic nào dùng nó.

**Tab bị ẩn lâu.** Trình duyệt bóp timer của tab ẩn lâu xuống khoảng một lần mỗi phút, và vòng render dừng hẳn, nên client không gửi được gì trong hơn 30 giây và server đóng kết nối với mã 4003. Đây là hành vi được chấp nhận: người đi vắng trả lại chỗ trong phiên 8 người. Khi quay lại, người chơi thấy câu ở dòng `idle` và bấm Retry.

**Lỗi dừng game.** Khi một frame ném lỗi và game dừng, client rời phiên ngay (`LeaveSession`, đóng socket, dừng timer) trước khi hiện thông báo lỗi, để tab đã chết không giữ một chỗ trong phiên.

Tên hiển thị được kiểm tra theo đúng luật của server (`src/net/displayName.ts`, đối chiếu `services/server/internal/session/name.go`): chuẩn hóa NFC rồi cắt khoảng trắng, 1–20 code point, chỉ ký tự in được, không ký tự vô hình (variation selector, nhóm default-ignorable, U+2800), có ít nhất một chữ cái hoặc chữ số, không bắt đầu bằng dấu kết hợp và không quá 3 dấu kết hợp liền nhau. Hai phía dùng bảng Unicode của runtime riêng nên có thể lệch ở ký tự mới; server là bên quyết định. Chưa có ô nhập tên; tên mặc định là `Angler`.

Danh sách người chơi và trạng thái mới nhất của từng người được giữ trong `GameClient.players` cho Phase 4. Phase 1 **không vẽ người chơi khác**.

### Di chuyển: dự đoán và hòa giải (`src/game/player/`)

Client không quyết định vị trí. Nó gửi input, dự đoán kết quả để nhân vật phản hồi ngay, rồi sửa theo server.

- **Một input mỗi tick của server.** `InputPacer` suy ra từ `tick_rate_hz` trong `Welcome` và bước cố định của vòng lặp (1/60 giây) xem bước nào đến lượt sinh input. Với 30 Hz là mỗi hai bước; tỉ lệ không chia hết (25 Hz) hay tick nhanh hơn vòng lặp (90 Hz) vẫn cho đúng số input mỗi giây vì nó đếm bước chứ không cộng dồn số thực.
- **Dự đoán.** Mỗi input được đánh số từ 1, gửi bằng `PlayerMove` và áp dụng ngay bằng `stepMovement` tham chiếu của `@ufj/game-data/movement`. Không có bản cài đặt di chuyển thứ hai. Hướng và góc quay được làm tròn về float32 trước khi dự đoán, vì đó là giá trị server nhận được.
- **Hòa giải.** Với mỗi snapshot: lấy trạng thái của server, bỏ các input có `seq <= last_input_seq`, chạy lại các input còn lại. Vị trí mô phỏng luôn bằng đúng kết quả này.
- **Hàng đợi input là việc của server.** Server giữ một hàng đợi ngắn làm bộ đệm jitter (tối đa 10). Khi hàng đợi sâu hơn 2 input suốt 15 tick liền, hoặc bị tràn, server tự bỏ các input cũ nhất; input bị bỏ không bao giờ được áp dụng và `last_input_seq` nhảy qua chúng. Client **luôn gửi đúng một input mỗi tick và không tự nhịn input để xả hàng đợi** (`game.proto` cấm điều đó); nó chỉ cần chịu được chỗ nhảy cóc, và sẽ bị kéo lùi đúng bằng quãng các input bị bỏ. Sau một đợt dồn, độ trễ input dừng ở mức 2 tick, không về 0.
- **Làm mượt chỉ ở hình ảnh.** Chênh lệch do một lần sửa được giữ thành một độ lệch của vị trí *vẽ*, giảm dần với hằng số thời gian 0,1 giây. Lệch quá 3 m thì hiện ngay. Chênh dưới 0,1 mm là sai số làm tròn float32 của snapshot, không tính là lần sửa.
- **Nội suy khi vẽ.** Vị trí vẽ nội suy giữa hai tick mô phỏng bằng `alpha` của vòng lặp, nên chuyển động mượt ở mọi FPS.
- **Giới hạn bộ đệm.** Tối đa 2 giây input chưa được xác nhận (60 input ở 30 Hz). Khi đầy, client **ngừng sinh input**: nhân vật đứng yên cho tới khi server xác nhận tiếp. Không input nào bị bỏ, nên việc chạy lại luôn chính xác. Server im lặng 5 giây thì kết nối chuyển sang `timeout`.
- **Không flush dồn.** Frame dài hơn 0,25 giây bị cắt, nên sau khi tab bị treo client gửi tối đa 8 input một lúc, không bao giờ gửi bù cả đoạn bị treo.
- **Không có server thì không đi được.** Chưa join hoặc mất kết nối: nhân vật đứng yên và có thông báo kèm nút Retry.
- **Mất kết nối thì quay về vị trí server đã xác nhận.** Các input chưa được xác nhận coi như chưa xảy ra: vị trí mô phỏng đặt lại về trạng thái cuối cùng server gửi, bộ đệm input bị xóa, và nhân vật được vẽ trượt nhẹ về đó (lệch trên 3 m thì hiện ngay). Trước lần join đầu tiên nhân vật được vẽ ở điểm spawn đầu tiên để cảnh không trống; đó không phải vị trí thật.

Quy ước góc quay: `yaw = 0` nhìn về `+z`, tăng dần về `+x`; hướng nhìn là `(sin yaw, cos yaw)`.

## Câu cá (`src/game/fishing/`, `src/game/audio/`)

Bất biến: client không tính kết quả nào và không dự đoán câu cá. Không có lực căng, hãm, sức cá, thời điểm cắn, mắc câu hay bắt được nào được tính ở client. Hai thứ duy nhất được "mô phỏng" là hình dạng dây và độ cong cần, và chúng **nhận** lực căng cùng vị trí từ server; kết quả của chúng chỉ đi tới GPU.

### Luồng dữ liệu

```text
DOM (chuột, phím) → FishingInput → FishingSession ──CastRequest / StrikeRequest / ReelInput / RetrieveRequest──▶ server
                                        ▲
server ──WorldSnapshot.fishing / CastRejected / BiteSignal / FishingResult──▶ GameClient.onFishing
                                        │
                              FishingViewState (chỉ ghi lại điều server nói)
                                        │  mỗi frame
                                  FishingFrame ──▶ FishingScene (cần, dây, phao, gợn, zoom)
                                               ──▶ camera fight   ──▶ HUD (DOM ref)   ──▶ âm thanh
```

| File | Việc |
|---|---|
| `fishingInput.ts`, `pressGesture.ts` | Chuột và phím thành sự kiện; phân biệt bấm với kéo; cộng dồn lăn chuột thành nấc hãm |
| `fishingSession.ts` | Đổi input thành bốn message; giữ `FishingViewState`; điền `FishingFrame` mỗi frame; khóa di chuyển |
| `viewState.ts` | Trạng thái câu cá suy ra **chỉ** từ message của server, cộng một điều client biết trước: nó vừa gửi lệnh ném |
| `serverClock.ts`, `floatPose.ts` | Đồng hồ tick của server giữa hai snapshot; nội suy phao giữa hai snapshot |
| `reelSender.ts` | Khi nào đáng gửi `ReelInput` |
| `rope.ts`, `rodShape.ts` | Hình dạng dây (Verlet + ràng buộc khoảng cách, tức XPBD với compliance 0) và đường cong của cần |
| `fishingScene.ts`, `dynamicTube.ts` | Phần Babylon: cần, dây, phao, gợn nước, bóng cá, camera zoom phao |
| `hudModel.ts`, `fishingHud.ts` | Ánh xạ thuần từ frame sang chữ và phần trăm; ghi vào DOM, chỉ ghi cái thay đổi |
| `audio/audioParams.ts`, `audio/fishingAudio.ts` | Ánh xạ thuần từ trạng thái fight sang tham số synth; tổng hợp âm bằng Web Audio |
| `fishingConfig.ts`, `gear.ts` | Hằng số trình bày và input (đều là giả định, chưa playtest); số của bộ đồ mặc định đọc từ `@ufj/game-data` |

### Message gửi đi

- **`CastRequest{yaw, power}`**: giữ nút để lấy đà từ 0 lên 1 trong 1,1 giây (có thanh lực), thả ra là gửi. `yaw` là hướng camera, làm tròn float32; nhân vật quay về hướng đó. Server từ chối lệnh ném (`REASON_MOVING`) nếu người chơi vừa di chuyển ở tick trước hoặc còn input có hướng trong hàng đợi, nên lệnh chỉ được gửi sau khi **server đã xác nhận 2 input đứng yên** sau input có hướng cuối cùng (`PlayerSimulation.stillInputsAcknowledged`); thả nút ngay sau khi dừng đi thì lệnh được giữ lại vài tick rồi mới gửi, không bị bỏ. Đếm input đã *gửi* là không đủ: sau một frame chậm, cả loạt input nằm trong hàng đợi của server và được áp dụng mỗi tick một cái. Server cũng từ chối lệnh ném gửi sớm hơn `cast.cooldownS` (1 giây, đọc từ `@ufj/game-data/fishing`) sau khi lần ném trước kết thúc (`REASON_TOO_SOON`); client giữ lệnh cho tới khi qua khoảng đó cộng 0,15 giây. Khoảng này đếm theo đồng hồ thật, không theo thời gian mô phỏng: ở FPS rất thấp thời gian mô phỏng chạy chậm hơn đồng hồ của server, và một lần bấm sau cooldown từng bị bỏ qua (smoke ở 1,6–4 FPS bắt được). Không bao giờ gửi `yaw` hay `power` không hữu hạn.
- **`StrikeRequest`**: một lần cho mỗi lần bấm, cách nhau ít nhất 0,4 giây.
- **`ReelInput{reeling, drag_steps}`**: chỉ gửi khi trạng thái giữ nút đổi hoặc có nấc hãm; nhiều nấc dồn vào một message (tối đa 4; server kẹp tổng mỗi tick ở 5); hai message cách nhau ít nhất 0,1 giây. Nấc chờ quá 12 thì bỏ.
- **Hòa giải cờ thu dây.** `FishingState.reeling` là điều server tin. Nếu nó lệch với cờ client gửi lần cuối quá 0,4 giây (12 tick, dài hơn một vòng đi về bình thường nên độ trễ không tự kích hoạt), client gửi lại trạng thái hiện tại. Mạng rất chậm thì nhiều nhất thừa một message lặp, không thành chuỗi.
- **Mỗi frame vẽ, không phải mỗi bước cố định.** Mọi thứ gửi trong một frame tới server trong cùng một tick, dù frame đó chạy bao nhiêu bước cố định (frame 250 ms chạy 15 bước). Nên trong một frame: strike, retrieve hay cast đi một mình, và nhiều nhất một `ReelInput`. Với server gộp message trong tick thì điều này không còn bắt buộc, nhưng client đúng với cả bản server bỏ message thừa.
- **`RetrieveRequest`**: phím R hoặc nút, chỉ khi phao đang ở dưới nước.

Tần suất: lúc câu, client gửi mỗi tick một `PlayerMove` đứng yên (server vẫn lấy mỗi tick một input của người đang câu), nhiều nhất 10 `ReelInput` mỗi giây và một `Ping` mỗi 2 giây: khoảng 40 trên giới hạn 60 message mỗi giây. Test đo đúng con số này với input tệ nhất.

### Khóa di chuyển

Từ lúc thả nút ném cho tới khi server nói người chơi rảnh lại (`CastRejected`, `FishingResult`, hoặc snapshot không còn mục câu cá sau khi lệnh ném đã được xác nhận), mọi `PlayerMove` có hướng bằng 0 và hướng mặt là hướng ném; không có bước di chuyển nào được dự đoán. Lệnh ném không được trả lời trong 3 giây thì client tự bỏ, báo "The server did not answer the cast…" và mở khóa, để người chơi không bao giờ bị kẹt (đây là điều xảy ra với server Phase 1).

### Thứ tự message mà `FishingViewState` chịu được

`FishingResult` đến trước hay sau snapshot đã bỏ mục câu cá; snapshot còn mục câu cá ngay sau kết quả; kết quả hoặc lời từ chối đến hai lần; `BiteSignal` đến trước snapshot báo BITING, đến lặp hoặc cũ hơn; snapshot không có mục câu cá khi lệnh ném còn đang trên đường; mục câu cá xuất hiện khi client đã bỏ cuộc chờ; phase lạ; mất kết nối giữa chừng. `BiteSignal` và `FishingResult` của người khác bị lọc ở `GameClient`; Phase 2 không vẽ việc câu của người khác.

Số không hữu hạn hoặc quá lớn trong `FishingState` (trên 10⁶ cho vị trí, lực, tốc độ; trên 100 cho độ lệch phao) là lỗi protocol và ngắt kết nối, giống vị trí NaN ở Phase 1.

### Phao

Server gửi tư thế phao trong từng `FishingState` (`float_dy`, `float_dx`, `float_tilt`), mỗi tick một giá trị; client **không bao giờ biết giá trị tương lai** (`BiteSignal` chỉ là mốc "có cá đến"). Client vẽ chậm một tick và nội suy giữa hai snapshot mới nhất bằng đồng hồ tick; snapshot tiếp theo đến trễ thì phao đứng ở giá trị mới nhất chứ không chạy tiếp, nên một cú chìm không bao giờ được vẽ sâu hơn server nói. Phao chìm quá 1,5 cm thì có gợn nước và tiếng "plip". Dòng nhắc trên HUD giống hệt nhau ở WAITING và BITING: phao là tín hiệu duy nhất.

`float_dx` dương là lệch về **bên phải** của người câu khi nhìn ra phao, tức dọc theo `(cos yaw, −sin yaw)` với hướng ném `(sin yaw, cos yaw)` (`game.proto`); đã đối chiếu với server thật ở ba hướng ném khác nhau.

### Cần và dây

- Cần dựng bằng code, cầm ở tay phải của hình nộm. Độ cong = `tension_n / powerN` của cần trong game-data (kẹp 0..1); đầu cần bị kéo về phía dây tối đa 1,5 m. Có động tác vung khi ném và giật khi strike (phản hồi cho nút bấm, không phải tin từ server).
- Dây là 24 đoạn. Đầu vào: vị trí đầu cần, vị trí phao (hoặc điểm dây xuống nước phía trên cá), và độ căng 0..1 suy từ `tension_n`. Dây chùng thì võng và nằm trên mặt nước; dây căng thì nhẹ đi và được kéo về đường thẳng. Dây không xuống dưới mặt đất và không chìm dưới mặt nước: dây chùng nằm nổi trên mặt nước 1 cm (nước đục, chìm là mất hình; lần chạy với server thật cho thấy đoạn dây nằm trên nước biến mất khi cho phép chìm 5 cm).
- Ổn định ở mọi FPS: bước cố định 1/60 giây, tối đa 8 bước mỗi frame; quãng một điểm đi được mỗi bước bị chặn; đầu dây nhảy quá 4 m hoặc có số không hữu hạn thì trải lại dây thẳng giữa hai đầu.
- Không có gì đọc ngược từ dây hay cần ra: không lực, không chiều dài, không gửi gì lên server.

### Camera

- **Zoom phao**: khung hình trong hình ở góc phải trên, có viền và nhãn "Float", bật khi phao ở dưới nước (WAITING, BITING), tắt bằng Z. Camera đứng trên đầu nhân vật, nhắm vào **điểm neo** của phao nên phao trôi ngang thì thấy được. Bề ngang mặt nước trong khung lấy theo quãng trôi ngang xa nhất của các loài trong game-data cộng 0,5 m mỗi bên (hiện là 3 m: trắm cỏ kéo phao đi 1 m; với 2,4 m của prototype phao chạm mép khung trên server thật); nhân vật và cần nằm ở layer riêng mà camera này không vẽ. Chất lượng Low dùng khung nhỏ hơn (24 % × 27 % thay vì 30 % × 34 %), phao vẫn cùng kích cỡ trong khung.
- **Fight**: camera quay ra sau nhân vật, lệch một bên so với đường tới cá, nhìn vào điểm cách nhân vật một phần quãng tới cá, và lùi ra khi cá xa. Rung khi lực căng vượt 80 % ngưỡng đứt. Hết fight camera đứng yên tại chỗ.
- Khi bloom và FXAA bật, pipeline hậu kỳ gắn vào cả hai camera, vì tone mapping nằm trong pipeline; bỏ một camera ra thì nó vẽ cùng cảnh với màu khác.

### HUD

Cấu trúc do React vẽ một lần (`ui/FishingHud.tsx`); mọi giá trị do game ghi qua DOM ref. Gồm thanh lực căng (phần tô, vùng chùng, vạch hãm, vùng đứt lớn dần khi `break_n` giảm), số hãm, dây đã ra trên sức chứa, thanh lực ném, dòng nhắc theo phase, gợi ý, thẻ kết quả, thông báo lệnh ném bị từ chối.

Gợi ý lúc fight, theo thứ tự ưu tiên: sắp hết dây (trên 85 % sức chứa) → sắp đứt (lực căng trên 85 % ngưỡng) → đang mài dây (`wearing`) → dây chùng (dưới `slackTensionN`) → cá đuối (`exhausted`) → cá nặng, hãm trượt trong lúc đang thu.

**Ngôn ngữ giao diện là tiếng Anh** cho toàn bộ UI, như phần đã có; tên loài lấy `nameEn` trong game-data. Chưa có i18n.

### Âm thanh

Mọi âm đều tổng hợp bằng Web Audio, không có file: tiếng hãm lách cách theo `slip_speed_ms`, tiếng máy theo `reel_speed_ms`, âm căng dây từ 65 % ngưỡng đứt, tiếng nghiến khi `wearing`, tiếng nước nền, và các âm một lần (vung cần, phao chạm nước, plip, mắc câu, cá quẫy, bắt được, đứt dây, sổng cá, giật hụt, mất mồi). `AudioContext` chỉ được tạo ở thao tác đầu tiên của người chơi; trước đó không có gì tồn tại và không có gì phát. Nút Sound trong bảng trạng thái lưu ở `localStorage` (khóa `ufj.muted`); khi tắt tiếng thì không tạo `AudioContext`. `dispose()` dừng mọi nguồn, hủy các nốt đang hẹn và đóng context.

### Server giả cho câu cá

`net/testing/fakeFishing.ts` phát lại một kịch bản viết tay: bay 27 tick, chờ, cắn (tư thế phao tính từng tick, chỉ tư thế của tick đó ra khỏi server giả), cửa sổ giật, rồi một cuộc fight gồm các chặng có số liệu đặt sẵn để đưa mọi trạng thái HUD lên màn hình. Nó **không chứa mô hình fight**: không có cá, không có lực. Có các móc cho test: giữ kịch bản ở một điểm, từ chối lệnh ném kế tiếp, không trả lời lệnh ném, kết thúc fight với kết quả chỉ định.

Chạy thử bằng tay: mở `http://localhost:5173/?fake` (thêm `&lag=80` để có trễ 80 ms mỗi chiều). Cờ này chỉ có ở bản dev: `main.tsx` nạp server giả sau `import.meta.env.DEV`, bản build production không chứa nó (kiểm bằng cách tìm chuỗi trong `dist/`). Điều khiển kịch bản qua `window.__ufjDebug.fake`.

`node scripts/fishing-shots.mjs <thư mục> [low|high]` chạy một vòng câu với server giả và lưu ảnh từng giai đoạn để người xem.

### Đã kiểm với server thật

`node scripts/fishing-real.mjs <thư mục> [--plan=land,photo,early,walkcast,walktap,idle,maxdrag,drift,...]` mở game với server Go thật, ném bằng chuột và phím thật, **phản ứng với tư thế phao mà client đang vẽ** (chìm 7 cm, nằm ngang, hoặc nghiêng và đang chìm; trễ phản xạ 180 ms), đánh cá bằng giữ nút, lăn chuột và Q/E, và ghi lại mọi thứ đi qua WebSocket bằng một bộ đọc protobuf riêng trong trang (không qua code giải mã của client). Nó in từng lần đổi phase kèm tick, từng message câu cá client gửi, số message mỗi giây, rồi một bảng đối chiếu; ảnh chụp và `wire.json` nằm trong thư mục kết quả.

Kết quả trên bản server Phase 2 đầu tiên (trước khi có `REASON_TOO_SOON` và gộp message), 3–5 FPS trên SwiftShader:

| Điều | Thấy trên dây |
|---|---|
| Thứ tự trong một tick | 18/18 `BiteSignal`, 21/21 `FishingResult` và 1/1 `CastRejected` đến trước snapshot thể hiện thay đổi |
| `phase_ticks` | CASTING bắt đầu ở 1; WAITING, BITING, FIGHTING ở 0. Snapshot WAITING đầu tiên đến sau snapshot CASTING đầu tiên đúng 26 tick, cả 21 lần |
| `BiteSignal.start_tick` | bằng tick của snapshot BITING đầu tiên; message không có trường nào khác |
| Strike | 15/15 được trả lời trong 1–3 tick, không cái nào mất; không bao giờ có message câu cá khác trong cùng tick |
| Di chuyển khi câu | 0 tick vị trí đổi; 0 `PlayerMove` có hướng được gửi dù giữ W; đi lại được ngay sau kết quả |
| Hãm và cờ thu dây | hãm giữ nguyên qua các lần ném (24 → 24, 45 → 45 N); `reeling` là `true` lúc kết thúc thì lần ném sau bắt đầu bằng `false` |
| `float_dx` | dương thì phao được vẽ lệch đúng chừng đó mét về bên phải người câu, ở yaw 0, 0,25 và 0,58; âm thì phao nằm bên trái trong khung zoom |
| Dây và cần lúc fight | đầu dây trùng vị trí cá server gửi (lệch 0,00 m); cần quay về phía cá ở mọi mẫu |
| Kết quả đã tạo ra | bắt được trắm cỏ, chép, rô phi; giật sớm; giật muộn; mất mồi; sổng cá (không thu dây); đứt dây do hãm quá chặt; thu dây về |
| Tần suất gửi | trung bình 28 message/giây, giây bận nhất 39, trên giới hạn 60 |

Hai chỗ client sai và đã sửa, đều có test:

- **Ném ngay sau khi đi, ở FPS thấp, bị `REASON_MOVING`.** Luật cũ đếm 4 input đứng yên đã *gửi*; server từ chối (lệnh gửi 7 tick sau input có hướng cuối cùng) vì các input có hướng của frame trước vẫn còn trong hàng đợi của nó. Luật mới chờ server *xác nhận*; chạy lại, 3/3 lần chạm nút ngay sau khi đi được nhận (lệnh rời client 10–12 tick sau input có hướng cuối cùng).
- **Khung zoom phao hẹp.** Trắm cỏ kéo phao đi 1 m, sát mép khung 2,4 m. Bề ngang giờ lấy theo game-data.
- **Dây nằm trên nước không thấy được.** Dây chùng được phép chìm 5 cm dưới mặt nước đục nên biến mất suốt lúc chờ cá; giờ nó nổi trên mặt nước.
- **Nhiều message câu cá trong một tick ở FPS thấp.** Một frame chậm chạy nhiều bước cố định và gửi tới 3 `ReelInput` cùng lúc; giờ giới hạn tính theo frame.

Một chỗ server giả sai và đã sửa: nó cho phao bay 27 tick giữa hai snapshot, server thật là 26.

**Độ trễ nhìn thấy phao chìm.** Tư thế phao đến mỗi tick và được vẽ chậm một tick. Đo ở 3–4 FPS (frame 230–320 ms): từ lúc snapshot có phao chìm 7 cm đến trang cho tới frame đầu tiên vẽ nó là 5–190 ms, cộng thời gian frame đó hiện lên màn hình. Ở 30–60 FPS con số theo thiết kế là 33 ms (một tick nội suy) cộng nhiều nhất một frame (17–33 ms), tức 50–70 ms; phần này suy từ code và test, **chưa đo trên GPU thật**. Cửa sổ giật của rô phi dài khoảng 0,7 giây (0,5 giữ + 0,1 chìm + 0,1 dư): với phản xạ 200–300 ms và thêm 60–100 ms nếu giật bằng chuột (xảy ra lúc nhả nút), người chơi còn dư khoảng 0,2–0,4 giây ở 30–60 FPS. Ở 4 FPS công cụ (trễ 180 ms) vẫn mắc được 4 trong 5 con rô phi, với lệnh giật tới server 0,47–0,67 giây sau khi phao bắt đầu chìm; lần thứ năm tới sau 0,70 giây và trượt (MISS_LATE). Một người ở 4 FPS sẽ trượt thường xuyên.

## Dấu hiệu mặt nước và bãi sậy (Phase 3)

Cá vẫn không nhìn thấy được (nước đục). Thứ duy nhất người chơi có để biết dưới nước có gì là **bãi sậy** và **dấu hiệu mặt nước**. Thiết kế ở `docs/content/fish-ai/phase-3-fish-ai.md`.

**Chưa có gì ở mục này được kiểm với server Phase 3 thật**: lúc viết, server trên :8080 còn là bản Phase 2 và không gửi dấu hiệu.

### Bãi sậy vẽ theo dữ liệu

Trắm cỏ sống trước bãi sậy, nên sậy không còn là trang trí: client vẽ sậy **đúng trong** các cung `features.reedArcs` của khu vực trong `@ufj/game-data/zones` và không ở đâu khác. Góc tính quanh tâm hồ, 0° dọc +x, tăng về +z; cung có `fromDeg > toDeg` đi qua 0°. Việc "góc này có thuộc cung không" dùng thẳng `arcContains` của `@ufj/game-data/validate`.

- `placeReeds(world, arcs, seed)` chia mỗi cung thành các ô đều nhau (0,9 bụi mỗi mét bờ), mỗi ô một bụi, lệch ngẫu nhiên trong ô theo seed. Vì thế bãi không có khoảng trống dọc chiều dài và vị trí không đổi giữa các lần chạy.
- Thứ tự kết quả được xen kẽ (dãy van der Corput theo số ô), nên chất lượng Low, vốn chỉ vẽ nửa đầu danh sách, vẫn phủ đều mọi cung.
- Bụi sậy đứng trong nước, cách bờ 0,7–3,2 m, không bao giờ trên dải đi được, và cách mọi điểm spawn ít nhất 11 m (cung nào trùm lên điểm spawn thì bị cắt bớt ở đó).
- Với dữ liệu hiện tại: 135 bụi trong 6 cung (đông 35, đông bắc 18, bắc 15, tây bắc 19, tây nam 20, đông nam 28), 0 bụi ngoài cung. Hàm đặt sậy theo sóng sin cũ đã bị xóa.

### Dấu hiệu mặt nước

Server gửi `SurfaceSign {x, z, kind, intensity, tick}` cho người đứng đủ gần. Client vẽ mỗi dấu hiệu thành một hiệu ứng ngắn tại đúng chỗ đó rồi quên nó: **không có trạng thái gameplay, không gửi gì về server, không có mũi tên, chấm bản đồ hay chỉ dẫn nào đánh dấu dấu hiệu cho người chơi**. Nhìn ra chúng là kỹ năng.

| Loại | Hình | Tiếng |
|---|---|---|
| `DIMPLES` (rô phi) | 5 vòng nhỏ (Low: 3), nở tới 0,4 m, nổi lần lượt trong 0,7 giây trong một cụm bán kính 0,45 m; mỗi vòng tan sau 0,55 giây | bốn tiếng tách cao, nhẹ |
| `BUBBLES` (chép) | một mảng bọt nhạt rộng khoảng 1 m, trên đó 14 bong bóng 7–11 cm (Low: 8) nổi và vỡ trong hơn 2 giây | bảy tiếng bụp trầm, rải trong 2 giây |
| `SWIRL` (trắm cỏ) | một vòng mảnh loang chậm tới 2,4 m trong 2,8 giây, bên trong có một vệt hình dấu phẩy quay | tiếng nước lật trầm, không cao độ |

`intensity` làm mọi thứ to và sáng hơn (cỡ ×1,0 ở 0,6 và ×1,3 ở 1,0) và tiếng to hơn. Từ 0,85 trở lên là cá bị động (luật G5 của thiết kế, luôn là `SWIRL`): thêm một vòng thứ hai loang tới 3,6 m, bốn vòng nhỏ bắn ra quanh đó, vệt quay nhanh gấp hơn hai lần, và tiếng có thêm cú quẫy.

Ba loại dùng các hình khác nhau (vòng nhỏ dày; bong bóng và mảng bọt; vòng rộng mảnh và vệt cong) nên không loại nào dùng chung hình với loại khác, kể cả ở Low; test kiểm đúng điều này cho cả hai mức.

- `signs/signIntake.ts`: nhận message, bỏ qua và **đếm** cái không vẽ được (tọa độ hoặc cường độ không phải số; điểm không nằm trên mặt hồ, gồm cả số cực lớn; loại lạ) mà không ngắt kết nối; tối đa 32 dấu hiệu chờ và 6 dấu hiệu bắt đầu mỗi frame, phần thừa của một đợt dồn bị bỏ. Sau lỗi dừng game thì không nhận gì nữa; mất kết nối thì bỏ cái đang chờ.
- `signs/signField.ts`: toàn bộ trạng thái hiệu ứng là số trong mảng cố định (124 ô: 28 vòng nhỏ, 12 vòng rộng, 72 bong bóng, 6 mảng bọt, 6 vệt cong). Mỗi nhóm là vòng đệm: đầy thì ô cũ nhất bị dùng lại, nên không đợt dồn nào vượt được trần. Không cấp phát gì sau khi khởi tạo.
- `signs/surfaceSigns.ts`: mỗi ô một mesh nhỏ tạo sẵn, bật tắt và co giãn mỗi frame; mesh nằm ở layer mặc định nên **khung zoom phao cũng thấy** dấu hiệu rơi trong tầm của nó. `dispose()` giải phóng mesh và hai vật liệu.
- `signs/signAudio.ts` và `audio/fishingAudio.ts`: mỗi loại một âm tổng hợp rất nhỏ (cao nhất 0,09 ngay cạnh người chơi), giảm theo khoảng cách (còn một nửa ở 9 m, im hẳn ngoài 1,25 × `viewM`, hiện là 25 m) và lệch trái phải theo hướng camera. Tuân theo nút Sound; không có gì phát trước thao tác đầu tiên.

**Nhìn thấy được tới đâu** (ảnh từ `node scripts/sign-shots.mjs <thư mục>`, camera góc nhìn thứ ba mặc định, 1280×720, đồng hồ hiệu ứng dừng ở một thời điểm cố định). Server chỉ gửi dấu hiệu cho người đứng cách nó dưới `fishAi.signs.viewM` trong `@ufj/game-data/fishing`, hiện là **20 m**; con số này được hạ từ 30 m sau lượt ảnh đầu, vì ở 30 m không loại nào dễ thấy và `BUBBLES` gần như không thấy. Script đọc `viewM` từ dữ liệu và chụp ở một nửa, ba phần tư và sát mép.

| Loại | 10 m | 15 m | 19,5 m (mép vùng được gửi) |
|---|---|---|---|
| `DIMPLES` | rõ: cụm vòng nhỏ | rõ: hai vòng nhỏ sáng | thấy được: một vệt sáng nhỏ, nét |
| `BUBBLES` | rõ: mảng nhạt lốm đốm | thấy được: mảng nhạt dẹt, một hai chấm | yếu nhất: một vệt nhạt mờ; thấy nếu đang nhìn về phía đó, dễ bỏ sót (Low: mờ hơn nữa) |
| `SWIRL` | rõ: hai vòng lồng nhau | rõ: viền oval | thấy được: viền oval mảnh |
| `SWIRL` cường độ 1,0 | (chưa chụp) | rõ, đậm hơn hẳn bản thường | rõ, vẫn đậm hơn hẳn |

Nhận xét thật, cho cả High và Low (Low không có FXAA nên nét hơn nhưng ít phần tử hơn):

- Tới 15 m cả ba loại phân biệt được trên ảnh tĩnh.
- Ở mép 19,5 m: `SWIRL` khác hẳn (viền vòng). `DIMPLES` là đốm nhỏ, sáng, nét; `BUBBLES` là vệt rộng hơn, dẹt và mờ. Hai thứ này **khác nhau nhưng `BUBBLES` yếu**: người đang nhìn đúng chỗ thì phân biệt được, người liếc qua có thể không thấy vệt bọt. Khi chuyển động chúng còn khác nhịp (vòng nổi rồi tắt trong khoảng 1 giây, so với mảng bọt đọng hơn 2 giây); điều này chưa được người thật kiểm.
- Tôi không phóng to hiệu ứng: bong bóng 7–11 cm và vòng 0,4 m đã là cỡ lớn nhất còn trông tự nhiên.
- Một `BUBBLES` cách phao dưới 1,5 m thì hiện rõ trong khung zoom phao (ảnh `smoke-fishing-sign.png`).
- **Hệ quả của 20 m với quãng ném 10–25 m:** phao ném xa hơn khoảng 20 m thì dấu hiệu gần mồi (vệt bọt của con chép đang tới, cú xoáy khi cá chạy) rơi ngoài tầm và **không được gửi cho chính người ném**. Từ điểm spawn đó là mọi cú ném với lực trên khoảng 0,65. Đây là việc của thiết kế và server; client chỉ vẽ cái nó nhận.

### Chữ trên HUD

Dòng nhắc lúc chờ đổi thành "Watch the float and the water · …": nó không còn ngụ ý là chưa có gì xảy ra. Không có phần tử HUD nào về dấu hiệu.

### Server giả

- Cá theo kịch bản **bơi tới mồi** thay cho thời gian chờ cố định: sau `waitTicks` nó xuất phát cách phao 5 m, bơi thẳng tới với 1,1 m/s, cứ 1 giây để lại một dấu hiệu (mặc định là vệt bọt của chép), và cú cắn bắt đầu khi nó còn cách 0,6 m.
- Khi một cú cắn kết thúc (giật trúng, giật hụt, mất mồi, thu cần giữa lúc cắn) có một `SWIRL` cường độ 1,0 cách phao 2 m; kết thúc lần ném khi chưa có cắn thì không.
- Dấu hiệu chỉ được gửi cho người chơi cách nó dưới `viewM` (đọc từ game-data, hiện 20 m). Bản dev (`?fake`) phát thêm dấu hiệu xa mồi 15 giây một lần tại năm điểm quanh spawn, đặt theo tỉ lệ của `viewM` nên luôn trong tầm; trong unit test mặc định tắt.
- Điều khiển thêm qua `window.__ufjDebug.fake`: `emitSign(kind, x, z, intensity)`, `emitRawSign(...)`, `setAmbientSignSeconds(s)`, `setApproach(bool)`, `signStats()`.

## Thế giới (`src/game/world/`)

Mọi thứ suy ra từ `world` của khu vực `freshwater_lake_01` trong `@ufj/game-data/zones`: hồ là ellipse, dải đi được rộng `shoreBandM` quanh hồ.

- `terrain.ts`: `groundHeight(world, x, z)` là hàm độ cao duy nhất, dùng cho cả lưới địa hình lẫn độ cao của nhân vật. Lòng hồ dưới mặt nước (y = 0), mép bờ cao hơn mặt nước 12 cm, bãi dốc thoải lên rồi phẳng dần trên dải đi được, ngoài dải là đồi thấp che mép thế giới. Lưới địa hình là lưới cực quanh tâm hồ, có một vòng đỉnh nằm đúng đường bờ và một vòng nằm đúng mép ngoài của dải.
- Dải đi được là đất trần; ngoài dải nhuộm xanh cỏ, dưới nước nhuộm sẫm.
- `placement.ts`: đặt cây và đồ vật theo seed cố định; lau sậy đặt theo các cung sậy của khu vực (mục "Dấu hiệu mặt nước và bãi sậy"). Server không có va chạm với đồ vật, nên **không vật nào trông rắn được đặt ở chỗ đi được**: đá nằm ở mép nước hoặc ngoài dải, gỗ và xô nằm ngoài dải, cả vùng chân của vật được kiểm tra bằng `isWalkable` của game-data. Đồ vật cách điểm spawn ít nhất 3 m; lau sậy và đá dưới nước cách 11 m để mặt nước trước điểm spawn thoáng.
- Nước là một mặt phẳng PBR tối, **đục và không trong suốt** (cá không nhìn thấy từ trên là chủ ý thiết kế), gợn bằng normal map sinh ra từ code và trôi chậm.
- Ánh sáng: một đèn mặt trời và một đèn trời đơn giản có ngay từ frame đầu; HDR môi trường thay phần đèn trời khi tải xong; bầu trời là ảnh panorama xoay khớp với HDR; tone mapping ACES; sương mù tuyến tính.

### Tải tài nguyên không chặn việc vẽ

Babylon không vẽ vật liệu PBR khi `scene.environmentTexture` còn đang tải. Vì vậy HDR chỉ được gán làm môi trường **sau khi tải xong**; trước đó, và mãi mãi nếu tải lỗi, cảnh được chiếu bằng mặt trời và đèn trời. Địa hình, nước, cây và nhân vật được vẽ ngay mà không cần file nào.

- Cho tới khi địa hình vẽ được, một lớp phủ "Loading the lake…" che canvas, để bầu trời trơ trọi không bị hiểu là thế giới.
- HDR, ảnh bầu trời, hai texture mặt đất và đồ vật scan tải lỗi thì ghi `console.warn` và hiện một thông báo không chặn game ở góc phải trên: "Could not load: lighting. You can keep playing; reload the page to try again." Ảnh bầu trời lỗi thì bỏ vòm trời, nền là màu chân trời.
- Không có HDR thì nước mất phản chiếu và trông phẳng; đó là hình ảnh dự phòng, không phải hình ảnh đích.

Trạng thái này đến React qua `game.world` (đổi vài lần trong đời một game, không theo frame).

Các con số trình bày nằm trong `worldConfig.ts`, `cameraConfig.ts`, `playerConfig.ts`. Tốc độ đi và chạy nằm trong game-data.

## Chất lượng đồ họa

Chọn trong bảng trạng thái, lưu ở `localStorage` (khóa `ufj.quality`, có `try/catch`; không lưu được thì vẫn áp dụng cho phiên hiện tại). Đổi mức không khởi động lại game và không ngắt kết nối.

| | Low | High |
|---|---|---|
| Bóng đổ | Không | Shadow map 2048, PCF, vùng 64 m quanh nhân vật |
| Bloom, FXAA | Không | Có |
| Normal map của nước | 128 px, không anisotropic | 256 px, anisotropic 16 |
| Cây và lau sậy | 50 % | 100 % |
| Đồ vật scan | File LOD1 | File LOD0 |
| Tỉ lệ điểm ảnh tối đa | 1 | 2 |

Chưa có chuyển LOD theo khoảng cách lúc chạy: mỗi mức chất lượng tải một file cho mỗi đồ vật.

## Cấu trúc

```text
src/
├── main.tsx                 điểm vào; mount React trong StrictMode; hook chẩn đoán cho smoke (chỉ ở dev)
├── app/                     App và CSS toàn cục
├── game/
│   ├── startGame.ts         nơi lắp ráp tầng game và dọn dẹp theo thứ tự ngược
│   ├── quality.ts           các mức chất lượng
│   ├── debugReadout.ts      ghi số liệu debug thẳng vào DOM
│   ├── engine/              GameEngine, GameLoop, FixedTimestep, FPS (từ Phase 0)
│   ├── world/               zone, terrain, placement, vegetation, props, lakeScene
│   ├── player/              keyboard, inputMapping, inputRate, prediction,
│   │                        playerSimulation (không Babylon), playerView, mannequin, walkCycle
│   ├── fishing/             xem mục "Câu cá"
│   ├── signs/               dấu hiệu mặt nước: signIntake, signField (thuần), signAudio (thuần), surfaceSigns (Babylon)
│   ├── audio/               audioParams (thuần), fishingAudio (Web Audio)
│   └── camera/              orbit (toán thuần, gồm khung hình fight), thirdPersonCamera
├── net/
│   ├── gameClient.ts        kết nối game: join, snapshot, ping, trạng thái
│   ├── transport.ts         giao diện Transport và bản WebSocket
│   ├── displayName.ts       luật tên hiển thị
│   ├── serverStatus.ts      kiểm tra trạng thái qua HTTP (Phase 0)
│   ├── fishingMessages.ts   giới hạn hợp lệ của FishingState
│   └── testing/             server giả trong tiến trình (di chuyển và câu cá theo kịch bản), mạng ảo cho test,
│                            fakeLink cho `?fake` ở bản dev
└── ui/                      GameCanvas (cầu nối React ↔ game), FishingHud, StatusPanel, ConnectionBanner, WorldNotice,
                             ControlsHint, lưu thiết lập (chất lượng, âm thanh, gợi ý)
```

`net/testing/fakeServer.ts` làm theo ngữ nghĩa trong `game.proto` và hành vi của server Go: `Welcome.players` gồm cả người vừa vào, hàng đợi 10 input bỏ cái cũ nhất khi tràn, tự cắt về độ sâu 2 sau 15 tick liền vượt mức, cờ `moving` giữ thêm 3 tick, mã đóng. Ba con số đó là tham số của server giả, mặc định lấy theo `services/server/internal/session/config.go`. Nó dùng `stepMovement` tham chiếu và mã hóa Protobuf thật, nên vị trí mất độ chính xác float32 đúng như trên đường truyền. Nó không có trong bản build production; bản dev nạp nó khi URL có `?fake`.

## Quy tắc đã áp dụng

- **React không tham gia vào frame nào.** `GameCanvas` chỉ gọi `startGame()` khi mount và `dispose()` khi unmount. Vòng render, fixed timestep, di chuyển, camera và FPS nằm hoàn toàn trong `src/game`.
- **Phần tử đổi mỗi frame cập nhật qua DOM ref.** FPS, vị trí, số input chờ và lần sửa gần nhất được game ghi vào `textContent`; không qua React state. React chỉ render lại khi trạng thái kết nối, số người chơi hoặc RTT đổi (RTT đổi nhiều nhất hai giây một lần).
- **Tải và kết nối bắt đầu chậm một task.** StrictMode mount, unmount rồi mount lại trong cùng một task. `startGame()` dựng phần không cần tải ngay, còn việc tải HDR, texture, đồ vật và mở socket được hẹn bằng `setTimeout(0)`; game bị vứt đi không kịp mở socket hay tải gì.
- **Giải phóng khi rời scene.** `dispose()` chạy ngược thứ tự tạo: timer, nhân vật, hệ thống di chuyển, socket (gửi `LeaveSession` trước khi đóng), bàn phím, camera và listener trên canvas, scene hồ (pipeline, shadow generator, texture gợn nước, container của đồ vật), engine (scene, mọi mesh, vật liệu, texture, WebGL context), canvas. Một bước lỗi không chặn các bước sau.
- **Fixed timestep tách khỏi rendering.** `GameLoop.tick()` chạy `fixedUpdate` với bước cố định 1/60 giây, rồi `frameUpdate(frameSeconds, alpha)` một lần mỗi frame để nội suy. Frame dài hơn 0,25 giây bị cắt bớt. Hệ thống mới đăng ký qua `engine.loop.register(system)`.
- **Lỗi trong một frame là lỗi dừng game.** Nếu một `GameSystem` hoặc `scene.render()` ném lỗi, `GameLoop.runFrame()` bắt lỗi, dừng hẳn và báo một lần qua `onFatal`. `GameEngine` gỡ vòng render, chuyển sang trạng thái `failed` và ghi lỗi ra console; `GameCanvas` hiện thông báo cho người chơi. Engine không tự chạy tiếp vì các hệ thống còn lại sẽ chạy trên trạng thái không còn đáng tin. `start()` sau khi đã `failed` hoặc `disposed` ném lỗi thay vì im lặng không làm gì; muốn chơi lại thì tải lại trang.
- **`frameUpdate` nhận thời gian frame đã cắt.** Sau khi tab bị ẩn một phút, cả `fixedUpdate` lẫn `frameUpdate` chỉ thấy tối đa 0,25 giây; phần còn lại bị bỏ. Bộ đếm FPS không tính các frame chạm ngưỡng này.
- **Hệ thống bị gỡ giữa chừng không được gọi nữa** trong chính lượt đó, kể cả khi hệ thống khác gỡ nó.
- **Mỗi lần khởi động có canvas và WebGL context riêng.** `startGame()` tự tạo canvas và `dispose()` gỡ nó, đồng thời trả context (`loseContextOnDispose`). Nếu khởi động thất bại giữa chừng, mọi thứ đã tạo đều được giải phóng. Nhờ vậy StrictMode mount hai lần không để lại engine hay context thừa.
- **Chỉ WebGL2.** Engine báo lỗi nếu trình duyệt chỉ có WebGL1; không dùng WebGPU, không có physics engine.
- **Import sâu từ `@babylonjs/core`.** ESLint cấm `import ... from '@babylonjs/core'` cùng các barrel khác (`index`, `pure`, `Legacy/*`, `*/index`) để giữ tree shaking, và cấm import từ `prototypes/`.

## Ghi chú

- Dùng TypeScript 6.0 thay vì 7.0 vì `typescript-eslint` 8.74 chỉ hỗ trợ TypeScript `<6.1`. Đổi lên 7 khi `typescript-eslint` hỗ trợ.
- Kiểu JSON của `/readyz` và `/api/v1/version` khai báo trong `src/net/serverStatus.ts` vì đây là endpoint chẩn đoán HTTP, không phải message của game. Message của game sẽ lấy từ code sinh ra trong `packages/game-protocol`.
- Chữ trên giao diện đang là tiếng Anh; chưa có quyết định về ngôn ngữ giao diện hay i18n.
- Chunk khởi động 1.992 kB (gzip 539 kB) sau phần client của Phase 3 (1.977 kB sau Phase 2), còn cách ngưỡng cảnh báo 2.000 kB đặt trong `vite.config.ts`; Phase 1 ghi nhận khoảng 1,9 MB (gzip 500 kB). Shader của dây câu (`color`) nằm ở chunk riêng, tải khi dây được vẽ lần đầu. Loader glTF nằm ở chunk riêng, chỉ tải khi nạp đồ vật. Vite còn sinh nhiều chunk shader WGSL của Babylon; chúng không được tải vì client chỉ chạy WebGL2.
- Phase 6 (câu đáy, 2026-12-09): chunk vào `index` 359 kB (gzip 112 kB) gồm React, màn đăng nhập và sổ cá; trò chơi (`GameCanvas`, Babylon) là chunk lười 1.661 kB (gzip 449 kB), tải ngay khi trang mở. Lỗi tải chunk này không làm trắng trang: `GameLoadBoundary` hiện thông báo tiếng Việt và nút tải lại; trong bản build, `vite:preloadError` tải lại trang một lần (chặn vòng lặp bằng `sessionStorage`, 30 s). Kiểm bằng `node scripts/smoke.mjs <url> --game-chunk-failure`. Chuông (`bellAudio`) và đồ câu đáy (`bottomTackle`) import tĩnh trong chunk trò chơi.

## Chưa làm hoặc chưa kiểm chứng

Phase 3:

- **Chưa có gì được kiểm với server Phase 3 thật.** Thứ tự `SurfaceSign` so với snapshot, tần suất thật, cường độ thật và việc lọc theo khoảng cách của server đều chưa thấy trên dây. `fishing-real.mjs` đã sẵn sàng ghi lại từng dấu hiệu khi server gửi.
- Âm của dấu hiệu chưa ai nghe (Chrome chạy `--mute-audio`); chỉ kiểm được công thức âm lượng, hướng trái phải và số nốt được tạo.
- Đánh giá "nhìn thấy được" dựa trên ảnh tĩnh từ SwiftShader 1280×720; chuyển động giúp mắt bắt được dấu hiệu hơn ảnh tĩnh cho thấy, nhưng điều đó chưa được người thật kiểm.
- Camera zoom phao không tránh sậy: câu trước bãi sậy (đúng chỗ của trắm cỏ) thì sậy có thể che phao trong khung.

Phase 2:

- Các lần chạy với server thật dùng bản server Phase 2 đầu tiên. `REASON_TOO_SOON`, việc gộp message trong một tick và thứ tự áp dụng cố định (reel, strike/retrieve, cast) chỉ mới được kiểm với server giả.
- Chưa tạo ra được trên server thật: đứt dây do mòn (`WORN`) và do hết dây (`SPOOL`); thẻ kết quả của hai trường hợp đó chỉ có test.
- Chưa ai nghe âm thanh: Chrome không giao diện chạy với `--mute-audio`. Chỉ kiểm được là context được tạo đúng lúc và tham số synth đúng công thức.
- Chưa ai thử cảm giác: ngưỡng bấm hay kéo 8 px, thời gian lấy đà 1,1 giây, độ trễ khi giật bằng chuột (xảy ra lúc nhả nút), khung hình camera fight. Các số này đều là giả định trong `fishingConfig.ts`.
- Ảnh chụp đến từ SwiftShader ở 4–5 FPS. Ở FPS đó dây và camera vẫn đúng nhưng chuyển động không đại diện cho máy thật.
- Camera zoom phao không tránh lau sậy hay cây: đứng sau một bụi lau thì bụi lau có thể che phao trong khung.
- Khi bật bóng đổ, shadow map được vẽ lại cho camera zoom phao (hai lần mỗi frame lúc chờ cá). Chưa đo chi phí trên GPU thật.
- Chiều dài cần (3,2 m) là số trình bày ở client; game-data chưa có trường này.
- Không vẽ việc câu của người chơi khác (Phase 4).
- Chưa có điều khiển cảm ứng, chưa có cá nhìn thấy được, chưa có hoạt ảnh nhấc cá lên bờ: bắt được cá chỉ có thẻ kết quả, tiếng và dây thu về.

Phase 1:

- Chưa xem bằng mắt trên GPU thật; mọi ảnh chụp đến từ Chrome không giao diện với SwiftShader (6–10 FPS, không đại diện cho hiệu năng). Mục tiêu 60 FPS chưa được đo.
- Cảm giác kéo chuột và lăn chuột chưa có người thử.
- Camera không tránh cây; đứng sát mép ngoài của dải thì cây có thể che nhân vật.
- Chưa có LOD theo khoảng cách cho đồ vật scan.
- Chưa có phản xạ thật, khúc xạ, bọt hay gợn sóng do tương tác trên mặt nước (PLAN.md 6.1 liệt kê; Phase 1 chỉ có Fresnel của PBR, phản chiếu môi trường và normal map trôi).
- Hành vi khi tab bị ẩn lâu (bị server đóng với mã 4003) được suy ra từ cách trình duyệt bóp timer; chưa được thử bằng một tab ẩn thật trong vài phút.
- Điều khiển cảm ứng chưa có.
