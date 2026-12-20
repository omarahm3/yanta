package system

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func TestPickImageMIMEs(t *testing.T) {
	tests := []struct {
		name    string
		offered []string
		want    []string
	}{
		{
			name:    "empty clipboard",
			offered: nil,
			want:    nil,
		},
		{
			name:    "no image types",
			offered: []string{"text/plain", "text/html"},
			want:    nil,
		},
		{
			name:    "preferred type ordering wins over offered ordering",
			offered: []string{"image/webp", "image/png", "text/html"},
			want:    []string{"image/png", "image/webp"},
		},
		{
			name:    "nonstandard image types appended after preferred",
			offered: []string{"image/jpg", "image/png", "image/bmp"},
			want:    []string{"image/png", "image/jpg", "image/bmp"},
		},
		{
			name:    "only nonstandard image type still reads",
			offered: []string{"text/plain", "image/bmp"},
			want:    []string{"image/bmp"},
		},
		{
			name:    "duplicates collapse",
			offered: []string{"image/png", "image/png", "image/jpeg"},
			want:    []string{"image/png", "image/jpeg"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pickImageMIMEs(tt.offered)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("pickImageMIMEs(%v) = %v, want %v", tt.offered, got, tt.want)
			}
		})
	}
}

func shTool(listScript string, readScript func(mime string) string) *clipboardTool {
	return &clipboardTool{
		tool:     "sh",
		listArgs: []string{"-c", listScript},
		readArgs: func(mime string) []string { return []string{"-c", readScript(mime)} },
	}
}

func TestReadClipboardImage_ToolBehaviour(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}

	t.Run("text-only listing performs no image reads", func(t *testing.T) {
		marker := filepath.Join(t.TempDir(), "read")
		tool := shTool("echo text/plain", func(string) string { return "touch " + marker })

		got, err := readClipboardImage(context.Background(), tool)
		if err != nil || got != "" {
			t.Fatalf("readClipboardImage = %q, %v; want empty, nil", got, err)
		}
		if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
			t.Fatalf("expected no read process, marker stat err = %v", statErr)
		}
	})

	t.Run("infinite producer is killed with too-large error", func(t *testing.T) {
		tool := shTool("true", func(string) string { return "cat /dev/zero" })
		done := make(chan error, 1)
		go func() {
			_, err := readClipboardBounded(context.Background(), tool, "image/png")
			done <- err
		}()
		select {
		case err := <-done:
			if !errors.Is(err, errClipboardImageTooLarge) {
				t.Fatalf("err = %v; want errClipboardImageTooLarge", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("readClipboardBounded did not return; producer not killed")
		}
	})

	t.Run("oversize image is surfaced to the caller", func(t *testing.T) {
		tool := shTool("echo image/png", func(string) string {
			return fmt.Sprintf("head -c %d /dev/zero", int64(maxClipboardImageBytes)+1)
		})

		_, err := readClipboardImage(context.Background(), tool)
		if !errors.Is(err, errClipboardImageTooLarge) {
			t.Fatalf("err = %v; want errClipboardImageTooLarge", err)
		}
	})
}
