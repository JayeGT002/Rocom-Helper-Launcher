package helperpanel

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/JayeGT002/Rocom-Helper-Launcher/assets"
	"github.com/egoist/mygo"
)

const s5OverlayScheme = "rocom-s5"

var registerS5Overlay = sync.OnceFunc(func() {
	files := mygo.FileServer(assets.HelperIcons)
	_ = mygo.Protocol.HandleFunc(s5OverlayScheme, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, s5OverlayPage())
			return
		}
		files.ServeHTTP(w, r)
	})
})

type s5IconFrame struct {
	File   string `json:"file"`
	Label  string `json:"label"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type s5IconAtlas struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

var s5OverlayPage = sync.OnceValue(func() string {
	const prefix = "helper-icons/"
	type medalGroup struct {
		Icons []struct {
			ID int `json:"id"`
			s5IconFrame
		} `json:"icons"`
	}
	var manifest struct {
		Files  map[string]s5IconAtlas `json:"files"`
		Gender []struct {
			Label string `json:"label"`
			File  string `json:"file"`
		} `json:"gender"`
		Types      map[string]s5IconFrame `json:"types"`
		Bloodlines map[string]s5IconFrame `json:"bloodlines"`
		Traits     map[string]s5IconFrame `json:"specialTraits"`
		Medals     struct {
			Weight medalGroup `json:"weight"`
			Voice  medalGroup `json:"voice"`
		} `json:"medals"`
	}
	data, _ := assets.HelperIcons.ReadFile(prefix + "manifest.json")
	if json.Unmarshal(data, &manifest) != nil {
		return strings.Replace(s5OverlayHTML, "{{S5_ICONS}}", "{}", 1)
	}
	icons := struct {
		Gender map[string]string      `json:"gender"`
		Frames map[string]s5IconFrame `json:"frames"`
		Atlas  map[string]s5IconAtlas `json:"atlas"`
	}{make(map[string]string), make(map[string]s5IconFrame), make(map[string]s5IconAtlas)}
	for _, gender := range manifest.Gender {
		icons.Gender[gender.Label] = "/" + prefix + gender.File
	}
	for id, frame := range manifest.Types {
		icons.Frames["type-"+id] = frame
	}
	for id, frame := range manifest.Bloodlines {
		icons.Frames["blood-"+id] = frame
	}
	icons.Frames["shiny"] = manifest.Traits["shiny"]
	for _, medal := range append(manifest.Medals.Weight.Icons, manifest.Medals.Voice.Icons...) {
		icons.Frames[strconv.Itoa(medal.ID)] = medal.s5IconFrame
	}
	for _, frame := range icons.Frames {
		atlas, ok := manifest.Files[frame.File]
		if !ok || icons.Atlas[frame.File].URL != "" {
			continue
		}
		atlas.URL = "/" + prefix + frame.File
		icons.Atlas[frame.File] = atlas
	}
	payload, _ := json.Marshal(icons)
	return strings.Replace(s5OverlayHTML, "{{S5_ICONS}}", string(payload), 1)
})
