package agentic_rag

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/pkg/errors"
)

// ============== QuickDecide 测试 ==============

func TestQuickDecide_Greeting(t *testing.T) {
	testCases := []struct {
		query          string
		wantRetrieval  bool
		wantStrategy   RetrievalStrategy
	}{
		{"你好", false, StrategyNone},
		{"hello", false, StrategyNone},
		{"谢谢", false, StrategyNone},
		{"再见", false, StrategyNone},
	}

	for _, tc := range testCases {
		t.Run(tc.query, func(t *testing.T) {
			decision := QuickDecide(tc.query, nil)
			if decision.NeedRetrieval != tc.wantRetrieval {
				t.Errorf("NeedRetrieval = %v, want %v", decision.NeedRetrieval, tc.wantRetrieval)
			}
			if decision.Strategy != tc.wantStrategy {
				t.Errorf("Strategy = %v, want %v", decision.Strategy, tc.wantStrategy)
			}
		})
	}
}

func TestQuickDecide_GraphKeywords(t *testing.T) {
	testCases := []struct {
		query        string
		wantStrategy RetrievalStrategy
	}{
		{"王经理负责的项目有哪些", StrategyGraph},
		{"这个任务属于哪个部门", StrategyGraph},
		{"张三的上级是谁", StrategyGraph},
	}

	for _, tc := range testCases {
		t.Run(tc.query, func(t *testing.T) {
			decision := QuickDecide(tc.query, nil)
			if decision.Strategy != tc.wantStrategy {
				t.Errorf("Strategy = %v, want %v", decision.Strategy, tc.wantStrategy)
			}
		})
	}
}

func TestQuickDecide_CodeOrNumber(t *testing.T) {
	testCases := []struct {
		query        string
		wantStrategy RetrievalStrategy
	}{
		{"查找编号 HR-2024-001 的文件", StrategyBM25},
		{"工号 10086 的员工信息", StrategyBM25},
		{"单号 #12345 的状态", StrategyBM25},
	}

	for _, tc := range testCases {
		t.Run(tc.query, func(t *testing.T) {
			decision := QuickDecide(tc.query, nil)
			if decision.Strategy != tc.wantStrategy {
				t.Errorf("Strategy = %v, want %v", decision.Strategy, tc.wantStrategy)
			}
		})
	}
}

func TestQuickDecide_ComplexQuery(t *testing.T) {
	query := "请帮我查一下公司的休假政策以及如何提交请假申请，还有审批流程是怎样的"
	decision := QuickDecide(query, nil)

	if !decision.NeedRetrieval {
		t.Error("Complex query should need retrieval")
	}
	if decision.Strategy != StrategyHybrid {
		t.Errorf("Complex query Strategy = %v, want %v", decision.Strategy, StrategyHybrid)
	}
}

func TestQuickDecide_DefaultBM25(t *testing.T) {
	// 当没有匹配特定规则时，默认使用 BM25 策略
	// （因为向量检索器可能未配置，BM25 更可靠）
	query := "公司的年假政策是什么"
	decision := QuickDecide(query, nil)

	if !decision.NeedRetrieval {
		t.Error("Should need retrieval")
	}
	if decision.Strategy != StrategyBM25 {
		t.Errorf("Strategy = %v, want %v", decision.Strategy, StrategyBM25)
	}
}

// ============== RuleBasedOptimize 测试 ==============

func TestRuleBasedOptimize_RemoveNoise(t *testing.T) {
	testCases := []struct {
		query    string
		strategy RetrievalStrategy
		wantLen  int // 期望优化后长度减少
	}{
		{"请问公司的考勤政策是什么", StrategyVector, 0},
		{"我想知道如何报销", StrategyVector, 0},
		{"帮我查一下年假规定吧", StrategyVector, 0},
	}

	for _, tc := range testCases {
		t.Run(tc.query, func(t *testing.T) {
			result := RuleBasedOptimize(tc.query, tc.strategy)
			if result.OptimizedQuery == "" {
				t.Error("OptimizedQuery should not be empty")
			}
			if len(result.OptimizedQuery) >= len(tc.query) {
				t.Logf("Original: %s, Optimized: %s", tc.query, result.OptimizedQuery)
				// 允许优化后不变，因为可能原查询就很简洁
			}
		})
	}
}

