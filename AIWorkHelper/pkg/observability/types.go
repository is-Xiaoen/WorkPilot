package observability

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// TraceID 上下文键类型
type traceIDKey struct{}

// WithTraceID 向 context 添加 trace_id
func WithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceIDKey{}, traceID)
}

// GetTraceID 从 context 获取 trace_id，如果不存在则生成一个新的
func GetTraceID(ctx context.Context) string {
	if v := ctx.Value(traceIDKey{}); v != nil {
		if traceID, ok := v.(string); ok && traceID != "" {
			return traceID
		}
	}
	return uuid.New().String()[:8] // 使用短 UUID
}

// AgentExecution 记录 Agent 执行的元数据
type AgentExecution struct {
	TraceID   string
	AgentName string
	StartTime time.Time
	EndTime   time.Time
	Input     string
	Output    string
	Error     error
	ToolCalls []ToolExecution
}

// Duration 返回执行耗时
func (e *AgentExecution) Duration() time.Duration {
	return e.EndTime.Sub(e.StartTime)
}

// DurationMs 返回执行耗时（毫秒）
func (e *AgentExecution) DurationMs() int64 {
	return e.Duration().Milliseconds()
}

// Success 返回是否执行成功
func (e *AgentExecution) Success() bool {
	return e.Error == nil
}

// ToolExecution 记录工具调用的元数据
type ToolExecution struct {
	TraceID   string
	AgentName string
	ToolName  string
	StartTime time.Time
	EndTime   time.Time
	Input     string
	Output    string
	Error     error
}

// Duration 返回执行耗时
func (t *ToolExecution) Duration() time.Duration {
	return t.EndTime.Sub(t.StartTime)
}

// DurationMs 返回执行耗时（毫秒）
func (t *ToolExecution) DurationMs() int64 {
	return t.Duration().Milliseconds()
}

// Success 返回是否执行成功
func (t *ToolExecution) Success() bool {
	return t.Error == nil
}

// truncateString 截断字符串以避免日志过长
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}
