package asset

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"yanta/internal/vault"
)

// writeMu serialises the dedup check and the rename so concurrent writers of
// the same hash never race onto one destination: Windows refuses to rename over
// a file another handle holds open.
// ponytail: global lock, switch to per-path locks if asset write throughput matters.
var writeMu sync.Mutex

type VaultProvider interface {
	AssetsPath(projectAlias string) string
	EnsureProjectDir(projectAlias string) error
}

func WriteAsset(v VaultProvider, projectAlias string, data []byte, ext string) (*AssetInfo, error) {
	if v == nil {
		return nil, fmt.Errorf("vault cannot be nil")
	}

	if len(data) == 0 {
		return nil, fmt.Errorf("data cannot be empty")
	}

	ext = NormalizeExtension(ext)

	if err := ValidateExtension(ext); err != nil {
		return nil, fmt.Errorf("invalid extension: %w", err)
	}

	hash := ComputeHash(data)

	mime := DetectMIME(ext)

	if err := v.EnsureProjectDir(projectAlias); err != nil {
		return nil, fmt.Errorf("ensuring project directory: %w", err)
	}

	assetsDir := v.AssetsPath(projectAlias)
	filename := hash + ext
	filePath := filepath.Join(assetsDir, filename)

	writeMu.Lock()
	defer writeMu.Unlock()

	// Content-addressed dedup: an existing file with the same hash already holds
	// identical bytes — UNLESS a previous write was torn (crash/ENOSPC mid-write).
	// Verify the on-disk content still hashes to `hash`; if not, treat it as
	// absent and rewrite, so a corrupt file self-heals instead of poisoning every
	// future read (ReadAsset's hash check would otherwise fail forever).
	alreadyExists := false
	if existing, err := os.ReadFile(filePath); err == nil {
		if ComputeHash(existing) == hash {
			alreadyExists = true
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("checking existing asset: %w", err)
	}

	if !alreadyExists {
		if err := vault.WriteFileAtomic(filePath, data, 0o600); err != nil {
			return nil, fmt.Errorf("writing asset file: %w", err)
		}
	}

	return &AssetInfo{
		Hash:         hash,
		Ext:          ext,
		Bytes:        int64(len(data)),
		MIME:         mime,
		AlreadyExist: alreadyExists,
	}, nil
}

func ReadAsset(vault VaultProvider, projectAlias, hash, ext string) ([]byte, error) {
	if vault == nil {
		return nil, fmt.Errorf("vault cannot be nil")
	}

	if err := ValidateHash(hash); err != nil {
		return nil, fmt.Errorf("invalid hash: %w", err)
	}

	ext = NormalizeExtension(ext)

	if err := ValidateExtension(ext); err != nil {
		return nil, fmt.Errorf("invalid extension: %w", err)
	}

	assetsDir := vault.AssetsPath(projectAlias)
	filename := hash + ext
	filePath := filepath.Join(assetsDir, filename)

	data, err := os.ReadFile(filePath)
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("asset not found: %s%s", hash, ext)
	}
	if err != nil {
		return nil, fmt.Errorf("reading asset file: %w", err)
	}

	actualHash := ComputeHash(data)
	if actualHash != hash {
		return nil, fmt.Errorf("hash mismatch: expected %s, got %s", hash, actualHash)
	}

	return data, nil
}

func DeleteAsset(vault VaultProvider, projectAlias, hash, ext string) error {
	if vault == nil {
		return fmt.Errorf("vault cannot be nil")
	}

	if err := ValidateHash(hash); err != nil {
		return fmt.Errorf("invalid hash: %w", err)
	}

	ext = NormalizeExtension(ext)

	if err := ValidateExtension(ext); err != nil {
		return fmt.Errorf("invalid extension: %w", err)
	}

	assetsDir := vault.AssetsPath(projectAlias)
	filename := hash + ext
	filePath := filepath.Join(assetsDir, filename)

	err := os.Remove(filePath)
	if os.IsNotExist(err) {
		return fmt.Errorf("asset not found: %s%s", hash, ext)
	}
	if err != nil {
		return fmt.Errorf("deleting asset file: %w", err)
	}

	return nil
}

func AssetExists(vault VaultProvider, projectAlias, hash, ext string) (bool, error) {
	if vault == nil {
		return false, fmt.Errorf("vault cannot be nil")
	}

	if err := ValidateHash(hash); err != nil {
		return false, fmt.Errorf("invalid hash: %w", err)
	}

	ext = NormalizeExtension(ext)

	if err := ValidateExtension(ext); err != nil {
		return false, fmt.Errorf("invalid extension: %w", err)
	}

	assetsDir := vault.AssetsPath(projectAlias)
	filename := hash + ext
	filePath := filepath.Join(assetsDir, filename)

	_, err := os.Stat(filePath)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking asset existence: %w", err)
	}

	return true, nil
}

type DroppedFile struct {
	Name    string `json:"name"`
	MIME    string `json:"mime"`
	DataURL string `json:"dataURL"`
}

// ReadDroppedFile reads a file dropped from the OS onto the window, accepting
// only what Upload would store, so the webview never gets a general file reader.
func ReadDroppedFile(path string) (DroppedFile, error) {
	ext := NormalizeExtension(filepath.Ext(path))
	if !ImageExtensions[ext] {
		return DroppedFile{}, fmt.Errorf("unsupported file type: %q", ext)
	}
	info, err := os.Stat(path)
	if err != nil {
		return DroppedFile{}, fmt.Errorf("stat dropped file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return DroppedFile{}, fmt.Errorf("not a regular file")
	}
	if info.Size() == 0 {
		return DroppedFile{}, fmt.Errorf("file is empty")
	}
	if info.Size() > MaxAssetBytes {
		return DroppedFile{}, fmt.Errorf("file too large: max 10MB")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return DroppedFile{}, fmt.Errorf("reading dropped file: %w", err)
	}
	mime := DetectMIME(ext)
	return DroppedFile{Name: filepath.Base(path), MIME: mime, DataURL: EncodeDataURL(mime, data)}, nil
}
