# Thiết kế Phase 4 – Multiplayer

Phiên bản: v4.1 (2026-12-03). v1–v3 do agent `game-architect` soạn; v4 là bản sửa trực tiếp theo review lần 3 và quyết định (e) mới của người dùng. Trạng thái: v1–v3 đã qua review đối kháng; v4 chưa được review.

Đã chốt ở PLAN.md mục 16:
- Đăng nhập bằng tên + mật khẩu, mật khẩu băm argon2id.
- Cá là tài nguyên chung của cả hồ.

Người dùng chốt thêm ngày 2026-12-03:

| | Quyết định |
|---|---|
| (a) | Mất kết nối giữa fight: giữ chỗ 20 giây, máy không quay. Quá 20 giây là bỏ cuộc: không lưu cá, vào lại ở điểm spawn. |
| (b) | Khi có người kéo cá lên bờ, cả hồ thấy loài và cân nặng. Đứt dây hay tuột cá thì người xem không được thông báo. |
| (c) | Đăng xuất là thoát mọi nơi. Cookie sống 30 ngày. Không có bảng phiên. |
| (d) | Tên hiển thị tách khỏi tên đăng nhập, chọn lúc đăng ký, không cần duy nhất, chưa đổi được. |
| (e) | Đang kéo cá mà người chơi không điều khiển (mất mạng, ẩn tab): trận kéo cá **đóng băng** nguyên trạng (cá, lực căng, sức cá, đồng hồ trận đều đứng yên) cho tới khi người chơi quay lại, rồi chạy tiếp từ đúng chỗ đó. Quá thời gian giữ chỗ thì ABANDONED, không lưu. Chốt lại ngày 2026-12-03 sau review lần 3 (bản trước "giữ cá ở bờ" không giữ được cá: dây chùng làm cá tuột sau 2–5 giây). |
| (f) | Tab ẩn mà kết nối còn sống: giữ chỗ tối đa 5 phút. Client tự ngừng quay máy khi tab ẩn. Cá cắn mà không giật thì mất mồi như thường. Quá 5 phút thì nhường chỗ. |

## 1. Tổng quan

`WorldSnapshot` đã gửi `PlayerState` và `FishingState` của mọi người cho cả phòng mỗi tick. Phase 4 còn phải làm:
- đăng nhập;
- gắn chỗ trong hồ với tài khoản, gồm các trường hợp: đang có mặt, tab ẩn, mất kết nối, kết nối lại;
- ghi `catch_records`;
- client vẽ người chơi khác.

Sức chứa vẫn là `maxPlayers` = 8. Luật "mỗi tài khoản một chỗ" tính trong từng hồ; MVP chỉ có một hồ.

## 2. Auth

### 2.1 Endpoint

Các endpoint nằm trong `internal/httpapi`. Mọi POST đều phải:
- có `Content-Type` là `application/json`, đọc bằng `mime.ParseMediaType`; tham số duy nhất được nhận là `charset=utf-8`;
- có body tối đa 4 KiB;
- có `Origin` nằm trong allow-list của `/ws`, nếu request mang header này.

| Request | Thành công | Lỗi |
|---|---|---|
| `POST /api/v1/auth/register` `{username, password, displayName}` | 201 `{userId, displayName}` + Set-Cookie | 400 `invalid_username` / `invalid_password` / `invalid_display_name`; 409 `username_taken`; 429 + `Retry-After`; 503 |
| `POST /api/v1/auth/login` `{username, password}` | 200 + Set-Cookie | 401 `invalid_credentials` (giống hệt nhau khi sai tên hay sai mật khẩu); 429; 503 |
| `POST /api/v1/auth/logout` (body rỗng hoặc `{}`) | 204: gọi `BumpEpoch` rồi `Revoke` | 401 nếu cookie không qua `Authenticate`; 429 + `Retry-After` (Phase 7); 503 khi DB lỗi. **Mọi phản hồi** của logout đều kèm `Set-Cookie` với `Max-Age=0` |
| `GET /api/v1/auth/me` | 200 `{userId, displayName}` | 401; 429 + `Retry-After` (Phase 7); 503 |
| `GET /api/v1/me/catches?limit=N` | 200 `[{speciesId, weightG, caughtAt, locationId}]` | 401; 429 + `Retry-After` (Phase 7); 503 |

- Phase 7 (review bảo mật S5): `/auth/me`, `/me/catches` và `/me/journal` dùng chung một bucket theo cookie phiên (tài khoản và epoch của cookie), `/auth/logout` một bucket riêng như vậy; kiểm sau chữ ký cookie, trước database. Cookie có epoch mà process đã biết là bị thu hồi nhận 401 ngay, không chạm DB.

- `limit`: từ 1 đến 50, mặc định 20; giá trị ngoài khoảng bị kẹp về biên.
- Mọi endpoint dùng cookie (`/logout`, `/me`, `/me/catches`, `/ws`) đều đi qua `Authenticate`: kiểm HMAC và hạn, đọc user từ DB, so epoch (2.5). Chỉ kiểm HMAC là không đủ.
- Khi chạy với `DATABASE_OPTIONAL`, mọi endpoint auth và `/ws` trả 503.

### 2.2 Tên đăng nhập, tên hiển thị, mật khẩu

**Tên đăng nhập (`username`):**
- Chuẩn hóa: bỏ khoảng trắng hai đầu, NFC, chữ thường.
- Phải khớp `^[a-z][a-z0-9_]{2,19}$`.
- Chuỗi đã chuẩn hóa là khóa của bộ giới hạn ở 2.4.
- Không được coi là bí mật: đăng ký trả 409 khi tên đã có, và người chơi có thể đặt tên hiển thị trùng tên đăng nhập. Vì vậy cơ chế chống khóa tài khoản người khác không dựa vào việc giấu tên.

**Tên hiển thị (`displayName`):**
- Dùng `NormalizeDisplayName`, chuyển hàm này sang `internal/names`.
- Không cần duy nhất, chưa đổi được (d).
- Server không bao giờ gửi `username` cho người chơi khác.

**Mật khẩu:**
- NFC, dài 10–128 code point, tối đa 512 byte.
- Không có luật thành phần (không bắt buộc chữ hoa, số, ký tự đặc biệt).
- Không được trùng tên đăng nhập.

### 2.3 Băm mật khẩu (argon2id)

- Thư viện: `golang.org/x/crypto/argon2`.
- Tham số: m=19456 KiB, t=2, p=1; salt 16 byte; khóa 32 byte. Lưu dạng PHC.
- So sánh bằng `subtle.ConstantTimeCompare`.
- Toàn process chỉ chạy tối đa 4 phép băm cùng lúc. Chờ quá 2 giây thì trả 503.
- Tên không tồn tại vẫn băm với một hash giả, để thời gian trả lời như nhau.

### 2.4 Giới hạn đăng nhập sai (`auth.Limiter`)

Bộ giới hạn nằm trong bộ nhớ, mất khi server khởi động lại. Tham số đọc từ `AUTH_*`; Makefile dev đặt mức cao hơn.

