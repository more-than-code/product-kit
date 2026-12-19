// Package console is the old name of package webui, kept for one release so
// products can change their import at their own pace.
//
// Deprecated: use github.com/more-than-code/product-kit/server/webui. This
// package is removed in the server release after v0.23.0.
package console

import (
	"io/fs"
	"net/http"

	"github.com/more-than-code/product-kit/server/webui"
)

// Options is webui.Options.
//
// Deprecated: use webui.Options.
type Options = webui.Options

// Handler is webui.Handler.
//
// Deprecated: use webui.Handler.
func Handler(fsys fs.FS, opt Options) http.Handler { return webui.Handler(fsys, opt) }

// Redirect is webui.Redirect.
//
// Deprecated: use webui.Redirect.
func Redirect(origin string) (http.Handler, error) { return webui.Redirect(origin) }

// ByHost is webui.ByHost.
//
// Deprecated: use webui.ByHost.
func ByHost(hosts map[string]http.Handler, other http.Handler) http.Handler {
	return webui.ByHost(hosts, other)
}
