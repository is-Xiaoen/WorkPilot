"""
GraphRAG Service 配置管理

支持从环境变量读取配置，便于 Docker 部署
"""

import os
from typing import Optional
from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    """服务配置"""

    # 服务配置
    HOST: str = "0.0.0.0"
    PORT: int = 8001
    DEBUG: bool = False

    # LightRAG 工作目录
    WORKING_DIR: str = "./lightrag_data"

    # LLM 配置 (用于实体/关系提取和查询回答)
    LLM_MODEL: str = "qwen-plus"
    LLM_API_KEY: str = ""
    LLM_BASE_URL: str = "https://dashscope.aliyuncs.com/compatible-mode/v1"

    # Embedding 配置 (用于向量检索)
    EMBEDDING_MODEL: str = "text-embedding-v3"
    EMBEDDING_API_KEY: Optional[str] = None  # 默认使用 LLM_API_KEY
    EMBEDDING_BASE_URL: str = "https://dashscope.aliyuncs.com/compatible-mode/v1"

    # 图存储配置
    GRAPH_STORAGE: str = "networkx"  # networkx 或 neo4j
    NEO4J_URI: Optional[str] = None
    NEO4J_USER: Optional[str] = None
    NEO4J_PASSWORD: Optional[str] = None

    # 性能配置
    CHUNK_SIZE: int = 1200
    CHUNK_OVERLAP: int = 100
    MAX_CONCURRENT_REQUESTS: int = 10

    class Config:
        env_file = ".env"
        env_file_encoding = "utf-8"
        case_sensitive = True

    def __init__(self, **kwargs):
        super().__init__(**kwargs)
        # 如果没有单独设置 Embedding API Key，使用 LLM 的
        if not self.EMBEDDING_API_KEY:
            self.EMBEDDING_API_KEY = self.LLM_API_KEY


# 全局配置实例
settings = Settings()
