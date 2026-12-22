| Thành phần / Tầng kiến trúc | Ruby on Rails Stack | Go Stack (Đã chốt) | Ghi chú chuyển đổi tư duy |
| --- | --- | --- | --- |
| **Web Framework & Routing** | Rails Router (`routes.rb`) / Grape | **Gin** (`gin-gonic/gin`) | Dùng `r.Group("/api/v1")` để nhóm route và gắn middleware tương tự `namespace` trong Rails. |
| **Controller & Strong Params** | `ApplicationController` + `params.permit(...)` | **Gin Handler** + `c.ShouldBindJSON(&req)` | Struct định nghĩa request kèm tag `binding:"required,email"` (dùng sẵn `go-playground/validator`). |
| **Middleware / Callbacks** | `before_action` / Rack Middleware | **Gin Middleware** (`gin.HandlerFunc`) | Xử lý Auth, Logging, Recovery, CORS theo chuỗi `c.Next()`. |
| **Database Driver & Pool** | `pg` gem + ActiveRecord Pool | **`pgx/v5`** (`pgxpool`) | Driver thuần PostgreSQL hiệu năng cao nhất của Go, quản lý connection pool tích hợp sẵn. |
| **Database Access / Query** | ActiveRecord (ORM) | **`sqlc`** | Viết SQL thuần trong `.sql`, `sqlc` sinh code Go type-safe; không dùng ORM để tránh query ngầm và N+1. |
| **Database Migrations** | `rails db:migrate` (`db/migrate/*.rb`) | **`goose`** | 1 file `.sql` duy nhất chứa cả `-- +goose Up` và `-- +goose Down`; hỗ trợ cả data migration bằng `.go`. |
| **Background Jobs** | Sidekiq (Redis) / GoodJob (Postgres) | **River** (`riverqueue/river`) | Chạy trực tiếp trên `pgx/v5`, hỗ trợ **Transactional Enqueueing** (insert DB + enqueue job trong 1 transaction). |
| **Business Logic** | Service Objects (`app/services/`) | **`internal/service/`** | Tầng chứa logic nghiệp vụ, quản lý DB transaction (`pool.Begin(ctx)`) và gọi `sqlc` + `River`. |
| **JSON Serialization** | ActiveModel::Serializers / Jbuilder / Grape::Entity | **Go Structs + JSON tags** (`json:"user_id"`) | Mapping tường minh từ model DB sang Response DTO struct; rất nhanh và không dùng reflection nặng. |
| **API Documentation** | Rails Swagger / Grape Swagger | **`swaggo/swag`** (hoặc `ogen` / OpenAPI) | Viết comment annotation ngay trên Gin Handler rồi chạy `swag init` để sinh Swagger UI. |
| **Configuration / Env** | `dotenv-rails` / `Rails.application.credentials` | **`caarlos0/env`** (hoặc `viper` + `godotenv`) | Parse biến môi trường thẳng vào 1 `Config` struct và validate ngay lúc khởi động app. |
| **Logging** | `Rails.logger` / Lograge | **`log/slog`** (Thư viện chuẩn Go) | Structured logging (JSON) có sẵn từ Go 1.21+, không cần cài thêm thư viện ngoài. |
| **Testing & Mocking** | RSpec + FactoryBot + WebMock | **`testing` + `testify` + `mockery`** | `sqlc` tự sinh `Querier` interface (`emit_interface: true`) giúp mock tầng DB rất gọn; luôn chạy kèm `go test -race`. |
| **Dependency Management** | Bundler (`Gemfile` / `Gemfile.lock`) | **Go Modules** (`go.mod` / `go.sum`) | Tích hợp sẵn trong lệnh `go get` và `go mod tidy`. |
| **Dev Hot Reload** | Rails Autoloader (Zeitwerk) | **`air`** (`cosmtrek/air`) | Tự động compile và restart server mỗi khi lưu file `.go`. |
