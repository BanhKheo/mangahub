# Hiểu project MangaHub qua từng bước demo

File này giúp cả nhóm hiểu project chạy thế nào, theo đúng thứ tự 7 bước trong [live-demo-script.vi.md](live-demo-script.vi.md). Mỗi phần có: sơ đồ luồng, giải thích từng bước, file code liên quan, và câu thầy có thể hỏi.

Đọc phần 0 và 1 trước. Các phần sau đọc khi tập đến bước đó.

---

## 0. Bức tranh tổng thể

Project gồm **3 chương trình** chạy riêng:

```
 ┌───────────────┐   HTTP  /api/...      ┌──────────────────── BACKEND (cmd/backend) ───────────────────┐
 │               │ ────────────────────► │  Gin HTTP + WebSocket   :8080                                 │
 │      TUI      │   WebSocket  /ws      │  TCP progress sync      :9090                                 │
 │  (cmd/tui)    │ ────────────────────► │  UDP notifications      :9091                                 │
 │   tview       │   TCP  JSON lines     │                                                               │
 │               │ ────────────────────► │  core: Auth, Library, Release      Event bus (Broker)         │
 │  1 user hoặc  │   UDP  datagrams      │  mangahub.db: users, user_library, reading_history            │
 │  1 phiên      │ ◄───────────────────► │                                                               │
 └───────────────┘                       └───────────────────────────┬───────────────────────────────────┘
                                                                     │ gRPC (deadline 3 giây)
                                                                     ▼
                                         ┌──────────── CATALOG SERVICE (cmd/catalog) :9092 ──────────────┐
                                         │  MangaService: SearchManga, GetManga, RelatedManga,           │
                                         │                UpdateChapters                                 │
                                         │  catalog.db: manga        (nạp data/*.json khi DB còn trống)   │
                                         └───────────────────────────────────────────────────────────────┘
```

**Ai giữ dữ liệu gì** (đúng bảng trong đề):

| Dữ liệu | Nằm ở | File |
|---|---|---|
| users, user_library (có `version`), reading_history | Backend, `mangahub.db` | [backend/core/store/db.go](../backend/core/store/db.go) |
| manga (title, author, genres, status, total_chapters…) | Catalog, `catalog.db` | [backend/catalog/store.go](../backend/catalog/store.go) |

Thư viện của user chỉ lưu **manga_id**. Khi cần tên hay tổng số chương, backend hỏi catalog qua gRPC.

**Mỗi giao thức làm một việc:**

| Giao thức | Việc | Vì sao chọn nó |
|---|---|---|
| HTTP (Gin) | Đăng nhập, tìm manga, thư viện, cập nhật chương, release | Kiểu hỏi–đáp, có mã lỗi rõ (400, 401, 503…) |
| gRPC | Backend gọi Catalog Service | Hợp đồng chặt (file `.proto`), có deadline và mã lỗi chuẩn |
| TCP | Đẩy tiến độ đọc sang các phiên khác của cùng user | Kết nối giữ lâu, có thứ tự, không mất dữ liệu, server chủ động đẩy |
| UDP | Báo chương mới | Gửi nhanh tới nhiều người, mất một gói không sao (có ack và gửi lại) |
| WebSocket | Chat theo phòng | Hai chiều, thời gian thực, chạy chung cổng HTTP |

**Bên trong backend** là một process duy nhất. HTTP, TCP và UDP dùng chung phần `core` bằng lời gọi hàm thường, không qua mạng. Khi có thay đổi (lưu chương, release), `core` phát một **sự kiện** lên **event bus** ([backend/core/broker.go](../backend/core/broker.go)). TCP, UDP và chat đăng ký nghe event bus, rồi mỗi phần tự gửi đi theo giao thức của mình:

```
          core.LibraryService / core.ReleaseChapter
                         │ publish(event)
                         ▼
                 ┌──── Broker ────┐   giữ 256 sự kiện gần nhất, mỗi subscriber có hàng đợi riêng
                 ▼        ▼       ▼
             TCP server  UDP    HTTP/chat
             (tiến độ)  (chương (thông báo
                         mới)    vào phòng chat)
```

---

## 1. TUI hoạt động thế nào

Code ở [frontend/tui/](../frontend/tui/). Phần mạng nằm riêng trong [frontend/tui/client/](../frontend/tui/client/) (HTTP, TCP, UDP, WebSocket).

