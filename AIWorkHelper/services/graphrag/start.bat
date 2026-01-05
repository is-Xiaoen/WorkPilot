@echo off
chcp 65001 >nul
echo 启动 GraphRAG 服务...
echo.

:: 检查虚拟环境
if not exist venv (
    echo [错误] 虚拟环境不存在，请先运行 setup.bat
    pause
    exit /b 1
)

:: 激活虚拟环境
call venv\Scripts\activate.bat

:: 启动服务
echo 服务地址: http://127.0.0.1:8001
echo API 文档: http://127.0.0.1:8001/docs
echo 按 Ctrl+C 停止服务
echo.
python main.py
