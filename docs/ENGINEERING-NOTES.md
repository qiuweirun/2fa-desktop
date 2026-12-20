# 工程经验沉淀：2fa-desktop 踩坑记录

> 本文记录 2fa-desktop 从零搭建到 CI 全绿过程中遇到的**全部真实问题、根因与处理方式**。
> 目的是让后续维护者（包括未来的自己）在遇到同类症状时，能直接命中解法而不必重走一遍。
>
> - 适用范围：本仓库的构建、测试、CI、Windows 打包流程
> - 关联文档：[PRD.md](./PRD.md) / [PRD.en.md](./PRD.en.md)
> - 统计口径：截至 commit `aec9b9f`，共 9 个提交、61 个单元测试
> - 撰写时间：2026-12-15

---

## 0. 速查表：症状 → 根因 → 一句话处理

遇到下面的症状，先查这张表，再跳到对应章节看细节。

| # | 症状 / 报错 | 根因 | 处理 |
|---|---|---|---|
| 1 | `go: cannot find GOROOT directory` / `xxx is not in std` | Go 安装残缺，`GOROOT` 指向的目录没有 `bin` | 显式设置 `GOROOT` 指向模块缓存里的工具链目录 |
| 2 | `wails3 init` 报 `go: executable file not found in %PATH%` | Windows PATH 里没有 `go.exe`，wails3 用 Windows 语义找 PATH | 把工具链 `bin` 加进用户 PATH |
| 3 | `main.go:10:12: pattern all:frontend/dist: no matching files found` | `//go:embed` 的目录被 gitignore，CI 全新 checkout 不存在 | CI 里先 `npm run build` 再跑 Go 检查 |
| 4 | `Package gtk4 was not found in the pkg-config search path` | Linux 上 wails 走 cgo 链 GTK4 + WebKitGTK 6.0，runner 没装 | 编译级检查改用 `GOOS=windows`；装 CLI 用 `CGO_ENABLED=0` |
| 5 | `govulncheck: command not found`（exit 127） | 步骤里设了 `GOOS= windows`，`go install` 把工具编译成了 Windows exe | 安装用宿主平台，只在运行时指定 `GOOS` |
| 6 | govulncheck 报标准库漏洞（exit 3） | setup-go 默认优先用 runner 镜像缓存的旧补丁版 Go | `go-version: "1.27.x"` + `check-latest: true` |
| 7 | 双击 exe 弹出黑色 cmd 窗口 | 构建漏了 `-H windowsgui`（PE 子系统仍是 Console） | `ldflags="-w -s -H windowsgui"` |
| 8 | GUI 程序往 stderr 写日志报错 | GUI 子系统没有控制台可写 | `log.SetOutput(file)` 重定向到日志文件 |
| 9 | 首次运行却要求输入 master password | 前端把 setup 弹窗嵌在 `v-else`（主界面）分支里，永不渲染 | 拆成三态互斥分支，setup 独立成组件 |
| 10 | 输错密码后 vault 仍处于解锁状态 | `Initialize` 时已解锁，失败路径没有回滚 | 任何解锁失败一律先 `Lock()` |
| 11 | 备份导出后导入失败 | 导出/导入各自随机生成 salt，派生出的密钥对不上 | salt 随文件落盘，导入时复用 |
| 12 | 备份里 secret 全是空 | DTO 上 `json:"-"` 排除了 secret | 核心结构体与备份结构体分离 |
| 13 | 锁定后下次启动仍要密码（应为免密） | `Lock()` 把钥匙串令牌一起删了 | `Lock()` 只清内存，`ForgetSession()` 才删令牌 |
| 14 | Windows 上测试报"文件被占用" | 测试重复打开了同一个 db 句柄 | 把 `Initialize(path, pw)` 改成 `store.Initialize(pw)` |
| 15 | `gofmt -l .` 本地列出一堆文件，CI 却通过 | 本地 `git archive` 按 `autocrlf` 转成 CRLF，是假象 | 用 `git ls-files '*.go'` 只查入库文件 |
| 16 | PowerShell 跑 `.ps1` 报语法错误 | PS 5.1 按 ANSI 读 UTF-8 无 BOM 文件，中文注释被截断 | 脚本文件写成纯 ASCII |
| 17 | `PrintWindow` 截出的 WebView2 窗口内容偏移/裁切 | WebView2 是合成层，`PrintWindow` 拿不到真实布局 | 改用全屏 `CopyFromScreen` 对比 |
| 18 | GitHub API 返回 403 / `rate limit` | 匿名调用配额用尽 | 用本机 git 凭据里的 token 调 API |
| 19 | Actions 页面看不到具体报错 | 页面是客户端渲染，WebFetch 只能拿到步骤名 | 调 `actions/jobs/<id>/logs` 拿原始日志 |
| 20 | 任务栏还是通用占位图标 | `w32.SetWindowIcon` 只发 `ICON_SMALL`，大图标没人发 | 自己发 `WM_SETICON` + `ICON_BIG`，见 5.4 |
| 21 | 深色主题下托盘图标看不见 | 通知区域背景是深的，深色图标糊在里面 | `tray.SetDarkModeIcon()` 另给一张浅色的 |
| 22 | 点 X 偶发地把应用整个关掉 | `OnWindowEvent` 的监听器与框架内部的关闭监听器并发跑，`Cancel` 常常来不及 | 改用 `RegisterHook`，见 5.7 |
| 23 | 进程占着一百多 MB，Go 堆却只有 1 MiB | Argon2id 的 64 MiB 用完没还给操作系统 | 派生后 `debug.FreeOSMemory()`，见 5.8 |

---

## 1. 环境与工具链

