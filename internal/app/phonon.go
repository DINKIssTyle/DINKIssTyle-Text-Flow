package app

import (
	"dkst-text-flow/internal/phonon"
	"os"
	"path/filepath"
)

func (a *App) getPhononService() (*phonon.Service, error) {
	a.phononMu.Lock()
	defer a.phononMu.Unlock()
	if a.phononService == nil {
		root, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		a.phononService = phonon.New(filepath.Join(root, "DKST Text Flow", "phonon"))
	}
	return a.phononService, nil
}

func (a *App) GetPhononStatus() (phonon.Status, error) {
	s, err := a.getPhononService()
	if err != nil {
		return phonon.Status{}, err
	}
	return s.Status(), nil
}

func (a *App) OpenPhononInstaller() (phonon.Status, error) {
	s, err := a.getPhononService()
	if err != nil {
		return phonon.Status{}, err
	}
	return s.OpenInstaller(), nil
}

func (a *App) VerifyPhononToken(token string) error {
	s, err := a.getPhononService()
	if err != nil {
		return err
	}
	return s.VerifyToken(token)
}

func (a *App) StartPhononDownload(language string) error {
	s, err := a.getPhononService()
	if err != nil {
		return err
	}
	return s.StartDownload(language)
}

func (a *App) CancelPhononDownload() {
	a.phononMu.Lock()
	defer a.phononMu.Unlock()
	if a.phononService != nil {
		a.phononService.CancelDownload()
	}
}

func (a *App) ClosePhononInstaller() {
	a.phononMu.Lock()
	defer a.phononMu.Unlock()
	if a.phononService != nil {
		a.phononService.CloseInstaller()
	}
}
