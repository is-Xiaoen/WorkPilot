@echo off
chcp 65001 >nul
echo ========================================
echo   GraphRAG 服务安装脚本
echo ========================================
echo.

:: 检查 Python
python --version >nul 2>&1
if errorlevel 1 (
    echo [错误] 未找到 Python，请先安装 Python 3.10+
    pause
    exit /b 1
)

:: 删除旧的虚拟环境
if exist venv (
    echo [1/5] 删除旧的虚拟环境...
    rmdir /s /q venv
)

:: 创建新的虚拟环境
echo [2/5] 创建虚拟环境...
python -m venv venv
if errorlevel 1 (
    echo [错误] 创建虚拟环境失败
    pause
    exit /b 1
)

:: 激活虚拟环境
echo [3/5] 激活虚拟环境...
call venv\Scripts\activate.bat

:: 升级 pip
echo [4/5] 升级 pip...
python -m pip install --upgrade pip -q

:: 安装完整依赖
echo [5/5] 安装依赖（包含 LightRAG）...
pip install -r requirements.txt
if errorlevel 1 (
    echo [错误] 依赖安装失败
    echo.
    echo 可能的解决方案：
    echo 1. 检查网络连接
    echo 2. 尝试使用国内镜像: pip install -r requirements.txt -i https://pypi.tuna.tsinghua.edu.cn/simple
    echo 3. 确保 Python 版本 ^>= 3.10
    pause
    exit /b 1
)

echo.
echo ========================================
echo   安装完成！
echo ========================================
echo.
echo 启动服务请运行:
echo   .\venv\Scripts\activate
echo   python main.py
echo.
echo 或直接运行 start.bat
echo.
pause
