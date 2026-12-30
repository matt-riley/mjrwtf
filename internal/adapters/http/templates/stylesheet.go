package templates

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"net/http"
	"time"
)

//go:embed site.css
var stylesheet []byte

var stylesheetETag = fmt.Sprintf(`"%x"`, sha256.Sum256(stylesheet))

// Stylesheet serves the generated Tailwind CSS from the server binary.
func Stylesheet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("ETag", stylesheetETag)
	http.ServeContent(w, r, "site.css", time.Time{}, bytes.NewReader(stylesheet))
}
