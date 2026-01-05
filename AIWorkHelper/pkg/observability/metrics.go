package observability

import (
	"context"
	"sort"
	"sync"
	"time"

	"AIWrokHelper/pkg/multi_agent"
)

// MetricsAgentCallback 收集 Agent 执行指标的回调实现
//
// 功能特点:
//   - 记录响应时间，计算 P50/P95/P99 百分位
//   - 统计工具调用次数（按 agent 和 tool 分类）
//   - 统计成功/失败率
//   - 线程安全，支持并发访问
//   - 支持重置指标（用于定期汇报）
type MetricsAgentCallback struct {
	mu sync.RWMutex

	// Agent 执行指标
	agentStats map[string]*AgentStats

	// Tool 执行指标 (key: toolName)
	toolStats map[string]*ToolStats

	// 追踪 Agent 开始时间
	agentStartTimes map[string]time.Time
	// 追踪 Tool 开始时间 (key: agentName:toolName)
	toolStartTimes map[string]time.Time

	// 配置项
	maxSamples int // 保留的最大样本数（用于计算百分位）
}

// AgentStats 单个 Agent 的统计信息
type AgentStats struct {
	Name         string
	TotalCalls   int64
	SuccessCount int64
	FailureCount int64
	Durations    []int64 // 执行时间样本（毫秒）
}

// ToolStats 单个工具的统计信息
type ToolStats struct {
	Name         string
	TotalCalls   int64
	SuccessCount int64
	FailureCount int64
	Durations    []int64 // 执行时间样本（毫秒）
}

// MetricsOption 用于配置 MetricsAgentCallback
type MetricsOption func(*MetricsAgentCallback)

// WithMaxSamples 设置保留的最大样本数
func WithMaxSamples(n int) MetricsOption {
	return func(m *MetricsAgentCallback) {
		if n > 0 {
			m.maxSamples = n
		}
	}
}

// NewMetricsAgentCallback 创建一个新的指标收集回调实例
func NewMetricsAgentCallback(opts ...MetricsOption) *MetricsAgentCallback {
	m := &MetricsAgentCallback{
		agentStats:      make(map[string]*AgentStats),
		toolStats:       make(map[string]*ToolStats),
		agentStartTimes: make(map[string]time.Time),
		toolStartTimes:  make(map[string]time.Time),
		maxSamples:      1000, // 默认保留 1000 个样本
	}

	for _, opt := range opts {
		opt(m)
	}

	return m
}

// OnAgentStart 当 Agent 开始执行时记录开始时间
func (m *MetricsAgentCallback) OnAgentStart(ctx context.Context, agentName string, input string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.agentStartTimes[agentName] = time.Now()
}

// OnAgentEnd 当 Agent 结束执行时更新统计信息
func (m *MetricsAgentCallback) OnAgentEnd(ctx context.Context, agentName string, output string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	startTime, ok := m.agentStartTimes[agentName]
	if ok {
		delete(m.agentStartTimes, agentName)
	}

	stats, exists := m.agentStats[agentName]
	if !exists {
		stats = &AgentStats{
			Name:      agentName,
			Durations: make([]int64, 0, m.maxSamples),
		}
		m.agentStats[agentName] = stats
	}

	stats.TotalCalls++
	if err != nil {
		stats.FailureCount++
	} else {
		stats.SuccessCount++
	}

	if ok {
		durationMs := time.Since(startTime).Milliseconds()
		if len(stats.Durations) < m.maxSamples {
			stats.Durations = append(stats.Durations, durationMs)
		} else {
			// 使用滑动窗口，替换最旧的样本
			copy(stats.Durations, stats.Durations[1:])
			stats.Durations[len(stats.Durations)-1] = durationMs
		}
	}
}

// OnToolCall 当工具被调用时记录开始时间
func (m *MetricsAgentCallback) OnToolCall(ctx context.Context, agentName string, toolName string, input string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := agentName + ":" + toolName
	m.toolStartTimes[key] = time.Now()
}

// OnToolResult 当工具返回结果时更新统计信息
func (m *MetricsAgentCallback) OnToolResult(ctx context.Context, agentName string, toolName string, output string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := agentName + ":" + toolName
	startTime, ok := m.toolStartTimes[key]
	if ok {
		delete(m.toolStartTimes, key)
	}

	stats, exists := m.toolStats[toolName]
	if !exists {
		stats = &ToolStats{
			Name:      toolName,
			Durations: make([]int64, 0, m.maxSamples),
		}
		m.toolStats[toolName] = stats
	}

	stats.TotalCalls++
	if err != nil {
		stats.FailureCount++
	} else {
		stats.SuccessCount++
	}

	if ok {
		durationMs := time.Since(startTime).Milliseconds()
		if len(stats.Durations) < m.maxSamples {
			stats.Durations = append(stats.Durations, durationMs)
		} else {
			copy(stats.Durations, stats.Durations[1:])
			stats.Durations[len(stats.Durations)-1] = durationMs
		}
	}
}

// GetAgentStats 获取指定 Agent 的统计信息
func (m *MetricsAgentCallback) GetAgentStats(agentName string) *AgentMetrics {
	m.mu.RLock()
	defer m.mu.RUnlock()

	stats, exists := m.agentStats[agentName]
	if !exists {
		return nil
	}

	return m.calculateAgentMetrics(stats)
}

