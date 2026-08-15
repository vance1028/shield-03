// Command shield runs the drive record of a shield tunnelling site.
//
// A machine is put on a stretch of the alignment, and from there the drive closes
// one ring at a time: bore, erect the segments, grout behind them, measure where
// the ring landed. The record carries every closed ring, the grout that went in,
// how far each ring sits off the design line and how much of the cutter head is
// left.
//
// It ships an HTTP API and a set of subcommands on top of an in-memory store that
// is preloaded with a demo data set.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"shield/internal/api"
	"shield/internal/brief"
	"shield/internal/drive"
	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/probe"
	"shield/internal/report"
	"shield/internal/seed"
	"shield/internal/store"
	"shield/internal/sweep"
	"shield/internal/tally"
)

// version is the build identity reported by the version subcommand.
const version = "shield 0.3.0"

const usage = `shield - 盾构掘进管理

usage: shield <command> [flags]

commands:
  serve       run the HTTP API
  overview    print the state of the site
  machines    print the shield machines and their cutter heads
  segments    print the lining segments in the yard
  reaches     print the stretches of the alignment
  shifts      print the roster
  drives      print the tunnelling drives
  rings       print the closed rings of one drive
  deviation   print the deviation bands of one drive
  grounds     print the record broken down by ground class
  brief       print the shift briefing of one drive
  sweep       print the rings that need a second look
  queue       print the open drives in working order
  version     print the build identity
`

// app bundles everything a subcommand needs.
type app struct {
	store  *store.Store
	drive  *drive.Service
	tally  *tally.Service
	brief  *brief.Service
	sweep  *sweep.Service
	probe  *probe.Runner
	report *report.Service
	out    io.Writer
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "shield:", err)
		os.Exit(exitCode(err))
	}
}

// exitCode maps a failure onto a process exit code.
func exitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errs.Busy):
		return 4
	case errors.Is(err, errs.Cancelled),
		errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		return 3
	case errors.Is(err, errs.BadRequest):
		return 2
	default:
		return 1
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(out, usage)
		return nil
	}

	command, rest := args[0], args[1:]
	switch command {
	case "version":
		fmt.Fprintln(out, version)
		return nil
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return nil
	}

	application, err := newApp(out)
	if err != nil {
		return err
	}

	switch command {
	case "serve":
		return application.serve(rest)
	case "overview":
		return application.overviewCmd(rest)
	case "machines":
		return application.machinesCmd(rest)
	case "segments":
		return application.segmentsCmd(rest)
	case "reaches":
		return application.reachesCmd(rest)
	case "shifts":
		return application.shiftsCmd(rest)
	case "drives":
		return application.drivesCmd(rest)
	case "rings":
		return application.ringsCmd(rest)
	case "deviation":
		return application.deviationCmd(rest)
	case "grounds":
		return application.groundsCmd(rest)
	case "brief":
		return application.briefCmd(rest)
	case "sweep":
		return application.sweepCmd(rest)
	case "queue":
		return application.queueCmd(rest)
	default:
		fmt.Fprint(out, usage)
		return errs.New(errs.CodeBadRequest, "unknown command %q", command)
	}
}

// newApp builds the service graph and loads the demo data set.
func newApp(out io.Writer) (*app, error) {
	st := store.New()
	if err := seed.Load(st); err != nil {
		return nil, err
	}
	drives := drive.New(st)
	tallies := tally.New(st)
	briefs := brief.New(st)
	sweeps := sweep.New(st, 0)
	probes := probe.NewRunner(st, defaultCheck(st), probe.Config{})
	return &app{
		store:  st,
		drive:  drives,
		tally:  tallies,
		brief:  briefs,
		sweep:  sweeps,
		probe:  probes,
		report: report.New(st, tallies, drives, briefs),
		out:    out,
	}, nil
}

