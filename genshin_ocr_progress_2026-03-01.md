# 原神 OCR 接入进度总结（2026-03-01）

## 1. 文档目的
本文件用于总结当前 `MiHoYoStarterGo` 中“原神 OCR 登录流程”的接入状态，重点覆盖：
- UI 与后端联动程度
- 注册表/硬件信息读写触发点
- 配置回写链路
- 非 C 盘写入约束落实情况
- 已验证项与未完成项

## 2. 目标与约束（当前约定）
### 2.1 目标
- 在“切换账号 + 自动/手动登录”流程中，按账号配置执行环境写入。
- 在识别到登录成功（或手动确认登录成功）时，将当前注册表 token + 当前硬件信息回写到配置文件。

### 2.2 约束
- 禁止向 `C:` 盘写任何文件。
- 唯一允许和 C 盘相关的操作为：注册表与硬件信息读写（业务必要）。
- 若配置中没有对应记录，不执行写入（避免脏写）。

## 3. 当前接入范围
本轮实际改动主要集中在：
- `subprojects/mihoyo_integrated_suite`（主应用）
- `subprojects/mihoyo_integrated_suite/genshin_ocr`（OCR 子模块）
- `subprojects/mihoyo_integrated_suite/frontend`（Vue 前端）

## 4. 已完成改动（按链路）

### 4.1 切换账号动作触发写入（自动/手动）
#### 4.1.1 现状
`running_manual` 分支已补齐环境写入调用，和其他动作一致。

#### 4.1.2 代码落点
- `subprojects/mihoyo_integrated_suite/app_logic/login_flow.go`
  - `ActionRunningManual` 分支新增 `patchEnvIfNeeded(acc)` 调用。

#### 4.1.3 行为结果
- 点击“手动切换到登录界面”时：
  - 若账号配置存在 token / device_fingerprint，则写入注册表与硬件配置位置。
  - 若首登且配置为空，则跳过写入，直接进入后续等待/识别流程。

### 4.2 手动确认登录成功（UI -> 后端 -> 配置回写）
#### 4.2.1 现状
新增“手动确认登录成功”按钮，已打通从 UI 到后端回写。

#### 4.2.2 前端改动
- `subprojects/mihoyo_integrated_suite/frontend/src/components/Modals.vue`
  - 状态弹窗新增按钮：`手动确认登录成功`
  - 新增事件：`confirmLoginSuccess`
- `subprojects/mihoyo_integrated_suite/frontend/src/App.vue`
  - 监听 `@confirmLoginSuccess`
  - 新增 `handleManualConfirmLoginSuccess()`
  - 调用 `ConfirmLoginSuccess(selectedAccount)`

#### 4.2.3 后端改动
- `subprojects/mihoyo_integrated_suite/app.go`
  - 新增对外 API：`ConfirmLoginSuccess(acc logic.Account) string`
- `subprojects/mihoyo_integrated_suite/app_logic/login_success.go`
  - 新增业务实现：`ConfirmLoginSuccess(acc)`
  - 内部调用 `logic.FinalizeAccountData(gameID, username)`

#### 4.2.4 绑定改动（Wails）
- `subprojects/mihoyo_integrated_suite/frontend/wailsjs/go/main/App.d.ts`
- `subprojects/mihoyo_integrated_suite/frontend/wailsjs/go/main/App.js`

### 4.3 OCR 识别到登录成功后的自动回写
#### 4.3.1 现状
`genshin_ocr` 在非 `test-mode` 下，识别“登录成功界面”后会执行回写：
- 读取注册表 token
- 读取当前硬件指纹
- 写入 `config.json`

#### 4.3.2 代码落点
- `subprojects/mihoyo_integrated_suite/genshin_ocr/actions_windows.go`
  - 登录成功分支从“禁用回写”改为“执行回写并返回结果 action”。
- `subprojects/mihoyo_integrated_suite/genshin_ocr/writeback_windows.go`
  - 新增 Windows 回写实现：
    - 注册表读取
    - 硬件指纹计算
    - 配置文件定位与更新
    - C 盘写入拒绝
- `subprojects/mihoyo_integrated_suite/genshin_ocr/writeback_stub.go`
  - 非 Windows stub。

### 4.4 非 C 盘写入保护
#### 4.4.1 主配置写入保护
- `subprojects/mihoyo_integrated_suite/logic/config.go`
  - 新增 `isCDrivePath()`
  - `SaveConfig()`：优先候选路径中跳过 C 盘；若均不可写返回错误。
  - `ExportPlaintextBackup()`：禁止写入 C 盘。

