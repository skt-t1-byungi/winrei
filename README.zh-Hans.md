# WinRei

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/direct-link-zh-Hans-dark.svg">
  <img src="docs/images/direct-link-zh-Hans.svg" width="836" alt="Mac 和 Windows PC 直接相连的示意图。">
</picture>

Mac 上的 Claude Code 或 Codex 会在真实的 Windows PC 上构建并运行你的应用，再查看实际打开的窗口。

[安装](#安装) · [文档](https://winrei.byungi.dev/zh-hans/docs/) · [Releases](https://github.com/skt-t1-byungi/winrei/releases) ·
[English](README.md) · [한국어](README.ko.md) · [日本語](README.ja.md) · **简体中文** · [繁體中文](README.zh-Hant.md)

```console
> 在 Windows 上构建这个应用，再检查一下界面

$ winrei run -- dotnet build
winrei: UNIT-00 (x64) · succeeded · 2.3 s

$ winrei run --gui -- '.\bin\Debug\net8.0-windows\Notes.exe'
winrei: UNIT-00 (x64) · app started
  Capture it: winrei screenshot --out NEW.png 4WDUDQ

$ winrei screenshot --out window.png 4WDUDQ
winrei: Saved window.png · Export notes · 404 × 228
```

构建成功了，按钮却显示不全。Agent 从截图里发现问题，把窗口调高，再检查一遍。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/window-check-dark.png">
  <img src="docs/images/window-check.png" width="836" alt="同一个 Windows 窗口的两张截图。第一张里 Export 和 Cancel 按钮显示不全，第二张里完整显示。">
</picture>

代码一直放在 Mac 上。没提交的改动也会由 WinRei 传到 PC，构建命令还是你平时用的那条。

## 七步准备，只剩两步

```diff
- 在 Windows 上装 OpenSSH 服务器，并设成开机自动启动
- 生成 SSH 密钥并添加到 PC。如果用的是管理员账户，公钥还得写进另一个文件
- 检查防火墙有没有放行 22 端口
- 写个脚本，把没提交的改动复制到 PC
- 通过 SSH 启动应用。程序在跑，PC 屏幕上却看不到窗口
- 再写个脚本，把窗口开到桌面上并截图
- 把这一整套步骤写进 CLAUDE.md，教给 Agent
+ 在 Mac 和 PC 上安装 WinRei
+ 把 PC 上显示的六位数字输入 Mac
```

每台 PC 只需连接一次。

## 安装

在 Mac 上用 Claude Code 或 Codex 打开你的项目，把下面这段话粘贴到对话里：

```text
帮我安装 WinRei，再告诉我 Windows 那边要做什么。
https://winrei.byungi.dev/install.md
```

你需要一台搭载 Apple 芯片的 Mac（macOS 14 或更高版本）和一台 Windows 11 x64 PC，并接入同一个网络。想自己动手安装，可以从 [Releases](https://github.com/skt-t1-byungi/winrei/releases) 下载同一版本的两个安装文件，再按[图文安装指南](https://winrei.byungi.dev/zh-hans/docs/)操作。

## 命令

Mac 应用会装上一个简短的技能，Agent 靠它就知道怎么用这些命令。你也可以直接在终端里用。

| 命令 | 作用 |
|---|---|
| `winrei run -- dotnet test` | 发送改动并运行命令 |
| `winrei run --gui -- App.exe` | 在 PC 桌面上打开应用 |
| `winrei run --gui --control -- App.exe` | 打开应用，让 Agent 点击按钮、输入文字 |
| `winrei screenshot --out window.png ID` | 截取打开的窗口 |
| `winrei pull --out App.zip PATH` | 从 PC 取回一个文件 |

[查看所有命令](https://winrei.byungi.dev/zh-hans/docs/commands/)

## 使用须知

- 文件和命令在两台电脑之间直接传输，不经过 WinRei 的服务器。
- 如果文件在 PC 上被改过，WinRei 会先停下来，不会直接覆盖。保留哪个版本由你来选。

## 参与开发

[构建、测试、提交 PR](CONTRIBUTING.md) ·
[WinRei 的行为规范](docs/README.md) · [安全](SECURITY.md) · [MIT 许可证](LICENSE) ·
[字体来源](docs/design/README.md#artwork-and-attribution)（均为英文）
