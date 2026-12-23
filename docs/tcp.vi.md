# TCP trong MangaHub: đồng bộ tiến độ đọc

Tài liệu này giải thích server TCP ở cổng `:9090` dùng để làm gì, giao thức tin nhắn, luồng đồng bộ giữa các thiết bị, các cơ chế chống lỗi, so sánh với UDP và WebSocket, và các câu hỏi thầy có thể hỏi.

---

## 1. TCP là gì (ngắn gọn)

- **Hướng kết nối**: bắt tay 3 bước (SYN, SYN-ACK, ACK) trước khi truyền.
- **Tin cậy**: dữ liệu tới đủ, **đúng thứ tự**, mất thì tự gửi lại.
- **Luồng byte (byte stream)**: TCP không biết "tin nhắn" là gì. Gửi hai lần 10 byte, bên nhận có thể đọc một lần 20 byte hoặc 3 lần lẻ tẻ. Ứng dụng **phải tự tách tin nhắn** (framing).
- Có kiểm soát luồng và kiểm soát tắc nghẽn.

---

## 2. TCP dùng để làm gì trong project

**Đồng bộ tiến độ đọc giữa nhiều thiết bị của cùng một user.** Ví dụ: bạn mở TUI trên laptop và CLI trên máy khác. Đọc tới chương 50 ở laptop thì máy kia nhận ngay `progress_updated` chương 50.

| Vai trò | File |
|---|---|
| Server: nhận kết nối, giới hạn số kết nối, tắt an toàn | `backend/tcp/server.go` |
| Một phiên: xác thực, vòng đọc, hàng đợi ghi | `backend/tcp/session.go` |
| Xử lý tin nhắn, lưu tiến độ, phát cho thiết bị khác | `backend/tcp/progress.go` |
| Định dạng tin nhắn | `pkg/models/tcp_messages.go` |
| Client TUI | `frontend/tui/client/sync.go` |
| Client CLI (`mangahub sync ...`) | `frontend/cli/tcp_client.go`, `frontend/cli/sync.go` |

Server TCP chạy **trong process Gin backend**, cổng mặc định `:9090` (`MANGAHUB_TCP_ADDR`).

---

## 3. Giao thức: JSON theo từng dòng

Vì TCP là luồng byte, project quy ước: **mỗi tin nhắn là một object JSON trên một dòng, kết thúc bằng `\n`** (newline-delimited JSON). Server đọc bằng `bufio.Scanner`, mỗi lần `Scan()` là một tin.

| `type` | Chiều | Ý nghĩa |
|---|---|---|
| `auth` | client → server | **Tin đầu tiên**: `token`, `device` (tên thiết bị) |
| `welcome` | server → client | Xác thực xong: `session_id`, `devices` (số thiết bị đang kết nối) |
| `progress` | client → server | Lưu tiến độ: `manga_id`, `chapter`, `status` (tuỳ chọn) |
| `progress_saved` | server → client | Trả lời người gửi: đã lưu, kèm `version` |
| `progress_updated` | server → client | Gửi cho **thiết bị khác** của cùng user |
| `ping` / `pong` | | Giữ kết nối |
| `status` | hai chiều | Thông tin phiên: số tin đã gửi/nhận, thời điểm kết nối |
| `error` | server → client | Lỗi |
| `bye` | server → client | Server sắp tắt |

Ví dụ một phiên (`>` client gửi, `<` server gửi):

```
> {"type":"auth","token":"eyJ...","device":"laptop"}
< {"type":"welcome","session_id":"sess_a1b2c3d4e5f6","user_id":2,"username":"khanh","device":"laptop","devices":2}
> {"type":"progress","manga_id":"one-piece","chapter":50}
< {"type":"progress_saved","manga_id":"one-piece","chapter":50,"version":7,"source":"tcp:laptop",...}
                          ... thiết bị "phone" của khanh nhận:
< {"type":"progress_updated","manga_id":"one-piece","chapter":50,"version":7,"source":"tcp:laptop",...}
```

Bạn có thể thử bằng tay: `ncat localhost 9090` rồi gõ từng dòng JSON.

---

## 4. Luồng hoạt động

### Sơ đồ hoạt động tổng thể

`Serve` chạy vòng nhận kết nối, đồng thời khởi chạy subscriber của event bus và `broadcastLoop`. Mỗi TCP connection được xử lý riêng: goroutine `handle` đọc các dòng JSON, còn `writeLoop` ghi các dòng đang chờ. Các event tiến độ từ HTTP hoặc TCP được chuyển tới những session TCP khác của cùng user, không gửi lại session nguồn.

