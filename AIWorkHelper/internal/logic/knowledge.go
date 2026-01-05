package logic

import (
	"AIWrokHelper/internal/domain"
	"AIWrokHelper/internal/logic/chatinternal/toolx"
	"AIWrokHelper/internal/model"
	"AIWrokHelper/internal/svc"
	"AIWrokHelper/pkg/chunker"
	"AIWrokHelper/pkg/knowledge"
	meili "AIWrokHelper/pkg/meilisearch"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pkg/errors"
)

// Knowledge 知识库业务逻辑接口
type Knowledge interface {
	// Upload 上传文件到知识库并触发索引
	Upload(ctx context.Context, filename string, content []byte, createdBy string) (*domain.KnowledgeUploadResp, error)
	// List 获取文件列表
	List(ctx context.Context, req *domain.KnowledgeListReq, createdBy string) (*domain.KnowledgeListResp, error)
	// Delete 删除文件及其索引
	Delete(ctx context.Context, id string) error
	// Reindex 重新索引文件
	Reindex(ctx context.Context, id string) (*domain.KnowledgeReindexResp, error)
	// Health 健康检查
	Health(ctx context.Context) (*domain.KnowledgeHealthResp, error)
}

// knowledgeLogic 知识库业务逻辑实现
type knowledgeLogic struct {
	svcCtx       *svc.ServiceContext
	synchronizer *knowledge.IndexSynchronizer
	pdfProcessor *toolx.PDFProcessor
}

// NewKnowledge 创建知识库业务逻辑实例
func NewKnowledge(svcCtx *svc.ServiceContext) Knowledge {
	// 创建分块器（从配置读取参数，有默认值）
	maxSize := svcCtx.Config.Chunker.MaxSize
	if maxSize <= 0 {
		maxSize = 1200 // 默认值
	}
	overlap := svcCtx.Config.Chunker.Overlap
	if overlap <= 0 {
		overlap = 200 // 默认值
	}
	chk := chunker.NewSentenceChunker(maxSize, overlap)

	// 创建适配器列表
	var adapters []knowledge.IndexAdapter

	fmt.Printf("[INFO] NewKnowledge: MeilisearchClient=%v, GraphRAGClient=%v\n",
		svcCtx.MeilisearchClient != nil, svcCtx.GraphRAGClient != nil)

	// Meilisearch 适配器（必选）
	if svcCtx.MeilisearchClient != nil {
		indexName := svcCtx.Config.Meilisearch.Index
		if indexName == "" {
			indexName = "knowledge"
		}
		meilisearchAdapter, err := knowledge.NewMeilisearchIndexAdapter(&knowledge.MeilisearchAdapterConfig{
			Client:    svcCtx.MeilisearchClient,
			IndexName: indexName,
		})
		if err == nil {
			// 确保索引存在并配置正确（可搜索/可过滤属性）
			if err := meilisearchAdapter.EnsureIndex(context.Background()); err != nil {
				fmt.Printf("[WARN] Failed to ensure Meilisearch index: %v\n", err)
			} else {
				fmt.Printf("[INFO] Meilisearch index '%s' ready\n", indexName)
			}

			// 配置 Embedder（用于 Hybrid Search 的向量检索）
			// 使用 DashScope 的 Embedding API
			if svcCtx.Config.LLM.EmbeddingModel != "" && svcCtx.Config.LLM.ApiKey != "" {
				embedderCfg := &meili.EmbedderConfig{
					Name:             "default",
					URL:              svcCtx.Config.LLM.Url + "/embeddings",
					APIKey:           svcCtx.Config.LLM.ApiKey,
					Model:            svcCtx.Config.LLM.EmbeddingModel,
					Dimensions:       1024, // text-embedding-v3 的维度
					DocumentTemplate: "{{doc.title}}: {{doc.content}}",
				}
				if err := meilisearchAdapter.ConfigureEmbedder(context.Background(), embedderCfg); err != nil {
					fmt.Printf("[WARN] Failed to configure Meilisearch embedder: %v (Hybrid Search will use BM25 only)\n", err)
				} else {
					fmt.Printf("[INFO] Meilisearch embedder configured: model=%s\n", svcCtx.Config.LLM.EmbeddingModel)
				}
			} else {
				fmt.Printf("[WARN] Embedding model not configured, Hybrid Search will use BM25 only\n")
			}

			adapters = append(adapters, meilisearchAdapter)
			fmt.Printf("[INFO] Meilisearch adapter registered (required=true)\n")
		} else {
			fmt.Printf("[ERROR] Failed to create Meilisearch adapter: %v\n", err)
		}
	} else {
		fmt.Printf("[WARN] MeilisearchClient is nil, skipping Meilisearch adapter\n")
	}

	// GraphRAG 适配器（可选）
	if svcCtx.GraphRAGClient != nil {
		graphragAdapter, err := knowledge.NewGraphRAGIndexAdapter(&knowledge.GraphRAGAdapterConfig{
			Client: svcCtx.GraphRAGClient,
		})
		if err == nil {
			adapters = append(adapters, graphragAdapter)
			fmt.Printf("[INFO] GraphRAG adapter registered (required=false)\n")
		} else {
			fmt.Printf("[ERROR] Failed to create GraphRAG adapter: %v\n", err)
		}
	} else {
		fmt.Printf("[WARN] GraphRAGClient is nil, skipping GraphRAG adapter\n")
	}

	fmt.Printf("[INFO] Total adapters registered: %d\n", len(adapters))

	// 创建文档仓库适配器
	docRepo := &documentRepoAdapter{model: svcCtx.KnowledgeDocumentModel}

	// 创建 IndexSynchronizer
	synchronizer := knowledge.NewIndexSynchronizer(docRepo, chk, adapters...)

	return &knowledgeLogic{
		svcCtx:       svcCtx,
		synchronizer: synchronizer,
		pdfProcessor: toolx.NewPDFProcessor(),
	}
}

