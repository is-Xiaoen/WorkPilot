package agentic_rag

import (
	"AIWrokHelper/pkg/jsonparser"
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/pkg/errors"
)

// QueryOptimizer 查询优化器
// 职责：优化用户查询以提高检索效果
type QueryOptimizer struct {
	model model.BaseChatModel
}

// NewQueryOptimizer 创建查询优化器
func NewQueryOptimizer(chatModel model.BaseChatModel) *QueryOptimizer {
	return &QueryOptimizer{
		model: chatModel,
	}
}

// OptimizationResult 优化结果
type OptimizationResult struct {
	// OriginalQuery 原始查询
	OriginalQuery string `json:"original_query"`
	// OptimizedQuery 优化后的查询
	OptimizedQuery string `json:"optimized_query"`
	// Keywords 提取的关键词
	Keywords []string `json:"keywords"`
	// Entities 识别的实体
	Entities []string `json:"entities"`
	// Intent 识别的意图
	Intent string `json:"intent"`
	// Expansions 查询扩展（同义词等）
	Expansions []string `json:"expansions,omitempty"`
}

// optimizerPrompt 优化器提示词
const optimizerPrompt = `你是一个查询优化专家。优化用户查询以提高检索效果。

## 用户查询
{{QUERY}}

## 检索策略
{{STRATEGY}}

## 优化任务

1. **去除噪音**：移除语气词、冗余表达（"请问"、"我想知道"等）
2. **提取关键词**：识别核心检索词
3. **实体识别**：识别人名、项目名、文档编号等实体
4. **意图理解**：理解用户真正想要什么
5. **查询扩展**：添加同义词或相关词（适用于向量检索）

## 策略特定优化

- **vector**: 保留语义完整性，可适当扩展
- **bm25**: 精确提取关键词，保留专有名词原样
- **graph**: 突出实体和关系词
- **hybrid**: 综合优化

## 输出格式（严格 JSON）
{
  "optimized_query": "优化后的查询文本",
  "keywords": ["关键词1", "关键词2"],
  "entities": ["实体1", "实体2"],
  "intent": "用户意图简述",
  "expansions": ["扩展词1", "扩展词2"]
}

请只输出 JSON，不要有其他内容。`

// Optimize 优化查询
func (o *QueryOptimizer) Optimize(ctx context.Context, query string, strategy RetrievalStrategy) (*OptimizationResult, error) {
	// 构建提示词
	prompt := strings.ReplaceAll(optimizerPrompt, "{{QUERY}}", query)
	prompt = strings.ReplaceAll(prompt, "{{STRATEGY}}", string(strategy))

	// 调用 LLM
	messages := []*schema.Message{
		{Role: schema.User, Content: prompt},
	}

	resp, err := o.model.Generate(ctx, messages)
	if err != nil {
		// LLM 调用失败，使用规则优化
		return o.ruleBasedOptimize(query, strategy), nil
	}

	// 解析响应
	result, err := parseOptimizationResponse(resp.Content)
	if err != nil {
		// 解析失败，使用规则优化
		return o.ruleBasedOptimize(query, strategy), nil
	}

	result.OriginalQuery = query
	return result, nil
}

// ruleBasedOptimize 基于规则的优化（作为 LLM 的降级方案）
func (o *QueryOptimizer) ruleBasedOptimize(query string, strategy RetrievalStrategy) *OptimizationResult {
	return RuleBasedOptimize(query, strategy)
}

