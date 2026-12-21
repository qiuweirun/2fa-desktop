package main

import (
	"log"
	"time"

	"github.com/qiuweirun/2fa-desktop/internal/core"
	"github.com/qiuweirun/2fa-desktop/internal/service"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// event names shared with the frontend.
const (
	eventTick       = "vault:tick"
	eventLocked     = "vault:locked"
	eventUnlocked   = "vault:unlocked"
	eventFocusPanel = "ui:focus-panel"
)

// windowTitle is what the user sees in the title bar, on the task bar and
// in the notification area.
const windowTitle = "2FA Desktop"

// appContext holds the pieces the application wires together.
type appContext struct {
	app        *application.App
	vault      *core.Vault
	entries    *service.EntryService
	vaultSvc   *service.VaultService
	codeSvc    *service.CodeService
	exports    *service.ExportService
	mainWindow *application.WebviewWindow
	tray       *application.SystemTray
	// quitting tells the window close handler that the application is
	// exiting on purpose, so the window may close for real.
	quitting bool
}

// setup builds the application: the vault, the services and the windows.
func setup() *appContext {
	ctx := &appContext{}

	// The shell needs to know which program the windows belong to before
	// any of them exist, otherwise the title bar keeps a generic icon.
	setAppUserModelID(appUserModelID)

	store, err := openStore()
	if err != nil {
		log.Fatalf("open the vault: %v", err)
	}
	ctx.vault = core.NewVault(core.VaultOptions{
		Store:       store,
		Keyring:     systemKeyring(),
		SessionTTL:  7 * 24 * time.Hour,
		IdleTimeout: 10 * time.Minute,
	})
	ctx.vaultSvc = service.NewVaultService(ctx.vault)
	ctx.entries = service.NewEntryService(ctx.vault)
	ctx.exports = service.NewExportService(ctx.vault)

	ctx.app = application.New(application.Options{
		Name:        "2fa-desktop",
		Description: "A local-first desktop two-factor authentication app",
		// The icon for the window and the task bar. The executable itself
		// carries the same image as a resource, which Windows prefers when
		// it is there.
		Icon: appIcon(),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Services: []application.Service{
			application.NewService(ctx.vaultSvc),
			application.NewService(ctx.entries),
			application.NewService(service.NewBackupService(ctx.vault)),
			application.NewService(ctx.exports),
			application.NewService(ctx),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.qiuweirun.2fa-desktop",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				ctx.showMain()
			},
		},
	})

	// The clipboard needs the application, and the code service needs the
	// clipboard, so it is created once the application exists.
	ctx.codeSvc = service.NewCodeService(ctx.vault, &appClipboard{app: ctx.app})
	ctx.app.RegisterService(application.NewService(ctx.codeSvc))

	ctx.mainWindow = ctx.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            windowTitle,
		Width:            480,
		Height:           640,
		MinWidth:         380,
		MinHeight:        420,
		BackgroundColour: application.NewRGB(250, 250, 252),
		URL:              "/",
	})

	// Closing the window hides it to the tray; quitting happens from the
	// tray menu.
	//
	// This has to be a hook and not a listener. The listeners of an
	// event run side by side, and the framework registers its own
	// listener for this event, which closes the window for real. It is
	// registered first, so it often wins the race and the cancellation
	// comes too late: measured on Windows, seven clicks out of ten closed
	// the window instead of hiding it. A hook runs before the listeners,
	// and a cancelled event reaches none of them.
	ctx.mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if ctx.quitting {
			return
		}
		e.Cancel()
		ctx.mainWindow.Hide()
	})

	ctx.setupTray()
	ctx.setupShortcuts()
	ctx.startTicker()

	// The window handle only exists once the application starts, so the
	// icon is applied from a goroutine that waits for it.
	applyWindowIcon(windowTitle, appIcon())

	return ctx
}

// appClipboard adapts the Wails clipboard to the service interface.
type appClipboard struct {
	app *application.App
}

func (c *appClipboard) SetText(text string) bool {
	return c.app.Clipboard.SetText(text)
}

func (c *appClipboard) Text() (string, bool) {
	return c.app.Clipboard.Text()
}

// setupTray creates the tray icon and its menu.
func (c *appContext) setupTray() {
	tray := c.app.SystemTray.New()
	tray.SetIcon(trayIcon())
	// The dark theme needs a light icon on the dark notification area.
	// It goes after the light one, because setting the light one again
	// would take the dark one with it.
	if dark := trayDarkIcon(); dark != nil {
		tray.SetDarkModeIcon(dark)
	}
	tray.SetTooltip(windowTitle)

	menu := application.NewMenu()
	menu.Add("Show").OnClick(func(*application.Context) {
		c.showMain()
	})
	menu.Add("Lock").OnClick(func(*application.Context) {
		c.lock()
	})
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) {
		c.quit()
	})
	tray.SetMenu(menu)

	tray.OnClick(func() {
		c.showMain()
	})

	c.tray = tray
}

// setupShortcuts registers the global hotkeys.
func (c *appContext) setupShortcuts() {
	// Ctrl+Shift+2 shows the quick pick panel.
	if err := c.app.GlobalShortcut.Register("Ctrl+Shift+2", func() {
		c.showPanel()
	}); err != nil {
		log.Printf("register the panel shortcut: %v", err)
	}
	// Ctrl+Shift+C copies the most recently used code.
	if err := c.app.GlobalShortcut.Register("Ctrl+Shift+C", func() {
		c.copyLatest()
	}); err != nil {
		log.Printf("register the copy shortcut: %v", err)
	}
}

// startTicker emits a tick every second so the frontend can refresh the
// remaining time and the codes.
func (c *appContext) startTicker() {
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if !c.vault.Unlocked() {
				continue
			}
			// Nothing is drawn while the window sits in the tray, so the
			// event is not sent. The queue of pending events is not
			// bounded, and a window that is not on the screen makes the
			// web view slow to answer.
			if !c.mainWindow.IsVisible() {
				continue
			}
			c.app.Event.Emit(eventTick)
		}
	}()
}

// showMain brings the main window to the front.
func (c *appContext) showMain() {
	if c.mainWindow == nil {
		return
	}
	c.mainWindow.Show()
	c.mainWindow.Focus()
}

// showPanel opens the quick pick panel. The frontend reacts to the event
// and decides what to show.
func (c *appContext) showPanel() {
	c.app.Event.Emit(eventFocusPanel)
	c.showMain()
}

// lock closes the vault and tells the frontend to hide every code.
func (c *appContext) lock() {
	c.vault.Lock()
	c.codeSvc.ClearClipboard()
	c.app.Event.Emit(eventLocked)
}

// copyLatest copies the code of the first account.
func (c *appContext) copyLatest() {
	if _, err := c.codeSvc.CopyLatest(); err != nil {
		log.Printf("copy the latest code: %v", err)
	}
}

// quit cleans up and exits.
func (c *appContext) quit() {
	c.quitting = true
	c.vault.Lock()
	c.codeSvc.ClearClipboard()
	c.app.Quit()
}
