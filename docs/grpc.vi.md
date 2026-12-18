# gRPC trong MangaHub

Tài liệu này giải thích gRPC được dùng ở đâu, luồng một request đi qua gRPC như thế nào, vì sao giữa các service dùng gRPC mà không dùng REST/JSON qua HTTP(S), và cuối cùng là các câu hỏi thầy có thể hỏi. Đường dẫn và số dòng lấy từ code hiện tại.

---

## 1. gRPC là gì (ngắn gọn)

- **RPC** (Remote Procedure Call): gọi một hàm nằm ở process/máy khác như thể gọi hàm bình thường.
- **gRPC** là framework RPC của Google:
  - Mô tả API bằng file **`.proto`** (Protocol Buffers).
  - Tool `protoc` **sinh code** client và server cho nhiều ngôn ngữ.
  - Dữ liệu mã hoá **nhị phân** (protobuf), nhỏ và nhanh hơn JSON.
  - Chạy trên **HTTP/2**: một kết nối TCP chở nhiều lời gọi song song (multiplexing).
  - Có sẵn deadline (timeout), mã lỗi chuẩn (`NotFound`, `Unavailable`…), metadata (giống header), streaming.

> Lưu ý quan trọng: gRPC **không thay thế HTTP**, nó **chạy trên HTTP/2**. Câu hỏi đúng là "vì sao dùng gRPC thay vì REST + JSON".

---

## 2. gRPC được dùng ở đâu trong project

### 2.1. Kiến trúc

```
                 HTTP/JSON, WebSocket, TCP, UDP
Web / CLI / TUI ─────────────────────────────────►  Gin backend (cmd/backend)
                                                    :8080 HTTP+WS  :9090 TCP  :9091 UDP
                                                    mangahub.db (users, library, history)
                                                          │
                                                          │  gRPC (HTTP/2, protobuf)
                                                          ▼
                                                    Catalog Service (cmd/catalog)  :9092
                                                    catalog.db (manga)

CLI "mangahub grpc ..." ──── gRPC trực tiếp ────►   Catalog Service (để demo)
```

**Chỉ có một đường gRPC qua mạng thật**: Gin backend gọi Catalog Service. CLI có thêm nhóm lệnh `grpc` gọi thẳng Catalog để demo (`frontend/cli/grpc.go`).

### 2.2. File `.proto`

Project chỉ có **một** file `.proto`:

| File | Nội dung | Qua mạng? |
|---|---|---|
| `proto/manga.proto` | `service MangaService`: `SearchManga`, `GetManga`, `RelatedManga`, `UpdateChapters` | **Có**, backend gọi Catalog ở `:9092` |

Code sinh ra ở `gen/mangahubpb/` (lệnh `make proto` trong `Makefile:28`).

**Vì sao Auth và Library không có `.proto`?** Chúng chạy ngay trong process backend, không đi qua mạng, nên chỉ là **lời gọi hàm Go bình thường** với struct Go thường (`backend/core/types.go`). HTTP và TCP gọi `AuthService`/`LibraryService` qua các interface nhỏ khai báo ở nơi dùng (ví dụ `Accounts` trong `backend/httpserver/auth/handler.go`, `Library` trong `backend/tcp/server.go`). Protobuf và gRPC chỉ dùng ở chỗ thật sự qua ranh giới process: backend gọi Catalog.

Phiên bản trước từng có `auth.proto`, `library.proto`, `events.proto` và một lớp giả lập gRPC client trong process. Lớp này đã bị xoá vì không có gì phục vụ chúng qua mạng, và nó gây ra một lỗi thật: token của người dùng bị gửi kèm sang Catalog, đứng trước token service, nên `UpdateChapters` chạy bằng token của admin thay vì token service.

### 2.3. Các file code chính

| Vai trò | File |
|---|---|
| Khởi tạo gRPC server, health service, reflection, graceful stop | `backend/catalog/server.go:48` `NewGRPCServer`, `:58` `Serve` |
| Cài đặt các RPC | `backend/catalog/service.go` (`UpdateChapters` ở dòng 117) |
| Interceptor: xác thực token + log mỗi lời gọi | `backend/catalog/interceptors.go` |
| Client: kết nối, gắn token, ping health | `pkg/grpcclient/client.go` |
| Backend gọi Catalog có timeout, đổi lỗi | `backend/core/core.go:99` `manga()`, `:112` `catalogError()` |
| Token service khi backend gọi `UpdateChapters` | `backend/core/core.go:135` `serviceContext()` |
| Đổi mã lỗi gRPC sang HTTP status | `backend/httpserver/internal/httpx/rpc.go` `FailRPC` |
| CLI gọi gRPC trực tiếp | `frontend/cli/grpc.go` |

