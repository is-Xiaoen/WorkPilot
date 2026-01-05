// Package toolx 提供 AI 代理使用的工具实现
// eino_tools.go 提供将纯文本输入工具适配为 Eino BaseTool 的辅助函数
//
// 使用方法：
// 1. 创建 ServiceContext 后，调用 InitEinoToolProviders(svc) 注册工具提供者
// 2. 调用 svc.GetTodoTools() 等方法获取工具

package toolx

import (
	"AIWrokHelper/internal/svc"
	einoTool "AIWrokHelper/pkg/eino/tool"

	"github.com/cloudwego/eino/components/tool"
)

// InitEinoToolProviders 初始化 Eino 工具提供者
// 必须在使用 GetXxxTools 之前调用此函数
// 此函数用于打破 svc 和 toolx 之间的循环依赖
func InitEinoToolProviders(svc *svc.ServiceContext) {
	svc.SetToolProviders(
		func() []tool.BaseTool { return newTodoEinoTools(svc) },
		func() []tool.BaseTool { return newApprovalEinoTools(svc) },
		func() []tool.BaseTool { return newKnowledgeEinoTools(svc) },
		func() []tool.BaseTool { return newMeetingEinoTools(svc) },
	)
}

// newTodoEinoTools 创建待办事项相关的 Eino 工具列表
// 包含：todo_add, todo_find, time_parser, user_list
// 这些工具用于 Todo Agent 执行待办事项的增删改查操作
func newTodoEinoTools(svc *svc.ServiceContext) []tool.BaseTool {
	// 创建纯文本输入工具实例
	textInputTools := []einoTool.TextInputTool{
		NewTodoAdd(svc),    // 添加待办
		NewTodoFind(svc),   // 查询待办
		NewTimeParser(svc), // 时间解析（用于将自然语言时间转换为时间戳）
		NewUserList(svc),   // 用户列表（用于将用户名转换为用户ID）
	}

	// 使用适配器批量转换为 Eino BaseTool
	return einoTool.AdaptTextInputTools(textInputTools)
}

// newApprovalEinoTools 创建审批相关的 Eino 工具列表
// 包含：approval_add, approval_find, time_parser
// 这些工具用于 Approval Agent 执行审批流程操作
func newApprovalEinoTools(svc *svc.ServiceContext) []tool.BaseTool {
	// 创建纯文本输入工具实例
	textInputTools := []einoTool.TextInputTool{
		NewApprovalAdd(svc),  // 创建审批（支持请假/补卡/外出等类型）
		NewApprovalFind(svc), // 查询审批
		NewTimeParser(svc),   // 时间解析（复用，用于审批时间处理）
	}

	// 使用适配器批量转换为 Eino BaseTool
	return einoTool.AdaptTextInputTools(textInputTools)
}

// newKnowledgeEinoTools 创建知识库检索相关的 Eino 工具列表
// 优先使用 Agentic RAG（knowledge_agentic_qa），具备以下优势：
// - 自主决策检索策略（向量/BM25/图谱/混合）
// - 查询优化（去噪、关键词提取、意图推断）
// - 多路检索 + RRF 融合
// - 质量评估与自动重试
//
// 如果 Agentic RAG 不可用，工具内部会自动降级到传统 RAG
func newKnowledgeEinoTools(svc *svc.ServiceContext) []tool.BaseTool {
	// 创建 Agentic RAG 问答工具
	agenticQA := NewKnowledgeAgenticQA(svc)

	// 使用适配器转换为 Eino BaseTool
	textInputTools := []einoTool.TextInputTool{
		agenticQA,
	}

	return einoTool.AdaptTextInputTools(textInputTools)
}

// newMeetingEinoTools 创建会议处理相关的 Eino 工具列表
// 包含：meeting_summary, meeting_todo_extract
// 这些工具用于 Meeting Agent 处理会议记录
func newMeetingEinoTools(svc *svc.ServiceContext) []tool.BaseTool {
	// 创建纯文本输入工具实例
	textInputTools := []einoTool.TextInputTool{
		NewMeetingSummary(svc),     // 生成会议纪要
		NewMeetingTodoExtract(svc), // 提取会议待办
	}

	// 使用适配器批量转换为 Eino BaseTool
	return einoTool.AdaptTextInputTools(textInputTools)
}

// GetToolNames 获取工具名称列表（用于测试和调试）
func GetToolNames(tools []tool.BaseTool) []string {
	names := make([]string, len(tools))
	for i, t := range tools {
		// 使用 context.Background() 获取工具信息
		info, err := t.Info(nil)
		if err == nil {
			names[i] = info.Name
		}
	}
	return names
}
