# 2FA验证器

<div align="center">

**本地优先的桌面 2FA 验证器 · A local-first desktop 2FA authenticator**

扫码即用 · 托盘常驻 · 一键取码 · 密钥加密 · 永不上网

</div>

---

## 是什么 / What

一个用 Go + Wails 3 写的桌面双因素认证客户端。密钥用主密码加密后存在本地，支持扫码添加、托盘常驻、全局快捷键取码。

A desktop two-factor authentication client written in Go with Wails 3. Secrets are encrypted with your master password and stored locally. Scan to add, live in the tray, grab codes with a hotkey.

## 特性 / Features

| | |
|---|---|
| **扫码添加** | 粘贴 `otpauth://` URI，或选一张带二维码的图片 |
| **托盘常驻** | 关窗不退出，托盘菜单一键锁定 |
| **全局快捷键** | `Ctrl+Shift+2` 唤起面板，`Ctrl+Shift+C` 复制最近的码 |
| **剪贴板自清** | 复制 30 秒后自动清空（若内容未被改动） |
| **分层加密** | Argon2id 派生密钥，数据库泄露不等于密钥泄露 |
| **离线运行** | 除你主动点击检查更新外，没有任何出网行为 |
| **加密备份** | 整库导出为 `.2fabak`，口令加密，可导入还原 |

## 下载 / Download

Windows 版本见 [Releases](https://github.com/qiuweirun/2fa-desktop/releases)。

## 使用 / Usage

1. **首次运行**设置主密码（≥ 8 位）。**这个密码无法找回**，请记牢。
2. 点 **Add**，粘贴 `otpauth://` URI，或选择一个含二维码的图片文件。
3. 点验证码即复制，30 秒后剪贴板自动清空。
4. `Ctrl+Shift+2` 在任何应用里唤起面板，`Ctrl+Shift+C` 直接复制。
5. 点标题栏的 **⬇** 导出：选一种格式，再选保存位置。

> **标准文本 / 二维码** 里的账号是**明文**，secret 也在里面 —— 拿到文件就能一直生成验证码。
> 只要仓库是解锁状态就能导出，不再问主密码；请自己把文件放好。
> **加密备份** `.2fabak` 另设一个导出口令（≥ 8 位），**和主密码是两回事**，用来保护文件本身。

> 锁定后钥匙串里保留解锁令牌，因此下次启动免密；托盘菜单的 **Lock** 会立即隐藏所有码。

## 安全模型 / Security model

```
主密码 ──Argon2id(64B)──> master
                          ├─ [0:32] verifier  存库（只能验证，不能解密）
                          └─ [32:64] seed ──HKDF──> KEK（不落盘）

KEK ──AES-256-GCM──> wrapped DEK       存库
DEK ──AES-256-GCM──> 每个账户的 secret    真正保护数据
```

- **verifier 与 KEK 分离**：Argon2id 输出是 PRF，只持久化一半就无法反推另一半。数据库文件泄露 ≠ 密钥泄露。
- **每条密文独立随机 nonce**：GCM 下复用 nonce 是灾难性漏洞。
- **AAD 绑定用途**：主密钥、会话令牌、账户密文用不同 AAD，密文无法跨用途替换。
- **secret 永不过桥**：前端只拿到 `名称 / 账户 / 验证码 / 剩余秒数`，secret 不出现在 JS 堆与 IPC 载荷中。

## 开发 / Development

```bash
# 后端
go test ./...          # 单元测试
go build ./...         # 编译检查

# 前端
cd frontend
npm install
npm run build          # 类型检查 + 构建

# 完整开发（自动生成绑定、热更新）
wails3 task dev

# 打 Windows 包（生成图标 → 注入资源 → 构建前端 → 编译）
bash build/build.sh
```

需要 Go 1.27+、Node 20+。

## 图标 / Icons

两张素材图，换图标就是换文件，然后重新构建（构建过程不会改动它们）：

| 文件 | 用在哪 | 规格 |
|---|---|---|
| `build/appicon.png` | 窗口、任务栏、资源管理器、开始菜单 | 1024×1024 PNG。构建时由 `wails3 generate icons` 缩放出 16/32/48/64/128/256 六档，写进 exe 资源 |
| `trayicon.png` | 通知区域（最小化到托盘后的图标） | 32×32 PNG，透明背景。深色主题用的浅色变体在运行时由 `trayDarkIcon()` 从它派生 |

替换应用图标的步骤：

```bash
cp 新图标.png build/appicon.png
bash build/build.sh
```

> 标题栏左侧那个 16×16 的图标，Windows 11 对**未安装**的应用不画。
> 要看到它，得用 `task windows:package` 打成安装包装上，
> 让系统注册开始菜单项。详见 [docs/ENGINEERING-NOTES.md](./docs/ENGINEERING-NOTES.md) 5.5。

## 项目结构 / Layout

```
├── internal/core/       # 纯逻辑：加密、存储、OTP、二维码、备份（零框架依赖）
├── internal/service/    # Wails 绑定层：唯一的前后端边界
├── frontend/            # Vue 3 + TypeScript
└── docs/
    ├── PRD.md           # 需求文档（中英双语）
    ├── PRD.en.md
    └── ENGINEERING-NOTES.md  # 工程经验沉淀：踩坑、根因与处理方式
```

`internal/core` 不 import 任何 Wails 类型，所有安全逻辑都在这一层，可独立单测。

> 构建、测试或 CI 出问题时，先查 [docs/ENGINEERING-NOTES.md](./docs/ENGINEERING-NOTES.md) 的速查表。

## 路线图 / Roadmap

- [ ] 屏幕区域截图扫码（当前支持选文件）
- [ ] 后量子签名更新链（Go 1.27 `crypto/mldsa`）
- [ ] 多设备密钥迁移（`crypto/mlkem`）
- [ ] macOS / Linux 打包

## 许可 / License

MIT
