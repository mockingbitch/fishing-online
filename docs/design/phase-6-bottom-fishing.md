# Phase 6 – Câu đáy C′: thiết kế interface

- **Nguồn:** agent `game-architect`, 2026-12-09.
- **Đề xuất nội dung:** `docs/content/techniques/bottom-fishing.md` v2.
- **Quyết định:** PLAN.md mục 2.5, mục 16 dòng "Câu đáy (Phase 6)", mục 16.1.
- **Trạng thái:** đã review đối kháng phần protocol (2026-12-09): 0 BLOCKER, 3 MAJOR, 5 MINOR, 3 NIT. Mọi phát hiện đã sửa trong tài liệu này (mục 8).

## 1. Lệch so với đề xuất v2 (và lý do)

1. **Không đổi chữ ký `MakeBiteScript`; thêm `MakeBottomBiteScript`.** `MakeBiteScript` soi gương `prototypes/feel` bite.ts từng phép tính và rút `coinSide` trước tiên. Nó được dùng ở `vectors_test.go:267`, `journey_measure_test.go:99`, `bite_test.go` và `angler_test.go`. Đổi chữ ký sẽ làm vỡ hợp đồng mirror với prototype.
2. **`tip_dy` là trường riêng (23), không dùng lại `float_dy`.**
   - Một trường không mang hai đơn vị vật lý.
   - Test khẳng định được mọi `float_*` bằng 0 khi câu đáy.
   - Client cũ không vẽ nhầm ngọn cần thành phao nhấp.
   - `tip_dy` chỉ khác 0 khi câu đáy và BITING. `method` thêm khoảng 2 byte mỗi người mỗi tick ở mọi pha khác idle (khoảng 1,4 KB/s cho mỗi client khi hồ đủ 24 người): không đáng kể.
3. **Luật chuông theo chuỗi (M1/M2) không nằm trong `validate.mjs`.** Muốn kiểm ở đó thì phải dựng lại keyframe bằng JS, tức một bản thứ hai của tín hiệu, trái PLAN 16. Thay vào đó, các luật chạy trong `bell.test.mjs` trên vector do Go sinh (mục 5), kèm quỹ phản xạ theo chuông. `validate.mjs` chỉ giữ phần kiểm được trên dữ liệu thuần (`bellCadenceProblems`, sau review đối kháng 2026-12-09): cú gõ, gõ nhẹ, nhích có độ sâu < `heavyM` và đi lên chậm hơn `clunkSpeedMs` (chỉ trừ sai số làm tròn: float32 trên dây, µm trong vector; không cần biên vì tín hiệu tuyến tính giữa keyframe, client nhận đúng mẫu từng tick và nội suy tuyến tính không vượt mẫu); đoạn bật của trắm và đoạn nhả cuối của cả ba loài nhanh hơn `clunkSpeedMs` × 1,25 (biên `assumed`: đỡ cho vài snapshot liên tiếp bị server bỏ khi hàng đợi đầy, lúc đó đoạn đi lên gộp với tick chậm bên cạnh nên tốc độ thấp hơn; sửa sau review đối kháng vòng 2). Loader Go bỏ qua `bell` nên không kiểm được các luật này. Phần còn lại (thời điểm, đếm tiếng) vẫn chỉ bị bắt khi chạy `npm test`.
4. **Âm sắc "keng" theo Dy có dấu:** `dy ≤ −heavyM`, ngọn bị kéo xuống. Dùng |Dy| thì đoạn kéo của trắm (bắt đầu từ +0,05) ra "keng" ngay, sai với các mốc 0,3 s / 0,64 s của đề xuất.
5. **Dấu hiệu quanh mồi của chính mình chỉ gửi khi câu phao.** `sendSigns` gửi dấu hiệu gần phao của mình "vì inset phao thấy". Người câu đáy không có inset nhìn nước, nên nhánh này không áp dụng cho họ; họ vẫn nhận dấu hiệu theo `inSight` (`viewM` 20 m quanh người) như mọi người. Đã ghi ở PLAN 16 và luật G1.
   - **Đây là cái giá về cảm nhận, không phải biện pháp chống gian lận** (sửa sau review):
     - Ném gần (10–14 m), mọi dấu hiệu trong 6 m quanh mồi, kể cả G4 "cá đang tới", vẫn tới qua `inSight`. Client sửa đổi biết vị trí mồi (`float_x/z`), nên lấy lại được phần báo trước.
     - Luật chỉ hạn chế client sửa đổi khi ném xa (khoảng 15–25 m), và không chặn được thông đồng (tài khoản thứ hai câu phao hoặc đứng cạnh mồi).
     - Không loại dấu hiệu quanh mồi khỏi `inSight`: làm thế thì người chơi trung thực ném gần sẽ mất cả những gì mắt họ thấy được trong cảnh chính.
     - Người chơi trung thực ném gần có thấy dấu hiệu trong cảnh chính hay không thì chưa đo; khi đo M4 sẽ thêm dấu hiệu ở 10–14 m.
