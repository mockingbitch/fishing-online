# Thiết kế Phase 6: ngày/đêm và thời tiết

- **Phiên bản:** v1.1 (2026-12-03), do agent `game-architect` soạn; v1.1 sửa theo review đối kháng (mục 9 thắng các mục trước).
- **Trạng thái:** đã qua một lượt review; không còn BLOCKER hay MAJOR sau v1.1.
- **Đặc tả nội dung:** `docs/content/world/day-night-weather.md` (v2.1).

**Quyết định sản phẩm** (người điều phối chốt theo yêu cầu "chân thực nhất" của người dùng, 2026-12-03):
1. **Mưa có hạt rơi** ngay từ đợt đầu, chỉ ở preset High. Ở mọi preset vẫn có gợn mưa trên mặt nước và tiếng mưa.
2. **HUD không hiện đồng hồ hay tên buổi.** Người chơi đọc giờ qua bầu trời.
3. **`WEATHER_SALT` để mặc định trong repo ở v1**, vì thời tiết chưa tác động lên cá. Khi thời tiết bắt đầu tác động lên cá thì salt phải chuyển sang bí mật (đã ghi trong backlog).

Không đổi quyết định nào ở PLAN mục 16.

## 1. Game-data

### Dữ liệu mới

- **`fishing.json`:** thêm `worldClock` và `weather` theo đặc tả mục 4, và thêm hai khóa này vào danh sách khóa được phép của `validateFishing`.
- **`zones.json`:**
  - `regions[].densityAt` ghi đè mật độ theo từng bộ; loài nào không có trong bộ thì dùng `density` gốc.
  - `journalHints[loài].periodHintVi` và `periodHintEn` là cặp trường tùy chọn: có cả hai hoặc không có trường nào, và không được rỗng. `periodHintEn` thêm ngày 2026-12-14 vì UI là tiếng Anh.

### Kiểu Go (`internal/gamedata`)

```go
const DensitySetBase = "base"
type WorldClock struct { DayLengthS int; OriginUnixS int64; BlendS, ResyncDriftS float64; Periods []Period }
type Period struct{ ID, NameVi string; StartFrac, StartS float64; Fish string }
type ClockTicks struct{ Day, Blend, ResyncDrift uint32; PeriodStart []uint32 }
func (w WorldClock) Ticks(tickRateHz int) (ClockTicks, error)
type Weather struct { SlotS int; BlendS float64; States []WeatherState; Stationary []float64 }
type WeatherState struct { ID, NameVi string; Next []float64; Intensity [2]float64 }
type Region struct{ /* ... */; DensityAt map[string]map[string]float64 }
func (r *Region) DensityIn(set, speciesID string) float64
func (h *Habitats) DensitySets() []string
func (h *Habitats) MaxDensityAll(speciesID string) float64
```

### Luật kiểm

Kiểm ở cả JS và Go:
- Luật 1–6 của đặc tả mục 4.
- `slotS` là số nguyên và chia hết 86400.
- `startFrac × dayLengthS × tickHz` là số nguyên, sai số cho phép 1e-9.
- Tập id thời tiết cố định là {`clear`, `overcast`, `rain`}, khớp với enum trong protocol.
- Luật chéo giữa `fishing.json` và `zones.json` (luật 2, luật 4) nằm trong `checkReferences` của Go.

### Fixture ngày ngắn

- File `packages/game-data/fixtures/short-day.patch.json` là một JSON merge patch: `dayLengthS` 120, `blendS` 5, `slotS` 40.
- Áp ở phía JS: `fixtures.mjs` và `make-fixture.mjs`.
- Áp ở phía Go: `gamedatatest.ShortDayDir`.
- Lệnh `make server-short-day` chạy server với fixture này. Server không có công tắc ẩn nào.
- Sửa `FastBiteDir`: mọi buổi đặt `fish: "base"`.

## 2. Simulation (`internal/fish/pond.go`)

```go
func NewPond(cfg *Config, rng Rand, dayPhaseS float64) *Pond
func (p *Pond) Step(viewers []Point, dayPhaseS float64) ([]Bite, []Sign)
func (c *Config) DayLengthS() float64
```

