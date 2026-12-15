//go:build !js && (!windows || !space_update_retest)

package main

import (
	"net/http"

	"github.com/himasifunej/himasif-space/internal/update"
)

func updateSource(_ *http.Client) desktopUpdateSource {
	return desktopUpdateSource{feedURL: update.FeedURL, keys: updateKeys}
}
