# WinRei

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/direct-link-dark.svg">
  <img src="docs/images/direct-link.svg" width="836" alt="MacとWindows PCが直接つながっている図。">
</picture>

MacのClaude CodeやCodexが、実際のWindows PCでアプリをビルドして動かし、開いたウィンドウまで確かめます。

[インストール](#インストール) · [ドキュメント](https://winrei.byungi.dev/ja/docs/) · [リリース](https://github.com/skt-t1-byungi/winrei/releases) ·
[English](README.md) · [한국어](README.ko.md) · **日本語** · [简体中文](README.zh-Hans.md) · [繁體中文](README.zh-Hant.md)

```console
> このアプリをWindowsでビルドして、画面を確認して

$ winrei run -- dotnet build
winrei: UNIT-00 (x64) · succeeded · 2.3 s

$ winrei run --gui -- '.\bin\Debug\net8.0-windows\Notes.exe'
winrei: UNIT-00 (x64) · app started
  Capture it: winrei screenshot --out NEW.png 4WDUDQ

$ winrei screenshot --out window.png 4WDUDQ
winrei: Saved window.png · Export notes · 404 × 228
```

ビルドは通りましたが、ボタンが見切れています。エージェントはスクリーンショットを見て気づき、ウィンドウの高さを直してもう一度確かめます。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/window-check-dark.png">
  <img src="docs/images/window-check.png" width="836" alt="同じWindowsのウィンドウを2回撮影した画面。1枚目はExportとCancelのボタンが見切れ、2枚目は全体が見えている。">
</picture>

コードはMacに置いたままです。コミットしていない変更もWinReiがPCへ送り、いつものビルドコマンドをそのまま実行します。

## 7つの準備が2つで済みます

```diff
- WindowsにOpenSSHサーバーを入れて、自動で起動するようにする
- SSH鍵を作って登録する。管理者アカウントなら別のファイルに入れる
- ファイアウォールで22番ポートが開いているか確かめる
- コミットしていない変更をPCへ送るスクリプトを書く
- SSH越しにアプリを起動する。動いているのに、PCの画面にウィンドウが出ない
- デスクトップにウィンドウを出して撮影するスクリプトも書く
- ここまでの手順をCLAUDE.mdに書いてエージェントに教える
+ MacとPCにWinReiを入れる
+ PCに出た6桁の数字をMacに入力する
```

つなぐのはPC1台につき一度だけです。

## インストール

MacのClaude CodeかCodexでプロジェクトを開き、次の文をチャットに貼り付けてください。

```text
WinReiをインストールして。Windows側で私がやることも教えて。
https://winrei.byungi.dev/install.md
```

Appleシリコン搭載のMac（macOS 14以降）とWindows 11 x64のPCを、同じネットワークにつないでおきます。自分でセットアップする場合は、[リリース](https://github.com/skt-t1-byungi/winrei/releases)から同じバージョンのインストーラーを2つダウンロードし、[画面付きの手順](https://winrei.byungi.dev/ja/docs/)に沿って進めてください。

## コマンド

Macアプリが入れる短いスキルのおかげで、エージェントが自分で使いこなします。ターミナルから直接使うこともできます。

| コマンド | できること |
|---|---|
| `winrei run -- dotnet test` | 変更を送ってコマンドを実行します |
| `winrei run --gui -- App.exe` | PCのデスクトップでアプリを開きます |
| `winrei run --gui --control -- App.exe` | アプリを開き、エージェントがボタンを押したり文字を入力したりします |
| `winrei screenshot --out window.png ID` | 開いたウィンドウを撮影します |
| `winrei pull --out App.zip PATH` | PCのファイルを1つMacにコピーします |

[すべてのコマンド](https://winrei.byungi.dev/ja/docs/commands/)

## 知っておきたいこと

- ファイルとコマンドは2台の間を直接行き来します。WinReiのサーバーは経由しません。
- PC側で変更されたファイルがあると、上書きせずに止まります。どちらを残すかは自分で選べます。

## 開発に参加する

[ビルド、テスト、プルリクエスト](CONTRIBUTING.md) ·
[WinReiの仕様](docs/README.md) · [セキュリティ](SECURITY.md) · [MITライセンス](LICENSE) ·
[フォントの出典](docs/design/README.md#artwork-and-attribution)（いずれも英語）