- **Kẹp `dayPhaseS`:** đưa về một ngày bằng phép mod; NaN hoặc Inf thì lấy 0.
- **`Config`:**
  - `sets[bộ][loài][vùng]`, `periods`, `blendS`, `dayS`.
  - `dmax` lấy giá trị lớn nhất qua mọi bộ. Với chép, `dmax` tăng từ 1,0 lên 1,6.
- **`Pond`:**
  - Giữ `cur` và `prev` theo [loài][vùng].
  - `density()` đọc `p.cur`; P1, P3, P4 và G2 đều dùng `cur`.
- **`densitiesAt(phase)`:**
  - Tìm buổi `i`. Nếu `since < blendS` thì nội suy tuyến tính từ buổi `i−1 mod n`; bình minh nội suy từ ban đêm.
- **Thứ tự trong `Step`:**
  1. `prev = cur`, rồi `cur = densitiesAt(phase)`.
  2. Nếu `cur` khác `prev` thì chạy `track` (P7).
  3. Sau đó chạy phần cũ.

  Ngoài cửa sổ nội suy, P7 không chạy, nên không tốn thêm chi phí.
- **P7 (`track`):**
  - **Mật độ giảm:** xóa lặng lẽ cá ROAMING với xác suất `1 − d1/d0`.
  - **Mật độ tăng:**
    - Mỗi mồi, mỗi loài có vùng tăng mật độ: rút K ~ Poisson(`dmax/100 × diện tích đĩa`).
    - Bỏ điểm nếu `inc ≤ 0` hoặc `ownedByEarlier(b, x, z)`, tức điểm nằm trong đĩa của một mồi rơi trước, cùng quy ước với `edgeTaken`.
    - Giữ điểm nếu `U < inc/dmax`, rồi gọi `create` (vẫn chịu trần P2).
  - Cá đang khóa vào mồi không bao giờ bị đụng tới.
- **Thời tiết không đi vào pond.** Vì vậy D7 đúng theo cấu trúc.

## 3. Server

### Đồng hồ (`internal/session/worldclock.go`)

```go
type worldClock struct { dayTicks, driftTicks uint32; refTick uint64; refPhase uint32; refUnixNs, tickNs int64 }
func newWorldClock(t gamedata.ClockTicks, originUnixS int64, tickRateHz int, now time.Time, tick uint64) worldClock
func (c *worldClock) phaseTicks(tick uint64) uint32
func (c *worldClock) phaseS(tick uint64) float64
func (c *worldClock) unixNs(tick uint64) int64
func (c *worldClock) check(now time.Time, tick uint64) bool
func (c *worldClock) wire() *ufjv1.WorldClock
```

- **Pha thật** = `floorMod(now − origin, dayLength)`. Độ lệch tính theo vòng tròn; lệch ≥ 15 tick thì đặt lại gốc.
- **Khi nào đọc đồng hồ:** qua `r.now`, lúc tạo phòng và mỗi `ClockCheckEvery` (mặc định 1 phút).
- **Chỗ gọi:** ở đầu `room.step()`, ngay sau `r.tick++` và trước bước return sớm khi phòng trống. Không bao giờ gọi bên trong `pond.Step`.

### Thời tiết (package `internal/weather`, toàn hàm thuần)

```go
type Model struct{ /* ... */ }
func New(w *gamedata.Weather, salt []byte) (*Model, error)
type Slot struct{ Day int64; Index int; State int; Intensity float64; StartUnixS int64 }
func (m *Model) At(zoneID string, unixS int64) Slot
func (m *Model) Next(zoneID string, s Slot) Slot
```

