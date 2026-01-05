package agentic_rag

import (
	"AIWrokHelper/pkg/jsonparser"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/pkg/errors"
)

// QualityEvaluator 检索质量评估器
// 评估检索结果是否与查询相关、是否足够回答问题
type QualityEvaluator struct {
	model model.BaseChatModel
}

// NewQualityEvaluator 创建质量评估器
func NewQualityEvaluator(chatModel model.BaseChatModel) *QualityEvaluator {
	return &QualityEvaluator{
		model: chatModel,
	}
}

const evaluatorPrompt = `你是一个检索质量评估专家。评估检索结果是否能够回答用户问题。

## 用户问题
{{QUERY}}

## 检索结果
{{DOCUMENTS}}

## 评估维度

1. **相关性** (0-1): 检索结果与问题的相关程度
2. **完整性** (0-1): 检索结果是否包含足够信息回答问题
3. **准确性** (0-1): 信息是否可靠、不矛盾

## 输出格式（严格 JSON）
{
  "score": 0.0到1.0之间的综合分数,
  "is_relevant": true或false,
  "suggested_action": "建议的后续动作（vector/bm25/graph/hybrid/none）",
  "reasoning": "评估理由"
}

请只输出 JSON，不要有其他内容。`

// Evaluate 评估检索质量
func (e *QualityEvaluator) Evaluate(ctx context.Context, query string, docs []Document) (*QualityAssessment, error) {
	if len(docs) == 0 {
		return &QualityAssessment{
			Score:           0,
			IsRelevant:      false,
			SuggestedAction: "hybrid",
			Reasoning:       "无检索结果",
		}, nil
	}

	// 构建文档字符串
	var docBuilder strings.Builder
	for i, doc := range docs {
		docBuilder.WriteString("### 文档 ")
		docBuilder.WriteString(string(rune('1' + i)))
		docBuilder.WriteString(" (来源: ")
		docBuilder.WriteString(doc.Source)
		docBuilder.WriteString(", 分数: ")
		docBuilder.WriteString(formatFloat(doc.Score))
		docBuilder.WriteString(")\n")
		// 截取内容，避免过长
		content := doc.Content
		if len(content) > 500 {
			content = content[:500] + "..."
		}
		docBuilder.WriteString(content)
		docBuilder.WriteString("\n\n")
	}

	// 构建提示词
	prompt := strings.ReplaceAll(evaluatorPrompt, "{{QUERY}}", query)
	prompt = strings.ReplaceAll(prompt, "{{DOCUMENTS}}", docBuilder.String())

	// 调用 LLM
	messages := []*schema.Message{
		{Role: schema.User, Content: prompt},
	}

	resp, err := e.model.Generate(ctx, messages)
	if err != nil {
		// LLM 调用失败，使用规则评估
		return RuleBasedEvaluate(query, docs), nil
	}

	// 解析响应
	assessment, err := parseAssessmentResponse(resp.Content)
	if err != nil {
		return RuleBasedEvaluate(query, docs), nil
	}

	return assessment, nil
}

