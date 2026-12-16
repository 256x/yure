package main

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Rules は表記ゆれ置換ルール。
// Map: 置換元 -> 置換先。Protected: 置換から守る語(例: 一人前)。
type Rules struct {
	Map       map[string]string
	Order     []string // 定義順(未使用ルール報告用)
	Protected []string
	Warnings  []string
	re        *regexp.Regexp
}

// Change は1箇所の置換記録。
type Change struct {
	Src, Dst, Ctx string
	Line          int
}

// 行頭 # はコメント、行頭 ! は保護語(カンマ/読点区切りで複数可)。
// 通常行: 置換元,...,置換先 (最後が置換先)。
// 複数ファイル(置換ルール, 保護語)をまとめて読む。空のパスは飛ばす。
func LoadRules(paths ...string) (*Rules, error) {
	r := &Rules{Map: map[string]string{}}
	seenProt := map[string]bool{}
	for _, path := range paths {
		if path == "" {
			continue
		}
		if err := r.load(path, seenProt); err != nil {
			return nil, err
		}
	}
	r.compile()
	return r, nil
}

func (r *Rules) load(path string, seenProt map[string]bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		sep := ","
		if strings.Contains(line, "、") {
			sep = "、"
		}
		if strings.HasPrefix(line, "!") {
			for t := range strings.SplitSeq(line[1:], sep) {
				t = strings.TrimSpace(t)
				if t != "" && !seenProt[t] {
					seenProt[t] = true
					r.Protected = append(r.Protected, t)
				}
			}
			continue
		}
		var terms []string
		for t := range strings.SplitSeq(line, sep) {
			if t = strings.TrimSpace(t); t != "" {
				terms = append(terms, t)
			}
		}
		if len(terms) < 2 {
			continue
		}
		dst := terms[len(terms)-1]
		for _, s := range terms[:len(terms)-1] {
			if old, ok := r.Map[s]; ok {
				r.Warnings = append(r.Warnings, fmt.Sprintf("行%d: '%s' 重複(先勝ち '%s', 無視 '%s')", n, s, old, dst))
				continue
			}
			r.Map[s] = dst
			r.Order = append(r.Order, s)
		}
	}
	return sc.Err()
}

// 置換元と保護語を最長一致順に並べた単一正規表現にする。
// 1パス処理 → 二時/十二時 のような包含関係で二重置換が起きない。
func (r *Rules) compile() {
	words := make([]string, 0, len(r.Map)+len(r.Protected))
	for s := range r.Map {
		words = append(words, s)
	}
	for _, p := range r.Protected {
		if _, ok := r.Map[p]; !ok {
			words = append(words, p)
		}
	}
	sort.Slice(words, func(i, j int) bool {
		if len(words[i]) != len(words[j]) {
			return len(words[i]) > len(words[j])
		}
		return words[i] < words[j]
	})
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = regexp.QuoteMeta(w)
	}
	if len(quoted) == 0 {
		return
	}
	r.re = regexp.MustCompile(strings.Join(quoted, "|"))
}

// 保護語(置換先なし)か判定。
func (r *Rules) dst(m string) (string, bool) {
	d, ok := r.Map[m]
	if !ok || d == m {
		return "", false
	}
	return d, true
}

// 行内でも触らない領域: ショートコード・インラインコード・URL・リンク先・HTMLタグ。
var skipRe = regexp.MustCompile("\\{\\{[<%].*?[>%]\\}\\}|`[^`\\n]*`|https?://[^\\s)>\\]]+|\\]\\([^)\\n]*\\)|<[^>\\n]+>")

// @youtube ID のような、行頭 @英数字 のディレクティブ行。
var directiveRe = regexp.MustCompile(`^@[A-Za-z][A-Za-z0-9_-]*(\s|$)`)

// Transform は本文を置換して返す。frontmatter・コードフェンス・ディレクティブ行・引用行・skipRe領域は無変更。
func (r *Rules) Transform(content string) (string, []Change) {
	if r.re == nil {
		return content, nil
	}
	var out strings.Builder
	var changes []Change

	lines := strings.SplitAfter(content, "\n")
	inFront := false
	fence := ""
	for i, line := range lines {
		trim := strings.TrimSpace(line)

		// frontmatter(先頭行が +++ か ---)
		if i == 0 && (trim == "+++" || trim == "---") {
			inFront, fence = true, trim
			out.WriteString(line)
			continue
		}
		if inFront {
			if trim == fence {
				inFront, fence = false, ""
			}
			out.WriteString(line)
			continue
		}
		// コードフェンス
		if fence != "" {
			if strings.HasPrefix(trim, fence) {
				fence = ""
			}
			out.WriteString(line)
			continue
		}
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			fence = trim[:3]
			out.WriteString(line)
			continue
		}

		// 引用行は他人の言葉なので触らない
		if directiveRe.MatchString(line) || strings.HasPrefix(trim, ">") {
			out.WriteString(line)
			continue
		}

		out.WriteString(r.replaceLine(line, i+1, &changes))
	}
	return out.String(), changes
}

func (r *Rules) replaceLine(line string, lineNo int, changes *[]Change) string {
	skips := skipRe.FindAllStringIndex(line, -1)
	var b strings.Builder
	pos := 0
	apply := func(from, to int) {
		seg := line[from:to]
		last := 0
		for _, m := range r.re.FindAllStringIndex(seg, -1) {
			src := seg[m[0]:m[1]]
			dst, ok := r.dst(src)
			if !ok || insideNumber(line[:from+m[0]], src) {
				continue
			}
			b.WriteString(seg[last:m[0]])
			b.WriteString(dst)
			last = m[1]
			*changes = append(*changes, Change{src, dst, ctx(line, from+m[0], from+m[1]), lineNo})
		}
		b.WriteString(seg[last:])
	}
	for _, s := range skips {
		apply(pos, s[0])
		b.WriteString(line[s[0]:s[1]])
		pos = s[1]
	}
	apply(pos, len(line))
	return b.String()
}

const numerals = "0123456789０１２３４５６７８９〇一二三四五六七八九十百千万何数"

// 数詞で始まる置換元が、より長い数の一部か判定(11人の"1人"、十四人の"四人")。
func insideNumber(before, src string) bool {
	first, _ := utf8.DecodeRuneInString(src)
	if !strings.ContainsRune(numerals, first) {
		return false
	}
	prev, size := utf8.DecodeLastRuneInString(before)
	return size > 0 && strings.ContainsRune(numerals, prev)
}

// 前後10文字の文脈。置換元は[]で囲む。
func ctx(line string, s, e int) string {
	before := []rune(line[:s])
	after := []rune(line[e:])
	if len(before) > 10 {
		before = before[len(before)-10:]
	}
	if len(after) > 10 {
		after = after[:10]
	}
	return strings.TrimRight(string(before)+"["+line[s:e]+"]"+string(after), "\n")
}
