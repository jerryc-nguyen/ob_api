# `devlog` — Rails-style HTTP + SQL Development Logger cho Go (Gin + pgx/v5)

> **Mục tiêu:** Tài liệu giải thích ý tưởng, kiến trúc, luồng dữ liệu (data flow), các Go idioms cốt lõi, và lộ trình bài tập tăng dần để người mới học Go hiểu và tự phát triển thêm cho module `pkg/devlog`.

---

## 1. Ý tưởng & Bài toán (Why `devlog`?)

Trong Ruby on Rails, mọi request ở môi trường `development` đều in ra 1 block log rất dễ đọc:
```text
Started POST "/api/v1/auth/dev_login" for ::1 at 2026-12-21 12:50:12 +0700
  Parameters: {"email":"e2e@example.com","token":"[FILTERED]"}
  User Load (1.2ms)  SELECT id, email FROM users WHERE LOWER(email) = LOWER($1)  args=[e2e@example.com]
  ↳ internal/modules/auth/service/dev_login.go:42:in 'service.(*Service).DevLogin'
Completed 200 OK in 6.4ms
```

Trong Go, **HTTP Router (`gin`)** và **Database Driver (`pgx/v5`)** là 2 thư viện độc lập. Thay vì cài một ORM nặng chỉ để có log SQL, `devlog` đóng vai trò **cầu nối siêu nhẹ** gắn vào 2 điểm mở rộng có sẵn của Go:
1. **Gin Middleware** (`gin.HandlerFunc`) → bắt đầu & kết thúc HTTP request + query/body params.
2. **`pgx.QueryTracer`** → hook chính chủ của `pgx/v5`, tự động bắt **100% SQL queries** từ `sqlc`, `River`, hay `pgx` thuần.

### Tại sao đặt ở `pkg/devlog` thay vì `internal/`?
- Trong Go, mọi thứ trong `internal/` bị compiler **cấm** import từ bên ngoài repo.
- Đặt ở `pkg/devlog` và **tuyệt đối không import `ob_v2/api/internal/...`** giúp package này độc lập 100%, sẵn sàng copy sang project mới hoặc tách thành Go module riêng (`go get github.com/<you>/devlog`).

---

## 2. Kiến trúc & Cấu trúc File

```text
pkg/devlog/
├── devlog.go       # Core Logger, Config, io.MultiWriter (stdout + file), sync.Mutex, ANSI colors
├── gin.go          # HTTP middleware: Started, Parameters (redact + restore body), Completed
├── pgx.go          # pgx.QueryTracer: Model Load/Count/Create/Update/Destroy + ↳ caller file:line:in 'fn'
├── devlog_test.go  # Unit tests dùng bytes.Buffer & httptest (không cần DB thật)
└── README.md       # Tài liệu này
```

### Các Go Idioms quan trọng được dùng trong `devlog`
1. **`io.MultiWriter(os.Stdout, file)` (`devlog.go`):**
   - Trong Go, `io.Writer` là interface đơn giản (`Write(p []byte) (n int, err error)`). Nhờ `io.MultiWriter`, 1 lệnh `fmt.Fprintf` tự động ghi đồng thời ra màn hình terminal và file `log/development.log`.
2. **`sync.Mutex` (`devlog.go`):**
   - Go phục vụ mỗi HTTP request trên 1 goroutine riêng. Nếu 2 request ghi log cùng lúc, các dòng chữ sẽ bị trộn lẫn. `l.mu.Lock()` đảm bảo mỗi dòng log được ghi trọn vẹn (thread-safe, vượt qua `go test -race`).
3. **Đọc & Khôi phục `Request.Body` (`gin.go`):**
   - `c.Request.Body` là một `io.ReadCloser` chỉ đọc được **1 lần**. Nếu middleware đọc body để log rồi không trả lại, handler phía sau gọi `c.ShouldBindJSON` sẽ nhận được `EOF` (body rỗng)!
   - Giải pháp chuẩn Go: đọc tối đa 8KB qua `io.LimitReader`, rồi gán lại `c.Request.Body = io.NopCloser(bytes.NewBuffer(raw))`.
4. **`context.Context` & `runtime.Callers` trong `pgx.go`:**
   - `TraceQueryStart` dùng `runtime.Callers` + `runtime.CallersFrames` bỏ qua các frame trung gian (`pkg/devlog`, `pgx`, `store/gen`, `runtime.`) để lấy đúng dòng gọi trong `service/` (`file:line:in 'pkg.Method'`), rồi truyền `queryTrace{start, sql, args, caller}` qua `context.WithValue`.
   - Khi query chạy xong, `TraceQueryEnd` tính `time.Since(tr.start)`, phân loại SQL thành `Model Load/Count/Create/Update/Destroy`, in màu ANSI (tô đỏ nếu lỗi hoặc `>= SlowQueryLimit`), và in dòng `  ↳ ...` ngay bên dưới.

