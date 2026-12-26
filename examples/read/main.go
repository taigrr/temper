// Command read prints readings from every attached TEMPer sensor once a
// second until interrupted.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"time"

	"github.com/taigrr/temper/v2"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	tempers, err := temper.Find(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		for _, dev := range tempers {
			dev.Close()
		}
	}()

	if len(tempers) == 0 {
		fmt.Println("no TEMPer devices found")
		return
	}

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		for _, dev := range tempers {
			readCtx, cancel := context.WithTimeout(ctx, time.Second)
			reading, err := dev.Read(readCtx)
			cancel()
			if err != nil {
				log.Println(err)
				continue
			}
			fmt.Printf("%s: %.2f°F %.2f°C\n", dev, reading.Fahrenheit(), reading.Celsius())
		}

		select {
		case <-ctx.Done():
			fmt.Println("shutting down")
			return
		case <-ticker.C:
		}
	}
}
