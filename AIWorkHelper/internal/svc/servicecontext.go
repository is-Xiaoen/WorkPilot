// Package svc 提供服务上下文和依赖注入
package svc

import (
	"AIWrokHelper/internal/config"
	"AIWrokHelper/internal/middleware"
	"AIWrokHelper/internal/model"
	"AIWrokHelper/pkg/agentic_rag"
	einoModel "AIWrokHelper/pkg/eino/model"
	"AIWrokHelper/pkg/graphrag"
	"AIWrokHelper/pkg/meilisearch"
	"AIWrokHelper/pkg/mongoutil"
	"AIWrokHelper/pkg/multi_agent"
	"AIWrokHelper/pkg/observability"
	"AIWrokHelper/pkg/token"
	"context"
	"errors"
	"log"
	"sync"
	"time"

	einoComponents "github.com/cloudwego/eino/components/model"
	einoTool "github.com/cloudwego/eino/components/tool"
	"go.mongodb.org/mongo-driver/mongo"
)

var ErrAuth = errors.New("不具有权限")

// ServiceContext 服务上下文，管理所有依赖组件
type ServiceContext struct {
	Config config.Config // 应用配置

	// 数据库和模型
	Mongo                  *mongo.Database              // MongoDB 数据库实例
	UserModel              model.UserModel              // 用户模型
	DepartmentModel        model.DepartmentModel        // 部门模型
	DepartmentUserModel    model.DepartmentUserModel    // 部门用户模型
	TodoModel              model.TodoModel              // 待办模型
	UserTodoModel          model.UserTodoModel          // 用户待办模型
	TodoRecordModel        model.TodoRecordModel        // 待办记录模型
	ApprovalModel          model.ApprovalModel          // 审批模型
	ChatLogModel           model.ChatLogModel           // 聊天模型
	KnowledgeDocumentModel model.KnowledgeDocumentModel // 知识库文档模型

	// 中间件
	Jwt *middleware.Jwt

	// Eino LLM
	// ToolCallingChatModel 同时用于 Agent（Tool Calling）和普通聊天
	EinoLLM einoComponents.ToolCallingChatModel

	// Agentic RAG 相关组件
	MeilisearchClient *meilisearch.Client     // Meilisearch 全文检索客户端
	GraphRAGClient    *graphrag.Client        // GraphRAG Python 服务客户端
	AgenticRAG        *agentic_rag.AgenticRAG // Agentic RAG 实例

	// Multi-Agent 系统
	multiAgent   *multi_agent.MultiAgentOrchestrator // Multi-Agent 编排器
	multiAgentMu sync.Mutex                          // 保护初始化过程（支持失败重试）

	// 可观测性组件
	AgentCallback   multi_agent.AgentCallback           // Agent 执行回调（日志+指标）
	MetricsCallback *observability.MetricsAgentCallback // 指标收集器（用于查询统计）

	// 工具提供者函数（用于打破循环依赖）
	// 这些函数在 toolx 包初始化时通过 SetToolProviders 注册
	todoToolsProvider      func() []einoTool.BaseTool
	approvalToolsProvider  func() []einoTool.BaseTool
	knowledgeToolsProvider func() []einoTool.BaseTool
	meetingToolsProvider   func() []einoTool.BaseTool

	// 知识库权限
	Auth func(ctx context.Context) error
}