#### 4.4.2 OCR 临时文件目录显式化
- `subprojects/mihoyo_integrated_suite/genshin_ocr/main.go`
  - 新增 `-temp-dir` 参数（默认 `tmp`）
  - `os.CreateTemp` 改为写入 `cfg.TempDir`，不再依赖系统默认 temp。

## 5. 当前 UI 接入程度

### 5.1 已接入
- 账号卡片 -> 切换账号动作弹窗 -> 四种动作分支（运行中/未运行 + 自动/手动）
- 运行状态弹窗 -> 暂停/继续 -> 保存调试截图 -> 停止流程
- 运行状态弹窗 -> 手动确认登录成功（新增）
- OCR 面板（启动/停止/日志/状态）

### 5.2 结论
- “业务主流程接入”已经到可操作阶段。
- 对于“自动识别成功回写”，源码链路已接通；是否在你本地立即生效取决于 `genshin_ocr.exe` 是否按最新源码重编译替换。

## 6. 验证记录

### 6.1 已通过
- `go build ./...`（`subprojects/mihoyo_integrated_suite`）通过。
- `npm run build`（`subprojects/mihoyo_integrated_suite/frontend`）通过。
- `go build -work -o genshin_ocr.exe .`（`subprojects/mihoyo_integrated_suite/genshin_ocr`）通过并已产物替换。
- `go build -work -tags production -o build\\MiHoYoStarterGo.exe .`（`subprojects/mihoyo_integrated_suite`）通过并已产物替换。

### 6.2 未通过/受环境限制
- 当前主要阻塞已从“构建失败”转为“运行时环境失败”：
  - 主程序 `MiHoYoStarterGo.exe` 在本机启动时进入 WebView2 控制器创建失败（`80010108` / `80080005`）。
  - 报错位置：`go-webview2` 创建 controller 阶段（Environment 创建成功后失败）。
  - 该问题属于本机 WebView2 Runtime/系统 COM 环境问题，不是 OCR 业务逻辑链路错误。

## 7. 已知风险与待处理项

### 7.1 主程序 WebView2 运行时
- 风险：即使生产版 `MiHoYoStarterGo.exe` 已正确打包，仍可能因 WebView2 运行时异常直接退出，表现为无 UI 或闪退。
- 当前观测错误码：`80010108`、`80080005`。
- 建议：修复/重装 WebView2 Runtime，清理 WebView2 用户数据目录后重试。

### 7.2 仍有潜在默认临时目录调用点
- 检索到：`subprojects/mihoyo_integrated_suite/genshin_ocr/internal/pipeline/ocr.go` 中仍有 `os.CreateTemp("", ...)`。
- 风险：若该路径被调用，可能退回系统 temp（理论上有落到 C 盘风险）。
- 建议：统一改成可配置 temp 目录。

### 7.3 编码与 OCR 文本匹配
- 代码中存在部分历史乱码字符串（UTF-8/GBK 混杂遗留），虽然主流程可运行，但会影响可维护性和关键词调试效率。
- 建议：后续做一次文本常量清理，统一编码。

### 7.4 工作目录中的临时备份文件
- `app_logic` 目录中存在类似 `*.go.<数字>` 的临时备份文件，且当前权限下无法删除。
- 风险：不影响编译，但会影响代码整洁度。

## 8. 可执行回归清单

### 8.1 切换账号行为回归
1. 游戏运行中，点击“手动切换到登录界面”。
2. 观察返回状态：不应再漏掉 `patchEnvIfNeeded`。
3. 确认流程进入监控状态。

### 8.2 手动确认成功回归
1. 启动流程进入状态弹窗。
2. 点击“手动确认登录成功”。
3. 预期：
   - 触发 `ConfirmLoginSuccess`
   - 从注册表/硬件读取并写回配置
   - 流程结束并刷新账号数据。

### 8.3 OCR 自动回写回归（需新版 exe）
1. OCR 面板关闭 `test-mode`。
2. 识别到登录成功界面。
3. 预期 action 含：
   - `success_detected_writeback_done(...)` 或失败原因。

### 8.4 主程序启动回归（新增）
1. 双击 `subprojects/mihoyo_integrated_suite/build/MiHoYoStarterGo.exe`。
2. 预期不再出现“Wails applications will not build without the correct build tags”弹窗。
3. 若仍退出，检查是否出现 WebView2 错误（`80010108` / `80080005`）。

