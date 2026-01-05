package toolx

var (
	// Success 工具执行成功的标准消息
	Success = `executes successfully. `

	// SuccessWithData 带数据的成功消息模板，指导AI保持原始输出格式
	SuccessWithData = `
executes successfully.
After you have determined the final answer, you should not make changes to the content, do not summarize the content, do not output your thoughts, and only keep the output of the original results.
Keep the output in json format as follows.\n
`
)