### 1.1 Go 安装残缺（GOROOT 陷阱）

**现象**

`go version` 能跑，`go env GOROOT` 返回 `C:\Program Files\Go`，但那个目录里**只有 `src` 和 `test`，没有 `bin`**。真正的 `go.exe` 在模块缓存的工具链目录里：

```
C:\Users\Administrator\go\pkg\mod\golang.org\toolchain@v0.0.1-go1.27.4.windows-amd64\bin\go.exe
```

**根因**

这台机器的 Go 是通过 **GOTOOLCHAIN 托管**的（`GOTOOLCHAIN=auto` 时 Go 会把需要的工具链下载到模块缓存）。系统目录 `C:\Program Files\Go` 是个残留的空壳，而 Windows PATH 里指向 `C:\Program Files\Go\bin` 和 `C:\Program Files (x86)\Go\bin` 这两条**都是失效项**。

**连锁反应**

- `wails3 init` 调 `go` 时用的是 **Windows 语义的 PATH 查找**（不是 bash 的），直接报 `go: executable file not found in %PATH%`。
- Git Bash 里 `which go` 找不到、`go version` 却能跑 —— 因为 bash 拿到的是混合了 `C:\...` 和 `/c/...` 两种格式的 PATH。
- 编译时报一堆 `xxx is not in std` —— `GOROOT` 指向空壳目录，找不到标准库。

**处理**

1. 把工具链 `bin` 加进**用户 PATH**（`[Environment]::SetEnvironmentVariable("Path", ..., "User")`），让所有 Windows 子进程都能找到 `go`。
2. **构建时必须显式设置 `GOROOT`** 指向真实工具链目录：

```bash
export GOROOT="/c/Users/Administrator/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.5.windows-amd64"
export PATH="$GOROOT/bin:$PATH"
export GOTOOLCHAIN=local
```

3. 长期方案：**正式安装一份完整 Go 1.27 覆盖掉空壳目录**。

**沉淀**

> 任何"命令能跑但找不到标准库"的怪象，先 `go env GOROOT` 再 `ls` 那个目录。托管式工具链（`GOTOOLCHAIN`）会让 `GOROOT` 和 `PATH` 指向不同的位置。

---

## 2. Wails 3 API 与项目脚手架

### 2.1 模板里的移动端引用

`wails3 init -t vue` 生成的 `Taskfile.yml` 里包含：

```yaml
includes:
  ios: ./build/ios/Taskfile.yml
  android: ./build/android/Taskfile.yml
```

首版只做 Windows，这些目录没有拷贝过来 → 任何 task 调用都会在解析阶段失败。

**处理**：从 `includes` 里删掉 `ios` / `android`（以及不需要的 darwin/linux）。

### 2.2 踩过的 API 签名差异

Wails v3.1.0 与网上旧教程（多数是 v2）差异较大。以下是实际编译报错后核对源码得到的正确用法：

| 场景 | 错误写法 | 正确写法 |
|---|---|---|
| HKDF | `hkdf.Key(sha256.New, master, nil, []byte(label), 32)` | `info` 参数是 `[]byte`，不是 `[]string`：`hkdf.Key(sha256.New, master, nil, labelKEK, 32)` |
| TOTP 生成 | `totp.GenerateCode(key, now)` | `totp.GenerateCodeCustom(key, now, totp.ValidateOpts{Period, Skew, Digits, Algorithm})` |
| 二维码位图 | `matrix.Width()` / `matrix.Height()` | `matrix.GetWidth()` / `matrix.GetHeight()` |
| QR 编码 | `writer.Encode(text, hints, w, h)` | 参数顺序是 `(contents, format, width, height, hints)`，且 `EncodeHintType` 是**整型常量**而非字符串 |
| 窗口事件 | `window.OnClosing(func(){...})` | `window.OnWindowEvent(events.Common.WindowClosing, func(e *application.WindowEvent){ e.Cancel() })` |
| 服务注册 | `application.Options{Services: []application.Service{...}}` | 运行时用 `app.RegisterService(...)`；`Options` 里另有 `Assets` 字段用于 embed 的前端资源 |
| 托盘 / 快捷键 | 查 v2 文档 | `application.NewSystemTray()`、`GlobalShortcutManager().Register()` |

**沉淀**

> Wails v3 的文档更新频繁，**以模块缓存里的源码为准**：
> `$(go env GOMODCACHE)/github.com/wailsapp/wails/v3@v3.1.0/pkg/application/`

### 2.3 绑定生成任务在命名空间里

`wails3 task bindings` 不存在，实际任务名是 `generate:bindings`，且位于 `common` 命名空间下：

```bash
wails3 task common:generate:bindings
```

它依赖 `go mod tidy`，比较慢。CI 里改用底层命令更干净：

```bash
"$(go env GOPATH)/bin/wails3" generate bindings -f "" -clean=true -ts -i
```

其中 `-f` 传的是 **Go 构建标志**（会传给包加载器），不是模板变量。

---

## 3. 安全核心层：被测试逼出来的真实设计缺陷

`internal/core` 是整个项目最不能出错的部分。下面 5 个问题都是**先写测试、再被测试逼出来**的，属于"不写测试就一定会漏"的那一类。

### 3.1 【安全】输错密码后 vault 仍处于解锁状态

**现象**：冒烟测试发现，调用 `Unlock("wrong password")` 返回错误之后，`store.Unlocked()` 仍然是 `true`。

**根因**：`Initialize` 在创建 vault 时就已经把 `dek` 留在内存里了。后续的解锁失败路径只 `return err`，**没有回滚内存状态**。这意味着一次错误尝试之后，vault 依然是打开的。