```go
func (l *Limiter) BeginLogin(username, ip string, now time.Time) (*Attempt, error) // reserve before hashing
func (a *Attempt) Succeed(now time.Time) // pair counter reset, provisional IP failure removed, ip -> knownIPs(username)
func (a *Attempt) Fail()                 // provisional failure stays
// The caller always ends an Attempt (defer a.Fail()). Both release the in-flight mark.
```

`BeginLogin` chạy dưới một mutex:
1. Kiểm tra các luật L1–L4.
2. Nếu qua: ghi trước một lần sai tạm cho cặp (tên, IP) và cho IP, rồi đánh dấu tên đang được băm.

| Luật | Khóa | Ngưỡng | Hành vi |
|---|---|---|---|
| L1 | (username, ipKey) | 5 lần sai trong 15 phút trượt | Chặn cặp này |
| L2 | Khối IP: IPv4 /32, IPv6 /48 | 50 lần sai trong 15 phút | Chặn khối IP, trừ cặp (username, IP) đã nằm trong `knownIPs` |
| L3 | username | 1 phép băm cùng lúc | 429 `Retry-After: 1` |
| L4 | username, chỉ với IP không nằm trong `knownIPs` (tối đa 8 IP, nhớ 30 ngày) | Sau 10 lần sai trong 15 phút, cộng từ mọi IP | Làm chậm còn 1 lần thử mỗi 5 giây cho cả tài khoản |

- Không có khóa cứng nào chỉ theo tên đăng nhập.
- Đăng ký: mỗi khối IP tối đa 5 lần thành công và 20 lần thử mỗi giờ, cũng giữ chỗ trước khi băm.
- Đang bị chặn thì luôn trả 429, kể cả khi mật khẩu đúng.
- **Bảng khóa không được để kẻ tấn công xóa bộ đếm của người khác** (sửa sau review code bước 2, 2026-12-03; bản trước "đầy thì đuổi khóa cũ nhất" bị khai thác: 100 000 request tên rác trong 2 giây xóa được bộ đếm của nạn nhân):
  - Xét L1–L4 bằng cách **chỉ đọc**: không tạo khóa, không làm mới thứ tự. Chỉ tạo hoặc chạm khóa khi request được phép băm.
  - Tên sai định dạng trả 401 ngay: không tạo khóa, **không băm** (regex là công khai nên trả lời nhanh không lộ gì; nếu băm thì flood tên rác chiếm hết cổng băm của người thật). Tên đúng định dạng mà không tồn tại vẫn đi qua DB và hash giả như cũ.
  - Hạn mức riêng cho từng loại khóa (user, cặp, khối IP). Đầy thì đuổi theo thứ tự: khóa không giữ gì; rồi khóa cũ nhất chỉ còn `knownIPs` (mất miễn trừ L2/L4 của tài khoản đó, không mất lần sai nào). Khóa còn lần sai trong cửa sổ hoặc đang băm không bao giờ bị đuổi. Không còn gì để đuổi thì trả 429 cho request **tạo khóa mới**, không ảnh hưởng khóa đã có.
  - Trước `Limiter` có một bộ giới hạn tần suất rẻ theo khối IP (token bucket) cho **login và register**, để flood bị chặn trước khi chạm bảng khóa. Endpoint dùng cookie (`/logout`, `/me`, `/me/catches`) đã qua `Authenticate` nên không đặt bucket; logout không bao giờ bị từ chối vì tần suất của địa chỉ. Phase 7: các endpoint này có bucket theo cookie phiên, không theo địa chỉ (mục 2.1), nên vẫn không ai khác làm logout bị từ chối được.

### 2.5 Token phiên

**Cookie `ufj_session`:**
- `HttpOnly; SameSite=Strict; Path=/; Max-Age=2592000` (30 ngày, hạn tuyệt đối).
- `Secure` bật/tắt bằng `AUTH_COOKIE_SECURE`.

**Giá trị:**

```
v1.<b64url(userID 16B | epoch u32 | expUnix u64)>.<b64url(HMAC-SHA256(AUTH_TOKEN_KEY, "ufj-session-v1" ‖ payload))>
```

- So chữ ký bằng `hmac.Equal`.
- `AUTH_TOKEN_KEY` bắt buộc, tối thiểu 32 byte; thiếu thì server thoát với mã 1.

**`Authenticate(ctx, cookie)`** chỉ trả `User` khi cả ba điều sau đúng:
1. HMAC hợp lệ và cookie chưa hết hạn.
2. Đọc được user (`UserByID`). Lỗi DB thì trả `ErrUnavailable` (503).
3. `token.epoch == user.session_epoch` và `token.epoch >= minEpoch[userID]`.

**Logout:**
1. Gọi `Authenticate`.
2. Tăng epoch có điều kiện:
   ```sql
   UPDATE users SET session_epoch = session_epoch + 1
   WHERE id = $1 AND session_epoch = $2
   RETURNING session_epoch
   ```
   Không dòng nào được cập nhật thì trả 401.
3. Gọi `Revoke`.

Nhờ vậy, một cookie đã bị thu hồi không thể gọi logout lần nữa để đá chủ tài khoản.

Không có bảng phiên (c). Cái giá: không thu hồi được riêng từng thiết bị, và lộ khóa ký là giả được token cho mọi tài khoản.

### 2.6 Xác thực WebSocket

`wsapi.ServeHTTP` làm theo thứ tự:
1. Kiểm origin.
2. Kiểm HMAC và hạn của cookie, chưa chạm DB. Sai thì 401. Phase 7: epoch dưới `minEpoch[userID]` cũng 401 ngay.
3. Phase 7 (review bảo mật S2, S5): bucket bắt tay theo tài khoản tại epoch của cookie, rồi bucket theo địa chỉ; hết thì 429 + `Retry-After`. Chỉ bắt tay có chữ ký hợp lệ mới tốn token.
4. `acquire` slot: toàn server (503), theo địa chỉ (429); Phase 7: kiểm sớm số socket của tài khoản (tối đa 2, 429), nhưng socket chỉ được tính cho tài khoản ở bước 6.
5. `UserByID` với timeout 2 giây.
   - Lỗi DB: 503.
   - Không thấy user, hoặc epoch lệch: 401. Phase 7: khi DB có epoch mới hơn cookie, `minEpoch[userID]` được nâng lên epoch đó (`RaiseMinEpoch`, không đóng kết nối), nên cookie cũ hơn sau đó bị từ chối ở bước 2.
   - Có lỗi thì trả lại slot.
6. Tạo `c.peer = h.sessions.NewPeer()`, rồi dưới `h.mu`:
   - nếu `epoch < minEpoch[userID]` thì 401;
   - Phase 7: tài khoản đã có 2 socket thì 429;
   - ngược lại ghi `c` vào `h.users[userID]` và tính socket cho tài khoản.
7. `Accept`. Lỗi thì gỡ `c` khỏi registry (dưới `h.mu`) và trả slot.

