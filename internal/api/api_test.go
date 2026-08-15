package api_test

import (
	"net/http"
	"testing"

	"shield/internal/api"
	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/seed"
)

func TestHealthz(t *testing.T) {
	server, _ := newServer(t)

	var body map[string]any
	rec := getJSON(t, server, "/healthz", &body)
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if body["status"] != "ok" {
		t.Errorf("status = %v", body["status"])
	}
}

func TestListMachinesAndSegmentsAndShifts(t *testing.T) {
	server, _ := newServer(t)

	cases := []struct {
		path string
		want int
	}{
		{"/api/machines", 4},
		{"/api/segments", 4},
		{"/api/shifts", 3},
		{"/api/reaches", 5},
	}
	for _, tc := range cases {
		var body listBody
		getJSON(t, server, tc.path, &body)
		if body.Count != tc.want {
			t.Errorf("GET %s count = %d, want %d", tc.path, body.Count, tc.want)
		}
	}
}

func TestListReachesFiltered(t *testing.T) {
	server, _ := newServer(t)

	cases := []struct {
		query string
		want  int
	}{
		{"ground=soft", 2},
		{"ground=mixed", 2},
		{"ground=rock", 1},
		{"restricted=true", 2},
		{"restricted=false", 3},
		{"ground=mixed&restricted=true", 1},
		{"ground=clay", 0},
	}
	for _, tc := range cases {
		var body listBody
		getJSON(t, server, "/api/reaches?"+tc.query, &body)
		if body.Count != tc.want {
			t.Errorf("reaches?%s count = %d, want %d", tc.query, body.Count, tc.want)
		}
	}
}

