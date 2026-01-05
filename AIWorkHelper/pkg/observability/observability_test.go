package observability

import (
	"context"
	"errors"
	"testing"
	"time"
)

// ========================================
// TraceID 测试
// ========================================

func TestGetTraceID_WithExisting(t *testing.T) {
	ctx := WithTraceID(context.Background(), "test-trace-123")
	traceID := GetTraceID(ctx)

	if traceID != "test-trace-123" {
		t.Errorf("expected test-trace-123, got %s", traceID)
	}
}

func TestGetTraceID_WithoutExisting(t *testing.T) {
	ctx := context.Background()
	traceID := GetTraceID(ctx)

	if traceID == "" {
		t.Error("expected non-empty trace ID")
	}
	if len(traceID) != 8 {
		t.Errorf("expected 8 char trace ID, got %d chars", len(traceID))
	}
}

// ========================================
// LoggingAgentCallback 测试
// ========================================

func TestLoggingAgentCallback_NewWithDefaults(t *testing.T) {
	cb := NewLoggingAgentCallback()

	if cb.maxContentLen != 200 {
		t.Errorf("expected maxContentLen 200, got %d", cb.maxContentLen)
	}
	if !cb.logInput {
		t.Error("expected logInput to be true")
	}
	if !cb.logOutput {
		t.Error("expected logOutput to be true")
	}
}

func TestLoggingAgentCallback_NewWithOptions(t *testing.T) {
	cb := NewLoggingAgentCallback(
		WithMaxContentLen(500),
		WithLogInput(false),
		WithLogOutput(false),
	)

	if cb.maxContentLen != 500 {
		t.Errorf("expected maxContentLen 500, got %d", cb.maxContentLen)
	}
	if cb.logInput {
		t.Error("expected logInput to be false")
	}
	if cb.logOutput {
		t.Error("expected logOutput to be false")
	}
}

func TestLoggingAgentCallback_AgentLifecycle(t *testing.T) {
	cb := NewLoggingAgentCallback()
	ctx := context.Background()

	// 测试 Agent 生命周期不会 panic
	cb.OnAgentStart(ctx, "test-agent", "hello world")
	cb.OnAgentEnd(ctx, "test-agent", "response", nil)

	// 测试错误场景
	cb.OnAgentStart(ctx, "test-agent", "input")
	cb.OnAgentEnd(ctx, "test-agent", "", errors.New("test error"))
}

func TestLoggingAgentCallback_ToolLifecycle(t *testing.T) {
	cb := NewLoggingAgentCallback()
	ctx := context.Background()

	// 测试工具生命周期不会 panic
	cb.OnToolCall(ctx, "test-agent", "test-tool", `{"key": "value"}`)
	cb.OnToolResult(ctx, "test-agent", "test-tool", "tool output", nil)

	// 测试错误场景
	cb.OnToolCall(ctx, "test-agent", "test-tool", "input")
	cb.OnToolResult(ctx, "test-agent", "test-tool", "", errors.New("tool error"))
}

// ========================================
// MetricsAgentCallback 测试
// ========================================

func TestMetricsAgentCallback_NewWithDefaults(t *testing.T) {
	cb := NewMetricsAgentCallback()

	if cb.maxSamples != 1000 {
		t.Errorf("expected maxSamples 1000, got %d", cb.maxSamples)
	}
}

func TestMetricsAgentCallback_NewWithOptions(t *testing.T) {
	cb := NewMetricsAgentCallback(WithMaxSamples(100))

	if cb.maxSamples != 100 {
		t.Errorf("expected maxSamples 100, got %d", cb.maxSamples)
	}
}

func TestMetricsAgentCallback_AgentStats(t *testing.T) {
	cb := NewMetricsAgentCallback()
	ctx := context.Background()

	// 执行几次成功的 Agent 调用
	for i := 0; i < 5; i++ {
		cb.OnAgentStart(ctx, "test-agent", "input")
		time.Sleep(10 * time.Millisecond)
		cb.OnAgentEnd(ctx, "test-agent", "output", nil)
	}

	// 执行一次失败的调用
	cb.OnAgentStart(ctx, "test-agent", "input")
	cb.OnAgentEnd(ctx, "test-agent", "", errors.New("error"))

	stats := cb.GetAgentStats("test-agent")
	if stats == nil {
		t.Fatal("expected non-nil stats")
	}

	if stats.TotalCalls != 6 {
		t.Errorf("expected 6 total calls, got %d", stats.TotalCalls)
	}
	if stats.SuccessCount != 5 {
		t.Errorf("expected 5 success, got %d", stats.SuccessCount)
	}
	if stats.FailureCount != 1 {
		t.Errorf("expected 1 failure, got %d", stats.FailureCount)
	}
	// 成功率应该接近 0.833
	if stats.SuccessRate < 0.8 || stats.SuccessRate > 0.85 {
		t.Errorf("expected success rate ~0.833, got %f", stats.SuccessRate)
	}
}

