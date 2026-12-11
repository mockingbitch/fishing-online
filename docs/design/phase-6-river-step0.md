# Phase 6 – Khu vực sông, Bước 0 (hạ tầng): thiết kế interface

- **Nguồn:** agent `game-architect`, 2026-12-11.
- **Đề xuất:** `docs/content/world/river-reach.md` v2, mục A (Bước 0).
- **Quyết định:** PLAN.md mục 16, dòng "Khu vực sông (Phase 6)" và dòng "Chỗ trong hồ".
- **Protocol và schema database:** không đổi.

## 1. Hình học dùng chung

### Go (`services/server/internal/gamedata/geometry.go`)

Dùng union có gắn nhãn, không dùng Go interface:

```go
type World struct {
    Lake    *Lake    // đúng một trong Lake, Channel khác nil
    Channel *Channel
    ShoreBandM  float64    // chỉ hồ
    WalkNM      [2]float64 // chỉ kênh: [n0, n1], n0 < n1 <= 0
    Solids      []Solid    // chỉ kênh
    SpawnPoints []SpawnPoint
}
type Channel struct{ OriginX, OriginZ, LengthM, WidthM float64 }
func (c *Channel) Coords(x, z float64) (s, n float64) // s = x − OriginX, n = z − OriginZ
func (w World) Walkable(x, z float64) bool
func (w World) InWater(x, z float64) bool
func (w World) Bounds() (minX, minZ, sizeX, sizeZ float64)
```

- **Nhánh hồ:** thân hàm cũ chuyển nguyên văn, kể cả các chỗ chặn FMA bằng `float64(...)`. Kết quả phải giữ từng bit (R0).
- **Nhánh kênh:**
  - `Walkable`: `s` trong `[0, L]` và `n` trong `walkNM`.
  - `InWater`: `0 < s < L`, `0 < n < W`, và điểm không nằm trong khối rắn (hình chữ nhật đóng). NaN cho false.
  - Ném ra hai đầu kênh hoặc vào kè trả `CastTargetNotWater`.
- **Chỉ hồ mới có** `ShoreDistM`, `AngleDeg`, `ShoreRadiusM`, `PointAt`; chỉ dải `shoreBand` dùng chúng.
- **`fish/pond.go`:** hộp bao G2 lấy từ `zone.World.Bounds()`.
- **Vùng `strip` và `rect`:** trong `habitat.go`, kênh dùng khoảng nửa mở. `RegionAt` của kênh trả −1 khi điểm không ở trong nước; khớp đầu tiên thắng; nếu không khớp thì lấy vùng cuối.

### JS (`packages/game-data/geometry.mjs`, bản tham chiếu)

- Gồm `isWalkable`, `inWater`, `worldBounds`, `channelCoords`, `isLakeWorld`.
- Nhánh hồ chuyển nguyên văn; `validate.mjs` re-export.
- Không có `regionAt` ở JS (bất biến 2).

## 2. Schema và validator (JS và Go, mỗi luật test cả hai phía)

1. `world.lake` và `world.channel`: có đúng một.
2. Ràng buộc theo loại hình học:
   - Hồ cần `shoreBandM`.
   - Kênh cần `walkNM` với `n0 < n1 <= 0`, có `solids` (mặc định rỗng), `lengthM > 0`, `widthM > 0`.
3. `solids`: id không trùng, nằm trong kênh.
4. `features.reedArcs`: hồ bắt buộc, kênh cấm.
5. Vùng: hồ dùng `circle`/`shoreBand`; kênh dùng `strip`/`rect`. Các `strip` phủ kín `[0, widthM]`, và vùng cuối phải là `strip`.
6. Mọi điểm spawn phải đi được.
7. Để sang Bước 1: `minSpawnSpacingM`, khoảng cách spawn tới hai đầu kênh, luật `kind: river ⇔ current`, khối rắn nằm trong nước chậm.

## 3. Fixture và vector

- **Fixture `packages/game-data/fixtures/flat-channel.patch.json`:**
  - Zone `channel_flat_01`, `kind` river, không có `current`.
  - Hình học, kè, spawn và habitat lấy theo v2 mục D.
  - Chỉ dùng để kiểm hạ tầng; sông không có trong dữ liệu thật.
- **Vector:**
  - `make-movement-vectors.mjs` chọn zone theo id `freshwater_lake_01`; vector của hồ **không được sinh lại**.
  - File mới `testdata/movement-vectors-channel.json` và `testdata/geometry-vectors.json`.
  - `--check` kiểm cả ba file.

## 4. Sổ chỗ ngồi toàn server