**Quy tắc quan trọng nhất:** widget của tview chỉ được sửa trên **event loop** của tview. Mọi việc mạng chạy trong goroutine, xong thì gửi việc sửa giao diện vào event loop:

```
 bàn phím ──► event loop (tview) ──► handler: s.save(...)
                                        │
                                        └─► go func() {             ← goroutine, không chặn bàn phím
                                               e, err := api.UpdateProgress(...)   (HTTP, có thể mất vài giây)
                                               a.ui(func() {         ← a.ui = app.QueueUpdateDraw
                                                   library.put(e)   ← chạy trên event loop
                                                   flash("Saved…")
                                               })
                                            }()
```

Có 4 goroutine chạy nền suốt lúc đăng nhập ([frontend/tui/app.go](../frontend/tui/app.go)):

| Goroutine | Làm gì |
|---|---|
| `syncLoop` | Giữ kết nối TCP. Đứt thì 2 giây sau nối lại, và tải lại thư viện |
| `healthLoop` | Mỗi 3 giây gọi `/api/health`, tô màu thanh trạng thái |
| `Notifier.Run` | Đọc datagram UDP, gửi ack, bỏ bản trùng, 30 giây subscribe lại một lần |
| `Chat.Run` | Đọc WebSocket, hiện tin nhắn |

**Câu hỏi có thể gặp**

- *Nếu ghi thẳng vào widget từ goroutine mạng thì sao?* Hai goroutine cùng sửa một vùng nhớ (data race): màn hình vẽ sai, có thể crash. Race detector (`go test -race`) bắt được lỗi này.
- *Vì sao bấm phím vẫn mượt khi mạng chậm?* Event loop không bao giờ chờ mạng. Nó chỉ nhận kết quả khi đã có.

---

## 2. Bước 1 — HTTP + gRPC: đăng nhập, tìm, thêm, cập nhật

### 2a. Đăng nhập

```
TUI                         Backend (Gin)                         mangahub.db
 │ POST /api/auth/login      │                                        │
 │ {"username","password"} ─►│ AuthService.Login                      │
 │                           │   SELECT user WHERE username = ? ─────►│
 │                           │   bcrypt.Compare(hash, password)       │
 │                           │   ký JWT (user_id, role, hạn 24 giờ)   │
 │ ◄── 200 {token, user} ────│                                        │
 │ (sai user hoặc sai mật khẩu → cùng một câu 401 "invalid username or password")
```

- Mật khẩu lưu bằng **bcrypt**, không lưu bản gốc ([backend/auth/password.go](../backend/auth/password.go)).
- Token là **JWT**, các request sau gửi trong header `Authorization: Bearer <token>`. Middleware kiểm tra chữ ký và hạn ([backend/auth/token.go](../backend/auth/token.go)).
- Sai username và sai mật khẩu trả **cùng** một câu, để người ngoài không dò được username nào có thật.

### 2b. Tìm manga (đi qua gRPC)

```
TUI                    Backend (Gin)                              Catalog (gRPC :9092)          catalog.db
 │ GET /api/manga?q=frieren │                                            │                          │
 │ ────────────────────────►│ ctx có deadline 3 giây                      │                          │
 │                          │ MangaService.SearchManga(q) ──────────────►│ SELECT … WHERE title LIKE ? ─►│
 │                          │ ◄───────────────────── items ──────────────│                          │
 │                          │ gắn my_entry từ user_library (nếu có token) │                          │
 │ ◄── 200 {items, total} ──│                                             │                          │
```

- Gin **không có bảng manga**. Muốn có dữ liệu manga, nó phải gọi Catalog qua gRPC ([backend/httpserver/manga/handler.go](../backend/httpserver/manga/handler.go)).
- Hợp đồng gRPC nằm trong [proto/manga.proto](../proto/manga.proto). Code Go sinh ra nằm trong `gen/mangahubpb/`.
- Câu SQL dùng tham số `?`, nên không bị SQL injection.

### 2c. Thêm vào thư viện và cập nhật chương

```
TUI A                        Backend                                  Catalog
 │ PUT /api/library/frieren/progress {"current_chapter":10}            │
 │ ───────────────────────────►│ LibraryService.UpdateProgress          │
 │                             │  1. GetManga("frieren") ──────────────►│  (lấy total_chapters = 145)
 │                             │  2. checkChapter: 0 ≤ 10 ≤ 145 ?       │
 │                             │  3. UPDATE user_library SET current_chapter=10,
 │                             │        version = version + 1  (mangahub.db)
 │                             │  4. publish PROGRESS_UPDATED lên event bus  → xem Bước 2
 │ ◄── 200 {…, "version": 2} ──│
```