// RuleBasedOptimize 导出的规则优化函数（用于测试和快速场景）
func RuleBasedOptimize(query string, strategy RetrievalStrategy) *OptimizationResult {
	optimized := query

	// 1. 去除常见噪音词
	noiseWords := []string{
		"请问", "我想知道", "你能告诉我", "帮我查一下", "麻烦问下",
		"想了解", "请告诉我", "能不能", "可以吗", "吗？", "呢？",
		"啊", "呀", "哦", "嗯", "那个", "就是",
	}
	for _, noise := range noiseWords {
		optimized = strings.ReplaceAll(optimized, noise, "")
	}
	optimized = strings.TrimSpace(optimized)

	// 2. 提取关键词
	keywords := extractKeywords(optimized)

	// 3. 识别实体
	entities := extractEntities(optimized)

	// 4. 推断意图
	intent := inferIntent(optimized)

	// 5. 根据策略进行特定优化
	switch strategy {
	case StrategyBM25:
		// BM25 策略：保留精确关键词
		if len(keywords) > 0 {
			optimized = strings.Join(keywords, " ")
		}
	case StrategyGraph:
		// 图谱策略：突出实体
		if len(entities) > 0 {
			optimized = strings.Join(entities, " ") + " " + optimized
		}
	case StrategyVector:
		// 向量策略：保持语义完整
		// 不做额外处理
	case StrategyHybrid:
		// 混合策略：保持原样
	}

	return &OptimizationResult{
		OriginalQuery:  query,
		OptimizedQuery: optimized,
		Keywords:       keywords,
		Entities:       entities,
		Intent:         intent,
	}
}

// extractKeywords 提取关键词
func extractKeywords(text string) []string {
	// 简单的关键词提取：移除停用词后的有意义词汇
	stopWords := map[string]bool{
		"的": true, "是": true, "在": true, "有": true, "和": true,
		"与": true, "了": true, "也": true, "就": true, "都": true,
		"而": true, "及": true, "着": true, "或": true, "一个": true,
		"一": true, "不": true, "这": true, "那": true, "什么": true,
		"怎么": true, "如何": true, "为什么": true, "哪些": true, "哪个": true,
	}

	// 简单分词（按空格和标点）
	re := regexp.MustCompile(`[\s，。？！、；：""''（）【】\[\]{}]+`)
	parts := re.Split(text, -1)

	var keywords []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || len(part) < 2 {
			continue
		}
		if !stopWords[part] {
			keywords = append(keywords, part)
		}
	}

	return keywords
}

// extractEntities 提取实体
func extractEntities(text string) []string {
	var entities []string
	runes := []rune(text)

	// 1. 识别人名模式（X经理、X总、张三等）
	// 使用常见姓氏直接匹配
	titleSuffixes := []string{"经理", "总", "主任", "组长", "工程师", "专员"}
	for _, suffix := range titleSuffixes {
		if idx := strings.Index(text, suffix); idx > 0 {
			// 转换为 rune 索引以正确处理中文字符
			runeIdx := len([]rune(text[:idx]))
			// 提取前面2-3个字符作为名字
			start := runeIdx - 3 // 最多3个汉字
			if start < 0 {
				start = 0
			}
			name := string(runes[start:runeIdx]) + suffix
			if len([]rune(name)) > 1 { // 至少有一个汉字名字
				entities = append(entities, name)
			}
		}
	}

	// 常见姓氏列表
	surnames := []string{"张", "王", "李", "赵", "刘", "陈", "杨", "黄", "周", "吴", "徐", "孙", "马", "朱", "胡", "林", "郭", "何", "高", "罗"}
	for _, surname := range surnames {
		if idx := strings.Index(text, surname); idx >= 0 {
			// 转换为 rune 索引
			runeIdx := len([]rune(text[:idx]))
			// 提取姓+1-2个字作为名字（简单启发式）
			end := runeIdx + 3 // 姓氏1个字 + 最多2个字名字
			if end > len(runes) {
				end = len(runes)
			}
			nameRunes := runes[runeIdx:end]
			// 只保留到第一个非汉字字符
			validLen := len(nameRunes)
			for i, r := range nameRunes {
				if i > 0 && (r < 0x4e00 || r > 0x9fa5) && r != '经' && r != '总' {
					validLen = i
					break
				}
			}
			name := string(nameRunes[:validLen])
			if len([]rune(name)) >= 2 && len([]rune(name)) <= 4 { // 2-4个汉字
				entities = append(entities, name)
			}
		}
	}

	// 2. 识别项目/文档编号
	codePattern := regexp.MustCompile(`[A-Za-z]{1,5}[-_]?\d{4,}`)
	codes := codePattern.FindAllString(text, -1)
	entities = append(entities, codes...)

	// 3. 识别常见实体词
	entityKeywords := []string{"项目", "部门", "团队", "系统", "平台", "服务"}
	for _, kw := range entityKeywords {
		if idx := strings.Index(text, kw); idx >= 0 {
			// 转换为 rune 索引
			runeIdx := len([]rune(text[:idx]))
			// 尝试提取 "XX项目" 格式（前面最多10个字符）
			start := runeIdx - 10 // 最多10个汉字
			if start < 0 {
				start = 0
			}
			prefix := string(runes[start:runeIdx])
			// 取最后2-10个有效字符
			name := prefix + kw
			if len(prefix) > 0 {
				entities = append(entities, name)
			}
		}
	}

	// 去重
	return uniqueStrings(entities)
}