func TestMetricsAgentCallback_ToolStats(t *testing.T) {
	cb := NewMetricsAgentCallback()
	ctx := context.Background()

	// 执行几次工具调用
	for i := 0; i < 3; i++ {
		cb.OnToolCall(ctx, "agent", "tool-a", "input")
		time.Sleep(5 * time.Millisecond)
		cb.OnToolResult(ctx, "agent", "tool-a", "output", nil)
	}

	cb.OnToolCall(ctx, "agent", "tool-b", "input")
	cb.OnToolResult(ctx, "agent", "tool-b", "", errors.New("error"))

	toolA := cb.GetToolStats("tool-a")
	toolB := cb.GetToolStats("tool-b")

	if toolA.TotalCalls != 3 {
		t.Errorf("tool-a: expected 3 calls, got %d", toolA.TotalCalls)
	}
	if toolB.TotalCalls != 1 {
		t.Errorf("tool-b: expected 1 call, got %d", toolB.TotalCalls)
	}
	if toolB.SuccessRate != 0.0 {
		t.Errorf("tool-b: expected 0 success rate, got %f", toolB.SuccessRate)
	}
}

func TestMetricsAgentCallback_Percentiles(t *testing.T) {
	cb := NewMetricsAgentCallback()
	ctx := context.Background()

	// 创建已知分布的数据
	durations := []time.Duration{
		10 * time.Millisecond,
		20 * time.Millisecond,
		30 * time.Millisecond,
		40 * time.Millisecond,
		50 * time.Millisecond,
		60 * time.Millisecond,
		70 * time.Millisecond,
		80 * time.Millisecond,
		90 * time.Millisecond,
		100 * time.Millisecond,
	}

	for _, d := range durations {
		cb.OnAgentStart(ctx, "perc-agent", "input")
		time.Sleep(d)
		cb.OnAgentEnd(ctx, "perc-agent", "output", nil)
	}

	stats := cb.GetAgentStats("perc-agent")
	if stats == nil {
		t.Fatal("expected stats")
	}

	// P50 应该在中间附近
	if stats.P50Duration < 40 || stats.P50Duration > 70 {
		t.Errorf("P50 unexpected: %d", stats.P50Duration)
	}

	// P95 应该接近较高值
	if stats.P95Duration < 80 {
		t.Errorf("P95 too low: %d", stats.P95Duration)
	}
}

func TestMetricsAgentCallback_Reset(t *testing.T) {
	cb := NewMetricsAgentCallback()
	ctx := context.Background()

	cb.OnAgentStart(ctx, "test-agent", "input")
	cb.OnAgentEnd(ctx, "test-agent", "output", nil)

	stats := cb.GetAgentStats("test-agent")
	if stats == nil || stats.TotalCalls == 0 {
		t.Fatal("expected stats before reset")
	}

	cb.Reset()

	stats = cb.GetAgentStats("test-agent")
	if stats != nil {
		t.Error("expected nil stats after reset")
	}
}

func TestMetricsAgentCallback_GetAllStats(t *testing.T) {
	cb := NewMetricsAgentCallback()
	ctx := context.Background()

	cb.OnAgentStart(ctx, "agent-1", "input")
	cb.OnAgentEnd(ctx, "agent-1", "output", nil)

	cb.OnAgentStart(ctx, "agent-2", "input")
	cb.OnAgentEnd(ctx, "agent-2", "output", nil)

	allStats := cb.GetAllAgentStats()
	if len(allStats) != 2 {
		t.Errorf("expected 2 agents, got %d", len(allStats))
	}
}

func TestMetricsAgentCallback_NonExistentAgent(t *testing.T) {
	cb := NewMetricsAgentCallback()

	stats := cb.GetAgentStats("non-existent")
	if stats != nil {
		t.Error("expected nil for non-existent agent")
	}
}

// ========================================
// CompositeCallback 测试
// ========================================

// mockCallback 用于测试的模拟回调
type mockCallback struct {
	agentStartCount  int
	agentEndCount    int
	toolCallCount    int
	toolResultCount  int
	lastAgentName    string
	lastToolName     string
}

func (m *mockCallback) OnAgentStart(ctx context.Context, agentName string, input string) {
	m.agentStartCount++
	m.lastAgentName = agentName
}

func (m *mockCallback) OnAgentEnd(ctx context.Context, agentName string, output string, err error) {
	m.agentEndCount++
}

func (m *mockCallback) OnToolCall(ctx context.Context, agentName string, toolName string, input string) {
	m.toolCallCount++
	m.lastToolName = toolName
}

func (m *mockCallback) OnToolResult(ctx context.Context, agentName string, toolName string, output string, err error) {
	m.toolResultCount++
}

