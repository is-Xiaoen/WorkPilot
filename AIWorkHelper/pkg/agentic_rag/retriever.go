package agentic_rag

import (
	"context"
	"math"
	"sort"
	"sync"

	"github.com/pkg/errors"
)

// HybridRetriever 混合检索器
// 支持向量检索、BM25 检索、图谱检索的组合
type HybridRetriever struct {
	vectorRetriever VectorRetriever
	bm25Retriever   BM25Retriever
	graphRetriever  GraphRetriever

	// 各检索器权重（用于 RRF 融合）
	weights HybridWeights
}

// HybridWeights 混合检索权重配置
type HybridWeights struct {
	Vector float64 `json:"vector"`
	BM25   float64 `json:"bm25"`
	Graph  float64 `json:"graph"`
}

// DefaultHybridWeights 默认权重
func DefaultHybridWeights() HybridWeights {
	return HybridWeights{
		Vector: 0.4,
		BM25:   0.3,
		Graph:  0.3,
	}
}

// HybridRetrieverConfig 混合检索器配置
type HybridRetrieverConfig struct {
	VectorRetriever VectorRetriever
	BM25Retriever   BM25Retriever
	GraphRetriever  GraphRetriever
	Weights         HybridWeights
}

// NewHybridRetriever 创建混合检索器
func NewHybridRetriever(cfg *HybridRetrieverConfig) *HybridRetriever {
	weights := cfg.Weights
	if weights.Vector == 0 && weights.BM25 == 0 && weights.Graph == 0 {
		weights = DefaultHybridWeights()
	}

	return &HybridRetriever{
		vectorRetriever: cfg.VectorRetriever,
		bm25Retriever:   cfg.BM25Retriever,
		graphRetriever:  cfg.GraphRetriever,
		weights:         weights,
	}
}

// Search 执行检索（实现 Retriever 接口）
func (h *HybridRetriever) Search(ctx context.Context, query string, topK int) ([]Document, error) {
	return h.HybridSearch(ctx, query, topK)
}

// Name 返回检索器名称
func (h *HybridRetriever) Name() string {
	return "hybrid"
}

// HybridSearch 混合检索
// 并行执行多种检索，使用 RRF 算法融合结果
func (h *HybridRetriever) HybridSearch(ctx context.Context, query string, topK int) ([]Document, error) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var allDocs []Document
	var firstErr error

	// 并行执行各检索器
	// 1. 向量检索
	if h.vectorRetriever != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			docs, err := h.vectorRetriever.Search(ctx, query, topK)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = errors.Wrap(err, "vector search failed")
				}
				return
			}
			for i := range docs {
				docs[i].Source = "vector"
			}
			allDocs = append(allDocs, docs...)
		}()
	}

	// 2. BM25 检索
	if h.bm25Retriever != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			docs, err := h.bm25Retriever.Search(ctx, query, topK)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = errors.Wrap(err, "bm25 search failed")
				}
				return
			}
			for i := range docs {
				docs[i].Source = "bm25"
			}
			allDocs = append(allDocs, docs...)
		}()
	}

	// 3. 图谱检索
	if h.graphRetriever != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			docs, err := h.graphRetriever.Search(ctx, query, topK)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = errors.Wrap(err, "graph search failed")
				}
				return
			}
			for i := range docs {
				docs[i].Source = "graph"
			}
			allDocs = append(allDocs, docs...)
		}()
	}

	wg.Wait()

	// 如果所有检索都失败，返回错误
	if len(allDocs) == 0 && firstErr != nil {
		return nil, firstErr
	}

	// 使用 RRF 融合结果
	fusedDocs := h.rrfFusion(allDocs, topK)

	return fusedDocs, nil
}

// VectorSearch 仅向量检索
func (h *HybridRetriever) VectorSearch(ctx context.Context, query string, topK int) ([]Document, error) {
	if h.vectorRetriever == nil {
		return nil, errors.New("vector retriever not configured")
	}
	return h.vectorRetriever.Search(ctx, query, topK)
}

// BM25Search 仅 BM25 检索
func (h *HybridRetriever) BM25Search(ctx context.Context, query string, topK int) ([]Document, error) {
	if h.bm25Retriever == nil {
		return nil, errors.New("bm25 retriever not configured")
	}
	return h.bm25Retriever.Search(ctx, query, topK)
}

// GraphSearch 仅图谱检索
func (h *HybridRetriever) GraphSearch(ctx context.Context, query string, topK int) ([]Document, error) {
	if h.graphRetriever == nil {
		return nil, errors.New("graph retriever not configured")
	}
	return h.graphRetriever.Search(ctx, query, topK)
}

