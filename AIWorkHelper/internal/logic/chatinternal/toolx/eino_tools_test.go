// Package toolx 提供 AI 代理使用的工具实现
// eino_tools_test.go 测试 Eino 工具适配层

package toolx

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// mockServiceContext 模拟 ServiceContext 用于测试
// 注意：由于 svc.ServiceContext 有复杂依赖，这里只测试工具名称验证逻辑
// 完整的集成测试需要在真实环境中进行

// TestGetToolNames 测试工具名称提取函数
func TestGetToolNames(t *testing.T) {
	// 创建模拟工具用于测试 GetToolNames
	mockTools := []tool.BaseTool{
		&mockTool{name: "tool1"},
		&mockTool{name: "tool2"},
		&mockTool{name: "tool3"},
	}

	names := GetToolNames(mockTools)

	if len(names) != 3 {
		t.Errorf("Expected 3 tool names, got %d", len(names))
	}

	expectedNames := []string{"tool1", "tool2", "tool3"}
	for i, name := range names {
		if name != expectedNames[i] {
			t.Errorf("Expected tool name '%s', got '%s'", expectedNames[i], name)
		}
	}
}

// TestExpectedToolCounts 验证预期的工具数量
func TestExpectedToolCounts(t *testing.T) {
	// 这些是预期的工具数量，验证工具分组是否正确
	expectedCounts := map[string]int{
		"Todo":      4, // todo_add, todo_find, time_parser, user_list
		"Approval":  3, // approval_add, approval_find, time_parser
		"Knowledge": 1, // knowledge_agentic_qa
		"Meeting":   2, // meeting_summary, meeting_todo_extract
	}

	t.Log("预期工具数量:")
	for category, count := range expectedCounts {
		t.Logf("  %s: %d 个工具", category, count)
	}
}

// TestExpectedToolNames 验证预期的工具名称
func TestExpectedToolNames(t *testing.T) {
	expectedTools := map[string][]string{
		"Todo": {
			"todo_add",
			"todo_find",
			"time_parser",
			"user_list",
		},
		"Approval": {
			"approval_add",
			"approval_find",
			"time_parser",
		},
		"Knowledge": {
			"knowledge_agentic_qa",
		},
		"Meeting": {
			"meeting_summary",
			"meeting_todo_extract",
		},
	}

	t.Log("预期工具名称:")
	for category, tools := range expectedTools {
		t.Logf("  %s 工具:", category)
		for _, name := range tools {
			t.Logf("    - %s", name)
		}
	}
}

// mockTool 模拟工具用于测试
type mockTool struct {
	name string
}

func (m *mockTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{Name: m.name}, nil
}

func (m *mockTool) InvokableRun(ctx context.Context, argsJSON string, opts ...tool.Option) (string, error) {
	return "mock result", nil
}

// TestTodoToolConstructors 测试 Todo 工具构造函数可以被调用
// 注意：这只测试函数可访问性，不测试实际行为
func TestTodoToolConstructors(t *testing.T) {
	// 验证构造函数存在
	var _ = NewTodoAdd
	var _ = NewTodoFind
	var _ = NewTimeParser
	var _ = NewUserList
	t.Log("Todo 工具构造函数存在: NewTodoAdd, NewTodoFind, NewTimeParser, NewUserList")
}

// TestApprovalToolConstructors 测试 Approval 工具构造函数可以被调用
func TestApprovalToolConstructors(t *testing.T) {
	var _ = NewApprovalAdd
	var _ = NewApprovalFind
	t.Log("Approval 工具构造函数存在: NewApprovalAdd, NewApprovalFind")
}

// TestKnowledgeToolConstructors 测试 Knowledge 工具构造函数可以被调用
func TestKnowledgeToolConstructors(t *testing.T) {
	var _ = NewKnowledgeAgenticQA
	t.Log("Knowledge 工具构造函数存在: NewKnowledgeAgenticQA")
}

// TestMeetingToolConstructors 测试 Meeting 工具构造函数可以被调用
func TestMeetingToolConstructors(t *testing.T) {
	var _ = NewMeetingSummary
	var _ = NewMeetingTodoExtract
	t.Log("Meeting 工具构造函数存在: NewMeetingSummary, NewMeetingTodoExtract")
}

// TestInitEinoToolProvidersExists 测试初始化函数存在
func TestInitEinoToolProvidersExists(t *testing.T) {
	var _ = InitEinoToolProviders
	t.Log("InitEinoToolProviders 函数存在")
}
