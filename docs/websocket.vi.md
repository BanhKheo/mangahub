# WebSocket trong MangaHub

Tài liệu này giải thích WebSocket là gì, hai kênh WebSocket của project (chat và thông báo), luồng hoạt động, so sánh với các cách khác (HTTP polling, SSE, TCP, UDP, gRPC), và các câu hỏi thầy có thể hỏi.

---

## 1. WebSocket là gì

- Giao thức cho **kết nối hai chiều, lâu dài** giữa trình duyệt và server, trên **một kết nối TCP**.
- Bắt đầu bằng một request HTTP bình thường có header `Upgrade: websocket`. Server đồng ý bằng mã **101 Switching Protocols**. Từ đó kết nối không còn là HTTP nữa mà là các **frame** WebSocket.
- Cả hai bên gửi tin bất cứ lúc nào, không cần bên kia hỏi trước.
- Trình duyệt hỗ trợ sẵn (`new WebSocket(url)`). Đây là lý do chính để dùng nó: **trình duyệt không mở được socket TCP hay UDP thô**.

```
Trình duyệt                                   Server
   │  GET /ws/chat  (Upgrade: websocket)        │
   │ ─────────────────────────────────────────► │
   │  101 Switching Protocols                   │
   │ ◄───────────────────────────────────────── │
   │  {"type":"join","token":"...","room":...}  │   frame văn bản (JSON)
   │ ─────────────────────────────────────────► │
   │  {"type":"joined", users, history}         │
   │ ◄───────────────────────────────────────── │
   │       ... hai bên gửi tự do ...            │
   │  ping ◄──── mỗi 25 giây ──── pong          │
```

---

## 2. Hai kênh WebSocket trong project

| Endpoint | Dùng cho | File server | File client web |
|---|---|---|---|
| `GET /ws/chat` (và `/ws` cho bản cũ) | Chat theo phòng, tin nhắn riêng | `backend/httpserver/websocket/handler.go`, `client.go`, `hub.go` | `frontend/web/static/chat/socket.js` |
| `GET /ws/notify` | Thông báo chương mới cho người theo dõi (chuông thông báo trên web) | `backend/httpserver/websocket/notify.go` | `frontend/web/static/notify/socket.js`, `bell.js` |

Cả hai nằm trong **process Gin backend**, cùng cổng `:8080` với REST API (`backend/httpserver/routes.go:35,43,44`). Thư viện: `github.com/gorilla/websocket`. CLI có lệnh chat qua `frontend/cli/ws_client.go`.

---

## 3. Kênh chat `/ws/chat`

### 3.1. Định dạng tin nhắn (`pkg/models/chat_messages.go`)

Mỗi frame là một object JSON có trường `type`.

| `type` | Chiều | Ý nghĩa |
|---|---|---|
| `join` | client → server | **Tin đầu tiên**, có `token` và `room` |
| `joined` | server → client | Vào phòng thành công, kèm danh sách người online và 50 tin gần nhất |
| `message` | hai chiều | Tin nhắn trong phòng (tối đa 500 ký tự) |
| `pm` | hai chiều | Tin nhắn riêng, có trường `to` |
| `switch` | client → server | Chuyển phòng |
| `users` | hai chiều | Ai đang online |
| `history` | hai chiều | Lấy lịch sử phòng |
| `system` | server → client | Ai đó vào/ra, thông báo chương mới |
| `error` | server → client | Lỗi |

Phòng là `general` hoặc **id của một manga** (ví dụ `one-piece`). Phòng manga được kiểm tra tồn tại bằng gRPC `GetManga` (`backend/httpserver/chat.go` `checkRoom`).

### 3.2. Luồng kết nối

1. Trình duyệt mở `ws://host:8080/ws/chat`. Server nâng cấp kết nối (`upgrader.Upgrade`, `handler.go:36`).
2. Server chờ tin `join` **trong 10 giây** (`joinTimeout`). Sai định dạng hoặc quá hạn thì gửi `error`, đóng kết nối với mã `ClosePolicyViolation`.
3. Kiểm tra JWT trong `join.token`. Sai thì từ chối.
4. Kiểm tra tên phòng. Tạo `Client`, gửi vào `Hub.Register`.
5. Mở hai goroutine cho mỗi kết nối:
   - `readPump`: đọc frame, kiểm tra hợp lệ, chuyển vào hub.
   - `writePump`: lấy tin từ hàng đợi `out` (64 tin) và ghi ra socket, gửi `ping` mỗi 25 giây.

### Sơ đồ hoạt động tổng thể

