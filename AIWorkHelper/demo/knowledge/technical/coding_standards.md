# 智联科技 Go 语言编码规范

**文档编号**: ZL-TECH-002
**版本**: V1.5
**生效日期**: 2024年1月1日
**适用范围**: 全体 Go 开发人员

---

## 一、概述

### 1.1 目的

本规范旨在统一 Go 语言代码风格，提高代码质量和可维护性，促进团队协作效率。

### 1.2 适用范围

- 所有 Go 语言项目
- 新增代码和重构代码
- 代码审查标准

### 1.3 基本要求

- 代码必须通过 `go fmt` 格式化
- 代码必须通过 `go vet` 静态检查
- 代码必须通过 `golint` 风格检查
- 建议使用 `golangci-lint` 综合检查

---

## 二、命名规范

### 2.1 包命名

```go
// 正确 - 小写单词，简短明确
package user
package orderservice
package httputil

// 错误
package User          // 不要大写
package order_service // 不要下划线
package httpUtils     // 不要驼峰
```

### 2.2 文件命名

```
user.go           // 正确 - 小写下划线
user_service.go   // 正确
user_test.go      // 测试文件
user_linux.go     // 平台特定文件

UserService.go    // 错误 - 不要大写
userService.go    // 错误 - 不要驼峰
```

### 2.3 变量命名

```go
// 局部变量 - 驼峰命名
var userName string
var orderCount int
var isValid bool

// 短变量 - 循环和短作用域可用单字母
for i := 0; i < n; i++ { }
for _, v := range items { }

// 常量 - 驼峰或全大写
const MaxRetries = 3
const defaultTimeout = 30 * time.Second
const HTTP_STATUS_OK = 200  // 可选，但保持一致

// 包级变量（慎用）
var (
    ErrNotFound = errors.New("not found")
    ErrTimeout  = errors.New("timeout")
)
```

### 2.4 函数/方法命名

```go
// 导出函数 - 大写开头驼峰
func CreateUser(name string) (*User, error) { }
func GetOrderByID(id int64) (*Order, error) { }

// 私有函数 - 小写开头驼峰
func validateEmail(email string) bool { }
func parseRequest(r *http.Request) error { }

// Getter/Setter - 不加 Get 前缀
func (u *User) Name() string { return u.name }      // 正确
func (u *User) SetName(name string) { u.name = name }
func (u *User) GetName() string { }  // 错误 - 不要 Get 前缀
```

### 2.5 接口命名

```go
// 单方法接口 - 方法名 + er
type Reader interface {
    Read(p []byte) (n int, err error)
}

type Writer interface {
    Write(p []byte) (n int, err error)
}

// 多方法接口 - 描述性名称
type UserRepository interface {
    Create(user *User) error
    FindByID(id int64) (*User, error)
    Update(user *User) error
    Delete(id int64) error
}
```

### 2.6 结构体命名

```go
// 导出结构体 - 大写开头
type User struct {
    ID        int64     `json:"id"`
    Name      string    `json:"name"`
    Email     string    `json:"email"`
    CreatedAt time.Time `json:"created_at"`
}

// 私有结构体 - 小写开头
type userCache struct {
    data map[int64]*User
    mu   sync.RWMutex
}
```

---

## 三、代码格式

### 3.1 缩进与空格

```go
// 使用 tab 缩进（go fmt 默认）
func Example() {
	if condition {
		doSomething()
	}
}

// 运算符两边加空格
x := a + b
y := c * d
```

### 3.2 行长度

- 建议单行不超过 120 字符
- 过长时适当换行

```go
// 函数参数换行
func CreateUserWithDetails(
    name string,
    email string,
    phone string,
    address string,
) (*User, error) {
    // ...
}

// 链式调用换行
result := db.Model(&User{}).
    Where("status = ?", "active").
    Order("created_at DESC").
    Limit(10).
    Find(&users)
```

### 3.3 空行使用

```go
package main

import (
    "fmt"
    "time"

    "github.com/pkg/errors"  // 第三方库与标准库空行分隔

    "company/internal/user"  // 内部包再空行分隔
)

// 函数之间空一行
func funcA() {
    // ...
}

func funcB() {
    // 逻辑分组内可空行
    data := prepare()

    result := process(data)

    return result
}
```

### 3.4 Import 分组

```go
import (
    // 标准库
    "context"
    "fmt"
    "time"

    // 第三方库
    "github.com/gin-gonic/gin"
    "github.com/pkg/errors"
    "go.uber.org/zap"

    // 公司内部库
    "company/pkg/logger"

    // 项目内部包
    "company/internal/model"
    "company/internal/service"
)
```

---

## 四、注释规范

### 4.1 包注释

```go
// Package user 提供用户管理相关功能，
// 包括用户的创建、查询、更新和删除操作。
//
// 使用示例：
//
//	svc := user.NewService(db)
//	u, err := svc.Create(ctx, &user.CreateInput{
//	    Name:  "张三",
//	    Email: "zhangsan@example.com",
//	})
package user
```

### 4.2 函数注释

