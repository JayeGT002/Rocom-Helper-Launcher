package helperpanel

import (
	"context"
	_ "embed"
	"fmt"
	"net/http"
	"time"

	"github.com/egoist/mygo"
)

const helperPanelURL = "http://localhost:4939/"

//go:embed enhancements.js
var enhancementsScript string

//go:embed s5-catalog.js
var s5CatalogScript string

//go:embed s5-map-boxes.js
var s5MapBoxesScript string

// Panel manages the Helper window. Its window is accessed on the UI thread.
type Panel struct {
	window *mygo.Window
}

var panelClient = &http.Client{
	Timeout: 2 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func checkHelperPanel(ctx context.Context, address string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "RocomHelper-Launcher/1.0")
	resp, err := panelClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %s", resp.Status)
	}
	return nil
}

// Open opens or focuses the web panel served by Rocom Helper.
func (p *Panel) Open(ctx context.Context) error {
	if err := checkHelperPanel(ctx, helperPanelURL); err != nil {
		return fmt.Errorf("无法连接 localhost:4939。请先启动 Rocom Helper 并启用网页面板（%w）", err)
	}

	mygo.RunOnMain(func() {
		if ctx.Err() != nil {
			return
		}
		if panel := p.window; panel != nil {
			if panel.IsMinimized() {
				panel.Restore()
			}
			panel.Focus()
			return
		}
		panel := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Rocom Helper 面板",
			URL:       helperPanelURL,
			Width:     1160,
			Height:    760,
			MinWidth:  740,
			MinHeight: 520,
			Page: mygo.PageOptions{
				Untrusted:     true,
				Session:       mygo.NewSession("helper-panel"),
				PreloadScript: enhancementsScript + "\n" + s5CatalogScript + "\n" + s5MapBoxesScript + "\n" + s5FeedScript,
			},
		})
		p.window = panel
		reminder := newS5Reminder(panel)
		panel.OnClosed(func() {
			p.window = nil
			reminder.close()
		})
		panel.Page().OnPageTitleUpdated(func(event *mygo.TitleEvent) { event.PreventDefault() })
	})
	return ctx.Err()
}
