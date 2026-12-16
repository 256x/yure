package main

import "testing"

func TestPlanAdd(t *testing.T) {
	r := testRules(t, "二人,ふたり\n!一人前\n")
	for _, bad := range [][]string{
		{"x"}, {"a,b", "c"}, {"a", "a"}, {"二人", "2人"}, {"一人前", "x"},
		{"ふたり", "二人"}, {"ふたり", "両人"}, {"x", "二人"},
	} {
		if _, _, err := planAdd(r, bad); err == nil {
			t.Errorf("%q: エラーになるべき", bad)
		}
	}
	srcs, dst, err := planAdd(r, []string{"二人", "弐人", "弐人", "ふたり"})
	if err != nil || dst != "ふたり" || len(srcs) != 1 || srcs[0] != "弐人" {
		t.Errorf("got %q %q %v", srcs, dst, err)
	}
}

func TestInsertRule(t *testing.T) {
	cases := []struct{ body, want string }{
		{"# c\n二人,ふたり\nA,B\n", "# c\n二人,弐人,ふたり\nA,B\n"},
		{"二人、ふたり\n", "二人、弐人、ふたり\n"},
		{"A,B\n\n", "A,B\n弐人,ふたり\n"},
		{"", "弐人,ふたり\n"},
	}
	for _, c := range cases {
		if got := insertRule(c.body, []string{"弐人"}, "ふたり"); got != c.want {
			t.Errorf("%q: got %q want %q", c.body, got, c.want)
		}
	}
}
