package serverboot

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"18sh-backend/internal/infrastructure/persistence"
	"18sh-backend/internal/infrastructure/websocket"
)

func TestPages(t *testing.T) {
	dir := t.TempDir()
	hub := websocket.NewHub(persistence.NewRepository(t.TempDir()))
	hub.WebDir = filepath.Join(dir, "build")
	get := func(url string) (int, string) {
		w := httptest.NewRecorder()
		pages(hub).ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		return w.Code, w.Body.String()
	}

	if code, body := get("/map"); code != 200 || !strings.Contains(body, "not built") {
		t.Errorf("without a build: %d %q", code, body)
	}

	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(hub.WebDir, 0o755); err != nil {
		t.Fatal(err)
	}
	write("build/index.html", "page")
	write("build/app.js", "script")
	write("secret.txt", "secret")
	for url, want := range map[string]string{"/": "page", "/map?game=x": "page", "/app.js": "script"} {
		if code, body := get(url); code != 200 || body != want {
			t.Errorf("%s: %d %q", url, code, body)
		}
	}
	for _, url := range []string{"/gone.js", "/../secret.txt", "/%2e%2e/secret.txt"} {
		if code, body := get(url); code != 404 || strings.Contains(body, "secret") {
			t.Errorf("%s: %d %q", url, code, body)
		}
	}
}