```go
// CreateUser 创建新用户。
//
// 参数:
//   - ctx: 上下文，用于超时控制和取消
//   - input: 用户创建输入，包含必填的 Name 和 Email
//
// 返回:
//   - *User: 创建成功的用户对象
//   - error: 创建失败时返回错误，可能的错误包括:
//     - ErrEmailExists: 邮箱已存在
//     - ErrInvalidInput: 输入参数无效
func CreateUser(ctx context.Context, input *CreateInput) (*User, error) {
    // ...
}
```

### 4.3 行内注释

```go
func processOrder(order *Order) error {
    // 验证订单状态
    if order.Status != StatusPending {
        return ErrInvalidStatus
    }

    // 计算总金额（含税）
    total := order.Subtotal * 1.13  // 13% 增值税

    // TODO(zhangsan): 后续需要支持多币种
    order.Currency = "CNY"

    // FIXME: 并发场景下可能有竞态问题
    order.Total = total

    return nil
}
```

---

## 五、错误处理

### 5.1 错误返回

```go
// 使用 error 作为最后一个返回值
func GetUser(id int64) (*User, error) {
    // ...
}

// 不要忽略错误
result, err := doSomething()
if err != nil {
    return nil, err  // 处理或返回
}

// 错误必须处理，不能使用 _
_ = file.Close()  // 错误 - 不要忽略
if err := file.Close(); err != nil {
    log.Printf("close file error: %v", err)
}
```

### 5.2 错误包装

```go
import "github.com/pkg/errors"

// 添加上下文信息
func GetUserByEmail(email string) (*User, error) {
    user, err := db.FindByEmail(email)
    if err != nil {
        return nil, errors.Wrap(err, "query user by email failed")
    }
    return user, nil
}

// 添加格式化信息
func ProcessOrder(orderID int64) error {
    order, err := getOrder(orderID)
    if err != nil {
        return errors.Wrapf(err, "get order %d failed", orderID)
    }
    // ...
}
```

### 5.3 自定义错误

```go
// 定义错误变量
var (
    ErrNotFound     = errors.New("resource not found")
    ErrUnauthorized = errors.New("unauthorized")
    ErrForbidden    = errors.New("forbidden")
)

// 自定义错误类型
type ValidationError struct {
    Field   string
    Message string
}

func (e *ValidationError) Error() string {
    return fmt.Sprintf("validation error: %s - %s", e.Field, e.Message)
}

// 错误类型判断
if errors.Is(err, ErrNotFound) {
    // 处理未找到错误
}

var validationErr *ValidationError
if errors.As(err, &validationErr) {
    // 处理验证错误
}
```

### 5.4 panic 使用

```go
// 只在初始化时使用 panic
func MustLoadConfig(path string) *Config {
    cfg, err := LoadConfig(path)
    if err != nil {
        panic(fmt.Sprintf("load config failed: %v", err))
    }
    return cfg
}

// 在 HTTP handler 中使用 recover
func RecoverMiddleware() gin.HandlerFunc {
    return func(c *gin.Context) {
        defer func() {
            if r := recover(); r != nil {
                log.Printf("panic recovered: %v", r)
                c.AbortWithStatus(500)
            }
        }()
        c.Next()
    }
}
```

---

## 六、并发编程

### 6.1 goroutine 使用

```go
// 使用 sync.WaitGroup 等待完成
func ProcessItems(items []Item) {
    var wg sync.WaitGroup
    for _, item := range items {
        wg.Add(1)
        go func(it Item) {
            defer wg.Done()
            process(it)
        }(item)  // 注意：传递副本，避免闭包问题
    }
    wg.Wait()
}

// 使用 context 控制超时
func FetchData(ctx context.Context) error {
    ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
    defer cancel()

    select {
    case result := <-fetch():
        return processResult(result)
    case <-ctx.Done():
        return ctx.Err()
    }
}
```

### 6.2 channel 使用

```go
// 使用 buffered channel 避免阻塞
ch := make(chan Result, 100)

// 始终关闭 channel（生产者关闭）
go func() {
    defer close(ch)
    for _, item := range items {
        ch <- process(item)
    }
}()

// 使用 for range 消费
for result := range ch {
    handleResult(result)
}
```

### 6.3 锁的使用

```go
type SafeCounter struct {
    mu    sync.RWMutex
    count map[string]int
}

// 读操作使用 RLock
func (c *SafeCounter) Get(key string) int {
    c.mu.RLock()
    defer c.mu.RUnlock()
    return c.count[key]
}

// 写操作使用 Lock
func (c *SafeCounter) Inc(key string) {
    c.mu.Lock()
    defer c.mu.Unlock()
    c.count[key]++
}

// 使用 sync.Once 保证只执行一次
var (
    instance *singleton
    once     sync.Once
)

func GetInstance() *singleton {
    once.Do(func() {
        instance = &singleton{}
    })
    return instance
}
```

---

## 七、测试规范

### 7.1 测试文件