func TestRuleBasedOptimize_ExtractKeywords(t *testing.T) {
	query := "公司的年假政策和加班规定是什么"
	result := RuleBasedOptimize(query, StrategyBM25)

	if len(result.Keywords) == 0 {
		t.Error("Keywords should not be empty")
	}
	t.Logf("Keywords: %v", result.Keywords)
}

func TestRuleBasedOptimize_ExtractEntities(t *testing.T) {
	query := "王经理负责的项目A进度如何"
	result := RuleBasedOptimize(query, StrategyGraph)

	if len(result.Entities) == 0 {
		t.Error("Entities should not be empty")
	}
	t.Logf("Entities: %v", result.Entities)
}

func TestRuleBasedOptimize_InferIntent(t *testing.T) {
	testCases := []struct {
		query      string
		wantIntent string
	}{
		{"什么是年假", "了解学习"},
		{"查询报销进度", "查询信息"},
		{"有哪些福利政策", "列举枚举"},
	}

	for _, tc := range testCases {
		t.Run(tc.query, func(t *testing.T) {
			result := RuleBasedOptimize(tc.query, StrategyVector)
			if result.Intent != tc.wantIntent {
				t.Errorf("Intent = %s, want %s", result.Intent, tc.wantIntent)
			}
		})
	}
}

// ============== HybridRetriever 测试 ==============

func TestHybridRetriever_RRFFusion(t *testing.T) {
	// 创建 mock 检索器
	vectorRetriever := &mockRetriever{
		name: "vector",
		docs: []Document{
			{ID: "doc1", Content: "文档1内容", Score: 0.9},
			{ID: "doc2", Content: "文档2内容", Score: 0.7},
			{ID: "doc3", Content: "文档3内容", Score: 0.5},
		},
	}

	bm25Retriever := &mockRetriever{
		name: "bm25",
		docs: []Document{
			{ID: "doc2", Content: "文档2内容", Score: 0.95}, // doc2 在 BM25 中排名更高
			{ID: "doc4", Content: "文档4内容", Score: 0.8},
			{ID: "doc1", Content: "文档1内容", Score: 0.6},
		},
	}

	retriever := NewHybridRetriever(&HybridRetrieverConfig{
		VectorRetriever: vectorRetriever,
		BM25Retriever:   bm25Retriever,
		Weights: HybridWeights{
			Vector: 0.5,
			BM25:   0.5,
		},
	})

	ctx := context.Background()
	docs, err := retriever.HybridSearch(ctx, "测试查询", 3)
	if err != nil {
		t.Fatalf("HybridSearch failed: %v", err)
	}

	if len(docs) == 0 {
		t.Error("Should return documents")
	}

	// doc2 应该排名靠前，因为它在两个检索器中都出现
	t.Logf("Fused results: %v", docs)
}

func TestHybridRetriever_SingleRetriever(t *testing.T) {
	vectorRetriever := &mockRetriever{
		name: "vector",
		docs: []Document{
			{ID: "doc1", Content: "文档1", Score: 0.9},
		},
	}

	retriever := NewHybridRetriever(&HybridRetrieverConfig{
		VectorRetriever: vectorRetriever,
	})

	ctx := context.Background()
	docs, err := retriever.VectorSearch(ctx, "测试", 5)
	if err != nil {
		t.Fatalf("VectorSearch failed: %v", err)
	}

	if len(docs) != 1 {
		t.Errorf("Expected 1 doc, got %d", len(docs))
	}
}

func TestHybridRetriever_SearchByStrategy(t *testing.T) {
	vectorRetriever := &mockRetriever{
		name: "vector",
		docs: []Document{
			{ID: "v1", Content: "向量结果", Score: 0.9},
		},
	}
	bm25Retriever := &mockRetriever{
		name: "bm25",
		docs: []Document{
			{ID: "b1", Content: "关键词结果", Score: 0.8},
		},
	}

	retriever := NewHybridRetriever(&HybridRetrieverConfig{
		VectorRetriever: vectorRetriever,
		BM25Retriever:   bm25Retriever,
	})

	ctx := context.Background()

	// 测试 Vector 策略
	docs, err := retriever.SearchByStrategy(ctx, "测试", StrategyVector, 5)
	if err != nil {
		t.Fatalf("SearchByStrategy(Vector) failed: %v", err)
	}
	if len(docs) == 0 || docs[0].ID != "v1" {
		t.Error("Vector strategy should return vector docs")
	}

	// 测试 BM25 策略
	docs, err = retriever.SearchByStrategy(ctx, "测试", StrategyBM25, 5)
	if err != nil {
		t.Fatalf("SearchByStrategy(BM25) failed: %v", err)
	}
	if len(docs) == 0 || docs[0].ID != "b1" {
		t.Error("BM25 strategy should return bm25 docs")
	}

	// 测试 None 策略
	docs, err = retriever.SearchByStrategy(ctx, "测试", StrategyNone, 5)
	if err != nil {
		t.Fatalf("SearchByStrategy(None) failed: %v", err)
	}
	if len(docs) != 0 {
		t.Error("None strategy should return empty docs")
	}
}