```mermaid
flowchart LR
  subgraph S["TCP server: Serve"]
    S1["Bắt đầu Serve"] --> S2["Khởi chạy event subscriber<br/>và broadcastLoop"]
    S2 --> S3["Accept TCP connection"]
    S3 --> S4{"Còn chỗ?<br/>connections + pending < 100"}
    S4 -->|Không| S5["Gửi error: server at capacity<br/>rồi đóng connection"]
    S5 --> S3
    S4 -->|Có| S6["Đưa vào pending<br/>khởi chạy goroutine handle"]
    S6 --> S3
  end

  subgraph C["Một TCP connection: handle"]
    C1["Đọc dòng JSON đầu tiên<br/>auth trong 10 giây<br/>có thể trả lời ping"] --> C2{"Auth hợp lệ?"}
    C2 -->|Không / timeout| C3["Gỡ khỏi pending<br/>gửi error nếu phù hợp<br/>đóng connection"]
    C2 -->|Có| C4["Tạo session<br/>đưa vào connections<br/>xếp welcome trước"]
    C4 --> C5["Khởi chạy writeLoop"]
    C5 --> C6["handle đọc dòng JSON<br/>với idle deadline"]
    C6 --> C7{"Đọc được dòng?"}
    C7 -->|Có| C8{"Loại request"}
    C7 -->|EOF / lỗi / timeout| C14["Xóa session khỏi connections<br/>đóng hàng đợi send"]
    C8 -->|ping| C9["Xếp pong vào send"]
    C8 -->|status| C10["Xếp status vào send"]
    C8 -->|progress| C11["Validate rồi gọi<br/>Library.UpdateProgress"]
    C11 --> C12{"Lưu thành công?"}
    C12 -->|Không| C13["Xếp error vào send"]
    C12 -->|Có| C15["Xếp progress_saved vào send"]
    C9 --> C6
    C10 --> C6
    C13 --> C6
    C15 --> C6
  end

  subgraph E["Event bus và đồng bộ session"]
    E1["Progress event được publish<br/>từ HTTP hoặc TCP"] --> E2["TCP onEvent<br/>đưa update vào Broadcast"]
    E2 --> E3["broadcastLoop tìm connection<br/>cùng user_id, trừ origin_session"]
    E3 --> E4["enqueue progress_updated<br/>cho các session còn lại"]
  end

  subgraph W["Một session: writeLoop"]
    W1["Đọc dòng từ send"] --> W2["Ghi JSON + newline<br/>deadline 5 giây"]
    W2 --> W1
    W1 -->|send đã đóng| W3["Đóng TCP connection"]
  end

  S6 --> C1
  C15 --> E1
  C4 --> W1
  C9 --> W1
  C10 --> W1
  C13 --> W1
  C15 --> W1
  E4 --> W1
```

Mũi tên vào `writeLoop` biểu thị dữ liệu được đưa vào hàng đợi `send`; writer gửi chúng lần lượt qua TCP. Khi có tiến độ mới, session gửi nhận `progress_saved`, còn các session khác của cùng user nhận `progress_updated`.

### 4.1. Kết nối và xác thực (`session.go` `handle`, `authenticate`)

1. `ln.Accept()` nhận kết nối. Nếu đã có **100 kết nối** (`DefaultMaxConns`), gửi `error` "server at capacity" rồi đóng.
2. Chờ tin `auth` **trong 10 giây**. Trước đó cho phép `ping` (để health check không cần token).
3. Kiểm tra JWT. Sai thì gửi `error` và đóng.
4. Tạo `session_id` ngẫu nhiên, đưa phiên vào map `connections`, gửi `welcome` **trước** khi phiên nhận được broadcast, nên `welcome` luôn là dòng đầu tiên client đọc.
5. Mở goroutine `writeLoop` để ghi. Goroutine hiện tại chạy vòng đọc.

### 4.2. Lưu tiến độ và đồng bộ

```
Thiết bị A ── {"type":"progress",...} ──► dispatch → updateProgress (progress.go)
                                             │
                                             ▼
                               LibraryService.UpdateProgress   ← cùng logic với HTTP PUT /progress
                                             │  SQLite: UPDATE user_library, version + 1
                                             ▼
                               Events.Publish(PROGRESS_UPDATED, origin_session = A)
                                             │
A nhận progress_saved ◄──────────────────────┤
                                             ▼
                               TCP onEvent → Broadcast channel → broadcastLoop
                                             │  gửi cho các phiên cùng user_id,
                                             │  TRỪ phiên A (origin_session)
                                             ▼
Thiết bị B, C ◄── {"type":"progress_updated",...}
```

