# Debug Logging Guide (`LOG_LEVEL` & `pkg/devlog`)

Hướng dẫn bật/tắt log HTTP + SQL (`Model Load/Count/Create/Update/Destroy`) trên môi trường `development` và `production` thông qua biến môi trường `LOG_LEVEL` (tương tự `RAILS_LOG_LEVEL` của Ruby on Rails).

---

## 1. Bảng hành vi theo `APP_ENV` & `LOG_LEVEL`

| `APP_ENV` | `LOG_LEVEL` (mặc định nếu không set) | Hành vi Logging |
|---|---|---|
| `development` / `test` | `debug` | Bật `pkg/devlog`: log `Started`, `Parameters` (đã che secret), SQL (`Model Load/Count`) có màu ANSI, ghi đồng thời ra `stdout` và `api/log/development.log`. |
| `staging` / `production` | `info` | **Tắt** `pkg/devlog` & SQL tracing. Chỉ log `slog` JSON ở mức `INFO` (1 dòng summary gọn/request) ra `STDOUT`. |
| `staging` / `production` | `debug` *(set tạm khi debug)* | Bật `pkg/devlog` ra **`STDOUT` thuần** (`NoColor: true`, không ghi file local), tự che các key nhạy cảm (`token`, `access_token`, `id_token`, `password`, `secret`). |

---

## 2. Cách bật Debug trên Production rồi tắt

### Bước 1: Bật `LOG_LEVEL=debug`
Set biến môi trường trên container/server và restart `cmd/api`:
```bash
LOG_LEVEL=debug
```
Khi bật, mọi request sẽ in đầy đủ luồng HTTP + SQL ra `STDOUT` để bạn kiểm tra qua `docker logs` / `kubectl logs` / CloudWatch:
```text
Started GET "/api/v1/books?filter=recent&page=1" for 10.0.0.1 at 2026-12-21 15:01:17 +0700
  Parameters: {"filter":"recent","page":"1"}
  Book Count (14.2ms)  SELECT COUNT(*) FROM books
  Book Load (2.3ms)  SELECT id, slug, ... FROM books ORDER BY created_at DESC LIMIT $1 OFFSET $2  args=[12 0]
Completed 200 OK in 19.2ms
```

### Bước 2: Tắt ngay sau khi debug xong
Đổi lại về `info` (hoặc xóa biến `LOG_LEVEL`) và restart `cmd/api`:
```bash
LOG_LEVEL=info
```

> **Lưu ý hiệu năng:** Không để `LOG_LEVEL=debug` chạy lâu dài trên `production` vì ghi đồng bộ toàn bộ câu SQL và `args` ở traffic cao sẽ tăng CPU/RAM và latency.

---

## 3. Các field nhạy cảm tự động được che (`[FILTERED]`)

Khi `LOG_LEVEL=debug`, middleware tự động thay thế giá trị của các key sau trong query params và JSON body bằng `"[FILTERED]"`:
- `token`
- `access_token`
- `id_token`
- `password`
- `secret`

Cấu hình chi tiết xem tại [cmd/api/main.go](../../cmd/api/main.go) và tài liệu module [pkg/devlog/README.md](../../pkg/devlog/README.md).
