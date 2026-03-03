# mihoyo_integrated_suite

整合子项目：把 UI（`ui_mihoyo_clone`）和 EasyOCR 原神流程（`genshin_ocr`）合并到一个可运行目录。

## 目录说明
- 后端宿主（Wails）：`subprojects/mihoyo_integrated_suite`
- 前端 UI：`subprojects/mihoyo_integrated_suite/frontend`
- 内置 OCR 引擎：`subprojects/mihoyo_integrated_suite/genshin_ocr`

## 已整合内容
- 保留原 UI 的账号管理/流程控制界面。
- 新增 EasyOCR 控制区（在主界面顶部）：
  - 启动/停止 OCR 流程
  - 账号、密码、凭据文件、轮询间隔、测试模式配置
  - 实时显示 OCR 状态、最近识别界面、最近动作、日志
- 后端新增桥接方法（Wails Bind）：
  - `StartGenshinOCRFlow(username, password, credentialFile, intervalMS, testMode)`
  - `StopGenshinOCRFlow()`
  - `GetGenshinOCRFlowStatus()`
  - `GetGenshinOCRFlowLogs(limit)`

## 运行前提
- 建议先在仓库根目录准备本地依赖：
  - Go / Node / Python / EasyOCR 环境都放在仓库内 `.local`（你之前已迁移）
- 确认 `genshin_ocr` 可执行文件存在：
  - `subprojects/mihoyo_integrated_suite/genshin_ocr/genshin_ocr.exe`

## 调试运行
1. 前端构建（已验证可构建）
```powershell
cd subprojects\mihoyo_integrated_suite\frontend
npm run build
```

2. 后端编译检查（已验证通过）
```powershell
cd subprojects\mihoyo_integrated_suite
go build ./...
```

3. Wails 开发运行
```powershell
cd subprojects\mihoyo_integrated_suite
wails dev
```

## Windows 打包（固定方式）
为确保 `exe` 图标和 UI 标题栏图标都正确，统一使用下面脚本打包：

```powershell
cd subprojects\mihoyo_integrated_suite
.\scripts\build-windows-with-icon.ps1
```

脚本会自动执行以下步骤：
- 生成/更新 `wailsicon_windows.syso`（从 `build/windows/icon.ico`）
- 执行 `wails build -tags production -clean`
- 将 `build/bin/MiHoYoStarterGo.exe` 同步复制到 `build/MiHoYoStarterGo.exe`

## Windows 便携包（仅脱敏，不裁剪组件）
若需要“可拷贝到其他目录运行”的便携包，并且仅去除泄漏项（不裁剪 Python 组件），使用：

```powershell
cd subprojects\mihoyo_integrated_suite
.\scripts\build-portable-sanitized.ps1
```

产物目录：
- `subprojects/mihoyo_integrated_suite/build/portable`

该脚本默认：
- 保留完整 OCR Python 运行时组件（兼容优先）
- 不打包 `credentials.json`
- 不打包根目录 `config.json`

## 说明
- EasyOCR 实际识别执行由内置 `genshin_ocr.exe` 子进程完成。
- UI 中启动 OCR 后，后端会持续采集子进程输出并回传到界面。
- 若要纯命令行跑 OCR，仍可直接进入 `genshin_ocr` 目录执行原命令。
