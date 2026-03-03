# 原神 OCR 项目说明

## 约束（强制）
- 本项目禁止向 `C:` 盘写入任何文件。
- 配置、缓存、临时文件、调试截图必须写入系统环境变量指定的非 `C:` 目录。

## 环境变量目录要求
- Go：`GOPATH`、`GOMODCACHE`、`GOCACHE`、`GOENV`、`GOTMPDIR`（均需非 `C:`）
- Python：`CONDA_PREFIX` 或 `PYTHONHOME`、`PIP_CACHE_DIR`、`PYTHONUSERBASE`、`TMP/TEMP`（均需非 `C:`）
- Node.js：`NPM_CONFIG_PREFIX`、`NPM_CONFIG_CACHE`、`TMP/TEMP`（均需非 `C:`）
- OCR：`MHY_OCR_ROOT` 或 `MHY_OCR_EXE`（指向非 `C:` 的 `PaddleOCR-json.exe`）

## 运行策略
- 启动脚本会优先读取系统环境变量目录。
- 若检测到 `C:` 路径写入目标，将直接阻止并报错。
- OCR 识别临时文件与调试图统一写入非 `C:` 运行目录。
