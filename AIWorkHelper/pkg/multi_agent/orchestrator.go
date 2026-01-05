package multi_agent

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/flow/agent"
	"github.com/cloudwego/eino/flow/agent/multiagent/host"
	"github.com/cloudwego/eino/schema"
	callbacksHelper "github.com/cloudwego/eino/utils/callbacks"
	"github.com/zeromicro/go-zero/core/logx"
)

// MultiAgentOrchestrator 实现 Multi-Agent 编排器
type MultiAgentOrchestrator struct {
	multiAgent *host.MultiAgent
	chatModel  model.ToolCallingChatModel
	config     *OrchestratorConfig
	callback   AgentCallback
}

// OrchestratorOption 定义编排器选项
type OrchestratorOption func(*MultiAgentOrchestrator)

// WithCallback 设置回调处理器
func WithCallback(cb AgentCallback) OrchestratorOption {
	return func(o *MultiAgentOrchestrator) {
		o.callback = cb
	}
}

// NewOrchestrator 创建 Multi-Agent 编排器
// 参数：
//   - ctx: 上下文
//   - config: 编排器配置
//   - opts: 可选配置
//
// 返回创建的编排器实例，如果创建失败返回错误
func NewOrchestrator(ctx context.Context, config *OrchestratorConfig, opts ...OrchestratorOption) (*MultiAgentOrchestrator, error) {
	if config == nil {
		return nil, fmt.Errorf("config is required")
	}
	if config.ChatModel == nil {
		return nil, fmt.Errorf("chat model is required")
	}

	orchestrator := &MultiAgentOrchestrator{
		chatModel: config.ChatModel,
		config:    config,
		callback:  &DefaultAgentCallback{},
	}

	// 应用选项
	for _, opt := range opts {
		opt(orchestrator)
	}

	// 创建 Host
	hostConfig := createHostConfig(config)

	// 创建 Specialists
	specialists, err := createSpecialists(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create specialists: %w", err)
	}

	// 创建 MultiAgent
	multiAgent, err := host.NewMultiAgent(ctx, &host.MultiAgentConfig{
		Host:        *hostConfig,
		Specialists: specialists,
	})
	if err != nil {
		return nil, fmt.Errorf("create multi-agent: %w", err)
	}

	orchestrator.multiAgent = multiAgent
	return orchestrator, nil
}

// createHostConfig 创建 Host 配置
func createHostConfig(config *OrchestratorConfig) *host.Host {
	systemPrompt := config.HostSystemPrompt
	if systemPrompt == "" {
		systemPrompt = DefaultHostSystemPrompt
	}

	return &host.Host{
		ToolCallingModel: config.ChatModel,
		SystemPrompt:     systemPrompt,
	}
}

// createSpecialists 创建所有 Specialist
// 支持可选 Specialist 的优雅降级：Required=false 的 Specialist 创建失败只记录日志
func createSpecialists(ctx context.Context, config *OrchestratorConfig) ([]*host.Specialist, error) {
	specialists := make([]*host.Specialist, 0, len(config.Specialists))

	for _, specConfig := range config.Specialists {
		specialist, err := CreateSpecialistFromConfig(ctx, config.ChatModel, specConfig)
		if err != nil {
			if specConfig.Required {
				// 必选 Specialist 失败，返回错误
				return nil, fmt.Errorf("create required specialist %s: %w", specConfig.Name, err)
			}
			// 可选 Specialist 失败，记录日志并继续
			logx.WithContext(ctx).Infow("[WARN] optional specialist creation failed, skipping",
				logx.Field("specialist", specConfig.Name),
				logx.Field("error", err),
			)
			continue
		}
		specialists = append(specialists, specialist)
	}

	// 至少需要一个 Specialist
	if len(specialists) == 0 {
		return nil, fmt.Errorf("no specialists created, at least one is required")
	}

	return specialists, nil
}

// Generate 同步生成回复
func (o *MultiAgentOrchestrator) Generate(ctx context.Context, messages []*schema.Message, opts ...agent.AgentOption) (*schema.Message, error) {
	// 如果配置了超时，应用超时控制
	if o.config.GenerateTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.config.GenerateTimeout)
		defer cancel()
	}

	// 记录开始
	if len(messages) > 0 {
		lastMsg := messages[len(messages)-1]
		o.callback.OnAgentStart(ctx, "supervisor", lastMsg.Content)
	}

	// 构建 Eino 原生回调获取 TokenUsage 和 Tool 调用信息
	einoHandler := o.buildEinoCallbackHandler(ctx)
	callbackOpt := agent.WithComposeOptions(compose.WithCallbacks(einoHandler))
	opts = append(opts, callbackOpt)

	// 调用 MultiAgent
	result, err := o.multiAgent.Generate(ctx, messages, opts...)

	// 记录结束
	if result != nil {
		o.callback.OnAgentEnd(ctx, "supervisor", result.Content, err)
	} else {
		o.callback.OnAgentEnd(ctx, "supervisor", "", err)
	}

	return result, err
}

