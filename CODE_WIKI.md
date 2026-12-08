# ClamshellMode Code Wiki

> MacBook 合盖不休眠工具 · Go + Fyne 单文件 GUI 应用
> 源码：`main.go`（159 行）· 模块名：`clamshell-app` · 文档基于 go.mod 声明的 Go 1.26.4 / Fyne v2.8.1

---

## 目录

1. [项目概览](#1-项目概览)
2. [整体架构](#2-整体架构)
3. [模块与文件职责](#3-模块与文件职责)
4. [关键函数与流程说明](#4-关键函数与流程说明)
5. [依赖关系](#5-依赖关系)
6. [构建与运行方式](#6-构建与运行方式)
7. [附录：UI 状态机与设计细节](#7-附录ui-状态机与设计细节)

---

## 1. 项目概览

### 1.1 这是什么

ClamshellMode 是一个 macOS 原生 GUI 小工具，解决一个具体痛点：**MacBook 合上盖子后系统会休眠，导致长任务（智能体编译、下载、训练）被中断**。

它的策略是「**窗口即开关**」：

- **打开 App** → 弹出 macOS 系统管理员授权框 → 执行 `pmset -a disablesleep 1` → 合盖不再休眠
- **关闭窗口** → 自动执行 `pmset -a disablesleep 0` → 恢复正常休眠 → 退出进程

### 1.2 核心原理

macOS 的电源管理工具 `pmset` 有一个**未公开文档化**的开关 `disablesleep`，它设置内核 `SleepDisabled` 标志。设置后，即使合上盖子（clamshell mode）系统也不会进入休眠，CPU / 网络照常运行。这在 Apple Silicon 上无需外接显示器、无需外接电源即可生效（传统上 macOS 要求"接电源 + 外接显示器"才允许合盖运行）。

读取侧：`pmset -g` 的输出中包含 `SleepDisabled\t1` 时表示开关已生效。

### 1.3 设计特点

| 特点 | 说明 |
|---|--- |
| 单文件实现 | 全部逻辑在 `main.go`，无内部包拆分 |
| 零配置 | 无配置文件、无命令行参数、无持久化状态 |
| 窗口即生命周期 | App 存在 = 合盖模式开启；窗口关闭 = 恢复 + 退出 |
| 借用系统授权 | 通过 `osascript ... with administrator privileges` 借管理员身份执行 `pmset`，App 本身不需要 root，也无需捆绑辅助工具（SMJobBless/SMAppService） |
| 纯 Go 工具链 | Fyne v2 GUI，交叉编译简单，`go build` 即可产出 macOS 可执行文件 |

---

## 2. 整体架构

### 2.1 分层视图

项目极小，但职责边界清晰，可分为三层：

```
┌────────────────────────────────────────────────┐
│  表现层（Fyne GUI）                              │
│  main() 中构建：窗口 / 状态文字 / 提示文字 / 指示灯 │
│  updateUI 闭包：统一刷新三处 UI 元素              │
├────────────────────────────────────────────────┤
│  控制层（业务逻辑）                               │
│  setClamshellMode(enable)  写开关（需授权）        │
│  getCurrentStatus()        读状态（无需授权）      │
│  w.SetCloseIntercept(...)  关窗拦截与恢复          │
├────────────────────────────────────────────────┤
│  系统层（外部命令）                               │
│  pmset -a disablesleep <0|1>   电源管理写入       │
│  pmset -g                      电源管理读取       │
│  osascript -e "… with administrator privileges" │
└────────────────────────────────────────────────┘
```

### 2.2 运行时序

#### 启动流程（开启合盖模式）

```
用户双击 .app
   │
   ▼
app.New() → 设置默认主题/图标 → 创建 360×220 固定窗口
   │
   ▼
后台 goroutine: setClamshellMode(true)
   │  osascript 弹系统授权框 ── 用户输入密码 ──┐
   │                                        │ 成功
   ▼                                        ▼
   ├─ 成功 → updateUI(true)：绿色「合盖模式已开启」
   └─ 失败/取消 → 红色「授权失败或已取消」+ 提示重新启动
```

#### 退出流程（恢复休眠）

```
用户点窗口红色关闭按钮
   │
   ▼
SetCloseIntercept 回调被触发（窗口不会直接关闭）
   │
   ▼
getCurrentStatus() → 检查 SleepDisabled 是否为 1
   │
   ├─ 未开启 → 直接 w.Close() 退出
   └─ 已开启 → setClamshellMode(false) 再弹一次授权框
         │
         ├─ 成功 → w.Close() → 进程退出，休眠已恢复
         └─ 取消授权 → return（窗口保持打开，状态不变）
```

> 关键设计：授权被取消时**不关闭窗口**，避免「窗口关了但合盖模式还开着」或「点 X 却没退出」的歧义状态，保证用户始终可见可控。

### 2.3 状态机

App UI 有三种互斥状态，由启动 goroutine 的授权结果驱动：

```
            ┌─────────────┐
   启动      │  正在启动...  │  灰色指示灯
──────────▶ │ (灰色文字)   │
            └──────┬──────┘
        setClamshellMode(true)
          ┌────────┴─────────┐
      成功 │                  │ 失败/取消
          ▼                  ▼
  ┌───────────────┐   ┌───────────────────┐
  │ 合盖模式已开启  │   │ 授权失败或已取消     │
  │ 绿色 + 提示文字 │   │ 红色 + 提示重新启动  │
  └───────┬───────┘   └───────────────────┘
          │ 关窗（再次授权恢复）
          ▼
  ┌───────────────┐
  │ 合盖模式已关闭  │  （瞬间状态，随即退出）
  │ 灰色           │
  └───────────────┘
```

---

## 3. 模块与文件职责

### 3.1 目录结构

```
clamshell-mode/
├── main.go                          # 全部源码：GUI + pmset 控制（159 行）
├── go.mod / go.sum                  # Go 模块定义与依赖锁定（模块名 clamshell-app）
├── build.sh                         # 一键打包脚本：编译 + 组装 .app bundle
├── Info.plist                       # .app 描述文件模板（Bundle ID、图标、最低系统版本）
├── assets/
│   ├── icon_1024.png                # 原始图标（1024×1024，AI 生成）
│   └── AppIcon.appiconset/          # 全尺寸图标集（16~512pt，含 @2x）
│       ├── Contents.json            # 图标集清单（Xcode 格式）
│       └── icon_*.png               # 10 个尺寸的 PNG
└── .gitignore                       # 忽略构建产物（可执行文件、.app、.DS_Store 等）
```

### 3.2 各文件职责表

| 文件 | 层次 | 职责 |
|---|---|---|
| `main.go` | 表现层 + 控制层 | 入口 `main()`；`getCurrentStatus` / `setClamshellMode` 封装 `pmset` 读写；`loadIcon` 图标加载；窗口构建与 `updateUI` 闭包；启动授权 goroutine；关窗拦截 |
| `build.sh` | 构建 | `go build` → 组装 `ClamshellMode.app/Contents/{MacOS,Resources}` → 拷贝图标与 `Info.plist`；`set -e` 保证任一步失败即中止 |
| `Info.plist` | 打包元数据 | Bundle 名称「合盖模式」、ID `com.local.clamshellmode`、版本 1.0、可执行文件名、Retina 支持（`NSHighResolutionCapable`）、最低系统 macOS 11.0 |
| `assets/` | 资源 | 应用图标。运行时由 `loadIcon()` 按路径探测加载；打包时 `icon_1024.png` 被复制为 bundle 内 `Resources/icon.png` |
| `go.mod` / `go.sum` | 依赖 | 声明 Fyne v2.8.1 为唯一直接依赖，其余均为间接依赖 |

### 3.3 生成的 .app bundle 结构（build.sh 产物）

```
ClamshellMode.app/
└── Contents/
    ├── Info.plist            # 来自仓库根目录 Info.plist
    ├── MacOS/
    │   └── ClamshellMode     # go build 产物（可执行文件）
    └── Resources/
        └── icon.png          # 来自 assets/icon_1024.png
```

---

## 4. 关键函数与流程说明

### 4.1 `getCurrentStatus() bool`（main.go:19-26）

**职责**：读取当前合盖模式是否开启。

```go
cmd := exec.Command("pmset", "-g")
out, err := cmd.Output()
return strings.Contains(string(out), "SleepDisabled\t1")
```

- 执行 `pmset -g`（读取全部电源管理设置，**无需 root**）
- 在输出中查找字面量 `SleepDisabled\t1`（Tab 分隔的键值对，值为 `1` 即开启）
- 出错时返回 `false`（保守策略：当作未开启处理）

**调用点**：仅在关窗拦截回调中，用于决定「是否需要执行恢复命令」。

**边界情况**：字符串匹配方式简单直接；理论上若未来 macOS 输出格式变化（如出现 `SleepDisabled	10` 这类前缀匹配），需注意 `Contains` 是子串匹配而非整行匹配。

### 4.2 `setClamshellMode(enable bool) error`（main.go:29-38）

**职责**：开启/关闭合盖模式，核心写入口。

```go
value := "0"
if enable { value = "1" }
script := fmt.Sprintf(`do shell script "pmset -a disablesleep %s" with administrator privileges`, value)
cmd := exec.Command("osascript", "-e", script)
err := cmd.Run()
return err
```

- 把 `pmset -a disablesleep <0|1>` 包进 AppleScript 的 `do shell script ... with administrator privileges`
- `osascript` 会弹出**系统级**密码授权框（非 App 自绘），授权后以 root 执行 pmset
- 只关心命令是否成功（`cmd.Run()` 不捕获输出），错误即返回

**安全设计**：`enable` 是 bool，只映射到 `"0"`/`"1"` 两个白名单值，不拼接用户输入，**无命令注入面**。

**调用点**：
1. 启动 goroutine 中 `setClamshellMode(true)`（main.go:131）
2. 关窗拦截中 `setClamshellMode(false)`（main.go:149）

**注意**：`cmd.Run()` 会阻塞直到用户在授权框上做出选择，因此启动时它被放在 goroutine 里执行，避免冻结 UI。

### 4.3 `loadIcon() fyne.Resource`（main.go:41-66）

**职责**：加载应用图标，兼容「.app bundle 内运行」与「裸二进制运行」两种场景。

探测顺序（先命中先用）：
1. 从可执行文件路径向上最多回溯 3 级，若发现 `.app/Contents/MacOS` 后缀，则取 `<bundle>/Contents/Resources/icon.png`（打包场景）
2. 工作目录相对路径 `Contents/Resources/icon.png`（开发调试场景）
3. 工作目录 `icon.png`

**返回值**：命中则返回 `fyne.NewStaticResource("icon.png", data)`，全部未命中返回 `nil`（调用方已判空，图标缺失不影响运行）。

> 细节：`os.Executable()` 返回的可执行路径形如 `/path/ClamshellMode.app/Contents/MacOS/ClamshellMode`，回溯逻辑通过 `strings.LastIndex(appDir, "/")` 逐级去尾实现。

### 4.4 `main()`（main.go:68-158）

程序入口，按顺序完成：

1. **App/窗口初始化**（69-84）：`app.New()`、默认主题、`loadIcon` 设置应用与窗口图标、创建 360×220 **固定尺寸**窗口并居中
2. **UI 元素构建**（86-98）：
   - `statusText`：20pt 白色居中大字（状态主文字）
   - `hintText`：12pt 灰色居中小字（辅助提示）
   - `indicator`：16×16 圆形指示灯（灰/绿/红）
3. **布局组装**（100-109）：`VBox + Spacer` 实现垂直居中 + 底部提示；外层 `container.NewPadded` 留白
4. **`updateUI(active bool)` 闭包**（112-127）：三态样式统一刷新（见 7.1 色值表）
5. **启动授权**（130-143）：goroutine 中 `setClamshellMode(true)`，成功 → `updateUI(true)`；失败 → 手动置红色三件套（与 updateUI 的 else 分支不同，是「错误态」样式）
6. **关窗拦截**（146-156）：`w.SetCloseIntercept` 注册回调（见 2.2 退出流程图）
7. **运行**（158）：`w.ShowAndRun()` 阻塞进入 Fyne 事件循环

---

## 5. 依赖关系

### 5.1 直接依赖（go.mod `require`）

| 依赖 | 版本 | 用途 |
|---|---|---|
| `fyne.io/fyne/v2` | v2.8.1 | 全部 GUI 能力：窗口、文本、圆形、容器、主题 |

**唯一的直接依赖就是 Fyne。** 项目没有使用任何专属于本项目的第三方库——系统交互全部通过标准库 `os/exec` 调 `pmset`/`osascript` 完成。

### 5.2 外部系统命令依赖（运行时）

| 命令 | 时机 | 权限 | 作用 |
|---|---|---|---|
| `pmset -g` | 关窗时读状态 | 普通用户 | 查询 `SleepDisabled` 当前值 |
| `pmset -a disablesleep <0\|1>` | 启动 / 关窗 | root（经 osascript 提权） | 写内核休眠开关 |
| `osascript` | 启动 / 关窗 | 普通用户（内部提权） | 弹系统授权框并代执行 root 命令 |

### 5.3 间接依赖说明（节选）

Fyne 自身拉起了约 35 个间接依赖，关键的几个：

- `go-gl/glfw` + `go-gl/gl`：macOS/Linux 上窗口与 OpenGL 渲染后端（编译期需要 cgo）
- `fyne.io/systray`：系统托盘支持（本项目未用，为 Fyne app 模块自带）
- `go-text/typesetting` + `go-text/render`：文本排版引擎（支持 CJK，本项目中文显示依赖它）
- `fyne-io/oksvg` + `srwiley/rasterx`：SVG 矢量资源渲染（主题图标用）
- `jeandeaual/go-locale` + `nicksnyder/go-i18n`：区域与国际化
- `godbus/dbus`：Linux 通知/托盘通道（macOS 构建中不参与链接）

### 5.4 依赖图（概念）

```
main.go
  ├─ fyne.io/fyne/v2 (app/canvas/container/layout/theme)   ← 唯一直接依赖
  │    └─ ~35 个间接依赖（glfw/gl/typesetting/oksvg/…）
  ├─ os/exec  ──▶ osascript ──▶ pmset   (系统命令，非 Go 模块)
  └─ standard library: fmt / os / strings / image/color
```

---

## 6. 构建与运行方式

### 6.1 环境要求

- Go 1.21+（go.mod 声明 `go 1.26.4`）
- macOS 11+（Intel / Apple Silicon）
- Fyne 依赖 cgo，需要 Xcode Command Line Tools（`xcode-select --install`）
- 运行需要 macOS 图形会话（GUI App，无法无头运行）

### 6.2 开发调试

```bash
cd clamshell-mode

# 直接编译裸二进制（不带图标路径探测的 bundle 场景）
go build -o ClamshellMode .
./ClamshellMode
```

开发模式下运行，`loadIcon` 会退化为工作目录探测（找不到就无图标），授权与 pmset 行为与打包版完全一致。

### 6.3 一键打包 .app

```bash
./build.sh
```

脚本步骤（`set -e`，任一步失败立即中止）：

1. `go build -o ClamshellMode .`
2. 删除旧 bundle，创建 `ClamshellMode.app/Contents/{MacOS,Resources}`
3. 可执行文件移入 `MacOS/`
4. `assets/icon_1024.png` → `Resources/icon.png`
5. 根目录 `Info.plist` → `Contents/Info.plist`

产物拖入 `/Applications` 即可使用；**未签名**，首次运行需右键 → 打开。

### 6.4 运行时行为要点

- 首次启动与每次关窗都会弹**系统级授权框**（因为退出也要提权恢复休眠）
- `pmset -a` 表示对所有电源模式（电池/充电器）生效
- App 崩溃或强杀（`kill -9`）时**不会**恢复 `disablesleep`，此时需手动执行：
  ```bash
  sudo pmset -a disablesleep 0
  ```
- 合盖前建议把内屏亮度调到 0，避免合盖状态下内屏持续耗电发热

---

## 7. 附录：UI 状态机与设计细节

### 7.1 三态样式表（updateUI + 错误分支）

| 状态 | statusText | 颜色 (RGBA) | hintText | 指示灯颜色 |
|---|---|---|---|---|
| 启动中 | `正在启动...` | 白 (255,255,255) | 空 | 灰 (128,128,128) |
| 已开启 | `合盖模式已开启` | 绿 (52,199,89) | `关闭此窗口即可恢复正常休眠` | 绿 (52,199,89) |
| 授权失败 | `授权失败或已取消` | 红 (255,59,48) | `请重新启动应用并授权` | 红 (255,59,48) |
| 已关闭（瞬时） | `合盖模式已关闭` | 灰 (142,142,147) | 空 | 灰 (142,142,147) |

> 色值即 Apple 系统色：绿 = `systemGreen`，红 = `systemRed`，灰 = `systemGray`。

### 7.2 关窗安全语义

`SetCloseIntercept` 保证了两个不变式：

1. **不会静默泄漏系统状态**：窗口关闭成功 ⇔ `disablesleep` 已恢复为 0（或本就未开启）
2. **用户取消授权永远安全**：取消时窗口保持打开（`return` 不调用 `w.Close()`），用户可重试或另想办法；系统状态保持原样，UI 与真实状态一致

### 7.3 并发模型

全程序只有一个显式 goroutine（启动授权）。它直接操作三个 canvas 对象的属性后调用 `Refresh()`。Fyne 的 canvas 对象 Refresh 从非主 goroutine 调用是框架支持的用法（内部走事件分发），这也是启动授权不卡 UI 的原因。除此之外无共享状态、无锁、无 channel——关窗回调运行在主线程事件循环中，与启动 goroutine 之间通过 `getCurrentStatus()` 读取系统真实状态来对齐，而非内存标志位。

### 7.4 已知边界与可改进点（源码现状描述）

| 点 | 现状 | 潜在改进 |
|---|---|---|
| 授权框会弹两次 | 启动一次、关窗一次（osascript 每次提权独立） | 记住授权（SMAppService 特权帮助工具） |
| 无菜单栏/托盘常驻 | 窗口即全部 UI | 可加 `fyne.io/systray` 做托盘开关 |
| `getCurrentStatus` 子串匹配 | `Contains("SleepDisabled\t1")` 可能误配 `SleepDisabled 10` | 解析整行键值 |
| 强杀不恢复 | 无信号处理 | 捕获 SIGTERM 尝试恢复 |
| `updateUI(false)` 分支 | 实际未被调用（关窗成功即退出） | 语义上保留为状态机完整性 |
| 图标为 PNG | bundle 用 `icon.png`，非 icns | 用 `iconutil` 生成 `.icns` 更规范 |
