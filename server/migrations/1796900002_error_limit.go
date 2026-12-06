package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Crash reports (POST /api/fj/error) need no account, so each visitor gets only a few.
func init() {
	m.Register(func(app core.App) error {
		s := app.Settings()
		s.RateLimits.Rules = append(s.RateLimits.Rules, core.RateLimitRule{Label: "POST /api/fj/error", Duration: 60, MaxRequests: 5})
		return app.Save(s)
	}, nil)
}
