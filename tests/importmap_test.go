package tests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportMapToolEndToEnd(t *testing.T) {
	dir := t.TempDir()

	bundleServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pkg := r.URL.Query().Get("q")
		if pkg == "" {
			http.Error(w, "missing package", http.StatusBadRequest)
			return
		}

		if r.URL.Query().Get("file") == "true" {
			fmt.Fprintf(w, "/* bundle %s */", pkg)
			return
		}

		resolved := pkg
		if strings.LastIndex(pkg, "@") <= 0 {
			resolved += "@1.0.0"
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"version": resolved})
	}))
	defer bundleServer.Close()

	npmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pkg":
			_, _ = w.Write([]byte(`{"versions":{"1.0.0":{},"1.2.0":{}}}`))
		case "/-/npm/v1/security/advisories/bulk":
			var requested map[string][]string
			if err := json.NewDecoder(r.Body).Decode(&requested); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}

			response := map[string]any{}
			if _, ok := requested["pkg"]; ok {
				response["pkg"] = []map[string]any{{
					"id":                  1,
					"url":                 "https://example.test/advisory",
					"title":               "test vulnerability",
					"severity":            "high",
					"vulnerable_versions": "<1.1.0",
				}}
			}
			_ = json.NewEncoder(w).Encode(response)
		default:
			http.NotFound(w, r)
		}
	}))
	defer npmServer.Close()

	env := map[string]string{
		"LEAPKIT_BUNDLEJS_URL":     bundleServer.URL,
		"LEAPKIT_NPM_REGISTRY_URL": npmServer.URL,
	}

	importMapPath := filepath.Join(dir, "internal", "system", "assets", "importmap.json")
	bundlePath := func(version string) string {
		return filepath.Join(dir, "internal", "system", "assets", "vendor", "pkg@"+version, "bundle.min.js")
	}

	result := runTool(t, importmapBinary, dir, env, "pin", "pkg")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "[info] pinned pkg")
	requireContains(t, result.stdout, "[info] Packages pinned successfully")
	requireImportMapPackage(t, importMapPath, "pkg", "vendor/pkg@1.0.0/bundle.min.js")
	requireFileContent(t, bundlePath("1.0.0"), "/* bundle pkg@1.0.0 */")

	result = runTool(t, importmapBinary, dir, env, "json")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, `"pkg": "vendor/pkg@1.0.0/bundle.min.js"`)

	result = runTool(t, importmapBinary, dir, env, "packages")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "pkg")
	requireContains(t, result.stdout, "vendor/pkg@1.0.0/bundle.min.js")

	result = runTool(t, importmapBinary, dir, env, "outdated")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "pinned: 1.0.0, latest: 1.2.0")

	result = runTool(t, importmapBinary, dir, env, "audit")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "[info] Report results:")
	requireContains(t, result.stdout, "pkg@1.0.0")
	requireContains(t, result.stdout, `Severity            "high"`)
	requireContains(t, result.stdout, `Description         "test vulnerability"`)
	requireContains(t, result.stdout, `Vulnerable versions "<1.1.0"`)

	result = runTool(t, importmapBinary, dir, env, "update")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "[info] Packages updated successfully")
	requireImportMapPackage(t, importMapPath, "pkg", "vendor/pkg@1.2.0/bundle.min.js")
	if _, err := os.Stat(filepath.Join(dir, "internal", "system", "assets", "vendor", "pkg@1.0.0")); !os.IsNotExist(err) {
		t.Fatalf("expected old package version to be removed, stat error: %v", err)
	}
	requireFileContent(t, bundlePath("1.2.0"), "/* bundle pkg@1.2.0 */")

	// Corrupt the cached bundle and ensure pristine restores it.
	if err := os.WriteFile(bundlePath("1.2.0"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	result = runTool(t, importmapBinary, dir, env, "pristine")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "[info] Packages downloaded successfully")
	requireFileContent(t, bundlePath("1.2.0"), "/* bundle pkg@1.2.0 */")

	result = runTool(t, importmapBinary, dir, env, "unpin", "pkg")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "[info] unpinning pkg")
	requireContains(t, result.stdout, "[info] Packages unpinned successfully")
	requireImportMapPackage(t, importMapPath, "pkg", "")
	if _, err := os.Stat(filepath.Join(dir, "internal", "system", "assets", "vendor", "pkg@1.2.0")); !os.IsNotExist(err) {
		t.Fatalf("expected unpinned package directory to be removed, stat error: %v", err)
	}

	result = runTool(t, importmapBinary, dir, env, "audit")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "[info] no packages to check for vulnerabilities.")
}

func TestImportMapToolUsage(t *testing.T) {
	dir := t.TempDir()

	result := runTool(t, importmapBinary, dir, nil)
	requireExit(t, result, 0)
	requireContains(t, result.combined(), "Usage: importmap [flags] <command> [arguments]")
	requireContains(t, result.combined(), "Available commands:")
	requireContains(t, result.combined(), "Available flags:")
	requireContains(t, result.combined(), "importmap.folder")

	result = runTool(t, importmapBinary, dir, nil, "unknown_command")
	requireExit(t, result, 0)
	requireContains(t, result.stdout, "[warn] unknown command")
}

func requireImportMapPackage(t *testing.T, path, pkg, want string) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read importmap: %v", err)
	}

	var parsed struct {
		Imports map[string]string `json:"imports"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("parse importmap %s: %v", data, err)
	}

	got, ok := parsed.Imports[pkg]
	if want == "" {
		if ok {
			t.Fatalf("expected package %q to be unpinned, got %q", pkg, got)
		}
		return
	}
	if !ok || got != want {
		t.Fatalf("importmap package %q = %q (present=%v), want %q; full map: %s", pkg, got, ok, want, data)
	}
}

func requireFileContent(t *testing.T, path, want string) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(data) != want {
		t.Fatalf("%s content = %q, want %q", path, data, want)
	}
}
