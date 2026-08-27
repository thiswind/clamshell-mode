package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"image/color"
)

// getCurrentStatus 读取当前合盖模式状态
func getCurrentStatus() bool {
	cmd := exec.Command("pmset", "-g")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "SleepDisabled\t1")
}

// setClamshellMode 设置合盖模式，使用 osascript 弹出系统授权框
func setClamshellMode(enable bool) error {
	value := "0"
	if enable {
		value = "1"
	}
	script := fmt.Sprintf(`do shell script "pmset -a disablesleep %s" with administrator privileges`, value)
	cmd := exec.Command("osascript", "-e", script)
	err := cmd.Run()
	return err
}

// loadIcon 从应用包内或当前目录加载图标
func loadIcon() fyne.Resource {
	// 优先从 .app/Contents/Resources 读取
	paths := []string{
		"Contents/Resources/icon.png",
		"icon.png",
	}
	exe, err := os.Executable()
	if err == nil {
		// 从可执行文件路径往上找 .app 包
		appDir := exe
		for i := 0; i < 3; i++ {
			if strings.HasSuffix(appDir, ".app/Contents/MacOS") {
				paths = append([]string{strings.TrimSuffix(appDir, "MacOS") + "Resources/icon.png"}, paths...)
				break
			}
			appDir = appDir[:strings.LastIndex(appDir, "/")]
		}
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err == nil {
			return fyne.NewStaticResource("icon.png", data)
		}
	}
	return nil
}

func main() {
	a := app.New()
	a.Settings().SetTheme(theme.DefaultTheme())

	// 设置应用图标
	if icon := loadIcon(); icon != nil {
		a.SetIcon(icon)
	}

	w := a.NewWindow("合盖模式")
	// 设置窗口图标
	if icon := loadIcon(); icon != nil {
		w.SetIcon(icon)
	}
	w.Resize(fyne.NewSize(360, 220))
	w.SetFixedSize(true)
	w.CenterOnScreen()

	// 状态文字
	statusText := canvas.NewText("正在启动...", color.White)
	statusText.TextSize = 20
	statusText.Alignment = fyne.TextAlignCenter

	// 提示文字
	hintText := canvas.NewText("", color.RGBA{R: 180, G: 180, B: 180, A: 255})
	hintText.TextSize = 12
	hintText.Alignment = fyne.TextAlignCenter

	// 指示灯
	indicator := canvas.NewCircle(color.RGBA{R: 128, G: 128, B: 128, A: 255})
	indicator.Resize(fyne.NewSize(16, 16))

	content := container.NewVBox(
		layout.NewSpacer(),
		container.NewCenter(indicator),
		statusText,
		layout.NewSpacer(),
		hintText,
		layout.NewSpacer(),
	)

	w.SetContent(container.NewPadded(content))

	// 更新 UI 状态
	updateUI := func(active bool) {
		if active {
			statusText.Text = "合盖模式已开启"
			statusText.Color = color.RGBA{R: 52, G: 199, B: 89, A: 255}
			indicator.FillColor = color.RGBA{R: 52, G: 199, B: 89, A: 255}
			hintText.Text = "关闭此窗口即可恢复正常休眠"
		} else {
			statusText.Text = "合盖模式已关闭"
			statusText.Color = color.RGBA{R: 142, G: 142, B: 147, A: 255}
			indicator.FillColor = color.RGBA{R: 142, G: 142, B: 147, A: 255}
			hintText.Text = ""
		}
		statusText.Refresh()
		indicator.Refresh()
		hintText.Refresh()
	}

	// 启动时尝试开启合盖模式
	go func() {
		err := setClamshellMode(true)
		if err != nil {
			statusText.Text = "授权失败或已取消"
			statusText.Color = color.RGBA{R: 255, G: 59, B: 48, A: 255}
			indicator.FillColor = color.RGBA{R: 255, G: 59, B: 48, A: 255}
			hintText.Text = "请重新启动应用并授权"
			statusText.Refresh()
			indicator.Refresh()
			hintText.Refresh()
			return
		}
		updateUI(true)
	}()

	// 拦截窗口关闭：先恢复合盖模式，再退出
	w.SetCloseIntercept(func() {
		// 如果当前是开启状态，先关闭再退出
		if getCurrentStatus() {
			err := setClamshellMode(false)
			if err != nil {
				// 用户取消了授权，不关闭窗口
				return
			}
		}
		w.Close()
	})

	w.ShowAndRun()
}