// RuleBasedEvaluate 基于规则的质量评估
func RuleBasedEvaluate(query string, docs []Document) *QualityAssessment {
	if len(docs) == 0 {
		return &QualityAssessment{
			Score:           0,
			IsRelevant:      false,
			SuggestedAction: "hybrid",
			Reasoning:       "无检索结果",
		}
	}

	// 1. 计算平均分数
	var totalScore float64
	for _, doc := range docs {
		totalScore += doc.Score
	}
	avgScore := totalScore / float64(len(docs))

	// 2. 关键词匹配度
	queryKeywords := extractKeywords(query)
	matchedDocs := 0
	totalMatches := 0

	for _, doc := range docs {
		docLower := strings.ToLower(doc.Content)
		matchedInDoc := false
		for _, kw := range queryKeywords {
			if strings.Contains(docLower, strings.ToLower(kw)) {
				totalMatches++
				matchedInDoc = true
			}
		}
		if matchedInDoc {
			matchedDocs++
		}
	}

	// 文档覆盖率
	docCoverage := float64(matchedDocs) / float64(len(docs))
	// 关键词覆盖率
	kwCoverage := 0.0
	if len(queryKeywords) > 0 {
		kwCoverage = float64(totalMatches) / float64(len(queryKeywords)*len(docs))
		if kwCoverage > 1 {
			kwCoverage = 1
		}
	}

	// 3. 综合评分
	score := avgScore*0.3 + docCoverage*0.4 + kwCoverage*0.3
	if score > 1 {
		score = 1
	}

	// 4. 确定建议动作
	var suggestedAction string
	var reasoning string

	if score >= 0.7 {
		suggestedAction = "none"
		reasoning = "检索质量良好，无需调整"
	} else if score >= 0.5 {
		suggestedAction = "hybrid"
		reasoning = "检索质量中等，建议使用混合检索补充"
	} else if avgScore > 0.3 && docCoverage < 0.5 {
		suggestedAction = "bm25"
		reasoning = "语义相关但关键词匹配不足，建议关键词检索"
	} else if avgScore < 0.3 && docCoverage > 0.5 {
		suggestedAction = "vector"
		reasoning = "关键词匹配但语义相关度低，建议向量检索"
	} else {
		suggestedAction = "hybrid"
		reasoning = "检索质量较差，建议混合检索"
	}

	return &QualityAssessment{
		Score:           score,
		IsRelevant:      score >= 0.4,
		SuggestedAction: suggestedAction,
		Reasoning:       reasoning,
	}
}

// parseAssessmentResponse 解析评估响应
func parseAssessmentResponse(content string) (*QualityAssessment, error) {
	jsonStr := jsonparser.ExtractJSON(content)

	var result QualityAssessment
	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return nil, errors.Wrap(err, "parse assessment JSON failed")
	}

	return &result, nil
}

// formatFloat 格式化浮点数，保留2位小数并去除尾部零
func formatFloat(f float64) string {
	s := strconv.FormatFloat(f, 'f', 2, 64)
	// 去除尾部多余的零和小数点
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}

// ============== Reranker 实现 ==============

// SimpleReranker 简单重排序器（基于关键词匹配）
// 用于没有外部 Rerank API 时的降级方案
type SimpleReranker struct{}

// NewSimpleReranker 创建简单重排序器
func NewSimpleReranker() *SimpleReranker {
	return &SimpleReranker{}
}

// Rerank 重排序
func (r *SimpleReranker) Rerank(ctx context.Context, query string, docs []Document, topK int) ([]Document, error) {
	if len(docs) == 0 {
		return docs, nil
	}

	// 提取查询关键词
	keywords := extractKeywords(query)

	// 计算每个文档的重排分数
	type scoredDoc struct {
		doc   Document
		score float64
	}

	scored := make([]scoredDoc, len(docs))
	for i, doc := range docs {
		// 计算关键词匹配度
		matchScore := 0.0
		docLower := strings.ToLower(doc.Content)
		for _, kw := range keywords {
			if strings.Contains(docLower, strings.ToLower(kw)) {
				matchScore += 1.0
			}
		}
		if len(keywords) > 0 {
			matchScore /= float64(len(keywords))
		}

		// 综合原始分数和匹配分数
		rerankScore := doc.Score*0.6 + matchScore*0.4

		scored[i] = scoredDoc{
			doc:   doc,
			score: rerankScore,
		}
	}

	// 按新分数排序
	for i := 0; i < len(scored)-1; i++ {
		for j := i + 1; j < len(scored); j++ {
			if scored[j].score > scored[i].score {
				scored[i], scored[j] = scored[j], scored[i]
			}
		}
	}

	// 取 TopK
	result := make([]Document, 0, topK)
	for i := 0; i < len(scored) && i < topK; i++ {
		doc := scored[i].doc
		doc.Score = scored[i].score
		result = append(result, doc)
	}

	return result, nil
}

