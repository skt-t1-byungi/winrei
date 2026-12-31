# WinRei

[English](README.md) · [한국어](README.ko.md) · **日本語** · [简体中文](README.zh-Hans.md) · [繁體中文](README.zh-Hant.md)

[インストール](https://winrei.byungi.dev/ja/docs/) · [コマンド](https://winrei.byungi.dev/ja/docs/commands/) ·
[トラブルシューティング](https://winrei.byungi.dev/ja/docs/troubleshooting/) · [セキュリティ](https://winrei.byungi.dev/ja/docs/security/)

**Claude CodeやCodexでのWindowsリモート開発が、アプリを入れて6桁の数字を打つだけで始められます。**

WinReiを使うと、Macのエージェントが、同じネットワークにある手元のWindows PCで
アプリをビルドして動かし、開いたウィンドウまで確かめます。コードはこれまでどおり
Macで編集します。SSHを自分で用意すると「-」の手順が必要ですが、WinReiなら「+」の
2つだけです。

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

つなぐのはPC1台につき一度だけです。あとは、いつものチャットでこう頼みます。

> このアプリをWindowsで動かして、画面を見せて。

エージェントは直したばかりのコードをPCでビルドし、開いたウィンドウを撮影して
確かめます。ボタンが見切れていれば、コードを直してもう一度動かします。

[AIに任せて始める](#aiに任せて始める) · [手動でセットアップ](#手動でセットアップ)

## もうしなくていいこと

**SSHの準備**<br>
サービスのインストールもファイアウォールの設定もWinReiが済ませます。
鍵やポートに触ることはありません。

**コードを移すためのコミット**<br>
コミットしていない変更もそのままPCに届きます。
Windowsでしかビルドできないプロジェクトも、コードはMacに置いたままで大丈夫です。

**ウィンドウを撮影するための工夫**<br>
アプリはPCの実際のデスクトップに開き、その
スクリーンショットがMacに届きます。ウィンドウの中のクリックや文字入力には、まだ
対応していません。

**エージェントへの説明**<br>
MacアプリがClaude CodeとCodexに短いスキルを入れます。
CLAUDE.mdに書き足すものはありません。

## AIに任せて始める

MacのClaude CodeかCodexでプロジェクトを開き、次の文をチャットに貼り付けてください。

```text
WinReiをインストールして。Windows側で私がやることも教えて。
https://winrei.byungi.dev/install.md
```

Macのセットアップはエージェントが進め、PC側でやることはチャットで教えてくれます。

## 手動でセットアップ

Appleシリコン搭載のMac（macOS 14以降）とWindows 11 x64のPCを、同じネットワークに
つないでおきます。

1. [リリース](https://github.com/skt-t1-byungi/winrei/releases)から、同じバージョンの
   `WinRei.dmg`と`WinRei-Setup.exe`をダウンロードします。
2. PCでは`WinRei-Setup.exe`をダブルクリックします。Macでは`WinRei.dmg`を開き、
   WinReiを「アプリケーション」フォルダにドラッグして起動し、**選択した項目を
   インストール**を押します。
3. PCで**Macを接続**を押します。MacのWinReiでそのPCを選び、表示された6桁の数字を
   入力します。

画面を見ながら進めたいときは、[インストールと接続](https://winrei.byungi.dev/ja/docs/)をご覧ください。

## 開発に参加する

[ビルド、テスト、プルリクエスト](CONTRIBUTING.md) ·
[WinReiの仕様](docs/README.md) · [MITライセンス](LICENSE) ·
[フォントの出典](docs/design/README.md#artwork-and-attribution)（いずれも英語）
