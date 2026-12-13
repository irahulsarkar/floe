package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"runtime"
	"time"

	"floe"
)

func main() {
	// New comes first: from here on the standard output belongs to the UI.
	app := floe.New(floe.Options{Name: "Hello", Version: "0.1.0"})

	app.Bind(&Greeter{app: app})

	// An ordinary HTTP API works too, in process, with no port.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/system", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"os": runtime.GOOS, "arch": runtime.GOARCH, "go": runtime.Version()})
	})
	app.HandleHTTP(mux)

	app.OnStartup(func(ctx context.Context) error {
		// Open your database here. Then, as an example of an event, send the time every second.
		go func() {
			tick := time.NewTicker(time.Second)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case now := <-tick.C:
					_ = app.Emit("clock", now.Format("15:04:05"))
				}
			}
		}()
		return nil
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