func TestCompositeCallback_CallsAll(t *testing.T) {
	mock1 := &mockCallback{}
	mock2 := &mockCallback{}

	composite := NewCompositeCallback(mock1, mock2)
	ctx := context.Background()

	composite.OnAgentStart(ctx, "agent", "input")
	composite.OnToolCall(ctx, "agent", "tool", "input")
	composite.OnToolResult(ctx, "agent", "tool", "output", nil)
	composite.OnAgentEnd(ctx, "agent", "output", nil)

	// 验证两个回调都被调用
	if mock1.agentStartCount != 1 || mock2.agentStartCount != 1 {
		t.Error("OnAgentStart not called on all callbacks")
	}
	if mock1.agentEndCount != 1 || mock2.agentEndCount != 1 {
		t.Error("OnAgentEnd not called on all callbacks")
	}
	if mock1.toolCallCount != 1 || mock2.toolCallCount != 1 {
		t.Error("OnToolCall not called on all callbacks")
	}
	if mock1.toolResultCount != 1 || mock2.toolResultCount != 1 {
		t.Error("OnToolResult not called on all callbacks")
	}
}

func TestCompositeCallback_Add(t *testing.T) {
	mock1 := &mockCallback{}
	mock2 := &mockCallback{}

	composite := NewCompositeCallback(mock1)
	composite.Add(mock2)

	ctx := context.Background()
	composite.OnAgentStart(ctx, "agent", "input")

	if mock1.agentStartCount != 1 || mock2.agentStartCount != 1 {
		t.Error("Added callback not called")
	}
}

func TestCompositeCallback_Empty(t *testing.T) {
	composite := NewCompositeCallback()
	ctx := context.Background()

	// 不应该 panic
	composite.OnAgentStart(ctx, "agent", "input")
	composite.OnAgentEnd(ctx, "agent", "output", nil)
	composite.OnToolCall(ctx, "agent", "tool", "input")
	composite.OnToolResult(ctx, "agent", "tool", "output", nil)
}

// ========================================
// 辅助函数测试
// ========================================

func TestTruncateString(t *testing.T) {
	tests := []struct {
		input    string
		maxLen   int
		expected string
	}{
		{"short", 10, "short"},
		{"exactly10c", 10, "exactly10c"},
		{"this is a long string", 10, "this is..."},
		{"abc", 3, "abc"},
		{"abcd", 3, "abc"},
		{"", 10, ""},
	}

	for _, tt := range tests {
		result := truncateString(tt.input, tt.maxLen)
		if result != tt.expected {
			t.Errorf("truncateString(%q, %d) = %q, want %q",
				tt.input, tt.maxLen, result, tt.expected)
		}
	}
}

func TestCalculateAvg(t *testing.T) {
	tests := []struct {
		values   []int64
		expected int64
	}{
		{[]int64{10, 20, 30}, 20},
		{[]int64{100}, 100},
		{[]int64{}, 0},
		{[]int64{1, 2, 3, 4, 5}, 3},
	}

	for _, tt := range tests {
		result := calculateAvg(tt.values)
		if result != tt.expected {
			t.Errorf("calculateAvg(%v) = %d, want %d",
				tt.values, result, tt.expected)
		}
	}
}

func TestCalculatePercentile(t *testing.T) {
	values := []int64{10, 20, 30, 40, 50, 60, 70, 80, 90, 100}

	tests := []struct {
		percentile int
		minExpected int64
		maxExpected int64
	}{
		{50, 50, 60},
		{95, 90, 100},
		{99, 90, 100},
	}

	for _, tt := range tests {
		result := calculatePercentile(values, tt.percentile)
		if result < tt.minExpected || result > tt.maxExpected {
			t.Errorf("P%d = %d, expected between %d and %d",
				tt.percentile, result, tt.minExpected, tt.maxExpected)
		}
	}

	// 空数组
	if calculatePercentile([]int64{}, 50) != 0 {
		t.Error("expected 0 for empty slice")
	}
}

// ========================================
// AgentExecution/ToolExecution 类型测试
// ========================================

func TestAgentExecution(t *testing.T) {
	exec := &AgentExecution{
		TraceID:   "test-123",
		AgentName: "test-agent",
		StartTime: time.Now(),
		EndTime:   time.Now().Add(100 * time.Millisecond),
		Error:     nil,
	}

	if exec.DurationMs() < 100 {
		t.Errorf("expected duration >= 100ms, got %d", exec.DurationMs())
	}
	if !exec.Success() {
		t.Error("expected success")
	}

	exec.Error = errors.New("failed")
	if exec.Success() {
		t.Error("expected failure")
	}
}

func TestToolExecution(t *testing.T) {
	exec := &ToolExecution{
		TraceID:   "test-123",
		AgentName: "test-agent",
		ToolName:  "test-tool",
		StartTime: time.Now(),
		EndTime:   time.Now().Add(50 * time.Millisecond),
		Error:     nil,
	}

	if exec.DurationMs() < 50 {
		t.Errorf("expected duration >= 50ms, got %d", exec.DurationMs())
	}
	if !exec.Success() {
		t.Error("expected success")
	}
}
