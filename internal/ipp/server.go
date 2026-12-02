package ipp

import (
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/OpenPrinting/goipp"
	"github.com/faye25tom/printailcat/internal/printer"
)

const maxDocumentSize = 128 << 20 // 128 MiB

type jobRecord struct {
	ID         int32
	PrinterID  string
	Name       string
	User       string
	Format     string
	State      int32 // 3=pending, 5=processing, 9=completed, 8=aborted, 7=canceled
	Options    printer.PrintOptions
	CreatedAt  time.Time
	Documented bool
}

// VirtualServer exposes an OS or virtual printer as an IPP Everywhere 2.0 endpoint.
type VirtualServer struct {
	printerID string
	manager   *printer.Manager
	sourceFn  func(*http.Request) string

	nextJobID atomic.Int32
	mu        sync.Mutex
	jobs      map[int32]*jobRecord
}

// NewVirtualServer creates an IPP Everywhere server backed by printer.Manager.
func NewVirtualServer(printerID string, manager *printer.Manager, sourceFn func(*http.Request) string) *VirtualServer {
	s := &VirtualServer{
		printerID: printerID,
		manager:   manager,
		sourceFn:  sourceFn,
		jobs:      make(map[int32]*jobRecord),
	}
	s.nextJobID.Store(1)
	return s
}

// ServeHTTP handles IPP POST requests as well as simple GET health checks.
func (s *VirtualServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		p, ok := s.manager.GetPrinter(s.printerID)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = fmt.Fprintf(w, "Printailcat Virtual IPP Everywhere Printer: %s (%s)\n", p.Name, p.Status)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	req := &goipp.Message{}
	if err := req.Decode(r.Body); err != nil {
		log.Printf("ipp: decode error: %v", err)
		http.Error(w, "Bad IPP Request", http.StatusBadRequest)
		return
	}

	p, ok := s.manager.GetPrinter(s.printerID)
	if !ok {
		writeIPPResponse(w, goipp.NewResponse(req.Version, goipp.StatusErrorNotFound, req.RequestID))
		return
	}

	var resp *goipp.Message
	switch goipp.Op(req.Code) {
	case goipp.OpGetPrinterAttributes:
		resp = s.handleGetPrinterAttributes(r, req, p)
	case goipp.OpValidateJob:
		resp = s.handleValidateJob(req)
	case goipp.OpPrintJob:
		resp = s.handlePrintJob(r, req, p)
	case goipp.OpCreateJob:
		resp = s.handleCreateJob(r, req, p)
	case goipp.OpSendDocument:
		resp = s.handleSendDocument(r, req, p)
	case goipp.OpGetJobAttributes:
		resp = s.handleGetJobAttributes(r, req)
	case goipp.OpGetJobs:
		resp = s.handleGetJobs(r, req)
	case goipp.OpCancelJob:
		resp = s.handleCancelJob(req)
	default:
		resp = baseResponse(req.Version, goipp.StatusErrorOperationNotSupported, req.RequestID)
	}

	writeIPPResponse(w, resp)
}