6. **"10 pha lấy mẫu" thay bằng vector lấy mẫu thật.** Server luôn lấy mẫu đúng k/30 s từ lúc bắt đầu cắn. Biên các đoạn rơi ngẫu nhiên so với lưới tick nhờ các lần rút `randRange`. Muốn chắc hơn thì dịch `leadInS` theo i/300 s.
7. **Không có `defaultMethod`.** Client chọn `zone.methods[0]`. Validator và loader Go bắt buộc `methods[0] == "float"`, để vào phòng luôn mặc định là phao (PLAN 16). Khi resume, lựa chọn của client khởi tạo từ `FishingState.method` của chính mình nếu đang có lượt câu.

Lỗi có sẵn phải sửa cùng: `session/fishing.go:282` `recordCatch` lưu `r.zone.Methods[0]`. Đổi thành `res.Method`. Cột `catch_records.fishing_method` đã có, không cần migration.

## 2. Protocol (`packages/game-protocol/proto/ufj/v1/game.proto`, chỉ thêm, vẫn V2)

```proto
// Fishing method chosen by the player for a cast. Intent, like the yaw.
enum FishingMethod {
  FISHING_METHOD_UNSPECIFIED = 0; // read as FLOAT (clients before Phase 6); the server never sends it
  FISHING_METHOD_FLOAT = 1;
  FISHING_METHOD_BOTTOM = 2;
}
message CastRequest { float yaw = 1; float power = 2; FishingMethod method = 3; }
message FishingState {
  // 1..21 unchanged; float_dy/dx/tilt: BITING with method FLOAT only, zero otherwise
  FishingMethod method = 22; // every phase CASTING..FIGHTING, never UNSPECIFIED
  float tip_dy = 23;         // metres, negative down; BITING with method BOTTOM only; pose of this tick, never later
}
// CastRejected.Reason: REASON_METHOD_NOT_ALLOWED = 6; an unknown enum value -> REASON_INVALID_INPUT
```

Người chơi khác: `WorldSnapshot.fishing` đã gửi `FishingState` của mọi người cho cả phòng. `method` và `tip_dy` là thông tin công khai, giống `float_dy`.

## 3. Game-data

- **`species.json`, `bottomBite` (tùy chọn), mỗi kiểu có đúng các khóa sau** (mọi số dương trừ khi ghi khác):
  - `tap`: `taps` (khoảng số nguyên ≥ 1), `tapDownS`, `tapUpS`, `tapDepthM` (khoảng), `gapS` (khoảng), `takeRampS`, `takeDepthM`, `takeHoldS`, `releaseS`, `releaseKickM` (≥ 0).
  - `pull`: `knocks` (khoảng số nguyên ≥ 0), `knockS`, `knockDepthM`, `knockGapS` (khoảng), `pullS`, `pullDepthM`, `holdS`, `runS`, `runDepthM`, `windowDelayS`, `releaseS`.
  - `dropback`: `twitchS`, `twitchM`, `pauseS` (khoảng), `riseS`, `riseM`, `slackS`, `pullS`, `pullDepthM`, `holdS`, `releaseS`.
- **`fishing.json`, `methods` (bắt buộc):**
  - `float: { nameVi }`;
  - `bottom: { nameVi, maxTipDeflectM, bell: { strokeM, heavyM, clunkSpeedMs, maxStrokesPerS } }`.
  - Loader Go bỏ qua `bell`: nó chỉ dùng cho trình bày.
