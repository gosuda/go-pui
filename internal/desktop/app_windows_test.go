package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	getDC    = user32.NewProc("GetDC")
	freeDC   = user32.NewProc("ReleaseDC")
	getPixel = gdi32.NewProc("GetPixel")
)

func threadID() int { return int(windows.GetCurrentThreadId()) }

// interrupted is only needed on Linux, whose signals SDL could catch.
func interrupted(*os.ProcessState) bool { return false }

// screenPixel returns the color that the screen shows in the middle of w.
func screenPixel(w *Window) (string, error) {
	x, y, err := w.native.Position()
	if err != nil {
		return "", err
	}
	width, height, err := w.native.Size()
	if err != nil {
		return "", err
	}
	dc, _, _ := getDC.Call(0)
	if dc == 0 {
		return "", errors.New("GetDC failed")
	}
	defer freeDC.Call(0, dc)
	c, _, _ := getPixel.Call(dc, uintptr(x+width/2), uintptr(y+height/2))
	return fmt.Sprint(c&0xff, c>>8&0xff, c>>16&0xff), nil
}

func init() {
	scenarios["the window changes its size and state"] = func() error { return stateScenario(nativeStateSteps) }
}

func TestStoreLibrary(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	first, err := storeLibrary(dir, []byte("one"))
	if err != nil {
		t.Fatal(err)
	}
	if again, err := storeLibrary(dir, []byte("one")); again != first || err != nil {
		t.Errorf("stored at %q, then %q (%v)", first, again, err)
	}
	if other, err := storeLibrary(dir, []byte("two")); other == first || err != nil {
		t.Errorf("other content is stored at %q (%v)", other, err)
	}
	if err := os.WriteFile(first, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := storeLibrary(dir, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(first); !bytes.Equal(got, []byte("one")) || err != nil {
		t.Errorf("a damaged file became %q (%v)", got, err)
	}
	if files, err := os.ReadDir(dir); len(files) != 2 || err != nil {
		t.Errorf("%d files are left, want 2 (%v)", len(files), err)
	}
}