func NewServiceContext(c config.Config) (*ServiceContext, error) {
	// 初始化 MongoDB 连接
	mongoDb, err := mongoutil.MongodbDatabase(&mongoutil.MongodbConfig{
		User:     c.Mongo.User,
		Password: c.Mongo.Password,
		Hosts:    c.Mongo.Hosts,
		Port:     c.Mongo.Port,
		Database: c.Mongo.Database,
	})
	if err != nil {
		return nil, err
	}

	// 初始化 Eino LLM（用于 Multi-Agent 系统）
	ctx := context.Background()
	einoLLM, err := einoModel.NewChatModelFromEnv(ctx, c.LLM.Url, c.LLM.ApiKey, c.LLM.Model)
	if err != nil {
		// Eino 初始化失败不阻塞启动，只记录警告
		// 这样可以在不使用 Eino 功能时正常启动
		log.Printf("[WARN] failed to initialize Eino LLM: %v", err)
	} else {
		log.Printf("[INFO] Eino LLM initialized: model=%s", c.LLM.Model)
	}

	// 初始化 Meilisearch 客户端（可选）
	var meilisearchClient *meilisearch.Client
	if c.Meilisearch.Host != "" {
		meilisearchClient, err = meilisearch.NewClient(&meilisearch.Config{
			Host:   c.Meilisearch.Host,
			APIKey: c.Meilisearch.ApiKey,
		})
		if err != nil {
			log.Printf("[WARN] failed to initialize Meilisearch client: %v", err)
		} else {
			log.Printf("[INFO] Meilisearch client initialized: %s", c.Meilisearch.Host)
		}
	}

	// 初始化 GraphRAG 客户端（可选）
	var graphRAGClient *graphrag.Client
	if c.GraphRAG.Endpoint != "" {
		// 从配置读取超时时间（默认 5 分钟）
		timeout := time.Duration(c.GraphRAG.Timeout) * time.Second
		if timeout <= 0 {
			timeout = 5 * time.Minute // 默认值
		}
		graphRAGClient = graphrag.NewClient(&graphrag.Config{
			Endpoint: c.GraphRAG.Endpoint,
			Timeout:  timeout,
		})
		// 检查 GraphRAG 服务是否可用
		if graphRAGClient.IsAvailable(ctx) {
			log.Printf("[INFO] GraphRAG client initialized: %s", c.GraphRAG.Endpoint)
		} else {
			log.Printf("[WARN] GraphRAG service not available at %s (will retry on demand)", c.GraphRAG.Endpoint)
		}
	}

	// 初始化 Agentic RAG（需要 Eino LLM）
	var agenticRAG *agentic_rag.AgenticRAG
	if einoLLM != nil && c.AgenticRAG.Enabled {
		// 创建 Reranker
		var reranker agentic_rag.Reranker
		if c.Cohere.ApiKey != "" {
			reranker = agentic_rag.NewCohereRerankerWithConfig(&agentic_rag.CohereRerankerConfig{
				APIKey: c.Cohere.ApiKey,
				Model:  c.Cohere.Model,
			})
			log.Printf("[INFO] Cohere Reranker initialized")
		} else {
			reranker = agentic_rag.NewSimpleReranker()
			log.Printf("[INFO] Using SimpleReranker (Cohere API key not configured)")
		}

		// 创建混合检索器
		retrieverCfg := &agentic_rag.HybridRetrieverConfig{
			Weights: agentic_rag.DefaultHybridWeights(),
		}

		// 添加 BM25 检索器（如果 Meilisearch 可用）
		if meilisearchClient != nil && c.Meilisearch.Index != "" {
			bm25Adapter, err := agentic_rag.NewMeilisearchRetrieverAdapter(&agentic_rag.MeilisearchAdapterConfig{
				Client:    meilisearchClient,
				IndexName: c.Meilisearch.Index,
			})
			if err != nil {
				log.Printf("[WARN] failed to create Meilisearch adapter: %v", err)
			} else {
				retrieverCfg.BM25Retriever = bm25Adapter
				log.Printf("[INFO] BM25 retriever (Meilisearch) initialized: index=%s", c.Meilisearch.Index)

				// 同时创建一个基于 Meilisearch 的 VectorRetriever（使用 Hybrid Search）
				// 这样当 Decision Agent 选择 Vector 策略时，也能正常工作
				vectorAdapter := agentic_rag.NewMeilisearchHybridRetrieverAdapter(&agentic_rag.MeilisearchHybridConfig{
					SearchFunc: func(ctx context.Context, query string, topK int, semanticRatio float64) ([]agentic_rag.Document, error) {
						// 使用 Meilisearch 的混合搜索
						// 如果 embedder 未配置，会自动降级到纯 BM25
						results, err := meilisearchClient.HybridSearch(ctx, c.Meilisearch.Index, query, topK, &meilisearch.HybridSearchOptions{
							SemanticRatio: semanticRatio,
						})
						if err != nil {
							// 如果 hybrid search 失败（可能是 embedder 未配置），降级到普通搜索
							log.Printf("[DEBUG] Hybrid search failed, falling back to BM25: %v", err)
							results, err = meilisearchClient.Search(ctx, c.Meilisearch.Index, query, topK)
							if err != nil {
								return nil, err
							}
						}
						// 转换为 agentic_rag.Document
						docs := make([]agentic_rag.Document, len(results))
						for i, r := range results {
							docs[i] = agentic_rag.Document{
								ID:       r.ID,
								Content:  r.Content,
								Score:    r.Score,
								Source:   "vector",
								Metadata: r.Metadata,
							}
						}
						return docs, nil
					},
					SemanticRatio: 0.7, // 70% 语义 + 30% 关键词
				})
				retrieverCfg.VectorRetriever = vectorAdapter
				log.Printf("[INFO] Vector retriever (Meilisearch Hybrid) initialized")
			}
		}

		// 添加 GraphRAG 检索器（如果 GraphRAG 可用）
		if graphRAGClient != nil {
			graphAdapter, err := agentic_rag.NewGraphRAGRetrieverAdapter(&agentic_rag.GraphRAGAdapterConfig{
				Client:    graphRAGClient,
				QueryMode: graphrag.QueryModeHybrid, // 使用混合模式
			})
			if err != nil {
				log.Printf("[WARN] failed to create GraphRAG adapter: %v", err)
			} else {
				retrieverCfg.GraphRetriever = graphAdapter
				log.Printf("[INFO] Graph retriever (GraphRAG) initialized")
			}
		}

		hybridRetriever := agentic_rag.NewHybridRetriever(retrieverCfg)

		// 配置 Agentic RAG
		ragConfig := agentic_rag.DefaultConfig()
		if c.AgenticRAG.MaxIterations > 0 {
			ragConfig.MaxIterations = c.AgenticRAG.MaxIterations
		}
		if c.AgenticRAG.QualityThreshold > 0 {
			ragConfig.QualityThreshold = c.AgenticRAG.QualityThreshold
		}
		ragConfig.EnableRerank = c.AgenticRAG.EnableRerank

		// 构建 Agentic RAG
		agenticRAG, err = agentic_rag.NewBuilder().
			WithModel(einoLLM).
			WithRetriever(hybridRetriever).
			WithReranker(reranker).
			WithConfig(ragConfig).
			Build()
		if err != nil {
			log.Printf("[WARN] failed to initialize Agentic RAG: %v", err)
		} else {
			log.Printf("[INFO] Agentic RAG initialized")
		}
	}

	userModel := model.NewUserModel(mongoDb)

	// 构建服务上下文
	svc := &ServiceContext{
		Config:                 c,
		Mongo:                  mongoDb,
		UserModel:              model.NewUserModel(mongoDb),              // 初始化用户模型
		DepartmentModel:        model.NewDepartmentModel(mongoDb),        // 初始化部门模型
		DepartmentUserModel:    model.NewDepartmentUserModel(mongoDb),    // 初始化部门用户模型
		TodoModel:              model.NewTodoModel(mongoDb),              // 初始化待办模型
		UserTodoModel:          model.NewUserTodoModel(mongoDb),          // 初始化用户待办模型
		TodoRecordModel:        model.NewTodoRecordModel(mongoDb),        // 初始化待办记录模型
		ApprovalModel:          model.NewApprovalModel(mongoDb),          // 初始化审批模型
		ChatLogModel:           model.NewChatLogModel(mongoDb),           // 初始化聊天模型
		KnowledgeDocumentModel: model.NewKnowledgeDocumentModel(mongoDb), // 初始化知识库文档模型
		Jwt:                    middleware.NewJwt(c.Jwt.Secret),          // 初始化JWT 中间件

		// Eino LLM
		EinoLLM: einoLLM,

		// Agentic RAG 组件
		MeilisearchClient: meilisearchClient,
		GraphRAGClient:    graphRAGClient,
		AgenticRAG:        agenticRAG,

		// 可观测性组件（日志 + 指标）
		AgentCallback:   nil, // 将在下面初始化
		MetricsCallback: nil, // 将在下面初始化

		Auth: func(ctx context.Context) error {
			uid := token.GetUId(ctx)
			if uid == "" {
				return ErrAuth
			}

			user, err := userModel.FindOne(ctx, uid)
			if err != nil {
				return err
			}

			if !user.IsAdmin {
				return ErrAuth
			}

			return nil
		},
	}

	// 初始化可观测性组件（日志 + 指标）
	loggingCb := observability.NewLoggingAgentCallback(
		observability.WithMaxContentLen(300), // 日志中内容最大长度
		observability.WithLogInput(true),     // 记录输入
		observability.WithLogOutput(true),    // 记录输出
	)
	metricsCb := observability.NewMetricsAgentCallback(
		observability.WithMaxSamples(1000), // 保留最近 1000 个样本
	)
	// 组合日志和指标回调
	svc.AgentCallback = observability.NewCompositeCallback(loggingCb, metricsCb)
	svc.MetricsCallback = metricsCb
	log.Printf("[INFO] Observability callbacks initialized (logging + metrics)")

	// 初始化系统用户数据
	if err := initUser(svc); err != nil {
		return nil, err
	}

	return svc, nil
}

