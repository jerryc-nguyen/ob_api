# Feature Context: Tôi muốn làm tính năng thêm sách nhanh bằng nhập url từ tiki

## 1. Feature Overview

**Feature name:** Tôi muốn làm tính năng thêm sách nhanh bằng nhập url từ tiki

**Initial idea:**
User ở trang cá nhân sẽ có nút `Thêm sách vào thư viện`, khi bấm nút này show modal /Users/nhan/learning/ob_v2/ob_web. Ở modal này sẽ có field `Nhập thông tin sách bằng link`, validate link sách tiki.vn 

**Business context:**
Khi user nhập sách, finished edit field -> call API để parse thông tin sách. Chúng ta cần cập nhật 2 chỗ:
1. /Users/nhan/learning/ob_v2/ob_web
Cập nhật modal `Thêm sách vào thư viện`, thêm field `Nhập thông tin sách bằng link`
Bên dưới là form thông tin sách, follow theo tính năng ở bản cũ: /Users/nhan/learning/obook-web/app/views/components/modals/_modal_create_edit_book.html.haml

2. /Users/nhan/learning/ob_v2/ob_api
Viết thêm module book_parsers -> tiki để request đến tiki, lấy response -> parse response thành cấu trúc yêu cầu của frontend -> trả về frontend show lên modal `Thêm sách vào thư viện`
=> parse những thông tin theo form: /Users/nhan/learning/obook-web/app/views/components/modals/_modal_create_edit_book.html.haml



**Expected outcome:**
Quyển sách mới thêm vào db, link quyển sách này vào user.

Nếu user upload hình lên cho sách thì lưu vào field user_uploaded_image_urls (thêm field mới vào table user_books để lưu thông tin này)

## 2. References
/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/books/components/AddToLibraryModal.tsx
/Users/nhan/learning/obook-web/app/views/components/modals/_modal_create_edit_book.html.haml

Link ví dụ của tiki:
https://tiki.vn/sach-nguoi-thong-minh-hoc-tap-nhu-the-nao-tai-ban-2022-p197655113.html

Response:
/Users/nhan/learning/ob_v2/ob_api/docs/ideas/add-book-flow/tiki_response.md
=> cần parse `script id="__NEXT_DATA__"` để lấy data trả về cho frontend

### Codebase and External References

**Backend repository:** /Users/nhan/learning/ob_v2/ob_api

**Frontend repository:** /Users/nhan/learning/ob_v2/ob_web


## 7. Handoff Instructions

Use this context as the starting point for Superpowers Brainstorming.

- Read the relevant Base Knowledge before investigating implementation details.
- Verify relevant existing behavior against the repository when necessary.
- Do not rebuild the Base Knowledge or explore unrelated modules.
- Treat the initial idea as a starting point, not a finalized specification.
- Help clarify business behavior, edge cases, constraints, and acceptance criteria through discussion.
- Explore meaningful alternatives and explain their trade-offs.
- Challenge assumptions when evidence or established architecture suggests a better approach.
- Do not treat unverified implementation details as facts.
- Preserve confirmed decisions and explicitly identify unresolved questions.
- Do not implement the feature during brainstorming.
- **Code Quality & RuboCop Gate:** Trước khi bàn giao hay claim task complete, agent **bắt buộc phải chạy `bundle exec rubocop <changed_files>`** và đạt **0 offenses** (đặc biệt không vi phạm quy ước bỏ ngoặc ở `def method_name arg` và dùng ngoặc tròn cho `%i(...)`), đồng thời đảm bảo RSpec test pass 100%.
- **Implementation & Completion Gate:** Khi bước sang giai đoạn implement và hoàn tất, agent không được chỉ dừng lại ở việc báo "tests passed"; agent **bắt buộc phải xuất ra tài liệu cURL test đầy đủ** (tại `[feature]/testings/localhost.md` với host `localhost:4000` hoặc staging) bao gồm tất cả API bị ảnh hưởng trước khi bàn giao hoàn tất cho developer.

The goal is to collaboratively establish a well-understood problem and an agreed solution direction before creating the detailed specification and implementation plan.
