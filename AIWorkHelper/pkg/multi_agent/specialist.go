package multi_agent

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/flow/agent"
	"github.com/cloudwego/eino/flow/agent/multiagent/host"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"
)

// SpecialistBuilder 用于构建 Specialist Agent
type SpecialistBuilder struct {
	chatModel    model.ToolCallingChatModel
	name         string
	description  string
	tools        []tool.BaseTool
	maxStep      int
	systemPrompt string
}

// NewSpecialistBuilder 创建 Specialist 构建器
func NewSpecialistBuilder(chatModel model.ToolCallingChatModel) *SpecialistBuilder {
	return &SpecialistBuilder{
		chatModel: chatModel,
		maxStep:   5, // 默认最大步数
	}
}

// WithName 设置 Specialist 名称
func (b *SpecialistBuilder) WithName(name string) *SpecialistBuilder {
	b.name = name
	return b
}

// WithDescription 设置 Specialist 描述
func (b *SpecialistBuilder) WithDescription(desc string) *SpecialistBuilder {
	b.description = desc
	return b
}

// WithTools 设置 Specialist 可用工具
func (b *SpecialistBuilder) WithTools(tools ...tool.BaseTool) *SpecialistBuilder {
	b.tools = append(b.tools, tools...)
	return b
}

// WithMaxStep 设置最大执行步数
func (b *SpecialistBuilder) WithMaxStep(maxStep int) *SpecialistBuilder {
	b.maxStep = maxStep
	return b
}

// WithSystemPrompt 设置系统提示词
func (b *SpecialistBuilder) WithSystemPrompt(prompt string) *SpecialistBuilder {
	b.systemPrompt = prompt
	return b
}

// Build 构建 Specialist
func (b *SpecialistBuilder) Build(ctx context.Context) (*host.Specialist, error) {
	if b.name == "" {
		return nil, fmt.Errorf("specialist name is required")
	}
	if b.chatModel == nil {
		return nil, fmt.Errorf("chat model is required")
	}

	// 如果有工具，使用 ReAct Agent
	if len(b.tools) > 0 {
		return b.buildReActSpecialist(ctx)
	}

	// 没有工具时，使用简单的 Chain 模式
	return b.buildSimpleSpecialist(ctx)
}

// buildReActSpecialist 构建基于 ReAct 的 Specialist
func (b *SpecialistBuilder) buildReActSpecialist(ctx context.Context) (*host.Specialist, error) {
	// 构建 ReAct Agent 配置
	agentConfig := &react.AgentConfig{
		ToolCallingModel: b.chatModel,
		ToolsConfig: compose.ToolsNodeConfig{
			Tools: b.tools,
		},
		MaxStep: b.maxStep,
	}

	// 添加系统提示词（如果有）
	if b.systemPrompt != "" {
		systemPrompt := b.systemPrompt // 捕获变量避免闭包问题
		agentConfig.MessageModifier = func(ctx context.Context, input []*schema.Message) []*schema.Message {
			systemMsg := &schema.Message{
				Role:    schema.System,
				Content: systemPrompt,
			}
			return append([]*schema.Message{systemMsg}, input...)
		}
	}

	// 创建 ReAct Agent
	reactAgent, err := react.NewAgent(ctx, agentConfig)
	if err != nil {
		return nil, fmt.Errorf("create react agent for %s: %w", b.name, err)
	}

	// 包装为 Specialist
	return &host.Specialist{
		AgentMeta: host.AgentMeta{
			Name:        b.name,
			IntendedUse: b.description,
		},
		// 使用 Invokable 模式（同步执行）
		Invokable: func(ctx context.Context, input []*schema.Message, opts ...agent.AgentOption) (*schema.Message, error) {
			return reactAgent.Generate(ctx, input, opts...)
		},
		// 使用 Streamable 模式（流式执行）
		Streamable: func(ctx context.Context, input []*schema.Message, opts ...agent.AgentOption) (*schema.StreamReader[*schema.Message], error) {
			return reactAgent.Stream(ctx, input, opts...)
		},
	}, nil
}

// buildSimpleSpecialist 构建简单的 Specialist（无工具）
func (b *SpecialistBuilder) buildSimpleSpecialist(ctx context.Context) (*host.Specialist, error) {
	// 使用 compose.Chain 创建简单的处理链
	chain := compose.NewChain[[]*schema.Message, *schema.Message]()

	// 添加系统提示词处理
	if b.systemPrompt != "" {
		chain.AppendLambda(compose.InvokableLambda(func(ctx context.Context, input []*schema.Message) ([]*schema.Message, error) {
			systemMsg := &schema.Message{
				Role:    schema.System,
				Content: b.systemPrompt,
			}
			return append([]*schema.Message{systemMsg}, input...), nil
		}))
	}

	// 添加 ChatModel 调用
	chain.AppendChatModel(b.chatModel)

	// 编译 Chain
	runner, err := chain.Compile(ctx)
	if err != nil {
		return nil, fmt.Errorf("compile chain for %s: %w", b.name, err)
	}

	return &host.Specialist{
		AgentMeta: host.AgentMeta{
			Name:        b.name,
			IntendedUse: b.description,
		},
		Invokable: func(ctx context.Context, input []*schema.Message, opts ...agent.AgentOption) (*schema.Message, error) {
			return runner.Invoke(ctx, input, agent.GetComposeOptions(opts...)...)
		},
	}, nil
}

