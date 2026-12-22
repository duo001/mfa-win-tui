# mfa-win-tui

![Release](https://img.shields.io/github/v/release/duo001/mfa-win-tui)
![License](https://img.shields.io/github/license/duo001/mfa-win-tui)
![Go](https://img.shields.io/badge/Go-1.25%2B-00ADD8?logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/Windows-x64-0078D6)

> 离线两步验证（2FA / TOTP）管理器 · 交互式终端界面（TUI）· Windows 单文件免安装 · 支持 Aegis 与 Google Authenticator 导入

本项目基于 **[LexSerest/mfa](https://github.com/LexSerest/mfa)** 修改而来。感谢原作者 LexSerest 及所有贡献者打下的基础（详见文末 [致谢与原仓库署名](#致谢与原仓库署名)）。

*An offline TOTP authenticator with an interactive terminal UI (TUI), shipped as a single portable Windows executable. Based on [LexSerest/mfa](https://github.com/LexSerest/mfa).*

---

## 界面预览

```text
◆ mfa  两步验证管理器                                        5 个账号
──────────────────────────────────────────────────────────────────────
按 / 搜索账号

▌ GitHub:alice                 727 501  ██████░░  18s
  Google:alice@gmail.com       306 741  ████████  27s
  公司VPN                      892 933  ████░░░░  12s
  谷歌:张三                    640 322  ███████░  24s
  AWS:prod-admin               453 687  █████░░░  15s

GitHub:alice  SHA256 · 8 位 · 30 秒 · 下一个 7236 5288
✓ 已复制 GitHub:alice 的验证码 727 501（剩余 18 秒）
↑↓ 选择  Enter 复制  / 搜索  a 添加  i 导入  e 导出
r 重命名  d 删除  v 二维码  l 锁定  ? 帮助  q 退出
```

> 实际界面带颜色：验证码和进度条在时间充足时为绿色，剩余 ≤10 秒变黄，≤5 秒变红；倒计时每秒自动刷新。（上图为纯文本示意，颜色未显示。）

---

## 功能特性

- **交互式终端界面（TUI）**：双击 `mfa.exe` 即可使用。列表实时显示所有账号的当前验证码、倒计时进度条和剩余秒数；`Enter` 一键复制到剪贴板；支持搜索筛选、添加、导入、导出、重命名、删除、二维码查看和锁定。
- **导入 Google Authenticator（谷歌身份验证器）**：支持其「转移账号 → 导出账号」生成的二维码截图/照片（PNG / JPG / GIF），在本地识别并导入，无需联网；也支持 `otpauth-migration://` URI 或文本行。仅导入 TOTP 条目（SHA1 / SHA256 / SHA512，6/8 位），HOTP 等不支持的条目会列出原因并跳过。
- **导入 Aegis 纯文本导出**：保留完整的 `Issuer:account` 标签；同名但密钥不同的账号自动加 ` (2)`、` (3)` 后缀，重复导入自动去重，不会丢账号。
- **终端二维码**：使用显式黑白 256 色半块渲染，深色/浅色终端主题下都能正常扫描；根据窗口大小自动选择留白与布局。窗口实在太小会给出所需尺寸和命令行替代方式。
- **便携单文件**：单个 `mfa.exe` 即可运行，免安装、无运行时依赖。账号库 `storage.db` 自动保存在 `mfa.exe` 同目录（目录不可写时回退到 `%AppData%\mfa\storage.db`），把两个文件放到 U 盘即可随身携带。也可用 `MFA_DB_PATH` 指定数据库路径。
- **安全离线**：主密码通过 `PBKDF2-HMAC-SHA256`（10,000 次迭代）派生密钥，账号库使用 `AES-GCM-256` 认证加密；主密码不保存、不上传任何数据、不发起网络请求。
- **保留原版命令行（CLI）**：`import / export / add / gen / list / rename / del / qr` 等命令全部保留，并支持 `--raw` 纯验证码输出和通过管道非交互传入主密码，方便脚本集成。
- **中文界面与文档**：TUI 与详细使用说明均为中文，随 Release 一并分发 `使用说明.txt`。

---

## 下载与运行（普通用户）

1. 打开本仓库的 [Releases](../../releases) 页面，下载最新版本的 `mfa.exe`（或包含 `mfa.exe` 与 `使用说明.txt` 的 zip 压缩包）。
2. 把 `mfa.exe` 放到任意文件夹（如 U 盘），**双击运行**即可进入界面。
   - 也可以在 PowerShell 中进入该目录后执行 `.\mfa.exe`。
3. **首次使用**（目录里还没有 `storage.db`）：按提示设置主密码并确认，进入主界面。
   **已有账号库**：输入之前设置的主密码解锁（主密码无法找回，请牢记）。
4. 在主界面按 `i` 导入账号，或按 `a` 手动添加；用 `↑` / `↓` 选择账号，按 `Enter` 复制验证码，到登录页面 `Ctrl+V` 粘贴。
5. 随身携带：把 `mfa.exe` 和同目录生成的 `storage.db` 一起拷贝；只拷 `mfa.exe` 不会带走已保存的账号。

> `mfa.exe` 未做数字签名，Windows SmartScreen 可能提示“已保护你的电脑 / 未知发布者”，选择“更多信息 → 仍要运行”即可。建议使用 Windows Terminal 或 PowerShell 7，窗口保持 80×24 以上。

更完整的图文步骤、实例与常见问题见 **[docs/使用说明.txt](docs/使用说明.txt)**（与 Release 附件中的 `使用说明.txt` 相同）。

---

## 界面快捷键

| 按键 | 作用 |
| --- | --- |
| `↑` / `↓`（或 `k` / `j`） | 上下移动选中的账号 |
| `PgUp` / `PgDn`、`Home` / `End`（`g` / `G`） | 翻页、跳到第一个 / 最后一个 |
| `Enter` | 复制选中账号的当前验证码到剪贴板 |
| `/` | 搜索筛选账号（`Enter` 保留筛选，`Esc` 清除） |
| `a` | 手动添加账号（标签、Base32 密钥、6/8 位、周期、SHA1/256/512） |
| `i` | 导入：Aegis txt / 二维码图片 / `otpauth://` 或 `otpauth-migration://` 链接 |
| `e` | 导出全部账号为明文 txt（默认保存到账号库同目录） |
| `r` | 重命名选中账号 |
| `d` | 删除选中账号（`y` / `Enter` 确认，`n` / `Esc` 取消） |
| `v` | 在终端中显示选中账号的二维码（`Esc` / `Enter` 返回） |
| `l` | 锁定账号库，回到主密码输入界面 |
| `?` | 显示完整按键帮助（含当前数据库路径） |
| `q` / `Ctrl+C` | 退出程序 |

**表单通用按键**：`Tab` / `↑` / `↓` 切换字段或输入项，`←` / `→` / `空格` 切换选项（位数、算法），`Ctrl+V` 粘贴到当前输入框，`Enter` 提交，`Esc` 取消。

---

## 导入账号

### 导入 Aegis 导出的 txt

1. 在 Aegis 中选择 **导出 → 纯文本 (Plain text)**，把得到的 `.txt` 传到电脑（加密 JSON 不支持，请重新导出为纯文本）。
2. 在 mfa 主界面按 `i`，输入（或 `Ctrl+V` 粘贴）txt 的完整路径，例如 `D:\备份\aegis-export.txt`，按 `Enter`。
3. 结果页会列出新增账号及被跳过的条目（如 `hotp`、`steam`），按 `Enter` / `Esc` 返回列表。

### 导入谷歌身份验证器

1. 手机 Google Authenticator → 右上角菜单 → **转移账号 → 导出账号**，勾选账号后屏幕会出现二维码。
2. 截图或拍照传到电脑（一次导出可能有多张二维码，对应多张图片）。
3. 在 mfa 主界面按 `i`，输入图片路径（如 `C:\Users\me\Desktop\google-1.png`）并回车；有多张图片就对每张分别导入一次。
4. 导入完成后请删除截图/照片，它们包含明文密钥。

也支持直接传入二维码里的文字：

```powershell
.\mfa.exe import "otpauth-migration://offline?data=CjIK..."
```

### 导入规则

- 标签保留完整名称（如 `Google:alice@gmail.com`、`谷歌:张三`）。
- 同名但密钥不同的账号会自动导入为 `名称 (2)`、`名称 (3)`……；同名且密钥相同的重复条目自动跳过。
- 只导入基于时间的 TOTP 账号；HOTP（计数器型）、Steam 等不支持的条目会被跳过并说明原因。

---

## 命令行用法（CLI）

除了交互界面，原版命令行命令全部保留，适合脚本或批处理：

```powershell
.\mfa.exe                            # 不带参数：启动 TUI 界面（等同于 .\mfa.exe tui）
.\mfa.exe tui                        # 显式启动 TUI 界面
.\mfa.exe import "D:\备份\aegis-export.txt"
.\mfa.exe import "C:\Users\me\Desktop\google-1.png"
.\mfa.exe import "otpauth-migration://offline?data=..."
.\mfa.exe list                       # 列出所有账号标签
.\mfa.exe gen "GitHub:alice"         # 生成当前验证码并复制到剪贴板
.\mfa.exe gen "GitHub:alice" --raw   # 只输出纯数字验证码（适合脚本）
.\mfa.exe add "公司VPN" --digits=8 --period=30 --algo=SHA256
.\mfa.exe rename "旧标签" "新标签"
.\mfa.exe del "标签"
.\mfa.exe export "D:\备份\mfa-export.txt"   # 导出为明文 otpauth:// 文本
.\mfa.exe qr "GitHub:alice" --big    # 在终端显示二维码，供手机扫码同步
.\mfa.exe --help
.\mfa.exe version
```

非交互传入主密码（例如写入脚本或配合密码管理器）：

```powershell
"你的主密码" | .\mfa.exe gen "GitHub:alice" --raw
```

> 命令行下列表标签包含空格、冒号、中文或括号时，请用英文双引号括起来。导出文件为明文密钥，使用后请立即删除。

---

## 从源码构建

需要 Go 1.25+。项目无 CGO 依赖，可交叉编译为 Windows 单文件：

```powershell
go test ./...
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go build -trimpath -buildvcs=false -ldflags "-s -w -X main.Version=v1.1.0" -o dist/mfa.exe ./cmd/mfa
```

Linux / macOS 同样可以构建（TUI 与 CLI 均可运行）：

```bash
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.Version=v1.1.0" -o dist/mfa ./cmd/mfa
```

### 持续集成与发布（GitHub Actions）

- **日常提交 / PR**（推送 `main` 或提交 Pull Request）：只触发 [`.github/workflows/ci.yml`](.github/workflows/ci.yml)，在 Windows 上运行 `go vet`、`go test` 和一次试编译（生成 `build/mfa.exe` 并执行 `mfa.exe version`）。**不会打包发布，也不会创建 Release。**
- **试运行打包（手动，不发布）**：在 GitHub 仓库的 **Actions → Release → Run workflow** 手动触发 [`.github/workflows/release.yml`](.github/workflows/release.yml)。它会按输入的版本号（默认 `v0.0.0-dryrun`）构建 exe、打包 zip 和 `SHA256SUMS.txt`，作为 Actions 的 Artifacts 保留 7 天供下载检查；**不会创建或修改任何 Release**。
- **正式发布**：只有推送形如 `v*` 的标签才会真正发布：

```bash
git tag v1.1.0
git push origin v1.1.0
```

工作流会构建 Windows x64 可执行文件，打包 zip（含 `mfa.exe` 与 `使用说明.txt`），生成 `USAGE-zh.txt` 与 `SHA256SUMS.txt`，并自动创建 GitHub Release、上传附件。也可以在 GitHub 网页上手动创建 Release 并上传 `dist/mfa.exe` 与 `USAGE-zh.txt`。已发布过的标签不要移动或强制推送，新版本请使用新的版本号。

---

## 项目结构

```text
cmd/mfa/                 程序入口：默认启动 TUI，同时解析 CLI 子命令
internal/tui/            交互式终端界面（Bubble Tea + Bubbles + Lip Gloss）
internal/storage/        加密账号库、导入/导出、便携数据库路径
internal/gamigration/    Google Authenticator 迁移数据解析（otpauth-migration protobuf）
internal/qrdecode/       从图片中识别二维码（gozxing）
internal/totp/           TOTP 验证码生成与校验
internal/models/         账号与存储数据模型
internal/term/           终端输入与命令行二维码输出
assets/                  帮助文本与 shell 补全脚本
docs/使用说明.txt         中文详细使用说明（随 Release 分发）
.github/workflows/       CI 与 Release 自动构建
```

---

## 与原版 mfa 的差异

本项目在原版 [LexSerest/mfa](https://github.com/LexSerest/mfa)（v1.0.0 代码基础）之上做了以下修改：

- 新增完整的交互式终端界面（TUI），不带参数运行或双击 `mfa.exe` 即进入界面。
- 新增 Google Authenticator 迁移格式（`otpauth-migration://` protobuf）解析，并支持直接从二维码图片（PNG/JPG/GIF）识别导入。
- 改进 Aegis / 纯文本 `otpauth://` 导入：保留完整标签、同名不同密钥追加序号、只接受 TOTP、支持相对/绝对路径、兼容不同 base32 填充与大小写。
- 新增便携模式：账号库默认保存在可执行文件同目录，目录不可写时回退到用户配置目录。
- 新增 TUI 二维码页面（显式黑白配色、终端自适应，深色/浅色主题均可扫描）。
- 新增 Windows x64 单文件构建与 GitHub Actions 自动发布流程，以及中文使用说明。
- 加密格式、存储结构与原版保持兼容，原版生成的 `storage.db` 可直接解锁使用。

---

## 数据安全与隐私

- 所有账号与主密码只在本机处理；程序不发起任何网络请求。
- 主密码仅用于本地派生加密密钥（`PBKDF2-HMAC-SHA256`，10,000 次迭代），不会被保存，忘记后无法找回。
- 账号库文件 `storage.db` 使用 `AES-GCM-256` 加密；请勿将其上传到网盘或提交到代码仓库（`.gitignore` 已忽略 `storage.db` 与 `*.db`）。
- Aegis 导出的 txt、谷歌导出的二维码截图、`mfa export` 导出的 txt 均包含**明文密钥**，导入或同步完成后请立即删除。
- 建议为账号库设置强主密码，并定期离线备份 `storage.db`。

---

## 常见问题

- **双击后是文字窗口，不是图形软件？** 这是终端界面（TUI），用方向键选择、`Enter` 确认、`Esc` 返回、`q` 退出；底部和 `?` 帮助里有全部按键说明。
- **主密码错误 / 忘记主密码？** 主密码无法找回，只能删除 `storage.db` 重新开始并从各网站重新绑定 2FA。
- **二维码显示不全或提示窗口太小？** 最大化窗口（建议至少约 90×28），或使用命令行 `.\mfa.exe qr "标签" --big`。
- **导入后显示“没有新增账号”？** 可能是重复导入或文件里只有不支持的条目（如 `hotp`），结果页的“提示”会给出原因。
- **中文显示错位？** 建议使用 Windows Terminal / PowerShell 7，或先执行 `chcp 65001` 再启动；窗口宽度不小于 80 列。

更多问题与完整操作步骤见 [docs/使用说明.txt](docs/使用说明.txt)。

---

## 致谢与原仓库署名

- **原项目**：[LexSerest/mfa](https://github.com/LexSerest/mfa) — 作者 **LexSerest**（<https://github.com/LexSerest>），MIT License，Copyright (c) 2026 LexSerest。
- 感谢原作者及所有贡献者提供的优秀基础：命令行架构、PBKDF2 + AES-GCM-256 的加密存储、TOTP 生成、终端二维码显示、补全脚本等。本项目的交互式 TUI、谷歌验证器迁移导入、便携化改进与 Windows 发布流程都建立在这些工作之上。
- 原项目的完整历史与文档请访问：<https://github.com/LexSerest/mfa>。
- 本项目为原版的修改版（modifications Copyright (c) 2026 duo001），**并非原仓库的官方版本**；如修改部分有任何问题，请在本仓库反馈。

## License

[MIT](LICENSE) © 2026 LexSerest（原版）及修改者。原始版权声明与许可全文保留在 [LICENSE](LICENSE) 中，详见 [NOTICE](NOTICE)。