```go
// user_test.go
package user

import (
    "testing"

    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)

func TestCreateUser(t *testing.T) {
    // Arrange
    input := &CreateInput{
        Name:  "张三",
        Email: "zhangsan@example.com",
    }

    // Act
    user, err := CreateUser(context.Background(), input)

    // Assert
    require.NoError(t, err)
    assert.Equal(t, "张三", user.Name)
    assert.Equal(t, "zhangsan@example.com", user.Email)
}
```

### 7.2 表格驱动测试

```go
func TestValidateEmail(t *testing.T) {
    tests := []struct {
        name    string
        email   string
        wantErr bool
    }{
        {
            name:    "valid email",
            email:   "test@example.com",
            wantErr: false,
        },
        {
            name:    "empty email",
            email:   "",
            wantErr: true,
        },
        {
            name:    "invalid format",
            email:   "invalid-email",
            wantErr: true,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            err := ValidateEmail(tt.email)
            if tt.wantErr {
                assert.Error(t, err)
            } else {
                assert.NoError(t, err)
            }
        })
    }
}
```

### 7.3 Mock 和依赖注入

```go
// 定义接口便于 mock
type UserRepository interface {
    FindByID(ctx context.Context, id int64) (*User, error)
}

// 生产实现
type mysqlUserRepo struct {
    db *sql.DB
}

// Mock 实现
type mockUserRepo struct {
    users map[int64]*User
}

func (m *mockUserRepo) FindByID(ctx context.Context, id int64) (*User, error) {
    if user, ok := m.users[id]; ok {
        return user, nil
    }
    return nil, ErrNotFound
}

// 测试中使用 mock
func TestUserService_GetUser(t *testing.T) {
    repo := &mockUserRepo{
        users: map[int64]*User{
            1: {ID: 1, Name: "张三"},
        },
    }
    svc := NewUserService(repo)

    user, err := svc.GetUser(context.Background(), 1)
    require.NoError(t, err)
    assert.Equal(t, "张三", user.Name)
}
```

---

## 八、日志规范

### 8.1 日志级别

| 级别 | 使用场景 |
|------|----------|
| Debug | 调试信息，生产环境不开启 |
| Info | 正常业务流程日志 |
| Warn | 警告信息，可能有问题但不影响运行 |
| Error | 错误信息，需要关注和处理 |
| Fatal | 致命错误，程序无法继续运行 |

### 8.2 结构化日志

```go
import "github.com/zeromicro/go-zero/core/logx"

// 使用结构化日志
logx.Infow("user created",
    logx.Field("user_id", user.ID),
    logx.Field("email", user.Email),
)

logx.Errorw("create order failed",
    logx.Field("order_id", orderID),
    logx.Field("error", err.Error()),
)

// 带 context 的日志（自动包含 trace_id）
logx.WithContext(ctx).Infow("request processed",
    logx.Field("duration_ms", duration.Milliseconds()),
)
```

### 8.3 日志内容规范

```go
// 正确 - 有意义的日志
logx.Infow("order payment completed",
    logx.Field("order_id", order.ID),
    logx.Field("amount", order.Amount),
    logx.Field("payment_method", order.PaymentMethod),
)

// 错误 - 无意义的日志
log.Println("here")
log.Println("error:", err)
```

---

## 九、性能优化

### 9.1 内存优化

```go
// 预分配 slice 容量
users := make([]User, 0, len(userIDs))

// 使用 strings.Builder 拼接字符串
var builder strings.Builder
for _, s := range strings {
    builder.WriteString(s)
}
result := builder.String()

// 使用 sync.Pool 复用对象
var bufferPool = sync.Pool{
    New: func() interface{} {
        return new(bytes.Buffer)
    },
}

func GetBuffer() *bytes.Buffer {
    return bufferPool.Get().(*bytes.Buffer)
}

func PutBuffer(buf *bytes.Buffer) {
    buf.Reset()
    bufferPool.Put(buf)
}
```

### 9.2 避免常见陷阱

```go
// 避免在循环中创建 slice
// 错误
for i := 0; i < n; i++ {
    data := make([]byte, 1024)  // 每次循环都分配
    process(data)
}

// 正确
data := make([]byte, 1024)
for i := 0; i < n; i++ {
    process(data)
}

// 避免 defer 在循环中
// 错误
for _, file := range files {
    f, _ := os.Open(file)
    defer f.Close()  // 循环结束才关闭
}

// 正确
for _, file := range files {
    func() {
        f, _ := os.Open(file)
        defer f.Close()
        process(f)
    }()
}
```

---

## 十、代码审查检查清单

提交代码前检查：

- [ ] 代码已通过 `go fmt` 格式化
- [ ] 代码已通过 `go vet` 检查
- [ ] 命名符合规范
- [ ] 有必要的注释
- [ ] 错误已正确处理
- [ ] 无并发安全问题
- [ ] 有对应的单元测试
- [ ] 测试覆盖率 >= 60%
- [ ] 无硬编码配置
- [ ] 日志规范使用

---

**相关文档**:
- 《API 设计规范》ZL-TECH-001
- 《Git 工作流规范》ZL-TECH-005
- 《代码审查规范》ZL-TECH-006
