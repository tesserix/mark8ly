// Command backfill-media-bytes records the stored size of product photos
// uploaded before AddMedia started saving it (#1670). Until then every
// product_media row had bytes NULL, so the console's per-store cost split
// read 0 MB of media for every store.
//
// It reads each object's size from S3 (the same Verify AddMedia uses) and
// writes it to the row. Rows whose object is gone are reported and left NULL.
// Reports what it would write and needs -apply to write anything; safe to
// re-run, since it only touches rows still NULL.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/media"
	"github.com/mark8ly/marketplace-api/pkg/db"
	"github.com/mark8ly/marketplace-api/pkg/logger"
)

type sizer interface {
	Verify(ctx context.Context, key string) (*media.Attrs, error)
}

type runStats struct {
	Scanned, Updated, Missing, Failed int
}

func main() {
	var (
		batchSize int
		apply     bool
	)
	flag.IntVar(&batchSize, "batch", 200, "rows fetched per DB scan")
	flag.BoolVar(&apply, "apply", false, "write the sizes (default: report only)")
	flag.Parse()

	log := logger.New(os.Getenv("ENV"))
	databaseURL, bucket := os.Getenv("DATABASE_URL"), os.Getenv("MARKETPLACE_S3_BUCKET")
	if databaseURL == "" || bucket == "" {
		log.Error("backfill-media-bytes: DATABASE_URL and MARKETPLACE_S3_BUCKET must be set")
		os.Exit(1)
	}
	conn, err := db.Open(databaseURL)
	if err != nil {
		log.Error("backfill-media-bytes: db open failed", "err", err)
		os.Exit(1)
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Error("backfill-media-bytes: aws config failed", "err", err)
		os.Exit(1)
	}
	client := s3.NewFromConfig(awsCfg)
	uploader := media.NewS3Uploader(client, s3.NewPresignClient(client), bucket)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	stats, err := run(ctx, conn, uploader, batchSize, apply, log)
	if err != nil {
		log.Error("backfill-media-bytes: run failed", "err", err, "stats", stats)
		os.Exit(1)
	}
	log.Info("backfill-media-bytes: done", "apply", apply, "stats", stats)
}

func run(ctx context.Context, conn *gorm.DB, s sizer, batchSize int, apply bool, log *slog.Logger) (runStats, error) {
	var stats runStats
	lastID := "00000000-0000-0000-0000-000000000000"
	for {
		var rows []struct{ ID, StorageKey string }
		// Keyset on id: rows left NULL (missing objects, report-only runs) must not be re-read forever.
		if err := conn.WithContext(ctx).Raw(`
			SELECT id::text AS id, storage_key FROM product_media
			 WHERE bytes IS NULL AND storage_key <> '' AND id > ?::uuid
			 ORDER BY id LIMIT ?`, lastID, batchSize).Scan(&rows).Error; err != nil {
			return stats, err
		}
		for _, r := range rows {
			stats.Scanned++
			lastID = r.ID
			attrs, err := s.Verify(ctx, r.StorageKey)
			if err != nil || attrs == nil {
				stats.Missing++
				log.Warn("backfill-media-bytes: object not readable; left NULL", "id", r.ID, "err", err)
				continue
			}
			if !apply {
				stats.Updated++
				continue
			}
			if err := conn.WithContext(ctx).Exec(
				`UPDATE product_media SET bytes = ? WHERE id = ?::uuid AND bytes IS NULL`, attrs.Size, r.ID,
			).Error; err != nil {
				stats.Failed++
				log.Warn("backfill-media-bytes: update failed", "id", r.ID, "err", err)
				continue
			}
			stats.Updated++
		}
		if len(rows) < batchSize {
			return stats, nil
		}
	}
}