func (s *VirtualServer) handleGetPrinterAttributes(r *http.Request, req *goipp.Message, p printer.PrinterInfo) *goipp.Message {
	resp := baseResponse(req.Version, goipp.StatusOk, req.RequestID)
	uri := printerURIForRequest(r, p.ID)
	uuid := deterministicPrinterUUID(p.ID)

	state := int32(3) // idle
	switch p.Status {
	case "printing":
		state = 4
	case "offline":
		state = 5
	}

	model := p.Driver
	if model == "" {
		model = "Printailcat Virtual IPP Printer"
	}

	resp.Printer.Add(goipp.MakeAttribute("printer-uri-supported", goipp.TagURI, goipp.String(uri)))
	resp.Printer.Add(goipp.MakeAttribute("uri-security-supported", goipp.TagKeyword, goipp.String("none")))
	resp.Printer.Add(goipp.MakeAttribute("uri-authentication-supported", goipp.TagKeyword, goipp.String("none")))
	resp.Printer.Add(goipp.MakeAttribute("printer-name", goipp.TagName, goipp.String(p.Name)))
	resp.Printer.Add(goipp.MakeAttribute("printer-info", goipp.TagText, goipp.String(p.Name)))
	resp.Printer.Add(goipp.MakeAttribute("printer-dns-sd-name", goipp.TagName, goipp.String(p.Name)))
	resp.Printer.Add(goipp.MakeAttribute("printer-make-and-model", goipp.TagText, goipp.String(model)))
	resp.Printer.Add(goipp.MakeAttribute("printer-location", goipp.TagText, goipp.String(p.Location)))
	resp.Printer.Add(goipp.MakeAttribute("printer-uuid", goipp.TagURI, goipp.String(uuid)))
	resp.Printer.Add(goipp.MakeAttribute("printer-state", goipp.TagEnum, goipp.Integer(state)))
	resp.Printer.Add(goipp.MakeAttribute("printer-state-reasons", goipp.TagKeyword, goipp.String("none")))
	resp.Printer.Add(goipp.MakeAttribute("printer-is-accepting-jobs", goipp.TagBoolean, goipp.Boolean(p.Enabled)))
	resp.Printer.Add(goipp.MakeAttribute("queued-job-count", goipp.TagInteger, goipp.Integer(0)))
	resp.Printer.Add(goipp.MakeAttribute("printer-up-time", goipp.TagInteger, goipp.Integer(int32(time.Now().Unix()&0x7fffffff))))
	resp.Printer.Add(goipp.MakeAttribute("charset-configured", goipp.TagCharset, goipp.String("utf-8")))
	resp.Printer.Add(goipp.MakeAttribute("charset-supported", goipp.TagCharset, goipp.String("utf-8")))
	resp.Printer.Add(goipp.MakeAttribute("natural-language-configured", goipp.TagLanguage, goipp.String("en-us")))
	resp.Printer.Add(goipp.MakeAttribute("generated-natural-language-supported", goipp.TagLanguage, goipp.String("en-us")))
	resp.Printer.Add(goipp.MakeAttr("ipp-versions-supported", goipp.TagKeyword, goipp.String("1.1"), goipp.String("2.0")))
	resp.Printer.Add(goipp.MakeAttr("operations-supported", goipp.TagEnum,
		goipp.Integer(goipp.OpPrintJob),
		goipp.Integer(goipp.OpValidateJob),
		goipp.Integer(goipp.OpCreateJob),
		goipp.Integer(goipp.OpSendDocument),
		goipp.Integer(goipp.OpCancelJob),
		goipp.Integer(goipp.OpGetJobAttributes),
		goipp.Integer(goipp.OpGetJobs),
		goipp.Integer(goipp.OpGetPrinterAttributes),
	))
	resp.Printer.Add(goipp.MakeAttr("document-format-default", goipp.TagMimeType, goipp.String("application/pdf")))
	resp.Printer.Add(goipp.MakeAttr("document-format-supported", goipp.TagMimeType,
		goipp.String("application/pdf"),
		goipp.String("image/jpeg"),
		goipp.String("image/png"),
		goipp.String("text/plain"),
		goipp.String("application/octet-stream"),
	))
	resp.Printer.Add(goipp.MakeAttr("pdl-override-supported", goipp.TagKeyword, goipp.String("attempted")))
	resp.Printer.Add(goipp.MakeAttr("compression-supported", goipp.TagKeyword, goipp.String("none")))
	resp.Printer.Add(goipp.MakeAttr("media-default", goipp.TagKeyword, goipp.String("iso_a4_210x297mm")))
	resp.Printer.Add(goipp.MakeAttr("media-supported", goipp.TagKeyword,
		goipp.String("iso_a4_210x297mm"),
		goipp.String("na_letter_8.5x11in"),
		goipp.String("iso_a5_148x210mm"),
	))
	resp.Printer.Add(goipp.MakeAttr("sides-default", goipp.TagKeyword, goipp.String("one-sided")))
	resp.Printer.Add(goipp.MakeAttr("sides-supported", goipp.TagKeyword,
		goipp.String("one-sided"),
		goipp.String("two-sided-long-edge"),
		goipp.String("two-sided-short-edge"),
	))
	resp.Printer.Add(goipp.MakeAttr("color-supported", goipp.TagBoolean, goipp.Boolean(p.ColorSupported)))
	resp.Printer.Add(goipp.MakeAttr("print-color-mode-default", goipp.TagKeyword, goipp.String("color")))
	resp.Printer.Add(goipp.MakeAttr("print-color-mode-supported", goipp.TagKeyword, goipp.String("color"), goipp.String("monochrome")))
	resp.Printer.Add(goipp.MakeAttribute("copies-default", goipp.TagInteger, goipp.Integer(1)))
	resp.Printer.Add(goipp.MakeAttribute("copies-supported", goipp.TagRange, goipp.Range{Lower: 1, Upper: 99}))
	resp.Printer.Add(goipp.MakeAttribute("orientation-requested-default", goipp.TagEnum, goipp.Integer(3)))
	resp.Printer.Add(goipp.MakeAttr("orientation-requested-supported", goipp.TagEnum, goipp.Integer(3), goipp.Integer(4)))
	resp.Printer.Add(goipp.MakeAttribute("print-quality-default", goipp.TagEnum, goipp.Integer(4)))
	resp.Printer.Add(goipp.MakeAttr("print-quality-supported", goipp.TagEnum, goipp.Integer(3), goipp.Integer(4), goipp.Integer(5)))
	resp.Printer.Add(goipp.MakeAttribute("printer-resolution-default", goipp.TagResolution, goipp.Resolution{Xres: 300, Yres: 300, Units: goipp.UnitsDpi}))
	resp.Printer.Add(goipp.MakeAttribute("printer-resolution-supported", goipp.TagResolution, goipp.Resolution{Xres: 300, Yres: 300, Units: goipp.UnitsDpi}))
	resp.Printer.Add(goipp.MakeAttribute("printer-icons", goipp.TagURI, goipp.String(uri)))
	return resp
}

