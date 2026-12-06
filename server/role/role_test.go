package role

import "testing"

func TestRank(t *testing.T) {
	for in, want := range map[string]int{Owner: 3, Admin: 2, Member: 1, "": 0, "project": 0, "viewer": 0, "Owner": 0} {
		if got := Rank(in); got != want {
			t.Errorf("Rank(%q) = %d, want %d", in, got, want)
		}
		if got := Valid(in); got != (want > 0) {
			t.Errorf("Valid(%q) = %v", in, got)
		}
	}
}

func TestAtLeast(t *testing.T) {
	for _, c := range []struct {
		role, min string
		want      bool
	}{
		{Owner, Owner, true}, {Owner, Admin, true}, {Owner, Member, true},
		{Admin, Owner, false}, {Admin, Admin, true}, {Admin, Member, true},
		{Member, Admin, false}, {Member, Member, true},
		{"", Member, false}, {"project", Member, false},
		{Owner, "", false}, {Owner, "superuser", false}, {"", "", false},
	} {
		if got := AtLeast(c.role, c.min); got != c.want {
			t.Errorf("AtLeast(%q, %q) = %v, want %v", c.role, c.min, got, c.want)
		}
	}
}