Điểm quan trọng:

- **Cập nhật qua HTTP cũng được đồng bộ.** Nếu bạn cập nhật tiến độ trên web (`PUT /users/progress`), LibraryService cũng phát event, nên mọi thiết bị đang kết nối TCP đều nhận `progress_updated`.
- **Chỉ gửi cho cùng user**: user khác không bao giờ nhận tiến độ của bạn (`c.userID == u.UserID`).
- **Không gửi lại cho người gửi**: người gửi nhận `progress_saved`, không nhận `progress_updated` trùng lặp.
- **`version`** tăng 1 mỗi lần lưu. Client chỉ áp dụng bản có version lớn hơn bản đang có, nên tin tới muộn không ghi đè tin mới.

### 4.3. Giữ kết nối và phát hiện kết nối chết

- Client gửi `ping` **mỗi 30 giây** (`frontend/tui/client/sync.go:68`).
- Server đặt hạn đọc **90 giây** (`idleTimeout`). Không nhận gì trong 90 giây thì coi như kết nối đã chết và đóng.
- Mỗi lần ghi có hạn **5 giây** (`writeTimeout`), tránh treo khi client không đọc.

### 4.4. Bảo vệ server

| Cơ chế | Giá trị | Mục đích |
|---|---|---|
| Số kết nối tối đa | 100 | Không cạn tài nguyên |
| Thời gian chờ `auth` | 10 giây | Kết nối "câm" không chiếm chỗ mãi |
| Độ dài một dòng tối đa | 16 KB | Chống gửi dòng khổng lồ làm tốn RAM |
| Hàng đợi ghi mỗi phiên | 32 tin | Client đọc chậm bị ngắt, không làm chậm người khác |
| Timeout ghi | 5 giây | Không treo goroutine |

### 4.5. Tắt server (graceful shutdown)

Khi nhận tín hiệu dừng: đóng listener, gửi `{"type":"bye","message":"server shutting down"}` cho mọi phiên, đóng các kết nối chưa xác thực, rồi chờ tất cả goroutine xong (`sync.WaitGroup`).

### 4.6. Đồng thời (concurrency)

- **Mỗi kết nối hai goroutine**: một đọc (`handle`), một ghi (`writeLoop`). Chỉ `writeLoop` ghi ra socket, nên hai tin không bao giờ bị trộn lẫn byte vào nhau.
- Map `connections` được bảo vệ bằng `sync.Mutex`.
- Bộ đếm `sent`/`received` dùng `atomic.Int64`.
- `writeLoop` **sao chép** dữ liệu trước khi thêm `\n`, vì cùng một mảng byte được chia sẻ cho nhiều client khi broadcast (comment ở `session.go`).

---

## 5. So sánh TCP với UDP và WebSocket

| | TCP (`:9090`, đồng bộ tiến độ) | UDP (`:9091`, báo chương mới) | WebSocket (`/ws/*`) |
|---|---|---|---|
| Kết nối | Có, lâu dài | **Không** | Có, lâu dài (trên TCP) |
| Tin cậy, đúng thứ tự | Có sẵn | **Không**, project tự làm ack + gửi lại 3 lần | Có sẵn |
| Tách tin | **Tự làm** bằng `\n` | Mỗi datagram một tin | Frame có sẵn |
| Server biết client mất? | Có (đọc lỗi, hết hạn 90 giây) | Không, phải dựa vào ping/hết hạn đăng ký | Có |
| Chi phí | Bắt tay, giữ trạng thái | Rất nhẹ | Như TCP + handshake HTTP |
| Trình duyệt | Không | Không | **Có** |
| Client | TUI, CLI | TUI, CLI | Web, CLI |

**Vì sao đồng bộ tiến độ dùng TCP mà không dùng UDP?** Tiến độ đọc là dữ liệu **không được mất và phải đúng thứ tự**. Nếu "chương 51" tới trước "chương 50" thì thiết bị sẽ hiển thị sai. TCP lo hết việc này. Ngoài ra client gửi dữ liệu lên (lưu tiến độ), cần trả lời chắc chắn `progress_saved` hoặc `error`.

**Vì sao không dùng HTTP?** HTTP là hỏi-đáp, server không chủ động gửi cho client được. Muốn thiết bị B biết ngay khi A thay đổi thì cần kết nối mở sẵn.

---

## 6. Câu hỏi thầy có thể hỏi