- **Hash:** `u = HMAC-SHA256(salt, zoneID‖0x00‖day‖slot‖tag)`, lấy 8 byte đầu, dịch phải 11 bit, nhân 2⁻⁵³.
- **Tag:** `'s'` cho trạng thái (ô 0 rút theo phân phối dừng, các ô sau theo hàng `Next`), `'i'` cho cường độ.
- **Trong phòng:** khi chỉ số ô tăng thì gọi `Next` và broadcast `WeatherChanged`. Chỉ số ô không bao giờ lùi.
- **Cấu hình:** env `WEATHER_SALT`, mặc định là `config.DevWeatherSalt`. `NewManager` kiểm `Ticks`, tạo `weather.New`, rồi gọi `room.startWorld`.

### Protocol

Chỉ thêm field mới, không bump `ProtocolVersion`.

```proto
enum WeatherKind { WEATHER_KIND_UNSPECIFIED = 0; WEATHER_KIND_CLEAR = 1; WEATHER_KIND_OVERCAST = 2; WEATHER_KIND_RAIN = 3; }
message WorldClock { uint64 ref_tick = 1; uint32 day_phase_ticks = 2; uint32 day_ticks = 3; }
message WeatherState {
  WeatherKind kind = 1; float intensity = 2; uint64 since_tick = 3; uint32 blend_ticks = 4;
  WeatherKind from_kind = 5; float from_intensity = 6;   // trạng thái đang chuyển từ (đã qua, không phải dự báo)
}
message WeatherChanged { WeatherState state = 1; }
// Welcome: WorldClock world_clock = 9; WeatherState weather = 10;
// ServerMessage: WorldClock world_clock = 12; WeatherChanged weather_changed = 13;
```

- `ClientMessage` không đổi. Không gửi tên buổi.
- Hai đường `join` và `resume` dùng chung `r.welcome(p, resumed)`.
- Frame đồng hồ và thời tiết được broadcast trước các event của tick.

## 4. Client (`apps/web-game`)

### Phụ thuộc

Thêm `@babylonjs/materials` `^9.38.0`, khớp với core 9.38.1. Có test kiểm hai phiên bản giống nhau.

### Module `src/game/world/sky/`

- **`worldTime.ts`** (hàm thuần, có vitest):
  - `dayFrac` tính bằng BigInt;
  - `periodAt`, `sunDir`, `moonDir`, `weatherMix`.
  - `Welcome` không có đồng hồ thì vẽ trưa, trời quang. `day_ticks = 0` thì báo protocol-error.
- **`skyConfig.ts`:** keyframe hình ảnh theo buổi. Có vitest kiểm mọi id buổi và thời tiết đều có keyframe.
- **`skyDome.ts`:**
  - `SkyMaterial` (Preetham) với `infiniteDistance`.
  - Vòm overlay bằng `ShaderMaterial` WebGL2, blend additive:
    - nền đêm xanh thẫm, không bao giờ đen;
    - sao sinh bằng hash, mờ dần theo độ cao mặt trời;
    - trăng tròn cố định;
    - lớp âm u.