// defaultCheck is the ground check the service ships with.
//
// It counts what a surveyor would flag on one ring: a stretch that keeps little
// cover, a restricted stretch, and hard ground.
func defaultCheck(st *store.Store) probe.Check {
	return func(ctx context.Context, reach model.Reach, number int) (int, error) {
		if err := ctx.Err(); err != nil {
			return 0, errs.Wrap(errs.CodeCancelled, err, "check ring %d", number)
		}
		findings := 0
		if !reach.SafeCover() {
			findings++
		}
		if reach.Restricted {
			findings++
		}
		if reach.Ground == model.GroundRock {
			findings++
		}
		if _, err := st.Reach(reach.ID); err != nil {
			return 0, err
		}
		return findings, nil
	}
}

func (a *app) serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(a.out)
	addr := fs.String("addr", "127.0.0.1:8770", "listen address")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "serve: %v", err)
	}

	logger := log.New(os.Stderr, "shield ", log.LstdFlags)
	handler := api.NewServer(api.Deps{
		Store:  a.store,
		Drive:  a.drive,
		Tally:  a.tally,
		Brief:  a.brief,
		Sweep:  a.sweep,
		Probe:  a.probe,
		Report: a.report,
		Logger: logger,
	})
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Printf("listening on %s", *addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

func (a *app) overviewCmd(args []string) error {
	fs := flag.NewFlagSet("overview", flag.ContinueOnError)
	fs.SetOutput(a.out)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "overview: %v", err)
	}
	overview := a.report.Overview()
	fmt.Fprintf(a.out, "机 %d 台（停机 %d，刀盘超寿命 %d），掘进 %d 条（在掘 %d，暂停 %d，贯通 %d）\n",
		overview.Machines, overview.IdleMachines, overview.WornCutters,
		overview.Drives, overview.OpenDrives, overview.PausedDrives, overview.ClosedDrives)
	fmt.Fprintf(a.out, "成环 %d/%d 环（进度 %d%%，超限 %d 环），注浆 %d 升\n",
		overview.Rings, overview.PlannedRings, overview.Progress(),
		overview.OverTolerance, overview.GroutLitres)
	fmt.Fprintf(a.out, "区段 %d 个（受限 %d），管片 %d 种（在库 %d 片），在册人员 %d 人\n",
		overview.Reaches, overview.RestrictedReaches,
		overview.Segments, overview.PiecesLeft, overview.Crew)
	return nil
}

func (a *app) machinesCmd(args []string) error {
	fs := flag.NewFlagSet("machines", flag.ContinueOnError)
	fs.SetOutput(a.out)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "machines: %v", err)
	}
	for _, row := range a.report.Machines() {
		state := "可用"
		if row.Idle {
			state = "停机"
		} else if row.Worn {
			state = "待换刀"
		}
		grounds := make([]string, 0, len(row.Grounds))
		for _, ground := range row.Grounds {
			grounds = append(grounds, model.GroundLabel(ground))
		}
		fmt.Fprintf(a.out, "%s\t%-6s\t%d mm\t%-10s\t刀盘 %-3d/%d 小时\t%s\t成环 %d\n",
			row.MachineID, row.Name, row.DiameterMM, strings.Join(grounds, "/"),
			row.CutterHours, model.CutterLife, state, row.Rings)
	}
	return nil
}

func (a *app) segmentsCmd(args []string) error {
	fs := flag.NewFlagSet("segments", flag.ContinueOnError)
	fs.SetOutput(a.out)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "segments: %v", err)
	}
	for _, row := range a.report.Yard() {
		low := ""
		if row.Low {
			low = "\t告急"
		}
		fmt.Fprintf(a.out, "%s\t%-7s\t%d mm\t%d 片/环\t在库 %-4d 片\t可拼 %-3d 环\t%d 吨%s\n",
			row.SegmentCode, row.Name, row.DiameterMM, row.PerRing,
			row.Pieces, row.RingsLeft, row.Tons, low)
	}
	return nil
}

