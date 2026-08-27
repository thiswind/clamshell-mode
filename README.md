# ClamshellMode - 合盖模式

MacBook 合盖不休眠工具。打开 App 即开启「合盖继续运行」模式，关闭窗口自动恢复正常休眠。

专为 Apple Silicon MacBook 设计：无需外接显示器、无需电源，合上盖子后智能体长任务、下载、编译照常运行。

## 功能

- 打开 App：弹出 macOS 系统授权框（管理员权限），执行 `pmset -a disablesleep 1`
- 窗口显示绿色状态：合盖模式运行中
- 关闭窗口：自动执行 `pmset -a disablesleep 0` 恢复正常休眠，然后退出
- 授权取消时窗口显示红色提示，不改变系统状态

## 使用

```bash
# 编译
go build -o ClamshellMode .

# 一键打包 .app（含图标）
./build.sh
```

## 项目结构

```
clamshell-mode/
├── main.go        # Fyne GUI + pmset 控制
├── build.sh       # 打包脚本（编译 + .app bundle + 图标）
├── assets/
│   ├── icon_1024.png          # 原始图标（gpt-image-2 生成）
│   └── AppIcon.appiconset/    # 全尺寸图标集
└── Info.plist     # .app 描述文件模板
```

## 原理

macOS 隐藏的 `pmset disablesleep` 开关设置内核 `SleepDisabled` 标志，在 Apple Silicon 上合盖后不进入休眠。GUI 授权通过 `osascript ... with administrator privileges` 弹出系统密码框实现，无需终端。

## 依赖

- Go 1.21+
- Fyne v2（纯 Go GUI 框架）
- macOS 11+（Apple Silicon / Intel）

## 注意事项

- 合盖前建议把屏幕亮度调到 0，避免内屏在合盖状态下持续耗电发热
- 长时间 CPU 密集任务 + 合盖可能导致 MacBook Air（无风扇）降频
- 未签名 App，首次运行需右键 → 打开
- 忘记关闭就合盖放包里会持续耗电，请养成用完关窗口的习惯
