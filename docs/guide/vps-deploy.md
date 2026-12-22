# Hướng dẫn Deploy `ob_v2/api` lên VPS (Docker)

Tài liệu này hướng dẫn build và chạy service `api` (HTTP server), `worker` (River background jobs) và database migrations trên VPS bằng [Dockerfile](../../Dockerfile).

---

## 1. Yêu cầu trên VPS

- **Docker** (và Docker Compose nếu dùng compose).
- **PostgreSQL** (đã tạo sẵn database, ví dụ `ob_v2_prod`).
- **Reverse Proxy hỗ trợ HTTPS** (Nginx hoặc Caddy) trỏ vào cổng `8080` của container `api` (bắt buộc nếu frontend trên Vercel gọi API qua HTTPS).
- **Goose CLI** (nếu chạy SQL migrations từ host) hoặc chạy trực tiếp từ container/CI.

---

## 2. Chuẩn bị file môi trường (`prod.env`)

Tạo file `/opt/ob_v2/prod.env` trên VPS (không commit file này lên Git):

```env
APP_ENV=production
LOG_LEVEL=info
HTTP_ADDR=:8080

DATABASE_URL=postgresql://<DB_USER>:<DB_PASSWORD>@<DB_HOST>:5432/<DB_NAME>?sslmode=require
JWT_SECRET=<RANDOM_LONG_SECRET>
JWT_TTL=720h

CORS_ALLOWED_ORIGINS=https://<YOUR_VERCEL_DOMAIN>
SWAGGER_ENABLED=false

GOOGLE_CLIENT_ID=<YOUR_GOOGLE_CLIENT_ID>
FACEBOOK_APP_ID=<YOUR_FACEBOOK_APP_ID>
FACEBOOK_APP_SECRET=<YOUR_FACEBOOK_APP_SECRET>
```

> [!IMPORTANT]
> - `DATABASE_URL`, `JWT_SECRET`, và `GOOGLE_CLIENT_ID` là **bắt buộc**; thiếu một trong 3 biến này service sẽ không khởi động.
> - `CORS_ALLOWED_ORIGINS` phải khớp chính xác origin HTTPS của frontend (ví dụ domain Vercel), không để dấu `/` ở cuối.

---

## 3. Build Docker Image

Tại thư mục `api` trên VPS (hoặc build từ CI rồi push lên registry):

```bash
cd /path/to/ob_v2/api
docker build -t ob-v2-api:latest .
```

Image đã bao gồm sẵn:
- 3 binary: `./api`, `./worker`, `./migrate`
- Thư mục `config/` (`settings.yml`, `settings/production.yml`)
- Thư mục `migrations/`

---

## 4. Chạy Database Migrations (lần đầu hoặc khi có migration mới)

1. **Chạy SQL migrations (schema chính) bằng `goose`:**
   ```bash
   goose -dir /path/to/ob_v2/api/migrations postgres "$DATABASE_URL" up
   ```

2. **Chạy River migrations (bảng queue cho `worker`):**
   ```bash
   docker run --rm --env-file /opt/ob_v2/prod.env ob-v2-api:latest ./migrate up
   ```

---

## 5. Khởi chạy `api` và `worker`

### Cách A: Chạy bằng `docker run`

```bash
# 1. HTTP API server (bind localhost để Reverse Proxy đứng trước)
docker run -d --name ob-v2-api \
  -p 127.0.0.1:8080:8080 \
  --env-file /opt/ob_v2/prod.env \
  --restart unless-stopped \
  ob-v2-api:latest

# 2. River background worker
docker run -d --name ob-v2-worker \
  --env-file /opt/ob_v2/prod.env \
  --restart unless-stopped \
  ob-v2-api:latest ./worker
```

### Cách B: Chạy bằng `docker-compose.yml`

Tạo `/opt/ob_v2/docker-compose.yml`:

```yaml
services:
  api:
    image: ob-v2-api:latest
    container_name: ob-v2-api
    env_file: /opt/ob_v2/prod.env
    ports:
      - "127.0.0.1:8080:8080"
    restart: unless-stopped

  worker:
    image: ob-v2-api:latest
    container_name: ob-v2-worker
    command: ["./worker"]
    env_file: /opt/ob_v2/prod.env
    restart: unless-stopped
```

Khởi động:

```bash
docker compose -f /opt/ob_v2/docker-compose.yml up -d
```

---

## 6. Cấu hình Reverse Proxy HTTPS (Caddy ví dụ)

Ví dụ với Caddy (`/etc/caddy/Caddyfile`):

```caddy
api.yourdomain.com {
    reverse_proxy 127.0.0.1:8080
}
```

Reload Caddy:

```bash
sudo systemctl reload caddy
```

---

## 7. Kiểm tra sau khi deploy

```bash
# Kiểm tra container đang chạy
docker ps

# Kiểm tra log
docker logs --tail 50 ob-v2-api
docker logs --tail 50 ob-v2-worker

# Kiểm tra API phản hồi qua HTTPS
curl -i https://api.yourdomain.com/health
```

---

## 8. Quy trình cập nhật phiên bản mới

```bash
cd /path/to/ob_v2/api
git pull
docker build -t ob-v2-api:latest .

# Chạy migration nếu có file mới
goose -dir migrations postgres "$DATABASE_URL" up
docker run --rm --env-file /opt/ob_v2/prod.env ob-v2-api:latest ./migrate up

# Khởi động lại service
docker compose -f /opt/ob_v2/docker-compose.yml up -d --force-recreate
```
