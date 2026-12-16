# yure

A small CLI that fixes inconsistent Japanese spelling (表記ゆれ) across a directory of Markdown files.

It shows what will change and asks before writing. Messages are in Japanese.

[日本語](README.ja.md)

## Install

```sh
go install github.com/256x/yure@latest
```

## Setup

`~/.config/yure/config.toml`

```toml
dir     = "~/blog/content"         # target directory (required)
backup  = "~/.local/share/yure"    # where originals are saved
keep    = 5                        # backup generations (0 = unlimited)
rules   = "replace_list"           # relative to this file
protect = "protect_list"           # optional
```

## Usage

```sh
yure                  # preview, then replace after confirmation
yure -n               # preview only
yure -u               # also list sources with no hits
yure add FROM... TO   # add a rule (the last word is the replacement)
yure edit             # open the rules in $VISUAL / $EDITOR (default: nvim)
yure edit protect     # open the protected words
```

`yure add` lists the text it would change, with the preceding characters, before it saves the rule. It refuses rules that conflict with existing ones (protected words, a different target, chains).

## Before adding a rule

The most important step is reading how a word is actually used before you register it. Replacement only sees characters, so it also hits places where the meaning differs.

Check the list that `yure add` prints. Cases that really came up:

| Rule you want | What it also hits | What to do |
|---|---|---|
| `分から → わから` | 30分から (from 30 minutes) | register longer forms: `分からな`, `分からん` |
| `通り → とおり` | 大通り, street names | register phrases: `予定通り`, `思った通り` |
| `当たり → あたり` | 当たり前, 大当たり | add them to the protected words |
| `凄 → すご` | 凄まじい (read すさまじい) | register each inflected form |
| `いったん → 一旦` | 行ったんだけど | do not register it |

When in doubt, answer `n`. Reversing the direction of a rule sometimes solves it.

## Files

`replace_list`: one rule per line, separated by `,` or `、`. The last word is the replacement. Lines starting with `#` are comments.

```
# 漢字をひらく
下さい,ください
二人,2人,ふたり
```

`protect_list`: words that are never touched, each line starting with `!`.

```
!一人前,二人三脚
```

Sample lists, taken from real use: [examples/](examples/)

## What is left alone

Front matter, code fences, inline code, URLs, link targets, HTML tags, shortcodes and directive lines that start with `@name` (such as `@youtube ID`), and quoted lines that start with `>` (other people's words stay as written). Longer matches win, and everything is replaced in a single pass. A source that starts with a numeral is skipped when it is part of a longer number (`1人` in `11人`).

Only `.md` files are processed.

## License

MIT
