# repodrop

GitHubのリポジトリを、Gitの管理情報を含めずにローカルへ保存するコマンドラインツールです。

- 公開・非公開リポジトリを `gh` の認証で取得
- ブランチと保存先を指定
- オプションで、保存先のGit管理情報を残して更新

## 必要なもの

- ビルド時：Go 1.24以降
- 実行時：インストール・認証済みのGitHub CLI（`gh`）
- 非公開リポジトリを取得する場合：対象リポジトリの読み取り権限

## ビルド

macOS・Linuxでは、このリポジトリのディレクトリで次を実行します。

```sh
go build -o repodrop .
```

Windowsでは、PowerShellから次を実行します。

```powershell
go build -o repodrop.exe .
```

ビルドした実行ファイルは任意の場所に配置できます。`PATH` の通ったディレクトリに置けば、パスを指定せず `repodrop` コマンドとして実行できます。

## 使い方

### リポジトリを取得する

```sh
./repodrop owner/repo
```

デフォルトブランチを取得し、コマンドを実行したディレクトリにリポジトリ名のフォルダーを作成します。

### ブランチと保存先を指定する

```sh
./repodrop owner/repo --branch main --output ../repo
```

この例では、`main` ブランチを現在のディレクトリの親にある `repo` フォルダーに保存します。`--output` には相対パスと絶対パスを指定できます。保存先の親ディレクトリは事前に存在している必要があります。

> **保存先がすでに存在する場合**は、既存の内容を完全に置き換える前に確認します。対話できない場合はエラーで終了します。現在のディレクトリやその親ディレクトリは保存先に指定できません。

### Gitの管理情報を残して更新する

`--preserve-git` を指定すると、保存先にある `.git` ディレクトリを残し、それ以外の内容を取得したファイルに置き換えます。Gitの履歴とremote設定を保ちながら、取得元のファイルの追加・変更・削除を反映できます。

```sh
./repodrop owner/repo --output ../repo --preserve-git
```

更新前には、**未コミットの変更、未追跡ファイル、Gitで無視されているファイルも置き換え・削除の対象になる**ことを通知します。`y` と回答した場合だけ更新します。残したいファイルは事前にバックアップしてください。

保存先に `.git` がない場合は通常どおり保存します。`.git` がファイルやシンボリックリンクの場合（Git worktreeなど）は対応していないため、エラーで終了します。この操作は自動で `git add`・コミット・pushをしません。保存後は `git status` と差分を確認してから、必要な変更をコミットしてください。

WindowsのPowerShellでは、上記の例の `./repodrop` を `.\repodrop.exe` に置き換えてください。

### オプション

| オプション | 説明 | 省略した場合 |
| --- | --- | --- |
| `--branch <名前>` | 取得するブランチを指定する | デフォルトブランチを取得 |
| `--output <パス>` | 保存先を指定する | コマンドを実行した場所のリポジトリ名のフォルダー |
| `--preserve-git` | 保存先の `.git` ディレクトリを残す | 既存フォルダー全体を置き換える |

## 留意事項

`--preserve-git` は、取得元と保存先が同じリポジトリかどうかを確認しません。異なるリポジトリを指定した場合も、保存先の `.git` を残したままファイルを置き換えます。実行前に取得元と保存先を確認してください。

コマンドのメッセージは英語で表示します。

シンボリックリンクは保存せず、その旨を表示します。Git LFSの実体とサブモジュールは別途取得しません。

## エラー・メッセージへの対処

<details>
<summary>エラーメッセージと対処法を表示</summary>

| 表示されるメッセージ | 確認すること |
| --- | --- |
| `specify the repository as owner/repo` | リポジトリを `owner/repo` の形式で指定してください。 |
| `invalid argument` / `invalid value for` | コマンドの引数を確認してください。`--branch` と `--output` にはそれぞれ値が必要です。 |
| `cannot download from GitHub` | `gh` のインストールとログイン状態、リポジトリへのアクセス権、リポジトリ名・ブランチ名、ネットワーク接続を確認してください。非公開リポジトリへの権限がない場合も、このメッセージが表示されます。 |
| `cannot access the destination's parent directory` | `--output` で指定した保存先の親ディレクトリが存在し、アクセスできるか確認してください。 |
| `the current directory or its parent cannot be used as the destination` | 現在のディレクトリやその親ではなく、保存するフォルダーまで指定してください。例：`../repo`。 |
| `the destination exists, but confirmation is not available` | 保存先がすでにあります。ターミナルから実行して置き換えを確認するか、別の保存先を指定してください。 |
| `--preserve-git requires .git to be a directory` | 保存先の `.git` がディレクトリではありません。Git worktreeやシンボリックリンクはこのオプションでは使用できません。 |
| `cannot extract archive` | 取得したアーカイブを展開できませんでした。メッセージの詳細を確認し、取得元や保存先の権限・空き容量を確認してください。 |
| `save and recovery failed; backup remains at ...` | 保存にも元のフォルダーの復旧にも失敗しています。表示された退避先を削除せず、中身を確認してから手動で復旧してください。 |
| `Skipped symbolic link` | エラーではありません。表示されたシンボリックリンクを除外し、ほかの内容の取得を続けます。 |

</details>

## 開発資料

- [要件整理](docs/requirements.md)
- [技術選定の検討](docs/technology-options.md)
- [初版の設計](docs/design.md)

## ライセンス

[MIT License](LICENSE)
