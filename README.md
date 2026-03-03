# 相较于PaddleOCR1.4.1版本（https://github.com/STC214/MiHoYoStarterGo）识别更精准
# 体积增大五倍（库占用）
# 识别时间倒是没有太多变化，从点击自动/手动切换之后所需时间根据配置都需要5-20s左右，建议切换账号期间顺便上厕所或者去喝杯水



# MiHoYoStarterGo 公共备份

该目录是为公开发布到 GitHub 而准备的脱敏备份。

## 包含内容
- `MiHoYoStarterGo/` 与 `subprojects/` 下的核心源码
- `scripts/` 下的构建与环境辅助脚本
- 现有项目文档（`*.md`）

## 已排除 / 已脱敏
- 本地缓存、虚拟环境、构建产物与大型二进制文件
- 运行时私有文件，例如 `.env` 与 `credentials.json`
- 构建期配置文件中的账号相关明文数据

## 注意事项
- 若模块需要凭据，请使用 `credentials.example.json` 作为模板。
- 请勿提交真实账号 / 密码 / Token 等敏感数据。
- 上一次脱敏处理细节请见 `SANITIZATION_REPORT.md`。

## 建议的 GitHub 仓库结构
- 保持本目录作为仓库根目录，或将其内容复制到新的干净仓库中。
- 在仓库级 `.gitignore` 中加入：`build/`、`.venv/`、`.local/`、`credentials.json`、`.env*`。