// initUser 初始化系统管理员用户
func initUser(svc *ServiceContext) error {
	ctx := context.Background()

	// 检查是否已存在管理员用户
	systemUser, err := svc.UserModel.FindAdminUser(ctx)
	if err != nil && err != model.ErrNotUser {
		return err
	}

	// 如果管理员用户已存在，直接返回
	if systemUser != nil {
		return nil
	}

	// 创建默认管理员用户
	return svc.UserModel.Insert(ctx, &model.User{
		Name:     "root",                                                         // 默认管理员用户名
		Password: "$2a$10$/UfHc5FZSS.gj7C7uWIOWeTao//mq.OMdmgSpW09AbCopkWPwl59e", // 加密后的密码，原密码123456
		Status:   0,                                                              // 用户状态
		IsAdmin:  true,                                                           // 管理员标识
	})
}

// GetMultiAgent 获取 Multi-Agent 编排器（延迟初始化）
// 首次调用时会创建 Multi-Agent 系统，后续调用返回缓存的实例
// 如果初始化失败，后续调用会重试（而非 sync.Once 的永久缓存错误行为）
func (svc *ServiceContext) GetMultiAgent(ctx context.Context) (*multi_agent.MultiAgentOrchestrator, error) {
	// 快速路径：已成功初始化
	if svc.multiAgent != nil {
		return svc.multiAgent, nil
	}

	// 慢路径：需要初始化
	svc.multiAgentMu.Lock()
	defer svc.multiAgentMu.Unlock()

	// 双重检查：可能在等待锁期间被其他 goroutine 初始化
	if svc.multiAgent != nil {
		return svc.multiAgent, nil
	}

	// 尝试初始化（失败时不缓存错误，允许重试）
	agent, err := svc.initMultiAgent(ctx)
	if err != nil {
		return nil, err
	}

	svc.multiAgent = agent
	return svc.multiAgent, nil
}

