// cli exports a small inventory as CSV. Use -ci for structured diagnostics.
package main

import (
	"encoding/csv"
	"flag"
	"io"
	"os"
	"time"

	"github.com/tensorfoundrylabs/velocity/v2"
	"github.com/tensorfoundrylabs/velocity/v2/live"
)

func main() {
	ci := flag.Bool("ci", false, "write JSON diagnostics to stderr")
	flag.Parse()
	os.Exit(run(*ci, os.Stdout, os.Stderr))
}

func run(ci bool, stdout, stderr io.Writer) (exitCode int) {
	items := [][]string{
		{"A100", "12"},
		{"", "3"},
		{"B205", "4"},
		{"C301", "7"},
	}

	var log *velocity.Logger
	var progress *live.ProgressBar
	if ci {
		log = velocity.New(velocity.WithProduction(), velocity.WithStructuredOutput(stderr))
	} else {
		out := live.NewOutput(stderr)
		log = velocity.New(velocity.WithDevelopment(), velocity.WithConsoleOutput(out))
		progress = live.NewProgressBar(out, int64(len(items)), "Preparing inventory")
	}
	defer func() {
		if err := log.Close(); err != nil {
			exitCode = 1
		}
	}()

	started := time.Now()
	rows := prepareInventory(log, progress, items)
	err := csv.NewWriter(stdout).WriteAll(rows)
	fields := []velocity.Field{
		velocity.String("event", "inventory_export_finished"),
		velocity.Int64("elapsed_ms", time.Since(started).Milliseconds()),
	}
	if err != nil {
		log.Error("Inventory export finished", append(fields,
			velocity.String("outcome", "failure"), velocity.Error("error", err))...)
		return 1
	}
	log.Info("Inventory export finished", append(fields,
		velocity.String("outcome", "success"), velocity.Int("rows", len(rows)-1))...)
	return 0
}

func prepareInventory(log *velocity.Logger, progress *live.ProgressBar, items [][]string) [][]string {
	rows := [][]string{{"sku", "quantity"}}
	for i, item := range items {
		time.Sleep(250 * time.Millisecond) // Simulate per-item work so the bar is visible.
		if item[0] == "" {
			log.Warn("Skipping item without a SKU", velocity.Int("row", i+1))
		} else {
			rows = append(rows, item)
		}
		if progress != nil {
			progress.Increment(1)
		}
	}
	if progress != nil {
		progress.Complete()
	}
	return rows
}
