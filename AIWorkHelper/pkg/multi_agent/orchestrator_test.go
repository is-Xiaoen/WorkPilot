package multi_agent

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// MockChatModel 模拟 ToolCallingChatModel
type MockChatModel struct {
	responses    []*schema.Message
	responseIdx  int
	toolCalls    [][]schema.ToolCall
	toolCallIdx  int
	generateFunc func(ctx context.Context, input []*schema.Message) (*schema.Message, error)
}

func NewMockChatModel() *MockChatModel {
	return &MockChatModel{}
}

func (m *MockChatModel) WithResponse(msg *schema.Message) *MockChatModel {
	m.responses = append(m.responses, msg)
	return m
}

func (m *MockChatModel) WithToolCall(name, arguments string) *MockChatModel {
	toolCall := schema.ToolCall{
		ID:   fmt.Sprintf("call_%d", len(m.toolCalls)),
		Type: "function",
		Function: schema.FunctionCall{
			Name:      name,
			Arguments: arguments,
		},
	}
	m.toolCalls = append(m.toolCalls, []schema.ToolCall{toolCall})
	return m
}

func (m *MockChatModel) WithGenerateFunc(fn func(ctx context.Context, input []*schema.Message) (*schema.Message, error)) *MockChatModel {
	m.generateFunc = fn
	return m
}

func (m *MockChatModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if m.generateFunc != nil {
		return m.generateFunc(ctx, input)
	}

	// 检查是否有工具调用响应
	if m.toolCallIdx < len(m.toolCalls) {
		msg := &schema.Message{
			Role:      schema.Assistant,
			ToolCalls: m.toolCalls[m.toolCallIdx],
		}
		m.toolCallIdx++
		return msg, nil
	}

	// 返回普通响应
	if m.responseIdx < len(m.responses) {
		msg := m.responses[m.responseIdx]
		m.responseIdx++
		return msg, nil
	}

	return &schema.Message{
		Role:    schema.Assistant,
		Content: "Default mock response",
	}, nil
}

func (m *MockChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	// 简单实现：将 Generate 结果包装为流
	msg, err := m.Generate(ctx, input)
	if err != nil {
		return nil, err
	}

	reader, writer := schema.Pipe[*schema.Message](1)
	go func() {
		writer.Send(msg, nil)
		writer.Close()
	}()

	return reader, nil
}

func (m *MockChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

// Ensure MockChatModel implements model.ToolCallingChatModel
var _ model.ToolCallingChatModel = (*MockChatModel)(nil)

// MockTool 模拟工具
type MockTool struct {
	name   string
	desc   string
	result string
}

func NewMockTool(name, desc, result string) *MockTool {
	return &MockTool{name: name, desc: desc, result: result}
}

func (t *MockTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: t.name,
		Desc: t.desc,
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"input": {
				Type:     schema.String,
				Desc:     "Tool input",
				Required: true,
			},
		}),
	}, nil
}

func (t *MockTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	return t.result, nil
}

var _ tool.InvokableTool = (*MockTool)(nil)

// TestSpecialistBuilder 测试 Specialist 构建器
func TestSpecialistBuilder(t *testing.T) {
	ctx := context.Background()
	mockModel := NewMockChatModel().
		WithResponse(&schema.Message{Role: schema.Assistant, Content: "Test response"})

	t.Run("Build with tools", func(t *testing.T) {
		mockTool := NewMockTool("test_tool", "A test tool", "success")

		specialist, err := NewSpecialistBuilder(mockModel).
			WithName("test_specialist").
			WithDescription("A test specialist").
			WithTools(mockTool).
			WithMaxStep(5).
			Build(ctx)

		if err != nil {
			t.Fatalf("Failed to build specialist: %v", err)
		}

		if specialist.AgentMeta.Name != "test_specialist" {
			t.Errorf("Expected name 'test_specialist', got '%s'", specialist.AgentMeta.Name)
		}

		if specialist.AgentMeta.IntendedUse != "A test specialist" {
			t.Errorf("Expected description 'A test specialist', got '%s'", specialist.AgentMeta.IntendedUse)
		}

		if specialist.Invokable == nil {
			t.Error("Expected Invokable to be set")
		}
	})

	t.Run("Build without tools", func(t *testing.T) {
		specialist, err := NewSpecialistBuilder(mockModel).
			WithName("simple_specialist").
			WithDescription("A simple specialist without tools").
			WithSystemPrompt("You are a helpful assistant").
			Build(ctx)

		if err != nil {
			t.Fatalf("Failed to build specialist: %v", err)
		}

		if specialist.AgentMeta.Name != "simple_specialist" {
			t.Errorf("Expected name 'simple_specialist', got '%s'", specialist.AgentMeta.Name)
		}
	})

	t.Run("Build without name should fail", func(t *testing.T) {
		_, err := NewSpecialistBuilder(mockModel).
			WithDescription("A specialist without name").
			Build(ctx)

		if err == nil {
			t.Error("Expected error when building without name")
		}
	})

	t.Run("Build without model should fail", func(t *testing.T) {
		_, err := NewSpecialistBuilder(nil).
			WithName("test").
			Build(ctx)

		if err == nil {
			t.Error("Expected error when building without model")
		}
	})
}

