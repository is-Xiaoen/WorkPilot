// Package observability 提供 Agent 系统的可观测性能力
//
// 本包实现了 multi_agent.AgentCallback 接口，提供以下功能：
//
//   - LoggingAgentCallback: 使用 go-zero logx 记录结构化日志
//   - MetricsAgentCallback: 收集响应时间、调用次数、成功/失败率等指标
//   - CompositeCallback: 组合多个回调，支持同时启用日志和指标
//
// 使用示例:
//
//	// 创建日志回调
//	loggingCb := observability.NewLoggingAgentCallback()
//
//	// 创建指标回调
//	metricsCb := observability.NewMetricsAgentCallback()
//
//	// 组合使用
//	compositeCb := observability.NewCompositeCallback(loggingCb, metricsCb)
//
//	// 在创建 Orchestrator 时使用
//	orchestrator := multi_agent.NewOrchestratorBuilder().
//	    WithCallback(compositeCb).
//	    Build(ctx, model, specialists)
package observability
