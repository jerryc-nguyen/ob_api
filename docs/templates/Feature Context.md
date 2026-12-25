# Feature Context: [Feature Name]

## 1. Feature Overview

**Feature name:** [Name]

**Initial idea:**
[Describe the feature idea in plain language. This can be incomplete.]

**Business context:**
[Why this feature is being considered, the problem it may solve, or the opportunity it creates.]

**Target users:**
[Who may use or be affected by this feature.]

**Expected outcome:**
[What improvement or outcome is desired, if known.]

## 2. References

### Base Knowledge

The project already has a Knowledge Base containing domain, database, API, and architectural documentation.

Relevant references:
- Domain & Database Mapping: [Path]
- GraphQL & REST Architecture: [Path]
- Relevant module documentation: [Path]
- Backend Architecture Rules: tmp/docs/Feature development/Architecture/backend-architecture.md
- GraphQL Query Pattern (if query): tmp/docs/Feature development/Architecture/graphql-query-service-pattern.md
- Performance Checklist: tmp/docs/Feature development/Architecture/performance-and-scalability-checklist.md
- Other relevant architecture documents: [Path]

Use these documents as the starting point. Read only the sections relevant to this feature.

Do not regenerate, duplicate, or comprehensively summarize the existing Base Knowledge.

Verify important details against the current repository when needed.

### Codebase and External References

**Backend repository:** [Path or repository root]

**Frontend repository:** [Path, if applicable]

**Related UI or design:** [Paths, screenshots, or design references]

**Related PR/MR or existing implementation:** [Links, IDs, or paths]

**API examples or documentation:** [References]

**Other relevant resources:** [References]

## 3. Initial Requirements and Ideas

### Known Requirements

- [Requirement or expected behavior]
- [Requirement or expected behavior]

### User Workflow

[Describe the expected user journey, if known.]

### Constraints

- [Business constraints]
- [Technical or compatibility constraints]
- [Performance, security, or tenant-isolation considerations]
- [Other constraints]

### Out of Scope

- [Explicitly excluded behavior, if known]

### Open Questions

- [Questions already identified]
- [Uncertainties requiring discussion]

Leave unknown items blank rather than inventing requirements.

## 4. Existing Implementation Context

Complete this section only with relevant findings that are already known or have been investigated.

**Relevant domain/module:** [Module or domain]

**Existing behavior:** [What the system currently does]

**Potentially reusable components:** [Models, services, API operations, UI components, or patterns]

**Known limitations or technical debt:** [Relevant details]

**Relevant code references:** [File paths and symbols, if known]

**Potential dependencies or cross-module interactions:** [Details, if known]

Do not duplicate information already documented in the Base Knowledge. Provide references instead.

If implementation details are not yet known, leave them for investigation during brainstorming.

## 5. Preferences and Decision Boundaries

**Preferred direction, if any:**
[Ideas worth considering, not mandatory decisions.]

**Decisions already made:**
[Confirmed business or technical decisions that should be preserved.]

**Decisions still open:**
[Areas where alternatives should be explored.]

**Trade-offs or concerns:**
[Maintainability, complexity, backward compatibility, performance, or other priorities.]

Distinguish confirmed decisions from preferences and hypotheses.

## 6. Code Quality, RuboCop & Testing Requirements

### 6.1. RuboCop Compliance & Clean Code Gate (Bắt buộc tuân thủ)

> [!IMPORTANT]
> **Strict RuboCop Policy (0 Offenses Before Completion):**
> Mọi file code Ruby tạo mới hoặc chỉnh sửa **BẮT BUỘC** phải được kiểm tra bằng RuboCop và không có bất kỳ warning/offense nào trước khi claim task complete:
> ```bash
> bundle exec rubocop <changed_files>
> # Auto-fix an toàn nếu cần:
> bundle exec rubocop -A <changed_files>
> ```

