package page

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestPage(t *testing.T) {
	router := gin.New()
	Register(router)
	for url, want := range map[string]string{
		"/?user=test": "text/html", "/static/style.css": "text/css", "/static/app.js": "text/javascript",
		"/static/": "", "/static/missing.js": "", "/static/../page.go": "",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		if want == "" {
			if rec.Code != 404 {
				t.Errorf("%s: got %d, want 404", url, rec.Code)
			}
			continue
		}
		if rec.Code != 200 || rec.Body.Len() == 0 || !strings.HasPrefix(rec.Header().Get("Content-Type"), want) ||
			rec.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: got %d, %v, %d bytes", url, rec.Code, rec.Header(), rec.Body.Len())
		}
	}
}
