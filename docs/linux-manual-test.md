# Linuxの手動テスト

WSLを含むLinux環境で、リポジトリの取得、上書き、異常時の動作を確認する。

## 準備

- Linux用の `repodrop` 実行ファイルを用意し、実行権限を付ける。
- Linux環境にGitHub CLI（`gh`）をインストールし、`gh auth login` でログインする。
- 取得可能なテスト用リポジトリを用意する。非公開リポジトリを使う場合は読み取り権限が必要。

以下は実行ファイルを `~/repodrop` に置いた場合の例。`owner/repo` は実際のリポジトリ名に置き換える。テスト用ディレクトリは毎回新しく作り、その中だけを上書きする。

```sh
repo="owner/repo"
test_root=$(mktemp -d "${TMPDIR:-/tmp}/repodrop-test.XXXXXXXX")
dest="$test_root/download"
```

## 1. リポジトリの取得

```sh
~/repodrop "$repo" --output "$dest"
```

`Saved to: ...` と表示され、`$dest` にファイルが保存されることを確認する。`.git` フォルダーは作られない。

## 2. 上書きの拒否

テスト用のファイルを追加し、同じ保存先を指定する。確認には `n` と答える。

```sh
echo "keep" > "$dest/keep-test.txt"
~/repodrop "$repo" --output "$dest"
test -f "$dest/keep-test.txt" && echo "OK: file remains"
```

処理が中止され、`OK: file remains` と表示されることを確認する。

## 3. 上書きの承認

再度同じ保存先を指定し、確認には `y` と答える。

```sh
~/repodrop "$repo" --output "$dest"
test ! -e "$dest/keep-test.txt" && echo "OK: old file removed"
```

`Saved to: ...` と表示され、リポジトリの内容が保存されることを確認する。`keep-test.txt` は置き換えによって削除され、`OK: old file removed` と表示される。

## 4. 対話できない場合

```sh
echo "y" | ~/repodrop "$repo" --output "$dest"
```

`confirmation is not available` を含むエラーが表示され、保存先が上書きされないことを確認する。

## 5. 存在しないブランチ

```sh
~/repodrop "$repo" --branch "$(basename "$test_root")-missing" --output "$test_root/bad-branch"
test ! -e "$test_root/bad-branch" && echo "OK: no folder created"
```

`cannot download from GitHub` を含むエラーが表示され、`OK: no folder created` と表示されることを確認する。

## 6. 存在しない親ディレクトリ

```sh
~/repodrop "$repo" --output "$test_root/missing-parent/repo"
```

`cannot access the destination's parent directory` を含むエラーが表示され、保存先が作られないことを確認する。

## 7. 現在のディレクトリを保存先に指定

```sh
~/repodrop "$repo" --output .
```

`the current directory or its parent cannot be used as the destination` を含むエラーが表示され、現在のディレクトリが変更されないことを確認する。

## 結果の記録

各シナリオの結果、Linux環境、公開・非公開リポジトリの別、発生したエラーをIssueまたはPRに記録する。`echo "$test_root"` でテスト用ディレクトリの場所を確認できる。
