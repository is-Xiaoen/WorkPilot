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

// MeetingSummary 会议纪要生成工具
// 分析会议记录内容，生成结构化的会议纪要
type MeetingSummary struct {
	svc          *svc.ServiceContext
	outputparser jsonparser.Structured
}

// MeetingSummaryResult 会议纪要结构化结果
type MeetingSummaryResult struct {
	Title       string   `json:"title"`       // 会议主题
	Date        string   `json:"date"`        // 会议日期
	Duration    string   `json:"duration"`    // 会议时长
	Attendees   []string `json:"attendees"`   // 参会人员
	KeyPoints   []string `json:"key_points"`  // 讨论要点
	Decisions   []string `json:"decisions"`   // 决议事项
	ActionItems []string `json:"action_items"` // 待办事项（简要描述）
	Summary     string   `json:"summary"`     // 会议总结
}

// NewMeetingSummary 创建会议纪要生成工具实例
func NewMeetingSummary(svc *svc.ServiceContext) *MeetingSummary {
	return &MeetingSummary{
		svc: svc,
		outputparser: jsonparser.NewStructured([]jsonparser.ResponseSchema{
			{
				Name:        "title",
				Description: "会议主题/标题",
			},
			{
				Name:        "date",
				Description: "会议日期，格式：YYYY-MM-DD 或从内容中提取",
			},
			{
				Name:        "duration",
				Description: "会议时长，如\"1小时30分钟\"",
			},
			{
				Name:        "attendees",
				Description: "参会人员列表，JSON数组格式 [\"张三\", \"李四\"]",
				Type:        "[]string",
			},
			{
				Name:        "key_points",
				Description: "讨论要点列表，JSON数组格式",
				Type:        "[]string",
			},
			{
				Name:        "decisions",
				Description: "会议决议事项列表，JSON数组格式",
				Type:        "[]string",
			},
			{
				Name:        "action_items",
				Description: "待办事项简要列表，包含任务和责任人，JSON数组格式",
				Type:        "[]string",
			},
			{
				Name:        "summary",
				Description: "会议整体总结，2-3句话概括",
			},
		}),
	}
}

// Name 返回工具名称
func (t *MeetingSummary) Name() string {
	return "meeting_summary"
}

// Description 返回工具描述
func (t *MeetingSummary) Description() string {
	return `会议纪要生成工具。
用于分析会议记录（文本或PDF提取内容），生成结构化的会议纪要。

输入参数：会议记录的完整文本内容

功能：
1. 提取会议主题、日期、时长
2. 识别参会人员
3. 总结讨论要点
4. 提取决议事项
5. 识别待办任务
6. 生成会议总结

使用场景：
- 用户上传或粘贴会议记录时使用
- 用户说"整理会议纪要"、"生成会议摘要"时使用

注意：如果用户需要详细的待办事项（包含截止时间），请配合使用 meeting_todo_extract 工具。

` + t.outputparser.GetFormatInstructions()
}

// Call 执行会议纪要生成
func (t *MeetingSummary) Call(ctx context.Context, input string) (string, error) {
	logx.WithContext(ctx).Infow("meeting_summary start", logx.Field("input_length", len(input)))

	// 检查输入是否有效
	input = strings.TrimSpace(input)
	if len(input) < 50 {
		return "会议记录内容过短，请提供更完整的会议记录。", nil
	}

	// 构建提示词
	prompt := t.buildPrompt(input)

	// 调用 LLM 生成纪要
	result, err := t.generateSummary(ctx, prompt)
	if err != nil {
		return "", fmt.Errorf("生成会议纪要失败: %w", err)
	}

	// 解析并格式化输出
	formattedResult, err := t.formatResult(result)
	if err != nil {
		// 如果解析失败，直接返回原始结果
		return result, nil
	}

	logx.WithContext(ctx).Info("meeting_summary completed")
	return formattedResult, nil
}

// buildPrompt 构建 LLM 提示词
func (t *MeetingSummary) buildPrompt(meetingContent string) string {
	return fmt.Sprintf(`请分析以下会议记录，生成结构化的会议纪要。

## 会议记录内容
%s

## 分析要求
1. 提取会议主题（如果没有明确标题，根据内容总结一个）
2. 识别会议日期和时长（如果有）
3. 列出所有提到的参会人员
4. 总结3-5个关键讨论要点
5. 提取会议形成的决议
6. 识别待办事项（包含任务内容和负责人）
7. 撰写2-3句话的会议总结

## 输出格式
%s

请确保输出的JSON格式正确，数组类型的字段请使用JSON数组格式。`, meetingContent, t.outputparser.GetFormatInstructions())
}

// generateSummary 调用 Eino LLM 生成纪要
func (t *MeetingSummary) generateSummary(ctx context.Context, prompt string) (string, error) {
	if t.svc.EinoLLM == nil {
		return "", fmt.Errorf("Eino LLM not initialized")
	}

	// 构建 Eino 消息格式
	messages := []*schema.Message{
		{Role: schema.User, Content: prompt},
	}

	// 调用 Eino LLM 生成响应
	// 温度 0.3：降低随机性，提高输出一致性
	resp, err := t.svc.EinoLLM.Generate(ctx, messages, model.WithTemperature(0.3))
	if err != nil {
		return "", err
	}

	return resp.Content, nil
}

// formatResult 格式化输出结果为用户友好的格式
func (t *MeetingSummary) formatResult(rawResult string) (string, error) {
	// 尝试解析结构化输出
	data, err := t.outputparser.Parse(rawResult)
	if err != nil {
		return rawResult, err
	}

	// 从 map 转换为结构体
	jsonBytes, err := json.Marshal(data)
	if err != nil {
		return rawResult, err
	}

	var result MeetingSummaryResult
	if err := json.Unmarshal(jsonBytes, &result); err != nil {
		return rawResult, err
	}

	// 构建用户友好的输出格式
	var sb strings.Builder
	sb.WriteString("# 会议纪要\n\n")

	// 基本信息
	sb.WriteString(fmt.Sprintf("## 会议主题\n%s\n\n", result.Title))

	if result.Date != "" {
		sb.WriteString(fmt.Sprintf("**日期**: %s\n", result.Date))
	}
	if result.Duration != "" {
		sb.WriteString(fmt.Sprintf("**时长**: %s\n", result.Duration))
	}
	sb.WriteString("\n")

	// 参会人员
	if len(result.Attendees) > 0 {
		sb.WriteString("## 参会人员\n")
		sb.WriteString(strings.Join(result.Attendees, "、"))
		sb.WriteString("\n\n")
	}

	// 讨论要点
	if len(result.KeyPoints) > 0 {
		sb.WriteString("## 讨论要点\n")
		for i, point := range result.KeyPoints {
			sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, point))
		}
		sb.WriteString("\n")
	}

	// 决议事项
	if len(result.Decisions) > 0 {
		sb.WriteString("## 决议事项\n")
		for i, decision := range result.Decisions {
			sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, decision))
		}
		sb.WriteString("\n")
	}

	// 待办事项
	if len(result.ActionItems) > 0 {
		sb.WriteString("## 待办事项\n")
		for i, item := range result.ActionItems {
			sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, item))
		}
		sb.WriteString("\n")
	}

	// 会议总结
	if result.Summary != "" {
		sb.WriteString("## 会议总结\n")
		sb.WriteString(result.Summary)
		sb.WriteString("\n")
	}

	return sb.String(), nil
}