// Upload 上传文件到知识库
func (l *knowledgeLogic) Upload(ctx context.Context, filename string, content []byte, createdBy string) (*domain.KnowledgeUploadResp, error) {
	// 解析文件内容
	ext := strings.ToLower(filepath.Ext(filename))
	var textContent string
	var contentType string
	var err error

	switch ext {
	case ".txt":
		textContent = string(content)
		contentType = "text/plain"
	case ".md":
		textContent = string(content)
		contentType = "text/markdown"
	case ".pdf":
		contentType = "application/pdf"
		textContent, err = l.extractPDFContent(content)
		if err != nil {
			return nil, errors.Wrap(err, "extract PDF content")
		}
	default:
		return nil, errors.New("unsupported file format, please upload .txt, .md or .pdf files")
	}

	// 生成标题（使用文件名去掉扩展名）
	title := strings.TrimSuffix(filename, ext)

	// 创建文档记录
	doc := &model.KnowledgeDocument{
		Title:       title,
		Filename:    filename,
		ContentType: contentType,
		Content:     textContent,
		FileSize:    int64(len(content)),
		CreatedBy:   createdBy,
		IndexStatus: model.NewIndexStatus(),
	}

	// 保存到 MongoDB
	if err := l.svcCtx.KnowledgeDocumentModel.Insert(ctx, doc); err != nil {
		return nil, errors.Wrap(err, "save document")
	}

	docID := doc.ID.Hex()

	// 异步触发索引（不阻塞响应）
	go func() {
		syncCtx := context.Background()
		result, err := l.synchronizer.Sync(syncCtx, docID)
		if err != nil {
			// 记录同步错误日志
			fmt.Printf("[ERROR] Knowledge sync failed for doc %s: %v\n", docID, err)
			return
		}
		if !result.Success {
			fmt.Printf("[WARN] Knowledge sync partially failed for doc %s: %v\n", docID, result.Errors)
		} else {
			fmt.Printf("[INFO] Knowledge sync completed for doc %s, chunks=%d\n", docID, result.ChunkCount)
		}
	}()

	return &domain.KnowledgeUploadResp{
		ID:          docID,
		Filename:    filename,
		Title:       title,
		ContentType: contentType,
		FileSize:    int64(len(content)),
		ChunkCount:  0, // 异步索引完成后会更新
		IndexStatus: string(model.IndexStatusPending),
	}, nil
}

// List 获取文件列表
func (l *knowledgeLogic) List(ctx context.Context, req *domain.KnowledgeListReq, createdBy string) (*domain.KnowledgeListResp, error) {
	// 设置默认分页参数
	page := req.Page
	count := req.Count
	if page <= 0 {
		page = 1
	}
	if count <= 0 {
		count = 20
	}

	// 查询列表
	docs, total, err := l.svcCtx.KnowledgeDocumentModel.List(ctx, page, count, createdBy)
	if err != nil {
		return nil, errors.Wrap(err, "list documents")
	}

	// 转换为 VO
	list := make([]*domain.KnowledgeFileVO, len(docs))
	for i, doc := range docs {
		list[i] = &domain.KnowledgeFileVO{
			ID:          doc.ID.Hex(),
			Title:       doc.Title,
			Filename:    doc.Filename,
			ContentType: doc.ContentType,
			FileSize:    doc.FileSize,
			ChunkCount:  len(doc.Chunks),
			IndexStatus: &domain.KnowledgeIndexStatus{
				Meilisearch: string(doc.IndexStatus.Meilisearch),
				GraphRAG:    string(doc.IndexStatus.GraphRAG),
				LastSyncAt:  doc.IndexStatus.LastSyncAt.Unix(),
				ErrorMsg:    doc.IndexStatus.ErrorMsg,
			},
			CreateAt: doc.CreateAt,
			UpdateAt: doc.UpdateAt,
		}
	}

	return &domain.KnowledgeListResp{
		Total: total,
		List:  list,
	}, nil
}

