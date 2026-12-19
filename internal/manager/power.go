package manager

import (
	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

// onBattery tells if new runners must wait for mains power.
func (m *Manager) onBattery(cfg config.Config) bool {
	now := cfg.PauseOnBattery && m.Power != nil && m.Power.OnBattery()
	if now != m.battery {
		m.battery = now
		if now {
			m.event(false, false, "%s", i18n.T("On battery: no new runners are started"))
		} else {
			m.event(false, false, "%s", i18n.T("Not on battery any more: runners are started again"))
		}
	}
	return now
}

func (m *Manager) keepAwake(on bool) {
	if m.Power != nil {
		m.report(i18n.T("Sleep prevention"), m.Power.KeepAwake(on))
	}
}
