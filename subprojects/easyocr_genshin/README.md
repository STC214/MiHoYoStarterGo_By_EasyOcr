# easyocr_genshin

用于验证通过 EasyOCR 识别原神窗口中的文本内容。

## 官方文档依据

- EasyOCR 仓库（安装与基础示例）  
  https://github.com/JaidedAI/EasyOCR
- EasyOCR API 文档（`Reader` / `readtext` 参数）  
  https://www.jaided.ai/easyocr/documentation/

本子项目按官方方式实现：
- `easyocr.Reader(['ch_sim','en'], gpu=...)`
- `reader.readtext(image_path, detail=..., paragraph=...)`

## 目录结构

- `main.go`: Go 侧流程，定位原神窗口、截图、调用 Python EasyOCR
- `internal/capture`: Windows 窗口定位与截图
- `easyocr_runner.py`: Python EasyOCR 执行器，输出 JSON
- `requirements.txt`: Python 依赖
- `.models/easyocr`: EasyOCR 模型目录（默认）
- `.models/easyocr_user_network`: 自定义网络模型目录（默认）

## 依赖安装（系统环境变量目录）

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\install-easyocr-genshin-env.ps1
```

默认安装位置（按系统环境变量）：
- Python 环境：`CONDA_PREFIX` 或你手动传入的 `-EnvDir/-VenvDir`
- pip 缓存：`PIP_CACHE_DIR`（建议设置到非 `C:`）
- 临时目录：`TMP/TEMP`（建议设置到非 `C:`）

约束：
- 本项目禁止向 `C:` 盘写入临时文件、缓存文件和模型文件。
- 未设置环境变量时，请先手动设置到非 `C:` 路径后再运行脚本。
- 默认优先使用子项目 `.models` 目录；若目录不可用则回退到 `EASYOCR_RUNTIME_ROOT` / `MHY_DATA_ROOT` / `CONDA_PREFIX` / `GOPATH` 下的非 `C:` 路径。

## 运行

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\run-easyocr-genshin.ps1 -langs ch_sim,en -detail 1
```

循环模式示例（每 2 秒执行一次，最多 10 次）：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\run-easyocr-genshin.ps1 -loop -interval 2s -max-runs 10
```

过滤示例（仅保留包含关键词且置信度 >= 0.6 的文本）：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\run-easyocr-genshin.ps1 -min-confidence 0.6 -include-keywords UID,白术 -exclude-keywords 自动剧
```

常用参数：
- `-process-names YuanShen.exe,GenshinImpact.exe`
- `-langs ch_sim,en`
- `-gpu false`
- `-detail 0|1`
- `-paragraph false`
- `-json`（输出结构化 JSON，含总条数与过滤后条数）
- `-loop`（连续循环）
- `-interval 2s`（循环间隔）
- `-max-runs 0|N`（0 为无限循环）
- `-continue-on-error true|false`
- `-ocr-timeout 120s`（单次 OCR 调用超时）
- `-min-confidence 0~1`（仅 `detail=1` 生效）
- `-include-keywords a,b,c`（包含任一关键词）
- `-exclude-keywords x,y,z`（排除任一关键词）
- `-case-sensitive`
- `-quiet-empty`

调试截图默认输出：
- `subprojects/easyocr_genshin/debug/frame0.png`