- **`skyLighting.ts`:**
  - `ReflectionProbe` chỉ vẽ trời: 32 px ở Low, 64 px ở High. `RENDER_ONCE`, làm mới mỗi 30 s.
  - Lọc probe bằng `HDRFiltering.prefilter`. Nếu không được thì dùng `realTimeFiltering` LOW cho riêng nước (cần spike trước).
  - Chỉ gán `scene.environmentTexture` sau lần render đầu của probe.
  - Ánh sáng định hướng theo mặt trời, chuyển sang trăng khi mặt trời dưới −4°.
  - `HemisphericLight` màu trăng làm sàn sáng.
  - Exposure theo độ cao mặt trời, cộng thích nghi theo độ rọi khi thời tiết làm tối cảnh (`phase-6-readability.md` mục 2.3); fog mũ theo tầm nhìn của buổi và thời tiết (bình minh ≥ 1 km, mưa nhẹ 4–10 km; `phase-6-readability.md` mục 2.6).
  - `environmentIntensity` liên tục, để tránh ánh sáng nhảy bậc mỗi lần probe làm mới. Tầng mây trong probe có độ chói theo đường riêng (lúc bình minh và hoàng hôn dưới mây nó thay fill đêm nhanh hơn nhiều so với độ sáng trời), nên giữa hai probe `environmentIntensity` còn bù phần chênh giữa tầng mây probe giữ và tầng mây lúc này (`adaptation.ts` `environmentIntensityBetweenProbes`, 2026-12-16; xem `docs/content/backlog.md`). Vầng sáng chạng vạng ở chân trời và trời đêm (cùng trăng) cũng có đường riêng nên được bù theo cùng cách. Khi phần bù vượt `skyConfig.probe.earlyCorrection` (×1,5 theo chiều nào cũng vậy), probe sau được làm sớm, không sớm hơn `earlyMinS` sau probe trước, vì lúc đó ánh sáng tuy đúng nhưng trời mà mặt nước phản chiếu là trời cũ.
  - Ánh sáng khuếch tán của probe (spherical harmonics) do game tự tính từ sáu mặt probe (`probeHarmonics.ts`, 2026-12-17), không dùng `CubeMapToSphericalPolynomialTools` của Babylon. Lý do: `ReflectionProbe` vẽ mỗi mặt bằng phép chiếu thường vào mặt cube WebGL, nên cube lưu là thế giới lật theo trục y (mặt +Y chứa cảnh nhìn xuống; phản chiếu vẫn đúng vì render target ở `INVCUBIC_MODE`). Công cụ của Babylon đổi lại +Y/−Y cho render target nhưng đọc bốn mặt bên như đã lưu, tức ngược chiều dọc, nên SH chỉ giữ khoảng 11 % gradient trên–dưới của trời. Bằng chứng: probe của một quả cầu tổng hợp sáng ở nửa trên, tối ở nửa dưới cho độ rọi hướng lên 0,554 và hướng xuống 0,446 thay vì 1 và 0; tính lại theo cách mới cho 1,000 và 0,000. Kết quả như nhau trên SwiftShader và trên GPU (ANGLE/OpenGL, nouveau), vì đây là bố cục của WebGL chứ không phải của driver. Cách tính: lấy SH của cube như đã lưu (thứ tự mặt WebGL) rồi lật theo y (đổi dấu các hệ số y, xy, yz), đúng khung thế giới mà PBR dùng khi tính SH ở vertex shader (mọi vật liệu PBR của game; đường SH ở fragment shader lật y cho `INVCUBIC_MODE` chỉ dùng khi bật two-sided lighting, real-time filtering hoặc thiết bị ≤ 8 varying vector, WebGL2 bảo đảm 15). Mô hình ánh sáng của cảnh (`SkyLook.illuminance`, `skyRadiance`) đọc SH theo đúng cách PBR vẽ (harmonics đã prescale), không đọc các trường của `SphericalPolynomial`, vì Babylon nhân hệ số thùy cos hai lần khi đổi sang polynomial (bậc 1 còn 2/3, bậc 2 còn 1/4). Hệ quả đo trên trang `?fake` (Low, SwiftShader, probe mới): trưa quang ×1,02, trưa âm u ×1,15, trưa mưa ×1,13, đêm ×1,02–1,04, chạng vạng dưới mây ×1,04–1,20; bảng đầy đủ ở `docs/content/backlog.md`, dòng "Ánh sáng nhảy bậc ...", mục (b).
  - Phần bù giữa hai probe (`environmentIntensityBetweenProbes`) giữ đúng **độ rọi trung bình** của probe (hằng số SH), không phải độ rọi hướng lên (2026-12-17). Một `environmentIntensity` không giữ được cả hai khi một phần của trời đổi giữa hai probe; lúc bình minh và hoàng hôn thứ chiếm khung hình là mặt nước phản chiếu trời gần chân trời. Đo bước view Y khi probe tới (tĩnh, Low): khóa theo độ rọi hướng lên thì trời quang xấu hơn trước sửa (bình minh p90 ×1,12, sau khi lặn có bước ×0,65); khóa theo trung bình thì trời quang tốt hơn trước sửa một chút, âm u ngang trước sửa. Hệ số `skyConfig.probe.deckMeanShare` 0,455, `glowMeanShare` 0,039, `nightMeanShare` 0,30 đo theo trung bình (thay `deckUpShare` 0,5, `glowUpShare` 0,029, `nightUpShare` 0,28, vốn đo trên SH lệch khung; đo trên SwiftShader, `assumed` trên GPU khác).
  - Dưới mây, fill đêm trao ánh sáng cho tầng mây từ khi mặt trời ở −14° (`skyConfig.cloudTakeoverFromDeg`, 2026-12-17), không phải từ −8° như trọng số đêm. Tổng độ rọi của mô hình không đổi, nên thích nghi và exposure không đổi; chỉ phần ánh sáng đến từ tầng mây (thứ mặt nước phản chiếu) tăng lên, như trời âm u sáng dần trong chạng vạng hải lý. Ý đồ thiết kế: chạng vạng dưới mây nằm giữa đêm và ngày, không bao giờ tối hơn cuối đêm cùng thời tiết và không dưới sàn 0,016. Trước sửa, hồ dưới mây ở −9° lúc bình minh chỉ còn 0,0134 (âm u) và 0,0131 (mưa), tối hơn cuối đêm (0,0171 / 0,0168 ở −14°): tầng mây còn đen tới −8° trong khi exposure đã giảm dần về mức ban ngày. Trời quang, ban ngày (từ −1°) và đêm (dưới −14°) không đổi. Số đo ở `docs/content/backlog.md`, dòng "Ánh sáng nhảy bậc ...", mục (b).