func (s *VirtualServer) handleValidateJob(req *goipp.Message) *goipp.Message {
	return baseResponse(req.Version, goipp.StatusOk, req.RequestID)
}

func (s *VirtualServer) handlePrintJob(r *http.Request, req *goipp.Message, p printer.PrinterInfo) *goipp.Message {
	data, err := io.ReadAll(io.LimitReader(r.Body, maxDocumentSize))
	if err != nil {
		return baseResponse(req.Version, goipp.StatusErrorInternal, req.RequestID)
	}
	opts := extractPrintOptions(req)
	id := s.nextJobID.Add(1)
	rec := &jobRecord{
		ID:         id,
		PrinterID:  p.ID,
		Name:       opts.JobName,
		User:       firstStringAttr(req.Operation, "requesting-user-name", "remote"),
		Format:     opts.Format,
		State:      5, // processing
		Options:    opts,
		CreatedAt:  time.Now().UTC(),
		Documented: true,
	}
	s.mu.Lock()
	s.jobs[id] = rec
	s.mu.Unlock()

	source := s.resolveSource(r)
	if _, err := s.manager.SubmitJob(r.Context(), p.ID, source, "incoming", data, opts); err != nil {
		s.setJobState(id, 8) // aborted
		return baseResponse(req.Version, goipp.StatusErrorInternal, req.RequestID)
	}
	s.setJobState(id, 9) // completed

	resp := baseResponse(req.Version, goipp.StatusOk, req.RequestID)
	addJobAttrs(resp, r, p.ID, rec)
	return resp
}

func (s *VirtualServer) handleCreateJob(r *http.Request, req *goipp.Message, p printer.PrinterInfo) *goipp.Message {
	opts := extractPrintOptions(req)
	id := s.nextJobID.Add(1)
	rec := &jobRecord{
		ID:        id,
		PrinterID: p.ID,
		Name:      opts.JobName,
		User:      firstStringAttr(req.Operation, "requesting-user-name", "remote"),
		Format:    opts.Format,
		State:     3, // pending
		Options:   opts,
		CreatedAt: time.Now().UTC(),
	}
	s.mu.Lock()
	s.jobs[id] = rec
	s.mu.Unlock()

	resp := baseResponse(req.Version, goipp.StatusOk, req.RequestID)
	addJobAttrs(resp, r, p.ID, rec)
	return resp
}

