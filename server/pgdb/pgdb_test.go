package pgdb_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/more-than-code/product-kit/server/pgdb"
)

func TestPooler(t *testing.T) {
	cc, err := pgx.ParseConfig("postgres://u@127.0.0.1:5432/d")
	if err != nil {
		t.Fatal(err)
	}
	pgdb.Pooler(cc)
	if cc.DefaultQueryExecMode != pgx.QueryExecModeExec || cc.StatementCacheCapacity != 0 || cc.DescriptionCacheCapacity != 0 {
		t.Fatalf("mode %v, caches %d/%d", cc.DefaultQueryExecMode, cc.StatementCacheCapacity, cc.DescriptionCacheCapacity)
	}
}

func TestJSON(t *testing.T) {
	type review struct {
		Score int    `json:"score"`
		Note  string `json:"note"`
	}
	cases := []struct {
		name string
		in   any
		want string
	}{
		// Raw JSON bytes stay JSON text; json.Marshal would have written a base64 string.
		{"bytes", []byte(`{"a":1}`), `{"a":1}`},
		{"raw message", json.RawMessage(`[1,2]`), `[1,2]`},
		{"string", `"hi"`, `"hi"`},
		{"struct", review{Score: 7, Note: "ok"}, `{"score":7,"note":"ok"}`},
		{"map", map[string]any{"a": 1}, `{"a":1}`},
		{"nil is JSON null", nil, `null`},
	}
	for _, c := range cases {
		got, err := pgdb.JSON(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: JSON = %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	for _, bad := range []any{[]byte("not json"), "", json.RawMessage(nil), []byte(nil)} {
		if _, err := pgdb.JSON(bad); !errors.Is(err, pgdb.ErrInvalidJSON) {
			t.Errorf("JSON(%#v) error = %v, want ErrInvalidJSON", bad, err)
		}
	}
	if _, err := pgdb.JSON(make(chan int)); err == nil {
		t.Error("JSON(chan) = nil error")
	}
}
