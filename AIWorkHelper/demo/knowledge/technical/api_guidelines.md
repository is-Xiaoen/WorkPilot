# 智联科技 API 设计规范

**文档编号**: ZL-TECH-001
**版本**: V2.0
**生效日期**: 2024年1月1日
**适用范围**: 全体研发人员

---

## 一、概述

### 1.1 目的

本规范旨在统一公司 RESTful API 的设计风格，提高 API 的可读性、可维护性和一致性，便于前后端协作和第三方集成。

### 1.2 适用范围

- 所有对外开放的 API 接口
- 内部微服务间通信接口
- 移动端/Web 端 API 接口

---

## 二、URL 设计规范

### 2.1 基本原则

```
https://{domain}/api/{version}/{resource}
```

**示例**:
```
https://api.zhilian-tech.com/api/v1/users
https://api.zhilian-tech.com/api/v2/orders
```

### 2.2 资源命名

| 规则 | 正确示例 | 错误示例 |
|------|----------|----------|
| 使用名词复数 | /users | /user, /getUsers |
| 小写字母 | /user-profiles | /userProfiles |
| 连字符分隔 | /order-items | /order_items |
| 避免动词 | /users (POST 创建) | /createUser |

### 2.3 资源层级

```
# 获取用户列表
GET /api/v1/users

# 获取指定用户
GET /api/v1/users/{userId}

# 获取用户的订单列表
GET /api/v1/users/{userId}/orders

# 获取用户的指定订单
GET /api/v1/users/{userId}/orders/{orderId}
```

**层级深度**: 建议不超过 3 层，复杂关系使用查询参数：
```
# 推荐
GET /api/v1/orders?userId=123&status=pending

# 不推荐
GET /api/v1/users/123/orders/pending/items/active
```

### 2.4 版本控制

- 版本号放在 URL 路径中：`/api/v1/`, `/api/v2/`
- 主版本号变更表示不兼容更新
- 新版本上线后，旧版本至少保留 6 个月

---

## 三、HTTP 方法规范

### 3.1 方法定义

| 方法 | 用途 | 幂等性 | 安全性 |
|------|------|--------|--------|
| GET | 获取资源 | 是 | 是 |
| POST | 创建资源 | 否 | 否 |
| PUT | 全量更新资源 | 是 | 否 |
| PATCH | 部分更新资源 | 否 | 否 |
| DELETE | 删除资源 | 是 | 否 |

### 3.2 使用示例

```bash
# 获取用户列表
GET /api/v1/users

# 创建用户
POST /api/v1/users
Content-Type: application/json
{
    "name": "张三",
    "email": "zhangsan@example.com"
}

# 全量更新用户（需要传递所有字段）
PUT /api/v1/users/123
{
    "name": "张三",
    "email": "zhangsan_new@example.com",
    "phone": "13800138000"
}

# 部分更新用户（只更新指定字段）
PATCH /api/v1/users/123
{
    "email": "zhangsan_new@example.com"
}

# 删除用户
DELETE /api/v1/users/123
```

---

## 四、请求格式规范

### 4.1 请求头

| Header | 说明 | 必填 | 示例 |
|--------|------|------|------|
| Content-Type | 请求体格式 | 是 | application/json |
| Accept | 期望响应格式 | 否 | application/json |
| Authorization | 认证信息 | 视接口而定 | Bearer {token} |
| X-Request-ID | 请求追踪ID | 建议 | uuid |
| X-Client-Version | 客户端版本 | 建议 | 1.2.0 |

### 4.2 查询参数

#### 分页参数

| 参数 | 说明 | 默认值 | 示例 |
|------|------|--------|------|
| page | 页码 | 1 | ?page=2 |
| page_size | 每页数量 | 20 | ?page_size=50 |
| offset | 偏移量（可选） | 0 | ?offset=20 |
| limit | 限制数量（可选） | 20 | ?limit=50 |

**示例**:
```
GET /api/v1/users?page=2&page_size=20
```

#### 排序参数

| 参数 | 说明 | 示例 |
|------|------|------|
| sort | 排序字段 | ?sort=created_at |
| order | 排序方向 | ?order=desc |
| sort_by | 组合排序 | ?sort_by=-created_at,+name |

**组合排序说明**: `+` 表示升序，`-` 表示降序

#### 过滤参数

```
# 精确匹配
GET /api/v1/users?status=active

# 模糊匹配
GET /api/v1/users?name_like=张

# 范围查询
GET /api/v1/orders?created_at_gte=2024-01-01&created_at_lt=2024-02-01

# 多值查询
GET /api/v1/users?status_in=active,pending
```

### 4.3 请求体格式

统一使用 JSON 格式：

```json
{
    "name": "张三",
    "email": "zhangsan@example.com",
    "profile": {
        "age": 28,
        "department": "技术部"
    },
    "tags": ["developer", "team-lead"]
}
```

**命名规范**: 使用 snake_case（下划线命名）

---

## 五、响应格式规范

### 5.1 统一响应结构

```json
{
    "code": 0,
    "message": "success",
    "data": { },
    "timestamp": 1704067200000,
    "request_id": "550e8400-e29b-41d4-a716-446655440000"
}
```

### 5.2 成功响应

#### 列表响应

```json
{
    "code": 0,
    "message": "success",
    "data": {
        "list": [
            {"id": 1, "name": "张三"},
            {"id": 2, "name": "李四"}
        ],
        "pagination": {
            "page": 1,
            "page_size": 20,
            "total": 100,
            "total_pages": 5
        }
    }
}
```