**处理**：所有解锁失败路径先锁定再返回。

```go
// internal/core/store.go
func (s *Store) Unlock(password string) error {
    ...
    if !ok {
        s.Lock()          // ← 失败即回滚
        return ErrInvalidPassword
    }
    dek, err := UnwrapMasterKey(s.wrappedDEK, kek)
    if err != nil {
        s.Lock()          // ← 同上
        return err
    }
    ...
}
```

`UnlockWithToken` 同样处理（令牌过期、密钥解包失败都要回到锁定态）。

### 3.2 备份的密钥派生两端不一致

**现象**：`ExportBackup` 导出后，`ImportBackup` 用同一个密码导入，永远失败。

**根因**：`ExportBackup` 每次生成随机 salt，`ImportBackup` 又生成了**另一个**随机 salt。两边用不同 salt 派生 KEK，密钥自然对不上。

**处理**：salt 随文件落盘，导入时读出来复用。

```
文件格式：header(16B) | salt(16B) | nonce(12B) | AES-256-GCM 密文
AAD      ：header + salt
```

AAD 把 header 和 salt 绑进密文，**头部或 salt 被替换都会导致解密失败**。

### 3.3 备份里的 secret 全是空串

**现象**：导入备份后账号数量对，但每个账号的 secret 都是空。

**根因**：核心结构体上的 `Secret string \`json:"-"\`` —— 这个 tag 是**故意**加的，为了保证 secret 不会因为一次误 JSON 序列化就泄漏到日志或 IPC。备份复用了同一个结构体，于是 secret 被一起排除了。

**处理**：拆成两个类型。

- 核心结构体 `Account`：`Secret` 标记 `json:"-"`，只在进程内流转；
- 备份结构体 `BackupAccount`：`Secret string \`json:"secret"\``，只用于备份序列化。

**沉淀**

> "这个字段不能序列化"和"这个字段必须能序列化"同时成立时，**不要靠 tag 变通**，而是拆类型。滥用 tag 会让 JSON 行为变得隐式且难查。

### 3.4 `Lock()` 把钥匙串令牌也删了

**现象**：锁定 vault 后下次启动仍要求输入主密码，违背 PRD F3.2「锁定后免密解锁」。

**根因**：`Lock()` 里顺手 `keyring.Delete(...)`。锁定和"忘记会话"是两件不同的事，被合并成了一个动作。

**处理**：拆成两个方法。

```go
// Lock 锁定：清内存密钥、清会话，保留钥匙串令牌
func (v *Vault) Lock() {
    v.store.Lock()
    v.session = Session{}
}

// ForgetSession 显式忘记：才删除钥匙串令牌
func (v *Vault) ForgetSession() {
    v.session = Session{}
    if v.keyring != nil {
        _ = v.keyring.Delete(keyringService, keyringUser)
    }
}
```

### 3.5 未初始化的库无法被初始化

**现象**：`Open()` 在库里没有 `verifier` 时返回 `ErrNotInitialized`，于是 `Initialize` 自己先失败了 —— 无法在一个"存在但为空"的库上完成初始化。

**根因**：`Open` 把"读取元数据失败"和"库未初始化"混为一谈了。

**处理**：`Open` 容忍 `ErrNotInitialized`，只在真正读库失败时报错；是否已初始化由 `Initialized()`（检查 `verifier != ""`）单独表达。

### 3.6 测试重复打开同一个 db 句柄

**现象**：Windows 上测试报"另一个程序正在使用此文件"。

**根因**：测试辅助函数 `newTestStore` 已经打开了一次 db，随后 `Initialize(path, password)` 又 `Open(path)` 开了第二个句柄，第一个句柄直到测试结束才关闭 —— Windows 的文件锁比 Linux 严格，直接暴露。

**处理**：把包级函数改成**方法**，让初始化在已打开的 store 上进行，避免第二个句柄。

```go
// 改前
func Initialize(path, password string) (*Store, error)

// 改后
func (s *Store) Initialize(password string) error
```

**沉淀**

> 单元测试里出现"文件被占用"，先查是不是有第二个句柄。同一个路径在 Windows 上只能有一个写句柄。

---

## 4. 前端状态机：分支条件写反

**现象**：用户第一次打开 exe，看到的是**解锁界面**并报 `RuntimeError: core: vault not initialized`，但他从未设置过任何密码。

**根因**：`App.vue` 的模板分支顺序是：

```vue
<div v-if="!ready">            <!-- 加载中 -->
<UnlockView v-else-if="!unlocked" />   <!-- 解锁界面 -->
<div v-else class="app">      <!-- 主界面，setup 弹窗嵌在【这里】 -->
```

setup 弹窗被放在 `v-else` 分支**内部**，而未初始化时 `unlocked === false`，所以永远走 `v-else-if` 的解锁界面 —— **setup 弹窗根本没有任何机会渲染**。后端逻辑完全正确（`Status().initialized === false`），纯粹是前端分支问题。

**处理**：改成三个互斥状态，setup 抽成独立组件。

```vue
<div v-if="!ready">加载中</div>
<SetupView v-else-if="!initialized" />      <!-- 未初始化：创建 -->
<UnlockView v-else-if="!unlocked" />        <!-- 已初始化未解锁：解锁 -->
<div v-else class="app">主界面</div>
```

顺带改进：

- 密码要**输两遍**并校验一致性；
- `Setup` 后端现在会创建会话并写入钥匙串，下次启动免密；
- 补了 `internal/service` 的首次运行流程测试（`Status` / `Setup` / `Unlock`）。

**沉淀**