```go
func (h *Handler) Revoke(userID uuid.UUID, epoch int32) // under h.mu: minEpoch = max(minEpoch, epoch); peer.Close(ReasonLoggedOut) for every registered conn
```

- Mọi kết nối trong registry đều đã có peer, nên `Revoke` không bao giờ gặp peer nil.
- Một `JoinSession` đến cùng lúc với cú đá sẽ gặp peer đã đóng; `room.join` hiện đã từ chối trường hợp này.

### 2.7 Interface Go

```go
package auth
type User struct{ ID uuid.UUID; DisplayName string; Epoch int32 }
type Store interface {
    CreateUser(ctx context.Context, username, displayName, hash string) (User, error) // ErrUsernameTaken on 23505
    UserByUsername(ctx context.Context, username string) (User, string, error)
    UserByID(ctx context.Context, id uuid.UUID) (User, error)
    BumpEpoch(ctx context.Context, id uuid.UUID, expect int32) (int32, bool, error) // false: epoch already moved
}
type Revoker interface{ Revoke(userID uuid.UUID, epoch int32) }
func (s *Service) Register(ctx context.Context, username, password, displayName, ip string) (User, string, error)
func (s *Service) Login(ctx context.Context, username, password, ip string) (User, string, error)
func (s *Service) Logout(ctx context.Context, cookie string) error
func (s *Service) Verify(cookie string, now time.Time) (uuid.UUID, int32, error) // HMAC + expiry only
func (s *Service) Authenticate(ctx context.Context, cookie string) (User, error)  // Verify + DB + epoch
func HashPassword(pw string) (string, error)
func VerifyPassword(encoded, pw string) (bool, error)
// errors: ErrInvalidCredentials, ErrUsernameTaken, ErrRateLimited{RetryAfter}, ErrInvalid{Username,Password,DisplayName}, ErrBusy, ErrUnavailable, ErrRevoked
```

## 3. Schema: migration `0002_auth_and_catches.sql`

Mỗi migration chạy trong một transaction (`migrate.go:223`).

```sql
-- 0002_auth_and_catches: accounts and catch records for Phase 4.
-- Assumes users and catch_records are empty: no code wrote them before Phase 4.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM users) OR EXISTS (SELECT 1 FROM catch_records) THEN
    RAISE EXCEPTION '0002_auth_and_catches requires empty users and catch_records';
  END IF;
END $$;

ALTER TABLE users
  ADD COLUMN username      text    NOT NULL CHECK (username ~ '^[a-z][a-z0-9_]{2,19}$'),
  ADD COLUMN password_hash text    NOT NULL CHECK (password_hash LIKE '$argon2id$%'),
  ADD COLUMN session_epoch integer NOT NULL DEFAULT 0 CHECK (session_epoch >= 0);
ALTER TABLE users ADD CONSTRAINT users_username_key UNIQUE (username);

ALTER TABLE catch_records RENAME COLUMN weight TO weight_g;
ALTER TABLE catch_records DROP COLUMN length;
ALTER TABLE catch_records
  ADD COLUMN catch_id uuid NOT NULL,
  ADD COLUMN line_id  text NOT NULL CHECK (line_id <> ''),
  ADD COLUMN hook_id  text NOT NULL CHECK (hook_id <> '');
ALTER TABLE catch_records ADD CONSTRAINT catch_records_catch_id_key UNIQUE (catch_id);
ALTER TABLE catch_records DROP CONSTRAINT catch_records_validation_status_check;
ALTER TABLE catch_records ADD CONSTRAINT catch_records_validation_status_check CHECK (validation_status = 'validated');
```

**Các câu hỏi ở PLAN.md 16.1 được giải quyết:**

| Câu hỏi | Quyết định |
|---|---|
| `validation_status` | Chỉ có `'validated'` |
| Chống ghi trùng | `catch_id` UNIQUE, do server sinh |
| `line_id`, `hook_id` | Thêm cả hai |
| Chiều dài | Bỏ cột; nếu Phase 5 cần thì tính từ cân nặng |
| Đơn vị cân nặng | Gram, số nguyên, cột `weight_g` |
| `game_sessions` | Upsert cùng transaction với bản ghi bắt cá; `ended_at` để NULL |

**Phương pháp câu:** lấy từ dữ liệu, không hardcode.
- Parse `methods` trong `zones.json` thành `Zone.Methods []string`.
- Ở Phase 4, kiểm có đúng một phần tử và phần tử đó thuộc `{"float"}`.
- Bản ghi dùng `zone.Methods[0]`.

**Gear:** thêm `HookID`.

### Ghi database mà không chặn tick

```go
type CatchRecord struct {
    CatchID, UserID, SessionID uuid.UUID; SessionStartedAt time.Time
    SpeciesID string; WeightG uint32
    BaitID, RodID, ReelID, LineID, HookID, Method, LocationID string
    CaughtAt time.Time
}
func NewCatchWriter(s *Store, logger *slog.Logger, queueLen int) *CatchWriter
func (w *CatchWriter) Submit(rec CatchRecord) bool      // non-blocking
func (w *CatchWriter) Close(ctx context.Context) error  // stop accepting, drain until ctx ends, log leftovers
```

- `session` chỉ thấy interface `CatchSink`.
- Mỗi bản ghi là một transaction: upsert `game_sessions`, rồi `INSERT catch_records … ON CONFLICT (catch_id) DO NOTHING`.
- Hàng đợi 4096 bản ghi. Không cam kết giữ thứ tự ghi.

**Xử lý lỗi theo loại:**

| Loại | Gồm | Xử lý |
|---|---|---|
| Tạm thời | `net.Error`, `pgconn.Timeout`, `io.EOF`, kết nối đóng, SQLSTATE `08*`, `25006`, `53*`, `55P03`, `57014`, `57P01`–`57P03`, `40001`, `40P01` | Thử lại, backoff 0,5–30 giây, không giới hạn số lần cho tới khi `Close` hết hạn |
| Vĩnh viễn | SQLSTATE `22*`, `23*`, `42*` trừ `42501`, `42P01` | Log ERROR kèm bản ghi, bỏ |
| Khác | Lỗi encode, `0A*`, `54*`, `XX*`, `42501`, `42P01`, lỗi lạ | Thử tối đa 5 lần, rồi log ERROR kèm bản ghi và bỏ |

- `Submit` trả false thì log ERROR kèm bản ghi.
- Khi `OutcomeLanded`, room dựng một `CatchRecord`: `CatchID` lấy từ `r.newUUID()`, `CaughtAt = r.now`.
- Kết quả ABANDONED không tạo bản ghi.

**Thứ tự tắt:** dùng `defer` trong `main.go`, nên chạy đúng thứ tự ở mọi đường return, kể cả khi `ws.Wait` lỗi:
1. `stopGame`
2. `sessions.Wait`
3. `writer.Close`, với context riêng 10 giây
4. `db.Close`

## 4. Một tài khoản một chỗ trong hồ