### Thay đổi trong cảnh

- **`lakeScene.ts`:**
  - Bỏ `PhotoDome` và `HDRCubeTexture`; xóa `public/env/delta_2_1k.hdr` và `delta_2_sky.jpg` (−4,42 MB).
  - Ảnh đất tải như cũ.
  - Thêm `setTimeOfDay` và `setWeather`, gọi trong `update()`.
- **`quality.ts`:** thêm `skyProbeSize`, `probeRefreshS`, `rainParticles` (true chỉ ở High).
- **Mưa:**
  - `MaterialPluginBase` cho vật liệu nước, sinh gợn thủ tục:
    - lưới 0,25 m;
    - vòng 5–15 cm, sống 0,4 s;
    - mật độ theo `intensity`;
    - dừng được qua debug hook để chụp ảnh.

    Chạy ở mọi preset.
  - Hạt mưa dùng GPU particles, chỉ ở High (quyết định 1).
- **Phao và bóng cá:**
  - `anglerRig.setLight(light)`: que phát sáng là emissive unlit cộng billboard quầng sáng additive.
  - Bóng cá chọn lớp sáng (lấp lánh ánh sáng trực tiếp) hay lớp tối theo cái nào sáng hơn nước (`phase-6-readability.md` mục 2.4).
- **Dấu hiệu mặt nước:** vật liệu có chiếu sáng, không emissive (spec v2.3 mục 7).
- **Âm thanh nền:** `audio/ambience.ts` tổng hợp bằng WebAudio (chim, ve, ếch, dế, mưa, gió), dùng chung `AudioContext` và `master` của `FishingAudio`.
- **Fake server:** gửi đồng hồ và thời tiết; nhận tham số URL `&dayFrac=`, `&weather=`, `&rain=`.
- **Journal:** hiện thêm `periodHintEn` (trước 2026-12-14 hiện nhầm `periodHintVi`).

### Đo tương phản: `scripts/contrast-shots.mjs`

- Chạy với `?fake`, preset Low, 1280×720, thời gian bị dừng.
- Chụp cặp ảnh có và không có đối tượng, cho mỗi buổi × mỗi kiểu thời tiết × mỗi đối tượng.
- Đổi ảnh sang tuyến tính rồi tính `Y`.
- `C = |Ȳ_có − Ȳ_không| / max(Ȳ_không, BG_FLOOR)`; `BG_FLOOR` là giá trị assumed.
- Báo `C / C(ngày, quang)`. Fail nếu tỉ số < 0,8 (từ 2026-12-04 không còn cận trên 1,25; PLAN.md mục 16).

### Smoke