// TestOrchestratorBuilder 测试编排器构建器
func TestOrchestratorBuilder(t *testing.T) {
	ctx := context.Background()
	mockModel := NewMockChatModel().
		WithResponse(&schema.Message{Role: schema.Assistant, Content: "Test response"})

	t.Run("Build with specialists", func(t *testing.T) {
		todoTool := NewMockTool("todo_add", "Add todo", "Todo added")
		knowledgeTool := NewMockTool("knowledge_search", "Search knowledge", "Found result")

		orchestrator, err := NewOrchestratorBuilder(mockModel).
			WithName("test-orchestrator").
			AddTodoSpecialist([]tool.BaseTool{todoTool}).
			AddKnowledgeSpecialist([]tool.BaseTool{knowledgeTool}).
			Build(ctx)

		if err != nil {
			t.Fatalf("Failed to build orchestrator: %v", err)
		}

		if orchestrator == nil {
			t.Fatal("Orchestrator should not be nil")
		}

		if orchestrator.GetMultiAgent() == nil {
			t.Error("MultiAgent should not be nil")
		}
	})

	t.Run("Build with custom host prompt", func(t *testing.T) {
		customPrompt := "You are a custom supervisor"

		orchestrator, err := NewOrchestratorBuilder(mockModel).
			WithName("custom-orchestrator").
			WithHostSystemPrompt(customPrompt).
			AddTodoSpecialist([]tool.BaseTool{NewMockTool("todo", "todo", "ok")}).
			Build(ctx)

		if err != nil {
			t.Fatalf("Failed to build orchestrator: %v", err)
		}

		if orchestrator.config.HostSystemPrompt != customPrompt {
			t.Errorf("Expected custom prompt, got '%s'", orchestrator.config.HostSystemPrompt)
		}
	})
}

// TestSpecialistDescriptions 测试预定义的 Specialist 描述
func TestSpecialistDescriptions(t *testing.T) {
	tests := []struct {
		specialistType SpecialistType
		expectNonEmpty bool
	}{
		{SpecialistTodo, true},
		{SpecialistKnowledge, true},
		{SpecialistMeeting, true},
		{SpecialistApproval, true},
		{SpecialistType("unknown"), true}, // 未知类型也有默认描述
	}

	for _, tt := range tests {
		t.Run(string(tt.specialistType), func(t *testing.T) {
			desc := GetSpecialistDescription(tt.specialistType)
			if tt.expectNonEmpty && desc == "" {
				t.Errorf("Expected non-empty description for %s", tt.specialistType)
			}
		})
	}
}

// TestDefaultHostSystemPrompt 测试默认的 Host 系统提示词
func TestDefaultHostSystemPrompt(t *testing.T) {
	if DefaultHostSystemPrompt == "" {
		t.Error("DefaultHostSystemPrompt should not be empty")
	}

	// 检查是否包含关键专家名称
	keywords := []string{"todo", "knowledge", "meeting", "approval"}
	for _, keyword := range keywords {
		if !containsString(DefaultHostSystemPrompt, keyword) {
			t.Errorf("DefaultHostSystemPrompt should mention '%s'", keyword)
		}
	}
}