// Delete 删除文件及其索引
func (l *knowledgeLogic) Delete(ctx context.Context, id string) error {
	// 使用 IndexSynchronizer 删除（先删索引，再删 MongoDB）
	return l.synchronizer.Delete(ctx, id)
}

// Reindex 重新索引文件
func (l *knowledgeLogic) Reindex(ctx context.Context, id string) (*domain.KnowledgeReindexResp, error) {
	// 使用 IndexSynchronizer 重建索引
	result, err := l.synchronizer.Reindex(ctx, id)
	if err != nil {
		return nil, errors.Wrap(err, "reindex document")
	}

	return &domain.KnowledgeReindexResp{
		ID:         result.DocID,
		Success:    result.Success,
		ChunkCount: result.ChunkCount,
		Adapters:   result.Adapters,
		Errors:     result.Errors,
	}, nil
}

// Health 健康检查
func (l *knowledgeLogic) Health(ctx context.Context) (*domain.KnowledgeHealthResp, error) {
	// 使用 IndexSynchronizer 检查健康状态
	status := l.synchronizer.HealthCheck(ctx)

	// Debug: 打印健康检查结果
	fmt.Printf("[DEBUG] Health check: overall healthy=%v, adapters count=%d\n", status.Healthy, len(status.Adapters))

	adapters := make(map[string]*domain.AdapterHealthVO)
	for name, health := range status.Adapters {
		fmt.Printf("[DEBUG] Adapter '%s': available=%v, required=%v, error=%s\n",
			name, health.Available, health.Required, health.Error)
		adapters[name] = &domain.AdapterHealthVO{
			Name:      health.Name,
			Required:  health.Required,
			Available: health.Available,
			Error:     health.Error,
		}
	}

	resp := &domain.KnowledgeHealthResp{
		Healthy:  status.Healthy,
		Adapters: adapters,
	}
	fmt.Printf("[DEBUG] Health response: healthy=%v\n", resp.Healthy)

	return resp, nil
}

// documentRepoAdapter 将 KnowledgeDocumentModel 适配为 DocumentRepository 接口
type documentRepoAdapter struct {
	model model.KnowledgeDocumentModel
}

func (a *documentRepoAdapter) FindByID(ctx context.Context, id string) (*model.KnowledgeDocument, error) {
	return a.model.FindByID(ctx, id)
}

func (a *documentRepoAdapter) UpdateIndexStatus(ctx context.Context, id string, indexer string, status model.IndexStatusValue, errMsg string) error {
	return a.model.UpdateIndexStatus(ctx, id, indexer, status, errMsg)
}

func (a *documentRepoAdapter) UpdateChunks(ctx context.Context, id string, chunks []model.DocumentChunk) error {
	return a.model.UpdateChunks(ctx, id, chunks)
}

func (a *documentRepoAdapter) Delete(ctx context.Context, id string) error {
	return a.model.Delete(ctx, id)
}

// extractPDFContent 提取 PDF 文件内容
func (l *knowledgeLogic) extractPDFContent(content []byte) (string, error) {
	// 创建临时文件
	tmpFile, err := os.CreateTemp("", "knowledge_*.pdf")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath) // 清理临时文件

	// 写入内容
	if _, err := tmpFile.Write(content); err != nil {
		tmpFile.Close()
		return "", fmt.Errorf("write temp file: %w", err)
	}
	tmpFile.Close()

	// 使用 PDF 处理器提取文本
	text, err := l.pdfProcessor.ExtractTextFromPDF(tmpPath)
	if err != nil {
		return "", err
	}

	// 验证文本质量，检测乱码
	valid, reason := l.pdfProcessor.ValidateTextQuality(text)
	if !valid {
		return "", fmt.Errorf("PDF 解析失败: %s。建议上传文字版 PDF 或转换为 Markdown/TXT 格式", reason)
	}

	return text, nil
}
