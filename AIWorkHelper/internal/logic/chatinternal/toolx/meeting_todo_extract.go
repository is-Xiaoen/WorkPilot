package toolx

import (
	"AIWrokHelper/internal/svc"
	"AIWrokHelper/pkg/jsonparser"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/zeromicro/go-zero/core/logx"
)

// MeetingTodoExtract 会议待办提取工具
// 从会议记录中提取待办事项，识别责任人和截止时间
type MeetingTodoExtract struct {
	svc          *svc.ServiceContext
	outputparser jsonparser.Structured
}

// MeetingTodoItem 单个会议待办项
type MeetingTodoItem struct {
	Title       string `json:"title"`        // 任务标题
	Description string `json:"description"`  // 任务描述
	Assignee    string `json:"assignee"`     // 责任人
	Deadline    string `json:"deadline"`     // 截止时间描述
	Priority    string `json:"priority"`     // 优先级：high/medium/low
	Context     string `json:"context"`      // 上下文：为什么需要做这个任务
}

// MeetingTodoExtractResult 会议待办提取结果
type MeetingTodoExtractResult struct {
	MeetingTitle string            `json:"meeting_title"` // 来源会议
	ExtractedAt  string            `json:"extracted_at"`  // 提取时间
	TodoItems    []MeetingTodoItem `json:"todo_items"`    // 待办事项列表
	Notes        string            `json:"notes"`         // 备注说明
}

// NewMeetingTodoExtract 创建会议待办提取工具实例
func NewMeetingTodoExtract(svc *svc.ServiceContext) *MeetingTodoExtract {
	return &MeetingTodoExtract{
		svc: svc,
		outputparser: jsonparser.NewStructured([]jsonparser.ResponseSchema{
			{
				Name:        "meeting_title",
				Description: "会议主题",
			},
			{
				Name:        "todo_items",
				Description: "待办事项列表，每个待办包含 title(任务标题)、description(描述)、assignee(责任人)、deadline(截止时间描述)、priority(优先级:high/medium/low)、context(任务背景)",
				Type:        "[]object",
			},
			{
				Name:        "notes",
				Description: "额外备注或说明",
			},
		}),
	}
}

// Name 返回工具名称
func (t *MeetingTodoExtract) Name() string {
	return "meeting_todo_extract"
}

// Description 返回工具描述
func (t *MeetingTodoExtract) Description() string {
	return `会议待办提取工具。
从会议记录中识别并提取待办事项，支持识别责任人和截止时间。

输入参数：会议记录的完整文本内容

功能：
1. 识别会议中提到的所有任务/待办
2. 提取每个任务的责任人
3. 识别截止时间或期限
4. 评估任务优先级
5. 保留任务的上下文信息

使用场景：
- 用户说"提取会议中的待办事项"
- 用户说"把会议里的任务整理出来"
- 用户说"看看会议里有什么需要跟进的"
- 配合 todo_add 工具可以直接创建待办

输出格式：JSON格式的待办事项列表，包含详细信息。

提示：提取完成后，可以询问用户是否需要将这些待办添加到系统中。`
}

// Call 执行会议待办提取
func (t *MeetingTodoExtract) Call(ctx context.Context, input string) (string, error) {
	logx.WithContext(ctx).Infow("meeting_todo_extract start", logx.Field("input_length", len(input)))

	// 检查输入是否有效
	input = strings.TrimSpace(input)
	if len(input) < 30 {
		return "会议记录内容过短，无法提取有效的待办事项。", nil
	}

	// 构建提示词
	prompt := t.buildPrompt(input)

	// 调用 LLM 提取待办
	result, err := t.extractTodos(ctx, prompt)
	if err != nil {
		return "", fmt.Errorf("提取会议待办失败: %w", err)
	}

	// 解析并格式化输出
	formattedResult, err := t.formatResult(result)
	if err != nil {
		// 如果解析失败，直接返回原始结果
		return result, nil
	}

	logx.WithContext(ctx).Info("meeting_todo_extract completed")
	return formattedResult, nil
}