// initMultiAgent 初始化 Multi-Agent 系统
func (svc *ServiceContext) initMultiAgent(ctx context.Context) (*multi_agent.MultiAgentOrchestrator, error) {
	if svc.EinoLLM == nil {
		return nil, errors.New("Eino LLM not initialized, cannot create Multi-Agent")
	}

	// 使用 Builder 模式创建编排器
	builder := multi_agent.NewOrchestratorBuilder(svc.EinoLLM).
		WithName("enterprise-assistant")

	// 设置可观测性回调（如果已配置）
	if svc.AgentCallback != nil {
		builder.WithCallback(svc.AgentCallback)
	}

	// 获取并添加各类工具
	todoTools := svc.GetTodoTools()
	if len(todoTools) > 0 {
		builder.AddTodoSpecialist(todoTools)
		log.Printf("[INFO] Multi-Agent: TodoSpecialist initialized with %d tools", len(todoTools))
	}

	knowledgeTools := svc.GetKnowledgeTools()
	if len(knowledgeTools) > 0 {
		builder.AddKnowledgeSpecialist(knowledgeTools)
		log.Printf("[INFO] Multi-Agent: KnowledgeSpecialist initialized with %d tools", len(knowledgeTools))
	}

	approvalTools := svc.GetApprovalTools()
	if len(approvalTools) > 0 {
		builder.AddApprovalSpecialist(approvalTools)
		log.Printf("[INFO] Multi-Agent: ApprovalSpecialist initialized with %d tools", len(approvalTools))
	}

	meetingTools := svc.GetMeetingTools()
	if len(meetingTools) > 0 {
		builder.AddMeetingSpecialist(meetingTools)
		log.Printf("[INFO] Multi-Agent: MeetingSpecialist initialized with %d tools", len(meetingTools))
	}

	// 构建编排器
	orchestrator, err := builder.Build(ctx)
	if err != nil {
		return nil, err
	}

	log.Printf("[INFO] Multi-Agent system initialized successfully")
	return orchestrator, nil
}