## 9. 下一步建议（优先级）
1. 先修复本机 WebView2 运行时问题（当前唯一硬阻塞）。
2. 继续统一 `genshin_ocr` 子模块全部 `CreateTemp` 写入路径到非 C 目录。
3. 清理 OCR 关键词乱码常量，提升识别可解释性。
4. 增加“回写成功/失败”前端显式提示（当前主要在日志和返回码中）。

## 10. 结论
截至 2026-03-01，核心业务需求已基本打通：
- 自动/手动动作触发点写入策略已对齐。
- 识别成功与手动确认成功两条回写路径均已落地。
- 主工程配置写入已增加 C 盘保护。

当前阻塞点主要是主程序 UI 侧的 WebView2 运行时异常，而不是 OCR 业务逻辑本身。

## 11. 当日增量记录（2026-03-01 晚间）

### 11.1 打包与产物状态
- 已重新打包 `genshin_ocr.exe`（融合版 OCR 子进程）。
- 已重新打包 `MiHoYoStarterGo.exe` 生产版（带 `production` 构建标签）。
- 产物路径：
  - `subprojects/mihoyo_integrated_suite/genshin_ocr/genshin_ocr.exe`
  - `subprojects/mihoyo_integrated_suite/build/MiHoYoStarterGo.exe`

### 11.2 新增修复（代码）
- OCR bridge 启动参数修复：显式传入 `-runner` 绝对路径，避免找不到 `easyocr_runner.py`。
  - 文件：`subprojects/mihoyo_integrated_suite/ocr_bridge.go`
- OCR 可执行文件定位增强：支持相对 exe 目录与工作目录多候选路径。
  - 文件：`subprojects/mihoyo_integrated_suite/ocr_bridge.go`
- OCR 项目根推导修复：基于 runner 绝对路径推导 projectRoot，避免从 `build` 启动时 Python 路径解析错误。
  - 文件：`subprojects/mihoyo_integrated_suite/genshin_ocr/main.go`
- EasyOCR 共享模型目录修复：改为优先使用 `subprojects/easyocr_genshin/.models/easyocr`，避免错误回退到联网下载。
  - 文件：
    - `subprojects/mihoyo_integrated_suite/genshin_ocr/easyocr_worker.py`
    - `subprojects/mihoyo_integrated_suite/genshin_ocr/easyocr_runner.py`
- 主程序入口重整：新增 WebView2 用户数据目录配置（优先非 C），并启用 `WebviewDisableRendererCodeIntegrity` 兼容项。
  - 文件：`subprojects/mihoyo_integrated_suite/main.go`

### 11.3 错误演进结论
- 旧错误（已解决）：`Wails applications will not build without the correct build tags`。
  - 原因：错误使用 `go build`（无 `production` tag）打包。
- 新错误（待解决）：WebView2 controller 创建失败（`80010108` / `80080005`）。
  - 原因归类：本机运行时/系统环境问题，不是当前 OCR 逻辑改动导致。

## 12. 增量记录（2026-03-03）

### 12.1 便携打包脚本命名与策略调整
- 新增并启用脚本：`subprojects/mihoyo_integrated_suite/scripts/build-portable-sanitized.ps1`。
- 原脚本名 `build-portable-trimmed.ps1` 已重命名为 `build-portable-sanitized.ps1`。
- 当前策略改为“仅脱敏，不裁剪组件”：
  - 保留完整 `.venv` 运行时组件，避免推理阶段兼容性风险。
  - 不再打包 `credentials.json`（仅保留 `credentials.example.json`）。
  - 不再打包根目录 `config.json`，避免把本机路径/配置带入分发包。

### 12.2 最新产物与体积（实测）
- 命令：
  - `cd subprojects\mihoyo_integrated_suite`
  - `.\scripts\build-portable-sanitized.ps1`
- 产物目录：`subprojects/mihoyo_integrated_suite/build/portable`
- 实测体积：
  - `portable` 总体积约 `955.28 MB`
  - `portable/genshin_ocr/.venv` 约 `938.67 MB`

### 12.3 风险结论（本轮）
- 安全面：较上轮明显降低（明文凭据与本机配置不再随包分发）。
- 兼容面：较上轮更稳（不再删除 `torch/include`、`pip/setuptools/wheel` 等组件）。