// buildPrompt 构建 LLM 提示词
func (t *MeetingTodoExtract) buildPrompt(meetingContent string) string {
	return fmt.Sprintf(`请从以下会议记录中提取所有待办事项。

## 会议记录内容
%s

## 提取要求
1. 识别所有明确或隐含的任务/待办事项
2. 对于每个待办，提取：
   - 任务标题（简洁明了）
   - 任务描述（具体内容）
   - 责任人（如果有明确指派）
   - 截止时间（如果有提及，保持原始描述如"下周五"、"月底前"）
   - 优先级（根据上下文判断：high/medium/low）
   - 任务背景（为什么需要做这个）

3. 关注以下类型的任务：
   - 明确分配给某人的任务
   - 提到"需要"、"要"、"应该"做的事
   - 决议中要求执行的事项
   - 跟进事项和后续行动

4. 如果没有发现待办事项，说明原因

## 输出格式
请输出JSON格式，包含 meeting_title、todo_items 数组和 notes。
todo_items 中每个对象包含：title, description, assignee, deadline, priority, context

示例格式：
{
  "meeting_title": "产品迭代讨论会",
  "todo_items": [
    {
      "title": "完成用户调研报告",
      "description": "整理上周用户访谈数据，形成分析报告",
      "assignee": "张三",
      "deadline": "本周五",
      "priority": "high",
      "context": "产品经理需要根据报告制定下个版本功能"
    }
  ],
  "notes": "共提取2个待办事项"
}`, meetingContent)
}

// extractTodos 调用 Eino LLM 提取待办
func (t *MeetingTodoExtract) extractTodos(ctx context.Context, prompt string) (string, error) {
	if t.svc.EinoLLM == nil {
		return "", fmt.Errorf("Eino LLM not initialized")
	}

	// 构建 Eino 消息格式
	messages := []*schema.Message{
		{Role: schema.User, Content: prompt},
	}

	// 调用 Eino LLM 生成响应
	// 温度 0.2：更低的温度，提高准确性
	resp, err := t.svc.EinoLLM.Generate(ctx, messages, model.WithTemperature(0.2))
	if err != nil {
		return "", err
	}

	return resp.Content, nil
}

// formatResult 格式化输出结果为用户友好的格式
// 返回的 Markdown 末尾嵌入原始 JSON，供 meeting.go:parseTodosResult 解析
func (t *MeetingTodoExtract) formatResult(rawResult string) (string, error) {
	// 尝试从原始结果中提取 JSON
	jsonStr := jsonparser.ExtractJSON(rawResult)
	if jsonStr == "" {
		return rawResult, fmt.Errorf("no JSON found in result")
	}

	// 解析 JSON
	var result MeetingTodoExtractResult
	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return rawResult, err
	}

	// 构建用户友好的输出格式
	var sb strings.Builder
	sb.WriteString("# 会议待办事项提取结果\n\n")

	if result.MeetingTitle != "" {
		sb.WriteString(fmt.Sprintf("**来源会议**: %s\n\n", result.MeetingTitle))
	}

	if len(result.TodoItems) == 0 {
		sb.WriteString("未从会议记录中发现明确的待办事项。\n")
		if result.Notes != "" {
			sb.WriteString(fmt.Sprintf("\n**备注**: %s\n", result.Notes))
		}
		// 即使没有待办，也嵌入 JSON 供解析
		sb.WriteString("\n\n<!--JSON_DATA\n```json\n")
		sb.WriteString(jsonStr)
		sb.WriteString("\n```\n-->\n")
		return sb.String(), nil
	}

	sb.WriteString(fmt.Sprintf("共提取 **%d** 个待办事项：\n\n", len(result.TodoItems)))

	for i, item := range result.TodoItems {
		// 优先级标识
		priorityIcon := "🔵" // medium
		switch item.Priority {
		case "high":
			priorityIcon = "🔴"
		case "low":
			priorityIcon = "🟢"
		}

		sb.WriteString(fmt.Sprintf("## %d. %s %s\n", i+1, priorityIcon, item.Title))

		if item.Description != "" && item.Description != item.Title {
			sb.WriteString(fmt.Sprintf("**描述**: %s\n", item.Description))
		}

		if item.Assignee != "" {
			sb.WriteString(fmt.Sprintf("**责任人**: %s\n", item.Assignee))
		}

		if item.Deadline != "" {
			sb.WriteString(fmt.Sprintf("**截止时间**: %s\n", item.Deadline))
		}

		if item.Context != "" {
			sb.WriteString(fmt.Sprintf("**背景**: %s\n", item.Context))
		}

		sb.WriteString("\n")
	}

	// 添加操作提示
	sb.WriteString("---\n")
	sb.WriteString("💡 如需将这些待办添加到系统，请使用 todo_add 工具，或直接告诉我\"帮我创建这些待办\"。\n")

	if result.Notes != "" {
		sb.WriteString(fmt.Sprintf("\n**备注**: %s\n", result.Notes))
	}

	// 嵌入原始 JSON 供 meeting.go:parseTodosResult 解析
	// 使用 HTML 注释包裹，前端渲染时不可见
	sb.WriteString("\n\n<!--JSON_DATA\n```json\n")
	sb.WriteString(jsonStr)
	sb.WriteString("\n```\n-->\n")

	return sb.String(), nil
}