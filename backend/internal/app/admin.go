package app

import (
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/access"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/config"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
)

const adminCodesUsage = `usage: cosmos admin codes <command>
  create --label L --size N --key K   prepare a batch of N codes (idempotent by K)
  issue BATCH_ID                      issue a prepared batch
  export BATCH_ID --out FILE.csv      write the batch codes to a CSV file on this server
  block CODE --reason R               block one code
  dev [--size N]                      local/test only: create, issue and print N codes`

// AdminCodes runs the owner code operations (ARCH §10.6).
func AdminCodes(ctx context.Context, cfg config.Config, out io.Writer, args []string) error {
	if len(args) < 2 || args[0] != "codes" {
		return errors.New(adminCodesUsage)
	}
	keys, err := codeKeys(cfg)
	if err != nil {
		return err
	}
	pool, err := postgres.Open(ctx, cfg.DatabaseURL, 2)
	if err != nil {
		return err
	}
	defer pool.Close()
	svc := access.NewService(pool, keys, time.Now)

	cmd, rest := args[1], args[2:]
	fs := flag.NewFlagSet("codes "+cmd, flag.ContinueOnError)
	fs.SetOutput(out)
	label := fs.String("label", "", "batch label")
	size := fs.Int("size", 0, "number of codes")
	key := fs.String("key", "", "idempotency key")
	outFile := fs.String("out", "", "CSV file")
	reason := fs.String("reason", "", "block reason")
	positional, err := parseInterleaved(fs, rest)
	if err != nil {
		return err
	}

	switch cmd {
	case "create":
		batch, created, err := svc.CreateBatch(ctx, *label, *size, *key)
		if err != nil {
			return err
		}
		state := "created"
		if !created {
			state = "already exists"
		}
		_, err = fmt.Fprintf(out, "batch %s %s: %d codes, %s\n", batch.ID, state, batch.Size, batch.State)
		return err
	case "issue":
		if len(positional) != 1 {
			return errors.New(adminCodesUsage)
		}
		if err := svc.IssueBatch(ctx, positional[0]); err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "batch %s issued\n", positional[0])
		return err
	case "export":
		if len(positional) != 1 || *outFile == "" {
			return errors.New(adminCodesUsage)
		}
		codes, err := svc.ExportBatch(ctx, positional[0])
		if err != nil {
			return err
		}
		if err := writeCodesCSV(*outFile, codes); err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "%d codes written to %s\n", len(codes), *outFile)
		return err
	case "block":
		if len(positional) != 1 {
			return errors.New(adminCodesUsage)
		}
		if err := svc.Block(ctx, positional[0], *reason); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, "code blocked")
		return err
	case "dev":
		if cfg.Env != config.EnvLocal && cfg.Env != config.EnvTest {
			return errors.New("codes dev is available only with COSMOS_ENV=local or test")
		}
		n := *size
		if n == 0 {
			n = 5
		}
		batch, _, err := svc.CreateBatch(ctx, "dev "+time.Now().Format(time.DateTime), n, fmt.Sprintf("dev-%d", time.Now().UnixNano()))
		if err != nil {
			return err
		}
		if err := svc.IssueBatch(ctx, batch.ID); err != nil {
			return err
		}
		codes, err := svc.ExportBatch(ctx, batch.ID)
		if err != nil {
			return err
		}
		for _, c := range codes {
			if _, err := fmt.Fprintln(out, c.Code); err != nil {
				return err
			}
		}
		return nil
	default:
		return errors.New(adminCodesUsage)
	}
}

// parseInterleaved accepts flags before and after positional arguments.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return positional, nil
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}

// writeCodesCSV writes UTF-8 with BOM and `;` (spreadsheet friendly, ARCH
// §10.3). Codes start with "LK", masks with an alphabet symbol, so no cell
// can start a formula.
func writeCodesCSV(path string, codes []access.IssuedCode) (err error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the owner names the output file on the server CLI
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()
	if _, err := f.WriteString("\uFEFF"); err != nil {
		return err
	}
	w := csv.NewWriter(f)
	w.Comma = ';'
	if err := w.Write([]string{"code", "mask", "state"}); err != nil {
		return err
	}
	for _, c := range codes {
		if err := w.Write([]string{c.Code, c.Mask, c.State}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