#### Quy ước RuboCop đặc thù của Repository (AI Agent BẮT BUỘC ghi nhớ để không vi phạm):
1. **`Style/MethodDefParentheses` (BỎ DẤU NGOẶC ĐƠN Ở ĐỊNH NGHĨA HÀM):**
   - **Tuyệt đối KHÔNG dùng ngoặc đơn** khi khai báo `def` (EnforcedStyle: `require_no_parentheses`).
   - ❌ **Sai:** `def self.call(worker:, excluded_ids: [])`
   - ❌ **Sai:** `def initialize(worker:, excluded_ids: [])`
   - ❌ **Sai:** `def preload_associations(jobs)`
   - ❌ **Sai:** `def resolve(id:, **attributes)`
   - ✅ **Đúng:** `def self.call worker:, excluded_ids: []`
   - ✅ **Đúng:** `def initialize worker:, excluded_ids: []`
   - ✅ **Đúng:** `def preload_associations jobs`
   - ✅ **Đúng:** `def resolve id:, **attributes`
2. **`Style/PercentLiteralDelimiters` (DÙNG NGOẶC TRÒN `()` CHO `%i`, `%w`, `%q`):**
   - **Luôn dùng ngoặc tròn `()`, KHÔNG dùng ngoặc vuông `[]`.**
   - ❌ **Sai:** `%i[worker_id resource_type resource_id]`
   - ❌ **Sai:** `%w[active pending closed]`
   - ✅ **Đúng:** `%i(worker_id resource_type resource_id)`
   - ✅ **Đúng:** `%w(active pending closed)`
3. **`Style/StringLiterals` (DÙNG DOUBLE QUOTES):**
   - Dùng nháy kép `"` cho string thay vì nháy đơn `'` (trừ trường hợp đặc biệt).
4. **`Layout/LineLength` (TỐI ĐA 120 KÝ TỰ):**
   - Không để dòng code dài quá 120 ký tự. Sử dụng leading dots khi ngắt dòng gọi method:
     ```ruby
     relation = relation.where(tenant_id: current_tenant.id)
                        .order("worker_viewed_objects.last_viewed_at DESC")
     ```
5. **Ruby 3.1 Hash Shorthand:**
   - Dùng shorthand `{ key: }` thay cho `{ key: key }`.
6. **Magic Comment Đầu File:**
   - Mọi file `.rb` mới đều phải có `# frozen_string_literal: true` ở dòng đầu tiên.

### 6.2. Testing & cURL Verification Requirements

> [!IMPORTANT]
> **Mandatory Completion Gate (Bắt buộc sau khi hoàn thành Implementation):**
> Mỗi khi hoàn thành implement feature, agent **BẮT BUỘC** phải chuẩn bị và cung cấp bộ lệnh `curl` hoàn chỉnh để developer/QA có thể copy-paste chạy test ngay lập tức trên local hoặc staging mà không phải tự dựng query/payload.

### Verification Deliverables
- **Testing Document Location:** `[feature_folder]/testings/localhost.md` (hoặc `staging.md`).
- **Target Environments & Ports:**
  - Localhost Default: `http://localhost:4000/api/graphql/[candidate|recruiter|public]` (Port mặc định: `4000`)
  - Staging: `https://[tenant]-backend-stg.opusasia.io/api/graphql/...`
- **Required Headers:**
  - `Content-Type: application/json`
  - `Accept: application/json`
  - `tenant-id: [Tenant UUID]` (ví dụ: `5599f878-218c-4779-a561-b61fb9062786` cho GHR)
  - `Authorization: Bearer <TOKEN>` (kèm script `rails runner` để sinh token nhanh cho worker/user)

### cURL Coverage Checklist
Mỗi API bị ảnh hưởng hoặc mới tạo phải có:
1. **Mutations:**
   - Full payload (đầy đủ các trường: reason, note, metadata, v.v.).
   - Minimal payload (chỉ các trường bắt buộc / quick action).
   - Expected JSON response tương ứng.
2. **Queries & Search Endpoints:**
   - Kịch bản Happy Path với dữ liệu mẫu thực tế.
   - Kịch bản kiểm tra logic mới (ví dụ: exclusion, sort, filter, pagination).
   - Kịch bản hoàn tác (undo/revert) để chứng minh trạng thái phục hồi.
3. **Error & Edge Cases:**
   - Unauthorized / missing token.
   - Record not found / invalid input.

---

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