func (s *VirtualServer) handleSendDocument(r *http.Request, req *goipp.Message, p printer.PrinterInfo) *goipp.Message {
	jobID := int32(firstIntAttr(req.Operation, "job-id", 0))
	s.mu.Lock()
	rec, ok := s.jobs[jobID]
	s.mu.Unlock()
	if !ok {
		return baseResponse(req.Version, goipp.StatusErrorNotFound, req.RequestID)
	}

	data, err := io.ReadAll(io.LimitReader(r.Body, maxDocumentSize))
	if err != nil {
		return baseResponse(req.Version, goipp.StatusErrorInternal, req.RequestID)
	}

	opts := rec.Options
	if fmtHint := firstStringAttr(req.Operation, "document-format", ""); fmtHint != "" {
		opts.Format = fmtHint
	}

	if len(data) > 0 {
		s.setJobState(jobID, 5)
		source := s.resolveSource(r)
		if _, err := s.manager.SubmitJob(r.Context(), p.ID, source, "incoming", data, opts); err != nil {
			s.setJobState(jobID, 8)
			return baseResponse(req.Version, goipp.StatusErrorInternal, req.RequestID)
		}
	}
	s.setJobState(jobID, 9)

	resp := baseResponse(req.Version, goipp.StatusOk, req.RequestID)
	addJobAttrs(resp, r, p.ID, rec)
	return resp
}

func (s *VirtualServer) handleGetJobAttributes(r *http.Request, req *goipp.Message) *goipp.Message {
	jobID := int32(firstIntAttr(req.Operation, "job-id", 0))
	s.mu.Lock()
	rec, ok := s.jobs[jobID]
	var cp jobRecord
	if ok {
		cp = *rec
	}
	s.mu.Unlock()
	if !ok {
		return baseResponse(req.Version, goipp.StatusErrorNotFound, req.RequestID)
	}
	resp := baseResponse(req.Version, goipp.StatusOk, req.RequestID)
	addJobAttrs(resp, r, cp.PrinterID, &cp)
	return resp
}

func (s *VirtualServer) handleGetJobs(r *http.Request, req *goipp.Message) *goipp.Message {
	resp := baseResponse(req.Version, goipp.StatusOk, req.RequestID)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rec := range s.jobs {
		var attrs goipp.Attributes
		attrs.Add(goipp.MakeAttribute("job-id", goipp.TagInteger, goipp.Integer(rec.ID)))
		attrs.Add(goipp.MakeAttribute("job-uri", goipp.TagURI, goipp.String(fmt.Sprintf("%s/jobs/%d", printerURIForRequest(r, rec.PrinterID), rec.ID))))
		attrs.Add(goipp.MakeAttribute("job-state", goipp.TagEnum, goipp.Integer(rec.State)))
		attrs.Add(goipp.MakeAttribute("job-state-reasons", goipp.TagKeyword, goipp.String("none")))
		attrs.Add(goipp.MakeAttribute("job-name", goipp.TagName, goipp.String(rec.Name)))
		resp.Groups.Add(goipp.Group{Tag: goipp.TagJobGroup, Attrs: attrs})
	}
	if len(resp.Groups) == 0 {
		return baseResponse(req.Version, goipp.StatusOk, req.RequestID)
	}
	// Prepend operation group when using explicit Groups.
	opGrp := goipp.Group{Tag: goipp.TagOperationGroup, Attrs: resp.Operation}
	resp.Groups = append(goipp.Groups{opGrp}, resp.Groups...)
	return resp
}

func (s *VirtualServer) handleCancelJob(req *goipp.Message) *goipp.Message {
	jobID := int32(firstIntAttr(req.Operation, "job-id", 0))
	s.mu.Lock()
	rec, ok := s.jobs[jobID]
	if ok {
		rec.State = 7
	}
	s.mu.Unlock()
	if !ok {
		return baseResponse(req.Version, goipp.StatusErrorNotFound, req.RequestID)
	}
	return baseResponse(req.Version, goipp.StatusOk, req.RequestID)
}