func TestListDrives(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Count int `json:"count"`
		Items []struct {
			ID          string   `json:"id"`
			MachineName string   `json:"machine_name"`
			ReachName   string   `json:"reach_name"`
			RingsDone   int      `json:"rings_done"`
			Rings       int      `json:"rings"`
			Progress    int      `json:"progress"`
			NextRing    int      `json:"next_ring"`
			Tags        []string `json:"tags"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/drives", &body)
	if body.Count != 3 {
		t.Fatalf("%d drive(s), want 3", body.Count)
	}
	first := body.Items[0]
	if first.ID != seed.OpenDriveID || first.MachineName != "开路先锋" || first.ReachName != "过江段" {
		t.Errorf("the first drive = %+v", first)
	}
	if first.RingsDone != 13 || first.Rings != 40 || first.Progress != 32 || first.NextRing != 14 {
		t.Errorf("the first drive = %+v", first)
	}
	if len(first.Tags) != 3 {
		t.Errorf("the first drive carries %d label(s) %q, want 3", len(first.Tags), first.Tags)
	}
	if got := body.Items[2].Tags; len(got) != 0 {
		t.Errorf("the paused drive carries %d label(s) %q, want none", len(got), got)
	}
	if got := body.Items[1].NextRing; got != 0 {
		t.Errorf("the finished drive closes ring %d next", got)
	}
}

func TestListDrivesFiltered(t *testing.T) {
	server, _ := newServer(t)

	cases := []struct {
		query string
		want  int
	}{
		{"state=open", 1},
		{"state=paused", 1},
		{"state=closed", 1},
		{"machine_id=TBM-01", 1},
		{"machine_id=TBM-04", 0},
		{"reach_id=RC-02", 1},
		{"reach_id=RC-05", 0},
	}
	for _, tc := range cases {
		var body listBody
		getJSON(t, server, "/api/drives?"+tc.query, &body)
		if body.Count != tc.want {
			t.Errorf("drives?%s count = %d, want %d", tc.query, body.Count, tc.want)
		}
	}
}

func TestGetDriveAndMissingDrive(t *testing.T) {
	server, _ := newServer(t)

	var view struct {
		ID    string           `json:"id"`
		State model.DriveState `json:"state"`
		Note  string           `json:"note"`
	}
	getJSON(t, server, "/api/drives/"+seed.OpenDriveID, &view)
	if view.ID != seed.OpenDriveID || view.State != model.DriveOpen {
		t.Fatalf("the drive = %+v", view)
	}
	if view.Note != "过江段推进中，土压稳定" {
		t.Errorf("the note = %q", view.Note)
	}

	rec := do(t, server, http.MethodGet, "/api/drives/DR-9999", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("a drive that does not exist answered %d", rec.Code)
	}
	if got := decodeError(t, rec).Code; got != string(errs.CodeDriveNotFound) {
		t.Errorf("code = %q", got)
	}
}

func TestGetBrief(t *testing.T) {
	server, _ := newServer(t)

	var view struct {
		DriveID         string   `json:"drive_id"`
		MachineID       string   `json:"machine_id"`
		MachineName     string   `json:"machine_name"`
		ReachName       string   `json:"reach_name"`
		GroundLabel     string   `json:"ground_label"`
		RingsLeft       int      `json:"rings_left"`
		Percent         int      `json:"percent"`
		CutterLeftHours int      `json:"cutter_left_hours"`
		Warnings        []string `json:"warnings"`
		Tags            []string `json:"tags"`
	}
	getJSON(t, server, "/api/drives/"+seed.OpenDriveID+"/brief", &view)
	if view.MachineID != "TBM-01" || view.MachineName != "开路先锋" {
		t.Fatalf("the briefing = %+v", view)
	}
	if view.GroundLabel != "软土" || view.RingsLeft != 27 || view.Percent != 32 {
		t.Errorf("the briefing = %+v", view)
	}
	if view.CutterLeftHours != 420 {
		t.Errorf("the cutter head has %d hour(s) left, want 420", view.CutterLeftHours)
	}
	if len(view.Warnings) != 1 || view.Warnings[0] != "穿越受限区段" {
		t.Errorf("the warnings = %q", view.Warnings)
	}
	if len(view.Tags) != 3 {
		t.Errorf("the labels = %q", view.Tags)
	}

	rec := do(t, server, http.MethodGet, "/api/drives/DR-9999/brief", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("the briefing of a drive that does not exist answered %d", rec.Code)
	}
}

func TestListRingsAndGetRing(t *testing.T) {
	server, _ := newServer(t)

	var body listBody
	getJSON(t, server, "/api/drives/"+seed.OpenDriveID+"/rings", &body)
	if body.Count != 13 {
		t.Fatalf("%d ring(s), want 13", body.Count)
	}

	var ring model.Ring
	getJSON(t, server, "/api/drives/"+seed.OpenDriveID+"/rings/3", &ring)
	if ring.Number != 3 || ring.DeviationMM != 15 || ring.GroutLitres != 3200 {
		t.Errorf("ring 3 = %+v", ring)
	}

	cases := []struct {
		path string
		want int
	}{
		{"/api/drives/" + seed.OpenDriveID + "/rings/99", http.StatusNotFound},
		{"/api/drives/" + seed.OpenDriveID + "/rings/abc", http.StatusBadRequest},
		{"/api/drives/DR-9999/rings", http.StatusNotFound},
		{"/api/drives/DR-9999/rings/1", http.StatusNotFound},
	}
	for _, tc := range cases {
		if rec := do(t, server, http.MethodGet, tc.path, ""); rec.Code != tc.want {
			t.Errorf("GET %s answered %d, want %d: %s", tc.path, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestDeviations(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Count int `json:"count"`
		Items []struct {
			FromMM        int    `json:"from_mm"`
			ToMM          int    `json:"to_mm"`
			Label         string `json:"label"`
			Rings         int    `json:"rings"`
			OverTolerance int    `json:"over_tolerance"`
		} `json:"items"`
		Totals struct {
			Rings         int `json:"rings"`
			GroutLitres   int `json:"grout_litres"`
			OverTolerance int `json:"over_tolerance"`
			Bands         int `json:"bands"`
		} `json:"totals"`
	}
	getJSON(t, server, "/api/drives/"+seed.ClosedDriveID+"/deviations", &body)
	if body.Count != 4 {
		t.Fatalf("%d band(s), want 4", body.Count)
	}
	if body.Items[0].Label != "10-19 mm" || body.Items[0].Rings != 4 {
		t.Errorf("the first band = %+v", body.Items[0])
	}
	if body.Totals.Rings != 18 || body.Totals.OverTolerance != 9 {
		t.Errorf("the totals = %+v", body.Totals)
	}

	var wide struct {
		Count int `json:"count"`
	}
	getJSON(t, server, "/api/drives/"+seed.ClosedDriveID+"/deviations?width=20", &wide)
	if wide.Count != 3 {
		t.Errorf("%d band(s) of 20 mm, want 3", wide.Count)
	}

	cases := []struct {
		path string
		want int
	}{
		{"/api/drives/DR-9999/deviations", http.StatusNotFound},
		{"/api/drives/" + seed.OpenDriveID + "/deviations?width=abc", http.StatusBadRequest},
	}
	for _, tc := range cases {
		if rec := do(t, server, http.MethodGet, tc.path, ""); rec.Code != tc.want {
			t.Errorf("GET %s answered %d, want %d", tc.path, rec.Code, tc.want)
		}
	}
}

func TestSweepOneDrive(t *testing.T) {
	server, _ := newServer(t)

	var view struct {
		DriveID string `json:"drive_id"`
		Walked  int    `json:"walked"`
		Clean   bool   `json:"clean"`
		Workers int    `json:"workers"`
		Flags   []struct {
			Number int    `json:"number"`
			Reason string `json:"reason"`
		} `json:"flags"`
	}
	getJSON(t, server, "/api/drives/"+seed.ClosedDriveID+"/sweep", &view)
	if view.Walked != 18 || view.Clean || len(view.Flags) != 9 {
		t.Fatalf("the sweep = %+v", view)
	}
	if view.Flags[0].Number != 2 || view.Flags[0].Reason != "偏离设计轴线" {
		t.Errorf("the first flag = %+v", view.Flags[0])
	}

	var clean struct {
		Walked int  `json:"walked"`
		Clean  bool `json:"clean"`
	}
	getJSON(t, server, "/api/drives/"+seed.OpenDriveID+"/sweep", &clean)
	if clean.Walked != 13 || !clean.Clean {
		t.Errorf("the sweep of the open drive = %+v", clean)
	}

	if rec := do(t, server, http.MethodGet, "/api/drives/DR-9999/sweep", ""); rec.Code != http.StatusNotFound {
		t.Errorf("sweeping a drive that does not exist answered %d", rec.Code)
	}
}

func TestSweepEveryDrive(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Count int `json:"count"`
		Items []struct {
			DriveID string `json:"drive_id"`
			Walked  int    `json:"walked"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/report/sweep", &body)
	if body.Count != 3 {
		t.Fatalf("%d report(s), want 3", body.Count)
	}
	walked := 0
	for _, item := range body.Items {
		walked += item.Walked
	}
	if walked != 36 {
		t.Errorf("the sweeps looked at %d ring(s) in total, want 36", walked)
	}
}

func TestOpenDriveOverHTTP(t *testing.T) {
	server, _ := newServer(t)

	var view struct {
		ID        string           `json:"id"`
		MachineID string           `json:"machine_id"`
		State     model.DriveState `json:"state"`
		RingsDone int              `json:"rings_done"`
	}
	postJSON(t, server, "/api/machines/TBM-02/drives", `{"reach_id":"RC-01"}`,
		http.StatusCreated, &view)
	if view.ID != "DR-0004" || view.MachineID != "TBM-02" {
		t.Fatalf("the new drive = %+v", view)
	}
	if view.State != model.DriveOpen || view.RingsDone != 0 {
		t.Errorf("the new drive = %+v", view)
	}
}

func TestOpenDriveRefusals(t *testing.T) {
	server, _ := newServer(t)

	cases := []struct {
		name string
		path string
		body string
		want int
	}{
		{"a machine that does not exist", "/api/machines/TBM-99/drives", `{"reach_id":"RC-01"}`,
			http.StatusNotFound},
		{"a machine out of service", "/api/machines/" + seed.IdleMachineID + "/drives",
			`{"reach_id":"RC-01"}`, http.StatusUnprocessableEntity},
		{"a worn cutter head", "/api/machines/" + seed.WornMachineID + "/drives",
			`{"reach_id":"RC-04"}`, http.StatusUnprocessableEntity},
		{"a machine that is already boring", "/api/machines/TBM-01/drives",
			`{"reach_id":"RC-01"}`, http.StatusConflict},
		{"a body the route does not understand", "/api/machines/TBM-02/drives",
			`{"reach":"RC-01"}`, http.StatusBadRequest},
		{"a body that is not json", "/api/machines/TBM-02/drives", `nope`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		rec := do(t, server, http.MethodPost, tc.path, tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s answered %d, want %d: %s", tc.name, rec.Code, tc.want, rec.Body.String())
			continue
		}
		if body := decodeError(t, rec); body.Code == "" || body.Detail == "" {
			t.Errorf("%s answered without a code or a detail: %s", tc.name, rec.Body.String())
		}
	}
}

func TestCloseRingOverHTTP(t *testing.T) {
	server, _ := newServer(t)

	var ring model.Ring
	postJSON(t, server, "/api/drives/"+seed.OpenDriveID+"/rings", "", http.StatusCreated, &ring)
	if ring.Number != 14 || ring.Pieces != 6 || ring.GroutLitres != 3200 {
		t.Fatalf("the new ring = %+v", ring)
	}

	cases := []struct {
		path string
		want int
	}{
		{"/api/drives/" + seed.PausedDriveID + "/rings", http.StatusUnprocessableEntity},
		{"/api/drives/" + seed.ClosedDriveID + "/rings", http.StatusUnprocessableEntity},
		{"/api/drives/DR-9999/rings", http.StatusNotFound},
	}
	for _, tc := range cases {
		if rec := do(t, server, http.MethodPost, tc.path, ""); rec.Code != tc.want {
			t.Errorf("POST %s answered %d, want %d: %s", tc.path, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestPauseAndResumeOverHTTP(t *testing.T) {
	server, _ := newServer(t)

	var paused struct {
		State model.DriveState `json:"state"`
	}
	postJSON(t, server, "/api/drives/"+seed.OpenDriveID+"/pause", "", http.StatusOK, &paused)
	if paused.State != model.DrivePaused {
		t.Fatalf("the drive is %s after the pause", paused.State)
	}

	var resumed struct {
		State model.DriveState `json:"state"`
	}
	postJSON(t, server, "/api/drives/"+seed.OpenDriveID+"/resume", "", http.StatusOK, &resumed)
	if resumed.State != model.DriveOpen {
		t.Fatalf("the drive is %s after the resume", resumed.State)
	}

	if rec := do(t, server, http.MethodPost, "/api/drives/"+seed.OpenDriveID+"/resume", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("resuming a drive that is not paused answered %d", rec.Code)
	}
	if rec := do(t, server, http.MethodPost, "/api/drives/"+seed.ClosedDriveID+"/pause", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("pausing a finished drive answered %d", rec.Code)
	}
}

func TestProbeOverHTTP(t *testing.T) {
	server, _ := newServer(t)

	var result struct {
		DriveID  string `json:"drive_id"`
		Asked    int    `json:"asked"`
		Checked  int    `json:"checked"`
		Findings int    `json:"findings"`
		Rings    []struct {
			Number   int `json:"number"`
			Findings int `json:"findings"`
		} `json:"rings"`
	}
	postJSON(t, server, "/api/drives/"+seed.OpenDriveID+"/probe", `{"rings":3}`,
		http.StatusOK, &result)
	if result.Asked != 3 || result.Checked != 3 {
		t.Fatalf("the round = %+v", result)
	}
	// The open drive runs through a restricted stretch, so every ring turns up one
	// finding.
	if result.Findings != 3 {
		t.Errorf("the round turned up %d finding(s), want 3", result.Findings)
	}
	if len(result.Rings) != 3 {
		t.Fatalf("the round reported %d ring(s), want 3", len(result.Rings))
	}
	if result.Rings[0].Number != 11 {
		t.Errorf("the round started at ring %d, want 11", result.Rings[0].Number)
	}

	cases := []struct {
		path string
		body string
		want int
	}{
		{"/api/drives/" + seed.OpenDriveID + "/probe", `{"rings":0}`, http.StatusBadRequest},
		{"/api/drives/" + seed.OpenDriveID + "/probe", `{"ring":2}`, http.StatusBadRequest},
		{"/api/drives/DR-9999/probe", `{"rings":2}`, http.StatusNotFound},
	}
	for _, tc := range cases {
		if rec := do(t, server, http.MethodPost, tc.path, tc.body); rec.Code != tc.want {
			t.Errorf("POST %s %s answered %d, want %d", tc.path, tc.body, rec.Code, tc.want)
		}
	}
}

func TestOverviewOverHTTP(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Machines     int `json:"machines"`
		IdleMachines int `json:"idle_machines"`
		WornCutters  int `json:"worn_cutters"`
		Drives       int `json:"drives"`
		Rings        int `json:"rings"`
		PlannedRings int `json:"planned_rings"`
		OverTol      int `json:"over_tolerance"`
		GroutLitres  int `json:"grout_litres"`
		PiecesLeft   int `json:"pieces_left"`
		Crew         int `json:"crew"`
		Progress     int `json:"progress"`
	}
	getJSON(t, server, "/api/report/overview", &body)

	want := map[string][2]int{
		"machines":       {body.Machines, 4},
		"idle_machines":  {body.IdleMachines, 1},
		"worn_cutters":   {body.WornCutters, 1},
		"drives":         {body.Drives, 3},
		"rings":          {body.Rings, 36},
		"planned_rings":  {body.PlannedRings, 124},
		"over_tolerance": {body.OverTol, 9},
		"grout_litres":   {body.GroutLitres, 104040},
		"pieces_left":    {body.PiecesLeft, 304},
		"crew":           {body.Crew, 45},
		"progress":       {body.Progress, 29},
	}
	for name, pair := range want {
		if pair[0] != pair[1] {
			t.Errorf("%s = %d, want %d", name, pair[0], pair[1])
		}
	}
}

func TestReportListings(t *testing.T) {
	server, _ := newServer(t)

	cases := []struct {
		path string
		want int
	}{
		{"/api/report/machines", 4},
		{"/api/report/yard", 4},
		{"/api/report/grounds", 2},
		{"/api/report/reaches", 5},
		{"/api/report/queue", 1},
		{"/api/report/briefs", 3},
	}
	for _, tc := range cases {
		var body listBody
		getJSON(t, server, tc.path, &body)
		if body.Count != tc.want {
			t.Errorf("GET %s count = %d, want %d", tc.path, body.Count, tc.want)
		}
	}
}

func TestBriefsListing(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Items []struct {
			DriveID     string   `json:"drive_id"`
			MachineName string   `json:"machine_name"`
			Warnings    []string `json:"warnings"`
			Tags        []string `json:"tags"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/report/briefs", &body)
	if len(body.Items) != 3 {
		t.Fatalf("%d briefing(s), want 3", len(body.Items))
	}
	for _, item := range body.Items {
		if item.MachineName == "" {
			t.Errorf("the briefing of %s names no machine", item.DriveID)
		}
		if item.Warnings == nil {
			t.Errorf("the briefing of %s carries no list of warnings", item.DriveID)
		}
		if item.Tags == nil {
			t.Errorf("the briefing of %s carries no list of labels", item.DriveID)
		}
	}
}

func TestStatusFor(t *testing.T) {
	cases := []struct {
		code errs.Code
		want int
	}{
		{errs.CodeMachineNotFound, http.StatusNotFound},
		{errs.CodeDriveNotFound, http.StatusNotFound},
		{errs.CodeRingNotFound, http.StatusNotFound},
		{errs.CodeSegmentNotFound, http.StatusNotFound},
		{errs.CodeDriveOpen, http.StatusConflict},
		{errs.CodeMachineIdle, http.StatusUnprocessableEntity},
		{errs.CodeDriveClosed, http.StatusUnprocessableEntity},
		{errs.CodeRingOutOfTurn, http.StatusUnprocessableEntity},
		{errs.CodeSegmentShort, http.StatusUnprocessableEntity},
		{errs.CodeSegmentMismatch, http.StatusUnprocessableEntity},
		{errs.CodeGroutShort, http.StatusUnprocessableEntity},
		{errs.CodeCutterWorn, http.StatusUnprocessableEntity},
		{errs.CodeGroundUnsafe, http.StatusUnprocessableEntity},
		{errs.CodeBadRequest, http.StatusBadRequest},
		{errs.CodeCancelled, http.StatusRequestTimeout},
		{errs.CodeBusy, http.StatusServiceUnavailable},
	}
	for _, tc := range cases {
		if got := api.StatusFor(errs.New(tc.code, "raised")); got != tc.want {
			t.Errorf("StatusFor(%s) = %d, want %d", tc.code, got, tc.want)
		}
		wrapped := errs.Wrap(tc.code, errs.New(tc.code, "inner"), "outer")
		if got := api.StatusFor(wrapped); got != tc.want {
			t.Errorf("StatusFor(a wrapped %s) = %d, want %d", tc.code, got, tc.want)
		}
	}
	if got := api.StatusFor(nil); got != http.StatusOK {
		t.Errorf("StatusFor(nil) = %d", got)
	}
}

func TestUnknownRouteAndWrongMethod(t *testing.T) {
	server, _ := newServer(t)

	if rec := do(t, server, http.MethodGet, "/api/nothing", ""); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown route answered %d", rec.Code)
	}
	if rec := do(t, server, http.MethodPost, "/api/machines", `{}`); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST on a listing answered %d", rec.Code)
	}
}

func TestListShapesAreAlwaysArrays(t *testing.T) {
	server, st := newServer(t)

	// A drive with no labels and no rings still renders its lists as arrays.
	if _, err := st.Drive(seed.PausedDriveID); err != nil {
		t.Fatalf("Drive returned %v", err)
	}
	rec := do(t, server, http.MethodGet, "/api/drives/"+seed.PausedDriveID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET the paused drive answered %d", rec.Code)
	}
	if raw := string(fields(t, rec)["tags"]); raw != "[]" {
		t.Errorf("the labels of the paused drive rendered as %s, want []", raw)
	}

	sweepRec := do(t, server, http.MethodGet, "/api/drives/"+seed.OpenDriveID+"/sweep", "")
	if raw := string(fields(t, sweepRec)["flags"]); raw != "[]" {
		t.Errorf("the flags of a clean sweep rendered as %s, want []", raw)
	}
}
