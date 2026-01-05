package toolx

import (
	"AIWrokHelper/internal/domain"
	"AIWrokHelper/internal/svc"
	"AIWrokHelper/pkg/curl"
	"AIWrokHelper/pkg/jsonparser"
	"AIWrokHelper/pkg/token"
	"context"
	"encoding/json"
)

// TodoAdd 待办事项添加工具，实现AI代理的待办创建功能
type TodoAdd struct {
	svc          *svc.ServiceContext   // 服务上下文
	outputparser jsonparser.Structured // 结构化输出解析器，解析AI输出为结构化数据
}

// NewTodoAdd 创建待办事项添加工具实例
func NewTodoAdd(svc *svc.ServiceContext) *TodoAdd {
	return &TodoAdd{
		svc: svc,
		// 配置结构化输出解析器，定义待办事项的字段格式
		outputparser: jsonparser.NewStructured([]jsonparser.ResponseSchema{
			{
				Name:        "title",
				Description: "todo title",
			}, {
				Name:        "deadlineAt",
				Description: "the deadline Unix timestamp (in seconds). You MUST use the time_parser tool first to convert the user's time expression to a timestamp, then use the timestamp value returned by time_parser tool here.",
				Type:        "int64",
			}, { // 描述
				Name:        "desc",
				Description: "todo description",
			}, {
				Name:        "executeIds",
				Description: "list of participating users in the backlog. the data type is a set of string ids. none is empty",
				Type:        "[]string",
			},
		}),
	}
}

// Name 返回工具名称，用于AI代理识别
func (t *TodoAdd) Name() string {
	return "todo_add"
}

// Description 返回工具描述和使用说明，包含输出格式指令
func (t *TodoAdd) Description() string {
	template := `
	a todo add interface.
	use when you need to create a todo.
	IMPORTANT: if user mentions a person's name (like "王员工"), you MUST first use the user_list tool to query and get the user's ID, then use that ID in executeIds field.
	keep Chinese output.
` + t.outputparser.GetFormatInstructions()
	/*	一个待办事项添加接口。在需要创建待办事项时使用。
		重要提示：如果用户提及某人的名字（例如“王员工”），您必须首先使用“用户列表”工具进行查询并获取该用户的 ID，然后将该 ID 用于“执行 ID”字段。
		保持中文输出。
		输出应为按照以下格式编排的 Markdown 代码片段：
		```json
		%s
		```
	*/
	return template
}

// Call 执行待办事项创建操作
func (t *TodoAdd) Call(ctx context.Context, input string) (string, error) {
	// 解析AI输入为结构化数据
	data, err := t.outputparser.Parse(input)
	if err != nil {
		return "", err
	}

	// 调用API创建待办事项
	res, err := curl.PostRequest(token.GetTokenStr(ctx), t.svc.Config.Host+"/v1/todo", data)
	if err != nil {
		return "", err
	}

	// 解析API响应获取创建的待办ID
	var idResp domain.IdRespInfo
	if err := json.Unmarshal(res, &idResp); err != nil {
		return "", err
	}

	// 返回成功消息和创建的待办ID
	return Success + "\ncreated todo id : " + idResp.Data.Id, nil
}