- Bỏ hai case HDR `blocked` và `delayed`.
- Thêm case `ground-texture-blocked`.
- Thêm case `sky-probe`: environment được gán trong vòng 2 s, PBR vẽ được.
- Thêm cờ `--day-cycle` (dùng với `make server-short-day`): đủ 4 buổi, độ sáng ban đêm lớn hơn sàn.

## 5. Bất biến

- **Simulation chỉ ở Go:** mật độ theo buổi và P7 chỉ có ở server. Client chỉ vẽ.
- **Client không gửi kết quả:** `ClientMessage` không đổi.
- **Pond không đọc đồng hồ:** pond nhận `dayPhaseS`; đồng hồ đọc ở `room.step`.
- **Dữ liệu ở đúng chỗ:** số cân bằng nằm trong game-data, gắn `assumed`; số thuần hình ảnh nằm trong config của client.
- **Không thêm hạ tầng:** không service mới, không Redis, không bảng mới, không lưu trạng thái thời tiết.
- **React không vẽ theo frame:** trời, ánh sáng, mưa cập nhật trong `LakeScene.update`.

## 6. Rủi ro

1. **Test sẽ phụ thuộc giờ chạy.**
   - Helper test phải đặt `Now` cố định giữa ban ngày.
   - `TestJourneyMeasure` hiện bắt đầu lúc 00:00 UTC, mốc này rơi vào bình minh, nên phải chọn pha rõ ràng.
2. **Đổi `dmax` làm đổi luồng RNG**, nên số đo cột "Ngày" sẽ dịch. Test có chuỗi kỳ vọng cố định có thể phải sinh lại.
3. **D8:** chép rút nhiều hơn khoảng 60 % ở P1/P3/G2. Cần benchmark.
4. **`HDRFiltering.prefilter` trên RTT** chưa kiểm chứng. Cần spike nửa ngày.
5. **Probe làm mới mỗi 30 s** có thể làm ánh sáng nhảy bậc. Giảm bằng `environmentIntensity` liên tục.
6. **Que phát sáng dễ vượt cận 1,25** (cận trên đã bỏ ngày 2026-12-04), và phép đo phụ thuộc `BG_FLOOR`. Phương pháp đo cần review.
7. **D3 với 8 pha** có thể chạy lâu. Đặt sau một flag.
8. **Phải phát hành server và client cùng lúc.**

## 7. Thứ tự implement

| Bước | Agent | Việc |
|---|---|---|
| 1 | server-engineer | Schema, validate, loader Go, fixture short-day, sửa `FastBiteDir`, `.proto` và sinh code |
| 2 | server-engineer | `worldclock.go`, `room.startWorld`, `Now` cố định trong helper test |
| 3a ∥ | simulation-engineer | API pond, bộ mật độ, P7, đổi lời gọi trong room, test |
| 3b ∥ | server-engineer | `internal/weather`, `WEATHER_SALT`, broadcast, `welcome()`, `wsprobe -scenario clock` |
| 3c ∥ | web-game-engineer | Toàn bộ mục 4, chạy trước với fake server, spike lọc probe trước tiên |
| 4 | qa-engineer | `contrast-shots`, smoke, `fishing-real` với server short-day, `make check` |
| 5 | | `/adversarial-review` |

### Test bắt buộc

**Simulation:**
- **`TestMeasurements` theo buổi** (ngày, chạng vạng, đêm; pha đặt giữa buổi, sau nội suy):
  - Gồm T1–T10, T9, T27–T30, T37, với mục tiêu riêng theo đặc tả mục 5. T34 lúc chạng vạng dùng ngưỡng ≥ 1,25× (từ 2026-12-12: T34 ≥ 1,1× mọi buổi, cùng luật P8, `docs/content/fish-ai/crowding.md`).
  - T11, T12, T13, T32, T32b, T33, T35 phải đạt ở cả chạng vạng lẫn đêm.