`session/manager.go`, `session.go`, `room.go`, file mới `seats.go`; `wsapi` không đổi.

- **Trạng thái:** `Manager.seats map[userID]{zoneID, token}` và cổng theo tài khoản (`lockUser`), cùng do `m.mu` bảo vệ.
- **Không deadlock:** không bao giờ giữ `m.mu` khi chờ phòng; goroutine phòng chỉ lấy `m.mu` trong chốc lát.
- **Luồng `Join`:**
  1. Lấy cổng của tài khoản.
  2. Nếu sổ ghi khu vực khác: gọi `evict` ở phòng cũ qua `cmdEvict`.
     - Có `no_takeover` và chỗ đang được chơi thật: trả `REASON_ALREADY_PLAYING`.
     - Ngược lại: `remove(ReasonReplaced)`. Cá đang mắc thành ABANDONED, kết nối cũ đóng với 4004, phát `PlayerLeft`.
  3. Đặt chỗ **trước** khi phòng mới nhận người chơi, ghi lại sau khi thành công, xóa nếu thất bại.
- **Nhả chỗ:** `room.remove` gọi `onSeatFreed`, nên mọi đường gỡ đều nhả chỗ. `detach` (đang giữ chỗ) thì không.
- **Cái giá đã chấp nhận:** nếu khu vực mới đầy (`SESSION_FULL`) sau khi đã đuổi khỏi khu vực cũ, chỗ cũ mất. Nâng cấp thành reserve/commit thêm khoảng 0,5 ngày nếu review không chấp nhận.
- **Câu chữ 4004:** "…joined from another tab, device or fishing spot".

## 5. Client

- **`zone.ts`:** `DEFAULT_ZONE_ID`, `listZones`, `resolveZoneId(?zone=)`, `loadZone(id)`. `startGame` nhận `zoneId`.
- **Màn chọn khu vực `ui/ZonePicker.tsx`:**
  - Mở bằng nút "Đổi chỗ câu". Nút chỉ hiện khi có từ hai khu vực trở lên, nên hiện đang ẩn với dữ liệu thật.
  - Khi chọn: gửi `LeaveSession`, rồi `location.assign('?zone=…')`.
- **Gỡ chỗ gắn cứng vào hồ:**
  - `terrain.ts` (nhánh kênh graybox);
  - `lakeScene.buildWater` và hộp xám cho khối rắn;
  - `placement` chỉ chạy cho hồ;
  - `signIntake` dùng `inWater`;
  - fake server, fake link, fake bot;
  - test dự đoán chạy cho cả hai loại hình học;
  - `smoke --zone`.

## 6. R0 (giữ từng bit trên hồ, không sinh lại)

Chụp trước và sau khi sửa, rồi diff, với đầu ra `-v` đã lọc bỏ thời gian chạy:

- `git diff --exit-code` trên các file testdata: vector di chuyển, vector fight, vector đầu cần, testdata của golden.
- `TestFloatGolden`, `TestFloatGoldenRoom`.
- Vector fight; `bell.test.mjs`.
- `make-movement-vectors.mjs --check`; `go test ./internal/world`.
- `TestMeasurements -v`; `TestSnakeheadMeasurements -v -data.fixture=snakehead-lake`.
- `TestPeriodTrack|TestRecastAroundPeriodChange -v`.
- `TestJourneyD3 -journey.d3seeds=100`; `TestJourneyMeasure -v`.
- `make check`.

## 7. R12 (gói `session`, `-race`, có timeout)

`invariant(t)`: mỗi tài khoản có mặt ở nhiều nhất một phòng, và sổ khớp với phòng. Các ca:

1. Tiếp quản sang khu vực khác.
2. `no_takeover` khi chỗ đang được chơi.
3. `no_takeover` khi chỗ đang giữ vì mất kết nối.
4. Tab ẩn.
5. Đang fight thì thành ABANDONED và không lưu cá.
6. Leave tới muộn.
7. Hai Join song song (200 lần).
8. Join cùng tick hết `reconnectGrace`.
9. Khu vực mới đầy.
10. Mọi đường gỡ đều nhả chỗ.
11. Tắt server giữa lúc đuổi.
12. Các test resume hiện có vẫn đạt.

Thêm một test đầu cuối 4004 ở `wsapi`.

## 8. Thứ tự

0. Chụp mốc R0.
1. JS hình học, validator, fixture, vector.
2. Go hình học, loader, vùng.
3. Sổ chỗ ngồi, song song với 1–2.
4. Client, sau 1.
5. QA: R0 sau khi sửa, R12, chạy trên trình duyệt cả hồ và kênh.
6. Review đối kháng.