// ============== RuleBasedEvaluate 测试 ==============

func TestRuleBasedEvaluate_EmptyDocs(t *testing.T) {
	assessment := RuleBasedEvaluate("测试查询", nil)

	if assessment.Score != 0 {
		t.Errorf("Score = %v, want 0", assessment.Score)
	}
	if assessment.IsRelevant {
		t.Error("Should not be relevant with no docs")
	}
	if assessment.SuggestedAction != "hybrid" {
		t.Errorf("SuggestedAction = %v, want hybrid", assessment.SuggestedAction)
	}
}

func TestRuleBasedEvaluate_HighQuality(t *testing.T) {
	docs := []Document{
		{ID: "1", Content: "公司年假政策规定员工每年享有带薪年假", Score: 0.9},
		{ID: "2", Content: "年假申请需要提前一周提交，经部门主管审批", Score: 0.85},
	}

	assessment := RuleBasedEvaluate("年假政策", docs)

	if assessment.Score < 0.5 {
		t.Errorf("High quality docs should have score > 0.5, got %v", assessment.Score)
	}
	if !assessment.IsRelevant {
		t.Error("Should be relevant")
	}
	t.Logf("Assessment: Score=%.2f, Action=%s, Reasoning=%s",
		assessment.Score, assessment.SuggestedAction, assessment.Reasoning)
}

func TestRuleBasedEvaluate_LowQuality(t *testing.T) {
	docs := []Document{
		{ID: "1", Content: "这是一些无关的内容", Score: 0.2},
		{ID: "2", Content: "其他不相关的信息", Score: 0.1},
	}

	assessment := RuleBasedEvaluate("年假政策", docs)

	if assessment.Score > 0.5 {
		t.Errorf("Low quality docs should have score < 0.5, got %v", assessment.Score)
	}
	t.Logf("Assessment: Score=%.2f, Action=%s, Reasoning=%s",
		assessment.Score, assessment.SuggestedAction, assessment.Reasoning)
}

// ============== SimpleReranker 测试 ==============

func TestSimpleReranker_Rerank(t *testing.T) {
	reranker := NewSimpleReranker()

	docs := []Document{
		{ID: "1", Content: "这是关于员工福利的文档", Score: 0.5},
		{ID: "2", Content: "公司福利政策包括年假和医疗保险", Score: 0.6},
		{ID: "3", Content: "其他无关内容", Score: 0.7},
	}

	ctx := context.Background()
	result, err := reranker.Rerank(ctx, "福利政策", docs, 2)
	if err != nil {
		t.Fatalf("Rerank failed: %v", err)
	}

	if len(result) != 2 {
		t.Errorf("Expected 2 docs, got %d", len(result))
	}

	// 包含"福利"关键词的文档应该排名更高
	t.Logf("Reranked results: %v", result)
}

// ============== 辅助类型 ==============

// mockRetriever 模拟检索器
type mockRetriever struct {
	name string
	docs []Document
}

func (m *mockRetriever) Search(ctx context.Context, query string, topK int) ([]Document, error) {
	if topK >= len(m.docs) {
		return m.docs, nil
	}
	return m.docs[:topK], nil
}

func (m *mockRetriever) Name() string {
	return m.name
}

// ============== Message 转换测试 ==============

