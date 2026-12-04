//go:build darwin

package tray

/*
#cgo CFLAGS: -mmacosx-version-min=12.0 -x objective-c
#cgo LDFLAGS: -framework Cocoa
#include "systemtray_darwin.h"
*/
import "C"

import (
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type Manager struct {
	mu      sync.Mutex
	actions Actions
	native  unsafe.Pointer
}

var (
	activeManagerMu sync.RWMutex
	activeManager   *Manager
)

func New(_ *application.App, activeIcon []byte, pausedIcon []byte, actions Actions) *Manager {
	manager := &Manager{actions: actions}
	activeManagerMu.Lock()
	activeManager = manager
	activeManagerMu.Unlock()
	if len(activeIcon) == 0 {
		return manager
	}
	var pausedIconBytes *C.uchar
	if len(pausedIcon) > 0 {
		pausedIconBytes = (*C.uchar)(unsafe.Pointer(&pausedIcon[0]))
	}
	native := C.dkstSystemTrayCreate(
		(*C.uchar)(unsafe.Pointer(&activeIcon[0])),
		C.int(len(activeIcon)),
		pausedIconBytes,
		C.int(len(pausedIcon)),
	)
	manager.mu.Lock()
	manager.native = native
	manager.mu.Unlock()
	return manager
}

func (m *Manager) UpdateState(state State) {
	if m == nil {
		return
	}
	m.mu.Lock()
	native := m.native
	if native != nil {
		C.dkstSystemTrayUpdateState(
			native,
			C.int(boolInt(state.FlowPaused)),
			C.int(boolInt(state.Running)),
			C.int(boolInt(state.AIEnabled)),
			C.int(boolInt(state.PinShotEnabled)),
			C.int(boolInt(state.OCREnabled)),
		)
	}
	m.mu.Unlock()
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (m *Manager) Destroy() {
	if m == nil {
		return
	}
	m.mu.Lock()
	native := m.native
	m.native = nil
	m.mu.Unlock()

	if native != nil {
		C.dkstSystemTrayDestroy(native)
	}
	activeManagerMu.Lock()
	if activeManager == m {
		activeManager = nil
	}
	activeManagerMu.Unlock()
}

//export dkstSystemTrayMenuSelected
func dkstSystemTrayMenuSelected(itemID C.int) {
	activeManagerMu.RLock()
	manager := activeManager
	activeManagerMu.RUnlock()
	if manager == nil {
		return
	}
	switch int(itemID) {
	case 1:
		call(manager.actions.AskAI)
	case 2:
		call(manager.actions.ShowMainWindow)
	case 3:
		call(manager.actions.ToggleFlow)
	case 4:
		call(manager.actions.Quit)
	case 5:
		call(manager.actions.OCR)
	case 6:
		call(manager.actions.PinShot)
	}
}
