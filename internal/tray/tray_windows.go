//go:build windows

package tray

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type Manager struct {
	mu          sync.Mutex
	destroyed   bool
	systemTray  *application.SystemTray
	toggleItem  *application.MenuItem
	askAIItem   *application.MenuItem
	pinShotItem *application.MenuItem
	activeIcon  []byte
	pausedIcon  []byte
}

func New(app *application.App, activeIcon []byte, pausedIcon []byte, actions Actions) *Manager {
	systemTray := app.SystemTray.New()
	systemTray.SetIcon(activeIcon)
	systemTray.SetTooltip("DKST Text Flow")

	menu := app.NewMenu()
	askAIItem := menu.Add("Ask AI").OnClick(func(*application.Context) {
		call(actions.AskAI)
	})
	askAIItem.SetHidden(true)
	pinShotItem := menu.Add("Pin Shot").OnClick(func(*application.Context) {
		call(actions.PinShot)
	})
	pinShotItem.SetHidden(true)
	menu.Add("Main Window").OnClick(func(*application.Context) {
		call(actions.ShowMainWindow)
	})
	menu.AddSeparator()
	toggleItem := menu.Add("Pause Flow").OnClick(func(*application.Context) {
		call(actions.ToggleFlow)
	})
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) {
		call(actions.Quit)
	})
	systemTray.SetMenu(menu)

	return &Manager{
		systemTray:  systemTray,
		toggleItem:  toggleItem,
		askAIItem:   askAIItem,
		pinShotItem: pinShotItem,
		activeIcon:  append([]byte(nil), activeIcon...),
		pausedIcon:  append([]byte(nil), pausedIcon...),
	}
}

func (m *Manager) UpdateState(state State) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.destroyed || m.systemTray == nil {
		m.mu.Unlock()
		return
	}
	systemTray := m.systemTray
	askAIItem := m.askAIItem
	pinShotItem := m.pinShotItem
	toggleItem := m.toggleItem
	icon := m.activeIcon
	tooltip := "DKST Text Flow"
	if !state.Running {
		icon = m.pausedIcon
		tooltip = "DKST Text Flow — Paused"
	}
	m.mu.Unlock()

	application.InvokeAsync(func() {
		m.mu.Lock()
		destroyed := m.destroyed
		m.mu.Unlock()
		if destroyed {
			return
		}
		if len(icon) > 0 {
			systemTray.SetIcon(icon)
		}
		systemTray.SetTooltip(tooltip)
		if askAIItem != nil {
			askAIItem.SetHidden(!state.AIEnabled)
		}
		if pinShotItem != nil {
			pinShotItem.SetHidden(!state.PinShotEnabled)
		}
		if toggleItem != nil {
			label := "Pause Flow"
			if state.FlowPaused {
				label = "Resume Flow"
			}
			toggleItem.SetLabel(label)
		}
	})
}

func (m *Manager) Destroy() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.destroyed {
		m.mu.Unlock()
		return
	}
	m.destroyed = true
	systemTray := m.systemTray
	m.systemTray = nil
	m.toggleItem = nil
	m.askAIItem = nil
	m.pinShotItem = nil
	m.mu.Unlock()

	if systemTray != nil {
		systemTray.Destroy()
	}
}