```go
type JoinRequest struct{ ProtocolVersion uint32; ZoneID string; UserID uuid.UUID; DisplayName string; NoTakeover bool }
// player gains: userID; gen uint64; peer may be nil; lastMoveTick, lastMsgTick, lostSince uint64;
//               reelWanted bool; slowMarked bool; lastResult []byte; lastResultTick uint64
// Member and every command carry gen; room ignores gen != p.gen.
```

`room.join` tìm người chơi theo `userID`:
- **Chưa có:** tạo mới ở điểm spawn.
- **Có, và đang chơi** (có `PlayerMove` trong `awayAfterS` gần nhất, peer còn sống):
  - `NoTakeover` thì trả `REASON_ALREADY_PLAYING`;
  - không thì thay thế kết nối cũ.
- **Có, và đang hidden, lost hoặc không có peer:** thay thế hoặc resume. `NoTakeover` không chặn trường hợp này, vì sau khi mất mạng im lặng, server có thể vẫn còn gắn peer cũ.

**Resume và thay thế** làm theo thứ tự:
1. Encode Welcome và gửi `newPeer.Send(welcome)`. Thất bại thì từ chối với lý do UNSPECIFIED, không đổi trạng thái gì (giống `room.go:204`).
2. Nếu có peer cũ: `oldPeer.Close(ReasonReplaced)` (mã 4004).
3. `gen++`, gắn peer mới; `lostSince = 0`; `lastMsgTick = tick`. **Không** gán `lastMoveTick`: trận chỉ chạy tiếp khi `PlayerMove` thật đầu tiên đến. Để `no_takeover` vẫn bị chặn ngay sau resume, dùng mốc riêng `joinedTick = tick` (chỗ coi như đang chơi trong `awayAfterS` sau resume).
4. Làm rỗng `queue` và `fishIntent`; đưa `seq` về 0; `reelWanted = false`.
5. Gửi lại `lastResult` theo luật ở mục 7.

Không broadcast `PlayerJoined`. Chỗ đang giữ (hidden hoặc lost) vẫn tính vào `maxPlayers`.

## 5. Gửi trạng thái người chơi cho người khác

**Server:**
- Giữ nguyên snapshot broadcast mỗi tick, không lọc theo khoảng cách. Ước lượng chưa đo: khoảng 27 KB/s cho mỗi client khi có 8 người.
- `FishingState` không chứa loài hay cân nặng.
- `FishingResult` chỉ có loài khi cá đã mắc câu, và chỉ có cân nặng khi cá đã lên bờ.

**Client (`src/game/remote/`):**
- `RemoteSnapshotBuffer` theo từng người chơi, giữ khoảng 1 giây.
- Vẽ ở thời điểm `serverTick − 3` (`interpDelayTicks`).
- Nội suy tuyến tính; `yaw` theo góc ngắn nhất.
- Ngoại suy tối đa 1 tick. Nhảy quá 2 m thì dịch chuyển thẳng.
- Không prediction cho người khác.
- Mannequin và bảng tên vẽ bằng Babylon. Người chơi đang `away` thì bảng tên mờ đi.

**`.proto` V2:**

```proto
enum ProtocolVersion { PROTOCOL_VERSION_UNSPECIFIED = 0; PROTOCOL_VERSION_V1 = 1; PROTOCOL_VERSION_V2 = 2; }

message JoinSession {
  reserved 2; reserved "display_name";
  uint32 protocol_version = 1;
  string zone_id = 3;
  // Set by automatic reconnects: do not take the account's seat while it is
  // actively played (movement input within the last few seconds);
  // a seat that is idle, hidden or lost is taken over.
  bool no_takeover = 4;
}
// JoinRejected.Reason: REASON_ALREADY_PLAYING = 5;   (REASON_INVALID_NAME kept, no longer sent)
message Welcome     { /* 1..7 */ bool resumed = 8; }
message PlayerState { /* 1..7 */ bool away = 8; }  // the player has not been controlling the game for a few seconds (tab hidden or connection lost); seat held
// FishingResult.Outcome: OUTCOME_ABANDONED = 8;
// Close codes: 4004 replaced, 4005 logged_out, 4006 seat_released
```

Chú thích của `ReelInput` phải ghi hợp đồng mới: máy chỉ quay khi server đang nhận `PlayerMove` (mục 7).

## 6. Hoạt động câu cá của người khác

**Người xem thấy:**
- cần câu cong theo lực căng;
- dây câu, vẽ bằng khoảng 8 đoạn;
- phao bay khi ném, nhấp nhô khi cá cắn;
- vệt nước hoặc bắn nước khi fight.

**Khi một người kéo cá lên bờ (b):**
- con cá hiện trong tay người đó khoảng 3 giây;
- dòng chữ "Tên – Cá chép 2,3 kg" hiện trên đầu người đó;
- một dòng thông báo cho cả hồ, tự tắt sau 5 giây.

**Kết quả khác** (đứt dây, tuột cá, hụt): người xem chỉ thấy dây và phao biến mất, không có thông báo.

**Cấu trúc client:**
- Tách `AnglerRig` (vẽ cần, dây, phao cho bất kỳ ai) khỏi phần chỉ dành cho người chơi của mình.
- `RemoteFishingFrame` chỉ suy từ message của server.
- "Cá của tôi" lấy từ `/api/v1/me/catches`.

**Dấu hiệu mặt nước (G1):** giữ nguyên.

## 7. Có mặt, tab ẩn, mất kết nối, kết nối lại

**Thông số** nằm trong khối mới `session` của `fishing.json`. Server đổi sang tick lúc load. Validate ở cả JS và Go. Client đọc từ `@ufj/game-data`.

| Tham số | Giá trị | Trạng thái | Dùng để |
|---|---|---|---|
| `presentLeaseS` | 0,5 | assumed | Fight chỉ chạy khi có `PlayerMove` trong khoảng này; quá thì đóng băng |
| `awayAfterS` | 3 | assumed | Bật cờ `away`; cho phép tiếp quản kể cả khi có `no_takeover` |
| `lostAfterS` | 5 | assumed | Không nhận được message nào (kể cả Ping) thì coi là lost |
| `reconnectGraceS` | 20 | người dùng chốt (a) | Giữ chỗ khi lost |
| `hiddenSeatS` | 300 | người dùng chốt (f) | Giữ chỗ khi kết nối còn sống nhưng không có `PlayerMove` |

**Mốc "đang chơi":** hidden, `away` và luật chặn `no_takeover` dùng `max(lastMoveTick, joinedTick)`, để người vừa vào hoặc vừa resume chưa kịp đi bước nào không bị coi là ẩn từ lâu. Present và đóng băng chỉ dùng `lastMoveTick`.

**Bốn trạng thái.** Server dùng hai mốc:
- `lastMoveTick`: tick nhận được `PlayerMove` gần nhất, tính lúc message **đến**, không phải lúc xử lý;
- `lastMsgTick`: tick nhận được lệnh bất kỳ gần nhất (move, fish, ping).

