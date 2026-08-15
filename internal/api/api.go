// Package api exposes the shield use cases over HTTP.
package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"shield/internal/brief"
	"shield/internal/drive"
	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/probe"
	"shield/internal/report"
	"shield/internal/store"
	"shield/internal/sweep"
	"shield/internal/tally"
)

// Deps are the services the HTTP layer talks to.
type Deps struct {
	Store  *store.Store
	Drive  *drive.Service
	Tally  *tally.Service
	Brief  *brief.Service
	Sweep  *sweep.Service
	Probe  *probe.Runner
	Report *report.Service
	Logger *log.Logger
}

// Server is the shield HTTP handler.
type Server struct {
	deps Deps
	mux  *http.ServeMux
}

// NewServer wires the routes.
func NewServer(deps Deps) *Server {
	s := &Server{deps: deps, mux: http.NewServeMux()}
	s.routes()
	return s
}

// ServeHTTP implements http.Handler and turns panics into 500 responses.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			if s.deps.Logger != nil {
				s.deps.Logger.Printf("panic serving %s %s: %v", r.Method, r.URL.Path, rec)
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"code":   string(errs.CodeBusy),
				"detail": "internal error",
			})
		}
	}()
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)

	s.mux.HandleFunc("GET /api/machines", s.listMachines)
	s.mux.HandleFunc("GET /api/segments", s.listSegments)
	s.mux.HandleFunc("GET /api/reaches", s.listReaches)
	s.mux.HandleFunc("GET /api/shifts", s.listShifts)

	s.mux.HandleFunc("GET /api/drives", s.listDrives)
	s.mux.HandleFunc("GET /api/drives/{id}", s.getDrive)
	s.mux.HandleFunc("GET /api/drives/{id}/brief", s.getBrief)
	s.mux.HandleFunc("GET /api/drives/{id}/rings", s.listRings)
	s.mux.HandleFunc("GET /api/drives/{id}/rings/{number}", s.getRing)
	s.mux.HandleFunc("GET /api/drives/{id}/deviations", s.deviations)
	s.mux.HandleFunc("GET /api/drives/{id}/sweep", s.sweepDrive)
	s.mux.HandleFunc("POST /api/machines/{id}/drives", s.openDrive)
	s.mux.HandleFunc("POST /api/drives/{id}/rings", s.closeRing)
	s.mux.HandleFunc("POST /api/drives/{id}/pause", s.pause)
	s.mux.HandleFunc("POST /api/drives/{id}/resume", s.resume)
	s.mux.HandleFunc("POST /api/drives/{id}/probe", s.probeDrive)

	s.mux.HandleFunc("GET /api/report/overview", s.overview)
	s.mux.HandleFunc("GET /api/report/machines", s.machines)
	s.mux.HandleFunc("GET /api/report/yard", s.yard)
	s.mux.HandleFunc("GET /api/report/grounds", s.grounds)
	s.mux.HandleFunc("GET /api/report/reaches", s.reaches)
	s.mux.HandleFunc("GET /api/report/queue", s.queue)
	s.mux.HandleFunc("GET /api/report/briefs", s.briefs)
	s.mux.HandleFunc("GET /api/report/sweep", s.sweepAll)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) listMachines(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Store.ListMachines()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) listSegments(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Store.ListSegments()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) listReaches(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items := s.deps.Store.ListReaches(store.ReachFilter{
		Ground:     model.Ground(q.Get("ground")),
		Restricted: q.Get("restricted"),
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) listShifts(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Report.Shifts()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) listDrives(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	drives := s.deps.Store.ListDrives(store.DriveFilter{
		MachineID: q.Get("machine_id"),
		ReachID:   q.Get("reach_id"),
		State:     model.DriveState(q.Get("state")),
	})
	items := make([]DriveView, 0, len(drives))
	for _, one := range drives {
		items = append(items, s.driveView(one))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) getDrive(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Store.Drive(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.driveView(one))
}

func (s *Server) getBrief(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Brief.Of(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, briefView(one))
}

func (s *Server) listRings(w http.ResponseWriter, r *http.Request) {
	if _, err := s.deps.Store.Drive(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	items := s.deps.Store.Rings(r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) getRing(w http.ResponseWriter, r *http.Request) {
	number, err := strconv.Atoi(r.PathValue("number"))
	if err != nil {
		writeError(w, errs.New(errs.CodeBadRequest, "ring: %q is not a number", r.PathValue("number")))
		return
	}
	ring, err := s.deps.Store.Ring(r.PathValue("id"), number)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ring)
}

func (s *Server) deviations(w http.ResponseWriter, r *http.Request) {
	if _, err := s.deps.Store.Drive(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	width := 0
	if raw := r.URL.Query().Get("width"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, errs.New(errs.CodeBadRequest, "width: %q is not a number", raw))
			return
		}
		width = parsed
	}
	items, err := s.deps.Tally.ByDeviation(r.PathValue("id"), width)
	if err != nil {
		writeError(w, err)
		return
	}
	totals, err := s.deps.Tally.Sum(r.PathValue("id"), width)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "count": len(items), "totals": totals,
	})
}

func (s *Server) sweepDrive(w http.ResponseWriter, r *http.Request) {
	report, err := s.deps.Sweep.Run(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sweepView(report))
}

func (s *Server) openDrive(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ReachID string `json:"reach_id"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	one, err := s.deps.Drive.Open(r.PathValue("id"), req.ReachID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.driveView(one))
}

func (s *Server) closeRing(w http.ResponseWriter, r *http.Request) {
	ring, err := s.deps.Drive.CloseRing(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ring)
}

func (s *Server) pause(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Drive.Pause(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.driveView(one))
}

func (s *Server) resume(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Drive.Resume(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.driveView(one))
}

func (s *Server) probeDrive(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Rings int `json:"rings"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	// The round runs under the context of this request, so a client that hangs up
	// stops it.
	result, err := s.deps.Probe.Round(r.Context(), r.PathValue("id"), req.Rings)
	if err != nil {
		writeError(w, err)
		return
	}
	status := http.StatusOK
	if result.Code != "" {
		status = http.StatusMultiStatus
	}
	writeJSON(w, status, result)
}

func (s *Server) overview(w http.ResponseWriter, _ *http.Request) {
	overview := s.deps.Report.Overview()
	writeJSON(w, http.StatusOK, map[string]any{
		"machines":           overview.Machines,
		"idle_machines":      overview.IdleMachines,
		"worn_cutters":       overview.WornCutters,
		"drives":             overview.Drives,
		"open_drives":        overview.OpenDrives,
		"paused_drives":      overview.PausedDrives,
		"closed_drives":      overview.ClosedDrives,
		"rings":              overview.Rings,
		"planned_rings":      overview.PlannedRings,
		"over_tolerance":     overview.OverTolerance,
		"grout_litres":       overview.GroutLitres,
		"reaches":            overview.Reaches,
		"restricted_reaches": overview.RestrictedReaches,
		"segments":           overview.Segments,
		"pieces_left":        overview.PiecesLeft,
		"crew":               overview.Crew,
		"progress":           overview.Progress(),
	})
}

func (s *Server) machines(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Report.Machines()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) yard(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Report.Yard()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) grounds(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Report.Grounds()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) reaches(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Report.Reaches()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) queue(w http.ResponseWriter, _ *http.Request) {
	drives := s.deps.Report.Queue()
	items := make([]DriveView, 0, len(drives))
	for _, one := range drives {
		items = append(items, s.driveView(one))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) briefs(w http.ResponseWriter, _ *http.Request) {
	briefs := s.deps.Report.Briefs()
	items := make([]BriefView, 0, len(briefs))
	for _, one := range briefs {
		items = append(items, briefView(one))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) sweepAll(w http.ResponseWriter, _ *http.Request) {
	reports, err := s.deps.Sweep.RunAll()
	if err != nil {
		writeError(w, err)
		return
	}
	items := make([]SweepView, 0, len(reports))
	for _, one := range reports {
		items = append(items, sweepView(one))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func decode(r *http.Request, target any) error {
	if r.Body == nil {
		return errs.New(errs.CodeBadRequest, "decode body: empty body")
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return errs.New(errs.CodeBadRequest, "decode body: %v", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, err error) {
	writeJSON(w, StatusFor(err), map[string]string{
		"code":   string(errs.CodeOf(err)),
		"detail": err.Error(),
	})
}

// StatusFor maps a failure onto an HTTP status code.
func StatusFor(err error) int {
	switch {
	case err == nil:
		return http.StatusOK

	case errors.Is(err, errs.MachineNotFound),
		errors.Is(err, errs.DriveNotFound),
		errors.Is(err, errs.RingNotFound),
		errors.Is(err, errs.SegmentNotFound):
		return http.StatusNotFound

	case errors.Is(err, errs.DriveOpen):
		return http.StatusConflict

	case errors.Is(err, errs.MachineIdle),
		errors.Is(err, errs.DriveClosed),
		errors.Is(err, errs.RingOutOfTurn),
		errors.Is(err, errs.SegmentShort),
		errors.Is(err, errs.SegmentMismatch),
		errors.Is(err, errs.GroutShort),
		errors.Is(err, errs.CutterWorn),
		errors.Is(err, errs.GroundUnsafe):
		return http.StatusUnprocessableEntity

	case errors.Is(err, errs.BadRequest):
		return http.StatusBadRequest
	case errors.Is(err, errs.Cancelled):
		return http.StatusRequestTimeout
	case errors.Is(err, errs.Busy):
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