func (a *app) reachesCmd(args []string) error {
	fs := flag.NewFlagSet("reaches", flag.ContinueOnError)
	fs.SetOutput(a.out)
	ground := fs.String("ground", "", "narrow to one ground class: soft, mixed, rock")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "reaches: %v", err)
	}
	shown := 0
	for _, row := range a.report.Reaches() {
		if *ground != "" && string(row.Ground) != *ground {
			continue
		}
		flags := make([]string, 0, 2)
		if row.Restricted {
			flags = append(flags, "受限")
		}
		if !row.SafeCover {
			flags = append(flags, "浅覆土")
		}
		if len(flags) == 0 {
			flags = append(flags, "常规")
		}
		fmt.Fprintf(a.out, "%s\t%-6s\t%-4s\t%-3d 环\t已成 %-3d 环\t覆土 %-2d 米\t%s\n",
			row.ReachID, row.Name, row.GroundLabel, row.Rings,
			row.RingsDone, row.CoverM, strings.Join(flags, "/"))
		shown++
	}
	fmt.Fprintf(a.out, "共 %d 个区段\n", shown)
	return nil
}

func (a *app) shiftsCmd(args []string) error {
	fs := flag.NewFlagSet("shifts", flag.ContinueOnError)
	fs.SetOutput(a.out)
	hour := fs.Int("hour", -1, "narrow to the shifts on duty at an hour of the day")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "shifts: %v", err)
	}
	rows := a.report.Shifts()
	if *hour >= 0 {
		if *hour > 23 {
			return errs.New(errs.CodeBadRequest, "shifts: hour out of range")
		}
		rows = a.report.OnDuty(*hour)
	}
	for _, row := range rows {
		fmt.Fprintf(a.out, "%s\t%-16s\t%d 小时\t%d 人\n", row.ShiftID, row.Label, row.Hours, row.Crew)
	}
	fmt.Fprintf(a.out, "共 %d 个班次\n", len(rows))
	return nil
}

func (a *app) drivesCmd(args []string) error {
	fs := flag.NewFlagSet("drives", flag.ContinueOnError)
	fs.SetOutput(a.out)
	state := fs.String("state", "", "narrow to one state: open, paused, closed")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "drives: %v", err)
	}
	drives := a.store.ListDrives(store.DriveFilter{State: model.DriveState(*state)})
	for _, one := range drives {
		reach, err := a.store.Reach(one.ReachID)
		if err != nil {
			return err
		}
		tags := model.SplitTags(one.Tags)
		label := "-"
		if len(tags) > 0 {
			label = strings.Join(tags, "/")
		}
		fmt.Fprintf(a.out, "%s\t%s\t%s\t%-7s\t%-3d/%-3d 环\t进度 %-3d%%\t标签 %d 个 %s\n",
			one.ID, one.MachineID, one.ReachID, one.State,
			one.RingsDone, reach.Rings, one.Progress(reach.Rings), len(tags), label)
	}
	fmt.Fprintf(a.out, "共 %d 条掘进\n", len(drives))
	return nil
}

func (a *app) ringsCmd(args []string) error {
	fs := flag.NewFlagSet("rings", flag.ContinueOnError)
	fs.SetOutput(a.out)
	driveID := fs.String("drive", seed.OpenDriveID, "drive to print the rings of")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "rings: %v", err)
	}
	if _, err := a.store.Drive(*driveID); err != nil {
		return err
	}
	rings := a.store.Rings(*driveID)
	for _, ring := range rings {
		mark := "合格"
		if !ring.WithinTolerance() {
			mark = "超限"
		}
		fmt.Fprintf(a.out, "%s\t%-3d 环\t%-9s\t偏差 %+4d mm\t%s\t注浆 %-5d 升\t%d 分钟\n",
			ring.DriveID, ring.Number, model.StageLabel(ring.Stage),
			ring.DeviationMM, mark, ring.GroutLitres, ring.Minutes)
	}
	fmt.Fprintf(a.out, "共 %d 环\n", len(rings))
	return nil
}