Code: [backend/core/library.go](../backend/core/library.go), [backend/core/validation.go](../backend/core/validation.go).

- **`version`** do server tăng sau mỗi lần lưu thành công. Client chỉ nhận bản có version lớn hơn bản đang hiển thị, nên một tin đến trễ không làm số chương lùi lại.
- Bảng `user_library` có khóa chính `(user_id, manga_id)`, nên database tự chặn việc thêm trùng (trả 409).
- Status tự đổi: đang `plan_to_read` mà nhập chương > 0 thì thành `reading`. Đọc tới chương cuối của bộ đã hoàn thành thì thành `completed`.

**Câu hỏi có thể gặp**

| Câu hỏi | Ý trả lời |
|---|---|
| Vì sao không lưu manga trong DB của backend cho nhanh? | Đề yêu cầu tách: Catalog sở hữu manga. Lợi ích là mỗi bên tự quản dữ liệu của mình, catalog có thể chạy hoặc dừng độc lập |
| Vì sao TUI không gọi thẳng gRPC? | TUI chỉ nói chuyện với backend. Backend là nơi kiểm tra token, ghép dữ liệu user với dữ liệu manga |
| Token hết hạn thì sao? | Request trả 401, TUI báo lỗi; đăng nhập lại để lấy token mới |

---

## 3. Bước 2 — TCP: đồng bộ tiến độ sang phiên khác

### Lúc đăng nhập: mở kết nối TCP

```
TUI A                                   TCP server :9090
 │ connect                                  │
 │ {"type":"auth","token":"…","device":"laptop"}\n ─►│ kiểm tra JWT (phải gửi trong 10 giây)
 │ ◄── {"type":"welcome","session_id":"sess_a1…","devices":2}\n
 │ 30 giây gửi {"type":"ping"}\n một lần ──►│ (im lặng quá 90 giây thì server cắt)
```

TUI giữ lại `session_id`, rồi gửi kèm mọi request HTTP trong header `X-Mangahub-Session`.

### Khi A lưu chương

```
TUI A (sess_a)            Backend                                          TUI B (sess_b)     TUI bob
 │ PUT …/one-piece/progress   │                                                │                 │
 │ X-Mangahub-Session: sess_a │ ghi SQLite xong                                 │                 │
 │ ──────────────────────────►│ publish PROGRESS_UPDATED                        │                 │
 │                            │   {user=alice, version=3, origin=sess_a}        │                 │
 │ ◄── 200 {version 3} ───────│                                                 │                 │
 │                            │ TCP server nhận sự kiện:                        │                 │
 │                            │   các phiên của alice = {sess_a, sess_b}        │                 │
 │                            │   bỏ sess_a (origin) → chỉ gửi sess_b           │                 │
 │                            │ ── {"type":"progress_updated","chapter":1100,"version":3}\n ──►│   │
 │                            │                                    B: version 3 > 2 → cập nhật bảng│
 │                            │                                    bob: không nằm trong danh sách → không nhận
```

Code: [backend/tcp/progress.go](../backend/tcp/progress.go) (`onEvent`, `broadcastLoop`), [backend/tcp/session.go](../backend/tcp/session.go). Phía TUI: [frontend/tui/client/sync.go](../frontend/tui/client/sync.go) và `applyRemote` trong [frontend/tui/library.go](../frontend/tui/library.go).

Điểm cần nói được:
1. **Ghi DB trước, đẩy sau.** Lưu lỗi thì không đẩy gì.
2. **Chỉ gửi phiên khác.** Phiên gửi đã có kết quả từ HTTP, nên server bỏ qua nó (nhờ `origin_session`). Nếu thay đổi đến từ chính TCP thì phiên gửi nhận `progress_saved`.
3. **Chỉ cùng user.** Server giữ danh sách phiên theo `user_id`.
4. **Mỗi dòng một JSON** (kết thúc bằng `\n`).

**Câu hỏi có thể gặp**