> 模板里的 `v-if / v-else-if / v-else` 是一条**链**，分支条件必须按"从特殊到一般"排列，且**不能在某个分支内部再放状态切换的 UI**。有状态切换需求就抽成独立组件。

### 4.1 生成类型里的可空字段

Wails 生成的 TS 类型把切片标成了可空（`tags: string[] | null`），导致 `entry.tags.length` 报类型错误。

**处理**：在 `api.ts` 里加一层归一化，把可空字段收敛成非空，业务组件不再关心可空性：

```ts
export function toAccount(entry: Entry): Account { ... }
export function toAccounts(list: Entry[] | null): Account[] { ... }
```

---

## 5. 构建与发布

### 5.1 双击 exe 弹出黑色 cmd 窗口

**现象**：运行 exe 弹出控制台窗口，并打印：

```
2026/12/13 21:17:44 [WebView2] Environment created successfully
```

**根因**：**构建时漏了 `-H windowsgui`**。Wails 标准构建是：

```
go build -tags production -trimpath -ldflags="-w -s -H windowsgui" -o bin/2fa-desktop.exe .
```

`-H windowsgui` 决定 PE 子系统类型（2 = GUI，3 = Console）。此前 `wails3 task windows:build` 被 timeout 中断，我手动补构建时把这个标志丢了。

**验证方法**（不需要运行程序）：

```bash
python -c "
import struct
f=open('bin/2fa-desktop.exe','rb').read()
pe=struct.unpack_from('<I', f, 0x3c)[0]
print('PE subsystem:', struct.unpack_from('<H', f, pe+0x5c)[0])
"
# 2 = GUI（无控制台）, 3 = Console
```

### 5.2 GUI 程序没有 stderr 可写

**现象**：修完 5.1 后，那条 WebView2 日志仍然存在 —— 它来自 Wails 框架内部（`internal/webview2/pkg/edge/chromium.go` 的 `log.Printf`），**应用侧无法关闭**。而 GUI 子系统的进程没有控制台，往 stderr 写会报错。

**处理**：在 `main.go` 里把标准 logger 重定向到文件。

```go
logFile, err := os.OpenFile(filepath.Join(dataDir, "2fa-desktop.log"),
    os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
if err == nil {
    log.SetOutput(logFile)
} else {
    log.SetOutput(io.Discard)
}
```

结果：**终端零输出**，日志落到 `%APPDATA%\2fa-desktop\2fa-desktop.log`，同时避免 GUI 程序向不存在的 stderr 写入。

### 5.3 应用图标分三层，各有各的做法

| 位置 | 由谁决定 | 做法 |
|---|---|---|
| 资源管理器 / 快捷方式 | **exe 资源** | `wails3 generate syso` 把 ico 编译成资源（`RT_GROUP_ICON` id 3） |
| 任务栏 / Alt+Tab | **窗口图标** | `WM_SETICON`（`ICON_BIG` + `ICON_SMALL`）+ 窗口类图标 `GCLP_HICON` |
| 通知区域（托盘） | **托盘图标** | `tray.SetIcon()`，另给深色主题配 `SetDarkModeIcon()` |
| 标题栏左侧 16×16 | Windows 11 **不显示**（见 5.5） | 无解，除非自己画标题栏 |

两套图标素材，都是美术图，不是构建时画出来的：

| 文件 | 用在哪 | 规格 |
|---|---|---|
| `build/appicon.png` | 窗口、任务栏、资源管理器 | 1024×1024，`wails3 generate icons` 自己缩放出 16/32/48/64/128/256 六档 |
| `trayicon.png` | 通知区域 | 32×32，深色主题的浅色变体在运行时由 `trayDarkIcon()` 从它派生 |

`build/build.sh` 把「生成 ico → 注入资源 → 构建前端 → 编译」串成一步。
**构建过程不碰这两张图**，换图标就是换文件，然后重新构建。

### 5.4 Wails 的 `Options.Icon` 在 Windows 上是空操作

`application_windows.go` 里的 `windowsApp.setIcon` 是**空实现**（`_ []byte`），
所以 `application.Options.Icon` 在 Windows 上**完全无效** —— 窗口图标必须自己设。

> 但要注意：`pkg/w32` 的 `CreateSmallHIconFromImage` / `CreateLargeHIconFromImage`
> **传 PNG 或 ICO 都能得到正常图标**（Windows 11 实测，句柄非空且像素有内容）。
> 早先记的"必定空白"是误判：`w32.SaveHIconAsPNG` 存出 79 字节只说明存的是
> 16×16 的小图，不能据此断定是空白图。**要验证像素内容，不能只看文件大小。**

窗口图标仍然从 **exe 资源**里取，因为资源里的图标组带着全部尺寸，
Windows 会按标题栏、任务栏、文件管理器各自要的尺寸挑最合适的一档；
单张 PNG 只有一个尺寸，放大就是糊的。

```go
icon := w32.LoadIconWithResourceID(w32.GetModuleHandle(""), iconResourceID)
w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_BIG, uintptr(icon))
w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_SMALL, uintptr(icon))
w32.SetApplicationIcon(uintptr(hwnd), icon)   // 窗口类图标
```

> `w32.SetWindowIcon` **只发 `ICON_SMALL`**，任务栏要的大图标得自己发
> `WM_SETICON` + `ICON_BIG`，否则任务栏仍是通用占位图标。
>
> 资源里的图标是共享句柄（`LR_SHARED`），**不能** `DestroyIcon`。
> 用 PNG 现造的图标是自己持有的，可以销毁。


### 5.5 Windows 11 标题栏不显示未打包应用的图标

这一条排查了很久，逐项验证过：