`ChatHub` được tạo khi khởi tạo backend. Khi HTTP server chạy, nó khởi chạy **một goroutine `Hub.Run()`** để xử lý sự kiện của mọi kết nối chat. Mỗi WebSocket connection có `readPump` và `writePump` riêng; một kết nối đã nâng cấp không gọi `Run()` lần nữa.

```mermaid
flowchart LR
  subgraph B["Backend khởi động"]
    B1([Bắt đầu]) --> B2["Tạo một ChatHub"]
    B2 --> B3["HTTP Serve khởi chạy go Hub.Run(ctx)"]
    B3 --> B4["HTTP server nhận request"]
    B5["HTTP server nhận event cần thông báo"] -->|Announce / Broadcast| H2
  end

  subgraph C["Mỗi kết nối WebSocket"]
    C1["Client gửi GET /ws/chat<br/>Upgrade: websocket"] --> C2["ServeHTTP"]
    C2 --> C3{"Upgrade thành công?"}
    C3 -->|Không| C4["Ghi log và kết thúc"]
    C3 -->|Có: trả 101| C5["Đọc frame join đầu tiên"]
    C5 --> C6{"JWT và phòng hợp lệ?"}
    C6 -->|Không| C7["Gửi lỗi và đóng kết nối"]
    C6 -->|Có| C8["Tạo Client"]
    C8 -->|Gửi vào Register| H2
    C8 --> C9["Chạy readPump và writePump song song"]
    C9 --> C10["readPump đọc frame"]
    C10 --> C11{"Frame hợp lệ và kết nối còn mở?"}
    C11 -->|Có| C12["Kiểm tra request<br/>message, switch, users, history, PM"]
    C12 -->|Gửi vào requests| H2
    C12 --> C10
    C11 -->|Không / kết nối đóng| C13["defer gửi Unregister<br/>rồi đóng WebSocket"]
    C13 -->|Unregister| H2
    C14["writePump chờ dữ liệu trong out"] --> C15["Ghi frame ra WebSocket"]
    C15 --> C16["Client nhận tin"]
    C15 --> C14
  end

  subgraph H["Một goroutine: ChatHub.Run"]
    H1["Vòng lặp select chờ sự kiện"] --> H2{"Sự kiện nào đến?"}
    H2 -->|Register| H3["join: thêm client vào phòng"]
    H2 -->|requests| H4["handle: xử lý request"]
    H2 -->|Broadcast| H5["deliver: phát tin vào phòng"]
    H2 -->|Unregister| H6["leave: gỡ client<br/>và đóng hàng đợi out"]
    H4 --> H7["Xếp reply/tin nhắn<br/>vào out của client nhận"]
    H5 --> H7
    H3 --> H1
    H4 --> H1
    H5 --> H1
    H6 --> H1
  end

  H3 --> C14
  H7 --> C14
```

Luồng tin nhắn thông thường là: `readPump` gửi request vào `requests` → `Hub.Run()` xử lý → Hub đưa tin vào hàng đợi `out` của các client nhận → `writePump` ghi tin lên WebSocket. Với `switch`, Hub rời phòng cũ rồi tham gia phòng mới; kết nối WebSocket hiện tại vẫn được giữ nguyên.

### 3.3. Mô hình Hub

```
          readPump(A) ─┐                        ┌─► out(A) ─► writePump(A) ─► socket A
          readPump(B) ─┼─► requests / Register ─┤
          readPump(C) ─┘   Unregister/Broadcast │─► out(B) ─► writePump(B) ─► socket B
                                    │           └─► out(C) ─► writePump(C) ─► socket C
                                    ▼
                          ChatHub.Run()  (MỘT goroutine duy nhất)
                          rooms:   map[phòng] -> tập Client
                          history: map[phòng] -> 50 tin gần nhất
```

- **Chỉ một goroutine (`Run`, `hub.go`) được đụng vào map `rooms` và `history`**. Các goroutine khác gửi yêu cầu qua channel. Nhờ vậy không cần mutex cho dữ liệu phòng và không có race condition.
- Gửi tin cho một client không chặn: nếu hàng đợi 64 tin của client đầy (client quá chậm), hub **ngắt kết nối client đó** (`drop`) thay vì làm chậm cả phòng.
- Lịch sử chat chỉ lưu **trong RAM**, 50 tin mỗi phòng, **không lưu SQLite**. Tắt server là mất.

### 3.4. Phát hiện kết nối chết

- Server gửi `ping` mỗi **25 giây**. Trình duyệt tự trả `pong`.
- Mỗi lần nhận `pong` hoặc tin nhắn, hạn đọc được gia hạn thêm **60 giây** (`pongWait`). Quá 60 giây không có gì thì coi kết nối đã chết và đóng.
- Frame tối đa 4096 byte (`maxFrame`), chống client gửi dữ liệu quá lớn.

