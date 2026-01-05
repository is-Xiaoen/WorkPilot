package config

import "gitee.com/dn-jinmin/tlog"

type Config struct {
	Name string // 应用程序名称
	Addr string // 服务监听地址
	Host string // 服务访问地址，用于AI工具内部调用API

	// MongoDB 数据库配置
	Mongo struct {
		User     string   // 用户名
		Password string   // 密码
		Hosts    []string // 主机地址列表
		Port     int      // 端口号
		Database string   // 数据库名
		Params   string   // 连接参数
	}

	// JWT Token 配置
	Jwt struct {
		Secret string // 签名密钥
		Expire int64  // 过期时间（秒）
	}

	Tlog struct {
		Mode  tlog.LogMod // 运行模式
		Label string      // 加载日志输出的标签
	}

	Ws struct {
		Addr string
	}

	// LLM 大语言模型配置
	LLM struct {
		Url            string // API 基础 URL（OpenAI 兼容接口）
		ApiKey         string // API 密钥
		Model          string // 主要对话模型（Eino Agent 使用，如 qwen-plus）
		EmbeddingModel string // 嵌入模型（向量化使用，如 text-embedding-v3）
	}

	// Upload 文件上传配置
	Upload struct {
		SavePath string // 文件保存路径
		Host     string // 文件访问主机地址
	}

	// Meilisearch 全文检索配置
	Meilisearch struct {
		Host   string // Meilisearch 服务地址
		ApiKey string // API 密钥
		Index  string // 知识库索引名称
	}

	// Cohere Reranker 配置
	Cohere struct {
		ApiKey string // Cohere API 密钥
		Model  string // 模型名称（默认 rerank-multilingual-v3.0）
	}

	// GraphRAG 配置
	GraphRAG struct {
		Endpoint string // Python GraphRAG 服务地址
		Timeout  int    // 超时时间（秒），默认 300（5分钟）
	}

	// Chunker 分块配置
	Chunker struct {
		MaxSize int // 单个分块最大字符数，默认 1200
		Overlap int // 分块之间重叠字符数，默认 200
	}

	// Agentic RAG 配置
	AgenticRAG struct {
		Enabled          bool    // 是否启用 Agentic RAG
		MaxIterations    int     // 最大重试次数
		QualityThreshold float64 // 质量阈值
		EnableRerank     bool    // 是否启用重排序
	}

	// User 用户管理配置
	User struct {
		DefaultPassword string // 新用户默认密码（生产环境应使用强密码或随机生成）
	}
}