func (s *VirtualServer) setJobState(id, state int32) {
	s.mu.Lock()
	if rec, ok := s.jobs[id]; ok {
		rec.State = state
	}
	s.mu.Unlock()
}

func (s *VirtualServer) resolveSource(r *http.Request) string {
	if s.sourceFn != nil {
		if v := s.sourceFn(r); v != "" {
			return v
		}
	}
	return "IPP Client"
}

func baseResponse(v goipp.Version, status goipp.Status, reqID uint32) *goipp.Message {
	if v == 0 {
		v = goipp.DefaultVersion
	}
	resp := goipp.NewResponse(v, status, reqID)
	resp.Operation.Add(goipp.MakeAttribute("attributes-charset", goipp.TagCharset, goipp.String("utf-8")))
	resp.Operation.Add(goipp.MakeAttribute("attributes-natural-language", goipp.TagLanguage, goipp.String("en-us")))
	return resp
}

func addJobAttrs(resp *goipp.Message, r *http.Request, printerID string, rec *jobRecord) {
	uri := fmt.Sprintf("%s/jobs/%d", printerURIForRequest(r, printerID), rec.ID)
	resp.Job.Add(goipp.MakeAttribute("job-id", goipp.TagInteger, goipp.Integer(rec.ID)))
	resp.Job.Add(goipp.MakeAttribute("job-uri", goipp.TagURI, goipp.String(uri)))
	resp.Job.Add(goipp.MakeAttribute("job-state", goipp.TagEnum, goipp.Integer(rec.State)))
	resp.Job.Add(goipp.MakeAttribute("job-state-reasons", goipp.TagKeyword, goipp.String("none")))
	resp.Job.Add(goipp.MakeAttribute("job-name", goipp.TagName, goipp.String(rec.Name)))
}

func writeIPPResponse(w http.ResponseWriter, resp *goipp.Message) {
	w.Header().Set("Content-Type", goipp.ContentType)
	w.WriteHeader(http.StatusOK)
	if err := resp.Encode(w); err != nil {
		log.Printf("ipp: encode error: %v", err)
	}
}

func printerURIForRequest(r *http.Request, printerID string) string {
	host := r.Host
	if host == "" {
		host = "localhost"
	}
	path := r.URL.Path
	if path == "" || path == "/" {
		path = "/ipp/print"
	}
	_ = printerID
	return fmt.Sprintf("ipp://%s%s", host, path)
}

func deterministicPrinterUUID(printerID string) string {
	sum := sha256.Sum256([]byte("printailcat:" + printerID))
	return fmt.Sprintf("urn:uuid:%08x-%04x-%04x-%04x-%012x",
		sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func extractPrintOptions(req *goipp.Message) printer.PrintOptions {
	opts := printer.PrintOptions{
		JobName:     firstStringAttr(req.Operation, "job-name", "Remote Print Job"),
		Format:      firstStringAttr(req.Operation, "document-format", "application/pdf"),
		Copies:      firstIntAttr(req.Job, "copies", 1),
		Duplex:      firstStringAttr(req.Job, "sides", "one-sided"),
		ColorMode:   firstStringAttr(req.Job, "print-color-mode", "color"),
		Media:       firstStringAttr(req.Job, "media", "iso_a4_210x297mm"),
		Orientation: "portrait",
	}
	if orient := firstIntAttr(req.Job, "orientation-requested", 3); orient == 4 || orient == 5 {
		opts.Orientation = "landscape"
	}
	return printer.NormalizeOptions(opts)
}

func firstStringAttr(attrs goipp.Attributes, name, fallback string) string {
	for _, a := range attrs {
		if strings.EqualFold(a.Name, name) && len(a.Values) > 0 {
			return a.Values[0].V.String()
		}
	}
	return fallback
}

func firstIntAttr(attrs goipp.Attributes, name string, fallback int) int {
	for _, a := range attrs {
		if strings.EqualFold(a.Name, name) && len(a.Values) > 0 {
			if iv, ok := a.Values[0].V.(goipp.Integer); ok {
				return int(iv)
			}
		}
	}
	return fallback
}
