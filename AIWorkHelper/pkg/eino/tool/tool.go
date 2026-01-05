// Package tool 提供 Eino Tool 的封装和工厂方法
// 支持直接实现接口的方式创建工具
package tool

import (
	"context"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// BaseTool 是 tool.BaseTool 的类型别名，方便外部使用
type BaseTool = tool.BaseTool

// ToolFunc 定义工具执行函数的签名
// argsJSON: JSON 格式的参数
// 返回: 执行结果字符串和错误
type ToolFunc func(ctx context.Context, argsJSON string) (string, error)

// ToolDefinition 定义工具的元信息
type ToolDefinition struct {
	// Name 工具名称，用于 Agent 调用
	Name string

	// Description 工具描述，帮助 Agent 理解工具用途
	Description string

	// Parameters 参数定义
	Parameters map[string]*schema.ParameterInfo
}

// simpleTool 实现 tool.BaseTool 接口的简单工具
type simpleTool struct {
	info *schema.ToolInfo
	fn   ToolFunc
}

// Info 实现 tool.BaseTool 接口
func (t *simpleTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return t.info, nil
}

// InvokableRun 实现 tool.BaseTool 接口
func (t *simpleTool) InvokableRun(ctx context.Context, argsJSON string, opts ...tool.Option) (string, error) {
	return t.fn(ctx, argsJSON)
}

// NewTool 创建一个简单的工具
// 这是最灵活的方式，可以完全控制工具的元信息
func NewTool(def *ToolDefinition, fn ToolFunc) tool.BaseTool {
	info := &schema.ToolInfo{
		Name: def.Name,
		Desc: def.Description,
	}

	if len(def.Parameters) > 0 {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(def.Parameters)
	}

	return &simpleTool{
		info: info,
		fn:   fn,
	}
}

// SimpleTool 简化的工具接口，用于快速创建工具
// 直接接收 JSON 参数，适合简单的工具实现
type SimpleTool interface {
	// Name 返回工具名称
	Name() string

	// Description 返回工具描述
	Description() string

	// Call 执行工具
	Call(ctx context.Context, argsJSON string) (string, error)
}

// simpleToolAdapter 将 SimpleTool 适配为 Eino tool.BaseTool
type simpleToolAdapter struct {
	simpleTool SimpleTool
	toolInfo   *schema.ToolInfo
}

// Info 实现 tool.BaseTool 接口
func (a *simpleToolAdapter) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return a.toolInfo, nil
}

// InvokableRun 实现 tool.BaseTool 接口
func (a *simpleToolAdapter) InvokableRun(ctx context.Context, argsJSON string, opts ...tool.Option) (string, error) {
	return a.simpleTool.Call(ctx, argsJSON)
}

// AdaptSimpleTool 将 SimpleTool 适配为 Eino tool.BaseTool
// 这个方法用于快速迁移现有的工具实现
func AdaptSimpleTool(t SimpleTool, params map[string]*schema.ParameterInfo) tool.BaseTool {
	info := &schema.ToolInfo{
		Name: t.Name(),
		Desc: t.Description(),
	}

	if len(params) > 0 {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(params)
	}

	return &simpleToolAdapter{
		simpleTool: t,
		toolInfo:   info,
	}
}

// ParameterInfo 创建参数信息的便捷方法
func ParameterInfo(desc string, paramType schema.DataType, required bool) *schema.ParameterInfo {
	return &schema.ParameterInfo{
		Desc:     desc,
		Type:     paramType,
		Required: required,
	}
}

// StringParam 创建字符串类型参数
func StringParam(desc string, required bool) *schema.ParameterInfo {
	return ParameterInfo(desc, schema.String, required)
}

// IntParam 创建整数类型参数
func IntParam(desc string, required bool) *schema.ParameterInfo {
	return ParameterInfo(desc, schema.Integer, required)
}

// NumberParam 创建数字类型参数
func NumberParam(desc string, required bool) *schema.ParameterInfo {
	return ParameterInfo(desc, schema.Number, required)
}

// BoolParam 创建布尔类型参数
func BoolParam(desc string, required bool) *schema.ParameterInfo {
	return ParameterInfo(desc, schema.Boolean, required)
}
