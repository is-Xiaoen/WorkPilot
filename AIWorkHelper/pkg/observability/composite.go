package observability

import (
	"context"

	"AIWrokHelper/pkg/multi_agent"
)

// CompositeCallback 组合多个 AgentCallback，按顺序调用
//
// 使用场景:
//   - 同时启用日志记录和指标收集
//   - 添加自定义回调（如发送到监控系统）
type CompositeCallback struct {
	callbacks []multi_agent.AgentCallback
}

// NewCompositeCallback 创建一个组合回调
func NewCompositeCallback(callbacks ...multi_agent.AgentCallback) *CompositeCallback {
	return &CompositeCallback{
		callbacks: callbacks,
	}
}

// Add 添加一个回调
func (c *CompositeCallback) Add(callback multi_agent.AgentCallback) {
	c.callbacks = append(c.callbacks, callback)
}

// OnAgentStart 当 Agent 开始执行时调用所有回调
func (c *CompositeCallback) OnAgentStart(ctx context.Context, agentName string, input string) {
	for _, cb := range c.callbacks {
		cb.OnAgentStart(ctx, agentName, input)
	}
}

// OnAgentEnd 当 Agent 结束执行时调用所有回调
func (c *CompositeCallback) OnAgentEnd(ctx context.Context, agentName string, output string, err error) {
	for _, cb := range c.callbacks {
		cb.OnAgentEnd(ctx, agentName, output, err)
	}
}

// OnToolCall 当工具被调用时调用所有回调
func (c *CompositeCallback) OnToolCall(ctx context.Context, agentName string, toolName string, input string) {
	for _, cb := range c.callbacks {
		cb.OnToolCall(ctx, agentName, toolName, input)
	}
}

// OnToolResult 当工具返回结果时调用所有回调
func (c *CompositeCallback) OnToolResult(ctx context.Context, agentName string, toolName string, output string, err error) {
	for _, cb := range c.callbacks {
		cb.OnToolResult(ctx, agentName, toolName, output, err)
	}
}

// 确保 CompositeCallback 实现了 AgentCallback 接口
var _ multi_agent.AgentCallback = (*CompositeCallback)(nil)
