package macos

import (
	"errors"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

const fontAlreadyRegistered = 105

// AddFont makes a font available to this process. It can be called before the
// first window opens.
func (a *App) AddFont(data []byte) error {
	if err := addFont(data); err != nil {
		return err
	}
	if a.text != nil {
		a.text.forgetFonts()
	}
	return nil
}

func addFont(data []byte) error {
	if err := loadCoreText(); err != nil {
		return err
	}
	if len(data) == 0 {
		return errors.New("the font has no data")
	}
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	copied := class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(&data[0]), uint(len(data)))
	provider := cgDataProviderCreate(copied)
	if provider == 0 {
		return errors.New("Core Graphics could not read the font")
	}
	defer cfRelease(provider)
	font := cgFontCreate(provider)
	if font == 0 {
		return errors.New("the data is not a font")
	}
	defer cfRelease(font)
	var nsErr objc.ID
	if ctFontManagerRegister(font, &nsErr) {
		return nil
	}
	if nsErr == 0 {
		return errors.New("Core Text could not register the font")
	}
	defer cfRelease(nsErr)
	if objc.Send[int](nsErr, sel("code")) == fontAlreadyRegistered {
		return nil
	}
	return errors.New(errorText(nsErr))
}

// forgetFonts looks fonts up again when they are used next. Their FontIDs stay
// valid.
func (t *TextSystem) forgetFonts() {
	for _, font := range t.requested {
		font.native.Send(sel("release"))
		cfRelease(font.paragraph)
	}
	clear(t.requested)
}