- **`zones.json`:** `"methods": ["float", "bottom"]`.
- **Luật validator và loader Go:**
  1. `zone.methods` không rỗng, không trùng, phần tử đầu là `float`, mỗi phần tử thuộc {float, bottom}, và là tập con của các khóa trong `fishing.methods`.
  2. Có `float` thì `bottom` mới được có mặt. `maxTipDeflectM` > 0. `bell` có đủ bốn số dương.
  3. `kind` hợp lệ, đúng bộ khóa của kiểu.
  4. Mọi đoạn ≥ 3 tick theo `SESSION_TICK_HZ`:
     - tap: `tapDownS`, `tapUpS`, `gapS[0]`, `takeRampS`, `takeHoldS`, `releaseS`;
     - pull: `knockS/2`, `knockGapS[0]`, `pullS`, `holdS`, `runS`, `releaseS`;
     - dropback: `twitchS/2`, `pauseS[0]`, `riseS`, `slackS`, `pullS`, `holdS`, `releaseS`;
     - và `fishing.bite.settleS`.
  5. |Dy| ≤ `maxTipDeflectM` trên các biên độ của từng kiểu.
  6. Cửa sổ đáy bằng cửa sổ phao của cùng loài, sai lệch ±0,05 s:
     - đáy: tap = `takeRampS + takeHoldS`; pull = `pullS + holdS + runS − windowDelayS`; dropback = `pullS + holdS`;
     - phao: nibble = `takeRampS + takeHoldS`; lift = `liftS + holdS + runS − windowDelayS`; drift = `driftS − windowDelayS`.
     - Dữ liệu nháp: 0,6 / 2,0 / 1,8 s, cả ba khớp.
  7. pull: `windowDelayS < pullS + holdS + runS`.
  8. Hai loài không được có `bottomBite` giống hệt nhau.
  9. Loài thuộc khu vực có `bottom` thì bắt buộc có `bottomBite`.
- **Ranh giới chuông của chép:** với dữ liệu nháp, Dy chạm −0,03 m đúng ở `windowStart − 0,1 s`.
  - Luật M1 số 1 đổi thành "không có `keng` trước `windowStart − 0,2 s`".
  - Thêm luật dữ liệu: thời điểm chạm `heavyM` phải nằm trong [`windowStart − 0,2 s`, `windowStart`] và cách hai biên ít nhất 2 tick.
- **Bài kiểm của prototype:** trong cùng thay đổi về dữ liệu, thêm `bottomBite` vào danh sách khóa bỏ qua ở `prototypes/feel/scripts/make-fight-vectors.test.ts:235`. Nếu không, lần sinh lại vector fight (`GEN_VECTORS=1`) sẽ bị chặn.
- **Loader và dữ liệu phải vào cùng một thay đổi:** `reader.go:86` báo lỗi khóa lạ, còn `buildMethods` (`gamedata.go:540`) đang ép đúng một method. Sửa `gamedata_test.go:102-105` theo.
- **`bell.mjs`:** `packages/game-data/bell.mjs` kèm `bell.d.mts`, export `./bell`. Client import qua `@ufj/game-data/bell`.

```ts
export interface BellParams { strokeM: number; heavyM: number; clunkSpeedMs: number; maxStrokesPerS: number }
export type BellKind = 'light' | 'heavy' | 'clunk';
export interface BellEvent { t: number; kind: BellKind; speedMs: number }
export interface BellState { t: number; dy: number; travelM: number; lastStrokeT: number; inClunk: boolean; started: boolean }
export function createBellState(): BellState;
export function bellStep(state: BellState, t: number, dy: number, p: BellParams, out: BellEvent[]): void;
export function bellEvents(samples: ReadonlyArray<{ t: number; dy: number }>, p: BellParams): BellEvent[];
```

Luật của `bellStep`:

- Đoạn đi lên với v ≥ `clunkSpeedMs`: một `clunk` ở đầu mỗi chuỗi đoạn đi lên nhanh liên tiếp; không cộng quãng đường.
- Đoạn khác: cộng |Δdy|; mỗi `strokeM` một tiếng, thời điểm nội suy trong đoạn. Tiếng là `heavy` khi Dy **nội suy tại đúng thời điểm của tiếng** ≤ −heavyM, ngược lại `light`. Dùng Dy ở cuối đoạn thì sai.
- Bỏ tiếng cách tiếng trước dưới 1/`maxStrokesPerS`.
- Bỏ mẫu có Δt ≤ 0 hoặc giá trị không hữu hạn.

## 4. Server

- **`gamedata`:**
  - kiểu `Method` (`float`, `bottom`), `BottomKind`, `BottomBite` (comparable);
  - `Species.BottomBite *BottomBite`;
  - `Fishing.Methods map[Method]MethodInfo{NameVi, MaxTipDeflectM}`;
  - `Zone.Methods []Method`.
- **`fishing`:**
  - `func MakeBottomBiteScript(sp *gamedata.Species, leadInS, settleS float64, rng Rand) BiteScript`: keyframe chỉ có Dy; không rút `coinSide`.
  - `func (a *Angler) Cast(originX, originZ, yaw, power float64, method gamedata.Method) CastResult`. Thứ tự kiểm: AlreadyFishing, TooSoon, InvalidInput (không hữu hạn), `CastMethodNotAllowed` (kể cả ""), TargetNotWater.
  - `Angler.method`: gán khi nhận lệnh ném, xóa trong `finish()`.
  - `View{Method, TipDy}`: khi câu đáy, `TipDy = PoseAt(t).Dy` ở BITING, mọi `Float*` bằng 0.
  - `Result.Method`: điền trước khi xóa, cả khi Abandon.
  - `OfferBite` câu đáy: từ chối loài không có `BottomBite`, ngược lại dùng `MakeBottomBiteScript`.
  - `NewConfig` chép `zone.Methods` vào `Config.methods` (`Zone.Methods` nằm trên `gamedata.Zone`, không nằm trên `ZoneFishing`). Báo lỗi nếu danh sách rỗng hoặc nil (nil thì câu phao bị từ chối), hoặc nếu khu vực có `bottom` mà một loài thiếu `BottomBite`.
  - Khoảng 21 chỗ gọi `.Cast(` thêm `gamedata.MethodFloat`.
- **Fish AI không đổi:** `AddBait`, `EndBite` và `RejectBite` không nhận method.
- **`session` / `wsapi`:**
  - `FishCommand.Method`: giá trị 0 là câu phao, nên không phải sửa literal cũ.
  - `wsapi/handler.go:424` thêm `Method: req.GetMethod()`.
  - `fishIntent.method`: CastRequest cuối cùng trong tick thắng cả yaw, power lẫn method.
  - `room.cast(p, yaw, power, method)`. Thứ tự kiểm: ALREADY_FISHING, TOO_SOON, MOVING, `methodFromWire` (UNSPECIFIED/FLOAT → float, BOTTOM → bottom, khác → INVALID_INPUT), rồi `angler.Cast`.
  - Interface `angler` và các fake trong test đổi theo.
  - `wireFishingState`: `Method` (không ánh xạ được thì `resetAngler`) và `TipDy`.
  - `recordCatch` lưu `res.Method`. Nếu Method rỗng thì log lỗi và tăng `catchesLost`, không gửi lệnh ghi: cột có `CHECK (fishing_method <> '')`.
  - `player.baitMethod`; trong `sendSigns`: `byOwnFloat := p.floatOut && p.baitMethod == gamedata.MethodFloat && …`.
  - `cmd/wsprobe`: cờ `-method`, scenario `bottom`.

## 5. Kiểm luật chuông bằng vector do Go sinh

- `TestBottomTipVectors` sinh hoặc so `packages/game-data/testdata/bottom-tip-vectors.json`; sinh lại bằng `GEN_BOTTOM_VECTORS=1`.
- Nội dung:
  - `tickRateHz`;
  - 500 cú cắn mỗi loài (khoảng 1,3–1,5 MB; 1 000 mỗi loài sẽ thành 2,5–3 MB, lớn hơn mọi vector đang có), mỗi cú gồm species, seed, `windowStartS`, `windowEndS`, `durationS`;
  - `dy[]` đổi sang µm nguyên, lấy mẫu `PoseAt(k/30)` đúng như server.