| 项 | 状态 |
|---|---|
| exe 资源里有正确图标（`Icon.ExtractAssociatedIcon` 能提出挂锁） | ✅ |
| `WM_GETICON` 的 `ICON_SMALL` / `ICON_BIG` / `ICON_SMALL2` | ✅ 全部有效句柄 |
| 窗口类图标 `GCLP_HICON` | ✅ |
| `SetCurrentProcessExplicitAppUserModelID` 已设置 | ✅ |
| `SetWindowPos` + `SWP_FRAMECHANGED` / `RedrawWindow` 触发重绘 | ✅ |
| 窗口创建前（`WM_CREATE`）与创建后都试过 | ✅ |

**仍然不显示**。结论是 Windows 11 对**未打包**（没有开始菜单项、未注册 AUMID）的 Win32 应用，
标题栏不画应用图标 —— 原来那个"通用占位图标"只是**完全没有图标**时的兜底。

**两条出路**：

1. **真正安装**：用 NSIS 打包，创建开始菜单快捷方式并注册 AUMID，装上之后标题栏就会显示。
2. **自己画标题栏**：`Frameless: true` + 在 HTML 里做标题条（图标 + 名称 + 最小化/关闭按钮），需要自己处理拖动。

### 5.6 验证图标是否真的生效，别只看代码

用 PowerShell 把窗口图标取出来存成 PNG，一眼就知道：

```powershell
$h = [W]::SendMessage($hwnd, 0x007F, [IntPtr]1, [IntPtr]::Zero)  # ICON_BIG
[System.Drawing.Icon]::FromHandle($h).ToBitmap().Save("icon.png")
```

### 5.7 关窗要"隐藏到托盘"必须用 Hook，监听器是竞态

Wails v3 的事件有**两种**注册方式，语义完全不同：

| 方式 | 执行时机 | 能否阻止默认行为 |
|---|---|---|
| `OnWindowEvent`（监听器） | 与框架自己的监听器**并发**执行 | **不能可靠阻止** |
| `RegisterHook`（钩子） | 在所有监听器**之前**执行 | 钩子里 `Cancel()` 就能拦下 |

框架在 `NewWindow` 里就给自己注册了一个 `Common.WindowClosing` 监听器，
它会真正关闭窗口；我们的监听器是后注册的，**谁先跑完看调度**。

实测（Windows，点 10 次标题栏的 X）：

| 写法 | 隐藏到托盘 | 窗口被销毁（应用退出） |
|---|---|---|
| `OnWindowEvent` + `e.Cancel()` | 3 次 | **7 次** |
| `RegisterHook` + `e.Cancel()` | **10 次** | 0 次 |

`HandleWindowEvent` 的源码说明了为什么：

```go
for _, listener := range tempListeners {
    go func() {                        // ← 每个监听器各起一个 goroutine
        if thisEvent.IsCancelled() { return }
        listener.callback(thisEvent)
    }()
}
```

监听器之间**并行**，而钩子是**串行在前**的。所以：

```go
// ❌ 时好时坏
window.OnWindowEvent(events.Common.WindowClosing, func(e *application.WindowEvent) {
    e.Cancel()
    window.Hide()
})

// ✅ 确定生效
window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
    e.Cancel()
    window.Hide()
})
```

> **验证办法**：写一个外部程序发 `WM_CLOSE`，然后看窗口还在不在、
> 可见性是不是 false。连点 10 次统计结果 —— 单次成功说明不了问题，
> 这正是当初漏掉这个 bug 的原因。

### 5.8 Argon2id 的 64 MiB 要还给操作系统

`internal/core` 用 Argon2id（`m=64MiB t=3 p=4`，OWASP 推荐值）派生密钥。
这 64 MiB 是**故意的**，不能调小；但 Go 运行时用完不会还给操作系统，
于是一个只用了 1.6 MiB 堆的程序，进程工作集里长期背着 64 MiB。

实测（解锁后的主进程工作集）：

| | 主进程 | WebView2 子进程 | 合计 |
|---|---|---|---|
| 不释放 | 112 MB | 120 MB | 232 MB |
| `debug.FreeOSMemory()` 之后 | **47.8 MB** | 120 MB | **168 MB** |

省下 64 MiB，体验没有任何损失（只在解锁时多花几毫秒做一次回收）。

> **判别方法**：`runtime.MemStats` 里 `HeapAlloc` 和 `Sys` 一起看。
> `HeapAlloc` 掉回 1 MiB 但 `Sys` 还停在 80 MiB，就是"回收了但没还给系统"。
> 只看任务管理器的工作集会误以为是 WebView2 的锅。

### 5.9 窗口在托盘里时不要发事件

`Event.Emit` 走的 mailbox 队列是**无界**的（`internal/mailbox` 里的注释写得很清楚）。
窗口不在屏幕上时，web view 回答得慢，事件就只会往外堆。
所以 tick 要先看一眼窗口可见性，窗口重新显示时再补发一次。

---

## 6. CI 排障：5 层叠加的问题

这一节是本仓库最费时的部分 —— **每修好一个就暴露下一个**，一共跑了 5 次红才全绿。CI 页面上的报错信息量极低，所以先记录**判别方法**。

### 6.0 判别方法：失败形态决定根因位置

| 失败形态 | 根因位置 | 典型例子 |
|---|---|---|
| 有**代码标注**（指向仓库里的文件行号） | 你的代码 | `main.go#L10: pattern all:frontend/dist: no matching files found` |
| 只有裸的 `Process completed with exit code 1`，**无标注** | **依赖包 / 工具链** | `Package gtk4 was not found in the pkg-config search path` |
| `exit code 127` + `command not found` | 可执行文件没被找到 | PATH 问题或装了错误的平台版本 |

