# Hướng Dẫn Setup VPS & Vận Hành CI/CD Production (`ob_api`)

Tài liệu này hướng dẫn từng bước để hoàn tất cấu hình trên GitHub và VPS (`/var/deploy`) cho 3 workflows:
- [ci.yml](../../.github/workflows/ci.yml) — Tự động chạy `golangci-lint`, `go vet` và `go test -race` khi push/PR vào `main`.
- [deploy-production.yml](../../.github/workflows/deploy-production.yml) — Build image lên GitLab Container Registry và deploy lên VPS (`workflow_dispatch`).
- [rollback-production.yml](../../.github/workflows/rollback-production.yml) — Rollback nhanh về một `image_tag` trong quá khứ (`workflow_dispatch`).

---

## Bước 1: Cấu hình GitHub Repository (Secrets & Environment)

1. Vào GitHub repository `jerryc-nguyen/ob_api` → **Settings** → **Secrets and variables** → **Actions** → **New repository secret**, đảm bảo có đủ 5 secrets sau (giống `learn_api`):
   - `GITLAB_DEPLOY_TOKEN_USERNAME`: username của GitLab Deploy Token (có quyền `read_registry` + `write_registry`).
   - `GITLAB_DEPLOY_TOKEN`: giá trị token tương ứng.
   - `DEPLOY_VPS_IP`: IP của VPS production.
   - `DEPLOY_VPS_USER`: user SSH trên VPS (user có quyền chạy `docker` và ghi `/var/deploy/.env`).
   - `DEPLOY_SSH_KEY`: private key SSH tương ứng với public key đã đặt trong `~/.ssh/authorized_keys` trên VPS.

2. *(Tùy chọn — không bắt buộc)* **Environment `production`** (**Settings** → **Environments**):
   - Khi workflow chạy lần đầu, GitHub sẽ **tự động tạo** environment tên `production` (nhờ cấu hình `environment: production` trong workflow) để ghi lại lịch sử các lần deploy ở mục **Deployments** ngoài trang chủ repo.
   - Bật `Required reviewers` nếu bạn muốn workflow tạm dừng sau bước build Docker image và chờ người bấm **Approve and deploy** trước khi SSH lên VPS.

---

## Bước 2: Cấu hình trên VPS (`/var/deploy`)

SSH vào VPS và thực hiện các bước sau **trước lần chạy CI/CD đầu tiên**:

1. **Di chuyển vào thư mục deploy và backup file hiện tại**:
   ```bash
   cd /var/deploy
   [ -f docker-compose.yml ] && cp docker-compose.yml docker-compose.yml.bak
   [ -f .env ] && cp .env .env.bak
   ```

2. **Khởi tạo biến `API_IMAGE_TAG` trong `/var/deploy/.env`**:
   Đặt giá trị ban đầu (để `docker compose` không báo thiếu biến trước khi CI/CD chạy lần đầu):
   ```bash
   grep -q '^API_IMAGE_TAG=' .env 2>/dev/null || echo 'API_IMAGE_TAG=latest' >> .env
   ```

3. **Cấu hình `/var/deploy/docker-compose.yml`**:
   Đảm bảo `image:` của **cả hai service** `ob_api` và `ob_worker` dùng biến `${API_IMAGE_TAG}` và truyền `env_file` chứa `DATABASE_URL`, `JWT_SECRET`, `GOOGLE_CLIENT_ID`, v.v.:
   ```yaml
   services:
     ob_api:
       image: registry.gitlab.com/mkt-devops/web-deployments/ob-api:${API_IMAGE_TAG}
       container_name: ob_api
       env_file: /var/deploy/ob_api.env
       ports:
         - "127.0.0.1:8080:8080"
       restart: unless-stopped

     ob_worker:
       image: registry.gitlab.com/mkt-devops/web-deployments/ob-api:${API_IMAGE_TAG}
       container_name: ob_worker
       command: ["./worker"]
       env_file: /var/deploy/ob_api.env
       restart: unless-stopped
   ```

4. **Kiểm tra cấu hình Docker Compose**:
   ```bash
   docker compose config | grep -A3 -E 'ob_api:|ob_worker:'
   ```
   Xác nhận `image:` đã resolve đúng thành `registry.gitlab.com/mkt-devops/web-deployments/ob-api:...` (không bị rỗng).

---

## Bước 3: Kích hoạt & Test Deploy lần đầu

1. Đảm bảo các file trong `.github/workflows/` đã được merge/push lên nhánh muốn deploy (ví dụ `main`).
2. Vào tab **Actions** → chọn **Deploy OB API to Production** → **Run workflow** → chọn nhánh → **Run workflow**:
   - Job `Build and Push Image` sẽ build image với tag dạng `ob-api-prod-YYYYMMDD-xxxxxxx` và push lên `registry.gitlab.com/mkt-devops/web-deployments/ob-api`.
   - Job `Deploy to VPS` sẽ pull image, chạy SQL migrations (`./goose`) + River migrations (`./migrate up`), cập nhật `API_IMAGE_TAG` trong `/var/deploy/.env`, và khởi động lại `ob_api` + `ob_worker`.
3. **Kiểm tra lại trên VPS sau khi workflow báo xanh**:
   ```bash
   cd /var/deploy
   grep '^API_IMAGE_TAG=' .env
   docker compose ps ob_api ob_worker
   docker compose logs --tail=50 ob_api
   docker compose logs --tail=50 ob_worker
   ```

---

## Bước 4: Quy trình Rollback về version cũ

Khi bản deploy mới gặp lỗi và cần quay lại bản trước đó:

1. Vào tab **Actions** → **Deploy OB API to Production** → lọc các run **Success**.
2. Mở run của phiên bản muốn quay lại → xem mục **Summary**, copy giá trị **Image Tag** (ví dụ: `ob-api-prod-20261222-e3b3ca7`).
3. Chọn workflow **Rollback OB API Production** → bấm **Run workflow**:
   - `image_tag`: dán tag vừa copy.
   - `run_migrations`: để mặc định **`false`** (chỉ bật `true` nếu chắc chắn cần chạy lại migrate).
4. Bấm **Run workflow**.
5. Kiểm tra lại service trên VPS:
   ```bash
   cd /var/deploy
   grep '^API_IMAGE_TAG=' .env
   docker compose ps ob_api ob_worker
   ```

---

## Troubleshooting nhanh

- **`API_IMAGE_TAG` chưa được set khi chạy `docker compose`**: kiểm tra `/var/deploy/.env` đã có dòng `API_IMAGE_TAG=...` chưa.
- **Lỗi migration (`goose` hoặc `./migrate up`) khi deploy**: workflow sẽ dừng ngay trước bước sửa `/var/deploy/.env`, nên container cũ trên VPS vẫn giữ nguyên. Kiểm tra log lỗi migration, fix code rồi deploy lại.
- **Lỗi `manifest unknown` khi rollback**: `image_tag` nhập bị sai chính tả hoặc tag đó chưa từng được push lên `registry.gitlab.com/mkt-devops/web-deployments/ob-api`. Kiểm tra lại **Job Summary** của run thành công trên GitHub Actions.