// inferIntent 推断意图
func inferIntent(text string) string {
	textLower := strings.ToLower(text)

	// 查询类
	if strings.Contains(text, "查询") || strings.Contains(text, "查找") ||
		strings.Contains(text, "搜索") || strings.Contains(text, "找") {
		return "查询信息"
	}

	// 了解/学习类
	if strings.Contains(text, "什么是") || strings.Contains(text, "如何") ||
		strings.Contains(text, "怎么") || strings.Contains(text, "怎样") {
		return "了解学习"
	}

	// 比较类
	if strings.Contains(text, "区别") || strings.Contains(text, "比较") ||
		strings.Contains(text, "对比") || strings.Contains(textLower, "vs") {
		return "比较分析"
	}

	// 原因类
	if strings.Contains(text, "为什么") || strings.Contains(text, "原因") {
		return "寻求原因"
	}

	// 列举类
	if strings.Contains(text, "有哪些") || strings.Contains(text, "列举") ||
		strings.Contains(text, "包括") {
		return "列举枚举"
	}

	return "信息检索"
}

// uniqueStrings 字符串去重
func uniqueStrings(strs []string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, s := range strs {
		if s != "" && !seen[s] {
			seen[s] = true
			result = append(result, s)
		}
	}
	return result
}

// parseOptimizationResponse 解析优化响应
func parseOptimizationResponse(content string) (*OptimizationResult, error) {
	jsonStr := jsonparser.ExtractJSON(content)

	var result OptimizationResult
	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return nil, errors.Wrap(err, "parse optimization JSON failed")
	}

	return &result, nil
}

// QuickOptimize 快速优化（不使用 LLM）
func QuickOptimize(query string) string {
	result := RuleBasedOptimize(query, StrategyVector)
	return result.OptimizedQuery
}

// ExpandQuery 查询扩展（添加同义词）
// 用于向量检索时增加召回率
func ExpandQuery(query string) []string {
	synonyms := map[string][]string{
		"请假":  {"休假", "假期", "年假", "事假", "病假"},
		"报销":  {"费用", "发票", "报账"},
		"审批":  {"批准", "审核", "签批"},
		"员工":  {"职工", "同事", "人员"},
		"政策":  {"规定", "制度", "规则"},
		"工资":  {"薪资", "薪酬", "待遇"},
		"考勤":  {"打卡", "出勤", "签到"},
		"培训":  {"学习", "课程", "培养"},
		"绩效":  {"KPI", "考核", "业绩"},
		"项目":  {"工程", "任务"},
		"会议":  {"例会", "周会", "晨会"},
		"文档":  {"文件", "资料"},
	}

	var expansions []string
	for keyword, syns := range synonyms {
		if strings.Contains(query, keyword) {
			expansions = append(expansions, syns...)
		}
	}

	return expansions
}