- **D3:** đồng hồ quay, 8 pha bắt đầu, chênh ≤ 10 % ở ba điểm câu của loài chủ. Báo thêm chênh tức thời và chênh trong phiên 20 phút.
- **D4:** đủ các cặp chuyển buổi, với một phao và hai phao cách 3 m. Lệch không quá +8 điểm so với lúc t = 0.
- **D5:** T12 bắt đầu ở −60, 0, +60, +120 s quanh lúc chuyển buổi, với một phao và hai phao. Ném lại không nhanh hơn để yên quá 5 %.
- **D6:** ghi lại chuỗi `phaseS` (có hiệu chỉnh đồng hồ), phát lại trên pond mới; kết quả phải giống hệt.
- **D7:** hai salt khác nhau phải cho cùng frame cá.
- **D8:** benchmark tick giữa ban ngày và trong lúc nội suy, so với baseline.

**Server:**
- **Đồng hồ:** hiệu chỉnh khi lệch ≥ 0,5 s; không có số âm; client tính pha đúng trong khoảng 0,5 s.
- **Thời tiết:**
  - tỉ lệ 39/45/16 ± 2;
  - độ dài đợt 25/17/14 phút;
  - không chuyển thẳng từ trời quang sang mưa;
  - cường độ trong [0,3; 1];
  - đúng qua mốc 00:00 UTC;
  - chỉ số ô không bao giờ lùi.
- **Game-data:** mỗi luật có test ở cả JS và Go.

**Client:**
- Vitest cho `worldTime` và độ phủ keyframe.
- Đo tương phản ở Low 720p.

### Không làm

- Thời tiết tác động lên cá.
- Ghi buổi vào `catch_records`.
- Dự báo thời tiết.
- Gửi id buổi qua protocol.
- Bump protocol version.
- Bảng database mới.
- Lưu trạng thái thời tiết.
- Công tắc env để rút ngắn ngày.
- Mây, âm thanh thu thật, pha trăng, đèn đội đầu.
- Dùng bloom làm điều kiện để thấy que phát sáng.
- Sửa mô hình fight.

## 8. PLAN.md cần cập nhật

- **Mục 7.2:** thêm `WorldClock`, `WeatherState`, `WeatherChanged`.
- **Mục 12.2:** thêm giờ trong ngày và thời tiết vào danh sách do server quyết.
- **Mục 6.3:** trỏ tới đặc tả.
- **Mục 16.1:** dòng phong cách đồ họa ghi rằng IBL từ HDR đã thay bằng trời thủ tục.
- **`docs/ARCHITECTURE.md`:** cập nhật theo thiết kế này.
- **Số đo Phase 5:** rô phi chậm hơn khoảng 8 %, chép nhanh hơn khoảng 8 %.

## 9. Sửa sau review đối kháng (2026-12-03)

