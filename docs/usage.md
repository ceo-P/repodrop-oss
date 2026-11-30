# 使い方

## 前提

Go 1.24以降とGitHub CLI（`gh`）を用意し、`gh` でGitHubにログインする。非公開リポジトリを取得する場合は、対象リポジトリの読み取り権限が必要。

## ビルドと実行

リポジトリのディレクトリで実行する。

```sh
go build -o repodrop .
./repodrop owner/repo --branch main --output ./保存先
```

Windowsでは次のように実行する。

```powershell
go build -o repodrop.exe .
.\repodrop.exe owner/repo --branch main --output .\保存先
```

`--branch` を省略するとデフォルトブランチを、`--output` を省略するとカレントディレクトリ内のリポジトリ名を保存先として使う。

保存先がある場合は、既存の内容を完全に置き換える前に確認する。対話できない場合はエラーで終了する。カレントディレクトリやその親ディレクトリは保存先に指定できない。

コマンドのメッセージは英語で表示する。

初版ではシンボリックリンクを保存せず、除外したことを表示する。Git LFSの実体とサブモジュールは別途取得しない。

## テスト

```sh
go test ./...
```