| Câu hỏi | Ý trả lời |
|---|---|
| Vì sao mỗi JSON phải có `\n`? | TCP là luồng byte, không có ranh giới tin nhắn. Hai tin có thể dính nhau hoặc một tin bị cắt đôi. `\n` là dấu tách. Thiếu nó, bên nhận không biết tin kết thúc ở đâu |
| Một client đọc chậm có làm chậm người khác không? | Không. Mỗi kết nối có hàng đợi gửi riêng và một goroutine ghi riêng. Hàng đợi đầy thì client đó bị ngắt, người khác không bị ảnh hưởng |
| Rút dây mạng một phiên thì sao? | Đọc lỗi hoặc quá 90 giây không ping thì server xóa phiên khỏi danh sách. TUI tự nối lại sau 2 giây |
| Tối đa bao nhiêu kết nối? | 100 (đề cần 20–30) |
| Vì sao dùng version? | Hai cập nhật có thể đến lệch thứ tự. Version chỉ tăng, nên client giữ bản mới nhất |
| Lỗi thật đã gặp? | Race detector bắt lỗi ở `writeLoop`: code nối `\n` vào slice dùng chung cho nhiều client nên các goroutine ghi đè nhau. Đã sửa bằng cách copy ra một dòng riêng cho mỗi client |

---

## 4. Bước 3 — UDP: báo chương mới

### Subscribe (bấm F5 → Enter)

```
TUI (socket UDP riêng, cổng ngẫu nhiên)          UDP server :9091
 │ {"type":"subscribe","token":"…"} ─────────────────►│ kiểm tra JWT
 │                                                    │ ghi nhớ: địa chỉ 127.0.0.1:5xxxx thuộc alice
 │ ◄──────── {"type":"subscribed","message":"alice subscribed …"}
 │ 30 giây gửi lại subscribe (không có tin quá 90 giây thì server xóa)
```

Subscribe gắn với **từng socket**, tức từng phiên, không phải cả user. Vì vậy T3 và T4 đều phải bấm. Bob không bấm thì server không có địa chỉ của bob.

### Admin release

```
T6 (PowerShell)        Backend                                   Catalog              UDP server
 │ POST /api/admin/manga/one-piece/release                        │                      │
 │ ───────────────────►│ kiểm tra role = admin (không thì 403)    │                      │
 │                     │ GetManga → total = 1160 ─────────────────►│                      │
 │                     │ UpdateChapters(total=1161) + token service►│ UPDATE manga         │
 │                     │ tìm followers: ai có one-piece trong thư viện (trừ dropped)    │
 │                     │ publish CHAPTER_RELEASED {chapter 1161, user_ids}              │
 │ ◄── 200 {1161} ─────│ ───────────────────────────────────────────────────────────────►│
                                                                     với mỗi địa chỉ đã subscribe
                                                                     của follower:
                                       TUI T3 ◄── {"type":"new_chapter","id":"n12",…}
                                       TUI T3 ──► {"type":"ack","id":"n12"}
                                       chưa ack → 1 giây sau gửi lại, tối đa 3 lần
```

Code: [backend/core/release.go](../backend/core/release.go), [backend/udp/delivery.go](../backend/udp/delivery.go), [backend/udp/requests.go](../backend/udp/requests.go). Phía TUI: [frontend/tui/client/notify.go](../frontend/tui/client/notify.go).

**Câu hỏi có thể gặp**

| Câu hỏi | Ý trả lời |
|---|---|
| Vì sao bob (hoặc phiên chưa subscribe) không nhận? | UDP không có kết nối. Server chỉ gửi được tới địa chỉ đã ghi lúc `subscribe`. Chưa subscribe thì server không biết gửi đi đâu |
| Mất gói thì sao? | Client trả ack theo `id`. Chưa có ack thì server gửi lại mỗi giây, tối đa 3 lần. Client bỏ bản trùng theo `id`. Sau 3 lần vẫn không ack thì bỏ qua: server không treo, không crash |
| Vì sao không dùng TCP cho việc này? | Thông báo ngắn, gửi tới nhiều người, mất một gói không nghiêm trọng. UDP không phải giữ kết nối cho mỗi người |
| Ai được gọi `UpdateChapters`? | Chỉ token có role `service` hoặc `admin`. Interceptor của catalog kiểm tra ([backend/catalog/interceptors.go](../backend/catalog/interceptors.go)) |
| Subscribe ở máy này có làm máy kia nhận không? | Không, vì subscribe theo từng phiên. Đây là chủ ý, để chứng minh "phiên chưa đăng ký không nhận" |

---

## 5. Bước 4 — WebSocket: chat theo phòng

