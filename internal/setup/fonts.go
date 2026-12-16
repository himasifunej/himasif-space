package setup

import (
	"errors"
	"io/fs"

	"github.com/egoist/mygo/ui"

	"github.com/himasifunej/himasif-space/internal/appui/assets/fonts"
)

// RegisterFonts adds the IBM Plex faces the view names (FontSans,
// FontMono) to the system's text engine; without them text keeps the
// system's font. Call it once, before the window.
func RegisterFonts() error {
	names, err := fs.Glob(fonts.TTF, "*.ttf")
	if err != nil {
		return err
	}
	var errs []error
	for _, name := range names {
		data, err := fonts.TTF.ReadFile(name)
		if err == nil {
			err = ui.RegisterFont(data, "")
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
