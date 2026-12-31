package desktop

// useAlpha reports that windows cannot be transparent. The GPU API of SDL
// refuses such windows, and its Direct3D 12 swapchain ignores the alpha channel.
func useAlpha() (ok bool, reset func(), err error) { return false, func() {}, nil }