func (a *app) deviationCmd(args []string) error {
	fs := flag.NewFlagSet("deviation", flag.ContinueOnError)
	fs.SetOutput(a.out)
	driveID := fs.String("drive", seed.OpenDriveID, "drive to print the deviation bands of")
	width := fs.Int("width", 0, "how wide one band is, in millimetres")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "deviation: %v", err)
	}
	if _, err := a.store.Drive(*driveID); err != nil {
		return err
	}
	rows, err := a.tally.ByDeviation(*driveID, *width)
	if err != nil {
		return err
	}
	for _, row := range rows {
		fmt.Fprintf(a.out, "%-10s\t%-3d 环\t超限 %-2d 环\t最差 %+4d mm\t注浆 %-6d 升\t均 %d 分钟\n",
			row.Label, row.Rings, row.OverTolerance, row.WorstDeviationMM,
			row.GroutLitres, row.AverageMinutes())
	}
	totals, err := a.tally.Sum(*driveID, *width)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "合计：%d 环，%d 个区间，超限 %d 环，注浆 %d 升，管片 %d 片，%d 分钟\n",
		totals.Rings, totals.Bands, totals.OverTolerance,
		totals.GroutLitres, totals.Pieces, totals.Minutes)
	return nil
}

func (a *app) groundsCmd(args []string) error {
	fs := flag.NewFlagSet("grounds", flag.ContinueOnError)
	fs.SetOutput(a.out)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "grounds: %v", err)
	}
	for _, row := range a.report.Grounds() {
		fmt.Fprintf(a.out, "%-4s\t掘进 %d 条\t%-3d 环\t超限 %-2d 环\t注浆 %-6d 升\t均 %d 分钟\n",
			row.GroundLabel, row.Drives, row.Rings, row.OverTolerance,
			row.GroutLitres, row.AverageMinutes())
	}
	return nil
}

func (a *app) briefCmd(args []string) error {
	fs := flag.NewFlagSet("brief", flag.ContinueOnError)
	fs.SetOutput(a.out)
	driveID := fs.String("drive", seed.OpenDriveID, "drive to print the briefing of")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "brief: %v", err)
	}
	one, err := a.brief.Of(*driveID)
	if err != nil {
		return err
	}
	fmt.Fprint(a.out, one.Text())
	return nil
}

func (a *app) sweepCmd(args []string) error {
	fs := flag.NewFlagSet("sweep", flag.ContinueOnError)
	fs.SetOutput(a.out)
	driveID := fs.String("drive", "", "narrow to one drive")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "sweep: %v", err)
	}

	reports := make([]sweep.Report, 0, 3)
	if *driveID != "" {
		one, err := a.sweep.Run(*driveID)
		if err != nil {
			return err
		}
		reports = append(reports, one)
	} else {
		all, err := a.sweep.RunAll()
		if err != nil {
			return err
		}
		reports = append(reports, all...)
	}

	flagged := 0
	for _, report := range reports {
		state := "无异常"
		if !report.Clean() {
			state = fmt.Sprintf("待复核 %d 环", len(report.Flags))
		}
		fmt.Fprintf(a.out, "%s\t核查 %-3d 环\t%s\n", report.DriveID, report.Walked, state)
		for _, flag := range report.Flags {
			fmt.Fprintf(a.out, "  %-3d 环\t%-8s\t偏差 %+4d mm\t注浆 %d 升\n",
				flag.Number, flag.Reason, flag.DeviationMM, flag.GroutLitres)
		}
		flagged += len(report.Flags)
	}
	fmt.Fprintf(a.out, "合计：%d 条掘进，待复核 %d 环\n", len(reports), flagged)
	return nil
}

func (a *app) queueCmd(args []string) error {
	fs := flag.NewFlagSet("queue", flag.ContinueOnError)
	fs.SetOutput(a.out)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "queue: %v", err)
	}
	drives := a.report.Queue()
	for _, one := range drives {
		reach, err := a.store.Reach(one.ReachID)
		if err != nil {
			return err
		}
		fmt.Fprintf(a.out, "%s\t%s\t%s\t已成 %d 环\t剩余 %d 环\n",
			one.ID, one.MachineID, one.ReachID, one.RingsDone, reach.Rings-one.RingsDone)
	}
	fmt.Fprintf(a.out, "共 %d 条在掘\n", len(drives))
	return nil
}