// buildEinoCallbackHandler 构建 Eino 原生回调处理器
// 用于获取 TokenUsage 和 Tool 调用信息
func (o *MultiAgentOrchestrator) buildEinoCallbackHandler(ctx context.Context) callbacks.Handler {
	// Model 回调：获取 TokenUsage
	modelHandler := &callbacksHelper.ModelCallbackHandler{
		OnEnd: func(ctx context.Context, info *callbacks.RunInfo, output *model.CallbackOutput) context.Context {
			if output != nil && output.TokenUsage != nil {
				logx.WithContext(ctx).Infow("token usage",
					logx.Field("prompt_tokens", output.TokenUsage.PromptTokens),
					logx.Field("completion_tokens", output.TokenUsage.CompletionTokens),
					logx.Field("total_tokens", output.TokenUsage.TotalTokens),
				)
			}
			return ctx
		},
	}

	// Tool 回调：触发 AgentCallback.OnToolCall/OnToolResult
	toolHandler := &callbacksHelper.ToolCallbackHandler{
		OnStart: func(ctx context.Context, info *callbacks.RunInfo, input *tool.CallbackInput) context.Context {
			toolName := ""
			if info != nil {
				toolName = info.Name
			}
			o.callback.OnToolCall(ctx, "specialist", toolName, input.ArgumentsInJSON)
			return ctx
		},
		OnEnd: func(ctx context.Context, info *callbacks.RunInfo, output *tool.CallbackOutput) context.Context {
			toolName := ""
			if info != nil {
				toolName = info.Name
			}
			o.callback.OnToolResult(ctx, "specialist", toolName, output.Response, nil)
			return ctx
		},
	}

	return callbacksHelper.NewHandlerHelper().
		ChatModel(modelHandler).
		Tool(toolHandler).
		Handler()
}

// Stream 流式生成回复
func (o *MultiAgentOrchestrator) Stream(ctx context.Context, messages []*schema.Message, opts ...agent.AgentOption) (*schema.StreamReader[*schema.Message], error) {
	// 记录开始
	if len(messages) > 0 {
		lastMsg := messages[len(messages)-1]
		o.callback.OnAgentStart(ctx, "supervisor", lastMsg.Content)
	}

	return o.multiAgent.Stream(ctx, messages, opts...)
}

// GetMultiAgent 获取底层的 Eino MultiAgent 实例
func (o *MultiAgentOrchestrator) GetMultiAgent() *host.MultiAgent {
	return o.multiAgent
}

// OrchestratorBuilder 用于构建编排器的 Builder
type OrchestratorBuilder struct {
	chatModel        model.ToolCallingChatModel
	hostSystemPrompt string
	specialists      []SpecialistConfig
	name             string
	callback         AgentCallback
}

// NewOrchestratorBuilder 创建编排器构建器
func NewOrchestratorBuilder(chatModel model.ToolCallingChatModel) *OrchestratorBuilder {
	return &OrchestratorBuilder{
		chatModel:   chatModel,
		specialists: make([]SpecialistConfig, 0),
		name:        "enterprise-assistant",
	}
}

// WithHostSystemPrompt 设置 Host 系统提示词
func (b *OrchestratorBuilder) WithHostSystemPrompt(prompt string) *OrchestratorBuilder {
	b.hostSystemPrompt = prompt
	return b
}

// WithName 设置编排器名称
func (b *OrchestratorBuilder) WithName(name string) *OrchestratorBuilder {
	b.name = name
	return b
}

// WithCallback 设置回调处理器
func (b *OrchestratorBuilder) WithCallback(cb AgentCallback) *OrchestratorBuilder {
	b.callback = cb
	return b
}

// AddSpecialist 添加 Specialist 配置
func (b *OrchestratorBuilder) AddSpecialist(config SpecialistConfig) *OrchestratorBuilder {
	b.specialists = append(b.specialists, config)
	return b
}

