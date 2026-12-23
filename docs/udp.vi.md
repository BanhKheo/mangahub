# UDP trong MangaHub: thông báo chương mới

Tài liệu này giải thích server UDP ở cổng `:9091` dùng để làm gì, giao thức datagram, cơ chế xác nhận và gửi lại mà project tự xây trên UDP, so sánh với TCP và WebSocket, và các câu hỏi thầy có thể hỏi.

---

## 1. UDP là gì (ngắn gọn)

- **Không kết nối**: không bắt tay, gửi thẳng từng gói (datagram) tới một địa chỉ IP:port.
- **Không tin cậy**: gói có thể **mất, trùng, hoặc tới sai thứ tự**, và không ai báo lại.
- **Giữ ranh giới tin**: gửi một datagram thì bên nhận đọc đúng một datagram, không bị dính hay cắt như TCP.
- Rất nhẹ: header 8 byte, server không giữ trạng thái kết nối.
- Dùng nhiều cho DNS, game, video call, streaming, thông báo, nơi tốc độ quan trọng hơn việc mất vài gói.

---

## 2. UDP dùng để làm gì trong project

**Báo chương mới cho TUI và CLI.** Khi admin phát hành một chương, mọi client đã đăng ký nhận một datagram `new_chapter`.

| Vai trò | File |
|---|---|
| Server: đọc datagram, gửi datagram | `backend/udp/server.go` |
| Xử lý từng loại tin (subscribe, ping, ack…) | `backend/udp/requests.go` |
| Gửi thông báo, gửi lại khi chưa có ack, xoá client im lặng | `backend/udp/delivery.go` |
| Định dạng tin | `pkg/models/udp_messages.go` |
| Client TUI | `frontend/tui/client/notify.go` |
| Client CLI (`mangahub notify ...`) | `frontend/cli/udp_client.go`, `frontend/cli/notify.go` |

Server UDP chạy **trong process Gin backend**, cổng mặc định `:9091` (`MANGAHUB_UDP_ADDR`). Web **không** dùng UDP (trình duyệt không gửi được UDP), web nhận thông báo qua WebSocket `/ws/notify`.

---

## 3. Giao thức: mỗi datagram một object JSON

| `type` | Chiều | Ý nghĩa |
|---|---|---|
| `subscribe` (tên cũ `register`) | client → server | Đăng ký nhận thông báo, kèm `token`. `all: true` nghĩa là nhận mọi manga, không chỉ manga trong thư viện |
| `subscribed` | server → client | Đăng ký thành công |
| `unsubscribe` (tên cũ `unregister`) | client → server | Huỷ đăng ký |
| `unsubscribed` | server → client | Đã huỷ |
| `new_chapter` | server → client | **Thông báo chương mới**, có `id`, `manga_id`, `manga_title`, `chapter`, `message` |
| `ack` | client → server | **Xác nhận đã nhận** thông báo có `id` |
| `ping` / `pong` | | Giữ đăng ký còn sống |
| `test` | client → server | Xin một thông báo thử |
| `error` | server → client | Lỗi |

Ví dụ:

```
> {"type":"subscribe","token":"eyJ...","all":false}
< {"type":"subscribed","message":"khanh subscribed to chapter releases of manga in your library"}
                    ... admin phát hành One Piece chương 1161 ...
< {"type":"new_chapter","id":"n7","manga_id":"one-piece","manga_title":"One Piece","chapter":1161,
   "message":"One Piece chapter 1161 is out!","timestamp":1765960000}
> {"type":"ack","id":"n7"}
```

---

## 4. Luồng hoạt động

### Sơ đồ hoạt động tổng thể

UDP không giữ connection với client: server đọc từng datagram và dùng địa chỉ nguồn IP:port để trả lời hoặc gửi thông báo. `Serve` đọc datagram; một worker riêng theo dõi event phát hành chương, còn `maintain` xử lý retry và hết hạn đăng ký.

