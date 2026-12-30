package platform

import "errors"

// ErrWindowClosed is the error of a dialog whose window is gone.
var ErrWindowClosed = errors.New("the window is closed")

// FileDialog describes a dialog that asks for files.
type FileDialog struct {
	Save     bool // ask for one path to write to, instead of existing files
	Folders  bool // ask for folders instead of files
	Multiple bool // allow several files or folders

	Directory string // absolute path of the folder to start in, or empty
	Name      string // suggested file name to save
}
