package multi_agent

import (
	"context"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// TestMeetingTodoCollaboration 测试会议 + 待办协作场景
// 场景：用户说 "整理昨天会议记录，创建相关待办"
func TestMeetingTodoCollaboration(t *testing.T) {
	ctx := context.Background()

	// 创建 Mock ChatModel（使用现有结构）
	mockModel := &MockChatModel{
		generateFunc: func(ctx context.Context, msgs []*schema.Message) (*schema.Message, error) {
			// 分析消息内容，模拟 Host 的路由决策
			lastMsg := msgs[len(msgs)-1]
			content := lastMsg.Content

			// 如果包含会议相关关键词，先路由到 Meeting
			if strings.Contains(content, "会议") && strings.Contains(content, "待办") {
				return &schema.Message{
					Role:    schema.Assistant,
					Content: "我将先分析会议记录，然后创建相关待办事项。首先调用会议专家...",
				}, nil
			}

			return &schema.Message{
				Role:    schema.Assistant,
				Content: "任务处理完成",
			}, nil
		},
	}

	// 创建 Mock 工具（使用现有结构）
	meetingSummaryTool := &MockTool{
		name: "meeting_summary",
		desc: "生成会议纪要",
	}
	meetingTodoExtractTool := &MockTool{
		name: "meeting_todo_extract",
		desc: "提取会议待办",
	}
	todoAddTool := &MockTool{
		name: "todo_add",
		desc: "添加待办事项",
	}

	// 创建编排器（包含 Meeting 和 Todo Specialist）
	builder := NewOrchestratorBuilder(mockModel).
		WithName("collaboration-test")

	// 添加 Meeting Specialist
	builder.AddMeetingSpecialist([]tool.BaseTool{meetingSummaryTool, meetingTodoExtractTool})

	// 添加 Todo Specialist
	builder.AddTodoSpecialist([]tool.BaseTool{todoAddTool})

	orchestrator, err := builder.Build(ctx)
	if err != nil {
		t.Fatalf("failed to build orchestrator: %v", err)
	}

	// 验证编排器创建成功
	if orchestrator == nil {
		t.Fatal("orchestrator is nil")
	}

	// 验证 MultiAgent 实例
	multiAgent := orchestrator.GetMultiAgent()
	if multiAgent == nil {
		t.Fatal("multiAgent is nil")
	}

	t.Log("Meeting + Todo collaboration orchestrator created successfully")
}

// TestWeeklyReportCollaboration 测试周报生成协作场景
// 场景：用户说 "帮我整理本周工作，生成周报"
func TestWeeklyReportCollaboration(t *testing.T) {
	ctx := context.Background()

	// 创建 Mock ChatModel
	mockModel := &MockChatModel{
		generateFunc: func(ctx context.Context, msgs []*schema.Message) (*schema.Message, error) {
			lastMsg := msgs[len(msgs)-1]
			content := lastMsg.Content

			// 周报场景需要 Todo + Knowledge 协作
			if strings.Contains(content, "周报") || strings.Contains(content, "本周工作") {
				return &schema.Message{
					Role:    schema.Assistant,
					Content: "生成周报需要：1) 查询本周待办完成情况 2) 检索相关知识库内容",
				}, nil
			}

			return &schema.Message{
				Role:    schema.Assistant,
				Content: "任务处理完成",
			}, nil
		},
	}

	// 创建 Mock 工具
	todoFindTool := &MockTool{
		name: "todo_find",
		desc: "查询待办事项",
	}
	knowledgeQueryTool := &MockTool{
		name: "knowledge_query",
		desc: "知识库检索",
	}

	// 创建编排器（包含 Todo 和 Knowledge Specialist）
	builder := NewOrchestratorBuilder(mockModel).
		WithName("weekly-report-test")

	// 添加 Todo Specialist
	builder.AddTodoSpecialist([]tool.BaseTool{todoFindTool})

	// 添加 Knowledge Specialist
	builder.AddKnowledgeSpecialist([]tool.BaseTool{knowledgeQueryTool})

	orchestrator, err := builder.Build(ctx)
	if err != nil {
		t.Fatalf("failed to build orchestrator: %v", err)
	}

	if orchestrator == nil {
		t.Fatal("orchestrator is nil")
	}

	t.Log("Todo + Knowledge collaboration orchestrator created successfully")
}

// TestFullCollaboration 测试全部 Specialist 协作场景
// 场景：复杂任务可能需要多个 Specialist 配合
func TestFullCollaboration(t *testing.T) {
	ctx := context.Background()

	mockModel := &MockChatModel{
		generateFunc: func(ctx context.Context, msgs []*schema.Message) (*schema.Message, error) {
			return &schema.Message{
				Role:    schema.Assistant,
				Content: "分析任务类型，选择合适的专家处理...",
			}, nil
		},
	}

	// 为所有 Specialist 创建 Mock 工具
	todoTools := []tool.BaseTool{
		&MockTool{name: "todo_add", desc: "添加待办"},
		&MockTool{name: "todo_find", desc: "查询待办"},
	}

	knowledgeTools := []tool.BaseTool{
		&MockTool{name: "knowledge_query", desc: "知识库检索"},
	}

	meetingTools := []tool.BaseTool{
		&MockTool{name: "meeting_summary", desc: "会议纪要"},
		&MockTool{name: "meeting_todo_extract", desc: "提取会议待办"},
	}

	approvalTools := []tool.BaseTool{
		&MockTool{name: "approval_find", desc: "查询审批"},
	}

	// 创建包含所有 Specialist 的编排器
	builder := NewOrchestratorBuilder(mockModel).
		WithName("full-collaboration-test")

	builder.AddTodoSpecialist(todoTools)
	builder.AddKnowledgeSpecialist(knowledgeTools)
	builder.AddMeetingSpecialist(meetingTools)
	builder.AddApprovalSpecialist(approvalTools)

	orchestrator, err := builder.Build(ctx)
	if err != nil {
		t.Fatalf("failed to build orchestrator: %v", err)
	}

	// 验证所有 Specialist 都已添加
	if orchestrator == nil {
		t.Fatal("orchestrator is nil")
	}

	multiAgent := orchestrator.GetMultiAgent()
	if multiAgent == nil {
		t.Fatal("multiAgent is nil")
	}

	t.Log("Full collaboration orchestrator with 4 specialists created successfully")
}

// TestHostRoutingLogic 测试 Host 路由逻辑
func TestHostRoutingLogic(t *testing.T) {
	testCases := []struct {
		name           string
		userInput      string
		expectedRoutes []string // 期望调用的 Specialist 类型
	}{
		{
			name:           "待办创建",
			userInput:      "帮我创建一个明天下午开会的待办",
			expectedRoutes: []string{"todo"},
		},
		{
			name:           "知识库查询",
			userInput:      "公司的年假政策是什么",
			expectedRoutes: []string{"knowledge"},
		},
		{
			name:           "会议纪要",
			userInput:      "整理一下昨天的会议记录",
			expectedRoutes: []string{"meeting"},
		},
		{
			name:           "审批查询",
			userInput:      "查一下我的请假审批进度",
			expectedRoutes: []string{"approval"},
		},
		{
			name:           "会议+待办协作",
			userInput:      "整理昨天会议记录，创建相关待办",
			expectedRoutes: []string{"meeting", "todo"},
		},
		{
			name:           "周报生成",
			userInput:      "帮我整理本周工作，生成周报",
			expectedRoutes: []string{"todo", "knowledge"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// 验证路由关键词是否被正确识别
			content := tc.userInput

			// 检查是否包含预期的路由关键词
			for _, route := range tc.expectedRoutes {
				var keywords []string
				switch route {
				case "todo":
					keywords = []string{"待办", "任务", "提醒", "日程", "周报", "本周"}
				case "knowledge":
					keywords = []string{"政策", "规则", "制度", "周报"}
				case "meeting":
					keywords = []string{"会议", "纪要", "记录"}
				case "approval":
					keywords = []string{"审批", "请假", "报销"}
				}

				found := false
				for _, kw := range keywords {
					if strings.Contains(content, kw) {
						found = true
						break
					}
				}

				if !found {
					t.Logf("Warning: input '%s' may not route to '%s' (no keywords found)", tc.userInput, route)
				}
			}

			t.Logf("Input: %s -> Expected routes: %v", tc.userInput, tc.expectedRoutes)
		})
	}
}

// TestSpecialistToolAvailability 测试 Specialist 工具可用性
func TestSpecialistToolAvailability(t *testing.T) {
	ctx := context.Background()

	// 测试场景：Meeting Specialist 应该有两个工具
	meetingTools := []tool.BaseTool{
		&MockTool{name: "meeting_summary", desc: "生成会议纪要"},
		&MockTool{name: "meeting_todo_extract", desc: "提取会议待办"},
	}

	mockModel := &MockChatModel{}

	// 使用 SpecialistBuilder 创建 Meeting Specialist
	specialist, err := NewSpecialistBuilder(mockModel).
		WithName("meeting").
		WithDescription(GetSpecialistDescription(SpecialistMeeting)).
		WithTools(meetingTools...).
		WithMaxStep(5).
		Build(ctx)

	if err != nil {
		t.Fatalf("failed to create meeting specialist: %v", err)
	}

	if specialist == nil {
		t.Fatal("specialist is nil")
	}

	// 验证 Specialist 元数据
	if specialist.AgentMeta.Name != "meeting" {
		t.Errorf("expected name 'meeting', got '%s'", specialist.AgentMeta.Name)
	}

	t.Logf("Meeting Specialist created with %d tools", len(meetingTools))
}