- `packages/game-data/bell.test.mjs` chạy `bellEvents` trên vector này cho luật 1–4 ở đề xuất mục 3.3 (M1) và bộ phân loại ≥ 95 % trên 1 500 cú cắn (M2).
- Thêm lệnh sinh lại vào danh sách vector trong CLAUDE.md.

## 6. Client (chỉ trình bày)

- **`fishing/method.ts`:** `MethodId`, `zoneMethods`, `methodToWire`, `methodFromWire`. UNSPECIFIED hoặc giá trị lạ vẽ như phao.
- **Chọn kỹ thuật:**
  - `fishingInput.ts`: `KeyB` → `toggle-method`. Nút HUD dùng cùng intent.
  - `FishingSession.method` khởi tạo bằng `zone.methods[0]`. Chỉ đổi khi idle, không đang ném, `heldCast === null` và khu vực có hơn một kỹ thuật.
  - `heldCast` giữ method lúc thả nút; `GameClient.sendCast(yaw, power, method)`.
- **Vẽ theo `FishingState.method` của server**, không theo nút chọn:
  - `FishingFrame` / `RigFrame` thêm `method`, `tipDy` (`interpolateTipDy` trong `floatPose.ts`) và `selectedMethod` cho HUD;
  - `fishingMessages.ts` kiểm `tip_dy`.
- **Chuông:**
  - `fishing/bellTrack.ts` đưa vào `bellStep` chuỗi theo tick server (mỗi snapshot là một mẫu), không đưa giá trị nội suy theo frame, để số tiếng không phụ thuộc FPS.
  - `audio/bellAudio.ts` lên lịch theo thời điểm WebAudio, cộng hạ âm nền.
  - Chuông của người khác tắt.
- **Cọc, cần sơn, chì, độ cong theo `tipDy`:** `anglerRig.ts`.
- **Camera:** inset đầu cần ở `fishingScene.ts`; framing "chờ đáy" ở `thirdPersonCamera.ts` / `cameraConfig.ts`; pitch góc nhìn thứ nhất ở `firstPerson.ts`.
- **Người chơi khác:** `remote/remoteFishing.ts`.
- **Số liệu:** mọi số đặt trong `fishingConfig.ts`, ghi `assumed`.

## 7. Thứ tự và chia việc

0. Review đối kháng protocol (xong); `/decision` cho luật dấu hiệu (đã ghi 2026-12-09). **Trước khi sửa code:** ghi golden trace của câu phao từ code hiện tại:
   - N seed × chuỗi lệnh cố định;
   - hash của chuỗi View + Result của Angler, và FishingState + SurfaceSign của session;
   - commit cùng test so sánh, rồi so lại sau mọi thay đổi.
   - Đây mới là bằng chứng M0 thật. So hai cấu hình trên code đã sửa không bắt được hồi quy chung cho cả hai.
1. **server-engineer:** proto, rồi `npm run generate -w @ufj/game-protocol` và `npm test -w @ufj/game-protocol`.
2. **Ba nhánh song song:**
   - **A. simulation-engineer:** game-data, validator và loader trong một thay đổi; rồi `MakeBottomBiteScript`, Angler, `TestBottomTipVectors`.
   - **B. server-engineer:** session, wsapi, `recordCatch`, `sendSigns`, wsprobe.
   - **C. web-game-engineer:** `bell.mjs`, `method.ts`, phím B và HUD, frame, remote, `bellTrack`, `bellAudio`, rig, inset, camera. Asset cọc và chuông qua `/asset-gen`.
3. **qa-engineer:**
   - `bell.test.mjs` (M1/M2);
   - M0 (khu vực `["float"]` và `["float","bottom"]` cho View và Result giống từng byte);
   - M3 (`TestBottomReactiveBotHookRates`: cửa sổ dài bằng nhau và biên trễ của bot proxy, không phải độ khó với người) và quỹ phản xạ theo chuông trong `bell.test.mjs`;
   - `fishing-real.mjs --plan=bottom`, smoke, `contrast-shots.mjs` `tip` / `tipbite` (M4).