// AddTodoSpecialist 添加待办事项 Specialist
func (b *OrchestratorBuilder) AddTodoSpecialist(tools []tool.BaseTool) *OrchestratorBuilder {
	return b.AddSpecialist(SpecialistConfig{
		Name:        string(SpecialistTodo),
		Description: GetSpecialistDescription(SpecialistTodo),
		Tools:       tools,
		MaxStep:     5,
		SystemPrompt: `你是待办事项管理专家。
你的职责是帮助用户管理待办事项，包括创建、查询、修改和完成任务。

工作原则：
1. 创建待办前，确认任务内容、截止时间、执行人等关键信息
2. 如果用户提及人名，先使用 user_list 工具查询用户ID
3. 时间表述需要使用 time_parser 工具转换为时间戳
4. 操作完成后，用简洁的中文告知用户结果
5. 如果缺少必要信息，主动询问用户`,
	})
}

// AddKnowledgeSpecialist 添加知识库 Specialist
func (b *OrchestratorBuilder) AddKnowledgeSpecialist(tools []tool.BaseTool) *OrchestratorBuilder {
	return b.AddSpecialist(SpecialistConfig{
		Name:        string(SpecialistKnowledge),
		Description: GetSpecialistDescription(SpecialistKnowledge),
		Tools:       tools,
		MaxStep:     8,
		SystemPrompt: `你是企业知识库检索专家。
你的职责是帮助用户从知识库中检索信息，回答关于公司政策、规章制度、历史文档等问题。

工作原则：
1. 使用 Agentic RAG 或 GraphRAG 工具检索相关信息
2. 基于检索结果回答问题，不要编造信息
3. 如果检索结果不足以回答问题，诚实告知用户
4. 引用信息时，尽量标注来源
5. 对于复杂问题，可以进行多轮检索`,
	})
}

// AddMeetingSpecialist 添加会议处理 Specialist
func (b *OrchestratorBuilder) AddMeetingSpecialist(tools []tool.BaseTool) *OrchestratorBuilder {
	return b.AddSpecialist(SpecialistConfig{
		Name:        string(SpecialistMeeting),
		Description: GetSpecialistDescription(SpecialistMeeting),
		Tools:       tools,
		MaxStep:     5,
		SystemPrompt: `你是会议处理专家。
你的职责是帮助用户处理会议相关事务，包括生成会议纪要、提取会议待办、查询会议历史。

工作原则：
1. 生成会议纪要时，提取关键信息：参会人、主题、决议、待办
2. 提取待办时，明确责任人和截止时间
3. 保持纪要简洁明了，重点突出
4. 如果会议内容不完整，提示用户补充`,
	})
}

// AddApprovalSpecialist 添加审批处理 Specialist
func (b *OrchestratorBuilder) AddApprovalSpecialist(tools []tool.BaseTool) *OrchestratorBuilder {
	return b.AddSpecialist(SpecialistConfig{
		Name:        string(SpecialistApproval),
		Description: GetSpecialistDescription(SpecialistApproval),
		Tools:       tools,
		MaxStep:     5,
		SystemPrompt: `你是审批流程处理专家。
你的职责是帮助用户处理审批相关事务，包括查询审批状态、发起审批申请、查看审批历史。

工作原则：
1. 查询审批时，提供清晰的状态信息
2. 发起审批时，确认必要的信息已填写完整
3. 如果审批被驳回，告知用户原因
4. 复杂审批流程需要多步操作时，引导用户完成`,
	})
}

// Build 构建编排器
func (b *OrchestratorBuilder) Build(ctx context.Context) (*MultiAgentOrchestrator, error) {
	config := &OrchestratorConfig{
		ChatModel:        b.chatModel,
		HostSystemPrompt: b.hostSystemPrompt,
		Specialists:      b.specialists,
		Name:             b.name,
	}

	opts := make([]OrchestratorOption, 0)
	if b.callback != nil {
		opts = append(opts, WithCallback(b.callback))
	}

	return NewOrchestrator(ctx, config, opts...)
}

// QuickCreateOrchestrator 快速创建编排器
// 这是一个便捷函数，用于在已有工具的情况下快速创建编排器
func QuickCreateOrchestrator(
	ctx context.Context,
	chatModel model.ToolCallingChatModel,
	todoTools []tool.BaseTool,
	knowledgeTools []tool.BaseTool,
	approvalTools []tool.BaseTool,
) (*MultiAgentOrchestrator, error) {
	builder := NewOrchestratorBuilder(chatModel)

	if len(todoTools) > 0 {
		builder.AddTodoSpecialist(todoTools)
	}
	if len(knowledgeTools) > 0 {
		builder.AddKnowledgeSpecialist(knowledgeTools)
	}
	if len(approvalTools) > 0 {
		builder.AddApprovalSpecialist(approvalTools)
	}

	return builder.Build(ctx)
}