// TestCreateSpecialistFunctions 测试预定义的 Specialist 创建函数
func TestCreateSpecialistFunctions(t *testing.T) {
	ctx := context.Background()
	mockModel := NewMockChatModel().
		WithResponse(&schema.Message{Role: schema.Assistant, Content: "Test"})

	t.Run("CreateTodoSpecialist", func(t *testing.T) {
		tools := []tool.BaseTool{NewMockTool("todo_add", "Add todo", "ok")}
		specialist, err := CreateTodoSpecialist(ctx, mockModel, tools)

		if err != nil {
			t.Fatalf("Failed to create todo specialist: %v", err)
		}

		if specialist.AgentMeta.Name != string(SpecialistTodo) {
			t.Errorf("Expected name '%s', got '%s'", SpecialistTodo, specialist.AgentMeta.Name)
		}
	})

	t.Run("CreateKnowledgeSpecialist", func(t *testing.T) {
		tools := []tool.BaseTool{NewMockTool("search", "Search", "ok")}
		specialist, err := CreateKnowledgeSpecialist(ctx, mockModel, tools)

		if err != nil {
			t.Fatalf("Failed to create knowledge specialist: %v", err)
		}

		if specialist.AgentMeta.Name != string(SpecialistKnowledge) {
			t.Errorf("Expected name '%s', got '%s'", SpecialistKnowledge, specialist.AgentMeta.Name)
		}
	})

	t.Run("CreateMeetingSpecialist", func(t *testing.T) {
		tools := []tool.BaseTool{NewMockTool("meeting_summary", "Summary", "ok")}
		specialist, err := CreateMeetingSpecialist(ctx, mockModel, tools)

		if err != nil {
			t.Fatalf("Failed to create meeting specialist: %v", err)
		}

		if specialist.AgentMeta.Name != string(SpecialistMeeting) {
			t.Errorf("Expected name '%s', got '%s'", SpecialistMeeting, specialist.AgentMeta.Name)
		}
	})

	t.Run("CreateApprovalSpecialist", func(t *testing.T) {
		tools := []tool.BaseTool{NewMockTool("approval_find", "Find", "ok")}
		specialist, err := CreateApprovalSpecialist(ctx, mockModel, tools)

		if err != nil {
			t.Fatalf("Failed to create approval specialist: %v", err)
		}

		if specialist.AgentMeta.Name != string(SpecialistApproval) {
			t.Errorf("Expected name '%s', got '%s'", SpecialistApproval, specialist.AgentMeta.Name)
		}
	})
}

// TestQuickCreateOrchestrator 测试快速创建函数
func TestQuickCreateOrchestrator(t *testing.T) {
	ctx := context.Background()
	mockModel := NewMockChatModel().
		WithResponse(&schema.Message{Role: schema.Assistant, Content: "Test"})

	todoTools := []tool.BaseTool{NewMockTool("todo", "todo", "ok")}
	knowledgeTools := []tool.BaseTool{NewMockTool("knowledge", "knowledge", "ok")}
	approvalTools := []tool.BaseTool{NewMockTool("approval", "approval", "ok")}

	orchestrator, err := QuickCreateOrchestrator(ctx, mockModel, todoTools, knowledgeTools, approvalTools)
	if err != nil {
		t.Fatalf("Failed to quick create orchestrator: %v", err)
	}

	if orchestrator == nil {
		t.Fatal("Orchestrator should not be nil")
	}
}

// TestAgentCallback 测试回调接口
func TestAgentCallback(t *testing.T) {
	callback := &DefaultAgentCallback{}

	// 这些方法应该不会 panic
	callback.OnAgentStart(context.Background(), "test", "input")
	callback.OnAgentEnd(context.Background(), "test", "output", nil)
	callback.OnToolCall(context.Background(), "test", "tool", "input")
	callback.OnToolResult(context.Background(), "test", "tool", "output", nil)
}

// TestMockTool 测试 MockTool 实现
func TestMockTool(t *testing.T) {
	ctx := context.Background()
	tool := NewMockTool("test_tool", "A test tool", "test result")

	info, err := tool.Info(ctx)
	if err != nil {
		t.Fatalf("Failed to get tool info: %v", err)
	}

	if info.Name != "test_tool" {
		t.Errorf("Expected name 'test_tool', got '%s'", info.Name)
	}

	args := map[string]string{"input": "test input"}
	argsJSON, _ := json.Marshal(args)

	result, err := tool.InvokableRun(ctx, string(argsJSON))
	if err != nil {
		t.Fatalf("Failed to run tool: %v", err)
	}

	if result != "test result" {
		t.Errorf("Expected 'test result', got '%s'", result)
	}
}

// 辅助函数
func containsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsStringHelper(s, substr))
}

func containsStringHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
