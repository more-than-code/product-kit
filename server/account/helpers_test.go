package account_test

import (
	"net/http"
	"net/http/httptest"
)

func newBearer(plain string) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Authorization", "Bearer "+plain)
	return r
}