#### 单个资源响应

```json
{
    "code": 0,
    "message": "success",
    "data": {
        "id": 1,
        "name": "张三",
        "email": "zhangsan@example.com",
        "created_at": "2024-01-01T10:00:00Z",
        "updated_at": "2024-01-15T14:30:00Z"
    }
}
```

#### 创建成功响应

```json
{
    "code": 0,
    "message": "用户创建成功",
    "data": {
        "id": 123,
        "name": "张三"
    }
}
```

### 5.3 HTTP 状态码

| 状态码 | 含义 | 使用场景 |
|--------|------|----------|
| 200 | OK | 请求成功 |
| 201 | Created | 资源创建成功 |
| 204 | No Content | 删除成功，无返回内容 |
| 400 | Bad Request | 请求参数错误 |
| 401 | Unauthorized | 未认证 |
| 403 | Forbidden | 无权限 |
| 404 | Not Found | 资源不存在 |
| 409 | Conflict | 资源冲突 |
| 422 | Unprocessable Entity | 语义错误 |
| 429 | Too Many Requests | 请求过于频繁 |
| 500 | Internal Server Error | 服务器内部错误 |

---

## 六、错误处理规范

### 6.1 错误响应格式

```json
{
    "code": 40001,
    "message": "参数验证失败",
    "data": null,
    "errors": [
        {
            "field": "email",
            "message": "邮箱格式不正确"
        },
        {
            "field": "phone",
            "message": "手机号不能为空"
        }
    ],
    "timestamp": 1704067200000,
    "request_id": "550e8400-e29b-41d4-a716-446655440000"
}
```

### 6.2 错误码规范

| 错误码范围 | 类型 | 示例 |
|------------|------|------|
| 0 | 成功 | 0 - 请求成功 |
| 10000-19999 | 系统错误 | 10001 - 服务不可用 |
| 20000-29999 | 认证授权 | 20001 - Token 过期 |
| 30000-39999 | 业务错误 | 30001 - 用户不存在 |
| 40000-49999 | 参数错误 | 40001 - 参数验证失败 |

### 6.3 常见错误码

| 错误码 | HTTP状态 | 说明 |
|--------|----------|------|
| 10001 | 500 | 服务内部错误 |
| 10002 | 503 | 服务暂时不可用 |
| 20001 | 401 | Token 无效或过期 |
| 20002 | 403 | 权限不足 |
| 30001 | 404 | 用户不存在 |
| 30002 | 409 | 用户已存在 |
| 40001 | 400 | 参数验证失败 |
| 40002 | 400 | 缺少必填参数 |

---

## 七、认证与安全

### 7.1 认证方式

**JWT Token 认证**:
```
Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...
```

**API Key 认证**（第三方接入）:
```
X-API-Key: sk_live_xxxxxxxxxxxx
```

### 7.2 安全规范

1. **HTTPS**: 所有 API 必须使用 HTTPS
2. **敏感数据**: 响应中不返回密码、Token 等敏感信息
3. **输入验证**: 所有输入参数必须验证和转义
4. **频率限制**: 实现 Rate Limiting，防止滥用
5. **日志脱敏**: 日志中隐藏敏感字段

### 7.3 频率限制

响应头返回限制信息：
```
X-RateLimit-Limit: 1000
X-RateLimit-Remaining: 950
X-RateLimit-Reset: 1704067200
```

超出限制时返回：
```json
{
    "code": 42901,
    "message": "请求过于频繁，请稍后重试",
    "data": {
        "retry_after": 60
    }
}
```

---

## 八、文档规范

### 8.1 接口文档要求

每个 API 必须包含：
- 接口描述
- 请求方法和 URL
- 请求参数说明
- 响应示例
- 错误码说明
- 权限要求

### 8.2 Swagger/OpenAPI 示例

```yaml
openapi: 3.0.0
info:
  title: 用户服务 API
  version: 1.0.0

paths:
  /api/v1/users:
    get:
      summary: 获取用户列表
      parameters:
        - name: page
          in: query
          schema:
            type: integer
            default: 1
      responses:
        200:
          description: 成功
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/UserListResponse'
```

---

## 九、最佳实践

### 9.1 设计原则

1. **一致性**: 保持 API 风格统一
2. **简洁性**: URL 和参数命名简洁明了
3. **可预测性**: 遵循 RESTful 约定
4. **向后兼容**: 新功能不破坏现有接口

### 9.2 性能优化

1. **字段过滤**: 支持 `fields` 参数选择返回字段
2. **数据压缩**: 支持 gzip 压缩
3. **缓存**: 合理使用 ETag 和 Cache-Control
4. **异步处理**: 耗时操作返回任务 ID

### 9.3 版本迁移

1. 新版本上线前发布迁移指南
2. 提供兼容层过渡
3. 设置合理的废弃时间表
4. 通过邮件通知使用方

---

## 十、审核检查清单

API 上线前需检查：

- [ ] URL 命名符合规范
- [ ] HTTP 方法使用正确
- [ ] 响应格式统一
- [ ] 错误码定义合理
- [ ] 参数验证完整
- [ ] 安全措施到位
- [ ] 文档完整准确
- [ ] 性能测试通过

---

**相关文档**:
- 《编码规范》ZL-TECH-002
- 《安全开发规范》ZL-TECH-003
- 《接口测试规范》ZL-TECH-004
