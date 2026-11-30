# 技術選定の検討

状態：Goと、`gh`の認証を使ったアーカイブ取得を設計の前提として合意済み。具体的な設計は未承認。

## 判断基準

- Windows・macOS・Linuxで使いやすいこと。
- `gh`の既存認証を活用できること。
- 対話による確認と安全な保存処理を実装・検証しやすいこと。
- 当面は本人が利用する小規模なCLIとして維持しやすいこと。

## 言語の候補

| 候補 | 利点 | 考慮点 |
| --- | --- | --- |
| Go | OSごとの実行ファイルを作りやすく、HTTP・ZIP・ファイル操作などの標準ライブラリが充実している。 | Goの習得とビルドが必要。`gh`を呼び出す方式なら実行環境に`gh`も必要。 |
| Python | 短く記述しやすく、標準ライブラリも充実している。 | 実行環境のPythonや配布方法を考える必要がある。 |
| Node.js | Web開発の経験を活かしやすく、CLIを作成できる。 | 実行環境のNode.jsやパッケージ配布方法を考える必要がある。 |

Goを選定する。実行ファイルとして配布しやすく、今回の処理に合うため。[Goのクロスコンパイル例](https://go.dev/wiki/WindowsCrossCompiling)

## 取得・認証方法の候補

1. `gh api`で認証済みのGitHub APIを呼び出し、指定ブランチのアーカイブを取得する。`gh`の導入・ログインと、非公開リポジトリへのアクセス権限が必要。
2. Gitで指定ブランチを一時的に取得し、Git管理情報を含めずに保存する。Gitの導入とGit側の認証設定が必要。

Download ZIPに近い1を設計の前提とする。取得したアーカイブの展開先を検証し、途中で失敗した際の既存データの保護を設計する必要がある。具体的な呼び出し方は未検証。[gh api](https://cli.github.com/manual/gh_api) / [アーカイブ取得API](https://docs.github.com/en/rest/repos/contents)

GitHubのアーカイブはGit LFSの実体を初期設定では含まず、リポジトリ側の設定に依存する。初版ではアーカイブに含まれる内容を保存し、Git LFSの実体やサブモジュールの別途取得は対象外とする。[Git LFSとアーカイブ](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/managing-repository-settings/managing-git-lfs-objects-in-archives-of-your-repository)

## 未決定・未検証

- 使用するライブラリ、`gh`以外の認証方法への対応。
- ブランチ名の具体的な処理、各OSでのファイル名・権限の差異。
- 保存先の置き換え時、取得・展開・移動に失敗した場合の復旧方法。
- 実機での認証・取得とWindows、macOS、Linuxの動作確認。
