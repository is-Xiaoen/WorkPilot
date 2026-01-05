# AIWorkHelper

企业智能办公助手，集成 LLM 能力实现智能任务管理、知识库检索、会议纪要生成等功能。

## 技术栈

| 组件 | 技术 | 用途 |
|------|------|------|
| 后端 | Go + Gin | REST API / WebSocket |
| LLM | Eino (字节跳动) | Multi-Agent 编排 |
| 全文检索 | Meilisearch | BM25 + 向量混合检索 |
| 知识图谱 | LightRAG (Python) | GraphRAG 检索 |
| 数据库 | MongoDB | 业务数据存储 |
| 前端 | Vue 3 + TypeScript | Web 界面 |

---

## 快速开始

### 1. 启动依赖服务

#### MongoDB（必需）

```powershell
# Docker 方式（推荐，带数据持久化）
docker run -d --name mongo `
  -p 27017:27017 `
  -v mongo_data:/data/db `
  --restart unless-stopped `
  mongo:6
```

验证：`docker logs mongo` 或访问 `mongodb://127.0.0.1:27017`

#### Meilisearch（必需 - 全文检索）

```powershell
# Docker 方式（推荐，带数据持久化）
docker run -d --name meilisearch -p 7700:7700 `
  -v meili_data:/meili_data `
  -e MEILI_MASTER_KEY="YourMasterKey123" `
  -e MEILI_NO_ANALYTICS=true `
  getmeili/meilisearch:v1.10
```

已创建：docker start meilisearch

验证：访问 http://127.0.0.1:7700

> **说明**：开发环境无需 API Key，生产环境可通过 `-e MEILI_MASTER_KEY=your_key` 设置

#### GraphRAG（知识图谱增强检索）

