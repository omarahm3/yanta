package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"yanta/internal/asset"
	"yanta/internal/testenv"
	"yanta/internal/vault"
)

func TestBuildSingleInstanceID(t *testing.T) {
	tempDir := t.TempDir()
	testenv.SetTestHome(t, tempDir)

	t.Run("stable for same root", func(t *testing.T) {
		appRoot := filepath.Join(tempDir, "isolated-home")
		testenv.SetTestAppHome(t, appRoot)

		id1 := buildSingleInstanceID()
		id2 := buildSingleInstanceID()
		assert.Equal(t, id1, id2)
		assert.Contains(t, id1, "com.yanta.app.")
	})

	t.Run("different roots produce different IDs", func(t *testing.T) {
		testenv.SetTestAppHome(t, filepath.Join(tempDir, "home-a"))
		idA := buildSingleInstanceID()

		testenv.SetTestAppHome(t, filepath.Join(tempDir, "home-b"))
		idB := buildSingleInstanceID()

		assert.NotEqual(t, idA, idB)
	})

	t.Run("every element is a valid D-Bus name element", func(t *testing.T) {
		element := regexp.MustCompile(`^[A-Za-z_-][A-Za-z0-9_-]*$`)
		for i := range 64 {
			testenv.SetTestAppHome(t, filepath.Join(tempDir, fmt.Sprintf("root-%d", i)))
			id := buildSingleInstanceID()
			for _, part := range strings.Split(id, ".") {
				assert.Regexp(t, element, part, "id %q", id)
			}
		}
	})
}

func TestCreateCustomAssetHandlerResolvesServiceAtRequestTime(t *testing.T) {
	var service *asset.Service
	calls := 0
	middleware := createCustomAssetHandler("abc", func() *asset.Service {
		calls++
		return service
	})

	nextHit := false
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextHit = true
	}))
	assert.Equal(t, 0, calls)

	service = &asset.Service{}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/upload", nil))
	assert.Equal(t, 1, calls)
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/index.html", nil))
	assert.True(t, nextHit)
	assert.Equal(t, 1, calls)
}

func TestCustomAssetHandlerServesProfileScript(t *testing.T) {
	handler := createCustomAssetHandler("0123456789abcdef", func() *asset.Service { return nil })(http.NotFoundHandler())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/profile.js", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "text/javascript", rec.Header().Get("Content-Type"))
	assert.Equal(t, "window.__YANTA_PROFILE__=\"0123456789abcdef\";\n", rec.Body.String())
}

func TestWriteStartupErrorReturnsLogPath(t *testing.T) {
	root := t.TempDir()
	testenv.SetTestAppHome(t, root)

	path := writeStartupError("boom")

	assert.Equal(t, filepath.Join(root, "startup-error.log"), path)
	data, err := os.ReadFile(path)
	assert.NoError(t, err)
	assert.Contains(t, string(data), "boom")
}

func TestCustomAssetHandler(t *testing.T) {
	testenv.SetTestAppHome(t, t.TempDir())
	v, err := vault.New(vault.Config{})
	require.NoError(t, err)

	pngData := []byte("\x89PNG\r\n\x1a\nfake-png-body")
	svgInfo, err := asset.WriteAsset(v, "@proj", []byte(`<svg><script>alert(1)</script></svg>`), ".svg")
	require.NoError(t, err)
	pngInfo, err := asset.WriteAsset(v, "@proj", pngData, ".png")
	require.NoError(t, err)

	service := asset.NewService(asset.ServiceConfig{Vault: v})
	handler := createCustomAssetHandler("abc", func() *asset.Service { return service })(http.NotFoundHandler())

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	assert.Equal(t, http.StatusNotFound, get("/assets/@proj/"+svgInfo.Hash+".svg").Code)
	assert.Equal(t, http.StatusNotFound, get("/assets/@P!x/"+pngInfo.Hash+".png").Code)
	missing := get("/assets/@proj/" + strings.Repeat("a", 64) + ".png")
	assert.Equal(t, http.StatusNotFound, missing.Code)
	assert.Empty(t, missing.Header().Get("Cache-Control"))

	rec := get("/assets/@proj/" + pngInfo.Hash + ".png")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "image/png", rec.Header().Get("Content-Type"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Contains(t, rec.Header().Get("Content-Security-Policy"), "sandbox")
	assert.Equal(t, "public, max-age=31536000, immutable", rec.Header().Get("Cache-Control"))
	assert.Equal(t, pngData, rec.Body.Bytes())
}