1. **TCP là gì?**
   Giao thức tầng giao vận, hướng kết nối, tin cậy: dữ liệu tới đầy đủ, đúng thứ tự, mất thì tự gửi lại.

2. **Bắt tay 3 bước là gì?**
   Client gửi SYN, server trả SYN-ACK, client gửi ACK. Xong thì kết nối được thiết lập.

3. **Project dùng TCP để làm gì?**
   Đồng bộ tiến độ đọc giữa các thiết bị của cùng một user, cổng 9090.

4. **Vì sao cần tách tin nhắn (framing) khi dùng TCP?**
   TCP là luồng byte, không có ranh giới tin nhắn. Bên nhận có thể nhận hai tin dính nhau hoặc một tin bị cắt đôi. Project dùng mỗi tin một dòng kết thúc bằng `\n`.

5. **Còn cách tách tin nào khác?**
   Gửi độ dài trước (length-prefix, ví dụ 4 byte độ dài rồi tới nội dung), hoặc dùng ký tự phân cách. Project chọn `\n` vì JSON không chứa xuống dòng thật và dễ thử bằng `ncat`/`telnet`.

6. **Xác thực trên TCP như thế nào?**
   Tin đầu tiên phải là `{"type":"auth","token":"<jwt>"}` trong vòng 10 giây. Token sai thì server gửi `error` và đóng kết nối.

7. **Một user mở 3 thiết bị, thiết bị A cập nhật tiến độ thì sao?**
   A nhận `progress_saved`. B và C nhận `progress_updated`. User khác không nhận gì.

8. **Cập nhật tiến độ trên web có đồng bộ sang TCP không?**
   Có. Cả HTTP và TCP đều dùng cùng `LibraryService.UpdateProgress`, hàm này phát event lên event bus, server TCP nhận event và gửi cho các thiết bị.

9. **Event bus là gì?**
   Bộ phát/nhận sự kiện trong RAM (`backend/core/broker.go`). Thư viện và phát hành chương phát event. TCP, UDP và WebSocket mỗi bên đăng ký nhận và chuyển cho client của mình. Nhờ vậy các phần không gọi trực tiếp lẫn nhau.

10. **`version` dùng để làm gì?**
    Tăng 1 mỗi lần lưu. Nếu tin cũ tới sau tin mới, client so version và bỏ qua tin cũ.

11. **Làm sao server biết client đã mất kết nối?**
    Client ping mỗi 30 giây. Server không nhận gì trong 90 giây thì đóng. Nếu client đóng hẳn, lần đọc tiếp theo trả lỗi ngay.

12. **Có giới hạn số kết nối không?**
    Có, 100. Kết nối thứ 101 nhận `error` "server at capacity" rồi bị đóng.

13. **Client đọc chậm thì sao?**
    Mỗi phiên có hàng đợi 32 tin. Đầy thì server ngắt phiên đó để không làm chậm phiên khác.

14. **Mỗi kết nối dùng mấy goroutine? Vì sao?**
    Hai: một đọc, một ghi. Chỉ một goroutine ghi nên các tin không bị trộn byte khi nhiều nguồn cùng muốn gửi (trả lời và broadcast cùng lúc).

15. **Làm sao tránh race condition?**
    Map `connections` dùng `sync.Mutex`, bộ đếm dùng `atomic`, gửi tin qua channel.

16. **Server tắt thì client biết không?**
    Có. Server gửi `bye` cho mọi phiên rồi mới đóng, sau đó chờ mọi goroutine kết thúc.

17. **Vì sao dùng TCP cho đồng bộ tiến độ mà không dùng UDP?**
    Tiến độ không được mất và phải đúng thứ tự. TCP đảm bảo điều đó, UDP thì không.

18. **Vì sao không dùng HTTP?**
    HTTP chỉ trả lời khi client hỏi. Để thiết bị khác biết ngay khi có thay đổi, cần kết nối mở sẵn để server chủ động gửi.

19. **Web có dùng server TCP này không?**
    Không. Trình duyệt không mở được socket TCP thô. Web nhận cập nhật thời gian thực qua WebSocket.

20. **Một dòng tối đa bao lớn?**
    16 KB. Dài hơn thì `Scanner` báo lỗi và kết nối kết thúc.

21. **Thử server TCP bằng tay thế nào?**
    `ncat localhost 9090` (hoặc `telnet`), gõ `{"type":"auth","token":"..."}` rồi Enter, sau đó gõ `{"type":"progress","manga_id":"one-piece","chapter":10}`.
