# WinRei

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/direct-link-zh-Hant-dark.svg">
  <img src="docs/images/direct-link-zh-Hant.svg" width="836" alt="Mac 和 Windows PC 直接相連的示意圖。">
</picture>

Mac 上的 Claude Code 或 Codex 會在真正的 Windows PC 上建置並執行你的 App，再查看實際開啟的視窗。

[安裝](#安裝) · [文件](https://winrei.byungi.dev/zh-hant/docs/) · [Releases](https://github.com/skt-t1-byungi/winrei/releases) ·
[English](README.md) · [한국어](README.ko.md) · [日本語](README.ja.md) · [简体中文](README.zh-Hans.md) · **繁體中文**

```console
> 在 Windows 上建置這個 App，再檢查一下畫面

$ winrei run -- dotnet build
winrei: UNIT-00 (x64) · succeeded · 2.3 s

$ winrei run --gui -- '.\bin\Debug\net8.0-windows\Notes.exe'
winrei: UNIT-00 (x64) · app started
  Capture it: winrei screenshot --out NEW.png 4WDUDQ

$ winrei screenshot --out window.png 4WDUDQ
winrei: Saved window.png · Export notes · 404 × 228
```

建置成功了，按鈕卻被切掉。Agent 從截圖裡發現問題，把視窗調高，再檢查一次。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/window-check-dark.png">
  <img src="docs/images/window-check.png" width="836" alt="同一個 Windows 視窗的兩張截圖。第一張裡 Export 和 Cancel 按鈕被切掉，第二張裡完整顯示。">
</picture>

程式碼一直放在 Mac 上。還沒 commit 的修改也會由 WinRei 傳到 PC，建置指令還是你平常用的那一個。

## 七項準備，只剩兩步

```diff
- 在 Windows 安裝 OpenSSH 伺服器，並設成開機自動啟動
- 產生 SSH 金鑰並加到 PC。如果用的是系統管理員帳戶，公鑰還得寫進另一個檔案
- 檢查防火牆有沒有開放 22 連接埠
- 寫一支腳本，把還沒 commit 的修改複製到 PC
- 透過 SSH 啟動 App。程式有在跑，PC 螢幕上卻看不到視窗
- 再寫一支腳本，把視窗開在桌面上並截圖
- 把這一整套步驟寫進 CLAUDE.md，教給 Agent
+ 在 Mac 和 PC 上安裝 WinRei
+ 把 PC 上顯示的六位數字輸入 Mac
```

每台 PC 只要連接一次。

## 安裝

在 Mac 上用 Claude Code 或 Codex 開啟你的專案，把下面這段話貼到對話裡：

```text
幫我安裝 WinRei，再告訴我 Windows 那邊要做什麼。
https://winrei.byungi.dev/install.md
```

你需要一台搭載 Apple 晶片的 Mac（macOS 14 或以上版本）和一台 Windows 11 x64 PC，並連上同一個網路。想自己動手安裝，可以從 [Releases](https://github.com/skt-t1-byungi/winrei/releases) 下載同一版本的兩個安裝檔，再照著[圖文安裝說明](https://winrei.byungi.dev/zh-hant/docs/)操作。

## 指令

Mac App 會裝好一個簡短的技能，Agent 靠它就知道怎麼用這些指令。你也可以直接在終端機裡用。

| 指令 | 用途 |
|---|---|
| `winrei run -- dotnet test` | 傳送修改並執行指令 |
| `winrei run --gui -- App.exe` | 在 PC 桌面上開啟 App |
| `winrei run --gui --control -- App.exe` | 開啟 App，讓 Agent 按按鈕、輸入文字 |
| `winrei screenshot --out window.png ID` | 擷取開啟的視窗 |
| `winrei pull --out App.zip PATH` | 從 PC 取回一個檔案 |

[查看所有指令](https://winrei.byungi.dev/zh-hant/docs/commands/)

## 使用前須知

- 檔案和指令在兩台電腦之間直接傳輸，不會經過 WinRei 的伺服器。
- 如果檔案在 PC 上被改過，WinRei 會先停下來，不會直接覆寫。要保留哪個版本由你來選。

## 參與開發

[建置、測試、送出 PR](CONTRIBUTING.md) ·
[WinRei 的行為規格](docs/README.md) · [安全性](SECURITY.md) · [MIT 授權條款](LICENSE) ·
[字型來源](docs/design/README.md#artwork-and-attribution)（皆為英文）