// rrfFusion 使用 Reciprocal Rank Fusion (RRF) 算法融合多路检索结果
//
// RRF 算法原理：
// score = Σ (weight_i / (k + rank_i))
// 其中 k 是平滑常数（通常为 60），rank_i 是文档在第 i 个检索结果中的排名
//
// 优点：
// 1. 不需要归一化各检索器的分数
// 2. 对各检索器结果数量不敏感
// 3. 实现简单但效果良好
func (h *HybridRetriever) rrfFusion(docs []Document, topK int) []Document {
	const k = 60.0 // RRF 平滑常数

	// 按来源分组并计算排名
	sourceRanks := make(map[string]map[string]int) // source -> docID -> rank
	for _, doc := range docs {
		if _, ok := sourceRanks[doc.Source]; !ok {
			sourceRanks[doc.Source] = make(map[string]int)
		}
	}

	// 计算各来源内的排名（基于原始分数）
	sourceGroups := make(map[string][]Document)
	for _, doc := range docs {
		sourceGroups[doc.Source] = append(sourceGroups[doc.Source], doc)
	}

	for source, group := range sourceGroups {
		// 按分数降序排序
		sort.Slice(group, func(i, j int) bool {
			return group[i].Score > group[j].Score
		})
		// 分配排名
		for rank, doc := range group {
			sourceRanks[source][doc.ID] = rank + 1
		}
	}

	// 计算 RRF 分数
	rrfScores := make(map[string]float64)
	docMap := make(map[string]Document)

	for _, doc := range docs {
		docMap[doc.ID] = doc

		// 获取权重
		var weight float64
		switch doc.Source {
		case "vector":
			weight = h.weights.Vector
		case "bm25":
			weight = h.weights.BM25
		case "graph":
			weight = h.weights.Graph
		default:
			weight = 1.0
		}

		// 计算 RRF 贡献
		rank := float64(sourceRanks[doc.Source][doc.ID])
		rrfScores[doc.ID] += weight / (k + rank)
	}

	// 按 RRF 分数排序
	type scoredDoc struct {
		doc   Document
		score float64
	}

	var scored []scoredDoc
	for id, score := range rrfScores {
		doc := docMap[id]
		doc.Score = score // 更新为 RRF 分数
		scored = append(scored, scoredDoc{doc: doc, score: score})
	}

	sort.Slice(scored, func(i, j int) bool {
		return scored[i].score > scored[j].score
	})

	// 取 TopK
	result := make([]Document, 0, topK)
	for i := 0; i < len(scored) && i < topK; i++ {
		result = append(result, scored[i].doc)
	}

	return result
}

// SearchByStrategy 根据策略执行检索
func (h *HybridRetriever) SearchByStrategy(ctx context.Context, query string, strategy RetrievalStrategy, topK int) ([]Document, error) {
	switch strategy {
	case StrategyVector:
		return h.VectorSearch(ctx, query, topK)
	case StrategyBM25:
		return h.BM25Search(ctx, query, topK)
	case StrategyGraph:
		return h.GraphSearch(ctx, query, topK)
	case StrategyHybrid:
		return h.HybridSearch(ctx, query, topK)
	case StrategyNone:
		return nil, nil
	default:
		// 默认使用向量检索
		return h.VectorSearch(ctx, query, topK)
	}
}

// ============== 辅助检索器适配 ==============

// MeilisearchHybridRetrieverAdapter Meilisearch Hybrid 检索器适配器
// 将 Meilisearch Hybrid Search（BM25 + 向量）适配为 Retriever 接口
// 这是推荐的检索方式，一次调用同时获得关键词和语义匹配
type MeilisearchHybridRetrieverAdapter struct {
	searchFunc    func(ctx context.Context, query string, topK int, semanticRatio float64) ([]Document, error)
	semanticRatio float64 // 语义搜索权重: 0.0=纯BM25, 1.0=纯向量, 0.5=混合
}

// MeilisearchHybridConfig Meilisearch Hybrid 适配器配置
type MeilisearchHybridConfig struct {
	// SearchFunc 搜索函数，由调用方提供
	SearchFunc func(ctx context.Context, query string, topK int, semanticRatio float64) ([]Document, error)
	// SemanticRatio 语义搜索权重，默认 0.5
	SemanticRatio float64
}

// NewMeilisearchHybridRetrieverAdapter 创建 Meilisearch Hybrid 检索适配器
func NewMeilisearchHybridRetrieverAdapter(cfg *MeilisearchHybridConfig) *MeilisearchHybridRetrieverAdapter {
	semanticRatio := 0.5
	if cfg.SemanticRatio > 0 && cfg.SemanticRatio <= 1 {
		semanticRatio = cfg.SemanticRatio
	}
	return &MeilisearchHybridRetrieverAdapter{
		searchFunc:    cfg.SearchFunc,
		semanticRatio: semanticRatio,
	}
}

// Search 执行混合检索
func (a *MeilisearchHybridRetrieverAdapter) Search(ctx context.Context, query string, topK int) ([]Document, error) {
	return a.searchFunc(ctx, query, topK, a.semanticRatio)
}

// Name 返回检索器名称
func (a *MeilisearchHybridRetrieverAdapter) Name() string {
	return "meilisearch-hybrid"
}

// ============== 评分归一化 ==============

// NormalizeScores 将分数归一化到 [0, 1] 范围
func NormalizeScores(docs []Document) []Document {
	if len(docs) == 0 {
		return docs
	}

	// 找到最大和最小分数
	minScore, maxScore := docs[0].Score, docs[0].Score
	for _, doc := range docs {
		if doc.Score < minScore {
			minScore = doc.Score
		}
		if doc.Score > maxScore {
			maxScore = doc.Score
		}
	}

	// 避免除以零
	scoreRange := maxScore - minScore
	if scoreRange == 0 {
		scoreRange = 1
	}

	// 归一化
	result := make([]Document, len(docs))
	for i, doc := range docs {
		result[i] = doc
		result[i].Score = (doc.Score - minScore) / scoreRange
	}

	return result
}

// CosineSimilarity 计算余弦相似度
func CosineSimilarity(a, b []float64) float64 {
	if len(a) != len(b) {
		return 0
	}

	var dotProduct, normA, normB float64
	for i := range a {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 0
	}

	return dotProduct / (math.Sqrt(normA) * math.Sqrt(normB))
}
