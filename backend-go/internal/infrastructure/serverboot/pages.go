package serverboot

import (
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"

	"18sh-backend/internal/infrastructure/websocket"
)

// pages serves the built frontend. Page addresses such as /map have no file
// of their own and get index.html.
func pages(hub *websocket.Hub) http.Handler {
	files := http.FileServer(http.Dir(hub.WebDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hub.HasPages() {
			fmt.Fprintln(w, "18SH server is running. The web pages are not built (run: npm run build in frontend/).")
			return
		}
		name := path.Clean("/" + r.URL.Path)
		info, err := os.Stat(filepath.Join(hub.WebDir, filepath.FromSlash(name)))
		if err == nil && !info.IsDir() {
			files.ServeHTTP(w, r)
			return
		}
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, filepath.Join(hub.WebDir, "index.html"))
	})
}