| Trạng thái | Điều kiện | Máy và cá | `away` | Hết chỗ khi |
|---|---|---|---|---|
| present | `tick − lastMoveTick ≤ presentLease` | Fight chạy bình thường, máy quay theo `reelWanted` | Không | — |
| không điều khiển | Quá `presentLease` | Fight đóng băng; chờ cắn và cắn vẫn chạy | Bật sau `awayAfterS` | Không tự hết |
| hidden | Không có move quá `awayAfterS`, nhưng có message trong `lostAfterS` | Như trên | Có | `tick − lastMoveTick ≥ hiddenSeatS` |
| lost | Không có message trong `lostAfterS`, hoặc peer đã đóng | Như trên | Có | `tick − lostSince ≥ reconnectGraceS` (`lostSince` lấy lần phát hiện sớm nhất) |

**Khi hết chỗ:**
1. `Abandon()`.
2. Broadcast `FishingResult`.
3. `remove`, broadcast `PlayerLeft`.
4. Đóng peer, nếu còn, với mã 4006.

Vào lại sau đó là xuất hiện ở điểm spawn. Không có bản ghi cá.

**Đóng băng fight theo lease** (áp (e)):
- Mỗi tick, room gọi `angler.SetFrozen(!present)` và `angler.SetReeling(p.reelWanted)`.
- Khi `frozen` và phase là FIGHTING, `Angler.Tick` **không** gọi `stepFight`: vị trí cá, lực căng, stamina, các bộ đếm (slack, wear, bolt) và thời gian trận (`maxFightS`) đều đứng yên. Snapshot vẫn gửi trạng thái đứng yên đó.
- Các phase khác không đóng băng: đang chờ thì cá vẫn có thể cắn; đang cắn mà không giật thì ra MISS_LATE hoặc BAIT_STOLEN như thường (f).
- Trở lại present thì fight chạy tiếp từ đúng trạng thái cũ.
- `FishingState.reeling` gửi `reelWanted`. Client (HUD, rig của người xem) quyết hình ảnh "đang quay" bằng `reel_speed_ms > 0`, không bằng `reeling`.
- Khi đóng băng, `Angler.View()` trả `ReelSpeedMs = SlipSpeedMs = 0` và `Wearing = false`, để không ai thấy hay nghe guồng quay, drag nhả dây hay cảnh báo mòn dây trong lúc trận đứng yên.
- Cái giá:
  - mạng giật hay một frame dài quá 0,5 giây làm fight khựng lại chừng đó; không mất cá;
  - người xem thấy cá và dây đứng yên trong lúc người câu vắng.
- Không có lợi khi cố tình vắng mặt: cá không hồi sức trong lúc đóng băng, và trận chạy tiếp từ đúng chỗ dừng.
- Mô hình fight (`fight.go`) và vector không đổi: đóng băng nằm ở `Angler`, không ở `stepFight`.

```go
func (a *Angler) SetFrozen(frozen bool) // FIGHTING does not step while frozen; other phases are unaffected
func (a *Angler) Abandon() Event        // FIGHTING -> ABANDONED; CASTING/WAITING/BITING -> RETRIEVED; IDLE -> EventNone
```

**Tab ẩn** (f):
- Khi `visibilitychange` chuyển sang `hidden`, client nhả nút quay và gửi ngay `ReelInput(reeling=false)`, bỏ qua cooldown.
- Ping chạy bằng `setInterval`, nên vẫn chạy khi tab ẩn. Đổi `pingIntervalMs` từ 2000 xuống 1000.
- Trong lúc tab ẩn, người chơi ở trạng thái hidden, và người khác thấy `away`.
- (e) vẫn áp dụng: trận kéo cá đóng băng; quay lại trong 5 phút thì chạy tiếp.
- Cá cắn mà không giật thì ra MISS_LATE hoặc BAIT_STOLEN như thường.
- Ping giữ `IdleTimeout` 30 giây không bị kích hoạt.

**Phân loại `CloseReason`:**

| Lý do | Room làm gì |
|---|---|
| `Gone`, `Slow`, `Idle` | Detach: `peer = nil`, đặt `lostSince` |
| `Left`, `LoggedOut`, `RateLimited`, `Malformed` | Xóa người chơi ngay, có `Abandon` |
| `Replaced` | Chỉ xảy ra trong `join`; lệnh `Leave` mang `gen` cũ bị bỏ qua |
| `SeatReleased` | Room tự tạo khi hết chỗ |
| `Shutdown` | `closeAll` |
| `JoinRejected`, `JoinTimeout` | Không bao giờ là member |

**Sửa các đường code hiện có:**
- `serve` gọi `member.Leave(c.peer.Reason())`.
- `send` và `broadcast` bỏ qua người chơi có `peer == nil`.
- `send` chỉ thêm người chơi vào `r.slow` khi `!p.slowMarked`, rồi đặt `slowMarked`.
- `flushSlow`:
  - bỏ qua id không tìm thấy hoặc có `peer == nil`;
  - lấy `reason = p.peer.Reason()`; nếu là `None` thì `Close(ReasonSlow)`;
  - áp bảng `CloseReason` ở trên;
  - xóa `slowMarked`.
- `closeAll` và `remove` bỏ qua `peer == nil` khi đóng peer (người chơi lost không có peer).
- Người chơi hết chỗ được gom thành danh sách id trong `step`, rồi `remove` **sau** vòng lặp duyệt `r.players`, không xóa giữa vòng lặp.
- `reelWanted` được xóa khi angler về IDLE (mọi `FishingResult`) và khi `CastRequest` được chấp nhận, để trận sau không bắt đầu với máy đang quay. Thứ tự trong `applyFishIntent`: xóa `reelWanted` khi cast được chấp nhận **trước**, rồi mới áp lại `ReelInput` đi cùng tick (`session/fishing.go:150-156`).
- `remove`:
  1. ghi phase hiện tại vào `before`;
  2. gọi `Abandon()`; có kết quả thì broadcast;
  3. gọi `syncBait(p, before, view)`: trước đó là BITING thì `EndBite`, là WAITING thì `RemoveBait`;
  4. broadcast `PlayerLeft`.

**`lastResult`:** mọi `FishingResult` của người chơi được lưu kèm tick. Khi resume, kết quả cuối chỉ được gửi lại nếu `lastResultTick ≥ notPresentSince − lostAfterS`, với `notPresentSince` là tick người chơi thôi present, **chụp trước** bước 3 của resume. Như vậy vẫn phủ được frame mất trên socket chết ngay trước khi vắng mặt, mà không phát lại kết quả từ nhiều phút trước khi người chơi tải lại trang. Client tự khử trùng theo lượt ném. `resync()` ở client phải nhận result cả khi `castSerial = 0` (tab vừa tải lại; hiện `viewState.ts:243` bỏ qua).

**Client kết nối lại:**
- **Tự kết nối lại**, luôn với `no_takeover = true`, khi gặp `timeout`, `connect-failed`, `join-timeout`, hoặc đóng với mã 1006, 1001, 4002, hay không có mã.
- **Không tự kết nối lại** với mã 1000, 1007, 1008, 4003, 4004, 4005 (về màn đăng nhập), 4006.
- **Cửa sổ thử:** tab đang hiện, và chưa quá 25 giây (`lostAfterS + reconnectGraceS`) kể từ lúc mất kết nối.
  - Backoff 0,5 / 1 / 2 / 4 / 8 giây.
  - Hết cửa sổ thì hiện nút Retry.