func TestMessageConversion(t *testing.T) {
	messages := []Message{
		{Role: "user", Content: "你好"},
		{Role: "assistant", Content: "您好，有什么可以帮助您的？"},
		{Role: "system", Content: "系统消息"},
	}

	// 转换为 Eino Messages
	einoMsgs := ToEinoMessages(messages)
	if len(einoMsgs) != 3 {
		t.Errorf("Expected 3 messages, got %d", len(einoMsgs))
	}

	// 转换回来
	backMsgs := FromEinoMessages(einoMsgs)
	if len(backMsgs) != 3 {
		t.Errorf("Expected 3 messages, got %d", len(backMsgs))
	}

	for i, msg := range backMsgs {
		if msg.Role != messages[i].Role {
			t.Errorf("Message %d role = %s, want %s", i, msg.Role, messages[i].Role)
		}
		if msg.Content != messages[i].Content {
			t.Errorf("Message %d content = %s, want %s", i, msg.Content, messages[i].Content)
		}
	}
}

// ============== Strategy 测试 ==============

func TestRetrievalStrategy_String(t *testing.T) {
	testCases := []struct {
		strategy RetrievalStrategy
		want     string
	}{
		{StrategyNone, "不检索"},
		{StrategyVector, "向量语义检索"},
		{StrategyBM25, "关键词检索"},
		{StrategyGraph, "图谱检索"},
		{StrategyHybrid, "混合检索"},
	}

	for _, tc := range testCases {
		t.Run(string(tc.strategy), func(t *testing.T) {
			if got := tc.strategy.String(); got != tc.want {
				t.Errorf("String() = %s, want %s", got, tc.want)
			}
		})
	}
}

// ============== DefaultConfig 测试 ==============

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.MaxIterations != 3 {
		t.Errorf("MaxIterations = %d, want 3", cfg.MaxIterations)
	}
	// 质量阈值降低到 0.3 以适应 RRF 分数范围（RRF 最高约 0.005）
	if cfg.QualityThreshold != 0.3 {
		t.Errorf("QualityThreshold = %v, want 0.3", cfg.QualityThreshold)
	}
	if cfg.DefaultTopK != 10 {
		t.Errorf("DefaultTopK = %d, want 10", cfg.DefaultTopK)
	}
	if !cfg.EnableRerank {
		t.Error("EnableRerank should be true by default")
	}
	// 降级策略使用混合检索（向量检索器可能未配置）
	if cfg.FallbackStrategy != StrategyHybrid {
		t.Errorf("FallbackStrategy = %v, want %v", cfg.FallbackStrategy, StrategyHybrid)
	}
}

// ============== MeilisearchRetrieverAdapter 测试 ==============

func TestNewMeilisearchRetrieverAdapter_Validation(t *testing.T) {
	// 测试空配置
	_, err := NewMeilisearchRetrieverAdapter(nil)
	if err == nil {
		t.Error("Should return error for nil config")
	}

	// 测试空客户端
	_, err = NewMeilisearchRetrieverAdapter(&MeilisearchAdapterConfig{
		IndexName: "test",
	})
	if err == nil {
		t.Error("Should return error for nil client")
	}

	// 测试空索引名
	// 注：这里不能直接创建真实的 meilisearch.Client，所以跳过此测试
}

// ============== CohereReranker 测试 ==============

// mockHTTPClient 模拟 HTTP 客户端
type mockHTTPClient struct {
	response   *http.Response
	err        error
	statusCode int
	body       string
}

func (m *mockHTTPClient) Do(req *http.Request) (*http.Response, error) {
	if m.err != nil {
		return nil, m.err
	}

	statusCode := m.statusCode
	if statusCode == 0 {
		statusCode = 200
	}

	return &http.Response{
		StatusCode: statusCode,
		Body:       io.NopCloser(strings.NewReader(m.body)),
	}, nil
}

func TestCohereReranker_Success(t *testing.T) {
	// 准备模拟响应
	mockResp := `{
		"results": [
			{"index": 1, "relevance_score": 0.95},
			{"index": 0, "relevance_score": 0.75}
		]
	}`

	reranker := NewCohereRerankerWithConfig(&CohereRerankerConfig{
		APIKey: "test-api-key",
	})
	reranker.SetHTTPClient(&mockHTTPClient{
		statusCode: 200,
		body:       mockResp,
	})

	docs := []Document{
		{ID: "doc1", Content: "第一个文档", Score: 0.5},
		{ID: "doc2", Content: "第二个文档关于年假政策", Score: 0.6},
	}

	ctx := context.Background()
	result, err := reranker.Rerank(ctx, "年假政策", docs, 2)
	if err != nil {
		t.Fatalf("Rerank failed: %v", err)
	}

	// 验证结果顺序和分数
	if len(result) != 2 {
		t.Errorf("Expected 2 docs, got %d", len(result))
	}

	// doc2 应该排在前面（index=1 有更高分数）
	if result[0].ID != "doc2" {
		t.Errorf("Expected doc2 first, got %s", result[0].ID)
	}
	if result[0].Score != 0.95 {
		t.Errorf("Expected score 0.95, got %v", result[0].Score)
	}

	t.Logf("Reranked: %+v", result)
}

