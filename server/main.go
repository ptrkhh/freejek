// Freejek's server: PocketBase plus the ride-hailing API in ./fj, built as one binary.
package main

import (
	"log"
	"os"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/plugins/migratecmd"

	"github.com/ptrkhh/freejek/server/fj"
	_ "github.com/ptrkhh/freejek/server/migrations"
)

func main() {
	app := pocketbase.New()
	var publicDir string
	app.RootCmd.PersistentFlags().StringVar(&publicDir, "publicDir", "", "the built web app to serve at /")
	_ = app.RootCmd.ParseFlags(os.Args[1:])
	migratecmd.MustRegister(app, app.RootCmd, migratecmd.Config{TemplateLang: migratecmd.TemplateLangGo})

	cfg := fj.ConfigFromEnv()
	cfg.PublicDir = publicDir
	fj.Register(app, cfg)

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
