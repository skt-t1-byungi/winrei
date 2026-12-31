# WinRei

[English](README.md) · [한국어](README.ko.md) · [日本語](README.ja.md) · [简体中文](README.zh-Hans.md) · **繁體中文**

[安裝與連線](https://winrei.byungi.dev/zh-hant/docs/) · [指令](https://winrei.byungi.dev/zh-hant/docs/commands/) ·
[疑難排解](https://winrei.byungi.dev/zh-hant/docs/troubleshooting/) · [安全性](https://winrei.byungi.dev/zh-hant/docs/security/)

**用 Claude Code 或 Codex 遠端開發 Windows 應用程式，裝好 WinRei、輸入六位數字就能開始。**

有了 WinRei，Mac 上的 Agent 就能在同一個網路裡的 Windows PC 上建置並執行你的 App，
程式碼照樣在 Mac 上改。自己設定 SSH 要弄的東西不少，用 WinRei 只剩最後兩步：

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

每台 PC 只要連接一次。之後在平常用的對話裡說一聲就好：

> 在 Windows 上執行這個 App，讓我看看畫面。

Agent 會把剛改好的程式碼拿到 PC 上建置，再擷取實際開啟的視窗來檢查。
要是按鈕被切掉，它會改好程式碼，重新執行一次。

[讓 AI 來安裝](#讓-ai-來安裝) · [手動安裝](#手動安裝)

## 這些事都不用再做

**設定 SSH。** 安裝服務、設定防火牆都由 WinRei 處理，你不用碰金鑰和連接埠。

**為了搬程式碼而 commit。** 還沒 commit 的修改也會一起傳到 PC。只能在 Windows 上建置的專案，
程式碼一樣可以放在 Mac 上。

**想辦法擷取視窗。** WinRei 會在 PC 的實際桌面上開啟 App，並把視窗截圖傳回 Mac。
目前還不能在視窗裡點按或輸入文字。

**教 Agent 怎麼連線。** Mac App 會幫 Claude Code 和 Codex 裝好一個簡短的技能，
CLAUDE.md 裡什麼都不用加。

## 讓 AI 來安裝

在 Mac 上用 Claude Code 或 Codex 開啟你的專案，把下面這段話貼到對話裡：

```text
幫我安裝 WinRei，再告訴我 Windows 那邊要做什麼。
https://winrei.byungi.dev/install.md
```

Agent 會裝好 Mac 這邊，再在對話裡告訴你 PC 上要做什麼。

## 手動安裝

準備一台搭載 Apple 晶片的 Mac（macOS 14 或以上版本）和一台 Windows 11 x64 PC，
連上同一個網路。

1. 從 [Releases](https://github.com/skt-t1-byungi/winrei/releases) 下載同一版本的
   `WinRei.dmg` 和 `WinRei-Setup.exe`。
2. 在 PC 上按兩下 `WinRei-Setup.exe`。在 Mac 上打開 `WinRei.dmg`，把 WinRei 拖到
   「應用程式」檔案夾，打開它，再按一下**安裝所選項目**。
3. 在 PC 上按一下**連接 Mac**。在 Mac 上選擇這台 PC，輸入顯示的六位數字。

每一步的截圖請見[安裝與連線](https://winrei.byungi.dev/zh-hant/docs/)。

## 參與開發

[建置、測試、送出 PR](CONTRIBUTING.md) ·
[WinRei 的行為規格](docs/README.md) · [MIT 授權條款](LICENSE) ·
[字型來源](docs/design/README.md#artwork-and-attribution)（皆為英文）