- **Nhận `REASON_ALREADY_PLAYING` lúc đang tự kết nối lại:** thử lại một lần sau `awayAfterS + 0,5` giây (trường hợp mạng chỉ nghẽn chiều server → client). Vẫn bị từ chối thì hiện "Đang chơi ở nơi khác" kèm nút "Vào ở đây".
- **Handshake lỗi:** gọi `/auth/me`. 401 thì về màn đăng nhập; 503 thì thử tiếp.
- **`GameClient`** giữ mã đóng kết nối.
- **Nhận `Welcome.resumed`:** gọi `FishingViewState.resync()`. State đầu tiên sau đó không phát cue.

## 8. Thứ tự implement

**Bước 0:**
- Review đối kháng bản v3.
- Chạy `/decision` cho mục 11.
- Người dùng đồng ý sửa dòng `DATABASE_OPTIONAL` trong CLAUDE.md.

**Bước 1 – server-engineer.** Các bước sau phụ thuộc bước này:
- `.proto` V2;
- migration `0002`;
- store, gồm `BumpEpoch` có tham số `expect` và `CatchWriter`;
- `Zone.Methods`;
- các `CloseReason` mới;
- `DATABASE_OPTIONAL` chỉ còn dùng để kiểm server khởi động.

**Bước 2 – song song:**
- **server-engineer:**
  - `internal/auth`, `Authenticate`;
  - handshake 2.6, registry;
  - `join`;
  - bốn trạng thái, lease, `lastResult`;
  - `flushSlow`, `slowMarked`, `remove`;
  - `CatchSink`, thứ tự tắt;
  - `AUTH_*`.
- **simulation-engineer:**
  - `SetFrozen`, `Abandon` trong `Angler`;
  - xác nhận vector fight không đổi;
  - khối `session` trong `fishing.json`, kèm validate;
  - `Gear.HookID`.
- **web-game-engineer:**
  - `auth.ts`, `LoginScreen`;
  - policy kết nối lại;
  - Ping 1 giây;
  - nhả quay máy khi tab ẩn;
  - `resync`;
  - `AnglerRig`, `remote/`;
  - dòng thông báo, "Cá của tôi".
- **qa-engineer:**
  - `wsprobe` (`-http`, `-password`, tài khoản `probe01..24`, cookie, V2);
  - `scripts/lib/account.mjs`;
  - cập nhật `smoke`, `fishing-real`, `fishing-shots`, `sign-shots`;
  - viết test.

**Bước 3 – qa-engineer:** tích hợp, chạy hai trình duyệt, đo.

**Bước 4:** review đối kháng trên diff, rồi `/phase-gate`.

### Test bắt buộc

**Migration:**
- chạy được trên DB rỗng;
- bảng đã có dòng thì báo lỗi;
- tên các constraint;
- `validation_status` sai và `catch_id` trùng bị từ chối.

**auth:**
- 300 request song song chỉ gây 1 phép băm;
- các luật L1–L4;
- bảng đầy thì đuổi khóa cũ, không 429 toàn cục;
- vẫn trả 429 khi mật khẩu đúng;
- cookie có epoch cũ gọi `/logout`, `/me`, `/me/catches` đều nhận 401;
- hai logout song song: lần thứ hai nhận 401;
- lỗi DB trả 503.

**wsapi:**
- không có cookie: 401, không tốn slot;
- kết nối chưa join bị đá khi đăng xuất;
- Accept lỗi thì kết nối được gỡ khỏi registry;
- `minEpoch` không bao giờ giảm.

**session** (không cần mạng):
- người chơi im lặng, peer cũ còn gắn, join với `no_takeover`: bị tiếp quản rồi resume;
- người chơi còn gửi move: `no_takeover` bị từ chối;
- chỉ có Ping: hidden, giữ chỗ tới 300 giây, rồi 4006;
- không có gì trong 5 giây: lost, giữ chỗ 20 giây, rồi ABANDONED;
- không có move trong 0,5 giây khi đang FIGHTING: trạng thái fight không đổi qua các tick (vị trí cá, lực căng, stamina, các bộ đếm, thời gian trận);
- trở lại present: fight chạy tiếp từ đúng trạng thái đó; cá lên bờ sau đó có `CatchRecord`;
- WAITING/BITING khi không present vẫn chạy (cắn, MISS_LATE, BAIT_STOLEN);
- shutdown khi có người lost (peer nil) không panic và hàng đợi bản ghi vẫn được xả;
- hết chỗ khi peer nil không panic; nhiều người hết chỗ cùng tick đều bị xóa đúng;
- `reelWanted` bị xóa khi có kết quả và khi ném mới;
- `flushSlow` với id trùng và peer nil không panic;
- gửi Welcome thất bại thì trạng thái không đổi;
- `lastResult` được gửi lại khi kết quả xảy ra lúc vắng mặt; **không** gửi lại kết quả từ lúc còn present (tải lại trang sau 3 phút);
- resume không làm trận chạy tiếp trước `PlayerMove` đầu tiên;
- `Abandon` khi IDLE không phát gì;
- `Abandon` khi BITING gọi `EndBite`.

**fishing:**
- vector fight không đổi;
- `SetFrozen(true)` khi FIGHTING: nhiều tick liền trạng thái fight giống hệt; View báo `ReelSpeedMs = SlipSpeedMs = 0`, `Wearing = false`; `SetFrozen(false)` thì chạy tiếp và cho đúng chuỗi kết quả như khi không dừng (RNG không bị rút lúc đóng băng);
- đóng băng không ảnh hưởng WAITING/BITING.

**CatchWriter:**
- lỗi không phải PgError: thử 5 lần rồi bỏ;
- lỗi vĩnh viễn thì bỏ, lỗi tạm thời thì thử lại;
- thứ tự tắt.

**wsprobe** (kịch bản): `auth`, `two`, `resume`, `abandon`, `dup`, `silent`, `hidden`, `fish -anglers 8` (để đo).

**Vitest:**
- nội suy;
- policy kết nối lại, gồm thử lại sau `ALREADY_PLAYING`;
- tab ẩn thì gửi `ReelInput(false)`;
- `resync`;
- kết quả không phải LANDED thì người xem không thấy thông báo.

**E2E `two-players.mjs`:**
- như v2;
- thêm: ẩn tab của A giữa fight 30 giây rồi hiện lại.

**Cổng phase:**
- hai trình duyệt thật;
- FPS khi có 7 người khác.

### Không làm ở Phase 4

- Khôi phục mật khẩu, email, OAuth.
- Phiên theo thiết bị, đổi tên hiển thị, đổi mật khẩu.
- Lưu vị trí qua restart; `ended_at`.
- Một chỗ trên nhiều hồ.
- Lọc theo khoảng cách, nén delta, hồ 24 người.
- Chat, bạn bè, bảng xếp hạng, sổ cá, inventory, chống bot.
- Tin proxy.
- Âm thanh fight của người khác; bảng tin 5 con.
- Docker.

