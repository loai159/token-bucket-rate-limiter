// Command token-bucket-go is a desktop control panel for the token bucket
// rate limiter implemented in the limiter package.
package main

import (
	"log"
	"os"

	"gioui.org/app"
	"gioui.org/unit"

	"token-bucket-go/internal/ui"
)

func main() {
	go func() {
		w := new(app.Window)
		w.Option(
			app.Title("Token Bucket Rate Limiter — Systems Control Panel"),
			app.Size(unit.Dp(1140), unit.Dp(690)),
		)
		if err := ui.Run(w); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}