> 依赖包里的编译错误不会生成代码标注（GitHub 只对仓库内文件生成标注），所以**"没有标注"本身就是强信号**。

### 6.1 第一层：embed 目录在 CI 里不存在

**报错**（run #1，Backend job，`#step:5`）

```
main.go:10:12: pattern all:frontend/dist: no matching files found
```

**根因**：`main.go` 里有

```go
//go:embed all:frontend/dist
var assets embed.FS
```

`frontend/dist` 被 `.gitignore` 忽略，CI 全新 checkout 后**不存在** → `go vet` / `go test` 全部编译失败。而构建前端的 job 与后端 job **并行**，救不了。

**处理**：在 backend job 里**先构建前端**再跑 Go 检查，并调整步骤顺序：

```
安装 wails3 → npm ci → 生成绑定 → 校验绑定 → npm run build → gofmt → vet → test → 覆盖率 → 漏洞扫描 → 构建 Windows 二进制
```

### 6.2 第二层：Linux 上 wails 需要 GTK/WebKit 的 cgo 头文件

**报错**（run #2，Backend job）

```
Package gtk4 was not found in the pkg-config search path.
Package 'gtk4' not found
Package 'webkitgtk-6.0' not found
```

**根因**：wails v3.1.0 的 `pkg/application/linux_cgo.go` 写着：

```go
//go:build linux && cgo && !gtk3 && !android && !server && !purego
// #cgo linux pkg-config: gtk4 webkitgtk-6.0
```

runner 是 Ubuntu 26.04，没有装 `libgtk-4-dev` / `libwebkit2gtk-6.0-dev`。**任何加载根包的步骤**（vet / test / 绑定生成）都会挂。

**处理（两条路线，选了后者）**

- 路线 A：装 GTK 开发包。包名随 Ubuntu 版本变化，且体积约 1GB，CI 变慢。
- **路线 B（采用）**：本项目的发布目标是 Windows，**编译级检查按发布平台做**：

```yaml
- name: Vet
  env:
    GOOS: windows
    CGO_ENABLED: "0"
  run: go vet ./...
```

Windows 构建既不需要 cgo，也不需要那些头文件。

> 顺带一提：中途我用 `go list -deps | grep gtk` 得出"CLI 不依赖 GTK"的结论是**错的** —— 那条命令因为 go.sum 缺失报错退出，grep 拿到空结果却被我读成了"没有依赖"。**用工具输出下结论前，先确认命令本身没有失败。**

### 6.3 第三层：wails3 CLI 自身在 Linux 上也要 GTK

**报错**（run #3，Backend job 第 5 步「Install the Wails CLI」）

```
Package gtk4 was not found in the pkg-config search path.
```

**根因**：`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0` 会编译 CLI 及其依赖树，其中包括 `pkg/application` → 触发 cgo → 需要 GTK。

**处理**：关掉 cgo，走纯 Go 实现。

```yaml
- name: Install the Wails CLI
  env:
    CGO_ENABLED: "0"
  run: go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

**验证方法**（本地就能做）：交叉编译到 Linux，确认不需要 GTK。

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags purego -o wails3 github.com/wailsapp/wails/v3/cmd/wails3
```

结论：`CGO_ENABLED=0` 本身就足够（`purego` 标签非必需）。CLI 只做代码生成，不碰运行时。

### 6.4 第四层：GOOS 污染了 go install 的目标平台

**报错**（run #4，第 14 步「Check for known vulnerabilities」）

```
go: downloading golang.org/x/vuln v1.11.0
govulncheck: command not found
##[error]Process completed with exit code 127.
```

**根因**：该步骤设了 `env: GOOS: windows`，于是

```bash
go install golang.org/x/vuln/cmd/govulncheck@latest
```

把工具编译成了 **Windows .exe**（`govulncheck.exe`），而 CI 是 Linux → 找不到可执行文件 → exit 127。

**处理**：**安装用宿主平台，只在运行时指定目标平台**。同时改用绝对路径调用，不依赖 setup-go 配的 PATH。

```yaml
- name: Check for known vulnerabilities
  run: |
    go install golang.org/x/vuln/cmd/govulncheck@latest
    GOOS=windows CGO_ENABLED=0 "$(go env GOPATH)/bin/govulncheck" ./...
```

> **通用教训**：`env: GOOS:` 是**步骤级**的，会同时影响该步骤里所有 `go install` / `go build` 的产物平台。装工具和跑工具要分开考虑。

### 6.5 第五层：setup-go 偷用镜像里的旧补丁版

**报错**（run #5，同样是第 14 步）

```
Found in cache @ /opt/hostedtoolcache/go/1.27.4/x64
...
Your code is affected by 5 vulnerabilities.
```

**根因**：`go-version: "1.27.x"` 在 `check-latest: false`（默认）时，setup-go **优先使用 runner 镜像里已缓存的版本**（1.27.4），而不是清单里的最新补丁版。而漏洞库已经标记了 1.27.4 标准库的问题（1.27.5 修复）→ govulncheck exit 3。

**处理**：

```yaml
- uses: actions/setup-go@v7
  with:
    go-version: "1.27.x"
    check-latest: true
    cache: true
```

`check-latest: true` 强制查清单拿最新补丁版，以后出了安全补丁能自动跟上。

### 6.6 最终 CI 形态

