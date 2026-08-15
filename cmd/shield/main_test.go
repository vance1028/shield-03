package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"shield/internal/errs"
)

// runCLI runs one subcommand and hands back what it printed.
func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(args, &out)
	return out.String(), err
}

// runOK runs one subcommand and insists that it went through.
func runOK(t *testing.T, args ...string) string {
	t.Helper()
	text, err := runCLI(t, args...)
	if err != nil {
		t.Fatalf("shield %s: %v", strings.Join(args, " "), err)
	}
	return text
}

// wantLines insists that every fragment shows up in the output.
func wantLines(t *testing.T, text string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(text, fragment) {
			t.Errorf("the output does not carry %q:\n%s", fragment, text)
		}
	}
}

func TestVersion(t *testing.T) {
	if got := strings.TrimSpace(runOK(t, "version")); got != version {
		t.Fatalf("version printed %q, want %q", got, version)
	}
}

func TestUsage(t *testing.T) {
	text := runOK(t)
	wantLines(t, text, "usage: shield <command> [flags]", "overview", "deviation", "sweep", "brief")

	for _, arg := range []string{"help", "-h", "--help"} {
		if !strings.Contains(runOK(t, arg), "usage: shield") {
			t.Errorf("shield %s printed no usage", arg)
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	text, err := runCLI(t, "bore")
	if err == nil {
		t.Fatal("an unknown command went through")
	}
	if !errors.Is(err, errs.BadRequest) {
		t.Errorf("an unknown command reported %v", err)
	}
	if got := exitCode(err); got != 2 {
		t.Errorf("the exit code = %d, want 2", got)
	}
	if !strings.Contains(text, "usage: shield") {
		t.Error("an unknown command printed no usage")
	}
}

func TestOverviewCommand(t *testing.T) {
	text := runOK(t, "overview")
	wantLines(t, text,
		"机 4 台（停机 1，刀盘超寿命 1），掘进 3 条（在掘 1，暂停 1，贯通 1）",
		"成环 36/124 环（进度 29%，超限 9 环），注浆 104040 升",
		"区段 5 个（受限 2），管片 4 种（在库 304 片），在册人员 45 人",
	)
	if lines := len(strings.Split(strings.TrimSpace(text), "\n")); lines != 3 {
		t.Errorf("overview printed %d lines, want 3", lines)
	}
}

func TestMachinesCommand(t *testing.T) {
	text := runOK(t, "machines")
	wantLines(t, text,
		"TBM-01", "开路先锋", "6400 mm", "软土/复合", "刀盘 180/600 小时", "可用", "成环 13",
		"TBM-02", "穿江号", "成环 5",
		"TBM-03", "破岩者", "8600 mm", "复合/岩层", "刀盘 640/600 小时", "待换刀", "成环 18",
		"TBM-04", "备用机", "软土/复合/岩层", "停机", "成环 0",
	)
	if lines := len(strings.Split(strings.TrimSpace(text), "\n")); lines != 4 {
		t.Errorf("machines printed %d lines, want 4", lines)
	}
}

func TestSegmentsCommand(t *testing.T) {
	text := runOK(t, "segments")
	wantLines(t, text,
		"SG-64A", "六四标准环", "6 片/环", "在库 132", "可拼 22", "528 吨",
		"SG-86B", "八六加强环", "在库 16", "可拼 2", "144 吨", "告急",
	)
	if got := strings.Count(text, "告急"); got != 1 {
		t.Errorf("%d segment(s) were flagged as running low, want 1", got)
	}
}

func TestReachesCommand(t *testing.T) {
	text := runOK(t, "reaches")
	wantLines(t, text,
		"RC-02", "过江段", "软土", "40", "已成 13", "覆土 18 米", "受限",
		"RC-03", "老城区段", "复合",
		"RC-04", "岩层段", "岩层", "已成 18",
		"共 5 个区段",
	)
	// The restricted stretches come first.
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if !strings.HasPrefix(lines[0], "RC-02") || !strings.HasPrefix(lines[1], "RC-03") {
		t.Errorf("the stretches came back as %q then %q", lines[0], lines[1])
	}

	filtered := runOK(t, "reaches", "-ground", "soft")
	wantLines(t, filtered, "RC-02", "RC-01", "共 2 个区段")
	if strings.Contains(filtered, "RC-04") {
		t.Error("the soft ground listing carries the rock stretch")
	}
	if got := runOK(t, "reaches", "-ground", "clay"); !strings.Contains(got, "共 0 个区段") {
		t.Errorf("an invented ground class printed:\n%s", got)
	}
}

func TestShiftsCommand(t *testing.T) {
	text := runOK(t, "shifts")
	wantLines(t, text,
		"SH-C", "大夜班 00:00-08:00", "12 人",
		"SH-A", "白班 08:00-16:00", "18 人",
		"SH-B", "小夜班 16:00-00:00", "15 人",
		"共 3 个班次",
	)

	onDuty := runOK(t, "shifts", "-hour", "10")
	wantLines(t, onDuty, "SH-A", "共 1 个班次")
	if strings.Contains(onDuty, "SH-B") {
		t.Error("the late shift is on duty at 10:00")
	}

	if _, err := runCLI(t, "shifts", "-hour", "44"); !errors.Is(err, errs.BadRequest) {
		t.Errorf("an hour out of range reported %v", err)
	}
}

func TestDrivesCommand(t *testing.T) {
	text := runOK(t, "drives")
	wantLines(t, text,
		"DR-0001", "TBM-01", "RC-02", "open", "13 /40", "进度 32 %",
		"标签 3 个", "过江/夜间限速/重点监测",
		"DR-0002", "closed", "18 /18", "进度 100%", "标签 1 个", "已贯通",
		"DR-0003", "paused", "5  /24", "进度 20 %", "标签 0 个",
		"共 3 条掘进",
	)

	for _, tc := range []struct{ state, want string }{
		{"open", "共 1 条掘进"},
		{"paused", "共 1 条掘进"},
		{"closed", "共 1 条掘进"},
		{"scrapped", "共 0 条掘进"},
	} {
		if got := runOK(t, "drives", "-state", tc.state); !strings.Contains(got, tc.want) {
			t.Errorf("shield drives -state %s does not carry %q:\n%s", tc.state, tc.want, got)
		}
	}
}

func TestRingsCommand(t *testing.T) {
	text := runOK(t, "rings")
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) != 14 {
		t.Fatalf("rings printed %d lines, want 14:\n%s", len(lines), text)
	}
	wantLines(t, lines[0], "DR-0001", "1", "复测", "偏差   +9 mm", "合格", "注浆 3200", "130 分钟")
	wantLines(t, lines[1], "偏差  -12 mm")
	wantLines(t, lines[2], "偏差  +15 mm")
	wantLines(t, lines[13], "共 13 环")

	other := runOK(t, "rings", "-drive", "DR-0003")
	wantLines(t, other, "DR-0003", "90 分钟", "共 5 环")

	if _, err := runCLI(t, "rings", "-drive", "DR-9999"); !errors.Is(err, errs.DriveNotFound) {
		t.Errorf("the rings of a drive that does not exist reported %v", err)
	}
}

func TestDeviationCommand(t *testing.T) {
	text := runOK(t, "deviation")
	wantLines(t, text,
		"0-9 mm", "7   环", "超限 0", "最差   +9 mm", "注浆 22400", "均 130 分钟",
		"10-19 mm", "6   环", "最差  +15 mm", "注浆 19200",
		"合计：13 环，2 个区间，超限 0 环，注浆 41600 升，管片 78 片，1690 分钟",
	)

	rock := runOK(t, "deviation", "-drive", "DR-0002")
	wantLines(t, rock,
		"10-19 mm", "20-29 mm", "30-39 mm", "40-49 mm",
		"最差  -17 mm", "最差  +25 mm", "最差  -34 mm", "最差  +42 mm",
		"合计：18 环，4 个区间，超限 9 环，注浆 46440 升，管片 144 片，3060 分钟",
	)

	wide := runOK(t, "deviation", "-drive", "DR-0002", "-width", "20")
	wantLines(t, wide, "0-19 mm", "20-39 mm", "40-59 mm", "合计：18 环，3 个区间")

	if _, err := runCLI(t, "deviation", "-drive", "DR-9999"); !errors.Is(err, errs.DriveNotFound) {
		t.Errorf("the bands of a drive that does not exist reported %v", err)
	}
}

func TestGroundsCommand(t *testing.T) {
	text := runOK(t, "grounds")
	wantLines(t, text,
		"软土", "掘进 2 条", "18  环", "超限 0", "注浆 57600", "均 118 分钟",
		"岩层", "掘进 1 条", "超限 9", "注浆 46440", "均 170 分钟",
	)
	if lines := len(strings.Split(strings.TrimSpace(text), "\n")); lines != 2 {
		t.Errorf("grounds printed %d lines, want 2", lines)
	}
	if strings.Contains(text, "复合") {
		t.Error("a ground class nothing was bored in turned up")
	}
}

func TestBriefCommand(t *testing.T) {
	text := runOK(t, "brief")
	wantLines(t, text,
		"DR-0001", "开路先锋", "过江段", "软土",
		"环 13/40", "进度 32%", "SG-64A", "刀盘剩余 420 小时",
		"注意：穿越受限区段", "标签：过江/夜间限速/重点监测",
	)

	worn := runOK(t, "brief", "-drive", "DR-0002")
	wantLines(t, worn, "DR-0002", "破岩者", "岩层段", "环 18/18", "进度 100%",
		"刀盘剩余 0 小时", "注意：刀盘已超寿命 40 小时", "标签：已贯通")

	plain := runOK(t, "brief", "-drive", "DR-0003")
	wantLines(t, plain, "DR-0003", "穿江号", "始发段", "环 5/24", "进度 20%")
	if strings.Contains(plain, "注意：") {
		t.Errorf("the paused drive carries a warning:\n%s", plain)
	}
	if strings.Contains(plain, "标签：") {
		t.Errorf("the paused drive carries labels:\n%s", plain)
	}

	if _, err := runCLI(t, "brief", "-drive", "DR-9999"); !errors.Is(err, errs.DriveNotFound) {
		t.Errorf("the briefing of a drive that does not exist reported %v", err)
	}
}

func TestSweepCommand(t *testing.T) {
	text := runOK(t, "sweep")
	wantLines(t, text,
		"DR-0001", "核查 13", "无异常",
		"DR-0002", "核查 18", "待复核 9 环", "偏离设计轴线", "偏差  -34 mm", "偏差  +42 mm",
		"DR-0003", "核查 5", "无异常",
		"合计：3 条掘进，待复核 9 环",
	)

	one := runOK(t, "sweep", "-drive", "DR-0001")
	wantLines(t, one, "DR-0001", "无异常", "合计：1 条掘进，待复核 0 环")
	if strings.Contains(one, "DR-0002") {
		t.Error("the single drive sweep carries another drive")
	}

	if _, err := runCLI(t, "sweep", "-drive", "DR-9999"); !errors.Is(err, errs.DriveNotFound) {
		t.Errorf("sweeping a drive that does not exist reported %v", err)
	}
}

func TestQueueCommand(t *testing.T) {
	text := runOK(t, "queue")
	wantLines(t, text, "DR-0001", "TBM-01", "RC-02", "已成 13 环", "剩余 27 环", "共 1 条在掘")
	if lines := len(strings.Split(strings.TrimSpace(text), "\n")); lines != 2 {
		t.Errorf("queue printed %d lines, want 2", lines)
	}
}

func TestBadFlag(t *testing.T) {
	for _, args := range [][]string{
		{"overview", "-nope"}, {"machines", "-nope"}, {"segments", "-nope"},
		{"reaches", "-nope"}, {"shifts", "-nope"}, {"drives", "-nope"},
		{"rings", "-nope"}, {"deviation", "-nope"}, {"grounds", "-nope"},
		{"brief", "-nope"}, {"sweep", "-nope"}, {"queue", "-nope"}, {"serve", "-nope"},
	} {
		_, err := runCLI(t, args...)
		if err == nil {
			t.Errorf("shield %s went through", strings.Join(args, " "))
			continue
		}
		if !errors.Is(err, errs.BadRequest) {
			t.Errorf("shield %s reported %v", strings.Join(args, " "), err)
		}
		if got := exitCode(err); got != 2 {
			t.Errorf("shield %s exits with %d, want 2", strings.Join(args, " "), got)
		}
	}
}

func TestExitCode(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"nothing went wrong", nil, 0},
		{"the site is busy", errs.New(errs.CodeBusy, "no crew"), 4},
		{"the caller gave up", errs.New(errs.CodeCancelled, "gone"), 3},
		{"the context was cancelled", context.Canceled, 3},
		{"the deadline passed", context.DeadlineExceeded, 3},
		{"the request was bad", errs.New(errs.CodeBadRequest, "no such flag"), 2},
		{"a drive is missing", errs.New(errs.CodeDriveNotFound, "DR-9999"), 1},
		{"something else", errors.New("the shield jammed"), 1},
	}
	for _, tc := range cases {
		if got := exitCode(tc.err); got != tc.want {
			t.Errorf("%s: exit code = %d, want %d", tc.name, got, tc.want)
		}
	}

	wrapped := errs.Wrap(errs.CodeBusy, errs.New(errs.CodeCutterWorn, "TBM-03"), "run the shift")
	if got := exitCode(wrapped); got != 4 {
		t.Errorf("the exit code of a wrapped failure = %d, want 4", got)
	}
}

func TestNewApp(t *testing.T) {
	var out bytes.Buffer
	application, err := newApp(&out)
	if err != nil {
		t.Fatalf("build the application: %v", err)
	}
	if application.store == nil || application.drive == nil || application.tally == nil ||
		application.brief == nil || application.sweep == nil || application.probe == nil ||
		application.report == nil {
		t.Fatal("the application came back half wired")
	}
	if got := application.report.Overview().Rings; got != 36 {
		t.Errorf("the application loaded %d ring(s), want 36", got)
	}
}

func TestDefaultCheckCountsTheFindings(t *testing.T) {
	var out bytes.Buffer
	application, err := newApp(&out)
	if err != nil {
		t.Fatalf("build the application: %v", err)
	}

	result, err := application.probe.Round(context.Background(), "DR-0002", 3)
	if err != nil {
		t.Fatalf("Round returned %v", err)
	}
	// The finished drive runs through rock, which is one finding per ring.
	if result.Checked != 3 || result.Findings != 3 {
		t.Errorf("the round = %+v", result)
	}
}
