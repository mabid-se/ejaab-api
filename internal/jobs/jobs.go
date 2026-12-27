// Package jobs runs tasks at set times, such as a daily reminder.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/notify"
)

// maxDuration is how long a job can take, because the other jobs wait for it. Neon also
// closes a transaction that does nothing for 5 minutes, and with it the lock on the job.
const maxDuration = 4 * time.Minute

// Job is one task. The server can stop in the middle of it, and then it runs again, so
// Run must be safe to repeat. It must also stop when its context ends.
type Job struct {
	Name  string // never change it: the table knows the job by its name
	Every time.Duration
	At    time.Duration // how long after midnight (UTC) a daily job runs
	Run   func(ctx context.Context) error
}

// next returns the first normal time of the job after now.
func (j Job) next(now time.Time) time.Time {
	// Truncate rounds down, for a daily job to midnight.
	return now.UTC().Add(-j.At).Truncate(j.Every).Add(j.Every + j.At)
}

// Runner runs the jobs when they are due.
type Runner struct {
	Pool  *pgxpool.Pool
	Email notify.Resend // tells the Super Admins about a job that keeps failing
	Jobs  []Job
	Now   func() time.Time // time.Now, or a fake clock in tests
}

// Start looks for due jobs now and then once a minute, until ctx ends.
func (r Runner) Start(ctx context.Context) {
	for {
		r.runDue(ctx)
		// Go idea: select waits for whichever of these happens first.
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}

// runDue runs every job that is due, one after the other.
func (r Runner) runDue(ctx context.Context) {
	for _, job := range r.Jobs {
		if err := r.runIfDue(ctx, job); err != nil {
			// The database is probably down. The next look is in a minute.
			slog.Error("job could not be checked or saved", "job", job.Name, "error", err)
		}
	}
}

// runIfDue runs one job if it is due, and saves when it runs next.
func (r Runner) runIfDue(ctx context.Context, job Job) error {
	// One minute more than the job, to save the result and send the emails.
	ctx, cancel := context.WithTimeout(ctx, maxDuration+time.Minute)
	defer cancel()

	err := db.New(r.Pool).AddJob(ctx, db.AddJobParams{Name: job.Name, NextRun: timestamp(job.next(r.Now()))})
	if err != nil {
		return err
	}
	// The row stays locked until the end of this transaction, so no other server can
	// run the job now. If this server stops, the database removes the lock.
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		row, err := queries.LockDueJob(ctx, db.LockDueJobParams{Name: job.Name, Now: timestamp(r.Now())})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}

		start := time.Now()
		err = run(ctx, job)
		now := r.Now()
		if err == nil {
			slog.Info("job done", "job", job.Name, "duration", time.Since(start))
			return queries.SaveJobSuccess(ctx, db.SaveJobSuccessParams{
				Name: job.Name, NextRun: timestamp(job.next(now)), Now: timestamp(now),
			})
		}

		failures := row.Failures + 1
		slog.Error("job failed", "job", job.Name, "duration", time.Since(start), "failures", failures, "error", err)
		next, lastAlert := job.next(now), row.LastAlert
		switch failures % 3 { // three tries each time
		case 1:
			next = now.Add(5 * time.Minute)
		case 2:
			next = now.Add(15 * time.Minute)
		default:
			if !sameDay(lastAlert, now) && r.alert(ctx, queries, job.Name) {
				lastAlert = timestamp(now)
			}
		}
		return queries.SaveJobFailure(ctx, db.SaveJobFailureParams{
			Name: job.Name, NextRun: timestamp(next), Failures: failures, LastAlert: lastAlert,
		})
	})
}

// run does the job. A crash becomes an error, so the server keeps running.
//
// Go idea: a deferred function can still change a result that has a name, here err.
func run(ctx context.Context, job Job) (err error) {
	ctx, cancel := context.WithTimeout(ctx, maxDuration)
	defer cancel()
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("crashed: %v\n%s", cause, debug.Stack())
		}
	}()
	return job.Run(ctx)
}

// alert emails every Super Admin that a job keeps failing. It says whether at least one
// email was sent: if not, the next three failures try it again.
func (r Runner) alert(ctx context.Context, queries *db.Queries, job string) (sent bool) {
	emails, err := queries.ListSuperAdminEmails(ctx)
	if err != nil {
		slog.Error("job alert not sent", "job", job, "error", err)
	}
	for _, email := range emails {
		if err := r.Email.SendJobAlert(ctx, email, job); err != nil {
			slog.Error("job alert not sent", "job", job, "error", err)
			continue
		}
		sent = true
	}
	return sent
}

// sameDay says whether the last alert was on the same day (UTC) as now.
func sameDay(lastAlert pgtype.Timestamptz, now time.Time) bool {
	return lastAlert.Valid && lastAlert.Time.UTC().Format(time.DateOnly) == now.UTC().Format(time.DateOnly)
}

// timestamp turns a time into the type that the database code uses.
func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}
