package desktop

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	_ "unsafe" // for go:linkname

	_ "github.com/Zyko0/go-sdl3/bin/binsdl"
	"github.com/Zyko0/go-sdl3/sdl"
)

// sdlLibrary is the compressed SDL library. Load of binsdl is not used because
// it catches signals and ends the program on errors.
//
//go:linkname sdlLibrary github.com/Zyko0/go-sdl3/bin/binsdl.sdlBlob
var sdlLibrary []byte

// loadSDL loads the library from the user's cache directory, as Windows only
// loads libraries from files. It works once per process.
func loadSDL() error {
	r, err := gzip.NewReader(bytes.NewReader(sdlLibrary))
	if err != nil {
		return fmt.Errorf("decompress SDL: %w", err)
	}
	library, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("decompress SDL: %w", err)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return fmt.Errorf("find a directory for SDL: %w", err)
	}
	path, err := storeLibrary(filepath.Join(cache, "go-pui"), library)
	if err != nil {
		return fmt.Errorf("store SDL: %w", err)
	}
	if err := sdl.LoadLibrary(path); err != nil {
		return fmt.Errorf("load SDL: %w", err)
	}
	return nil
}

// storeLibrary returns the path of a file in dir with this content. The name
// depends on the content, so programs with other versions do not disturb it.
func storeLibrary(dir string, library []byte) (string, error) {
	path := filepath.Join(dir, fmt.Sprintf("SDL3-%x.dll", sha256.Sum256(library)))
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, library) {
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(dir, "SDL3-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name()) // fails after the rename
	_, err = file.Write(library)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		// Another program may have stored and loaded it in the meantime.
		if old, readErr := os.ReadFile(path); readErr != nil || !bytes.Equal(old, library) {
			return "", err
		}
	}
	return path, nil
}
