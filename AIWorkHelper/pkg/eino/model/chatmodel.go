// Package model 提供 Eino ChatModel 的封装和工厂方法
// 支持 OpenAI 兼容的 API（包括阿里云 DashScope）
package model

import (
	"context"
	"time"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/pkg/errors"
)

// Config 定义 ChatModel 的配置
type Config struct {
	// BaseURL API 基础地址，支持 OpenAI 兼容的 API
	// 例如: https://dashscope.aliyuncs.com/compatible-mode/v1
	BaseURL string

	// APIKey API 密钥
	APIKey string

	// Model 模型名称
	// 例如: qwen-plus, qwen-turbo, gpt-4o
	Model string

	// Temperature 温度参数，控制输出的随机性 (0.0-1.0)
	Temperature *float32

	// MaxTokens 最大生成 token 数
	MaxTokens *int

	// Timeout 请求超时时间
	Timeout *time.Duration
}

// DefaultConfig 返回默认配置
func DefaultConfig() *Config {
	temp := float32(0.7)
	maxTokens := 4096
	timeout := 2 * time.Minute

	return &Config{
		Temperature: &temp,
		MaxTokens:   &maxTokens,
		Timeout:     &timeout,
	}
}

// NewChatModel 创建一个 Eino ChatModel 实例
// 返回的模型同时实现 ChatModel 和 ToolCallingChatModel 接口
func NewChatModel(ctx context.Context, cfg *Config) (model.ToolCallingChatModel, error) {
	if cfg == nil {
		return nil, errors.New("config is required")
	}
	if cfg.APIKey == "" {
		return nil, errors.New("API key is required")
	}
	if cfg.Model == "" {
		return nil, errors.New("model name is required")
	}

	// 构建 OpenAI 配置
	openaiCfg := &openai.ChatModelConfig{
		APIKey: cfg.APIKey,
		Model:  cfg.Model,
	}

	// 设置 BaseURL（用于 OpenAI 兼容 API）
	if cfg.BaseURL != "" {
		openaiCfg.BaseURL = cfg.BaseURL
	}

	// 设置可选参数
	if cfg.Temperature != nil {
		openaiCfg.Temperature = cfg.Temperature
	}
	if cfg.MaxTokens != nil {
		openaiCfg.MaxTokens = cfg.MaxTokens
	}
	if cfg.Timeout != nil {
		openaiCfg.Timeout = *cfg.Timeout
	}

	// 创建 ChatModel
	chatModel, err := openai.NewChatModel(ctx, openaiCfg)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create OpenAI chat model")
	}

	return chatModel, nil
}

// NewChatModelFromEnv 从配置创建 ChatModel（便捷方法）
// baseURL: API 基础地址
// apiKey: API 密钥
// modelName: 模型名称
func NewChatModelFromEnv(ctx context.Context, baseURL, apiKey, modelName string) (model.ToolCallingChatModel, error) {
	cfg := DefaultConfig()
	cfg.BaseURL = baseURL
	cfg.APIKey = apiKey
	cfg.Model = modelName

	return NewChatModel(ctx, cfg)
}
