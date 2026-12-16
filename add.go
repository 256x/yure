package main

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// splitTerms は置換ルール行を語に分ける。区切りも返す。
func splitTerms(line string) ([]string, string) {
	sep := ","
	if strings.Contains(line, "、") {
		sep = "、"
	}
	var terms []string
	for t := range strings.SplitSeq(line, sep) {
		if t = strings.TrimSpace(t); t != "" {
			terms = append(terms, t)
		}
	}
	return terms, sep
}

// planAdd は words(置換元..., 置換先)のうち新しく足す置換元を返す。
// 矛盾があれば何も足さずにエラー。
func planAdd(r *Rules, words []string) (srcs []string, dst string, err error) {
	if len(words) < 2 {
		return nil, "", fmt.Errorf("使い方: yure add 置換元... 置換先")
	}
	for _, w := range words {
		if w == "" || w != strings.TrimSpace(w) || strings.ContainsAny(w, ",、\n") ||
			strings.HasPrefix(w, "#") || strings.HasPrefix(w, "!") {
			return nil, "", fmt.Errorf("登録できない語: %q", w)
		}
	}
	dst = words[len(words)-1]
	if d, ok := r.Map[dst]; ok && d != dst {
		return nil, "", fmt.Errorf("置換先 '%s' は '%s' に置換される側(逆向き・連鎖)", dst, d)
	}
	for _, s := range words[:len(words)-1] {
		if s == dst {
			return nil, "", fmt.Errorf("置換元と置換先が同じ: '%s'", s)
		}
		if slices.Contains(r.Protected, s) {
			return nil, "", fmt.Errorf("'%s' は保護語", s)
		}
		if d, ok := r.Map[s]; ok {
			if d != dst {
				return nil, "", fmt.Errorf("'%s' は別の置換先 '%s' に登録済み", s, d)
			}
			fmt.Printf("登録済み: %s → %s\n", s, d)
			continue
		}
		for _, from := range r.Order {
			if r.Map[from] == s {
				return nil, "", fmt.Errorf("'%s' は '%s' の置換先(連鎖)", s, from)
			}
		}
		if !slices.Contains(srcs, s) {
			srcs = append(srcs, s)
		}
	}
	return srcs, dst, nil
}

// insertRule は同じ置換先の行があればそこへ、無ければ末尾へ足す。
func insertRule(body string, srcs []string, dst string) string {
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "#") || strings.HasPrefix(t, "!") {
			continue
		}
		terms, sep := splitTerms(t)
		if len(terms) >= 2 && terms[len(terms)-1] == dst {
			lines[i] = strings.Join(slices.Concat(terms[:len(terms)-1], srcs, []string{dst}), sep)
			return strings.Join(lines, "\n")
		}
	}
	line := strings.Join(append(slices.Clone(srcs), dst), ",")
	if body = strings.TrimRight(body, "\n"); body != "" {
		body += "\n"
	}
	return body + line + "\n"
}

// candidates は srcs → dst を足した場合に変わる箇所を、
// 直前2文字ごとにまとめ、前5文字の実例を付けて返す。同じ形は1行。
func candidates(r *Rules, root string, srcs []string, dst string) ([]string, int, error) {
	next := &Rules{Map: maps.Clone(r.Map), Protected: r.Protected}
	for _, s := range srcs {
		next.Map[s] = dst
	}
	next.compile()
	results, _, err := scan(root, next)
	if err != nil {
		return nil, 0, err
	}
	counts, example, total := map[string]int{}, map[string]string{}, 0
	for _, f := range results {
		for _, c := range f.changes {
			if !slices.Contains(srcs, c.Src) {
				continue
			}
			before, _, _ := strings.Cut(c.Ctx, "["+c.Src+"]")
			b := []rune(before)
			k := string(b[max(0, len(b)-2):]) + "[" + c.Src + "]"
			counts[k]++
			if len([]rune(example[k])) < len(b[max(0, len(b)-5):]) {
				example[k] = string(b[max(0, len(b)-5):])
			}
			total++
		}
	}
	keys := slices.SortedFunc(maps.Keys(counts), func(a, b string) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), strings.Compare(a, b))
	})
	lines := make([]string, len(keys))
	for i, k := range keys {
		_, src, _ := strings.Cut(k, "[")
		lines[i] = fmt.Sprintf("%4d  %s[%s", counts[k], example[k], src)
	}
	return lines, total, nil
}

// addRule は変わる箇所を見せて、確認できたらルールファイルに追記する。
func addRule(r *Rules, path, root string, words []string, yes bool) error {
	srcs, dst, err := planAdd(r, words)
	if err != nil || len(srcs) == 0 {
		return err
	}
	lines, total, err := candidates(r, root, srcs, dst)
	if err != nil {
		return err
	}
	fmt.Printf("\n%s → %s  今の該当: %d 回 / %d 種\n", strings.Join(srcs, ","), dst, total, len(lines))
	const limit = 40
	for i, l := range lines {
		if i == limit {
			fmt.Printf("  ... 他 %d 種\n", len(lines)-limit)
			break
		}
		fmt.Println("  " + l)
	}
	if !yes && !confirm("\n登録しますか？ (y/n): ") {
		fmt.Println("キャンセル。")
		return nil
	}
	// リンクなら実体を書き換える(rename でリンクを潰さない)
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(real)
	if err != nil {
		return err
	}
	if err := writeAtomic(real, insertRule(string(b), srcs, dst)); err != nil {
		return err
	}
	fmt.Printf("追加: %s → %s\n", strings.Join(srcs, ","), dst)
	return nil
}
