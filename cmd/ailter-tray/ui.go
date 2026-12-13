package main

import (
	"context"
	"log"
	"os"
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

	if opts.Start && !opts.StatusOff {
		if _, err := client.Fetch(ctx); err != nil {
			log.Printf("proxy does not answer (%v), launching it", err)
			if err := launch(ctx, opts); err != nil {
				log.Printf("launch: %v", err)
			}
		}
	}

	go func() { // closing the context (Ctrl+C) quits the tray
		<-ctx.Done()
		systray.Quit()
	}()
	systray.Run(func() { onReady(ctx, cancel, opts, client) }, cancel)
}

// launchPlan is how this tray starts AIlter: the background service if there
// is one, else the binary.
func launchPlan(opts tray.Options) []tray.Step {
	return tray.LaunchPlan(platform.Current(), os.Getuid(), opts.Ailter, opts.Config)
}

// launch starts AIlter by the first way of the plan that works.
func launch(ctx context.Context, opts tray.Options) error {
	step, err := tray.RunPlan(ctx, tray.ExecRunner{}, launchPlan(opts))
	if err != nil {
		return err
	}
	log.Printf("launched: %s", step)
	return nil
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
	systray.SetTooltip(vocab.ProductName)

	header := systray.AddMenuItem(vocab.ProductName, "")
	header.Disable()
	cfgItems := make([]*systray.MenuItem, tray.MaxConfigLines)
	for i := range cfgItems {
		cfgItems[i] = systray.AddMenuItem("", "")
		cfgItems[i].Disable()
		cfgItems[i].Hide()
	}
	loadedItem := systray.AddMenuItem("", "")
	loadedItem.Disable()
	loadedItem.Hide()
	errItem := systray.AddMenuItem("", "")
	errItem.Disable()
	errItem.Hide()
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
	mLaunch := systray.AddMenuItem(tray.LaunchTitle, tray.LaunchTooltip)
	mLaunch.Hide()
	mStop := systray.AddMenuItem(tray.StopTitle, tray.StopTooltip)
	mStop.Hide()
	mQuit := systray.AddMenuItem("Quit tray", "Close this icon; the proxy keeps running")

	clicked := func(m *systray.MenuItem) <-chan struct{} {
		if m == nil {
			return nil // a nil channel never fires
		}
		return m.ClickedCh
	}
	canLaunch := len(launchPlan(opts)) > 0
	var (
		mu       sync.Mutex // the poller and the click handlers both redraw the menu
		cur      tray.State
		note     string // result of the last reload, stop or launch, shown for noteTTL
		noteGen  int
		lastIcon icons.Kind // "" until the first icon is set
	)
	render := func() { // the caller holds mu
		s := cur
		s.Note = note
		m := tray.BuildMenu(s, canLaunch)
		header.SetTitle(m.Header)
		for i, it := range cfgItems {
			if i < len(m.Configs) {
				it.SetTitle(m.Configs[i])
				it.Show()
			} else {
				it.Hide()
			}
		}
		for _, l := range []struct {
			it   *systray.MenuItem
			text string
		}{{loadedItem, m.Loaded}, {errItem, m.LastError}} {
			if l.text != "" {
				l.it.SetTitle(l.text)
				l.it.Show()
			} else {
				l.it.Hide()
			}
		}
		if m.ShowLaunch {
			mLaunch.Show()
		} else {
			mLaunch.Hide()
		}
		if m.ShowStop {
			mStop.Show()
		} else {
			mStop.Hide()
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
	setNote := func(text string) {
		mu.Lock()
		defer mu.Unlock()
		note = text
		noteGen++
		gen := noteGen
		render()
		if text == "" {
			return
		}
		time.AfterFunc(noteTTL, func() {
			mu.Lock()
			defer mu.Unlock()
			if gen == noteGen {
				note = ""
				render()
			}
		})
	}
	reload := func() {
		res, err := client.Reload(ctx)
		if err != nil {
			log.Printf("reload: %v", err)
		}
		setNote(tray.ReloadNote(res, err))
	}
	stopProxy := func() {
		err := client.Shutdown(ctx)
		if err != nil {
			log.Printf("stop: %v", err)
		}
		setNote(tray.StopNote(err))
	}
	launchProxy := func() {
		err := launch(ctx, opts)
		if err != nil {
			log.Printf("launch: %v", err)
		}
		setNote(tray.LaunchNote(err))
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
			case <-mLaunch.ClickedCh:
				go launchProxy()
			case <-mStop.ClickedCh:
				go stopProxy()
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
