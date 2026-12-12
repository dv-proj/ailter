package main

import (
	"context"
	"log"
	"runtime"

	"fyne.io/systray"

	"github.com/dv-proj/ailter/internal/tray"
	"github.com/dv-proj/ailter/internal/tray/icons"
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
	if err := tray.Launch(tray.OpenCommand(runtime.GOOS, path)); err != nil {
		log.Printf("open %s: %v", path, err)
	}
}

func onReady(ctx context.Context, cancel context.CancelFunc, opts tray.Options, client *tray.Client) {
	systray.SetIcon(icons.Data(icons.Stopped, runtime.GOOS))
	systray.SetTooltip("ailter")

	header := systray.AddMenuItem("ailter", "")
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
	mStart := systray.AddMenuItem("Start proxy", "Run ailter serve in the background")
	mStart.Hide()
	mQuit := systray.AddMenuItem("Quit tray", "Close this icon; the proxy keeps running")

	clicked := func(m *systray.MenuItem) <-chan struct{} {
		if m == nil {
			return nil // a nil channel never fires
		}
		return m.ClickedCh
	}
	go func() {
		for {
			select {
			case <-clicked(mLog):
				openFile(opts.Log)
			case <-clicked(mConfig):
				openFile(opts.Config)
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

	lastIcon := icons.Kind("")
	apply := func(s tray.State) {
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
		systray.SetTooltip(m.Tooltip)
		if k := iconKind(m.Icon); k != lastIcon {
			lastIcon = k
			systray.SetIcon(icons.Data(k, runtime.GOOS))
		}
	}
	if opts.StatusOff {
		apply(tray.State{Off: true})
		return
	}
	p := &tray.Poller{Fetcher: client, Interval: opts.Interval, OnChange: apply}
	go p.Run(ctx)
}

func iconKind(k tray.IconKind) icons.Kind {
	switch k {
	case tray.IconStopped:
		return icons.Stopped
	case tray.IconDryRun:
		return icons.DryRun
	}
	return icons.Running
}