// LLMReranker 基于 LLM 的重排序器
// 使用 LLM 判断文档与查询的相关性
type LLMReranker struct {
	model model.BaseChatModel
}

// NewLLMReranker 创建 LLM 重排序器
func NewLLMReranker(chatModel model.BaseChatModel) *LLMReranker {
	return &LLMReranker{model: chatModel}
}

const rerankPrompt = `对以下文档与查询的相关性进行评分（0-10分）。

查询：{{QUERY}}

文档内容：
{{DOCUMENT}}

请只输出一个数字（0-10），不要有其他内容。`

// Rerank 重排序
func (r *LLMReranker) Rerank(ctx context.Context, query string, docs []Document, topK int) ([]Document, error) {
	if len(docs) == 0 {
		return docs, nil
	}

	// 对每个文档评分
	type scoredDoc struct {
		doc   Document
		score float64
	}

	scored := make([]scoredDoc, len(docs))
	for i, doc := range docs {
		score, err := r.scoreDocument(ctx, query, doc)
		if err != nil {
			// 评分失败，使用原始分数
			score = doc.Score
		}
		scored[i] = scoredDoc{
			doc:   doc,
			score: score,
		}
	}

	// 按分数排序
	for i := 0; i < len(scored)-1; i++ {
		for j := i + 1; j < len(scored); j++ {
			if scored[j].score > scored[i].score {
				scored[i], scored[j] = scored[j], scored[i]
			}
		}
	}

	// 取 TopK
	result := make([]Document, 0, topK)
	for i := 0; i < len(scored) && i < topK; i++ {
		doc := scored[i].doc
		doc.Score = scored[i].score / 10.0 // 归一化到 0-1
		result = append(result, doc)
	}

	return result, nil
}

// scoreDocument 对单个文档评分
func (r *LLMReranker) scoreDocument(ctx context.Context, query string, doc Document) (float64, error) {
	// 截取文档内容
	content := doc.Content
	if len(content) > 1000 {
		content = content[:1000] + "..."
	}

	prompt := strings.ReplaceAll(rerankPrompt, "{{QUERY}}", query)
	prompt = strings.ReplaceAll(prompt, "{{DOCUMENT}}", content)

	messages := []*schema.Message{
		{Role: schema.User, Content: prompt},
	}

	resp, err := r.model.Generate(ctx, messages)
	if err != nil {
		return 0, err
	}

	// 解析分数
	scoreStr := strings.TrimSpace(resp.Content)
	var score float64
	if err := json.Unmarshal([]byte(scoreStr), &score); err != nil {
		// 尝试提取数字
		for _, r := range scoreStr {
			if r >= '0' && r <= '9' {
				score = float64(r - '0')
				break
			}
		}
	}

	if score > 10 {
		score = 10
	}
	if score < 0 {
		score = 0
	}

	return score, nil
}

// CohereReranker Cohere API 重排序器
// 使用 Cohere Rerank API 对文档进行专业重排序
//
// Cohere Rerank 特点：
// - 专为重排序训练的模型
// - 支持多语言（包括中文）
// - 比 LLM 重排更快、更便宜
type CohereReranker struct {
	apiKey   string
	endpoint string
	model    string
	client   httpClient
}

// httpClient HTTP 客户端接口（便于测试）
type httpClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// CohereRerankerConfig Cohere 重排序器配置
type CohereRerankerConfig struct {
	APIKey   string // Cohere API Key
	Endpoint string // API 端点（可选，默认 https://api.cohere.ai/v1/rerank）
	Model    string // 模型名称（可选，默认 rerank-multilingual-v3.0）
	Timeout  time.Duration
}

