package observability

import (
	"context"
	"sync"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"AIWrokHelper/pkg/multi_agent"
)

// LoggingAgentCallback 使用 go-zero logx 记录结构化日志的回调实现
//
// 功能特点:
//   - 记录 Agent 启动/结束事件，包含 trace_id、agent_name、duration_ms
//   - 记录工具调用/结果事件，包含 tool_name、执行时间
//   - 自动截断过长的输入/输出内容
//   - 支持配置日志级别和最大内容长度
type LoggingAgentCallback struct {
	mu sync.Mutex

	// 配置项
	maxContentLen int  // 日志中内容的最大长度
	logInput      bool // 是否记录输入内容
	logOutput     bool // 是否记录输出内容

	// 追踪 Agent 开始时间
	agentStartTimes map[string]time.Time
	// 追踪 Tool 开始时间 (key: agentName:toolName)
	toolStartTimes map[string]time.Time
}

// LoggingOption 用于配置 LoggingAgentCallback
type LoggingOption func(*LoggingAgentCallback)

// WithMaxContentLen 设置日志中内容的最大长度
func WithMaxContentLen(maxLen int) LoggingOption {
	return func(l *LoggingAgentCallback) {
		if maxLen > 0 {
			l.maxContentLen = maxLen
		}
	}
}

// WithLogInput 设置是否记录输入内容
func WithLogInput(enabled bool) LoggingOption {
	return func(l *LoggingAgentCallback) {
		l.logInput = enabled
	}
}

// WithLogOutput 设置是否记录输出内容
func WithLogOutput(enabled bool) LoggingOption {
	return func(l *LoggingAgentCallback) {
		l.logOutput = enabled
	}
}

// NewLoggingAgentCallback 创建一个新的日志回调实例
func NewLoggingAgentCallback(opts ...LoggingOption) *LoggingAgentCallback {
	l := &LoggingAgentCallback{
		maxContentLen:   200,  // 默认最大 200 字符
		logInput:        true, // 默认记录输入
		logOutput:       true, // 默认记录输出
		agentStartTimes: make(map[string]time.Time),
		toolStartTimes:  make(map[string]time.Time),
	}

	for _, opt := range opts {
		opt(l)
	}

	return l
}

// OnAgentStart 当 Agent 开始执行时记录日志
func (l *LoggingAgentCallback) OnAgentStart(ctx context.Context, agentName string, input string) {
	traceID := GetTraceID(ctx)

	l.mu.Lock()
	l.agentStartTimes[agentName] = time.Now()
	l.mu.Unlock()

	fields := []logx.LogField{
		logx.Field("trace_id", traceID),
		logx.Field("agent_name", agentName),
		logx.Field("event", "agent_start"),
	}

	if l.logInput && input != "" {
		fields = append(fields, logx.Field("input", truncateString(input, l.maxContentLen)))
	}

	logx.WithContext(ctx).Infow("agent execution started", fields...)
}

// OnAgentEnd 当 Agent 结束执行时记录日志
func (l *LoggingAgentCallback) OnAgentEnd(ctx context.Context, agentName string, output string, err error) {
	traceID := GetTraceID(ctx)

	l.mu.Lock()
	startTime, ok := l.agentStartTimes[agentName]
	if ok {
		delete(l.agentStartTimes, agentName)
	}
	l.mu.Unlock()

	var durationMs int64
	if ok {
		durationMs = time.Since(startTime).Milliseconds()
	}

	fields := []logx.LogField{
		logx.Field("trace_id", traceID),
		logx.Field("agent_name", agentName),
		logx.Field("event", "agent_end"),
		logx.Field("duration_ms", durationMs),
		logx.Field("success", err == nil),
	}

	if l.logOutput && output != "" {
		fields = append(fields, logx.Field("output", truncateString(output, l.maxContentLen)))
	}

	if err != nil {
		fields = append(fields, logx.Field("error", err.Error()))
		logx.WithContext(ctx).Errorw("agent execution failed", fields...)
	} else {
		logx.WithContext(ctx).Infow("agent execution completed", fields...)
	}
}

// OnToolCall 当工具被调用时记录日志
func (l *LoggingAgentCallback) OnToolCall(ctx context.Context, agentName string, toolName string, input string) {
	traceID := GetTraceID(ctx)

	key := agentName + ":" + toolName
	l.mu.Lock()
	l.toolStartTimes[key] = time.Now()
	l.mu.Unlock()

	fields := []logx.LogField{
		logx.Field("trace_id", traceID),
		logx.Field("agent_name", agentName),
		logx.Field("tool_name", toolName),
		logx.Field("event", "tool_call"),
	}

	if l.logInput && input != "" {
		fields = append(fields, logx.Field("input", truncateString(input, l.maxContentLen)))
	}

	logx.WithContext(ctx).Infow("tool called", fields...)
}

// OnToolResult 当工具返回结果时记录日志
func (l *LoggingAgentCallback) OnToolResult(ctx context.Context, agentName string, toolName string, output string, err error) {
	traceID := GetTraceID(ctx)

	key := agentName + ":" + toolName
	l.mu.Lock()
	startTime, ok := l.toolStartTimes[key]
	if ok {
		delete(l.toolStartTimes, key)
	}
	l.mu.Unlock()

	var durationMs int64
	if ok {
		durationMs = time.Since(startTime).Milliseconds()
	}

	fields := []logx.LogField{
		logx.Field("trace_id", traceID),
		logx.Field("agent_name", agentName),
		logx.Field("tool_name", toolName),
		logx.Field("event", "tool_result"),
		logx.Field("duration_ms", durationMs),
		logx.Field("success", err == nil),
	}

	if l.logOutput && output != "" {
		fields = append(fields, logx.Field("output", truncateString(output, l.maxContentLen)))
	}

	if err != nil {
		fields = append(fields, logx.Field("error", err.Error()))
		logx.WithContext(ctx).Infow("tool execution failed", fields...)
	} else {
		logx.WithContext(ctx).Infow("tool execution completed", fields...)
	}
}

// 确保 LoggingAgentCallback 实现了 AgentCallback 接口
var _ multi_agent.AgentCallback = (*LoggingAgentCallback)(nil)
