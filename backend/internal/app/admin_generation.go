package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/dahaev/lichniy_kosmos/backend/internal/audit"
	"github.com/dahaev/lichniy_kosmos/backend/internal/generation"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/config"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
)

const adminGenerationUsage = `usage: cosmos admin generation <command>
  review-list                                 stopped steps: failed_retryable, needs_review, paused
  requeue ORDER_ID --step reading|illustration --reason R [--ack-possible-double-charge]
                                              return a stopped step to the queue
  resume-paused --reason R                    lift the global pause and requeue paused steps`

// Admin dispatches `cosmos admin codes|generation …`.
func Admin(ctx context.Context, cfg config.Config, out io.Writer, args []string) error {
	if len(args) > 0 && args[0] == "generation" {
		return AdminGeneration(ctx, cfg, out, args[1:])
	}
	return AdminCodes(ctx, cfg, out, args)
}

// AdminGeneration runs the owner generation operations (ARCH §13.8); each
// change is written to audit.events in the same transaction.
func AdminGeneration(ctx context.Context, cfg config.Config, out io.Writer, args []string) error {
	if len(args) == 0 {
		return errors.New(adminGenerationUsage)
	}
	pool, err := postgres.Open(ctx, cfg.DatabaseURL, 2)
	if err != nil {
		return err
	}
	defer pool.Close()

	cmd, rest := args[0], args[1:]
	fs := flag.NewFlagSet("generation "+cmd, flag.ContinueOnError)
	fs.SetOutput(out)
	stepKind := fs.String("step", "", "reading or illustration")
	reason := fs.String("reason", "", "why (written to the audit log)")
	ack := fs.Bool("ack-possible-double-charge", false, "requeue a needs_review step that may have been paid for")
	positional, err := parseInterleaved(fs, rest)
	if err != nil {
		return err
	}

	switch cmd {
	case "review-list":
		steps, err := generation.ReviewList(ctx, pool)
		if err != nil {
			return err
		}
		if len(steps) == 0 {
			_, err = fmt.Fprintln(out, "no stopped steps")
			return err
		}
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "ORDER\tSTEP\tSTATE\tERROR\tATTEMPTS\tUPDATED")
		for _, s := range steps {
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%s\n", s.OrderID, s.Kind, s.State, s.ErrorCode, s.Attempts,
				s.UpdatedAt.UTC().Format(time.RFC3339))
		}
		return tw.Flush()

	case "requeue":
		if len(positional) != 1 || (*stepKind != generation.KindReading && *stepKind != generation.KindIllustration) || *reason == "" {
			return errors.New(adminGenerationUsage)
		}
		orderID := positional[0]
		var from string
		err := postgres.WithTx(ctx, pool, func(tx pgx.Tx) error {
			var err error
			from, err = generation.Requeue(ctx, tx, orderID, *stepKind, *ack, time.Now())
			if err != nil {
				return err
			}
			return audit.Record(ctx, tx, audit.Event{Actor: "owner:cli", Action: "generation.requeue",
				SubjectType: "order", SubjectID: orderID,
				Data: map[string]any{"step": *stepKind, "from": from, "reason": *reason, "ack_possible_double_charge": *ack}})
		})
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "%s %s: %s → queued\n", orderID, *stepKind, from)
		return err

	case "resume-paused":
		if *reason == "" {
			return errors.New(adminGenerationUsage)
		}
		var n int64
		err := postgres.WithTx(ctx, pool, func(tx pgx.Tx) error {
			var err error
			n, err = generation.ResumePaused(ctx, tx, time.Now())
			if err != nil {
				return err
			}
			return audit.Record(ctx, tx, audit.Event{Actor: "owner:cli", Action: "generation.resume_paused",
				SubjectType: "queue", SubjectID: "generation", Data: map[string]any{"steps": n, "reason": *reason}})
		})
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "queue resumed, %d paused steps requeued\n", n)
		return err

	default:
		return errors.New(adminGenerationUsage)
	}
}
