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

	"yanta/internal/asset"
	"yanta/internal/testenv"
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
	middleware := createCustomAssetHandler(func() *asset.Service {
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

func TestWriteStartupErrorReturnsLogPath(t *testing.T) {
	root := t.TempDir()
	testenv.SetTestAppHome(t, root)

	path := writeStartupError("boom")

	assert.Equal(t, filepath.Join(root, "startup-error.log"), path)
	data, err := os.ReadFile(path)
	assert.NoError(t, err)
	assert.Contains(t, string(data), "boom")
}
