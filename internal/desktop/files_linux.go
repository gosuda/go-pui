package desktop

// DragFiles reports false, as SDL cannot drag files to other apps.
func (w *Window) DragFiles([]string) bool { return false }
