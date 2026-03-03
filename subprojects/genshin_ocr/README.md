# genshin_ocr (EasyOCR)

按根目录 `genshin_ocr.md` 的规则实现：
- 对原神进程窗口截图
- 用 EasyOCR 识别文字
- 在命令行输出当前界面：`登录成功界面 / 登录界面 / 同意界面 / 未知界面`

## 界面规则（来自 genshin_ocr.md）

- 登录成功界面：必须同时命中 `12+` 和 `点击进入`（`点击进入` 4 字命中 >=3 也算）
- 登录界面：必须同时命中 `手机号/账号`、`输入密码`、`忘记密码`、`TapTap`、`进入游戏`
- 同意界面：核心需同时命中 `仔细`、`文本`、`是否同意`、`同意`；`不同意` 作为增强词（缺失不阻断识别）
- 若没有任何界面满足“全量关键词”，则输出 `未知界面`
- 统一容错：凡是 4 字关键词，命中其中任意 3 个字即视为该关键词命中
- 帧过滤：同一帧识别出的中文字符总数若为 `0` 或 `>80`，则该帧直接跳过（不做界面判定、不输出结果）
- 界面匹配说明：不要求“只有这些词”，允许同时存在其他词语；只要某个界面的给定关键词被同时命中，即识别为该界面

## 依赖

- Python EasyOCR 环境（可复用已有）：
  - 推荐先执行：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\install-easyocr-genshin-env.ps1
```

## 运行

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\run-genshin-ocr.ps1
```

常用参数：
- `-process-names YuanShen.exe,GenshinImpact.exe`
- `-langs ch_sim,en`
- `-min-confidence 0.35`
- `-json`
- `-print-text=true|false`
- `-loop -interval 2s -max-runs 0`
- `-save-debug true -debug-dir debug`
- `-auto=true|false`
- `-username xxx -password yyy`
- `-credential-file credentials.json`
- `-test-mode=true|false`
- `-stop-on-success=true|false`

性能说明：
- `-loop` 模式默认启用常驻 EasyOCR worker（模型只加载一次），比每轮重启 Python 快。
- 进一步加速可用：`-langs ch_sim`（只保留中文模型）。

自动流程说明：
- 识别到 `登录界面`：自动在账号框/密码框填入账号密码，并点击一次“进入游戏”
- 识别到 `同意界面`：自动点击“不同意”后面的“同意”中心点
- 识别到 `登录成功界面`：结束识别流程；测试模式(`-test-mode=true`)不写回注册表/硬件信息

账号密码配置文件示例（`credential-file`）：
```json
{
  "username": "15900000000",
  "password": "your_password"
}
```

## 调试

1. 先看 OCR 原文：
```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\run-genshin-ocr.ps1 -print-text=true
```

2. 看结构化判定结果：
```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\run-genshin-ocr.ps1 -json
```

3. 连续观察界面切换：
```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\run-genshin-ocr.ps1 -loop -interval 1s
```

4. 调低/调高置信度阈值：
```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\run-genshin-ocr.ps1 -min-confidence 0.2
powershell -ExecutionPolicy Bypass -File .\scripts\run-genshin-ocr.ps1 -min-confidence 0.6
```

5. 查看截图（用于排查识别失败）：
- `subprojects/genshin_ocr/debug/frame0.png`
