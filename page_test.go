package main

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// edgeBrowser returns the browser that comes with Windows. It is the same engine as
// the WebView2 the app runs in.
func edgeBrowser(t *testing.T) string {
	t.Helper()
	path := filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no Edge at ", path)
	}
	return path
}

// TestPageScript runs web/injected_test.js in a browser and waits for what it
// has to say.
func TestPageScript(t *testing.T) {
	browser := edgeBrowser(t)
	type result struct{ Name, Error string }
	report := make(chan []result, 1)

	pages := http.NewServeMux()
	send := func(path, kind, text string) {
		pages.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", kind)
			_, _ = w.Write([]byte(text))
		})
	}
	tests, err := os.ReadFile("web/injected_test.js")
	if err != nil {
		t.Fatal(err)
	}
	send("/{$}", "text/html", `<!doctype html><meta charset="utf-8"><title>WhatsApp</title><script type="module" src="/injected_test.js"></script>`)
	send("/injected_test.js", "text/javascript", string(tests))
	send("/injected.js", "text/javascript", injectedScript)
	for _, library := range []string{"xlsx", "mammoth"} {
		send("/library/"+library, "text/javascript", documentLibrary(library))
	}
	pages.HandleFunc("POST /report", func(_ http.ResponseWriter, r *http.Request) {
		var results []result
		if err := json.NewDecoder(r.Body).Decode(&results); err != nil {
			t.Error(err)
		}
		report <- results
	})
	folder, err := os.MkdirTemp("", "page-test")
	if err != nil {
		t.Fatal(err)
	}
	// Edge holds on to files in it for a moment after it is gone.
	t.Cleanup(func() { _ = os.RemoveAll(folder) })
	cmd := exec.Command(browser, "--headless=new", "--no-first-run", "--disable-gpu", "--user-data-dir="+folder,
		"--ignore-certificate-errors", "--host-resolver-rules="+standIn(t, []string{"web.whatsapp.com"}, pages), appURL)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	select {
	case results := <-report:
		for _, each := range results {
			t.Run(each.Name, func(t *testing.T) {
				if each.Error != "" {
					t.Error(each.Error)
				}
			})
		}
	case <-time.After(2 * time.Minute):
		t.Fatal("the page did not report")
	}
}