---

## 4. Kênh thông báo `/ws/notify`

Đơn giản hơn chat: **không có phòng, client chỉ gửi một tin duy nhất**.

1. Client gửi `{"type":"auth","token":"<jwt>"}`.
2. Server trả `{"type":"ready"}` và giữ kết nối.
3. Mỗi user có thể có nhiều kết nối (nhiều tab), server lưu `map[userID] -> tập kết nối`.
4. Khi có chương mới, server gửi `{"type":"release","manga_id":...,"chapter":...}` tới mọi tab của những user theo dõi manga đó (`Notifier.Notify`).
5. Web hiển thị số trên chuông và lưu danh sách thông báo vào `localStorage`.

---

## 5. Luồng thông báo chương mới (WebSocket kết hợp các phần khác)

```
Admin ─ POST /api/admin/manga/:id/release ─► core.ReleaseChapter
                                              ├─ gRPC UpdateChapters (Catalog, catalog.db)
                                              ├─ SQLite: Followers (ai theo dõi manga này)
                                              └─ Events.Publish(CHAPTER_RELEASED)   ← event bus trong RAM
                                                     │
                        ┌────────────────────────────┼────────────────────────────┐
                        ▼                            ▼                            ▼
              HTTP server onEvent             UDP server onEvent           TCP server
              (httpserver/chat.go)            (udp/delivery.go)            (bỏ qua event này)
               ├─ chat: phòng manga + general    gửi datagram new_chapter
               │  nhận tin "system"               cho TUI/CLI đã subscribe
               └─ /ws/notify: gửi "release"
                  cho người theo dõi
```

Event bus là `backend/core/broker.go`: một bộ phát/nhận trong RAM, mỗi event có số thứ tự `seq`, giữ 256 event gần nhất để subscriber bị tụt lại có thể bắt kịp.

---

## 6. So sánh WebSocket với các cách khác

### 6.1. Với các cách "đẩy" dữ liệu cho trình duyệt

| Cách | Hoạt động | Ưu | Nhược |
|---|---|---|---|
| **HTTP polling** | Client hỏi server mỗi N giây | Đơn giản | Trễ tới N giây, tốn request khi không có gì mới |
| **Long polling** | Client hỏi, server giữ request tới khi có tin | Ít trễ hơn | Mỗi tin là một request mới, phức tạp |
| **SSE** (Server-Sent Events) | Server đẩy một chiều qua HTTP | Đơn giản, tự kết nối lại | **Chỉ một chiều** server → client |
| **WebSocket** | Kết nối hai chiều lâu dài | Trễ thấp, hai chiều, ít overhead mỗi tin | Phải tự xử lý kết nối lại, ping/pong, quản lý trạng thái |

Chat cần **hai chiều** (gửi và nhận tin) nên WebSocket hợp nhất. Kênh notify thực chất là một chiều, SSE cũng làm được, nhưng dùng WebSocket để thống nhất với chat và tái dùng code (upgrader, ping, xác thực).

### 6.2. Với các giao thức khác trong project

| | HTTP REST | WebSocket | TCP (`:9090`) | UDP (`:9091`) | gRPC (`:9092`) |
|---|---|---|---|---|---|
| Ai dùng | Web, CLI, TUI | **Web**, CLI | TUI, CLI | TUI, CLI | Backend → Catalog |
| Kết nối | Ngắn, mỗi request | Lâu dài | Lâu dài | Không có kết nối | Lâu dài (HTTP/2) |
| Chiều | Hỏi-đáp | Hai chiều | Hai chiều | Hai chiều, từng gói | Hỏi-đáp |
| Đảm bảo tới nơi, đúng thứ tự | Có (TCP) | Có (TCP) | Có | **Không**, tự làm ack + gửi lại | Có |
| Tách tin nhắn | HTTP | Frame có sẵn | Tự làm: mỗi tin một dòng `\n` | Mỗi datagram một tin | HTTP/2 + protobuf |
| Định dạng | JSON | JSON | JSON từng dòng | JSON | Protobuf nhị phân |
| Trình duyệt dùng được | Có | **Có** | Không | Không | Không (cần gRPC-Web) |
| Việc trong project | CRUD, đăng nhập, đọc truyện | Chat, chuông thông báo | Đồng bộ tiến độ đọc giữa thiết bị | Báo chương mới | Lấy dữ liệu manga |

**Điểm mấu chốt**: WebSocket thực chất là "TCP dành cho trình duyệt". TCP thô và UDP chỉ dùng được cho TUI/CLI (chương trình Go), còn web phải dùng WebSocket.

---

## 7. Câu hỏi thầy có thể hỏi