```mermaid
flowchart LR
  subgraph S["UDP server: Serve"]
    S1["Khởi chạy Serve"] --> S2["Khởi chạy event subscriber<br/>và maintain"]
    S2 --> S3["ReadFromUDP: nhận datagram<br/>và địa chỉ nguồn"]
    S3 --> S4["Decode JSON rồi handle(addr, req)"]
    S4 --> S5{"Loại request"}
    S5 -->|subscribe / register| S6["Xác thực JWT"]
    S6 --> S7{"Token hợp lệ?"}
    S7 -->|Không| S8["Gửi error tới addr"]
    S7 -->|Có| S9["Lưu hoặc gia hạn subscriber<br/>theo địa chỉ nguồn"]
    S9 --> S10["Gửi subscribed"]
    S5 -->|unsubscribe| S11["Xóa subscriber theo addr<br/>gửi unsubscribed"]
    S5 -->|ping| S12["Cập nhật lastSeen<br/>gửi pong"]
    S5 -->|ack| S13["Nếu id và addr khớp:<br/>xóa pending, reset failures"]
    S5 -->|JSON/type sai| S15["Gửi error"]
    S8 --> S3
    S10 --> S3
    S11 --> S3
    S12 --> S3
    S13 --> S3
    S15 --> S3
  end

  subgraph E["Event phát hành chapter"]
    E1["Admin release chapter"] --> E2["core publish CHAPTER_RELEASED"]
    E2 --> E3["UDP onEvent lọc subscriber:<br/>all hoặc user nằm trong followers"]
    E3 --> D1["notifyLocked: gán id<br/>lưu pending"]
    D1 --> E5["Gửi notification datagram"]
  end

  subgraph C["Client UDP"]
    C1["Gửi subscribe datagram"] --> S3
    C2["Nhận subscribed"] --> C3["Chờ thông báo"]
    C3 --> C4["Nhận notification<br/>hiển thị nếu id chưa thấy"]
    C4 --> C5["Gửi ack cùng notification id"]
    C5 --> S3
    C6["Client gửi ping định kỳ"] --> S3
    C7["Nhận pong"] --> C3
  end

  subgraph M["Worker maintain: chạy định kỳ"]
    M1["Ticker"] --> M2{"Có pending<br/>quá RetryInterval?"}
    M2 -->|Chưa| M4{"Subscriber quá ClientTTL?"}
    M2 -->|Có, attempts < MaxAttempts| M3["Tăng attempts, cập nhật lastSent<br/>gửi lại datagram"]
    M2 -->|Có, đã hết attempts| M5["Xóa pending<br/>tăng failures liên tiếp"]
    M5 --> M6{"Failures đạt 3?"}
    M6 -->|Có| M7["Xóa subscriber"]
    M6 -->|Chưa| M4
    M3 --> M4
    M4 -->|Có| M8["Xóa đăng ký hết hạn"]
    M4 -->|Không| M1
    M7 --> M1
    M8 --> M1
  end

  S10 --> C2
  S12 --> C7
  E5 --> C4
  D1 -. pending được maintain theo dõi .-> M2
  C5 --> S13
  M3 --> C4
```

Đây là các luồng chạy độc lập: vòng đọc xử lý datagram đến, `onEvent` gửi thông báo khi có chapter release, và `maintain` retry/expire theo timer. UDP không chờ client nhận; server chỉ biết client đã xác nhận khi nhận datagram `ack` có đúng `id` và địa chỉ nguồn.

### 4.1. Đăng ký (`requests.go` `handle`)

1. Client gửi `subscribe` kèm JWT.
2. Server kiểm tra token. Đúng thì **ghi nhớ địa chỉ gửi tới** (IP:port lấy từ `ReadFromUDP`) vào map `clients`, khoá là chuỗi địa chỉ.
3. Trả `subscribed`.

Vì UDP không có kết nối, **địa chỉ nguồn của datagram chính là "danh tính" của client**. Server gửi thông báo về đúng địa chỉ đó.

### 4.2. Khi admin phát hành chương

```
Admin ─ POST /api/admin/manga/:id/release ─► core.ReleaseChapter (core/release.go)
           ├─ gRPC UpdateChapters → Catalog tăng total_chapters
           ├─ SQLite: Followers(manga) = user có manga trong thư viện, trạng thái khác "dropped"
           └─ Events.Publish(CHAPTER_RELEASED, user_ids = followers)
                         │
                         ▼
          UDP onEvent (delivery.go)
          với mỗi client đã đăng ký:
             nếu client.all  HOẶC  client.userID nằm trong followers
                → notifyLocked: gán id "n<số>", lưu vào pending, gửi datagram
```

Cùng event đó, HTTP server gửi tin vào phòng chat và `/ws/notify` cho web (xem `websocket.vi.md`).

### 4.3. Xác nhận và gửi lại: tự làm "độ tin cậy" trên UDP