```
TUI                         Backend (GET /ws, nâng cấp từ HTTP)              Hub (1 goroutine)
 │ HTTP Upgrade: websocket ─►│                                                  │
 │ {"type":"join","token","room":"general"} ─►│ kiểm tra JWT (trong 10 giây)     │
 │                           │ phòng khác "general" → hỏi catalog id có thật?   │
 │                           │ ── Register ────────────────────────────────────►│ thêm vào phòng
 │ ◄── {"type":"joined","users":[…],"history":[50 tin gần nhất]}                │
 │ {"type":"message","message":"hi"} ──────────────────────────────────────────►│ gửi cho mọi client
 │ ◄── {"type":"message","username":"alice",…} (mọi người trong CÙNG phòng)     │ cùng phòng
 │ đóng TUI → đọc lỗi → Unregister ─────────────────────────────────────────────►│ bỏ khỏi phòng,
 │                                                                              │ báo "alice left the chat"
```

Code: [backend/httpserver/websocket/hub.go](../backend/httpserver/websocket/hub.go), [backend/httpserver/websocket/client.go](../backend/httpserver/websocket/client.go). Phía TUI: [frontend/tui/chat.go](../frontend/tui/chat.go).

- Mỗi client có 2 goroutine: **read pump** (đọc) và **write pump** (ghi, và gửi ping để biết client còn sống không).
- **Hub** là một goroutine duy nhất giữ danh sách phòng. Mọi thay đổi đi qua channel (`Register`, `Unregister`, `Broadcast`), nên không cần khóa (mutex) cho danh sách phòng.

**Câu hỏi có thể gặp**

| Câu hỏi | Ý trả lời |
|---|---|
| Vì sao tin phòng `naruto` không lọt sang `general`? | Hub gửi một tin chỉ tới các client có `room` trùng với phòng của tin |
| Client mất kết nối được dọn thế nào? | Read pump đọc lỗi (hoặc quá 60 giây không pong) thì gửi `Unregister` vào Hub. Hub xóa client khỏi phòng và đóng channel gửi |
| Vì sao chat dùng WebSocket mà không dùng TCP? | Chạy chung cổng 8080 với HTTP, có sẵn khung tin nhắn (không cần `\n`), và trình duyệt cũng dùng được |
| Phòng không có thật thì sao? | Backend hỏi catalog. Không có manga đó thì trả `error`: rooms are "general" or a manga id |

---

## 6. Bước 5 — Catalog lỗi: deadline gRPC

```
TUI                  Backend                                      Catalog (đã tắt)
 │ GET /api/manga?q=naruto │                                          ✗
 │ ───────────────────────►│ ctx, cancel := WithTimeout(ctx, 3s)
 │                         │ SearchManga(ctx) ── kết nối bị từ chối ──✗  (hoặc treo → hết 3 giây)
 │                         │ lỗi gRPC: Unavailable / DeadlineExceeded
 │                         │ → đổi thành HTTP 503 "the catalog service is unavailable, try again shortly"
 │ ◄── 503 ────────────────│
 │ TUI hiện lỗi đỏ, vẫn bấm được (gọi trong goroutine)
 │ healthLoop: /api/health → 503 {"catalog":"unavailable"} → thanh trạng thái đỏ
```

Vẫn chạy được khi catalog tắt: đăng nhập, chat ở `general`, tải thư viện (tên manga tạm hiện bằng id). Bật lại catalog thì request sau chạy bình thường, gRPC tự nối lại.

Code: `catalogError` trong [backend/core/core.go](../backend/core/core.go), [backend/httpserver/internal/httpx/rpc.go](../backend/httpserver/internal/httpx/rpc.go).

**Câu hỏi có thể gặp**

| Câu hỏi | Ý trả lời |
|---|---|
| Deadline đặt ở đâu, bao nhiêu? | `MANGAHUB_CATALOG_TIMEOUT`, mặc định 3 giây, đặt mỗi lần backend gọi catalog. Toàn bộ một request HTTP còn có giới hạn 5 giây |
| Không có deadline thì sao? | Catalog treo thì request HTTP treo theo, goroutine dồn lại, TUI chờ mãi |
| Vì sao trả 503 mà không phải 500? | 503 nghĩa là một dịch vụ phía sau tạm thời không sẵn sàng, thử lại sau. 500 là lỗi code của chính backend |

---

## 7. Bước 6 — Dữ liệu còn sau khi khởi động lại

