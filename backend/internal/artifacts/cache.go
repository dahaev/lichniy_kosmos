package artifacts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/singleflight"
)

// PDFCache renders the atlas lazily on the first download and keeps it in
// the blob store with a row in artifacts.order_artifacts (§14). The key is
// the template version plus the hash of the inputs; parallel downloads of
// one order share one render (singleflight).
type PDFCache struct {
	pool     *pgxpool.Pool
	blobs    *BlobStore
	renderer *PDFRenderer
	group    singleflight.Group
	now      func() time.Time
}

// NewPDFCache returns the cache.
func NewPDFCache(pool *pgxpool.Pool, blobs *BlobStore, renderer *PDFRenderer, now func() time.Time) *PDFCache {
	return &PDFCache{pool: pool, blobs: blobs, renderer: renderer, now: now}
}

// PDF returns the atlas of an order, rendering it when the cache has no
// copy for these inputs.
func (c *PDFCache) PDF(ctx context.Context, orderID string, in PDFInput) ([]byte, error) {
	hash := in.Hash()
	var blob, stored string
	err := c.pool.QueryRow(ctx, `
		SELECT blob_sha256, input_sha256 FROM artifacts.order_artifacts
		WHERE order_id = $1 AND kind = 'pdf' AND template_version = $2`, orderID, PDFTemplateVersion).Scan(&blob, &stored)
	switch {
	case err == nil && stored == hash:
		if body, err := c.blobs.Get(blob); err == nil {
			return body, nil
		} else if !errors.Is(err, ErrBlobNotFound) {
			return nil, err
		}
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("artifacts: pdf cache: %w", err)
	}

	v, err, _ := c.group.Do(orderID+"/"+hash, func() (any, error) {
		// The render must not die with one impatient client.
		body, err := c.renderer.RenderPDF(context.WithoutCancel(ctx), in)
		if err != nil {
			return nil, err
		}
		sha, err := c.blobs.Put(body) // the blob before the row (§14)
		if err != nil {
			return nil, err
		}
		_, err = c.pool.Exec(context.WithoutCancel(ctx), `
			INSERT INTO artifacts.order_artifacts (order_id, kind, template_version, input_sha256, blob_sha256, size_bytes, created_at)
			VALUES ($1, 'pdf', $2, $3, $4, $5, $6)
			ON CONFLICT (order_id, kind, template_version) DO UPDATE
			SET input_sha256 = EXCLUDED.input_sha256, blob_sha256 = EXCLUDED.blob_sha256,
			    size_bytes = EXCLUDED.size_bytes, created_at = EXCLUDED.created_at`,
			orderID, PDFTemplateVersion, hash, sha, len(body), c.now())
		if err != nil {
			return nil, fmt.Errorf("artifacts: pdf cache: %w", err)
		}
		return body, nil
	})
	if err != nil {
		return nil, err
	}
	return v.([]byte), nil
}