// NewCohereReranker 创建 Cohere 重排序器
func NewCohereReranker(apiKey string) *CohereReranker {
	return NewCohereRerankerWithConfig(&CohereRerankerConfig{
		APIKey: apiKey,
	})
}

// NewCohereRerankerWithConfig 使用配置创建 Cohere 重排序器
func NewCohereRerankerWithConfig(cfg *CohereRerankerConfig) *CohereReranker {
	endpoint := cfg.Endpoint
	if endpoint == "" {
		endpoint = "https://api.cohere.ai/v1/rerank"
	}

	model := cfg.Model
	if model == "" {
		model = "rerank-multilingual-v3.0" // 支持中文的多语言模型
	}

	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	return &CohereReranker{
		apiKey:   cfg.APIKey,
		endpoint: endpoint,
		model:    model,
		client:   &http.Client{Timeout: timeout},
	}
}

// cohereRerankRequest Cohere Rerank API 请求
type cohereRerankRequest struct {
	Model           string   `json:"model"`
	Query           string   `json:"query"`
	Documents       []string `json:"documents"`
	TopN            int      `json:"top_n,omitempty"`
	ReturnDocuments bool     `json:"return_documents"`
}

// cohereRerankResponse Cohere Rerank API 响应
type cohereRerankResponse struct {
	Results []cohereRerankResult `json:"results"`
}

type cohereRerankResult struct {
	Index          int     `json:"index"`
	RelevanceScore float64 `json:"relevance_score"`
}

// Rerank 使用 Cohere API 重排序
func (r *CohereReranker) Rerank(ctx context.Context, query string, docs []Document, topK int) ([]Document, error) {
	if len(docs) == 0 {
		return docs, nil
	}

	// 检查 API Key
	if r.apiKey == "" {
		// 降级到简单重排序
		return NewSimpleReranker().Rerank(ctx, query, docs, topK)
	}

	// 提取文档内容
	docContents := make([]string, len(docs))
	for i, doc := range docs {
		content := doc.Content
		// Cohere 有输入长度限制，截取过长内容
		if len(content) > 4000 {
			content = content[:4000]
		}
		docContents[i] = content
	}

	// 构建请求
	reqBody := cohereRerankRequest{
		Model:           r.model,
		Query:           query,
		Documents:       docContents,
		TopN:            topK,
		ReturnDocuments: false,
	}

	reqBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, errors.Wrap(err, "marshal cohere request")
	}

	// 创建 HTTP 请求
	req, err := http.NewRequestWithContext(ctx, "POST", r.endpoint, bytes.NewReader(reqBytes))
	if err != nil {
		return nil, errors.Wrap(err, "create cohere request")
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+r.apiKey)

	// 执行请求
	resp, err := r.client.Do(req)
	if err != nil {
		// 网络错误，降级到简单重排序
		return NewSimpleReranker().Rerank(ctx, query, docs, topK)
	}
	defer resp.Body.Close()

	// 检查响应状态
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		// API 错误，降级到简单重排序
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			return NewSimpleReranker().Rerank(ctx, query, docs, topK)
		}
		return nil, fmt.Errorf("cohere rerank failed: %d - %s", resp.StatusCode, string(body))
	}

	// 解析响应
	var rerankResp cohereRerankResponse
	if err := json.NewDecoder(resp.Body).Decode(&rerankResp); err != nil {
		return nil, errors.Wrap(err, "decode cohere response")
	}

	// 根据重排结果构建输出
	result := make([]Document, 0, len(rerankResp.Results))
	for _, r := range rerankResp.Results {
		if r.Index >= 0 && r.Index < len(docs) {
			doc := docs[r.Index]
			doc.Score = r.RelevanceScore
			result = append(result, doc)
		}
	}

	return result, nil
}

// SetHTTPClient 设置自定义 HTTP 客户端（用于测试）
func (r *CohereReranker) SetHTTPClient(client httpClient) {
	r.client = client
}