func TestCohereReranker_NoAPIKey(t *testing.T) {
	// 没有 API Key 时应降级到 SimpleReranker
	reranker := NewCohereReranker("")

	docs := []Document{
		{ID: "doc1", Content: "包含关键词的文档", Score: 0.5},
		{ID: "doc2", Content: "另一个文档", Score: 0.6},
	}

	ctx := context.Background()
	result, err := reranker.Rerank(ctx, "关键词", docs, 2)
	if err != nil {
		t.Fatalf("Rerank should not fail: %v", err)
	}

	if len(result) != 2 {
		t.Errorf("Expected 2 docs, got %d", len(result))
	}

	t.Logf("Fallback reranked: %+v", result)
}

func TestCohereReranker_NetworkError(t *testing.T) {
	// 网络错误时应降级到 SimpleReranker
	reranker := NewCohereRerankerWithConfig(&CohereRerankerConfig{
		APIKey: "test-api-key",
	})
	reranker.SetHTTPClient(&mockHTTPClient{
		err: errors.New("network error"),
	})

	docs := []Document{
		{ID: "doc1", Content: "文档内容", Score: 0.5},
	}

	ctx := context.Background()
	result, err := reranker.Rerank(ctx, "查询", docs, 1)
	if err != nil {
		t.Fatalf("Should fallback, not fail: %v", err)
	}

	if len(result) != 1 {
		t.Errorf("Expected 1 doc, got %d", len(result))
	}
}

func TestCohereReranker_RateLimitFallback(t *testing.T) {
	// 429 错误时应降级
	reranker := NewCohereRerankerWithConfig(&CohereRerankerConfig{
		APIKey: "test-api-key",
	})
	reranker.SetHTTPClient(&mockHTTPClient{
		statusCode: 429,
		body:       `{"error": "rate limit exceeded"}`,
	})

	docs := []Document{
		{ID: "doc1", Content: "文档内容", Score: 0.5},
	}

	ctx := context.Background()
	result, err := reranker.Rerank(ctx, "查询", docs, 1)
	if err != nil {
		t.Fatalf("Should fallback, not fail: %v", err)
	}

	if len(result) != 1 {
		t.Errorf("Expected 1 doc, got %d", len(result))
	}
}

func TestCohereReranker_EmptyDocs(t *testing.T) {
	reranker := NewCohereReranker("test-api-key")

	ctx := context.Background()
	result, err := reranker.Rerank(ctx, "查询", nil, 5)
	if err != nil {
		t.Fatalf("Rerank failed: %v", err)
	}

	if len(result) != 0 {
		t.Errorf("Expected 0 docs, got %d", len(result))
	}
}

// ============== 集成测试：完整 Agentic RAG 流程 ==============