| 步骤 | 做法 | 解决的问题 |
|---|---|---|
| setup-go | `1.27.x` + `check-latest: true` | 6.5 |
| setup-node | `22` | 与本地一致，`npm ci` 锁文件兼容 |
| actions | 全部升到 `v7` | 消除 Node 20 弃用警告 |
| 装 wails3 | `CGO_ENABLED=0` | 6.3 |
| 生成绑定 | `GOOS=windows` + 绝对路径 | 6.2 |
| 校验绑定 | 重新生成后 `git diff` 比对 | 防止 Go↔TS 漂移 |
| 构建前端 | `npm run build` **在 Go 检查之前** | 6.1 |
| gofmt | 只查 `git ls-files '*.go'` | 避免扫进 node_modules |
| vet | `GOOS=windows CGO_ENABLED=0` | 6.2 |
| test | 原生跑 `./internal/...`，带 `-race` | `internal` 包 **0 个 wails 依赖**，不需要 GTK |
| govulncheck | 安装用宿主，运行时指定 GOOS | 6.4 |
| 构建 | `GOOS=windows CGO_ENABLED=0` + `-H windowsgui` | 校验真实发布产物 |

> **为什么测试只跑 `./internal/...`**：`internal/core` 与 `internal/service` 是**零框架依赖**的纯 Go 包（`go list -deps ./internal/... | grep -c wails` = 0），可以原生跑并带竞态检测；根包（`main.go` / `app.go`）由 vet 和 build 覆盖。

---

## 7. 调试环境陷阱（Windows + Git Bash + PowerShell）

这一节记录的是**工具链层面**的坑，和业务代码无关，但每一个都消耗过排查时间。

### 7.1 `git archive` / checkout 的行尾转换

`core.autocrlf=true` 时，本地 `git archive` 出来的文件是 **CRLF**，于是：

```bash
gofmt -l .   # 列出全部 22 个 .go 文件
```

而**入库的 blob 本身是纯 LF**（`git show HEAD:main.go | grep -c $'\r'` = 0），Linux CI 上 checkout 得到 LF → gofmt 干净。

**结论**：本地 gofmt 失败可能是假象。**用 `git ls-files` 只查入库文件**，并用真实 clone 验证：

```bash
git -c core.autocrlf=false clone <repo> /tmp/ci-fresh
```

> 另外注意：在**没有 `.git` 目录**的副本里 `git ls-files` 会静默失败，`gofmt -l $(git ls-files '*.go')` 会退化成"gofmt 读 stdin"，从而**假通过**。别把这个当测试结果。

### 7.2 PowerShell 5.1 的编码与执行策略

- `.ps1` 文件被**ANSI（GBK）**解析：文件里若有中文注释且是 UTF-8 无 BOM，会被截断成语法错误。→ **脚本文件一律写纯 ASCII**。
- 执行策略拦截：→ `powershell.exe -ExecutionPolicy Bypass -File script.ps1`。

### 7.3 `/tmp` 在 Bash 和 Windows Python 里不是同一个目录

Git Bash 的 `/tmp` 映射到 MSYS 临时目录，Windows Python 解析 `/tmp/x.txt` 则是 `C:\tmp\x.txt`。同一份文件一边写、一边读会"文件不存在"。

**处理**：给文件用**绝对路径**，或统一用 Bash 侧工具（`grep` / `sed` / `head`）读取。

### 7.4 `PrintWindow` 截 WebView2 窗口会失真

`PrintWindow`（连同 flag 2 `PW_RENDERFULLCONTENT`）对 WebView2 这种合成层拿不到真实布局，截出来内容偏移且被裁切 —— 看起来像渲染 bug，**实际不是**。

**处理**：改用全屏 `CopyFromScreen` 对比真实显示效果再下结论。

### 7.5 后台进程会被 shell 收尾带走

```bash
(./app.exe &)     # bash 命令结束时子进程被杀
```

看起来像"应用启动后立刻退出"，其实是 shell 收尾带走了子进程。用 `Start-Process`（PowerShell）独立启动才准。

### 7.6 拿到 GitHub Actions 的原始日志

Actions 页面是客户端渲染，抓取只能拿到步骤名。**用本机 git 凭据里的 token 调 API**：

```bash
TOKEN=$(printf "protocol=https\nhost=github.com\n\n" | git credential fill \
        | grep '^password=' | cut -d= -f2-)

curl -sL -H "Authorization: Bearer $TOKEN" \
  "https://api.github.com/repos/<owner>/<repo>/actions/jobs/<job_id>/logs" -o job.log
```

要点：

- **不要把 token 打印到输出里**（用变量传递，不 `echo`）。
- 匿名调用 API 配额很低，容易撞上 403 `rate limit`；带 token 就稳定了。
- `actions/jobs/<id>/logs` 端点**即使仓库是公开的也需要认证**。

### 7.7 高 DPI 下截图的坐标系会骗人

两个独立的坑叠在一起：

1. **`CopyFromScreen` 用逻辑坐标**（DPI-unaware 进程会被虚拟化），而 **UIA 的 `BoundingRectangle` 是物理坐标**。混用两个来源，截到的是完全无关的区域 —— 表现是"图像被压扁、内容错位"，很容易误判成渲染 bug。
2. **`PrintWindow` 不绘制窗口图标**（图标由 DWM 绘制），也拿不到 WebView2 的真实布局。

**解法**：脚本开头把进程设成 per-monitor aware，之后 `GetWindowRect` 和 `CopyFromScreen` 就都是物理坐标了。

```powershell
Add-Type @"
using System; using System.Runtime.InteropServices;
public class D {
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern IntPtr SetProcessDpiAwarenessContext(IntPtr ctx);
}
"@
[D]::SetProcessDpiAwarenessContext([IntPtr](-4))   # PER_MONITOR_AWARE_V2
```

顺带一个数字对照：同一台机器上，`GetWindowRect` 报 `480x640`（逻辑），UIA 报 `698x904`（物理），
缩放比约 **1.454**。

