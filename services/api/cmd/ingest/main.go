package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"

	"github.com/eysteinn/legal/api/internal/ingest"
	"github.com/eysteinn/legal/api/internal/store"
)

func main() {
	dataDir := flag.String("data-dir", "", "directory containing courts-*.csv.bz2, dockets-*.csv.bz2, opinion-clusters-*.csv.bz2, opinions-*.csv.bz2 (same snapshot date)")
	replaceAll := flag.Bool("replace-all", false, "truncate corpus_opinions and match_results before load (full replace). Default is merge: upsert by opinion id without deleting other rows")
	maxOpinions := flag.Int64("max-opinions", 0, "if > 0, stop after this many opinion rows upserted (dev/smoke; 0 = no limit)")
	states := flag.String("states", "", "comma-separated state codes to ingest: TX, FL, CA (default: all three)")
	flag.Parse()
	if *dataDir == "" {
		log.Fatal("-data-dir is required")
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is required")
	}
	db, err := store.Open(dsn)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := ingest.Run(ctx, db, ingest.Options{
		DataDir:     *dataDir,
		DSN:         dsn,
		ReplaceAll:  *replaceAll,
		MaxOpinions: *maxOpinions,
		States:      *states,
	}); err != nil {
		log.Fatalf("ingest: %v", err)
	}
	log.Println("ingest: ok")
}