---

## 3. Luồng một request

### 3.1. Tìm kiếm manga (đọc)

```
Trình duyệt ── GET /api/manga?q=one ──► Gin handler (httpserver/manga/handler.go)
                                          │ httpx.RPCContext: timeout 5s, gắn claims nếu đã đăng nhập
                                          │ (token người dùng KHÔNG gửi sang Catalog)
                                          ▼
                                   catalog.SearchManga(ctx, req)   ← code sinh từ manga.proto
                                          │ protobuf nhị phân qua HTTP/2, :9092
                                          ▼
                     Catalog: unaryInterceptor → authenticate (đọc không cần token) → log
                                          ▼
                     mangaService.SearchManga → store.Search → SQLite catalog.db
                                          ▼
                     trả *pb.SearchMangaResponse ── backend đổi sang JSON ──► trình duyệt
```

### 3.2. Admin phát hành chương mới (ghi, cần token)

1. Admin gọi `POST /api/admin/manga/:id/release`.
2. `core.ReleaseChapter` (`backend/core/release.go`) gọi `GetManga` để lấy số chương hiện tại.
3. `serviceContext()` ký một JWT role `service` và gắn vào metadata `authorization: Bearer ...`. `WithToken` **thay** giá trị cũ chứ không thêm, nên Catalog chỉ thấy token service.
4. Gọi `UpdateChapters(total + 1)` với deadline `MANGAHUB_CATALOG_TIMEOUT` (mặc định 3 giây).
5. Catalog: interceptor thấy đây là method được bảo vệ, kiểm tra token; `RequireRole(service, admin)`; cập nhật SQLite trong transaction.
6. Backend lấy danh sách người theo dõi từ `mangahub.db`, rồi phát event `CHAPTER_RELEASED`. UDP, WebSocket chat và WebSocket notify nhận event này (xem `udp.vi.md`, `websocket.vi.md`).

### 3.3. Khi Catalog bị tắt

- `grpc.NewClient` **không chờ** Catalog sẵn sàng (`pkg/grpcclient/client.go:28`). Backend vẫn khởi động được.
- Lời gọi lúc Catalog tắt trả `Unavailable` hoặc `DeadlineExceeded` sau tối đa 3 giây.
- `catalogError` gộp chúng thành `Unavailable`, `FailRPC` trả **HTTP 503** "the catalog service is unavailable". Đăng nhập, chat vẫn chạy vì không cần Catalog.
- Catalog bật lại thì kết nối tự hồi phục, không cần khởi động lại backend.

### 3.4. Bảng đổi mã lỗi gRPC sang HTTP (`httpx/rpc.go`)

| gRPC | HTTP |
|---|---|
| `InvalidArgument`, `OutOfRange` | 400 |
| `Unauthenticated` | 401 |
| `PermissionDenied` | 403 |
| `NotFound` | 404 |
| `AlreadyExists` | 409 |
| `FailedPrecondition` | 422 |
| `Unavailable`, `DeadlineExceeded` | 503 |
| khác | 500 |

---

## 4. Vì sao giữa các service dùng gRPC, không dùng REST/JSON qua HTTP(S)

### 4.1. So sánh

