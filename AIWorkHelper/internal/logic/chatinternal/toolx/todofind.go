package toolx

import (
	"AIWrokHelper/internal/domain"
	"AIWrokHelper/internal/svc"
	"AIWrokHelper/pkg/curl"
	"AIWrokHelper/pkg/httpx"
	"AIWrokHelper/pkg/jsonparser"
	"AIWrokHelper/pkg/token"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// TodoFind 待办事项查询工具， 实现AI 代理的待办查找功能
type TodoFind struct {
	svc          *svc.ServiceContext   // 服务上下文
	outputparser jsonparser.Structured // 结构化输出解析器，解析AI输出为查询条件
}

// NewTodoFind 创建待办事项查询工具实例
func NewTodoFind(svc *svc.ServiceContext) *TodoFind {
	return &TodoFind{
		svc: svc,
		// 配置结构化输出解析器，定义查询条件的字段格式
		outputparser: jsonparser.NewStructured([]jsonparser.ResponseSchema{
			{
				Name:        "id",
				Description: "todo id",
				Type:        "string",
			},
			{
				Name:        "startTime",
				Description: "start time, data application time stamp, such as 1720921573. none is empty",
				Type:        "int64",
			},
			{
				Name:        "endTime",
				Description: "end time, data application time stamp, such as 1720921573. none is empty",
				Type:        "int64",
			},
			{
				Name:        "userId",
				Description: "user id",
				Type:        "string",
			},
		}),
	}
}

// Name 返回工具名称，用于AI代理识别
func (t *TodoFind) Name() string {
	return "todo_find"
}

// Description 返回工具描述和使用说明，包含输出格式指令
func (t *TodoFind) Description() string {
	return `
	a todo find interface.
	use when you need to find, query, search or list todos.
	use when user asks: "我的待办", "查询待办", "有哪些待办", "待办事项", "find my todos", etc.
	If user doesn't provide specific conditions (id, startTime, endTime), query all todos by leaving those fields empty.
	If the condition is null, return {}
	keep Chinese output.` + t.outputparser.GetFormatInstructions()
	/*	一个用于查找待办事项的接口。
		当您需要查找、查询、搜索或列出待办事项时使用此接口。
		当用户询问：“我的待办事项”、“查询待办事项”、“有哪些待办事项”、“待办事项”、“查找我的待办事项”等时使用此接口。
		如果用户未提供特定条件（如 id、开始时间、结束时间），则将这些字段留空以查询所有待办事项。
		如果条件为空，则返回 {}。
		保持中文输出。
		输出应为按照以下格式编排的 Markdown 代码片段：
			```json
			%s
			```
	*/
}

// Call 执行待办事项查询操作
func (t *TodoFind) Call(ctx context.Context, input string) (string, error) {
	// 解析AI输入为查询条件
	out, err := t.outputparser.Parse(input)
	if err != nil {
		return "", err
	}

	// 构建查询参数
	data := out.(map[string]any)
	if data == nil {
		data = make(map[string]any)
	}
	data["userId"] = token.GetUId(ctx) // 设置当前用户ID
	data["count"] = 10                 // 设置查询数量限制
	conversionTime("startTime", data)  // 转换开始时间格式
	conversionTime("endTime", data)    // 转换结束时间格式

	// 调用API查询待办事项
	res, err := curl.GetRequest(token.GetTokenStr(ctx), t.svc.Config.Host+"/v1/todo/list", data)
	if err != nil {
		return "", err
	}

	// 解析API响应并格式化输出
	return t.formatTodoList(res)
}

// conversionTime 转换时间字段格式，将float64转换为int64
func conversionTime(filed string, data map[string]any) {
	if v, ok := data[filed]; ok {
		tmp := v.(float64)
		data[filed] = int64(tmp)
	}
}

// formatTodoList 格式化待办列表输出
func (t *TodoFind) formatTodoList(res []byte) (string, error) {
	// 解析HTTP响应
	var apiResponse httpx.Response
	if err := json.Unmarshal(res, &apiResponse); err != nil {
		return "", err
	}

	// 检查响应状态码
	if apiResponse.Code != 200 {
		return "", errors.New(apiResponse.Msg)
	}

	// 解析待办列表数据
	var listResp domain.TodoListResp
	dataBytes, err := json.Marshal(apiResponse.Data)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(dataBytes, &listResp); err != nil {
		return "", err
	}

	// 如果没有待办事项
	if listResp.List == nil || len(listResp.List) == 0 {
		return "您当前没有待办事项。", nil
	}

	// 格式化输出待办列表
	var result strings.Builder
	result.WriteString("您的待办事项:\n\n")

	for i, todo := range listResp.List {
		// 格式化序号和标题
		result.WriteString(fmt.Sprintf("%d. %s\n", i+1, todo.Title))

		// 格式化状态
		result.WriteString(fmt.Sprintf("   状态: %s\n", getTodoStatusName(todo.TodoStatus)))

		// 格式化截止时间
		result.WriteString(fmt.Sprintf("   截止时间: %s\n", formatTodoTimestamp(todo.DeadlineAt)))

		// 如果有描述则显示
		if todo.Desc != "" {
			result.WriteString(fmt.Sprintf("   描述: %s\n", todo.Desc))
		}

		result.WriteString("\n")
	}

	return result.String(), nil
}

// getTodoStatusName 获取待办状态名称
// PENDING(1, "待处理"), IN_PROGRESS(2, "进行中"), FINISHED(3, "已完成"),
// CANCELLED(4, "已取消"), TIMEOUT(5, "已超时")
func getTodoStatusName(status int) string {
	switch status {
	case 1:
		return "待处理"
	case 2:
		return "进行中"
	case 3:
		return "已完成"
	case 4:
		return "已取消"
	case 5:
		return "已超时"
	default:
		return "未知状态"
	}
}

// formatTodoTimestamp 格式化待办时间戳
func formatTodoTimestamp(timestamp int64) string {
	if timestamp == 0 {
		return "未设置"
	}
	t := time.Unix(timestamp, 0)
	return t.Format("2006-01-02 15:04")
}
