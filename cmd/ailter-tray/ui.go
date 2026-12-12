package main

import (
	"context"
	"log"
	"sync"
	"time"

	"fyne.io/systray"

	"github.com/dv-proj/ailter/internal/platform"
	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/tray/icons"
	"github.com/dv-proj/ailter/internal/vocab"
)

// runUI shows the tray icon and blocks until the tray is quit.
func runUI(ctx context.Context, opts tray.Options) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	client := &tray.Client{Base: opts.Status}

	if opts.Start && opts.Ailter != "" && !opts.StatusOff {
		if _, err := client.Fetch(ctx); err != nil {
			log.Printf("proxy does not answer (%v), starting it", err)
			startProxy(opts)
		}
	}

	go func() { // closing the context (Ctrl+C) quits the tray
		<-ctx.Done()
		systray.Quit()
	}()
	systray.Run(func() { onReady(ctx, cancel, opts, client) }, cancel)
}

func startProxy(opts tray.Options) {
	if opts.Ailter == "" {
		return
	}
	if err := tray.Launch(tray.StartCommand(opts.Ailter, opts.Config)); err != nil {
		log.Printf("start proxy: %v", err)
		return
	}
	log.Printf("started %s", opts.Ailter)
}

func openFile(path string) {
	if err := tray.Launch(tray.OpenCommand(platform.Current(), path)); err != nil {
		log.Printf("open %s: %v", path, err)
	}
}

// noteTTL is how long the result of a reload stays in the header and tooltip.
const noteTTL = 15 * time.Second

func onReady(ctx context.Context, cancel context.CancelFunc, opts tray.Options, client *tray.Client) {
	systray.SetIcon(icons.Data(icons.Stopped, platform.Current()))
	systray.SetTooltip(string(vocab.Ailter))

	header := systray.AddMenuItem(string(vocab.Ailter), "")
	header.Disable()
	cfgItems := make([]*systray.MenuItem, tray.MaxConfigLines)
	for i := range cfgItems {
		cfgItems[i] = systray.AddMenuItem("", "")
		cfgItems[i].Disable()
		cfgItems[i].Hide()
	}
	systray.AddSeparator()
	var mLog, mConfig *systray.MenuItem
	if opts.Log != "" {
		mLog = systray.AddMenuItem("Open log", opts.Log)
	}
	if opts.Config != "" {
		mConfig = systray.AddMenuItem("Open config", opts.Config)
	}
	mReload := systray.AddMenuItem("Reload config", "Apply the config file to the running proxy")
	mReload.Hide()
	mStart := systray.AddMenuItem("Start proxy", "Run ailter serve in the background")
	mStart.Hide()
	mQuit := systray.AddMenuItem("Quit tray", "Close this icon; the proxy keeps running")

	clicked := func(m *systray.MenuItem) <-chan struct{} {
		if m == nil {
			return nil // a nil channel never fires
		}
		return m.ClickedCh
	}
	var (
		mu       sync.Mutex // the poller and the click handlers both redraw the menu
		cur      tray.State
		note     string // result of the last reload, shown for noteTTL
		noteGen  int
		lastIcon icons.Kind // "" until the first icon is set
	)
	render := func() { // the caller holds mu
		s := cur
		s.Note = note
		m := tray.BuildMenu(s, opts.Ailter != "")
		header.SetTitle(m.Header)
		for i, it := range cfgItems {
			if i < len(m.Configs) {
				it.SetTitle(m.Configs[i])
				it.Show()
			} else {
				it.Hide()
			}
		}
		if m.ShowStart {
			mStart.Show()
		} else {
			mStart.Hide()
		}
		if m.ShowReload {
			mReload.Show()
		} else {
			mReload.Hide()
		}
		systray.SetTooltip(m.Tooltip)
		if m.Icon != lastIcon {
			lastIcon = m.Icon
			systray.SetIcon(icons.Data(m.Icon, platform.Current()))
		}
	}
	apply := func(s tray.State) {
		mu.Lock()
		defer mu.Unlock()
		cur = s
		render()
	}
	reload := func() {
		res, err := client.Reload(ctx)
		if err != nil {
			log.Printf("reload: %v", err)
		}
		mu.Lock()
		defer mu.Unlock()
		note = tray.ReloadNote(res, err)
		noteGen++
		gen := noteGen
		render()
		time.AfterFunc(noteTTL, func() {
			mu.Lock()
			defer mu.Unlock()
			if gen == noteGen {
				note = ""
				render()
			}
		})
	}
	go func() {
		for {
			select {
			case <-clicked(mLog):
				openFile(opts.Log)
			case <-clicked(mConfig):
				openFile(opts.Config)
			case <-mReload.ClickedCh:
				go reload()
			case <-mStart.ClickedCh:
				startProxy(opts)
			case <-mQuit.ClickedCh:
				cancel()
				return
			case <-ctx.Done():
				return
			}
		}
	}()

	if opts.StatusOff {
		apply(tray.State{Off: true})
		return
	}
	p := &tray.Poller{Fetcher: client, Interval: opts.Interval, OnChange: apply}
	go p.Run(ctx)
}