| Tiêu chí | gRPC | REST + JSON |
|---|---|---|
| Hợp đồng API | File `.proto` bắt buộc, kiểu dữ liệu rõ | Thường chỉ là tài liệu; dễ lệch giữa hai bên |
| Code client | **Sinh tự động**, gọi như hàm Go | Tự viết `http.NewRequest`, tự parse JSON |
| Kiểm tra kiểu | Lúc biên dịch: sai tên trường là lỗi compile | Lúc chạy: sai tên trường thì âm thầm ra giá trị rỗng |
| Định dạng | Nhị phân, nhỏ, parse nhanh | Văn bản, to hơn, parse chậm hơn |
| Giao thức | HTTP/2, nhiều lời gọi trên một kết nối | Thường HTTP/1.1, một request một lúc trên mỗi kết nối |
| Timeout | Deadline truyền theo `context` sang server | Phải tự cấu hình |
| Mã lỗi | Bộ mã chuẩn (`NotFound`, `Unavailable`…) | Tự quy ước trên HTTP status |
| Streaming | Có sẵn (server, client, hai chiều) | Cần thêm WebSocket/SSE |
| Trình duyệt gọi trực tiếp | **Không** (cần gRPC-Web + proxy) | Có |
| Debug bằng tay | Cần `grpcurl` | `curl`, trình duyệt |

### 4.2. Lý do chọn trong project này

1. **Giao tiếp service với service là nội bộ**, không có trình duyệt ở giữa. Nhược điểm lớn nhất của gRPC (trình duyệt không gọi được) không ảnh hưởng.
2. **Hợp đồng chặt**: backend và Catalog dùng chung `manga.proto`. Đổi trường ở một bên mà quên bên kia thì code không biên dịch.
3. **Ít code hơn**: không phải viết lớp HTTP client, không tự parse JSON, không tự map lỗi.
4. **Deadline và mã lỗi chuẩn** giúp xử lý Catalog bị tắt gọn gàng (3 giây rồi 503).
5. **Có sẵn health check và reflection**: `grpc.health.v1` để kiểm tra Catalog còn sống, reflection để `grpcurl` liệt kê API khi demo.
6. **Yêu cầu của môn học** là có một phần dùng gRPC.

**Phía người dùng vẫn dùng REST/JSON** (web, CLI, TUI gọi `:8080`) vì trình duyệt không gọi gRPC trực tiếp được và JSON dễ debug.

### 4.3. Thế còn HTTPS (mã hoá)?

- Kết nối gRPC hiện tại **không mã hoá**: `insecure.NewCredentials()` ở `pkg/grpcclient/client.go:29`. HTTP `:8080` cũng là HTTP thường.
- Lý do: backend và Catalog chạy trên cùng máy hoặc cùng mạng nội bộ Docker. Thêm TLS phải tạo và quản lý chứng chỉ, không mang lại nhiều giá trị khi demo.
- Khi triển khai thật: bật **TLS** cho gRPC (`credentials.NewTLS`), tốt hơn nữa là **mTLS** (hai bên đều có chứng chỉ). Phía người dùng đặt reverse proxy (Nginx, Caddy) để có HTTPS.
- Tóm lại: "gRPC hay HTTPS" không phải hai lựa chọn loại trừ nhau. gRPC chạy được trên TLS, giống HTTP chạy trên TLS thành HTTPS.

---

## 5. Bảo mật trong gRPC

- Các RPC đọc (`SearchManga`, `GetManga`, `RelatedManga`) **mở**, không cần token, vì chỉ backend gọi.
- `UpdateChapters` nằm trong `protectedMethods` (`interceptors.go:14`), cần JWT hợp lệ trong metadata, role `service` hoặc `admin`.
- Backend và Catalog dùng **chung `MANGAHUB_JWT_SECRET`** để ký và kiểm tra.
- Catalog vẫn tự kiểm tra dữ liệu (`total_chapters` 0 đến 100000, không giảm, series đã hoàn thành không được đổi) chứ không tin hoàn toàn vào backend.

---

## 6. Câu hỏi thầy có thể hỏi

1. **gRPC là gì?**
   Framework RPC của Google. API mô tả bằng file `.proto`, code client/server được sinh tự động, dữ liệu mã hoá protobuf nhị phân, chạy trên HTTP/2.

2. **Protocol Buffers là gì?**
   Định dạng mã hoá dữ liệu nhị phân. Mỗi trường có số thứ tự (`string id = 1;`), khi truyền chỉ gửi số đó và giá trị, không gửi tên trường như JSON, nên nhỏ hơn.

3. **Project dùng gRPC ở đâu?**
   Gin backend gọi Catalog Service ở cổng 9092 qua `MangaService`. CLI cũng có lệnh `grpc` gọi thẳng Catalog để demo.

4. **Có những RPC nào?**
   `SearchManga`, `GetManga`, `RelatedManga`, `UpdateChapters`, cộng với health check chuẩn `grpc.health.v1`.