// GetAllAgentStats 获取所有 Agent 的统计信息
func (m *MetricsAgentCallback) GetAllAgentStats() map[string]*AgentMetrics {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make(map[string]*AgentMetrics)
	for name, stats := range m.agentStats {
		result[name] = m.calculateAgentMetrics(stats)
	}
	return result
}

// GetToolStats 获取指定工具的统计信息
func (m *MetricsAgentCallback) GetToolStats(toolName string) *ToolMetrics {
	m.mu.RLock()
	defer m.mu.RUnlock()

	stats, exists := m.toolStats[toolName]
	if !exists {
		return nil
	}

	return m.calculateToolMetrics(stats)
}

// GetAllToolStats 获取所有工具的统计信息
func (m *MetricsAgentCallback) GetAllToolStats() map[string]*ToolMetrics {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make(map[string]*ToolMetrics)
	for name, stats := range m.toolStats {
		result[name] = m.calculateToolMetrics(stats)
	}
	return result
}

// Reset 重置所有统计信息
func (m *MetricsAgentCallback) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.agentStats = make(map[string]*AgentStats)
	m.toolStats = make(map[string]*ToolStats)
	m.agentStartTimes = make(map[string]time.Time)
	m.toolStartTimes = make(map[string]time.Time)
}

// AgentMetrics 计算后的 Agent 指标
type AgentMetrics struct {
	Name         string  `json:"name"`
	TotalCalls   int64   `json:"total_calls"`
	SuccessCount int64   `json:"success_count"`
	FailureCount int64   `json:"failure_count"`
	SuccessRate  float64 `json:"success_rate"` // 0.0 - 1.0
	AvgDuration  int64   `json:"avg_duration_ms"`
	P50Duration  int64   `json:"p50_duration_ms"`
	P95Duration  int64   `json:"p95_duration_ms"`
	P99Duration  int64   `json:"p99_duration_ms"`
}

// ToolMetrics 计算后的工具指标
type ToolMetrics struct {
	Name         string  `json:"name"`
	TotalCalls   int64   `json:"total_calls"`
	SuccessCount int64   `json:"success_count"`
	FailureCount int64   `json:"failure_count"`
	SuccessRate  float64 `json:"success_rate"` // 0.0 - 1.0
	AvgDuration  int64   `json:"avg_duration_ms"`
	P50Duration  int64   `json:"p50_duration_ms"`
	P95Duration  int64   `json:"p95_duration_ms"`
	P99Duration  int64   `json:"p99_duration_ms"`
}

// calculateAgentMetrics 计算 Agent 指标
func (m *MetricsAgentCallback) calculateAgentMetrics(stats *AgentStats) *AgentMetrics {
	metrics := &AgentMetrics{
		Name:         stats.Name,
		TotalCalls:   stats.TotalCalls,
		SuccessCount: stats.SuccessCount,
		FailureCount: stats.FailureCount,
	}

	if stats.TotalCalls > 0 {
		metrics.SuccessRate = float64(stats.SuccessCount) / float64(stats.TotalCalls)
	}

	if len(stats.Durations) > 0 {
		metrics.AvgDuration = calculateAvg(stats.Durations)
		metrics.P50Duration = calculatePercentile(stats.Durations, 50)
		metrics.P95Duration = calculatePercentile(stats.Durations, 95)
		metrics.P99Duration = calculatePercentile(stats.Durations, 99)
	}

	return metrics
}

// calculateToolMetrics 计算工具指标
func (m *MetricsAgentCallback) calculateToolMetrics(stats *ToolStats) *ToolMetrics {
	metrics := &ToolMetrics{
		Name:         stats.Name,
		TotalCalls:   stats.TotalCalls,
		SuccessCount: stats.SuccessCount,
		FailureCount: stats.FailureCount,
	}

	if stats.TotalCalls > 0 {
		metrics.SuccessRate = float64(stats.SuccessCount) / float64(stats.TotalCalls)
	}

	if len(stats.Durations) > 0 {
		metrics.AvgDuration = calculateAvg(stats.Durations)
		metrics.P50Duration = calculatePercentile(stats.Durations, 50)
		metrics.P95Duration = calculatePercentile(stats.Durations, 95)
		metrics.P99Duration = calculatePercentile(stats.Durations, 99)
	}

	return metrics
}

// calculateAvg 计算平均值
func calculateAvg(values []int64) int64 {
	if len(values) == 0 {
		return 0
	}
	var sum int64
	for _, v := range values {
		sum += v
	}
	return sum / int64(len(values))
}

// calculatePercentile 计算百分位数
func calculatePercentile(values []int64, percentile int) int64 {
	if len(values) == 0 {
		return 0
	}

	// 复制并排序
	sorted := make([]int64, len(values))
	copy(sorted, values)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i] < sorted[j]
	})

	// 计算索引
	index := (percentile * len(sorted)) / 100
	if index >= len(sorted) {
		index = len(sorted) - 1
	}

	return sorted[index]
}

// 确保 MetricsAgentCallback 实现了 AgentCallback 接口
var _ multi_agent.AgentCallback = (*MetricsAgentCallback)(nil)