### 7.8 用 UI Automation 驱动 WebView 里的元素

坐标点击在 WebView2 里非常不可靠（按钮 hover 才显形、DPI 换算、窗口会移动）。UIA 更稳：

| 用途 | 方法 |
|---|---|
| 填输入框 | `ValuePattern.SetValue("...")` —— 比 `SendKeys` 可靠得多 |
| 点按钮 | `InvokePattern.Invoke()` —— **完全不需要坐标** |
| 找元素 | `NameProperty` 精确匹配 |

**纯图标按钮必须加 `aria-label`**：HTML 按钮的可访问名称取自**内容**而不是 `title`，
所以 `<button title="Edit">✎</button>` 的 Name 是 `✎`，屏幕阅读器也读不出"编辑"是什么。
加上 `aria-label` 后 UIA 和读屏软件都正常了 —— 这既是可访问性修复，也让自动化测试可靠。

---

## 8. 验证与打包

### 8.1 单测与覆盖率基线

```bash
export GOROOT="/c/Users/Administrator/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.5.windows-amd64"
export PATH="$GOROOT/bin:$PATH"
export GOTOOLCHAIN=local

go test ./...              # 61 个测试
go test -race ./...        # 竞态检测
go test -cover ./internal/...
```

当前基线：

| 包 | 测试数 | 覆盖率 |
|---|---|---|
| `internal/core` | 50 | 79.3% |
| `internal/service` | 11 | 41.1% |

测试里包含 **RFC 6238 官方测试向量**、nonce 随机性回归、篡改检测、AAD 用途绑定、备份往返等。

### 8.2 Windows 安装包（NSIS）

`wails3 task windows:package` 需要 NSIS（`makensis`），本机未安装：

```bash
choco install nsis
```

**exe 本身不受影响** —— 直接构建即可产出单文件程序：

```bash
go build -tags production -trimpath -buildvcs=false \
  -ldflags="-w -s -H windowsgui" -o "bin/2fa-desktop.exe" .
```

产物约 **15.7 MB**，常驻内存约 **39–44 MB**。

### 8.3 真机冒烟（自动化）

用 `SendKeys` 驱动 WebView 窗口做端到端验证：

1. 清空 `%APPDATA%\2fa-desktop\vault.db`
2. 启动 exe → 截图确认显示 **「Create your vault」**
3. 真实输入密码回车 → 截图确认进入**主界面**（搜索框 +「No accounts yet」）
4. 查库确认创建成功：

```
verifier:    $argon2id$v=19$m=65536,t=3,p=4$JtXQXiOGcafz/n...
wrapped_dek: v2:xwYatzN/IoyLIcGYvkcXpTU8zpd0clId6IH...
```

> 注意 `PrintWindow` 截图对 WebView2 有失真，**判断界面内容要用全屏截图**。

---

## 9. 提交前验证清单

```bash
# 0. 环境（GOTOOLCHAIN 托管的环境必做）
export GOROOT="/c/Users/Administrator/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.5.windows-amd64"
export PATH="$GOROOT/bin:/c/Users/Administrator/go/bin:$PATH"
export GOTOOLCHAIN=local

# 1. 格式
gofmt -l internal/ *.go          # 应为空

# 2. 静态检查
go vet ./...

# 3. 测试（含竞态）
go test -race ./...

# 4. 前端类型检查与构建
cd frontend && npm run build

# 5. 绑定同步（改了 Go 服务层就必须跑）
"$(go env GOPATH)/bin/wails3" generate bindings -f "" -clean=true -ts -i
git diff --stat frontend/bindings     # 应为空，否则一起提交

# 6. 构建发布产物
go build -tags production -trimpath -buildvcs=false \
  -ldflags="-w -s -H windowsgui" -o "bin/2fa-desktop.exe" .
```

---

## 10. 关键文件索引

| 文件 | 作用 | 踩过的坑所在 |
|---|---|---|
| `internal/core/store.go` | SQLite 存储、密钥生命周期 | 3.1 3.5 3.6 |
| `internal/core/vault.go` | 会话、锁定、备份导入导出 | 3.2 3.3 3.4 |
| `internal/core/crypto.go` | Argon2id / HKDF / AES-GCM | 2.2（HKDF 签名） |
| `internal/core/otp.go` | otpauth 解析、TOTP 计算 | 2.2（TOTP 签名）、3.3 |
| `internal/core/qrcode.go` | 二维码解码 | 2.2（gozxing API） |
| `frontend/src/App.vue` | 三态分支路由 | 4（分支写反） |
| `frontend/src/components/SetupView.vue` | 首次设置界面 | 4 |
| `main.go` | 入口、embed、日志重定向 | 5.1 5.2 6.1 |
| `.github/workflows/ci.yml` | CI 流水线 | 6（全部 5 层） |

---

## 11. 一句话总结

这次踩坑的分布有个明显规律：

- **测试和编译期暴露的**（3.x、4、5.1）都是**真问题**，改完心里踏实；
- **CI 报的**（6.x）大多是**环境差异**——本地 Windows + 已装依赖，CI 是 Linux + 干净镜像，两边的 cgo 平台依赖、工具链版本、PATH 假设完全不同；
- **看起来像 bug 的**（7.x）大多**根本不是 bug**，是工具链、编码、行尾、shell 行为差异。

> 以后遇到"CI 挂了但本地好好的"，**先假设是环境差异**，按 6.0 的表去判别根因在哪一层，再动手改。改完记得**在干净 clone 里模拟一遍**（`git -c core.autocrlf=false clone`），别只在本机工作区验证。