基于 [LightRAG](https://github.com/HKUDS/LightRAG)（香港大学 EMNLP2025）实现的知识图谱服务。

**方式一：使用安装脚本（推荐）**

```powershell
cd services/graphrag

# 运行安装脚本（自动创建虚拟环境并安装依赖）
.\setup.bat

# 配置 API Key（复制模板并编辑）
copy .env.example .env
notepad .env  # 填入 LLM_API_KEY

# 启动服务
.\start.bat
```

**方式二：手动安装**

```powershell
cd services/graphrag

# 1. 删除旧环境（如有问题）
Remove-Item -Recurse -Force venv

# 2. 创建虚拟环境（需要 Python 3.10+）
python -m venv venv

# 3. 激活虚拟环境
.\venv\Scripts\activate

# 4. 升级 pip
python -m pip install --upgrade pip

# 5. 安装依赖（如遇网络问题可使用清华镜像）
pip install -r requirements.txt
# 或: pip install -r requirements.txt -i https://pypi.tuna.tsinghua.edu.cn/simple

# 6. 配置环境变量
copy .env.example .env
# 编辑 .env，填入 LLM_API_KEY（与 Go 后端相同的 DashScope Key）

# 7. 启动服务
python main.py
```

验证：访问 http://127.0.0.1:8001/docs

**环境变量说明**（.env 文件）：
```
LLM_API_KEY=sk-xxx          # 必填，阿里云 DashScope API Key
LLM_MODEL=qwen-plus         # LLM 模型
EMBEDDING_MODEL=text-embedding-v3  # Embedding 模型
```

---

### 2. 配置文件

配置文件位于 `etc/local/api.yaml`，主要配置项：

```yaml
# MongoDB（必需）
Mongo:
  Hosts: ["127.0.0.1"]
  Port: 27017
  Database: "aiworkhelper"

# LLM（必需）- 阿里云 DashScope
LLM:
  Url: "https://dashscope.aliyuncs.com/compatible-mode/v1"
  ApiKey: "your-api-key"      # 见下方获取说明
  Model: "qwen-plus"

# Meilisearch（必需）
Meilisearch:
  Host: "http://127.0.0.1:7700"
  ApiKey: ""                   # 开发环境可为空
  Index: "knowledge"

# GraphRAG（可选）
GraphRAG:
  Endpoint: "http://127.0.0.1:8001"

# Cohere Reranker（可选 - 结果重排序）
Cohere:
  ApiKey: ""                   # 见下方获取说明
```

---

### 3. API Key 获取

#### DashScope（阿里云 - 必需）

1. 访问 https://dashscope.console.aliyun.com/
2. 注册/登录阿里云账号
3. 开通 DashScope 服务
4. 在「API-KEY 管理」创建密钥
5. 复制密钥填入配置文件的 `LLM.ApiKey`

#### Cohere Reranker（可选）

1. 访问 https://dashboard.cohere.com/
2. 注册账号（有免费额度）
3. 在 API Keys 页面创建密钥
4. 复制密钥填入配置文件的 `Cohere.ApiKey`

> **说明**：不配置 Cohere 时，系统会使用简单的重排序算法，不影响核心功能

---

### 4. 启动后端

```powershell
# 进入项目目录
cd E:\Project\Upgrade\AIWork\AIWorkHelper

# 启动（使用默认配置 etc/local/api.yaml）
go run main.go

# 或指定配置文件
go run main.go -f ./etc/dev/api.yaml
```

服务端口：
- HTTP API: http://127.0.0.1:8888
- WebSocket: ws://127.0.0.1:9000

---

### 5. 启动前端

```powershell
# 进入前端目录
cd E:\Project\Upgrade\AIWork\aiworkhelper-web

# 安装依赖（首次）
npm install

# 启动开发服务器
npm run dev
```

访问：http://127.0.0.1:5173

默认账号：`root` / `123456`

---

## 完整启动顺序

```powershell
# 1. 启动 Docker 容器
docker start mongo meilisearch

# 2. GraphRAG 服务（新 PowerShell 窗口）
cd services/graphrag
.\start.bat

# 3. Go 后端（新 PowerShell 窗口）
go run main.go

# 4. Vue 前端（新 PowerShell 窗口）
cd ..\aiworkhelper-web
npm run dev
```

**首次运行前**：
1. 确保 Docker Desktop 已启动
2. 执行 `services/graphrag/setup.bat` 安装 Python 依赖
3. 配置 `services/graphrag/.env` 填入 API Key

---

## 常见问题

### Q: 启动报错 `dial tcp 127.0.0.1:27017: connectex`

**原因**：MongoDB 未启动

**解决**：
```powershell
docker start mongo
# 或检查 Docker 是否安装
docker --version
```

### Q: 知识库上传后索引状态一直是"待同步"

**原因**：Meilisearch 或 GraphRAG 服务未启动

**解决**：
```powershell
# 检查 Meilisearch
curl http://127.0.0.1:7700/health

# 检查 GraphRAG
curl http://127.0.0.1:8001/health
```

### Q: GraphRAG 启动报错 `ModuleNotFoundError`

**原因**：Python 依赖未安装

**解决**：
```powershell
cd services/graphrag
.\venv\Scripts\activate
pip install -r requirements.txt
```

### Q: `uvicorn` 命令找不到

**解决**：使用 Python 模块方式启动
```powershell
python -m uvicorn main:app --host 0.0.0.0 --port 8001
```

---

## 项目结构

```
AIWorkHelper/
├── main.go                 # 应用入口
├── etc/local/api.yaml      # 本地配置（默认）
├── internal/               # 业务代码
│   ├── handler/            # HTTP/WebSocket 处理器
│   ├── logic/              # 业务逻辑
│   └── model/              # 数据模型
├── pkg/                    # 公共组件
│   ├── agentic_rag/        # Agentic RAG
│   ├── multi_agent/        # Multi-Agent 编排
│   └── knowledge/          # 知识库索引
└── services/
    └── graphrag/           # Python GraphRAG 服务
```

---

