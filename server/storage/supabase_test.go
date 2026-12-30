//go:build supabase

package storage_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/storage"
)

// TestRealSupabase runs against a real Storage server, so it is behind a build tag and no gate
// runs it. Run it after a change to a request or to how an answer is read:
//
//	KIT_TEST_STORAGE_URL=… KIT_TEST_STORAGE_KEY=… KIT_TEST_STORAGE_TOKEN=… \
//	KIT_TEST_STORAGE_ROLE=… KIT_TEST_STORAGE_BUCKET=… \
//	go test -tags supabase -run TestRealSupabase ./storage
//
// KIT_TEST_STORAGE_EMAIL and KIT_TEST_STORAGE_PASSWORD instead of the token test an account whose
// role is KIT_TEST_STORAGE_ROLE. KIT_TEST_STORAGE_OTHER is then a bucket the role must not reach.
//
// The bucket must be private, with a limit of 50 MB, and for tests only: the test writes and
// deletes under kit-storage-test/.
func TestRealSupabase(t *testing.T) {
	c := storage.Config{
		URL: os.Getenv("KIT_TEST_STORAGE_URL"), Key: os.Getenv("KIT_TEST_STORAGE_KEY"), Token: os.Getenv("KIT_TEST_STORAGE_TOKEN"),
		Role: os.Getenv("KIT_TEST_STORAGE_ROLE"), Bucket: os.Getenv("KIT_TEST_STORAGE_BUCKET"),
		Email: os.Getenv("KIT_TEST_STORAGE_EMAIL"), Password: os.Getenv("KIT_TEST_STORAGE_PASSWORD"),
	}
	b, err := storage.New(c)
	if err != nil {
		t.Fatal(err)
	}
	const dir = "kit-storage-test"
	ctx := context.Background()
	if err := b.Check(ctx); err != nil {
		t.Fatal(err)
	}
	x, deep, big := dir+"/x.txt", dir+"/sub/deep.txt", dir+"/big"
	clean := func() {
		if err := b.Delete(ctx, x, deep, big); err != nil {
			t.Fatal(err)
		}
	}
	clean()
	defer clean()
	text := storage.PutOptions{ContentType: "text/plain"}
	put := func(key, body string, size int64, o storage.PutOptions) error {
		return b.Put(ctx, key, strings.NewReader(body), size, o)
	}
	get := func(key string) string {
		data, err := b.Get(ctx, key, 100)
		if err != nil {
			return err.Error()
		}
		return string(data)
	}

	if err := put(x, "one", 3, text); err != nil {
		t.Fatal(err)
	}
	if err := put(x, "two", 3, text); !errors.Is(err, storage.ErrExists) || get(x) != "one" {
		t.Errorf("taken: %v, now %q", err, get(x))
	}
	if err := put(x, "three", 5, storage.PutOptions{ContentType: "video/mp4", Overwrite: true, CacheControl: "no-cache"}); err != nil || get(x) != "three" {
		t.Errorf("overwrite: %v, now %q", err, get(x))
	}
	for name, body := range map[string]string{"short": "ab", "long": "abcd"} {
		if err := put(deep, body, 3, text); !errors.Is(err, storage.ErrSize) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := b.Get(ctx, deep, 100); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("%s: something was kept: %v", name, err)
		}
	}
	if err := put(deep, "", 0, text); err != nil || get(deep) != "" {
		t.Errorf("empty file: %v, %q", err, get(deep))
	}
	for key, want := range map[string]storage.Info{x: {Size: 5, ContentType: "video/mp4"}, deep: {ContentType: "text/plain"}} {
		if got, err := b.Info(ctx, key); err != nil || got != want {
			t.Errorf("info: %+v %v", got, err)
		}
	}
	if got, err := b.List(ctx, dir); err != nil || len(got) != 2 || got[0] != (storage.Entry{Name: "sub", Folder: true}) || got[1] != (storage.Entry{Name: "x.txt"}) {
		t.Errorf("list: %v %v", got, err)
	}
	const limit = 50 << 20
	for size, want := range map[int64]error{limit: nil, limit + 1: storage.ErrTooLarge} {
		err := b.Put(ctx, big, io.LimitReader(zeros{}, size), size, storage.PutOptions{ContentType: "video/mp4", Overwrite: true})
		if !errors.Is(err, want) {
			t.Errorf("%d bytes: %v", size, err)
		}
	}

	link, err := b.SignDownload(ctx, x, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	fetch := func(rng string) (int, string, string) {
		req, _ := http.NewRequest("GET", link, nil)
		req.Header.Set("Range", rng)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		return res.StatusCode, res.Header.Get("Content-Type"), string(data)
	}
	if status, kind, data := fetch("bytes=1-2"); status != 206 || kind != "video/mp4" || data != "hr" {
		t.Errorf("signed link: %d %s %q", status, kind, data)
	}
	time.Sleep(4 * time.Second)
	if status, _, _ := fetch("bytes=0-"); status/100 != 4 {
		t.Errorf("an expired link answered %d", status)
	}

	if err := b.Delete(ctx, x, dir+"/none"); err != nil {
		t.Errorf("delete: %v", err)
	}
	if _, err := b.SignDownload(ctx, x, time.Minute); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("sign after delete: %v", err)
	}
	if _, err := b.Info(ctx, x); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("info after delete: %v", err)
	}
	if got, err := b.List(ctx, dir+"/none"); err != nil || len(got) != 0 {
		t.Errorf("list of nothing: %v %v", got, err)
	}

	if c.Email != "" {
		realAccount(t, c)
		return
	}
	// A token whose signature is wrong is an error everywhere, never "no such object".
	bad := c
	bad.Token = c.Token[:strings.LastIndex(c.Token, ".")] + ".c2ln"
	nb, err := storage.New(bad)
	if err != nil {
		t.Fatal(err)
	}
	_, getErr := nb.Get(ctx, deep, 100)
	_, infoErr := nb.Info(ctx, deep)
	_, listErr := nb.List(ctx, dir)
	_, signErr := nb.SignDownload(ctx, deep, time.Minute)
	for name, err := range map[string]error{"get": getErr, "info": infoErr, "list": listErr, "sign": signErr, "delete": nb.Delete(ctx, deep),
		"put": nb.Put(ctx, x, strings.NewReader("a"), 1, text)} {
		if err == nil || errors.Is(err, storage.ErrNotFound) {
			t.Errorf("bad token, %s: %v", name, err)
		}
	}
}

// realAccount checks what is particular to an account: its token opens no other bucket, and a wrong
// password or role is told apart.
func realAccount(t *testing.T, c storage.Config) {
	ctx := context.Background()
	other := c
	other.Bucket = os.Getenv("KIT_TEST_STORAGE_OTHER")
	b, err := storage.New(other)
	if err != nil {
		t.Fatal(err)
	}
	var e *storage.Error
	if err := b.Check(ctx); !errors.As(err, &e) || e.Op != "check" || e.Code != "NoSuchBucket" {
		t.Errorf("another bucket, check: %v", err)
	}
	err = b.Put(ctx, "kit-storage-test", strings.NewReader("a"), 1, storage.PutOptions{ContentType: "text/plain"})
	if !errors.As(err, &e) || e.Op != "put" || e.Code != "AccessDenied" {
		t.Errorf("another bucket, put: %v", err)
	}
	password, role := c, c
	password.Password += "x"
	role.Role += "x"
	for want, c := range map[error]storage.Config{storage.ErrSignIn: password, storage.ErrRole: role} {
		b, err := storage.New(c)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Check(ctx); !errors.Is(err, want) {
			t.Errorf("want %v, got %v", want, err)
		}
	}
}