| Phát hiện | Cách xử lý |
|---|---|
| MAJOR: `HDRFiltering.prefilter` giải phóng texture của chính RTT (`hdrFiltering.js:99-113`), framebuffer của probe trỏ vào texture đã chết nên lần làm mới sau hỏng | Mỗi lần làm mới (30 s): tạo probe/RTT **mới** chỉ vẽ trời, render một lần, prefilter (thành cube tĩnh), gán làm `environmentTexture`, rồi dispose cái cũ. Spike phải kiểm 10 lần làm mới liên tiếp không lỗi GL và không rò texture |
| MAJOR: SH khuếch tán cache trên texture (`_sphericalPolynomialComputed`), nên ban đêm vẫn mang màu khuếch tán buổi trưa | Texture mới mỗi lần làm mới thì SH tự tính lại; nếu dùng lại texture thì gọi `forceSphericalPolynomialsRecompute()`. Smoke `--day-cycle` kiểm màu khuếch tán của đất ban đêm khác ban ngày |
| MAJOR: đo tương phản bị `BG_FLOOR` chi phối; hiệu trung bình triệt tiêu tín hiệu của normal map; mặt nạ theo ngưỡng thiên lệch | Dùng **trung bình |ΔY| từng pixel** (hoặc RMS) trên **ROI cố định** chiếu từ hình học của đối tượng, giống nhau ở mọi buổi và mọi kiểu thời tiết. Chốt `BG_FLOOR` có nguồn **trước** khi đo, ghi trong config kèm lý do, không chỉnh sau khi thấy số. Cách thay thế không cần sàn: ΔL* (CIELAB) trên ảnh sRGB hiển thị. Dừng cả phần cuộn gợn nước hiện có (`ripples.uOffset`, `lakeScene.ts:285-289`) khi chụp |
| MINOR: `since_tick` âm khi phòng tạo giữa ô thời tiết | Kẹp `since_tick = max(0, …)`; khi đó `from_kind = kind` và `blend_ticks = 0`. Có test phòng tạo giữa ô |
| MINOR: client tính pha khi tick vẽ < `ref_tick`, hoặc tick có phần lẻ | Dùng floorMod; kẹp phép trừ ≥ 0 (giữ đồng hồ cũ cho tới khi tick vẽ đạt `ref_tick`); chỉ đổi phần nguyên của tick sang BigInt. Vitest cho cả hai |
| MINOR: thời tiết nhảy nhiều ô nhưng chỉ gọi `Next` một lần | Khi ô đổi, gọi `At(zone, unixNow)` (hàm thuần), chỉ broadcast khi kind hoặc cường độ khác. "Không lùi" so theo số ô tuyệt đối (ngày × 144 + chỉ số ô). Bước thời tiết đặt trước return sớm khi phòng trống |
| MINOR: phòng tạo lười, nhiều test gọi `newRoom` trực tiếp; `dayTicks = 0` thì chia cho 0 | Truyền `ClockTicks` và model thời tiết vào `newRoom`/`newSession`; đồng hồ chưa khởi tạo có nhánh an toàn (pha giữa ban ngày) |
| MINOR: `Now` cố định làm đồng hồ hiệu chỉnh lùi theo răng cưa; `TestRoomIsDeterministic` có thể rơi vào cửa sổ nội suy | Helper `Now` gắn với tick (`start + tick·period`), như `journey_measure_test.go:182`, áp cho mọi constructor; pha bắt đầu chọn rõ ràng (giữa ban ngày, trừ test theo buổi) |
| MINOR: fixture short-day vi phạm `slotS ≥ 4 × blendS` | Patch thêm `weather.blendS` ≤ 10 |
| MINOR: "cùng quy ước với `edgeTaken`" dễ cài sai (`edgeTaken` bỏ cả mồi rơi sau) | Định nghĩa thẳng: `ownedByEarlier(b, x, z)` chỉ duyệt các mồi đứng **trước** b trong `p.baits`, điều kiện `hypot < radius`. Nhánh giảm mật độ chặn `d0 > 0`. Review đã cài thử: hai phao cách 3 m lệch +1 % lúc t = 0, xấu nhất +5 %/−6 % (đạt D4) |
| NGHI VẤN: `SkyMaterial` mặc định tone-map và kẹp [0, 1]; `rawHdrOutput` làm đĩa mặt trời tới 65504 và có thể đếm mặt trời hai lần | Hai vòm: vòm hiển thị dùng đầu ra đã tone-map; vòm cho probe dùng `rawHdrOutput`, chỉnh `luminance`/`cloudiness`, `applyFog = false`, che hoặc kẹp đĩa mặt trời (DirectionalLight đã chiếu mặt trời). Spike đo SH qua 20 lần làm mới khi mặt trời di chuyển |
| MINOR: smoke mất tính chất Phase 1 khi bỏ case HDR | Thêm case "probe hoặc prefilter lỗi thì PBR vẫn vẽ (môi trường dự phòng màu phẳng) và báo problem" |
| MINOR: vòm sao/trăng/âm u phải nằm trong `renderList` của probe | Ghi rõ; nếu thiếu thì nước ban đêm gần như đen |
| MINOR: hạt mưa GPU | Nhánh `GPUParticleSystem.IsSupported === false`: bỏ hạt mưa (vẫn có gợn và tiếng) |
| MINOR: đo tương phản chỉ ở Low | Đo thêm ở High; que phát sáng ở High không được vượt cận 1,25 nhờ bloom (cận trên đã bỏ ngày 2026-12-04) |
