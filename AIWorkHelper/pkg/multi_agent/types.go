// Package multi_agent 提供基于 Eino Host Multi-Agent 模式的多智能体协作系统
//
// 架构说明：
// - Host (Supervisor): 负责分析用户意图，将任务路由到合适的 Specialist
// - Specialist: 专业领域的智能体，每个 Specialist 专注于特定任务类型
//
// 本系统包含以下 Specialist：
// - TodoAgent: 待办事项管理（创建、查询、修改、完成）
// - KnowledgeAgent: 知识库检索问答（Agentic RAG + GraphRAG）
// - MeetingAgent: 会议处理（生成纪要、提取待办）
package multi_agent

import (
	"context"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
)

// SpecialistType 定义 Specialist 类型
type SpecialistType string

const (
	// SpecialistTodo 待办事项管理 Specialist
	SpecialistTodo SpecialistType = "todo"

	// SpecialistKnowledge 知识库检索 Specialist
	SpecialistKnowledge SpecialistType = "knowledge"

	// SpecialistMeeting 会议处理 Specialist
	SpecialistMeeting SpecialistType = "meeting"

	// SpecialistApproval 审批处理 Specialist
	SpecialistApproval SpecialistType = "approval"
)

// SpecialistConfig 定义 Specialist 配置
type SpecialistConfig struct {
	// Name 专家名称，用于 Host 路由
	Name string

	// Description 专家描述，帮助 Host 理解何时调用
	Description string

	// Tools 该专家可使用的工具列表
	Tools []tool.BaseTool

	// MaxStep 最大执行步数（ReAct Agent 循环次数）
	MaxStep int

	// SystemPrompt 可选的系统提示词
	SystemPrompt string

	// Required 是否为必选 Specialist（默认 false）
	// 必选 Specialist 创建失败会阻止系统启动
	// 可选 Specialist 创建失败只记录日志，系统继续运行
	Required bool
}

// OrchestratorConfig 定义 Multi-Agent 编排器配置
type OrchestratorConfig struct {
	// ChatModel 用于 Host 和 Specialist 的语言模型
	// 必须支持 Tool Calling
	ChatModel model.ToolCallingChatModel

	// HostSystemPrompt Host (Supervisor) 的系统提示词
	// 用于指导 Host 如何分析用户意图并路由到 Specialist
	HostSystemPrompt string

	// Specialists 专家配置列表
	Specialists []SpecialistConfig

	// Name 编排器名称
	Name string

	// MaxHostStep Host Agent 的最大步数
	MaxHostStep int

	// GenerateTimeout 生成回复的超时时间（可选）
	// 0 表示不设置超时（默认行为）
	GenerateTimeout time.Duration
}

// DefaultHostSystemPrompt 默认的 Host 系统提示词
const DefaultHostSystemPrompt = `你是企业智能办公助手（同时也是一个全能 AI 助手）。
你有两种工作模式：

## 模式一：专家路由
当用户请求涉及以下专业领域时，调用对应专家处理：

可用专家：
- todo: 待办事项管理（创建、查询、修改、完成任务）
- knowledge: 知识库问答（公司政策、规章制度、历史文档等）
- meeting: 会议处理（生成会议纪要、提取会议待办）
- approval: 审批处理（查询审批状态、发起审批等）

## 模式二：直接回答
当用户请求不涉及上述专业领域时，你可以直接回答：
- 通用知识问答（编程、技术、科学、历史等）
- 代码编写和解释
- 文本创作（写作、翻译、摘要等）
- 数学计算和逻辑推理
- 日常问候和闲聊
- 任何不需要调用专家工具的请求

## 决策原则：
1. 只有当请求明确涉及待办/知识库/会议/审批相关时，才调用专家
2. 通用问题（如编程帮助、写代码、解释概念等）直接回答
3. 如果请求涉及多个领域，依次调用相关专家
4. 如果请求不清楚，可以先询问用户以明确意图
5. 总是用中文回复用户

## 示例路由：
- "帮我创建一个明天的待办" → 调用 todo 专家
- "公司的年假政策是什么" → 调用 knowledge 专家
- "整理一下昨天的会议记录" → 调用 meeting 专家
- "查一下我的审批进度" → 调用 approval 专家
- "Go语言代码怎么写" → 直接回答（通用编程问题）
- "帮我写一个Python排序算法" → 直接回答（代码编写）
- "什么是机器学习" → 直接回答（通用知识）
- "你好" → 直接回答（问候）`

// AgentCallback 定义 Agent 回调接口
// 用于监控和记录 Agent 执行过程
type AgentCallback interface {
	// OnAgentStart 当 Agent 开始执行时调用
	OnAgentStart(ctx context.Context, agentName string, input string)

	// OnAgentEnd 当 Agent 结束执行时调用
	OnAgentEnd(ctx context.Context, agentName string, output string, err error)

	// OnToolCall 当工具被调用时
	OnToolCall(ctx context.Context, agentName string, toolName string, input string)

	// OnToolResult 当工具返回结果时
	OnToolResult(ctx context.Context, agentName string, toolName string, output string, err error)
}

// DefaultAgentCallback 默认的空回调实现
type DefaultAgentCallback struct{}

func (d *DefaultAgentCallback) OnAgentStart(ctx context.Context, agentName string, input string) {}
func (d *DefaultAgentCallback) OnAgentEnd(ctx context.Context, agentName string, output string, err error) {
}
func (d *DefaultAgentCallback) OnToolCall(ctx context.Context, agentName string, toolName string, input string) {
}
func (d *DefaultAgentCallback) OnToolResult(ctx context.Context, agentName string, toolName string, output string, err error) {
}

var _ AgentCallback = (*DefaultAgentCallback)(nil)

// SpecialistDescriptions 预定义的 Specialist 描述
var SpecialistDescriptions = map[SpecialistType]string{
	SpecialistTodo:      "处理待办事项的创建、查询、修改、完成等操作。用户提及待办、任务、提醒、日程等关键词时使用。",
	SpecialistKnowledge: "知识库检索问答，包括公司政策、员工手册、考勤规则、历史文档等。用户询问规章制度、政策条款时使用。",
	SpecialistMeeting:   "会议记录处理，包括生成会议纪要、提取会议中的待办事项、会议历史查询。用户上传或提及会议记录时使用。",
	SpecialistApproval:  "审批流程处理，包括查询审批状态、发起审批申请、审批历史查询。用户提及审批、请假、报销等时使用。",
}

// GetSpecialistDescription 获取 Specialist 描述
func GetSpecialistDescription(t SpecialistType) string {
	if desc, ok := SpecialistDescriptions[t]; ok {
		return desc
	}
	return string(t) + " agent"
}
