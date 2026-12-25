# Localhost cURL Test Runbook: Add Book by Tiki URL

**Base URL:** `http://localhost:4000/api/v1`
**Prerequisites:**
1. Run database migrations (`make migrate-up` in `ob_api`).
2. Obtain a valid access token (`export TOKEN="<JWT_TOKEN>"`).

---

## 1. Parse Tiki Book URL (`POST /api/v1/books/parse`)

### 1.1 Valid Tiki URL
```bash
curl -sS -X POST "http://localhost:4000/api/v1/books/parse" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "Content-Type: application/json" \
  -d '{
    "url": "https://tiki.vn/sach-nguoi-thong-minh-hoc-tap-nhu-the-nao-tai-ban-2022-p197655113.html"
  }' | jq .
```
**Expected (`200 OK`):**
- `status: true`
- `data.source_key`: `"tiki_197655113"`
- `data.name`, `data.author`, `data.publisher`, `data.company`, `data.translator`, `data.page_count`, `data.size`, `data.cover_type`, `data.published_at`, `data.image_urls`, `data.cover_image_url` populated.

### 1.2 Invalid / Non-Tiki URL
```bash
curl -sS -X POST "http://localhost:4000/api/v1/books/parse" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "Content-Type: application/json" \
  -d '{
    "url": "https://tiki.vn/nha-sach-tiki/c8322"
  }' | jq .
```
**Expected (`400` / `422`):** `status: false` with validation error message.

---

## 2. Save Parsed Book to User Library (`POST /api/v1/my_books`)

### 2.1 Create New Catalog Book + Link to User 1
```bash
curl -sS -X POST "http://localhost:4000/api/v1/my_books" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H "Content-Type: application/json" \
  -d '{
    "source_key": "tiki_197655113",
    "name": "Sách Người Thông Minh Học Tập Như Thế Nào (Tái bản 2022)",
    "author": "Peak Learning",
    "description": "Cuốn sách về phương pháp học tập.",
    "cover_image_url": "https://salt.tikicdn.com/cache/w1200/ts/product/fb/c8/cf/8279eb4db6ce8967153c0af4e012fb95.jpg",
    "image_urls": [
      "https://salt.tikicdn.com/cache/w1200/ts/product/fb/c8/cf/8279eb4db6ce8967153c0af4e012fb95.jpg"
    ],
    "publisher": "Nhà Xuất Bản Lao Động",
    "company": "Alphabooks",
    "translator": "Vũ Thạch - Mai Linh",
    "page_count": 412,
    "size": "13 x 20.5 cm",
    "cover_type": "Bìa mềm",
    "published_at": "2022-09-01T00:00:00Z",
    "user_uploaded_image_urls": [
      "https://your-spaces-cdn/uploads/user-book-photo.jpg"
    ]
  }' | jq .
```
**Expected (`201 Created`):** `status: true`, `data.source_key == "tiki_197655113"`, `data.owners_count == 1`, `data.user_uploaded_image_urls` contains the uploaded photo URL.

### 2.2 Deduplication Check (Second User Adds Same `source_key`)
Run the same `POST /api/v1/my_books` request with `TOKEN_USER_2`:
**Expected (`201 Created`):** `data.product_detail_id` matches User 1's catalog book ID, and `data.owners_count == 2`.

---

## 3. List User Books (`GET /api/v1/users/:slug/books`)

```bash
curl -sS "http://localhost:4000/api/v1/users/<USER_SLUG>/books" | jq .
```
**Expected (`200 OK`):** Returned `data.items[]` includes `source_key`, `image_urls`, `publisher`, `company`, `translator`, `page_count`, `size`, `cover_type`, `published_at`, and `user_uploaded_image_urls`.
