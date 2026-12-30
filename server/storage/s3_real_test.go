//go:build s3

package storage_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/storage"
)

// TestRealS3 runs against a real storage, so it is behind a build tag and no gate runs it. Run it
// after a change to a request or to how an answer is read:
//
//	KIT_TEST_S3_ENDPOINT=… KIT_TEST_S3_REGION=… KIT_TEST_S3_BUCKET=… \
//	KIT_TEST_S3_ACCESS_KEY_ID=… KIT_TEST_S3_SECRET_ACCESS_KEY=… \
//	go test -tags s3 -run TestRealS3 ./storage
//
// The bucket must be private and for tests only: the test writes and deletes under kit-storage-test/.
func TestRealS3(t *testing.T) {
	c := storage.S3Config{
		Endpoint: os.Getenv("KIT_TEST_S3_ENDPOINT"), Region: os.Getenv("KIT_TEST_S3_REGION"), Bucket: os.Getenv("KIT_TEST_S3_BUCKET"),
		AccessKeyID: os.Getenv("KIT_TEST_S3_ACCESS_KEY_ID"), SecretAccessKey: os.Getenv("KIT_TEST_S3_SECRET_ACCESS_KEY"),
	}
	b, err := storage.NewS3(c)
	if err != nil {
		t.Fatal(err)
	}
	const dir = "kit-storage-test"
	ctx := context.Background()
	if err := b.Check(ctx); err != nil {
		t.Fatal(err)
	}
	x, deep, up := dir+"/x.txt", dir+"/sub/deep.txt", dir+"/up"
	clean := func() {
		if err := b.Delete(ctx, x, deep, up); err != nil {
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
	if err := put(x, "one", 3, text); err != nil || get(x) != "one" {
		t.Fatalf("put: %v, now %q", err, get(x))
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
		t.Errorf("empty: %v", err)
	}
	for key, want := range map[string]storage.Info{x: {Size: 5, ContentType: "video/mp4"}, deep: {ContentType: "text/plain"}} {
		if got, err := b.Info(ctx, key); err != nil || got != want {
			t.Errorf("info: %+v %v", got, err)
		}
	}
	if _, err := b.Info(ctx, dir+"/gone"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("info of nothing: %v", err)
	}
	entries, err := b.List(ctx, dir)
	if err != nil || len(entries) != 2 || entries[0] != (storage.Entry{Name: "sub", Folder: true}) || dir+"/"+entries[1].Name != x {
		t.Errorf("list: %v %v", entries, err)
	}

	link, err := b.SignDownload(ctx, x, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if status, body := fetch(t, "GET", link, "", nil); status != 200 || body != "three" {
		t.Errorf("download: %d %q", status, body)
	}
	time.Sleep(4 * time.Second)
	if status, _ := fetch(t, "GET", link, "", nil); status/100 != 4 {
		t.Errorf("a link past its time: %d", status)
	}
	if _, err := b.SignDownload(ctx, dir+"/gone", time.Minute); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("gone: %v", err)
	}

	u, err := b.SignUpload(up, storage.UploadOptions{Size: 4, Expires: time.Minute, PutOptions: storage.PutOptions{ContentType: "video/mp4"}})
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := fetch(t, "PUT", u.URL, "films", u.Header); status/100 != 4 {
		t.Errorf("a bigger upload: %d", status)
	}
	if status, _ := fetch(t, "PUT", u.URL, "film", map[string]string{"Content-Type": "text/html", "If-None-Match": "*"}); status/100 != 4 {
		t.Errorf("an upload of another type: %d", status)
	}
	if status, body := fetch(t, "PUT", u.URL, "film", u.Header); status != 200 || get(up) != "film" {
		t.Errorf("upload: %d %s", status, body)
	}
	if got, err := b.Info(ctx, up); err != nil || got != (storage.Info{Size: 4, ContentType: "video/mp4"}) {
		t.Errorf("info of an upload: %+v %v", got, err)
	}
	if status, _ := fetch(t, "PUT", u.URL, "play", u.Header); status != 412 || get(up) != "film" {
		t.Errorf("upload to a taken key: %d", status)
	}

	wrong := c
	wrong.Bucket = c.Bucket + "-not-there"
	if other, err := storage.NewS3(wrong); err != nil {
		t.Error(err)
	} else if err := other.Check(ctx); err == nil {
		t.Error("Check found a bucket that is not there")
	} else if _, err := other.SignDownload(ctx, x, time.Minute); err == nil || errors.Is(err, storage.ErrNotFound) {
		t.Errorf("a file in no bucket: %v", err)
	} else if _, err := other.Info(ctx, x); err == nil || errors.Is(err, storage.ErrNotFound) {
		t.Errorf("info in no bucket: %v", err)
	}
	wrong = c
	wrong.SecretAccessKey += "x"
	e := new(storage.Error)
	if other, err := storage.NewS3(wrong); err != nil {
		t.Error(err)
	} else if err := other.Check(ctx); !errors.As(err, &e) || e.Status != 403 {
		t.Errorf("a wrong secret: %v", err)
	}
	clean()
	if _, err := b.Get(ctx, x, 100); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("deleted: %v", err)
	}
}