## 9. Bất biến liên quan

1. Đóng băng fight, lease và `Abandon` nằm trong Go.
2. Client chỉ hiển thị.
3. XPBD chỉ để vẽ.
4. Người khác chỉ được nội suy.
5. `no_takeover` và `ReelInput(false)` là ý định, không phải kết quả.
6. Mọi ngưỡng thời gian đếm bằng tick. Ghi DB qua sink không chặn.
7. Thông số nằm trong khối `session` của `fishing.json`; phương pháp câu lấy từ `zones.json`.
8. Không thêm bảng. Chỉ thêm module `x/crypto`.
9. Màn đăng nhập, dòng thông báo và "Cá của tôi" cập nhật theo sự kiện.

## 10. Rủi ro và điểm chưa chắc

**Đã kiểm trong code:**
- `fight.go:369`;
- `FightInput`;
- `SetReeling` lưu cờ;
- `reelSender` gửi lại khi khác server;
- `PlayerMove` gửi trong vòng frame;
- Ping dùng `setInterval` 2000 ms;
- `room.send` thêm id trùng vào `r.slow`;
- gọi `Reason()` trên peer nil sẽ panic.

**Chưa kiểm chứng:**
- **Chrome giãn timer khi tab ẩn lâu.** Có thể chỉ còn khoảng 1 lần mỗi phút khi tab ẩn quá 5 phút; khi đó tab bị coi là lost trước mốc 300 giây. Phải đo trên Chrome thật. Nếu đúng thì cân nhắc gửi Ping từ Worker.
- **`FishingSession` dựng lại từ trạng thái FIGHTING.**
- **Chi phí GPU.**

**Giới hạn đã biết:**
- Bộ giới hạn mất khi restart.
- Đứng sau proxy thì mọi người chung một IP.
- Bảng khóa của limiter đầy khóa còn lần sai (khoảng 800 khối IP tấn công cùng lúc với ngưỡng mặc định) thì người cần khóa mới (tài khoản hoặc địa chỉ chưa từng thấy) nhận 429 tới 15 phút. Bộ đếm và lần sai của người khác không mất.
- Đoán phân tán được khoảng 180 lần mỗi 15 phút cho một tài khoản.
- Cổng băm mật khẩu (4 phép cùng lúc, khoảng 55 phép mỗi giây) có thể bị làm nghẽn bằng tên đúng định dạng nhưng không tồn tại: khoảng 40 khối IP gây 503 cho đăng nhập và đăng ký trong khoảng 25 giây mỗi 15 phút; muốn nghẽn liên tục cần khoảng 1000 khối (đo ở mức unit, review ngày 2026-12-03).
- Đăng ký làm lộ tên đã tồn tại.
- Lộ khóa ký là giả được mọi tài khoản.
- Đăng xuất khi đã mất kết nối không giải phóng chỗ ngay.
- Tám tab ẩn lấp đầy hồ trong 5 phút.
- CGNAT hoặc nhiều máy chung /48: một người đoán sai 50 lần làm khối IP đó không đăng nhập được từ máy mới trong 15 phút; giới hạn 5 lần đăng ký mỗi giờ cũng tính chung cả khối.
- Mạng giật quá 0,5 giây thì fight khựng lại chừng đó.
- `ended_at` để NULL.

Thiết kế này đổi mô hình fight và hợp đồng của `ReelInput`, nên bắt buộc review đối kháng.

## 11. Mục PLAN.md cần cập nhật (qua `/decision`)

- **9.2:** `weight_g`; bỏ `length`; thêm `catch_id`, `line_id`, `hook_id`; `validation_status = 'validated'`.
- **9.1:** không có bảng phiên.
- **7.2:**
  - `JoinSession` V2;
  - mã đóng 4004–4006;
  - `OUTCOME_ABANDONED`, `REASON_ALREADY_PLAYING`;
  - hợp đồng lease của `ReelInput`.
- **16.1:** đóng các dòng token phiên, chống chiếm chỗ, vị trí khi vào lại, `validation_status`, `line_id`/`hook_id`, chiều dài và đơn vị, giới hạn tài khoản theo IP.
- **16:** thêm các quyết định (a)–(f).
- **Ngoài PLAN.md:**
  - CLAUDE.md, dòng `DATABASE_OPTIONAL` (cần người dùng đồng ý);
  - sau khi implement: `docs/ARCHITECTURE.md`, `services/server/README.md`, `.claude/rules/server.md`.

## 12. Mặc định dùng nếu người dùng không phản đối

- Mật khẩu tối thiểu 10 ký tự.
- 5 tài khoản mới mỗi IP mỗi giờ.
- `presentLeaseS` = 0,5; `awayAfterS` = 3; `lostAfterS` = 5.
- Dòng thông báo hiện 5 giây.

## 13. Thay đổi so với v1

Giữ như v2. Ở v3:
- `awayAfterS` không còn là điều kiện mất chỗ;
- "tab ẩn 23 giây thì mất chỗ" được thay bằng (f).

## 14. Thay đổi so với v2

| Phát hiện của review v2 | Cách xử lý ở v3 |
|---|---|
| MAJOR 1: tự kết nối lại bị trả `ALREADY_PLAYING` khi peer cũ còn gắn | `no_takeover` chỉ từ chối khi tài khoản còn gửi `PlayerMove` trong `awayAfterS`. Chỗ hidden hoặc lost bị tiếp quản rồi resume. Client thử lại một lần. Thêm test session và `wsprobe silent` |
| MAJOR 2: cá lên bờ khi không quay máy; cờ quay cũ còn hiệu lực 3 giây | Áp (e): thêm `FightInput.HoldLanding` (giá trị mặc định false nên vector cũ vẫn đúng). Lease 0,5 giây trên `PlayerMove` |
| MAJOR 3: `flushSlow` panic | Thêm `slowMarked`; bỏ qua peer nil |
| MAJOR 4: cookie đã thu hồi vẫn gọi được `/logout` và `/me/catches` | Mọi endpoint đi qua `Authenticate`; `BumpEpoch` có tham số `expect` |
| MAJOR 5: tab ẩn | Tách lost (giữ chỗ 20 giây) khỏi hidden (giữ chỗ 300 giây, theo (f)). Ping mỗi 1 giây. Gửi `ReelInput(false)` khi tab ẩn |
| MINOR 1–6 | `lastResult`; gửi Welcome trước khi đổi trạng thái; peer được tạo trước bước 5, `minEpoch = max`; đuổi khóa cũ, gom IPv6 theo /48; CatchWriter có ba nhóm lỗi; `Abandon` khi IDLE không phát gì, và đi qua `syncBait` |
| (e), (f) | Áp vào mục 7, 9, 12 |
| Mã đóng 4006 | Đổi tên thành `seat_released` |

## 15. Thay đổi so với v3

