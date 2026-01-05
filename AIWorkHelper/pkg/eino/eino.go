// Package eino 提供 Eino LLM 框架的封装
//
// Eino 是字节跳动开源的 Go LLM 应用开发框架，已在抖音、豆包等产品中生产验证。
// 本包提供了对 Eino 核心功能的封装，简化使用并保持与项目代码风格一致。
//
// 主要组件:
//   - model: ChatModel 封装，支持 OpenAI 兼容 API（包括阿里云 DashScope）
//   - agent: ReAct Agent 封装，支持工具调用和自主决策
//   - tool: 工具适配器，用于创建和适配 Agent 工具
//
// 快速开始:
//
//	// 创建 ChatModel
//	chatModel, err := model.NewChatModelFromEnv(ctx, baseURL, apiKey, modelName)
//
//	// 创建工具
//	myTool := tool.NewTool(&tool.ToolDefinition{
//	    Name:        "my_tool",
//	    Description: "工具描述",
//	    Parameters:  map[string]*schema.ParameterInfo{...},
//	}, func(ctx context.Context, argsJSON string) (string, error) {
//	    return "result", nil
//	})
//
//	// 创建 Agent
//	agent, err := agent.NewAgent(ctx, &agent.Config{
//	    ToolCallingModel: chatModel,
//	    Tools:            []tool.BaseTool{myTool},
//	})
//
//	// 执行
//	resp, err := agent.Generate(ctx, []*schema.Message{
//	    agent.UserMessage("你好"),
//	})
package eino

// 导出子包，方便外部统一导入
// 使用方式:
//   import "AIWrokHelper/pkg/eino/model"    // ChatModel 封装
//   import "AIWrokHelper/pkg/eino/agent"    // ReAct Agent 封装
//   import "AIWrokHelper/pkg/eino/tool"     // Tool 适配器
//   import "AIWrokHelper/pkg/eino/handler"  // Handler 基础实现
//   import "AIWrokHelper/pkg/eino/router"   // 智能路由器
//   import "AIWrokHelper/pkg/eino/memory"   // 会话记忆管理