UDP không đảm bảo gói tới nơi, nên project tự xây một cơ chế **ack + retry** đơn giản (`delivery.go` `maintain`):

```
Server                                   Client
  │ new_chapter id=n7  (lần 1)              │
  │ ──────────────────────────────────X     │   gói bị mất
  │       ... chờ 1 giây, không có ack ...  │
  │ new_chapter id=n7  (lần 2)              │
  │ ──────────────────────────────────────► │   hiển thị thông báo
  │ ◄────────────────────────────────────── │   ack id=n7
  │ xoá n7 khỏi pending                     │
```

| Tham số | Giá trị | Ý nghĩa |
|---|---|---|
| `RetryInterval` | 1 giây | Chờ ack bao lâu rồi gửi lại |
| `MaxAttempts` | 3 | Gửi tối đa 3 lần, sau đó bỏ |
| Số lần bỏ liên tiếp | 3 | Client bị bỏ 3 thông báo liên tiếp thì bị xoá khỏi danh sách |
| `ClientTTL` | 90 giây | Không nhận gì từ client (ping, ack, subscribe) trong 90 giây thì xoá đăng ký |
| Datagram tối đa | 2048 byte | Bộ đệm đọc |

- Client có thể nhận **trùng** thông báo (khi ack bị mất, server gửi lại). Client TUI giữ tập `seen` theo `id` để **chỉ hiển thị một lần** nhưng vẫn ack mỗi lần (`frontend/tui/client/notify.go:89`).
- Client **gửi lại `subscribe` mỗi 30 giây** (`notify.go:73`). Việc này vừa giữ đăng ký không hết hạn, vừa tự đăng ký lại nếu server khởi động lại và mất danh sách.
- Đây là **"best-effort"**: sau 3 lần không có ack, thông báo bị bỏ. Chấp nhận được vì thông báo chương mới không phải dữ liệu quan trọng, và người dùng vẫn thấy số chương mới khi mở thư viện.

### 4.4. Lưu ý trên Windows

Khi server gửi tới một client đã tắt, máy client trả gói ICMP "port unreachable". Windows báo lỗi này ở **lần đọc sau** trên socket server. Server chỉ ghi log mức debug và **đọc tiếp** thay vì dừng (`server.go`, comment trong vòng đọc).

---

## 5. So sánh UDP với TCP và WebSocket

| | UDP (`:9091`) | TCP (`:9090`) | WebSocket (`/ws/notify`) |
|---|---|---|---|
| Kết nối | Không | Có | Có (trên TCP) |
| Đảm bảo tới nơi | **Không**, project tự làm ack + gửi lại 3 lần | Có | Có |
| Đúng thứ tự | Không | Có | Có |
| Trùng gói | Có thể, client lọc theo `id` | Không | Không |
| Ranh giới tin | Có sẵn (mỗi datagram) | Tự làm (`\n`) | Có sẵn (frame) |
| Server giữ trạng thái | Chỉ map địa chỉ, tự hết hạn | Một kết nối mỗi client | Một kết nối mỗi tab |
| Server biết client đã đi | Không, đoán bằng TTL và ack thất bại | Có | Có |
| Chi phí mỗi client | Rất thấp | Cao hơn (socket, buffer, goroutine) | Cao hơn |
| Gửi cho nhiều người | Rẻ (một gói mỗi người, không cần duy trì kết nối) | Cần giữ kết nối với từng người | Cần giữ kết nối |
| Client | TUI, CLI | TUI, CLI | Web |
| Dùng cho | Báo chương mới | Đồng bộ tiến độ | Chuông thông báo, chat |

**Vì sao thông báo chương mới dùng UDP?**

1. Thông báo là **tin ngắn, một chiều, không quan trọng sống còn**. Mất một cái thì người dùng vẫn thấy chương mới khi mở app.
2. **Nhẹ**: server không cần giữ một kết nối mở cho mỗi client chỉ để thỉnh thoảng gửi một tin.
3. **Gửi cho nhiều người nhanh**: mỗi người một datagram, không chờ ai.
4. Yêu cầu môn học có phần UDP, và đây là chỗ hợp nhất để minh hoạ: dùng UDP rồi tự thêm ack/retry để thấy rõ khác biệt với TCP.

**Vì sao tiến độ đọc thì không dùng UDP?** Vì tiến độ không được mất và phải đúng thứ tự (xem `tcp.vi.md`).

---

## 6. Câu hỏi thầy có thể hỏi