5. **Vì sao không dùng REST giữa hai service?**
   gRPC có hợp đồng chặt, code sinh tự động, kiểm tra kiểu lúc biên dịch, nhị phân nhanh hơn, deadline và mã lỗi chuẩn. Giữa hai service không có trình duyệt nên nhược điểm chính của gRPC không ảnh hưởng.

6. **Vì sao web không gọi gRPC trực tiếp?**
   Trình duyệt không cho JavaScript điều khiển HTTP/2 đủ sâu để chạy gRPC. Muốn thế phải dùng gRPC-Web cùng proxy. Nên web gọi REST/JSON, backend gọi gRPC giúp.

7. **gRPC có dùng HTTP không?**
   Có, HTTP/2. Mỗi RPC là một request HTTP/2 `POST /mangahub.v1.MangaService/SearchManga`.

8. **Kết nối gRPC có mã hoá không?**
   Không, đang dùng `insecure` vì chạy nội bộ. Khi triển khai thật cần bật TLS hoặc mTLS.

9. **Nếu Catalog tắt thì sao?**
   Backend vẫn chạy. Các chức năng cần manga trả HTTP 503 sau tối đa 3 giây. Đăng nhập, chat vẫn hoạt động. Catalog bật lại thì kết nối tự phục hồi.

10. **Deadline là gì? Project đặt bao nhiêu?**
    Thời điểm mà sau đó lời gọi bị huỷ. Mỗi lời gọi tới Catalog có deadline 3 giây (`MANGAHUB_CATALOG_TIMEOUT`), cả request HTTP tối đa 5 giây.

11. **Token truyền qua gRPC như thế nào?**
    Qua metadata (tương tự header HTTP) với khoá `authorization`, giá trị `Bearer <jwt>` (`grpcclient.WithToken`). Backend chỉ gửi token `service` khi gọi `UpdateChapters`; các lệnh đọc không gửi token, và token của người dùng không bao giờ được chuyển sang Catalog.

12. **Interceptor là gì?**
    Hàm chạy bao quanh mọi RPC, giống middleware của HTTP. Project dùng interceptor để kiểm tra token và ghi log tên method, mã kết quả, thời gian xử lý.

13. **Ai được gọi `UpdateChapters`?**
    Chỉ người có token role `service` hoặc `admin`. Backend tự ký token `service` khi admin phát hành chương.

14. **Reflection để làm gì?**
    Cho công cụ như `grpcurl` hỏi server có những service và method nào, để gọi thử mà không cần file `.proto`.

15. **Health check để làm gì?**
    Kiểm tra Catalog còn phục vụ không. Endpoint `/health` của backend gọi `catalog.Ping()` (`backend/httpserver/health.go:18`), và lệnh CLI `server status` cũng gọi nó (`frontend/cli/server_status.go:95`).

16. **Có dùng streaming không?**
    Không. Tất cả là unary (một request, một response). Thông báo thời gian thực dùng TCP, UDP và WebSocket.

17. **Auth và Library có dùng gRPC không?**
    Không. Chúng nằm trong process backend nên chỉ là lời gọi hàm Go bình thường, không có file `.proto`. gRPC chỉ dùng giữa backend và Catalog vì đó là hai process riêng. Dùng gRPC trong cùng một process chỉ thêm code mà không có lợi gì.

18. **Sửa `.proto` xong phải làm gì?**
    Chạy `make proto` để sinh lại code trong `gen/mangahubpb`, rồi sửa code server/client cho khớp.

19. **Thêm trường mới vào message có làm hỏng client cũ không?**
    Không, nếu dùng số trường mới và không đổi số cũ. Client cũ bỏ qua trường lạ. Đây là khả năng tương thích ngược của protobuf.

20. **Graceful shutdown của gRPC server làm gì?**
    Ngừng nhận lời gọi mới, chờ các lời gọi đang chạy xong tối đa 5 giây rồi mới dừng hẳn (`backend/catalog/server.go:58`).

21. **gRPC khác WebSocket ở đâu?**
    gRPC dùng cho service gọi service theo kiểu hỏi-đáp có kiểu dữ liệu chặt. WebSocket là kênh hai chiều lâu dài với trình duyệt, dùng cho chat và thông báo.