// SetToolProviders 设置工具提供者函数（用于打破循环依赖）
// 应在 toolx 包初始化时调用此方法
func (svc *ServiceContext) SetToolProviders(
	todoProvider func() []einoTool.BaseTool,
	approvalProvider func() []einoTool.BaseTool,
	knowledgeProvider func() []einoTool.BaseTool,
	meetingProvider func() []einoTool.BaseTool,
) {
	svc.todoToolsProvider = todoProvider
	svc.approvalToolsProvider = approvalProvider
	svc.knowledgeToolsProvider = knowledgeProvider
	svc.meetingToolsProvider = meetingProvider
}

// GetTodoTools 获取待办事项相关的 Eino 工具
// 包括：todo_add, todo_find, time_parser, user_list
// 返回适配后的 Eino BaseTool 列表，可直接用于 ReAct Agent
func (svc *ServiceContext) GetTodoTools() []einoTool.BaseTool {
	if svc.todoToolsProvider != nil {
		return svc.todoToolsProvider()
	}
	return nil
}

// GetKnowledgeTools 获取知识库检索相关的 Eino 工具
// 使用 Agentic RAG (knowledge_agentic_qa)，具备以下优势：
// - 自主决策检索策略（向量/BM25/图谱/混合）
// - 查询优化与质量评估
// 返回适配后的 Eino BaseTool 列表
func (svc *ServiceContext) GetKnowledgeTools() []einoTool.BaseTool {
	if svc.knowledgeToolsProvider != nil {
		return svc.knowledgeToolsProvider()
	}
	return nil
}

// GetApprovalTools 获取审批处理相关的 Eino 工具
// 包括：approval_add, approval_find, time_parser
// 返回适配后的 Eino BaseTool 列表，可直接用于 ReAct Agent
func (svc *ServiceContext) GetApprovalTools() []einoTool.BaseTool {
	if svc.approvalToolsProvider != nil {
		return svc.approvalToolsProvider()
	}
	return nil
}

// GetMeetingTools 获取会议处理相关的 Eino 工具
// 包括：meeting_summary, meeting_todo_extract
// 返回适配后的 Eino BaseTool 列表，可直接用于 ReAct Agent
func (svc *ServiceContext) GetMeetingTools() []einoTool.BaseTool {
	if svc.meetingToolsProvider != nil {
		return svc.meetingToolsProvider()
	}
	return nil
}