1. **WebSocket là gì?**
   Giao thức cho kết nối hai chiều lâu dài giữa trình duyệt và server trên một kết nối TCP, bắt đầu bằng HTTP Upgrade.

2. **WebSocket khác HTTP thế nào?**
   HTTP là hỏi-đáp, client phải hỏi thì server mới trả lời, xong là hết. WebSocket giữ kết nối mở, server gửi tin cho client bất cứ lúc nào.

3. **Quá trình bắt tay (handshake) diễn ra thế nào?**
   Client gửi HTTP GET kèm `Upgrade: websocket`, `Connection: Upgrade` và `Sec-WebSocket-Key`. Server trả `101 Switching Protocols` và `Sec-WebSocket-Accept`. Sau đó hai bên trao đổi frame.

4. **WebSocket chạy trên TCP hay UDP?**
   TCP. Nên tin nhắn tới nơi đầy đủ và đúng thứ tự.

5. **Project có mấy kênh WebSocket?**
   Hai: `/ws/chat` cho chat và `/ws/notify` cho thông báo chương mới trên web.

6. **Xác thực WebSocket như thế nào?**
   Tin nhắn đầu tiên phải chứa JWT (`join` cho chat, `auth` cho notify). Server kiểm tra token, sai hoặc quá 10 giây không gửi thì đóng kết nối.

7. **Vì sao không gửi token qua header hay cookie?**
   API WebSocket của trình duyệt không cho đặt header tuỳ ý. Không dùng cookie để trang web khác không thể mở kết nối nhân danh người dùng, nên server cho phép mọi origin (`CheckOrigin` trả `true`) mà vẫn an toàn.

8. **Hub là gì? Vì sao dùng một goroutine?**
   Hub quản lý tất cả phòng và client. Chỉ một goroutine được sửa map phòng, các goroutine khác gửi yêu cầu qua channel. Như vậy không cần khoá và không có race condition.

9. **Mỗi kết nối có mấy goroutine?**
   Hai: `readPump` đọc tin từ client, `writePump` ghi tin ra client và gửi ping. Thư viện gorilla chỉ cho một goroutine ghi tại một thời điểm, nên mọi tin đều đi qua `writePump`.

10. **Client mạng chậm thì sao?**
    Mỗi client có hàng đợi 64 tin. Đầy thì server ngắt client đó, để không làm chậm những người khác trong phòng.

11. **Làm sao biết client đã mất kết nối?**
    Server gửi ping mỗi 25 giây. Không nhận pong hoặc tin nào trong 60 giây thì coi như mất và đóng kết nối.

12. **Lịch sử chat lưu ở đâu?**
    Trong RAM, 50 tin mỗi phòng. Không lưu SQLite, khởi động lại server là mất.

13. **Phòng chat có những loại nào?**
    `general` và một phòng cho mỗi manga, tên là id manga. Tên phòng manga được kiểm tra bằng gRPC `GetManga`.

14. **Tin nhắn riêng (pm) hoạt động thế nào?**
    Hub tìm mọi kết nối có username bằng `to` trong tất cả các phòng và gửi tới đó, đồng thời gửi lại cho người gửi. Không ai online thì báo lỗi.

15. **Khi admin phát hành chương mới, WebSocket làm gì?**
    Backend phát event `CHAPTER_RELEASED`. HTTP server nhận event: gửi tin `system` vào phòng manga và phòng general, gửi `release` qua `/ws/notify` cho những người theo dõi.

16. **Vì sao web không dùng TCP/UDP như TUI?**
    JavaScript trong trình duyệt không mở được socket TCP hay UDP thô. WebSocket là cách duy nhất để có kết nối hai chiều lâu dài.

17. **Vì sao không dùng HTTP polling cho chat?**
    Polling trễ tới chu kỳ hỏi và tốn request khi không có tin mới. WebSocket đẩy tin ngay lập tức với chi phí thấp.

18. **Sao không dùng SSE?**
    SSE chỉ một chiều server → client. Chat cần gửi tin từ client nên dùng WebSocket. Notify có thể dùng SSE nhưng project dùng WebSocket để thống nhất.

19. **Giới hạn kích thước tin nhắn?**
    Frame tối đa 4096 byte, nội dung tin tối đa 500 ký tự.

20. **Server tắt thì client WebSocket thế nào?**
    Hub gửi frame đóng (`CloseNormalClosure`) cho mọi client. Web tự kết nối lại khi server chạy lại.

21. **WebSocket có mã hoá không?**
    Hiện là `ws://` (không mã hoá). Khi chạy HTTPS thì dùng `wss://`; client web chọn tự động theo `location.protocol`.
