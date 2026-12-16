package main

import (
	"bufio"
	"cmp"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type fileResult struct {
	path    string
	content string // 置換後
	orig    string
	changes []Change
}

func main() {
	home, _ := os.UserHomeDir()
	confPath := filepath.Join(home, ".config/yure/config.toml")
	conf, err := loadConfig(confPath, home)
	if err != nil {
		fatal("設定読込失敗 %s: %v", confPath, err)
	}
	var (
		rulesPath = flag.String("rules", conf.Rules, "置換ルールファイル")
		dataDir   = flag.String("data", conf.Backup, "バックアップ保存先")
		target    = flag.String("dir", conf.Dir, "対象ディレクトリ")
		dryRun    = flag.Bool("n", false, "プレビューのみ(変更しない)")
		yes       = flag.Bool("y", false, "確認なしで実行")
		unused    = flag.Bool("u", false, "ヒットなしのルールを一覧表示")
		keep      = flag.Int("keep", conf.Keep, "保持するバックアップ世代数(0で無制限)")
	)
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), `使い方:
  yure [オプション]              置換を実行(確認あり)
  yure add 置換元... 置換先      ルール追加
  yure edit [protect]            ルール(保護語)をエディタで開く
設定: %s

`, confPath)
		flag.PrintDefaults()
	}
	flag.Parse()

	cmd := flag.Arg(0)
	switch cmd {
	case "", "add":
	case "edit":
		path := *rulesPath
		if flag.Arg(1) == "protect" && conf.Protect != "" {
			path = conf.Protect
		}
		if err := ensureFile(path); err != nil {
			fatal("ファイル作成失敗: %v", err)
		}
		if err := edit(path); err != nil {
			fatal("エディタ起動失敗: %v", err)
		}
		return
	default:
		fatal("不明なコマンド: %s (yure -h)", cmd)
	}

	if *target == "" {
		fatal("対象ディレクトリが未指定。%s に dir を書くか -dir を付ける", confPath)
	}
	if cmd == "add" {
		if err := ensureFile(*rulesPath); err != nil {
			fatal("ルールファイル作成失敗: %v", err)
		}
	}

	rules, err := LoadRules(*rulesPath, conf.Protect)
	if err != nil {
		fatal("ルール読込失敗: %v", err)
	}
	if cmd == "add" {
		if err := addRule(rules, *rulesPath, *target, flag.Args()[1:], *yes); err != nil {
			fatal("%v", err)
		}
		return
	}
	for _, w := range rules.Warnings {
		fmt.Println("警告:", w)
	}

	results, counts, err := scan(*target, rules)
	if err != nil {
		fatal("走査失敗: %v", err)
	}

	if *unused {
		reportUnused(rules, counts)
	}

	if len(results) == 0 {
		fmt.Println("\n置換対象なし。")
		return
	}
	preview(results, counts, rules)
	if *dryRun {
		return
	}
	if !*yes && !confirm("\n実際に置換を実行しますか？ (y/n): ") {
		fmt.Println("キャンセル。")
		return
	}

	bdir := filepath.Join(*dataDir, "backup_"+time.Now().Format("20060102_150405"))
	if err := backup(results, *target, bdir); err != nil {
		fatal("バックアップ失敗(置換は未実行): %v", err)
	}
	for _, r := range results {
		if err := writeAtomic(r.path, r.content); err != nil {
			fatal("書込失敗 %s: %v", r.path, err)
		}
	}
	fmt.Printf("\n完了: %d ファイル。バックアップ: %s\n", len(results), bdir)

	if *keep > 0 {
		pruneBackups(*dataDir, *keep)
	}
}

// ensureFile は無ければ空のファイルを作る。
func ensureFile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

func edit(path string) error {
	editor := cmp.Or(os.Getenv("VISUAL"), os.Getenv("EDITOR"), "nvim")
	argv := append(strings.Fields(editor), path)
	c := exec.Command(argv[0], argv[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

func scan(root string, rules *Rules) ([]fileResult, map[string]int, error) {
	counts := map[string]int{}
	var results []fileResult
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".md") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		orig := string(b)
		out, changes := rules.Transform(orig)
		if out == orig {
			return nil
		}
		for _, c := range changes {
			counts[c.Src]++
		}
		results = append(results, fileResult{p, out, orig, changes})
		return nil
	})
	sort.Slice(results, func(i, j int) bool { return results[i].path < results[j].path })
	return results, counts, err
}

func preview(results []fileResult, counts map[string]int, rules *Rules) {
	fmt.Println("\n--- プレビュー ---")
	for _, r := range results {
		fmt.Printf("\n%s\n", r.path)
		for i, c := range r.changes {
			if i >= 5 {
				fmt.Printf("  ... 他 %d 件 ...\n", len(r.changes)-5)
				break
			}
			fmt.Printf("  L%d '%s' -> '%s' : ...%s...\n", c.Line, c.Src, c.Dst, c.Ctx)
		}
	}
	fmt.Printf("\n変更予定ファイル数: %d\n", len(results))
	for _, s := range rules.Order {
		if counts[s] > 0 {
			fmt.Printf("  '%s' -> '%s' : %d 回\n", s, rules.Map[s], counts[s])
		}
	}
}

// 今回ヒットなしのルールを一行で。肥大化・タイポ検出用。
func reportUnused(rules *Rules, counts map[string]int) {
	var unused []string
	for _, s := range rules.Order {
		if counts[s] == 0 {
			unused = append(unused, s)
		}
	}
	if len(unused) > 0 {
		fmt.Printf("ヒットなし(%d): %s\n", len(unused), strings.Join(unused, " "))
	}
}

func backup(results []fileResult, root, bdir string) error {
	for _, r := range results {
		rel, err := filepath.Rel(root, r.path)
		if err != nil {
			return err
		}
		dest := filepath.Join(bdir, rel)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dest, []byte(r.orig), 0o644); err != nil {
			return err
		}
		if st, err := os.Stat(r.path); err == nil {
			_ = os.Chtimes(dest, st.ModTime(), st.ModTime())
		}
	}
	return nil
}

// backup_YYYYMMDD_HHMMSS 形式のみ対象。名前順=時系列順。
func pruneBackups(dataDir string, keep int) {
	ents, err := os.ReadDir(dataDir)
	if err != nil {
		return
	}
	var dirs []string
	for _, e := range ents {
		if e.IsDir() && strings.HasPrefix(e.Name(), "backup_") {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Strings(dirs)
	if len(dirs) <= keep {
		return
	}
	for _, d := range dirs[:len(dirs)-keep] {
		if err := os.RemoveAll(filepath.Join(dataDir, d)); err == nil {
			fmt.Printf("古いバックアップ削除: %s\n", d)
		}
	}
}

func writeAtomic(path, content string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp := path + ".yure.tmp"
	if err := os.WriteFile(tmp, []byte(content), st.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func confirm(prompt string) bool {
	fmt.Print(prompt)
	s, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.EqualFold(strings.TrimSpace(s), "y")
}

func fatal(f string, a ...any) {
	fmt.Fprintf(os.Stderr, f+"\n", a...)
	os.Exit(1)
}
