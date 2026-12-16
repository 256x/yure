package main

import (
	"os"
	"path/filepath"
	"testing"
)

func testRules(t *testing.T, body string) *Rules {
	t.Helper()
	p := filepath.Join(t.TempDir(), "rules")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := LoadRules(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTransform(t *testing.T) {
	r := testRules(t, "二時,2時\n十二時,12時\n二人,ふたり\n一人,独り,ひとり\n!一人前,一人称\n# comment\n")
	cases := []struct{ name, in, want string }{
		{"包含(十二時)", "十二時と二時", "12時と2時"},
		{"保護語", "一人前になる。一人で行く", "一人前になる。ひとりで行く"},
		{"複数ソース", "独りで二人で", "ひとりでふたりで"},
		{"frontmatter", "+++\ntitle = \"一人\"\n+++\n一人\n", "+++\ntitle = \"一人\"\n+++\nひとり\n"},
		{"コードフェンス", "```\n一人\n```\n一人\n", "```\n一人\n```\nひとり\n"},
		{"インラインコード", "`一人`と一人", "`一人`とひとり"},
		{"URL", "https://example.com/一人 一人", "https://example.com/一人 ひとり"},
		{"リンク先", "[一人](一人.md)", "[ひとり](一人.md)"},
		{"ショートコード", "{{< daysimage 一人 >}}一人", "{{< daysimage 一人 >}}ひとり"},
		{"ディレクティブ行", "@card /a/ 一人\n@message\n一人\n", "@card /a/ 一人\n@message\nひとり\n"},
		{"引用行", "> 一人\n  > 一人\n一人 > 一人\n", "> 一人\n  > 一人\nひとり > ひとり\n"},
		{"行頭の@でも日本語は本文", "@山田で一人", "@山田でひとり"},
	}
	for _, c := range cases {
		got, _ := r.Transform(c.in)
		if got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestDuplicateWarning(t *testing.T) {
	r := testRules(t, "A,B\nA,C\n")
	if len(r.Warnings) != 1 || r.Map["A"] != "B" {
		t.Errorf("dup handling: %+v %v", r.Warnings, r.Map)
	}
}

func TestNumberBoundary(t *testing.T) {
	r := testRules(t, "1人,ひとり\n四人,4人\n十人,10人\n")
	in := "11人と１1人と十四人と何十人、1人と四人と十人"
	want := "11人と１1人と十四人と何十人、ひとりと4人と10人"
	if got, _ := r.Transform(in); got != want {
		t.Errorf("got %q want %q", got, want)
	}
}