```
Ctrl+C backend ─► đóng TCP (gửi {"type":"bye"}), đóng chat, HTTP chờ 5 giây cho request dở
chạy lại backend ─► mở lại mangahub.db (SQLite, file trên đĩa)
TUI: syncLoop thấy TCP đứt ─► 2 giây sau nối lại ─► tải lại thư viện → vẫn 1100 / 10
Catalog: khởi động lại không nạp lại seed (chỉ nạp khi bảng trống) → One Piece vẫn 1161
```

- SQLite chạy chế độ **WAL**: đọc không chặn ghi, và một lần ghi đã báo thành công thì không mất khi tắt chương trình ([backend/internal/sqlitedb/sqlitedb.go](../backend/internal/sqlitedb/sqlitedb.go)).
- JWT không lưu ở server, nên token cũ vẫn dùng được sau khi backend khởi động lại (cùng secret).

---

## 8. Bước 7 — Nhập sai

```
TUI: u → 1200 ─► PUT …/one-piece/progress {"current_chapter":1200}
Backend: GetManga → total = 1161
         checkChapter: 1200 > 1161 → lỗi InvalidArgument
         → HTTP 400 "chapter 1200 is out of range for One Piece, valid range: 0-1161"
         KHÔNG ghi DB, KHÔNG tăng version, KHÔNG đẩy TCP
```

Quy tắc trong [backend/core/validation.go](../backend/core/validation.go): `0 ≤ current_chapter ≤ total_chapters`. Manga có 0 chương thì chỉ nhận chương 0. Tổng lấy từ catalog ở mỗi lần lưu, nên release xong là giới hạn tăng ngay. Database còn thêm ràng buộc `CHECK (current_chapter >= 0)`.

Các kiểm tra khác: username 3–30 ký tự `[A-Za-z0-9_]`, mật khẩu 8–72 ký tự có chữ và số, status thuộc 5 giá trị, rating 0–10.

---

## 9. Thử thách sửa code tại chỗ (đề có gợi ý)

| Thầy yêu cầu | Sửa ở đâu |
|---|---|
| Từ chối chương vượt tổng | Đã có: `checkChapter` trong [backend/core/validation.go](../backend/core/validation.go) |
| Giải thích thiếu `\n` trong TCP | Server đọc bằng `bufio.Scanner` theo dòng ([backend/tcp/session.go](../backend/tcp/session.go)). Thiếu `\n` thì Scanner chờ mãi, tin không bao giờ được xử lý |
| Vì sao client UDP chưa đăng ký không nhận | Phần 4: server chỉ gửi tới địa chỉ đã `subscribe` |
| Bỏ client WebSocket đã ngắt | Phần 5: `Unregister` trong Hub |
| Thêm timeout gRPC | Đã có: `MANGAHUB_CATALOG_TIMEOUT`. Đổi giá trị: `$env:MANGAHUB_CATALOG_TIMEOUT="1s"` rồi chạy lại backend |
| Làm mất hiệu lực cache manga cũ | Project không cache manga ở backend: mỗi lần lưu chương đều hỏi catalog, nên không có dữ liệu cũ để xóa. Nếu thêm cache thì phải xóa mục đó khi release |

---

## 10. Bản đồ code nhanh

| Muốn xem | File |
|---|---|
| Khởi động 3 chương trình | [cmd/catalog](../cmd/catalog/main.go), [cmd/backend](../cmd/backend/main.go), [cmd/tui](../cmd/tui/main.go) |
| Ghép các phần của backend | [backend/app/app.go](../backend/app/app.go) |
| Route HTTP | [backend/httpserver/routes.go](../backend/httpserver/routes.go) |
| Logic thư viện, release | [backend/core/library.go](../backend/core/library.go), [backend/core/release.go](../backend/core/release.go) |
| Event bus | [backend/core/broker.go](../backend/core/broker.go) |
| TCP, UDP, WebSocket | [backend/tcp/](../backend/tcp/), [backend/udp/](../backend/udp/), [backend/httpserver/websocket/](../backend/httpserver/websocket/) |
| Catalog gRPC | [backend/catalog/](../backend/catalog/), [proto/manga.proto](../proto/manga.proto) |
| Định dạng tin nhắn TCP/UDP/chat | [pkg/models/](../pkg/models/), [docs/protocols.md](protocols.md) |
| Test chứng minh từng ý | [tests/e2e/](../tests/e2e/) (`tcp_test.go`, `udp_test.go`, `chat_test.go`, `grpc_test.go`, `failure_test.go`, `tui_test.go`) |
