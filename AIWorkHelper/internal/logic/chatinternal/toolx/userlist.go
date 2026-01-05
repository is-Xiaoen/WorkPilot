package toolx

import (
	"AIWrokHelper/internal/domain"
	"AIWrokHelper/internal/svc"
	"AIWrokHelper/pkg/token"
	"context"
	"encoding/json"
	"fmt"
)

// UserList 用户列表查询工具，实现AI代理的用户信息查询功能
type UserList struct {
	svc *svc.ServiceContext // 服务上下文
}

// NewUserList 创建用户列表查询工具实例
func NewUserList(svc *svc.ServiceContext) *UserList {
	return &UserList{svc: svc}
}

// Name 返回工具名称，用于AI代理识别
func (u *UserList) Name() string {
	return "user_list"
}

// Description 返回工具描述和使用说明
func (u *UserList) Description() string {
	return `
	a user list query interface.
	use when you need to find user information by name or get all users.
	this tool helps you convert user names to user IDs.
	input: JSON string with optional "name" field to filter by user name. example: {"name": "王员工"}
	if input is empty or {}, returns all active users.
	output: JSON array of users with fields: id (user ID string), name (user name), status (1=active, 0=disabled)
	keep Chinese output.
`
	/*	用户列表查询接口。
		当您需要通过用户名查找用户信息或获取所有用户时使用。
		此工具可帮助您将用户名转换为用户 ID。
		输入：包含可选“name”字段的 JSON 字符串，用于按用户名筛选。示例：{"name"： "王员工"}
		如果输入为空或 {}，则返回所有活跃用户。
		输出：包含以下字段的用户 JSON 数组：id（用户 ID 字符串）、name（用户名）、status（1=活跃，0=禁用）
		保持中文输出。
	*/
}

// Call 执行用户列表查询操作
func (u *UserList) Call(ctx context.Context, input string) (string, error) {
	// 解析输入参数
	var req domain.UserListReq
	if input != "" && input != "{}" {
		if err := json.Unmarshal([]byte(input), &req); err != nil {
			return "", fmt.Errorf("invalid input format: %w", err)
		}
	}

	// 设置默认分页参数
	if req.Page == 0 {
		req.Page = 1
	}
	if req.Count == 0 {
		req.Count = 100 // 查询前100个用户
	}

	// 查询用户列表
	users, _, err := u.svc.UserModel.List(ctx, &req)
	if err != nil {
		return "", fmt.Errorf("failed to query user list: %w", err)
	}

	// 构建返回结果
	type UserInfo struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Status int    `json:"status"` // 1=启用（在线），0=禁用（离线）
	}

	result := make([]UserInfo, 0, len(users))
	currentUserId := token.GetUId(ctx)

	for _, user := range users {
		// 跳过当前用户自己
		if user.ID.Hex() == currentUserId {
			continue
		}

		result = append(result, UserInfo{
			ID:     user.ID.Hex(),
			Name:   user.Name,
			Status: user.Status,
		})
	}

	// 将结果序列化为JSON
	jsonResult, err := json.Marshal(result)
	if err != nil {
		return "", fmt.Errorf("failed to serialize result: %w", err)
	}

	return Success + "\nuser list:\n" + string(jsonResult), nil
}
