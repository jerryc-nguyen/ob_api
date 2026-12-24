# Thiết kế lại Bộ sưu tập & Kệ sách (Tag-Based Collections & Facebook-Style Bookmark UI)

**Ngày:** 2026-12-24  
**Phạm vi:** `ob_api` (Backend Go/PostgreSQL) & `ob_web` (Frontend Next.js/React)  
**Trạng thái:** Draft — Chờ duyệt

---

## 1. Bối cảnh & Mục tiêu

### Vấn đề hiện tại
- Khi tạo mỗi user mới, hệ thống tạo sẵn 4 bản ghi mặc định trong bảng `collections` (ví dụ: *Sách muốn đọc*, *Đang đọc*, *Đã đọc*, *Yêu thích*).
- Số lượng bản ghi tăng tuyến tính `4 × users`, nhiều user không bao giờ sử dụng, gây dư thừa và trùng lặp tên/slug giữa các user.
- UI chọn kệ hiện tại ([ShelfSelector.tsx](file:///Users/nhan/learning/ob_v2/ob_web/src/app/_domains/collections/components/ShelfSelector.tsx)) chỉ là một dropdown đơn giản, không hiển thị trạng thái sách đã lưu ở những kệ nào, không cho tạo bộ sưu tập mới trực tiếp, và không hỗ trợ chọn quyền riêng tư.

### Mục tiêu thiết kế mới
1. **Database (`ob_api`):** Thống nhất hoàn toàn sang mô hình 3 bảng lấy cảm hứng từ `acts-as-taggable-on`: `tags` (dùng chung toàn hệ thống) + `user_tags` (Many-to-Many User ↔ Tag, tạo **lazy**) + `taggings` (polymorphic gắn tag vào sách/review/photo).
2. **Xóa bỏ phình dữ liệu khi đăng ký:** Chỉ seed **2 kệ mặc định dùng chung** (`Đã đọc`, `Yêu thích`) trong bảng `tags`. User mới có **0 dòng** trong `user_tags` cho đến khi họ thực sự lưu sách hoặc tạo bộ sưu tập mới.
3. **API & URL sạch:** Backend dùng nhóm route ngắn gọn **`/api/v1/tags`** (mở rộng tự nhiên sang `shelf`, `collection`, `hashtag`, `vote`), còn trình duyệt dùng URL thân thiện **`/shelf/:slug`** (giữ redirect từ `/collections/:slug` sang `/shelf/:slug`).
4. **UI/UX (`ob_web`):** Thiết kế lại nút `Lưu sách` theo trải nghiệm **Lưu (Bookmark) của Facebook**: mở modal 2 màn hình — danh sách chọn nhiều tag (2 kệ mặc định đầu tiên + bộ sưu tập cá nhân + nút `+ Bộ sưu tập mới`) và form tạo mới gọn nhẹ kèm chọn quyền riêng tư (`Công khai` mặc định / `Chỉ mình tôi`).

---

## 2. Thiết kế Database & Chiến lược Migration (`ob_api`)

### 2.1. Schema 3 bảng cốt lõi

#### Bảng `tags` *(Từ điển tag dùng chung toàn hệ thống)*
```sql
CREATE TABLE tags (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL,
    slug TEXT NOT NULL,
    tag_type TEXT NOT NULL DEFAULT 'collection'
        CHECK (tag_type IN ('shelf', 'collection', 'hashtag', 'vote', 'obook_data')),
    is_default BOOLEAN NOT NULL DEFAULT false,
    taggings_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_tags_slug_type UNIQUE (slug, tag_type)
);

CREATE INDEX idx_tags_default ON tags (id) WHERE is_default = true;
CREATE INDEX idx_tags_type_count ON tags (tag_type, taggings_count DESC);
```
- **Dữ liệu seed mặc định (chỉ 2 dòng duy nhất):**
  - `('Đã đọc', 'da-doc', 'shelf', true)`
  - `('Yêu thích', 'yeu-thich', 'shelf', true)`
- **Chia sẻ giữa nhiều user:** Chuẩn hóa tên (trim, lowercase, bỏ dấu tiếng Việt, rút gọn khoảng trắng) để tạo `slug` sạch không gắn hậu tố ngẫu nhiên. Nhiều user cùng tạo *"System design"* sẽ tái sử dụng cùng 1 dòng `tags` với `slug = 'system-design'`, `tag_type = 'collection'`.

#### Bảng `user_tags` *(Quan hệ Many-to-Many `users` ↔ `tags`, khởi tạo lazy)*
```sql
CREATE TABLE user_tags (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tag_id BIGINT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    visibility TEXT NOT NULL DEFAULT 'public'
        CHECK (visibility IN ('public', 'private')),
    description TEXT NOT NULL DEFAULT '',
    banner_url TEXT NOT NULL DEFAULT '',
    cover_image_url TEXT NOT NULL DEFAULT '',
    books_count INTEGER NOT NULL DEFAULT 0,
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_user_tags_user_tag UNIQUE (user_id, tag_id)
);

CREATE INDEX idx_user_tags_user_recent ON user_tags (user_id, last_used_at DESC);
CREATE INDEX idx_user_tags_public_feed ON user_tags (created_at DESC)
    WHERE visibility = 'public' AND books_count > 0;
```
- **Lazy creation:** Chỉ tạo bản ghi khi user lần đầu lưu sách vào kệ mặc định hoặc bấm `+ Bộ sưu tập mới`.
- **`cover_image_url`:** Cache ảnh bìa của cuốn sách được thêm gần nhất vào `user_tag` để hiển thị thumbnail vuông `48×48` trong modal `Lưu sách` mà không phát sinh N+1 query.
- **`last_used_at`:** Cập nhật mỗi khi user thêm sách hoặc vừa tạo mới, dùng để sắp xếp các bộ sưu tập hay dùng lên trên trong modal.

#### Bảng `taggings` *(Polymorphic kiểu `acts-as-taggable-on`)*
```sql
CREATE TABLE taggings (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tag_id BIGINT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    user_tag_id BIGINT REFERENCES user_tags(id) ON DELETE CASCADE,
    taggable_type TEXT NOT NULL DEFAULT 'book'
        CHECK (taggable_type IN ('book', 'review', 'photo')),
    taggable_id BIGINT NOT NULL,
    tagger_id BIGINT REFERENCES users(id) ON DELETE CASCADE,
    context TEXT NOT NULL DEFAULT 'collection'
        CHECK (context IN ('shelf', 'collection', 'hashtag', 'vote', 'obook_data')),
    sort_value_1 INTEGER NOT NULL DEFAULT 0,
    sort_value_2 INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_taggings_entry UNIQUE NULLS NOT DISTINCT
        (tag_id, taggable_type, taggable_id, tagger_id, context)
);

CREATE INDEX idx_taggings_user_tag_sort ON taggings (user_tag_id, sort_value_1 DESC, id DESC);
CREATE INDEX idx_taggings_taggable ON taggings (taggable_type, taggable_id);
CREATE INDEX idx_taggings_tagger_item ON taggings (tagger_id, taggable_type, taggable_id);
```
- **`sort_value_1`, `sort_value_2`:** Cột sắp xếp tổng quát theo ngữ cảnh thay vì cố định `votes_count`:
  - Với `context IN ('collection', 'vote')`: `sort_value_1` lưu số lượng vote của cuốn sách trong bộ sưu tập (mapping ra field `votes_count` ở DTO để tương thích `VoteButton`).
  - Với `context = 'shelf'` hoặc `'hashtag'`: sẵn sàng dùng cho thứ tự thủ công / điểm ưu tiên về sau.
- **`idx_taggings_tagger_item`:** Giúp endpoint modal `Lưu sách` kiểm tra tức thì danh sách `tag_id` mà user hiện tại đã gắn cho `book_id`.

### 2.2. Chiến lược Migration dữ liệu từ `collections` & `collection_books`
Thực hiện trong migration goose mới (ví dụ `00014_replace_collections_with_tags.sql`):
1. Tạo 3 bảng `tags`, `user_tags`, `taggings` cùng các index và ràng buộc.
2. Seed 2 dòng mặc định (`Đã đọc` / `da-doc`, `Yêu thích` / `yeu-thich`) trong `tags`.
3. Chuyển dữ liệu từ `collections`:
   - Gom nhóm theo `(slug, collection_type)` để chèn vào `tags` (`ON CONFLICT (slug, tag_type) DO NOTHING`).
   - Chèn vào `user_tags` cho từng `(owner_id, tag_id)`, **loại bỏ** các kệ mặc định cũ đang rỗng (`is_default = true AND books_count = 0`) để dọn rác dữ liệu cũ.
   - Đồng bộ `cover_image_url` từ sách mới nhất trong `collection_books` (nếu có).
4. Chuyển dữ liệu từ `collection_books` sang `taggings`:
   - Chèn với `OVERRIDING SYSTEM VALUE` giữ nguyên `id` cũ, map `votes_count → sort_value_1`, `taggable_type = 'book'`, `taggable_id = book_id`, `tagger_id = collections.owner_id`, `context = collections.collection_type`.
   - Cập nhật lại sequence của `taggings.id` bằng `setval(...)` và đồng bộ `tags.taggings_count`.
   - Nhờ giữ nguyên `id`, toàn bộ bản ghi `votes` có `votable_type = 'collection_book'` tiếp tục trỏ đúng không cần remap.
5. Cập nhật `sqlc`, `backfill` runner, và xóa 2 bảng cũ `collection_books`, `collections`.

---

## 3. Thiết kế Backend API & Business Rules (`ob_api`)

Module `internal/modules/collections` giữ cấu trúc sạch (hoặc đổi tên package nội bộ sang `tags` khi implement) và expose nhóm route **`/api/v1/tags`**.

### 3.1. Danh sách Endpoints

| Method & Path | Auth | Mô tả & Hành vi |
|---|---|---|
| `GET /api/v1/tags/me?book_id={id}` | Required | **Endpoint chuyên dụng cho Modal `Lưu sách`:** Trả về danh sách theo đúng thứ tự: **(1)** 2 kệ mặc định (`Đã đọc`, `Yêu thích`) luôn nằm đầu tiên (kể cả chưa có row `user_tags`), **(2)** các `user_tags` khác của user sắp theo `last_used_at DESC`. Nếu có `book_id`, mỗi item kèm `has_book: bool`. |
| `POST /api/v1/tags` | Required | Tạo bộ sưu tập/kệ mới. Body: `{ name, description?, tag_type?: "collection" \| "shelf" \| "vote", visibility?: "public" \| "private", book_id?: number }`. Mặc định `tag_type = "collection"`, `visibility = "public"`. |
| `POST /api/v1/tags/:slug/toggle` | Required | Bật/tắt liên kết giữa 1 entity (mặc định `book`) và kệ/bộ sưu tập của user. Body: `{ taggable_type?: "book", taggable_id: number, tag_type?: "shelf" \| "collection" }`. |
| `PATCH /api/v1/tags/:slug` | Required | Cập nhật `visibility` (`public` \| `private`), `description`, `banner_url` trên `user_tags` của chính actor. |
| `GET /api/v1/tags` | Optional | Query params: `user_slug`, `type`, `page`, `per_page`.<br>- Không có `user_slug`: trả danh sách cộng đồng (`visibility = 'public' AND books_count > 0 AND tags.is_default = false`).<br>- Có `user_slug`: nếu `actor.UserID == targetUser.ID` trả cả `public` và `private`; ngược lại chỉ trả `public` (bao gồm cả 2 kệ mặc định nếu user đã từng lưu sách vào đó). |
| `GET /api/v1/tags/:slug` | Optional | Query params: `user_slug`, `page`, `per_page`. Trả chi tiết `user_tag` và danh sách sách phân trang sắp theo `sort_value_1 DESC, id DESC`. |

### 3.2. Chi tiết luồng nghiệp vụ quan trọng

1. **`GET /api/v1/tags/me?book_id={id}` — Payload item:**
   ```json
   {
     "tag_id": 1,
     "user_tag_id": null,
     "name": "Đã đọc",
     "slug": "da-doc",
     "tag_type": "shelf",
     "is_default": true,
     "visibility": "public",
     "books_count": 0,
     "cover_image_url": "",
     "has_book": false
   }
   ```
   - Backend query 2 default tags + tất cả `user_tags` của actor, merge theo `tag_id` (ưu tiên dữ liệu từ `user_tags` nếu đã tồn tại), và đánh dấu `has_book = true` cho các `tag_id` tồn tại trong `taggings` của `(actor.UserID, 'book', book_id)`.

2. **`POST /api/v1/tags` — Tạo mới & lưu sách atomic:**
   - Validate `name`: trim khoảng trắng, độ dài `2..100` ký tự.
   - Sinh `slug` chuẩn hóa. Nếu `slug` trùng với 1 trong 2 kệ mặc định (`da-doc`, `yeu-thich`), trả `409 Conflict` với thông báo `"Kệ mặc định này đã có sẵn, bạn có thể chọn trực tiếp trong danh sách"`.
   - Trong 1 DB transaction:
     1. Upsert `tags (name, slug, tag_type)` (`ON CONFLICT (slug, tag_type) DO NOTHING`, sau đó đọc lại `tag`).
     2. Chèn `user_tags (user_id, tag_id, visibility, description)`. Nếu vi phạm `uq_user_tags_user_tag` → trả `409 Conflict` (`"Bạn đã có bộ sưu tập này rồi"`).
     3. Nếu request có `book_id`: kiểm tra sách tồn tại → chèn `taggings`, cập nhật `user_tags.books_count = 1`, `cover_image_url = book.CoverImageURL`, `tags.taggings_count + 1`.
     4. Nếu `visibility == 'public'` và `books_count > 0` → enqueue `SearchDocUpsert`.

3. **`POST /api/v1/tags/:slug/toggle` — Lazy upsert & đồng bộ counter:**
   - Resolve `tag`: tìm trong `user_tags JOIN tags` của actor theo `slug`; nếu chưa có, kiểm tra `tags WHERE slug = $1 AND is_default = true`. Không thấy → trả `404`.
   - Trong 1 DB transaction:
     1. Nếu actor chưa có `user_tags` cho `tag.ID` (lần đầu lưu vào kệ mặc định) → chèn `user_tags (user_id, tag_id, visibility='public')`.
     2. Nếu `taggings` đã tồn tại → xóa `taggings`, giảm `tags.taggings_count`, đồng bộ lại `user_tags.books_count`, và cập nhật `cover_image_url` theo bìa cuốn sách mới nhất còn lại (hoặc `""` nếu rỗng).
     3. Nếu chưa tồn tại → chèn `taggings`, tăng `tags.taggings_count`, đồng bộ `user_tags.books_count`, cập nhật `last_used_at = now()` và `cover_image_url = book.CoverImageURL`.
     4. Đồng bộ search index nếu `!tag.IsDefault && user_tag.Visibility == 'public'`.
   - Trả về: `{ added: bool, books_count: int, cover_image_url: string, user_tag_id: int }`.

4. **`GET /api/v1/tags/:slug` — Phân giải chủ sở hữu & quyền riêng tư:**
   - Khi có `user_slug`: tìm đúng `user_tags` của user đó theo `tags.slug`.
   - Khi không có `user_slug`: ưu tiên `user_tags` của chính actor (nếu đã đăng nhập và có), nếu không thì lấy `user_tags` công khai có `books_count` lớn nhất.
   - Nếu `user_tag.visibility == 'private'` và `actor.UserID != user_tag.user_id` → trả `404 NotFound` (không lộ sự tồn tại của bộ sưu tập riêng tư).

### 3.3. Tích hợp liên module (`ob_api`)
- **`contracts.CollectionReader`:** Giữ nguyên interface (`ListByBookID`, `ExistsCollectionBook`), implement truy vấn trên `taggings JOIN user_tags JOIN tags` (`ListByBookID` chỉ trả `visibility = 'public' AND is_default = false` kèm `OwnerSlug` để dựng link `/shelf/:slug?user=:ownerSlug`).
- **`SyncBookVotesWorker`:** Khi `CollectionBookVoteChangedArgs` chạy, cập nhật `taggings.sort_value_1 = VotesCount` theo `taggings.id`.
- **`search_documents`:** Chỉ index các `user_tags` thỏa `visibility = 'public' AND is_default = false AND books_count > 0` (`EntityID = user_tags.id`). Khi `PATCH /api/v1/tags/:slug` đổi sang `private`, enqueue/xóa khỏi `search_documents`.

---

## 4. Thiết kế Frontend UI/UX (`ob_web`)

### 4.1. Routing trình duyệt
- Tạo route mới **`/shelf/[slug]`** hiển thị trang chi tiết bộ sưu tập/kệ (tái sử dụng `CollectionDetailPage` hiện có, truyền `slug` + query `?user=<owner_slug>`).
- Route cũ **`/collections/[slug]`** thực hiện redirect (`permanentRedirect` hoặc `redirect`) sang `/shelf/[slug]` (giữ nguyên query `?user=...&page=...`) để không vỡ link cũ.
- Cập nhật các link trên `HomePage`, `FeedPage`, `BookDetailPage`, `ProfilePage`, `CollectionCard` trỏ sang `/shelf/${slug}?user=${owner.slug}`.

### 4.2. Luồng Modal `Lưu sách` kiểu Facebook Saved

```
[Nút "Lưu sách" / "Đã lưu"]
        │
        ├─ (Chưa đăng nhập) ──► LoginModal
        │
        └─ (Đã đăng nhập) ────► SaveBookModal (Dialog)
                                  ├─ View 1: "Thêm vào bộ sưu tập" (CollectionListView)
                                  │     ├─ 2 kệ mặc định: "Đã đọc", "Yêu thích"
                                  │     ├─ Các bộ sưu tập user đã dùng (sort last_used_at DESC)
                                  │     ├─ Click dòng → toggle chọn nhiều ngay (Optimistic UI, không đóng modal)
                                  │     └─ Footer: [+ Bộ sưu tập mới] ──► chuyển sang View 2
                                  │
                                  └─ View 2: "Tạo bộ sưu tập" (CreateCollectionView)
                                        ├─ Input Tên (autofocus, 2–100 ký tự)
                                        ├─ Chọn quyền riêng tư: [Công khai (mặc định)] | [Chỉ mình tôi]
                                        └─ [Hủy] (về View 1) | [Tạo] (POST /tags kèm book_id → về View 1 đã tick sẵn)
```

#### Chi tiết từng màn hình
- **Nút trigger ([ShelfSelector.tsx](file:///Users/nhan/learning/ob_v2/ob_web/src/app/_domains/collections/components/ShelfSelector.tsx)):**
  - Nếu user đã đăng nhập, kiểm tra trạng thái đã lưu (từ `useMyShelves(bookId)` hoặc prop `savedCount`) để hiển thị `Đã lưu` (icon `BookmarkCheck` đậm màu) hoặc `Lưu sách` (icon `BookmarkPlus`).
- **View 1 — `CollectionListView.tsx`:**
  - Header căn giữa `"Thêm vào bộ sưu tập"`, nút đóng `X` góc phải.
  - Danh sách cuộn (`max-h-[360px] overflow-y-auto`):
    - Mỗi dòng gồm:
      - **Thumbnail vuông `48×48` bo góc (`rounded-lg`)**: hiển thị `cover_image_url` nếu có; nếu rỗng thì hiện icon mặc định (`BookCheck` cho *Đã đọc*, `Heart` cho *Yêu thích*, `Bookmark` cho bộ sưu tập khác) trên nền `#F7F4ED`.
      - **Thông tin giữa**: Tên bộ sưu tập (`font-medium text-[#242424]`) + dòng phụ (`Globe` Công khai / `Lock` Chỉ mình tôi + `· {books_count} cuốn`).
      - **Trạng thái bên phải**: Ô tick / checkmark xanh (`#1A8917`) khi `has_book === true`.
  - Khi bấm vào một dòng: áp dụng **Optimistic UI** (đổi `has_book`, tăng/giảm `books_count` tức thì), gọi `POST /api/v1/tags/:slug/toggle`, giữ modal mở để user chọn nhiều tag liên tiếp; nếu lỗi thì rollback và hiện `toast.error`.
  - Footer cố định có đường kẻ ngăn cách và nút `+ Bộ sưu tập mới` (vòng tròn xám dấu `+` bên trái).
- **View 2 — `CreateCollectionView.tsx`:**
  - Header căn giữa `"Tạo bộ sưu tập"`, nút đóng `X`.
  - Ô input có nhãn `"Tên"` và placeholder `"Đặt tên cho bộ sưu tập của bạn..."`, autofocus, validate 2–100 ký tự.
  - Bộ chọn quyền riêng tư gọn nhẹ ngay dưới input: `Công khai` *(mặc định)* / `Chỉ mình tôi`.
  - Footer bên phải gồm nút `Hủy` (quay về View 1) và nút `Tạo` (disable khi tên rỗng/ngắn hoặc đang submit).
  - Submit gọi `POST /api/v1/tags` kèm `book_id`, tạo mới và tự động gắn cuốn sách vào bộ sưu tập vừa tạo, hiển thị `toast.success`, invalidate cache React Query và quay về View 1 (bộ sưu tập mới xuất hiện ngay với dấu tick đã chọn).

### 4.3. Cấu trúc file & Hiển thị trên Profile
- Trong `ob_web/src/app/_domains/collections/`:
  - `apis/index.ts` — chuyển gọi `/tags`, `/tags/me`, `/tags/:slug/toggle`, `PATCH /tags/:slug`.
  - `types/index.ts` — cập nhật type `MyShelfItem`, `CollectionItem` (thêm `visibility`, `cover_image_url`, `is_default`, `has_book`).
  - `hooks/useCollections.ts` — thêm `useMyShelves(bookId, enabled)`, `useToggleBookTag`, `useCreateTag`.
  - `components/ShelfSelector.tsx` — nút trigger + mở `SaveBookModal`.
  - `components/SaveBookModal.tsx` — Dialog quản lý 2 view (`list` | `create`).
  - `components/CollectionListView.tsx` — UI danh sách chọn nhiều tag.
  - `components/CreateCollectionView.tsx` — UI form tạo mới.
  - `components/CollectionCard.tsx` — hiển thị badge ổ khóa `Chỉ mình tôi` khi `visibility === 'private'` (chỉ chính chủ mới thấy trên Profile).

---

## 5. Xử lý lỗi & Edge Cases

| Tình huống | Xử lý |
|---|---|
| User bấm `Lưu sách` khi chưa đăng nhập | Mở `LoginModal`, không gọi `GET /api/v1/tags/me`. |
| User tạo bộ sưu tập trùng tên với bộ sưu tập đã có hoặc trùng 2 kệ mặc định | API trả `409 Conflict` kèm message tiếng Việt rõ ràng; form hiển thị lỗi inline ngay dưới ô nhập tên, không đóng modal. |
| 2 user cùng tạo tên bộ sưu tập giống nhau (VD: `"System design"`) | Dùng chung 1 row `tags`, tách riêng 2 row `user_tags`; URL phân biệt bằng `/shelf/system-design?user=<user_slug>`. |
| User bấm toggle nhanh nhiều lần trên 1 dòng | Disable hoặc coalesce mutation theo `slug` đang pending + rollback optimistic cache nếu request lỗi. |
| User gỡ cuốn sách cuối cùng hoặc gỡ cuốn đang làm `cover_image_url` | Backend tự truy vấn cuốn sách mới nhất còn lại trong `taggings` để cập nhật `cover_image_url` (hoặc `""` nếu rỗng). |
| Người lạ mở URL `/shelf/:slug?user=A` của bộ sưu tập `private` | Backend trả `404 NotFound`; trang chi tiết hiển thị trạng thái không tìm thấy bộ sưu tập. |

---

## 6. Chiến lược Kiểm thử

### Backend (`ob_api`)
- **Migration & Store tests:** Xác minh seed 2 kệ mặc định, ràng buộc `uq_tags_slug_type`, `uq_user_tags_user_tag`, `uq_taggings_entry`, và sắp xếp theo `sort_value_1 DESC, id DESC`.
- **Service integration tests:**
  - User mới có `0` dòng `user_tags`; `GET /tags/me?book_id=...` vẫn trả đủ `Đã đọc`, `Yêu thích` ở đầu với `has_book = false`.
  - Toggle lần đầu vào `da-doc` tự động lazy-upsert `user_tags`, tạo `taggings`, cập nhật `books_count`, `cover_image_url`, `tags.taggings_count`.
  - 2 user khác nhau tạo `"System design"` chia sẻ đúng 1 `tags.id`, có `visibility` độc lập.
  - `POST /tags` kèm `book_id` tạo `user_tag` và `tagging` atomic trong 1 transaction.
  - Phân quyền `public`/`private` cho `GET /tags`, `GET /tags/:slug`, `ListByBookID`, và `search_documents`.
  - `SyncBookVotesWorker` cập nhật `taggings.sort_value_1` chính xác.

### Frontend (`ob_web`)
- **Vitest + Testing Library:**
  - `ShelfSelector` & `SaveBookModal`: mở LoginModal khi chưa login; mở SaveBookModal khi đã login; hiển thị 2 kệ mặc định (`Đã đọc`, `Yêu thích`) trước các bộ sưu tập cá nhân; toggle nhiều kệ mà không đóng modal; chuyển sang View 2 tạo bộ sưu tập mới kèm chọn `Chỉ mình tôi` / `Công khai` và lưu luôn sách hiện tại.
  - `CollectionCard` / `ProfilePage`: hiển thị badge `Chỉ mình tôi` cho bộ sưu tập `private`, link trỏ đúng `/shelf/:slug?user=...`.
