package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Server settings for the pilot: PocketBase behind a Cloudflare Tunnel (compose.yaml).
func init() {
	m.Register(func(app core.App) error {
		s := app.Settings()
		s.Meta.AppName = "Freejek"
		s.Meta.AppURL = "https://freejek.org"
		// Only cloudflared reaches PocketBase and Cloudflare overwrites this header, so it holds the visitor's real IP.
		// Without it every visitor shares one IP and one rate limit. Drop it if PocketBase is ever exposed directly.
		s.TrustedProxy.Headers = []string{"CF-Connecting-IP"}
		// shortcut: limits are per IP and mobile carriers put many phones behind one IP; raise them if real users hit 429s.
		s.RateLimits.Enabled = true
		s.RateLimits.Rules = append(s.RateLimits.Rules,
			core.RateLimitRule{Label: "/api/fj/places/", Duration: 10, MaxRequests: 30},
			core.RateLimitRule{Label: "POST /api/fj/quote", Duration: 10, MaxRequests: 20},
			core.RateLimitRule{Label: "POST /api/fj/trips", Duration: 60, MaxRequests: 10},
			core.RateLimitRule{Label: "/api/fj/share/", Duration: 10, MaxRequests: 20},
			core.RateLimitRule{Label: "POST /api/fj/count", Duration: 60, MaxRequests: 10},
		)
		// Daily at 02:00 WIB, the last 7 kept in pb_data/backups.
		// shortcut: backups sit on the same disk as the data; add off-site S3/R2 storage before real users rely on it.
		s.Backups.Cron = "0 19 * * *"
		s.Backups.CronMaxKeep = 7
		return app.Save(s)
	}, nil)
}
