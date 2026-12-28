package tray

import (
	"sync"

	"fyne.io/systray"
)

// Callbacks wires tray menu actions back to the Wails application.
type Callbacks struct {
	OnShow       func()
	OnConnect    func()
	OnDisconnect func()
	OnReset      func()
	OnQuit       func()
}

// Controller manages the native system tray icon and dynamic menu labels.
type Controller struct {
	mu           sync.Mutex
	started      bool
	connected    bool
	mToggle      *systray.MenuItem
	callbacks    Callbacks
}

// New creates a tray Controller with the given callbacks.
func New(cb Callbacks) *Controller {
	return &Controller{callbacks: cb}
}

// Start registers the tray icon asynchronously so Wails retains the main event loop.
func (c *Controller) Start() {
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return
	}
	c.started = true
	c.mu.Unlock()

	go func() {
		systray.Register(c.onReady, func() {})
	}()
}

// Stop tears down the tray icon cleanly.
func (c *Controller) Stop() {
	c.mu.Lock()
	started := c.started
	c.started = false
	c.mu.Unlock()
	if started {
		systray.Quit()
	}
}

// UpdateState updates the tooltip and connect/disconnect label.
func (c *Controller) UpdateState(connected bool, tooltip string) {
	c.mu.Lock()
	c.connected = connected
	item := c.mToggle
	c.mu.Unlock()

	if item != nil {
		if connected {
			item.SetTitle("Bağlantıyı Kes")
		} else {
			item.SetTitle("Bağlan")
		}
	}
	if tooltip != "" {
		systray.SetTooltip(tooltip)
	}
}

func (c *Controller) onReady() {
	if len(iconBytes) > 0 {
		systray.SetIcon(iconBytes)
	}
	systray.SetTitle("Engel Aşıcı")
	systray.SetTooltip("Engel Aşıcı · Hazır")

	mShow := systray.AddMenuItem("Pencereyi Göster", "Ana pencereyi aç")
	mToggle := systray.AddMenuItem("Bağlan", "Bağlantıyı başlat veya durdur")
	mReset := systray.AddMenuItem("Ayarları Sıfırla", "Tüm ağ ayarlarını geri al")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Çıkış", "Uygulamadan çık")

	c.mu.Lock()
	c.mToggle = mToggle
	if c.connected {
		mToggle.SetTitle("Bağlantıyı Kes")
	}
	c.mu.Unlock()

	go func() {
		for {
			select {
			case <-mShow.ClickedCh:
				if c.callbacks.OnShow != nil {
					c.callbacks.OnShow()
				}
			case <-mToggle.ClickedCh:
				c.mu.Lock()
				isConn := c.connected
				c.mu.Unlock()
				if isConn {
					if c.callbacks.OnDisconnect != nil {
						c.callbacks.OnDisconnect()
					}
				} else {
					if c.callbacks.OnConnect != nil {
						c.callbacks.OnConnect()
					}
				}
			case <-mReset.ClickedCh:
				if c.callbacks.OnReset != nil {
					c.callbacks.OnReset()
				}
			case <-mQuit.ClickedCh:
				if c.callbacks.OnQuit != nil {
					c.callbacks.OnQuit()
				}
				return
			}
		}
	}()
}
