# WinRei

[English](README.md) · [한국어](README.ko.md) · [日本語](README.ja.md) · **简体中文** · [繁體中文](README.zh-Hant.md)

[安装与连接](https://winrei.byungi.dev/zh-hans/docs/) · [命令](https://winrei.byungi.dev/zh-hans/docs/commands/) ·
[疑难解答](https://winrei.byungi.dev/zh-hans/docs/troubleshooting/) · [安全](https://winrei.byungi.dev/zh-hans/docs/security/)

**用 Claude Code 或 Codex 远程开发 Windows 应用。装好 WinRei，输入六位数字就能开始。**

有了 WinRei，Mac 上的 Agent 就能在同一网络里的 Windows PC 上构建并运行你的应用，
代码照旧在 Mac 上改。自己配 SSH 要折腾不少东西，用 WinRei 只剩最后两步：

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

每台 PC 只需连接一次。之后在平时用的对话里说一句就行：

> 在 Windows 上运行这个应用，让我看看界面。

Agent 会把刚改好的代码拿到 PC 上构建，再截下实际打开的窗口来检查。
要是按钮显示不全，它会改好代码，重新运行一遍。

[让 AI 来安装](#让-ai-来安装) · [手动安装](#手动安装)

## 这些事都不用再做

**配置 SSH。** 安装服务、设置防火墙都由 WinRei 完成，你不用碰密钥和端口。

**为了传代码而提交。** 没提交的改动也会一起传到 PC。只能在 Windows 上构建的项目，
代码同样可以放在 Mac 上。

**想办法截窗口。** WinRei 会在 PC 的真实桌面上打开应用，并把窗口截图传回 Mac。
目前还不能在窗口里点击或输入文字。

**教 Agent 怎么连接。** Mac 应用会给 Claude Code 和 Codex 装上一个简短的技能，
CLAUDE.md 里什么都不用加。

## 让 AI 来安装

在 Mac 上用 Claude Code 或 Codex 打开你的项目，把下面这段话粘贴到对话里：

```text
帮我安装 WinRei，再告诉我 Windows 那边要做什么。
https://winrei.byungi.dev/install.md
```

Agent 会装好 Mac 这边，再在对话里告诉你 PC 上要做什么。

## 手动安装

准备一台搭载 Apple 芯片的 Mac（macOS 14 或更高版本）和一台 Windows 11 x64 PC，
接入同一个网络。

1. 从 [Releases](https://github.com/skt-t1-byungi/winrei/releases) 下载同一版本的
   `WinRei.dmg` 和 `WinRei-Setup.exe`。
2. 在 PC 上双击 `WinRei-Setup.exe`。在 Mac 上打开 `WinRei.dmg`，把 WinRei 拖到
   “应用程序”文件夹，打开它，再点击**安装所选内容**。
3. 在 PC 上点击**连接 Mac**。在 Mac 上选择这台 PC，输入显示的六位数字。

每一步的截图见[安装与连接](https://winrei.byungi.dev/zh-hans/docs/)。

## 参与开发

[构建、测试、提交 PR](CONTRIBUTING.md) ·
[WinRei 的行为规范](docs/README.md) · [MIT 许可证](LICENSE) ·
[字体来源](docs/design/README.md#artwork-and-attribution)（均为英文）