| Phát hiện của review v3 | Cách xử lý ở v4 |
|---|---|
| MAJOR 1: `HoldLanding` không giữ được cá (dây chùng, cá tuột sau 2–5 giây; đo trên bản sao) | Người dùng chốt lại (e): đóng băng fight khi không present. Bỏ `HoldLanding`; thêm `Angler.SetFrozen`; mô hình fight và vector không đổi |
| MAJOR 2: `closeAll` và `remove` gọi `Close` trên peer nil | Bỏ qua peer nil; thêm test shutdown khi có người lost |
| MINOR 3: `reelWanted` không được xóa giữa các lượt | Xóa khi có kết quả và khi ném mới |
| MINOR 4: `lastResult` không bao giờ được gửi lại | Gửi lại kết quả cuối trong thời gian giữ chỗ; client nhận cả khi `castSerial = 0` |
| MINOR 5: xóa người chơi giữa vòng lặp `step` | Gom id rồi xóa sau vòng lặp |
| MINOR 6: logout lỗi không xóa cookie | Mọi phản hồi logout đều xóa cookie |
| MINOR 7: L2 chặn cả CGNAT/khối /48 | Miễn cho cặp đã nằm trong `knownIPs`; ghi giới hạn đã biết |
| MINOR 8: `reeling` mang nghĩa `reelWanted` | Client dùng `reel_speed_ms > 0` để vẽ "đang quay" |

## 16. Thay đổi so với v4 (v4.1)

Review v4: không còn BLOCKER hay MAJOR, đủ để implement. Ba MINOR đã đưa vào:

| Phát hiện | Cách xử lý |
|---|---|
| A: tải lại trang thấy lại kết quả cũ tới 5 phút sau | Chỉ gửi lại khi `lastResultTick ≥ notPresentSince − lostAfterS`, mốc chụp trước bước 3 |
| B: snapshot lúc đóng băng còn `reel_speed_ms`, `slip_speed_ms`, `wearing` của bước cuối | View trả 0/false khi đóng băng; thêm vào test |
| C: thứ tự xóa `reelWanted`; trận chạy tiếp ngay khi resume | Xóa trước khi áp lại `ReelInput`; resume không gán `lastMoveTick`, dùng `joinedTick` để chặn `no_takeover` |

## 17. Thay đổi sau review code bước 1 (2026-12-03)

- Phân loại lỗi của `CatchWriter`: `25006` (giao dịch chỉ đọc khi chuyển máy dự phòng), `53*` (đầy đĩa, hết bộ nhớ, quá kết nối), `55P03`, `57014` chuyển sang nhóm tạm thời; `42501`, `42P01` chuyển từ vĩnh viễn sang "khác". Lý do: các lỗi vận hành có thể tự hồi phục trong vài phút không được làm mất cá đã lên bờ.

## 18. Thay đổi sau review code bước 2 (2026-12-03)

- BLOCKER: bảng khóa của limiter bị flood đẩy bộ đếm của nạn nhân ra ngoài. Sửa ở mục 2.4: xét luật chỉ đọc, tên sai định dạng không tạo khóa, chỉ đuổi khóa không còn giá trị, hạn mức theo loại khóa, giới hạn tần suất theo khối IP đặt trước limiter.
- `Attempt.Cancel()` (khi lỗi DB hoặc cổng băm bận) được giữ, có test; khi Cancel vì cổng băm bận vẫn tính lần thử vào cặp (L1).
- Server từ chối khởi động khi `AUTH_TOKEN_KEY` trùng khóa dev công khai mà `AUTH_COOKIE_SECURE` đang bật.
- Ghi mốc `max(lastMoveTick, joinedTick)` vào mục 7.
- Review lại bản sửa: tên sai định dạng không băm (flood tên rác chiếm cổng băm, 7/10 lần đăng nhập thật nhận 503); bảng đầy được đuổi khóa chỉ còn `knownIPs` (nếu không, ≥ hạn mức tài khoản đăng nhập trong 30 ngày làm người mới bị 429 liên tục); bucket chỉ cho login và register (logout bị 429 thì không thu hồi được phiên).

## 19. Lần chạy `two-players.mjs --one-browser` với bản sửa cuối (2026-12-14)

Server thật (PostgreSQL, ngày thật), Vite alt, một Chrome headless hai context, SwiftShader. A chạy 0,6–1,1 FPS, B chạy 1,0–1,3 FPS; load trung bình 3–11 trên 56 nhân.

| Lần | Kết quả | Ghi chú |
|---|---|---|
| 1 | 24 ĐẠT, 2 KHÔNG ĐẠT, 2 CHƯA KIỂM CHỨNG | Hai mục "ẩn tab" KHÔNG ĐẠT do script. Trận của A đã chùng dây trước khi ẩn (lực căng 0–0,29 N, dưới `slackTensionN` 2 N), và bộ đếm chùng dây được giữ khi đóng băng. Vì vậy trận tiếp tục ngay khi hiện lại rồi ra HOOK_LOST sau 7 tick. Kết quả này tới trước lúc script bắt đầu đếm nên bị bỏ sót. |
| 2 | 1 lần cá lên bờ; 5 mục "ẩn tab" ĐẠT; 2 KHÔNG ĐẠT; 3 CHƯA KIỂM CHỨNG | Hai mục KHÔNG ĐẠT ở bước thu dây là do script: cửa sổ cắn hết trước khi phím R tới server nên ra BAIT_STOLEN, không ra RETRIEVED. Server làm đúng (`angler.go`: thu dây khi đang cắn ra RETRIEVED). B vẫn không nhận loài và cân nặng. Phần mất mạng CHƯA KIỂM CHỨNG vì A chỉ chạy 0,61 FPS. |
| 3 | **32 ĐẠT, 0 KHÔNG ĐẠT, 1 CHƯA KIỂM CHỨNG** (exit 2) | Mất mạng 8 s rồi vào lại (resumed), ẩn tab 30 s, LANDED chép 2,66 kg: B thấy thông báo, cá trong tay, `/me/catches` đúng, không lộ tên đăng nhập, không có lỗi console. Mục còn lại là FPS phía B, cần GPU thật. |

Ba chỗ sửa script trước lần 3:
- `runsAgain` tính kết quả từ lúc hiện lại.
- "hiện lại vẫn đúng trận đó" báo CHƯA KIỂM CHỨNG khi trận kết thúc ngay sau lúc hiện lại.
- Mục thu dây nhận mọi kết quả khác LANDED và ghi chú loại kết quả.

Chưa trả được: hai người thật chơi cùng hồ (PLAN.md mục 3.3), FPS trên GPU thật.

Ghi nhận thêm, chưa đổi: khi ẩn tab, client nhả reel ngay, còn fight chỉ đóng băng sau `presentLeaseS` 0,5 s. Bộ đếm chùng dây được giữ qua lúc đóng băng. Nếu dây đã gần hết `hookHoldS` khi ẩn tab, người chơi hiện lại có rất ít thời gian (ở lần 1 là 7 tick) trước khi tuột cá. Đây là đúng thiết kế đóng băng; có nên ân hạn sau khi hiện lại hay không thì chờ playtest.