---

## 3. Data Flow (Luồng dữ liệu 1 Request)

```mermaid
sequenceDiagram
    autonumber
    participant Client as Client / Frontend
    participant Gin as devlog.GinMiddleware()
    participant Handler as Handler -> Service -> sqlc
    participant Pgx as devlog.PgxTracer
    participant Out as io.MultiWriter (stdout + development.log)

    Client->>Gin: POST /api/v1/my_books {"name":"Go","token":"abc"}
    Gin->>Gin: Đọc Body (max 8KB) & restore io.NopCloser
    Gin->>Gin: Che key nhạy cảm (token -> "[FILTERED]")
    Gin->>Out: Started POST "/api/v1/my_books" ... + Parameters
    Gin->>Handler: c.Next()
    Handler->>Pgx: TraceQueryStart(ctx, SQL, Args)
    Pgx-->>Handler: ctx (gắn start time + caller file:line:in 'fn')
    Note over Handler: Postgres thực thi SQL
    Handler->>Pgx: TraceQueryEnd(ctx, Err)
    Pgx->>Out: Book Create (1.4ms) INSERT INTO books ... + ↳ service/...:in '...'
    Handler-->>Gin: Trả về response
    Gin->>Out: Completed 201 Created in 11.2ms
    Gin-->>Client: HTTP 201 JSON
```

---

## 4. Cách tích hợp (Plug & Play)

```go
dl, closeLog := devlog.New(devlog.Config{
    LogFilePath:    "log/development.log",
    SlowQueryLimit: 100 * time.Millisecond,
    RedactKeys:     []string{"token", "access_token", "id_token", "password", "secret"},
    SkipPaths:      []string{"/up"},
})
defer closeLog()

// 1. Gắn vào pgxpool (bật khi LOG_LEVEL=debug; trên prod ghi STDOUT với NoColor: true)
poolCfg.ConnConfig.Tracer = dl.PgxTracer()

// 2. Gắn vào Gin
r := gin.New()
r.Use(dl.GinMiddleware())
```

---

## 5. Lộ trình Luyện tập Tăng dần (Dành cho người mới học Go)

Hãy làm lần lượt 4 level dưới đây. Mỗi level đều làm theo chu trình **Viết test trước (RED) → Code tối thiểu để pass (GREEN) → `go test -race ./pkg/devlog/...`**.

### Level 1 — Cơ bản: Context & Formatting
- **Bài tập:** Bổ sung `RequestID` (đọc từ `X-Request-ID` header hoặc `ctx`) vào dòng `Completed ...` và `SQL (...)`, ví dụ: `[req=abc123] SQL (1.2ms) ...`.
- **Kỹ năng Go luyện được:** `context.WithValue`, `context.Value`, type assertion an toàn (`v, ok := ...`).

### Level 2 — Trung bình: Slice, Map & Recursive Redaction
- **Bài tập 1:** Hiện tại `redactMap` mới che các key nằm trong object (`map[string]any`). Hãy mở rộng để che cả key nhạy cảm nằm bên trong **JSON array** (`[]any`, ví dụ `{"users":[{"token":"123"}]}`).
- **Bài tập 2:** Hỗ trợ parse & log params khi client gửi `Content-Type: application/x-www-form-urlencoded` (ngoài `application/json`).
- **Kỹ năng Go luyện được:** Đệ quy trên `any` (`switch v := val.(type)`), `net/url.ParseQuery`.

### Level 3 — Khá: Batch Tracer, File Rotation & Benchmark
- **Bài tập 1:** Implement thêm interface `pgx.BatchTracer` (`TraceBatchStart`, `TraceBatchQuery`, `TraceBatchEnd`) trên `PgxTracer` để log cả các batch query (như trong `cmd/backfill`).
- **Bài tập 2:** Tích hợp `gopkg.in/natefinch/lumberjack.v2` vào `Config` (`MaxSizeMB`, `MaxBackups`) để file `log/development.log` tự xoay vòng không bị phình to.
- **Bài tập 3:** Viết benchmark `BenchmarkGinMiddleware(b *testing.B)` để đo overhead cấp phát bộ nhớ (`go test -bench=. -benchmem ./pkg/devlog/...`).

### Level 4 — Nâng cao: Tách thành Go Module độc lập
- **Bài tập:** Tách `pkg/devlog` ra một GitHub repository riêng (`github.com/<your-name>/devlog`) với `go.mod` độc lập, GitHub Actions chạy `go test -race ./...`, và tag `v0.1.0` để các project Go khác chỉ cần chạy:
  ```bash
  go get github.com/<your-name>/devlog@v0.1.0
  ```
