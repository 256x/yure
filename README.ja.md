# yure

ディレクトリ内の Markdown の表記ゆれを、まとめて直す小さなCLI。

何が変わるかを見せて、確認してから書き換える。

[English](README.md)

## インストール

```sh
go install github.com/256x/yure@latest
```

## 設定

`~/.config/yure/config.toml`

```toml
dir     = "~/blog/content"         # 対象ディレクトリ(必須)
backup  = "~/.local/share/yure"    # 置換前のファイルの保存先
keep    = 5                        # バックアップ世代数(0で無制限)
rules   = "replace_list"           # このファイルからの相対パス
protect = "protect_list"           # 任意
```

## 使い方

```sh
yure                        # プレビュー → 確認して置換
yure -n                     # プレビューのみ
yure -u                     # ヒットなしの置換元も表示
yure add 置換元... 置換先   # ルール追加(最後の語が置換後)
yure edit                   # 置換ルールを $VISUAL / $EDITOR で開く(初期値 nvim)
yure edit protect           # 保護語を開く
```

`yure add` は、登録前に「何が変わるか」を直前の文字つきで一覧にする。保護語、別の置換先への登録、連鎖になるルールは登録しない。

## ファイル

`replace_list`: 1行1ルール。`,` か `、` 区切りで、最後の語が置換後。`#` で始まる行はコメント。

```
# 漢字をひらく
下さい,ください
二人,2人,ふたり
```

`protect_list`: 置換しない語。行頭に `!`。

```
!一人前,二人三脚
```

実際に使っているリストの例: [examples/](examples/)

## 触らない場所

frontmatter、コードフェンス、インラインコード、URL、リンク先、HTMLタグ、ショートコード、行頭が `@名前` のディレクティブ行(`@youtube ID` など)。長い一致を優先して1回で置換する。数字で始まる置換元は、より長い数の一部なら飛ばす(`11人` の中の `1人`)。

対象は `.md` ファイルだけ。

## ライセンス

MIT