1. **UDP là gì?**
   Giao thức tầng giao vận không kết nối, không tin cậy: gửi từng gói độc lập, có thể mất, trùng hoặc sai thứ tự, đổi lại rất nhẹ và nhanh.

2. **UDP khác TCP thế nào?**
   TCP có kết nối, tin cậy, đúng thứ tự, là luồng byte. UDP không kết nối, không đảm bảo, giữ ranh giới từng gói, header nhỏ hơn và không có bắt tay.

3. **Project dùng UDP để làm gì?**
   Gửi thông báo chương mới cho TUI và CLI đã đăng ký, cổng 9091.

4. **Không có kết nối thì server biết gửi cho ai?**
   Khi client gửi `subscribe`, server lấy địa chỉ IP:port nguồn của datagram và lưu lại. Thông báo gửi về đúng địa chỉ đó.

5. **Xác thực trên UDP thế nào?**
   Datagram `subscribe` chứa JWT. Server kiểm tra token trước khi lưu địa chỉ. Token sai thì trả `error`.

6. **UDP có thể mất gói, project xử lý ra sao?**
   Mỗi thông báo có `id`. Client trả `ack` với `id` đó. Server chưa nhận ack sau 1 giây thì gửi lại, tối đa 3 lần.

7. **Nếu ack bị mất thì client nhận thông báo hai lần?**
   Có thể. Client lưu các `id` đã thấy và chỉ hiển thị một lần, nhưng vẫn gửi ack mỗi lần nhận.

8. **Gửi 3 lần vẫn không có ack thì sao?**
   Server bỏ thông báo đó. Nếu một client bỏ lỡ 3 thông báo liên tiếp, server xoá client khỏi danh sách.

9. **Client tắt máy mà không unsubscribe thì sao?**
   Server không biết ngay vì UDP không có kết nối. Sau 90 giây không nhận được gì từ client, đăng ký hết hạn và bị xoá.

10. **Làm sao giữ đăng ký không hết hạn?**
    Client gửi lại `subscribe` mỗi 30 giây. Server khởi động lại cũng nhờ vậy mà client tự đăng ký lại.

11. **`all: true` khi subscribe nghĩa là gì?**
    Nhận thông báo cho mọi manga. Mặc định chỉ nhận cho manga trong thư viện của mình mà chưa đánh dấu `dropped`.

12. **Ai quyết định gửi cho user nào?**
    Khi phát hành chương, backend truy vấn SQLite lấy danh sách user theo dõi manga đó (`Library.Followers`), đưa vào event. Server UDP gửi cho client có `all` hoặc có user id trong danh sách.

13. **Vì sao chọn UDP cho thông báo mà không chọn TCP?**
    Thông báo ngắn, một chiều, mất một cái cũng không sao. UDP nhẹ, server không phải giữ kết nối cho từng client.

14. **Vậy sao không dùng UDP cho đồng bộ tiến độ?**
    Tiến độ không được mất và phải đúng thứ tự. Tự làm những điều đó trên UDP chính là làm lại TCP.

15. **Web có nhận thông báo qua UDP không?**
    Không. Trình duyệt không gửi/nhận UDP được. Web nhận qua WebSocket `/ws/notify`.

16. **Datagram tối đa bao lớn?**
    Bộ đệm server 2048 byte. Thông báo JSON nhỏ hơn nhiều, nằm gọn trong một gói, tránh bị phân mảnh IP.

17. **Server UDP có bị chặn khi một client không trả lời không?**
    Không. Gửi UDP không chờ ai. Việc gửi lại do một goroutine riêng (`maintain`) chạy theo nhịp, không làm chậm vòng đọc.

18. **Trên Windows có vấn đề gì đặc biệt?**
    Gửi tới client đã tắt sẽ khiến lần đọc sau báo lỗi "port unreachable". Server bỏ qua lỗi đó và đọc tiếp.

19. **Thử server UDP bằng tay thế nào?**
    `ncat -u localhost 9091` rồi gõ `{"type":"subscribe","token":"..."}`, sau đó `{"type":"test"}` để nhận thông báo thử. Hoặc dùng lệnh `mangahub notify` của CLI.

20. **Đây có phải broadcast/multicast của mạng không?**
    Không. Server gửi unicast riêng tới từng địa chỉ đã đăng ký. "Broadcast" ở đây chỉ là gửi cho nhiều client ở tầng ứng dụng.
