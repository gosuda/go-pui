package desktop

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	_ "unsafe" // for go:linkname

	_ "github.com/Zyko0/go-sdl3/bin/binsdl"
	"github.com/Zyko0/go-sdl3/sdl"
	"golang.org/x/sys/unix"
)

// sdlLibrary is the compressed SDL library. Load of binsdl is not used because
// it catches SIGINT and SIGTERM without ending the program.
//
//go:linkname sdlLibrary github.com/Zyko0/go-sdl3/bin/binsdl.sdlBlob
var sdlLibrary []byte

// loadSDL loads the library from memory. It works once per process.
func loadSDL() error {
	r, err := gzip.NewReader(bytes.NewReader(sdlLibrary))
	if err != nil {
		return fmt.Errorf("decompress SDL: %w", err)
	}
	fd, err := unix.MemfdCreate("libSDL3.so", unix.MFD_CLOEXEC)
	if err != nil {
		return fmt.Errorf("create a file for SDL: %w", err)
	}
	file := os.NewFile(uintptr(fd), "libSDL3.so")
	defer file.Close() // the loaded library stays
	if _, err := io.Copy(file, r); err != nil {
		return fmt.Errorf("decompress SDL: %w", err)
	}
	path := fmt.Sprint("/proc/self/fd/", fd)
	if err := sdl.LoadLibrary(path); err != nil {
		return fmt.Errorf("load SDL: %w", err)
	}
	if err := filterX11Events(path); err != nil {
		return fmt.Errorf("load SDL: %w", err)
	}
	return nil
}
