package toolx

import (
	"AIWrokHelper/internal/domain"
	"AIWrokHelper/internal/svc"
	"AIWrokHelper/pkg/curl"
	"AIWrokHelper/pkg/httpx"
	"AIWrokHelper/pkg/jsonparser"
	"AIWrokHelper/pkg/token"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ApprovalFind 结构体实现审批查询工具
// 用于处理"查询审批记录"相关的意图
type ApprovalFind struct {
	svc          *svc.ServiceContext   // 服务上下文，包含配置和依赖
	outputparser jsonparser.Structured // 结构化解析器，用于定义 AI 调用此工具时必须提供的参数格式
}

// NewApprovalFind 初始化审批查询工具
// 定义了 AI 在调用此工具时需要提取的参数结构（Schema）
func NewApprovalFind(svc *svc.ServiceContext) *ApprovalFind {
	return &ApprovalFind{
		svc: svc,
		// 定义工具的输入 Schema。
		// 当 AI 决定使用这个工具时，它会尝试从用户的自然语言中提取以下字段：
		// type(审批类型), id(审批单号), status(状态), createId(创建人)
		outputparser: jsonparser.NewStructured([]jsonparser.ResponseSchema{
			{
				Name:        "type",
				Description: "approval type; enum : 0. General, 1. Leave, 2. Card replacement, 3. Go out, 4. Reimbursement, 5. Payment, 6. Purchase, 7. Collection; number to be completed", // 审批类型的枚举值
				Type:        "int",
			}, {
				Name:        "id",
				Description: "approval id", // 审批单 ID
			}, {
				Name:        "status",
				Description: "approval status; enum : 0. No beginning, 1. In progress 2. Done-Passed, 3. Revocation, 4. refused; number to be completed", // 审批状态的枚举值
			}, {
				Name:        "createId",
				Description: "id of creator", // 创建人 ID
			},
		}),
	}
}

// Name 返回工具的唯一标识名称
// LLM 通过这个名字来识别工具
func (a *ApprovalFind) Name() string {
	return "approval_find"
}

// Description 返回工具的详细描述和使用指南
// 这是 Prompt 的一部分，告诉 LLM 在什么场景下应该选择使用这个工具
func (a *ApprovalFind) Description() string {
	return `
    a approval find interface.
    use when you need to find, query, search or list approvals.
    use when user asks: "我的审批", "查询审批", "有哪些审批", "审批单", "find my approvals", "审批进度", "审批状态", etc.
    If user doesn't provide specific conditions (id, type, status, createId), query all approvals of current user by leaving those fields empty.
    If the condition is null, return {}
    keep Chinese output.
` + a.outputparser.GetFormatInstructions() // 附加 Schema 格式说明，强制 AI 输出符合 JSON 结构
}

// Call 是工具的执行入口
// input: LLM 根据 Schema 生成的 JSON 格式参数字符串
func (a *ApprovalFind) Call(ctx context.Context, input string) (string, error) {
	// 1. 解析 LLM 生成的 JSON 参数字符串为 Map
	out, err := a.outputparser.Parse(input)
	if err != nil {
		return "", err
	}

	data := out.(map[string]any)
	if data == nil {
		data = make(map[string]any)
	}

	// 2. 注入上下文信息
	// AI查询时默认查询当前用户提交的审批（Type=1 在后端 API 中通常表示"我发起的"）
	// 注意：这里的 "type"=1 可能与 Schema 中的 "type" (审批类型如请假、报销) 发生字段冲突或特定业务映射，需结合后端文档理解
	data["type"] = 1                   // 强制指定查询范围为"我提交的"
	data["userId"] = token.GetUId(ctx) // 从 Context 中获取当前登录用户的 ID

	// 3. 设置默认分页大小，防止一次返回太多数据
	if data["count"] == nil {
		data["count"] = 10
	}

	// 4. 调用后端微服务/API 接口获取审批列表数据
	res, err := curl.GetRequest(token.GetTokenStr(ctx), a.svc.Config.Host+"/v1/approval/list", data)
	if err != nil {
		return "", err
	}

	// 5. 解析 API 响应并格式化为人类可读的字符串（Markdown 格式）
	// 对标 Java 版本的 handleFindApproval 方法
	return a.formatApprovalList(res)
}

// formatApprovalList 格式化审批列表输出
// 将后端返回的 JSON 数据转换为用户友好的文本列表
// 对标Java版本的handleFindApproval方法（ApprovalAIHandler.java:326-371）
func (a *ApprovalFind) formatApprovalList(res []byte) (string, error) {
	// 1. 解析 HTTP 外层响应结构
	var apiResponse httpx.Response
	if err := json.Unmarshal(res, &apiResponse); err != nil {
		return "", err
	}

	// 2. 检查业务状态码
	if apiResponse.Code != 200 {
		return "", errors.New(apiResponse.Msg)
	}

	// 3. 解析内部 Data 字段为 ApprovalListResp 结构
	var listResp domain.ApprovalListResp
	dataBytes, err := json.Marshal(apiResponse.Data)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(dataBytes, &listResp); err != nil {
		return "", err
	}

	// 4. 处理空数据情况
	if listResp.List == nil || len(listResp.List) == 0 {
		return "您当前没有审批记录。", nil
	}

	// 5. 格式化输出审批列表（使用 StringBuilder 拼接字符串）
	// 对标Java版本第343-365行
	var result strings.Builder
	result.WriteString(fmt.Sprintf("找到 %d 个审批单:\n\n", len(listResp.List)))

	for i, approval := range listResp.List {
		// 格式化序号、提交人姓名和标题
		result.WriteString(fmt.Sprintf("%d. 【%s 提交的】%s\n",
			i+1,
			getCreatorName(approval),
			getApprovalTitle(approval)))

		// 格式化审批类型和当前状态
		result.WriteString(fmt.Sprintf("类型: %s\n", getApprovalTypeName(approval.Type)))
		result.WriteString(fmt.Sprintf("状态: %s\n", getApprovalStatusName(approval.Status)))

		// 格式化创建时间
		result.WriteString(fmt.Sprintf("创建时间: %s\n",
			formatTimestamp(approval.CreateAt)))

		// 显示审批详情摘要
		result.WriteString(fmt.Sprintf("详情: 【%s】 %s\n",
			approval.Title, approval.Abstract))

		result.WriteString("\n")
	}

	return result.String(), nil
}

// getCreatorName 辅助函数：获取创建者名称
// 逻辑：尝试从标题中的【】括号内提取名字，如果提取失败则返回"未知"
func getCreatorName(approval *domain.ApprovalList) string {
	// 从标题中提取创建者名称（标题格式通常为"【创建者】xxx审批"）
	title := approval.Title
	if strings.Contains(title, "【") && strings.Contains(title, "】") {
		start := strings.Index(title, "【") + len("【")
		end := strings.Index(title, "】")
		if start < end {
			return title[start:end]
		}
	}
	return "未知"
}

// getApprovalTitle 辅助函数：获取审批标题
func getApprovalTitle(approval *domain.ApprovalList) string {
	return approval.Title
}

// getApprovalTypeName 辅助函数：将审批类型 ID 转换为中文名称
// 对标 Java 版本 ApprovalType 枚举
func getApprovalTypeName(approvalType int) string {
	switch approvalType {
	case 1:
		return "通用审批"
	case 2:
		return "请假审批"
	case 3:
		return "补卡审批"
	case 4:
		return "外出审批"
	case 5:
		return "报销审批"
	case 6:
		return "付款审批"
	case 7:
		return "采购审批"
	case 8:
		return "收款审批"
	default:
		return "其他"
	}
}

// getApprovalStatusName 辅助函数：将审批状态 ID 转换为中文名称
// 对标 Java 版本 ApprovalStatus 枚举
func getApprovalStatusName(status int) string {
	switch status {
	case 0:
		return "未开始"
	case 1:
		return "进行中"
	case 2:
		return "已通过"
	case 3:
		return "已撤销"
	case 4:
		return "已拒绝"
	default:
		return "未知状态"
	}
}

// formatTimestamp 辅助函数：将 Unix 时间戳格式化为 "YYYY-MM-DD HH:MM" 字符串
// 对标 Java 版本第 395-404 行
func formatTimestamp(timestamp int64) string {
	if timestamp == 0 {
		return "未设置"
	}
	t := time.Unix(timestamp, 0)
	return t.Format("2006-01-02 15:04")
}
