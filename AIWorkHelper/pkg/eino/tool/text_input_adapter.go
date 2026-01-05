// Package tool 提供 Eino Tool 的封装和适配器
// 本文件提供纯文本输入工具到 Eino BaseTool 的适配器
package tool

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// TextInputTool 定义接收纯文本输入的工具接口
// 适用于 Call 方法接收解析后的纯文本（而非 JSON）的工具
type TextInputTool interface {
	// Name 返回工具名称
	Name() string

	// Description 返回工具描述
	Description() string

	// Call 执行工具，接收纯字符串输入（非 JSON）
	Call(ctx context.Context, input string) (string, error)
}

// textInputToolAdapter 将 TextInputTool 适配为 Eino BaseTool
type textInputToolAdapter struct {
	tool     TextInputTool
	toolInfo *schema.ToolInfo
}

// textInputJSON 定义 Eino Tool Calling 传入的 JSON 结构
type textInputJSON struct {
	Input string `json:"input"`
}

// Info 实现 tool.BaseTool 接口
func (a *textInputToolAdapter) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return a.toolInfo, nil
}

// InvokableRun 实现 tool.InvokableTool 接口
// 将 Eino 的 JSON 参数解析后传给 TextInputTool
func (a *textInputToolAdapter) InvokableRun(ctx context.Context, argsJSON string, opts ...tool.Option) (string, error) {
	// 解析 JSON 参数
	var args textInputJSON
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		// 如果解析失败，尝试直接使用原始字符串作为输入
		// 这是为了兼容某些模型直接传字符串的情况
		return a.tool.Call(ctx, argsJSON)
	}

	// 如果 input 为空但 JSON 有效，可能是其他格式，尝试直接传 JSON
	if args.Input == "" {
		return a.tool.Call(ctx, argsJSON)
	}

	return a.tool.Call(ctx, args.Input)
}

// AdaptTextInputTool 将 TextInputTool 适配为 Eino BaseTool
// 适配器负责从 JSON 参数中提取 input 字段，传递给工具
//
// 参数说明：
//   - t: 接收纯文本输入的工具
//   - extraParams: 额外的参数定义（可选），如果 Tool 有复杂的输入结构
//
// 示例：
//
//	// 简单适配，只有一个 input 参数
//	einoTool := tool.AdaptTextInputTool(myTool, nil)
//
//	// 带额外参数定义
//	einoTool := tool.AdaptTextInputTool(myTool, map[string]*schema.ParameterInfo{
//	    "query": tool.StringParam("搜索查询", true),
//	})
func AdaptTextInputTool(t TextInputTool, extraParams map[string]*schema.ParameterInfo) tool.BaseTool {
	// 构建 ToolInfo
	info := &schema.ToolInfo{
		Name: t.Name(),
		Desc: t.Description(),
	}

	// 如果没有额外参数，使用默认的 input 参数
	if len(extraParams) == 0 {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"input": {
				Desc:     "Tool input",
				Type:     schema.String,
				Required: true,
			},
		})
	} else {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(extraParams)
	}

	return &textInputToolAdapter{
		tool:     t,
		toolInfo: info,
	}
}

// AdaptTextInputTools 批量适配 TextInputTool 工具
// 返回 Eino BaseTool 切片，可直接用于 ReAct Agent
func AdaptTextInputTools(tools []TextInputTool) []tool.BaseTool {
	result := make([]tool.BaseTool, len(tools))
	for i, t := range tools {
		result[i] = AdaptTextInputTool(t, nil)
	}
	return result
}

// MustAdaptTextInputTool 与 AdaptTextInputTool 相同，但返回接口类型
// 便于类型断言
func MustAdaptTextInputTool(t TextInputTool) tool.InvokableTool {
	return AdaptTextInputTool(t, nil).(*textInputToolAdapter)
}

// Ensure textInputToolAdapter implements tool.InvokableTool
var _ tool.InvokableTool = (*textInputToolAdapter)(nil)

// TextInputToolWrapper 是一个包装器，用于将任意类型转换为 TextInputTool 接口
// 当现有工具没有实现接口但有相同的方法签名时使用
type TextInputToolWrapper struct {
	NameFunc        func() string
	DescriptionFunc func() string
	CallFunc        func(ctx context.Context, input string) (string, error)
}

