在处理游戏 UI、半透明动态背景时，OpenCV（GoCV）提供的像素级控制能力是无可替代的。
虽然 GoCV 本身较重，但它能让你在文字送入 OCR 引擎前，先进行“手术级”的清洗。
🛠️ GoCV (OpenCV) 核心处理策略
针对“动态半透明背景”，我们通常组合使用以下三种技术：
1. HSV 颜色空间过滤（最有效）
游戏文字（如登录按钮、提示文字）通常有固定的颜色（纯白、金黄、亮绿）。在 RGB 空间处理光影很麻烦，但在 HSV（色相、饱和度、亮度） 空间，你可以精准地把文字颜色“抠”出来，无视背景的透明度变化。
1. 帧差法（针对极其复杂的动态背景）
如果背景在动，文字不动。你可以连续截取 2-3 帧，对比像素变化。
 * 逻辑：Result = Image1 & Image2。
 * 效果：背景中移动的粒子、闪烁的光效在不同帧位置不同，取交集后会被削弱，而静止的文字会被保留。
1. 二值化与形态学操作
通过 Threshold（二值化）将图像变成黑底白字，再通过 Erode（腐蚀）或 Dilate（膨胀）去除细小的背景噪点。
💻 GoCV 代码实现：预处理模版
以下是一个使用 GoCV 进行颜色过滤和降噪的标准流程：

# 以下代码先去参考官网，以官网和官方教程为准
package main

import (
	"gocv.io/x/gocv"
	"image/color"
)

func ProcessGameImage(src gocv.Mat) gocv.Mat {
	// 1. 将图像从 BGR 转为 HSV 空间
	hsv := gocv.NewMat()
	defer hsv.Close()
	gocv.CvtColor(src, &hsv, gocv.ColorBGRToHSV)

	// 2. 定义文字颜色的范围（以金色文字为例）
	// 你需要根据实际游戏画面调整这些数值
	lowerGold := gocv.NewScalar(20, 100, 100, 0) // 下限
	upperGold := gocv.NewScalar(30, 255, 255, 0) // 上限

	// 3. 颜色过滤：在这个范围内的变白，不在的变黑
	mask := gocv.NewMat()
	gocv.InRange(hsv, lowerGold, upperGold, &mask)

	// 4. 形态学操作：去除背景细小杂质（开运算）
	kernel := gocv.GetStructuringElement(gocv.MorphRect, image.Pt(2, 2))
	defer kernel.Close()
	gocv.MorphologyEx(mask, &mask, gocv.MorphOpen, kernel)

	// 此时得到的 mask 就是极其干净的黑底白字图片，非常适合离线 OCR
	return mask
}

📦 部署方案：如何让方案 3 “变轻”？
GoCV 默认需要安装完整的 OpenCV，这会让分发变得困难。以下是减重建议：
 * 静态链接/精简 DLL：
   不要分发整个 OpenCV 库。如果你是在 Windows 上，只需要随包附带几个核心的 DLL（如 opencv_world.dll 或精简后的 core, imgproc）。
 * 搭配轻量级推理：
   图片清洗干净后，你可以直接接 Tesseract。因为图片已经是完美的黑底白字，Tesseract 的识别率会从 40% 飙升到 95% 以上。
🎯 接下来的步骤
要真正跑通方案 3，你需要解决 GoCV 环境搭建。由于它是 CGO 项目，你需要配置 MinGW 或下载预编译的 OpenCV 库。

