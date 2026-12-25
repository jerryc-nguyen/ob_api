# Technical Debt: Media / Avatar URL Resolution Bị Rải Rác & Không Nhất Quán

- **Ngày ghi nhận:** 2026-12-25
- **Phạm vi:** `ob_api` (`internal/app/api.go`, `internal/modules/*`, `internal/backfill/*`)
- **Trạng thái:** Đã khắc phục phần `avatar_url` (`be6ee61`, `dc8e7f2`); còn nợ kiến trúc dài hạn cần chuẩn hoá cho các media URL khác.

---

## 1. Triệu chứng

- Một số response API (như `comments` và `chat`) trả về `avatar_url` dạng relative path (`uploads/avatars/...` hoặc trước đó là `uploads/attachments/...`) thay vì URL đầy đủ có CDN host (`PHOTO_HOST`).
- Khi frontend (`ob_web`) đang ở route `http://localhost:3000/users/<slug>` và render `<img src="uploads/...">`, trình duyệt tự ghép theo đường dẫn hiện tại thành `http://localhost:3000/users/uploads/...` → lỗi **404**.
- Trong khi đó, các endpoint khác (`auth/profile`, `books/library`, `search`, `reviews`) lại trả về URL đầy đủ (`https://obook-assets.sgp1.cdn.digitaloceanspaces.com/...`), tạo ra hành vi không nhất quán giữa các màn hình.

---

## 2. Nguyên nhân gây rải rác và không nhất quán

### 2.1. Resolve URL bị đẩy xuống từng handler/DTO thay vì gom tại nguồn đọc chung
- Trong DB, cột `users.avatar_url` (cũng như `books.cover_image_url`, `photos.file_path`) lưu **relative path** để không hardcode domain CDN trong database, cho phép đổi host linh hoạt qua `PHOTO_HOST`.
- Tuy nhiên, khi triển khai `photo-migration`, thay vì resolve ngay tại lớp đọc công khai của module sở hữu entity (ví dụ `auth.PublicUserReader`), hệ thống lại áp dụng cách **tiêm `PhotoHost` qua `SetPhotoHost(...)` vào từng module tiêu thụ** (`auth`, `books`, `tags`, `reviews`, `search`) rồi gọi lặp lại `mediakit.ResolveURL(photoHost, ...)` ở từng file `handler/dto.go`.
- Kết quả là cùng một field `users.avatar_url`, mọi module đọc user đều phải tự nhớ resolve lại.

### 2.2. Wiring `PhotoHost` thủ công trong `internal/app/api.go` dễ bị sót
- Mỗi module phải tự khai báo thêm `PhotoHost string` trong `Deps`, thêm hàm `SetPhotoHost`, và phải được truyền `PhotoHost: cfg.PhotoHost` trong `internal/app/api.go`.
- Khi các module được phát triển độc lập hoặc song song, `comments` và `chat` không được bổ sung `PhotoHost` trong `api.go`. Vì `auth.PublicUserReader` trước đó trả về `u.AvatarUrl` thô, hai module này lọt nguyên relative path ra JSON/SSE response mà không hề gây lỗi biên dịch.

### 2.3. Query chéo bảng vượt qua boundary của module sở hữu (`auth`)
- Trong module `chat`, `SearchUsers` (`internal/modules/chat/store/queries/users.sql`) query trực tiếp bảng `users` thay vì đi qua `contracts.UserReader` / `contracts.UserMentionReader` của `auth`.
- Do đó, ngay cả khi đã resolve tập trung trong `auth.PublicUserReader`, những chỗ query trực tiếp bảng `users` hoặc bảng có cột media riêng (`conversations.avatar_url`) vẫn có nguy cơ trả về relative path nếu không gắn `mediakit.ResolveURL`.

### 2.4. Sự phân mảnh tương tự ở lớp backfill đường dẫn legacy
- Legacy Rails (`obook-web`) dùng nhiều CarrierWave uploader với `store_dir` khác nhau:
  - `Shoppe::AttachmentUploader` (`Shoppe::Product`) → `uploads/attachments/<id>/<file>`
  - `AvatarUploader` (`User` / `Avatar`) → `uploads/avatars/<id>/<file>`
  - `WallCoverUploader` (`User` / `WallCoverImage`) → `uploads/wall_covers/<id>/<file>`
  - `PhotoUploader` (`User` / `CoverImage`, `Post` / `CoverImage`, `Post` / `Photo`) → `uploads/photos/<id>/<file>`
- Hàm `BuildAttachmentPaths` ban đầu trong `internal/backfill/photo_mapper.go` hardcode chung một prefix `uploads/attachments/` cho tất cả các loại, khiến đường dẫn lưu trong `photos` và `users.avatar_url` không khớp với file thật trên DigitalOcean Spaces.

---

## 3. Đã xử lý (2026-12-25)

1. **`be6ee61`** — Sửa `BuildAttachmentPaths` trong `internal/backfill/photo_mapper.go` để map `user/avatar` sang `uploads/avatars/<id>/<file>`, đồng thời cập nhật dữ liệu `photos` & `users.avatar_url` ở DB local (chưa đụng `wall_covers`).
2. **`dc8e7f2`** —
   - Resolve `AvatarURL` tập trung ngay trong `auth.PublicUserReader.toUserSummary` (nhận `deps.PhotoHost` trong `auth.New`).
   - Bổ sung `PhotoHost` + `mediakit.ResolveURL` cho đầy đủ các endpoint/DTO/SSE của `comments` và `chat`, và wire trong `internal/app/api.go`.
   - Thêm unit tests xác nhận resolve relative path cho `comments/handler` và `chat/service`.

---

## 4. Nợ kỹ thuật còn lại & Đề xuất dài hạn

- **Áp dụng nguyên tắc "resolve tại PublicReader / owner module" cho các entity media khác:**
  - Kiểm tra và chuẩn hoá tương tự cho `books.PublicReader` (`CoverImageURL`), `photos.PublicReader` (`URL`, `ThumbURL`), và `tags` (`BannerURL`, `CoverImageURL`) để tránh lặp lại việc truyền `PhotoHost` rải rác sang mọi consumer module.
- **Loại bỏ query trực tiếp bảng `users` trong `chat`:**
  - Chuyển `chat.Service.SearchUsers` sang dùng `contracts.UserMentionReader` (hoặc method mở rộng của `auth.PublicUserReader`) thay vì giữ query SQL riêng trên bảng `users` tại `internal/modules/chat/store/queries/users.sql`.
- **Kiểm tra lại các loại ảnh legacy khác ngoài `user/avatar`:**
  - `User` `WallCoverImage` (`uploads/wall_covers/...`), `User` `CoverImage` và `Post` `CoverImage`/`Photo` (`uploads/photos/...`) hiện vẫn đang dùng prefix `uploads/attachments/` trong `BuildAttachmentPaths`; cần đối chiếu thực tế trên CDN và sửa nếu hiển thị ở UI.
- **Guardrail bằng test tích hợp:**
  - Bổ sung test (hoặc helper assertion dùng chung trong `internal/app/api_integration_test.go`) kiểm tra các field `*_url` (`avatar_url`, `cover_image_url`, `banner_url`, `thumb_url`) trả ra từ API không bao giờ bắt đầu bằng relative path `uploads/`.