func (w *TextInputToolWrapper) Name() string {
	return w.NameFunc()
}

func (w *TextInputToolWrapper) Description() string {
	return w.DescriptionFunc()
}

func (w *TextInputToolWrapper) Call(ctx context.Context, input string) (string, error) {
	return w.CallFunc(ctx, input)
}

// WrapAsTextInputTool 将具有相同方法签名的类型包装为 TextInputTool
// 这对于某些无法直接实现接口的情况很有用
func WrapAsTextInputTool(name, desc string, callFn func(ctx context.Context, input string) (string, error)) TextInputTool {
	return &TextInputToolWrapper{
		NameFunc:        func() string { return name },
		DescriptionFunc: func() string { return desc },
		CallFunc:        callFn,
	}
}

// TextInputToolAdapterBuilder 提供更详细的适配选项
type TextInputToolAdapterBuilder struct {
	tool       TextInputTool
	name       string                           // 可选覆盖名称
	desc       string                           // 可选覆盖描述
	params     map[string]*schema.ParameterInfo // 参数定义
	preProcess func(argsJSON string) string     // 预处理函数
}

// NewTextInputToolAdapter 创建工具适配器构建器
func NewTextInputToolAdapter(t TextInputTool) *TextInputToolAdapterBuilder {
	return &TextInputToolAdapterBuilder{tool: t}
}

// WithName 设置工具名称（覆盖原有名称）
func (a *TextInputToolAdapterBuilder) WithName(name string) *TextInputToolAdapterBuilder {
	a.name = name
	return a
}

// WithDescription 设置工具描述（覆盖原有描述）
func (a *TextInputToolAdapterBuilder) WithDescription(desc string) *TextInputToolAdapterBuilder {
	a.desc = desc
	return a
}

// WithParams 设置参数定义
func (a *TextInputToolAdapterBuilder) WithParams(params map[string]*schema.ParameterInfo) *TextInputToolAdapterBuilder {
	a.params = params
	return a
}

// WithPreProcess 设置参数预处理函数
func (a *TextInputToolAdapterBuilder) WithPreProcess(fn func(argsJSON string) string) *TextInputToolAdapterBuilder {
	a.preProcess = fn
	return a
}

// Build 构建 Eino BaseTool
func (a *TextInputToolAdapterBuilder) Build() tool.BaseTool {
	name := a.tool.Name()
	if a.name != "" {
		name = a.name
	}

	desc := a.tool.Description()
	if a.desc != "" {
		desc = a.desc
	}

	info := &schema.ToolInfo{
		Name: name,
		Desc: desc,
	}

	if len(a.params) > 0 {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(a.params)
	} else {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"input": {
				Desc:     "Tool input",
				Type:     schema.String,
				Required: true,
			},
		})
	}

	return &customTextInputAdapter{
		tool:       a.tool,
		toolInfo:   info,
		preProcess: a.preProcess,
	}
}

// customTextInputAdapter 支持自定义预处理的适配器
type customTextInputAdapter struct {
	tool       TextInputTool
	toolInfo   *schema.ToolInfo
	preProcess func(argsJSON string) string
}

func (a *customTextInputAdapter) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return a.toolInfo, nil
}

func (a *customTextInputAdapter) InvokableRun(ctx context.Context, argsJSON string, opts ...tool.Option) (string, error) {
	input := argsJSON

	// 应用预处理
	if a.preProcess != nil {
		input = a.preProcess(argsJSON)
	} else {
		// 默认解析 JSON 提取 input
		var args textInputJSON
		if err := json.Unmarshal([]byte(argsJSON), &args); err == nil && args.Input != "" {
			input = args.Input
		}
	}

	return a.tool.Call(ctx, input)
}

var _ tool.InvokableTool = (*customTextInputAdapter)(nil)

// ExtractInputFromJSON 从 JSON 参数中提取 input 字段
// 这是一个辅助函数，用于自定义预处理
func ExtractInputFromJSON(argsJSON string) (string, error) {
	var args textInputJSON
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return "", fmt.Errorf("failed to parse JSON: %w", err)
	}
	return args.Input, nil
}