4. Review đối kháng diff simulation và protocol; chạy thật trên trình duyệt với server thật.

### Test bắt buộc ngoài M0–M4 (table-driven, theo `.claude/rules/simulation.md`)

- **G1 bản câu đáy:**
  - người câu đáy ném xa không nhận dấu hiệu quanh mồi qua nhánh mồi, kể cả ở tick cú cắn kết thúc (đối xứng `TestOwnBiteEndingIsSeenOnALongCast`);
  - vẫn nhận qua `inSight`;
  - câu phao không đổi.
- **Bản câu đáy của `TestViewShowsOnlyTheCurrentPose` / `TestViewAndEventHideServerKnowledge`:**
  - `tip_dy == 0` ở WAITING và FIGHTING;
  - mọi `float_*` bằng 0 khi câu đáy;
  - `tip_dy` bằng `PoseAt` của tick hiện tại.
- **Thứ tự lý do từ chối:**
  - enum lạ hoặc âm → INVALID_INPUT;
  - BOTTOM ở khu vực chỉ có phao → METHOD_NOT_ALLOWED;
  - NaN kèm BOTTOM ở khu vực chỉ có phao → INVALID_INPUT;
  - BOTTOM khi đang câu → ALREADY_FISHING.
- **`recordCatch`:** lưu "bottom" hoặc "float"; Method rỗng thì không ghi và tăng `catchesLost`.
- **`wireFishingState`:** reset khi Method rỗng ở pha khác idle.
- **`fishIntent`:** lấy method của CastRequest cuối cùng trong tick.
- **`baitMethod`:** đặt đúng pha (không lấy từ view đã idle ở tick kết thúc).
- **Resume:** snapshot còn method; client khởi tạo lựa chọn từ đó.
- **`NewConfig`:** báo lỗi với `Zone.Methods` nil hoặc rỗng.
- **Validator và loader:** `methods[0] != "float"` bị từ chối.

## 8. Review đối kháng protocol (2026-12-09)

| Phát hiện | Mức | Phán quyết | Hành động |
|---|---|---|---|
| Luật G1 mới không chặn được client sửa đổi khi ném gần (qua `inSight` 20 m) | MAJOR | Xác nhận | Viết lại 1.5: chỉ là cái giá về cảm nhận; nêu giới hạn và thông đồng; không loại dấu hiệu khỏi `inSight`; đo dấu hiệu ở 10–14 m trong M4 |
| M0 so hai cấu hình trên code đã sửa, không bắt được hồi quy chung | MAJOR | Xác nhận | Golden trace từ code hiện tại trước khi sửa (mục 7 bước 0) |
| Thiếu test chống gian lận và tính đúng của protocol | MAJOR | Xác nhận | Danh sách test bắt buộc ở mục 7 |
| `bottomBite` làm vỡ bài kiểm của prototype | MINOR | Xác nhận | Thêm vào danh sách khóa bỏ qua (mục 3) |
| Không có luật giữ "mặc định là phao" | MINOR | Xác nhận | `methods[0] == "float"` ở validator và loader |
| Ranh giới chuông của chép sát nút; âm sắc mơ hồ | MINOR | Xác nhận | Âm sắc theo Dy nội suy tại thời điểm tiếng; luật −0,2 s; biên độ an toàn 2 tick |
| `Config` không có chỗ chứa danh sách kỹ thuật | MINOR | Xác nhận | `NewConfig` chép `zone.Methods`, lỗi khi nil hoặc rỗng |
| Resume làm lựa chọn quay về phao | MINOR | Xác nhận | Khởi tạo từ `FishingState.method` |
| `recordCatch` mất lớp bảo vệ chuỗi rỗng | NIT | Xác nhận | Log, tăng `catchesLost`, không ghi |
| "Băng thông không đổi" sai với `method` | NIT | Xác nhận | Sửa câu chữ |
| File vector lớn | NIT | Xác nhận | 500 cú cắn mỗi loài; thêm lệnh vào CLAUDE.md |