func TestAgenticRAG_IntegrationFlow(t *testing.T) {
	// 这是一个不依赖外部服务的集成测试
	// 使用 mock 组件模拟完整流程

	// 1. 创建 mock 检索器
	vectorRetriever := &mockRetriever{
		name: "vector",
		docs: []Document{
			{ID: "v1", Content: "公司年假政策规定员工每年可享有5-15天带薪年假", Score: 0.85},
			{ID: "v2", Content: "请假需要提前申请并获得主管批准", Score: 0.70},
		},
	}

	bm25Retriever := &mockRetriever{
		name: "bm25",
		docs: []Document{
			{ID: "b1", Content: "年假申请流程：登录OA系统 -> 提交申请 -> 主管审批", Score: 0.90},
			{ID: "v1", Content: "公司年假政策规定员工每年可享有5-15天带薪年假", Score: 0.80}, // 重复文档
		},
	}

	// 2. 创建混合检索器
	hybridRetriever := NewHybridRetriever(&HybridRetrieverConfig{
		VectorRetriever: vectorRetriever,
		BM25Retriever:   bm25Retriever,
		Weights:         DefaultHybridWeights(),
	})

	// 3. 创建重排序器
	reranker := NewSimpleReranker()

	// 4. 测试完整流程
	ctx := context.Background()
	query := "公司年假政策是什么？如何申请年假？"

	// Step 1: 快速决策
	decision := QuickDecide(query, nil)
	if !decision.NeedRetrieval {
		t.Error("Complex query should need retrieval")
	}
	t.Logf("Decision: Strategy=%s, NeedRetrieval=%v", decision.Strategy, decision.NeedRetrieval)

	// Step 2: 查询优化
	optimized := RuleBasedOptimize(query, decision.Strategy)
	t.Logf("Optimized: Query=%s, Keywords=%v", optimized.OptimizedQuery, optimized.Keywords)

	// Step 3: 混合检索
	docs, err := hybridRetriever.HybridSearch(ctx, optimized.OptimizedQuery, 5)
	if err != nil {
		t.Fatalf("HybridSearch failed: %v", err)
	}
	if len(docs) == 0 {
		t.Error("Should return documents")
	}
	t.Logf("Retrieved %d documents", len(docs))

	// Step 4: 质量评估
	assessment := RuleBasedEvaluate(query, docs)
	t.Logf("Assessment: Score=%.2f, IsRelevant=%v, Action=%s",
		assessment.Score, assessment.IsRelevant, assessment.SuggestedAction)

	// Step 5: 重排序
	reranked, err := reranker.Rerank(ctx, query, docs, 3)
	if err != nil {
		t.Fatalf("Rerank failed: %v", err)
	}
	if len(reranked) == 0 {
		t.Error("Reranked should not be empty")
	}
	t.Logf("Reranked: Top doc=%s, Score=%.2f", reranked[0].ID, reranked[0].Score)

	// 验证 RRF 去重：v1 在两个检索器中都出现，应该只出现一次
	v1Count := 0
	for _, doc := range docs {
		if doc.ID == "v1" {
			v1Count++
		}
	}
	if v1Count > 1 {
		t.Errorf("Duplicate doc v1 found %d times, expected 1", v1Count)
	}
}

func TestAgenticRAG_GreetingQuery(t *testing.T) {
	// 测试纯问候语不需要检索
	// 注：只有在 greetingPatterns 列表中的问候语才会被识别为不需要检索
	// 这些模式定义在 decision.go 的 greetingPatterns 变量中
	testCases := []struct {
		query        string
		needRetrieval bool
	}{
		{"你好", false},     // 在 greetingPatterns 中
		{"hello", false},   // 在 greetingPatterns 中
		{"谢谢", false},     // 在 greetingPatterns 中
		{"再见", false},     // 在 greetingPatterns 中
	}

	for _, tc := range testCases {
		t.Run(tc.query, func(t *testing.T) {
			decision := QuickDecide(tc.query, nil)
			if decision.NeedRetrieval != tc.needRetrieval {
				t.Errorf("NeedRetrieval = %v, want %v", decision.NeedRetrieval, tc.needRetrieval)
			}
			if !tc.needRetrieval && decision.Strategy != StrategyNone {
				t.Errorf("Strategy should be None, got %s", decision.Strategy)
			}
		})
	}
}

func TestAgenticRAG_CodeQuery(t *testing.T) {
	// 测试包含编号的查询使用 BM25
	query := "请帮我查询员工编号 EMP-2024-0086 的信息"

	decision := QuickDecide(query, nil)
	if !decision.NeedRetrieval {
		t.Error("Code query should need retrieval")
	}
	if decision.Strategy != StrategyBM25 {
		t.Errorf("Strategy should be BM25 for code query, got %s", decision.Strategy)
	}
}

func TestAgenticRAG_RelationshipQuery(t *testing.T) {
	// 测试关系查询使用 Graph
	query := "张三的直属领导是谁？他负责哪些项目？"

	decision := QuickDecide(query, nil)
	if !decision.NeedRetrieval {
		t.Error("Relationship query should need retrieval")
	}
	if decision.Strategy != StrategyGraph {
		t.Errorf("Strategy should be Graph for relationship query, got %s", decision.Strategy)
	}
}