// CreateTodoSpecialist 创建待办事项 Specialist
func CreateTodoSpecialist(ctx context.Context, chatModel model.ToolCallingChatModel, tools []tool.BaseTool) (*host.Specialist, error) {
	return NewSpecialistBuilder(chatModel).
		WithName(string(SpecialistTodo)).
		WithDescription(GetSpecialistDescription(SpecialistTodo)).
		WithTools(tools...).
		WithMaxStep(5).
		WithSystemPrompt(`你是待办事项管理专家。
你的职责是帮助用户管理待办事项，包括创建、查询、修改和完成任务。

工作原则：
1. 创建待办前，确认任务内容、截止时间、执行人等关键信息
2. 如果用户提及人名，先使用 user_list 工具查询用户ID
3. 时间表述需要使用 time_parser 工具转换为时间戳
4. 操作完成后，用简洁的中文告知用户结果
5. 如果缺少必要信息，主动询问用户`).
		Build(ctx)
}

// CreateKnowledgeSpecialist 创建知识库检索 Specialist
func CreateKnowledgeSpecialist(ctx context.Context, chatModel model.ToolCallingChatModel, tools []tool.BaseTool) (*host.Specialist, error) {
	return NewSpecialistBuilder(chatModel).
		WithName(string(SpecialistKnowledge)).
		WithDescription(GetSpecialistDescription(SpecialistKnowledge)).
		WithTools(tools...).
		WithMaxStep(8). // 知识检索可能需要更多步骤
		WithSystemPrompt(`你是企业知识库检索专家。
你的职责是帮助用户从知识库中检索信息，回答关于公司政策、规章制度、历史文档等问题。

工作原则：
1. 使用 Agentic RAG 或 GraphRAG 工具检索相关信息
2. 基于检索结果回答问题，不要编造信息
3. 如果检索结果不足以回答问题，诚实告知用户
4. 引用信息时，尽量标注来源
5. 对于复杂问题，可以进行多轮检索`).
		Build(ctx)
}

// CreateMeetingSpecialist 创建会议处理 Specialist
func CreateMeetingSpecialist(ctx context.Context, chatModel model.ToolCallingChatModel, tools []tool.BaseTool) (*host.Specialist, error) {
	return NewSpecialistBuilder(chatModel).
		WithName(string(SpecialistMeeting)).
		WithDescription(GetSpecialistDescription(SpecialistMeeting)).
		WithTools(tools...).
		WithMaxStep(5).
		WithSystemPrompt(`你是会议处理专家。
你的职责是帮助用户处理会议相关事务，包括生成会议纪要、提取会议待办、查询会议历史。

工作原则：
1. 生成会议纪要时，提取关键信息：参会人、主题、决议、待办
2. 提取待办时，明确责任人和截止时间
3. 保持纪要简洁明了，重点突出
4. 如果会议内容不完整，提示用户补充`).
		Build(ctx)
}

// CreateApprovalSpecialist 创建审批处理 Specialist
func CreateApprovalSpecialist(ctx context.Context, chatModel model.ToolCallingChatModel, tools []tool.BaseTool) (*host.Specialist, error) {
	return NewSpecialistBuilder(chatModel).
		WithName(string(SpecialistApproval)).
		WithDescription(GetSpecialistDescription(SpecialistApproval)).
		WithTools(tools...).
		WithMaxStep(5).
		WithSystemPrompt(`你是审批流程处理专家。
你的职责是帮助用户处理审批相关事务，包括查询审批状态、发起审批申请、查看审批历史。

工作原则：
1. 查询审批时，提供清晰的状态信息
2. 发起审批时，确认必要的信息已填写完整
3. 如果审批被驳回，告知用户原因
4. 复杂审批流程需要多步操作时，引导用户完成`).
		Build(ctx)
}

// CreateSpecialistFromConfig 从配置创建 Specialist
func CreateSpecialistFromConfig(ctx context.Context, chatModel model.ToolCallingChatModel, config SpecialistConfig) (*host.Specialist, error) {
	builder := NewSpecialistBuilder(chatModel).
		WithName(config.Name).
		WithDescription(config.Description).
		WithTools(config.Tools...)

	if config.MaxStep > 0 {
		builder.WithMaxStep(config.MaxStep)
	}
	if config.SystemPrompt != "" {
		builder.WithSystemPrompt(config.SystemPrompt)
	}

	return builder.Build(ctx)
}
