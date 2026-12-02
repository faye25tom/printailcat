package printer

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/OpenPrinting/goipp"
	"github.com/faye25tom/printailcat/internal/config"
)

const maxJobHistory = 200

// Manager aggregates OS printers, LAN-discovered printers, and manual printers,
// and dispatches print jobs while recording job history.
type Manager struct {
	cfgStore *config.Store

	mu          sync.RWMutex
	lanPrinters []PrinterInfo
	osPrinters  []PrinterInfo
	jobs        []PrintJob
	onChange    func()
}

// NewManager constructs a printer Manager backed by cfgStore.
func NewManager(cfgStore *config.Store) *Manager {
	return &Manager{
		cfgStore: cfgStore,
	}
}

// SetOnChange registers a callback invoked when printer lists or jobs update.
func (m *Manager) SetOnChange(fn func()) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

func (m *Manager) notify() {
	m.mu.RLock()
	fn := m.onChange
	m.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

// RefreshOS re-enumerates OS-installed printers (USB, Windows SMB shared, CUPS).
func (m *Manager) RefreshOS() error {
	list, err := EnumOSPrinters()
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.osPrinters = list
	m.mu.Unlock()
	m.notify()
	return nil
}

// SetLANPrinters updates the set of printers discovered via LAN mDNS.
func (m *Manager) SetLANPrinters(list []PrinterInfo) {
	m.mu.Lock()
	m.lanPrinters = append([]PrinterInfo(nil), list...)
	m.mu.Unlock()
	m.notify()
}

// ListPrinters returns all known local/LAN/manual printers with sharing state applied.
func (m *Manager) ListPrinters() []PrinterInfo {
	snap := m.cfgStore.Snapshot()

	m.mu.RLock()
	osList := append([]PrinterInfo(nil), m.osPrinters...)
	lanList := append([]PrinterInfo(nil), m.lanPrinters...)
	m.mu.RUnlock()

	seen := make(map[string]bool)
	all := make([]PrinterInfo, 0)

	add := func(p PrinterInfo) {
		if seen[p.ID] {
			return
		}
		seen[p.ID] = true
		if snap.DisabledPrinters[p.ID] {
			p.Enabled = false
		} else {
			p.Enabled = true
		}
		all = append(all, p)
	}

	for _, p := range osList {
		add(p)
	}
	for _, p := range lanList {
		add(p)
	}
	for _, mp := range snap.ManualPrinters {
		kind := KindLANIPP
		protocols := []string{"ipp"}
		formats := []string{"application/pdf", "image/jpeg", "image/png", "application/octet-stream"}
		if strings.EqualFold(mp.Protocol, "raw") {
			kind = KindLANRAW
			protocols = []string{"raw"}
		}
		rp := mp.ResourcePath
		if rp == "" && kind == KindLANIPP {
			rp = "/ipp/print"
		}
		id := mp.ID
		if id == "" {
			id = DeterministicID(kind, fmt.Sprintf("%s:%d%s", mp.Host, mp.Port, rp))
		}
		add(PrinterInfo{
			ID:              id,
			Name:            mp.Name,
			Kind:            kind,
			Status:          "idle",
			Enabled:         true,
			Manual:          true,
			TargetHost:      mp.Host,
			TargetPort:      mp.Port,
			ResourcePath:    rp,
			Protocols:       protocols,
			Formats:         formats,
			ColorSupported:  true,
			DuplexSupported: true,
		})
	}

	sort.Slice(all, func(i, j int) bool {
		if all[i].IsDefault != all[j].IsDefault {
			return all[i].IsDefault
		}
		return strings.ToLower(all[i].Name) < strings.ToLower(all[j].Name)
	})
	return all
}

// GetPrinter looks up a printer by ID.
func (m *Manager) GetPrinter(id string) (PrinterInfo, bool) {
	for _, p := range m.ListPrinters() {
		if p.ID == id {
			return p, true
		}
	}
	return PrinterInfo{}, false
}

// ListJobs returns recent print jobs (newest first).
func (m *Manager) ListJobs() []PrintJob {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]PrintJob, len(m.jobs))
	for i := range m.jobs {
		out[i] = m.jobs[len(m.jobs)-1-i]
	}
	return out
}

// RecordOutgoingJob appends a client-side submitted job to history.
func (m *Manager) RecordOutgoingJob(job PrintJob) {
	m.upsertJob(job)
}

func (m *Manager) upsertJob(job PrintJob) {
	m.mu.Lock()
	found := false
	for i := range m.jobs {
		if m.jobs[i].ID == job.ID {
			m.jobs[i] = job
			found = true
			break
		}
	}
	if !found {
		m.jobs = append(m.jobs, job)
		if len(m.jobs) > maxJobHistory {
			m.jobs = m.jobs[len(m.jobs)-maxJobHistory:]
		}
	}
	m.mu.Unlock()
	m.notify()
}

// SubmitJob executes a print job against the target local or LAN printer.
func (m *Manager) SubmitJob(ctx context.Context, printerID, source, direction string, data []byte, opts PrintOptions) (PrintJob, error) {
	p, ok := m.GetPrinter(printerID)
	if !ok {
		return PrintJob{}, fmt.Errorf("printer %q not found", printerID)
	}
	if !p.Enabled && direction == "incoming" {
		return PrintJob{}, fmt.Errorf("printer %q is disabled for sharing", p.Name)
	}

	opts = NormalizeOptions(opts)
	format := DetectFormat(opts.Format, data)
	now := time.Now().UTC()
	job := PrintJob{
		ID:          newJobID(),
		PrinterID:   p.ID,
		PrinterName: p.Name,
		JobName:     opts.JobName,
		Source:      source,
		Direction:   direction,
		Format:      format,
		SizeBytes:   int64(len(data)),
		Status:      "rendering",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	m.upsertJob(job)

	var pages int
	var err error
	switch p.Kind {
	case KindUSBLocal, KindWindowsShared, KindCUPS:
		job.Status = "printing"
		job.UpdatedAt = time.Now().UTC()
		m.upsertJob(job)
		pages, err = ExecuteOSPrint(ctx, p, data, opts)
	case KindLANIPP:
		job.Status = "printing"
		job.UpdatedAt = time.Now().UTC()
		m.upsertJob(job)
		pages = 1
		err = submitLANIPP(ctx, p, data, opts, format)
	case KindLANRAW:
		job.Status = "printing"
		job.UpdatedAt = time.Now().UTC()
		m.upsertJob(job)
		pages = 1
		err = submitLANRAW(ctx, p, data)
	default:
		err = fmt.Errorf("unsupported printer kind %q", p.Kind)
	}

	job.Pages = pages
	job.UpdatedAt = time.Now().UTC()
	if err != nil {
		job.Status = "failed"
		job.Error = err.Error()
	} else {
		job.Status = "completed"
	}
	m.upsertJob(job)
	return job, err
}

// SubmitRawJob forwards pre-rendered vendor driver bytes from a RAW TCP stream
// or automatically renders PDF/image payloads delivered via zero-driver PDF ports,
// while blocking incompatible XPS/PWG-Raster streams from causing garbled output.
func (m *Manager) SubmitRawJob(ctx context.Context, printerID, source string, data []byte) (PrintJob, error) {
	p, ok := m.GetPrinter(printerID)
	if !ok {
		return PrintJob{}, fmt.Errorf("printer %q not found", printerID)
	}
	if !p.Enabled {
		return PrintJob{}, fmt.Errorf("printer %q is disabled for sharing", p.Name)
	}

	detected, payload := classifyRawStream(data)
	headLen := len(data)
	if headLen > 16 {
		headLen = 16
	}
	log.Printf("host raw job on %q from %s: %d bytes, detected=%s, head=%x", p.Name, source, len(data), detected, data[:headLen])

	now := time.Now().UTC()
	job := PrintJob{
		ID:          newJobID(),
		PrinterID:   p.ID,
		PrinterName: p.Name,
		JobName:     "本机驱动打印任务",
		Source:      source,
		Direction:   "incoming",
		Format:      "application/octet-stream",
		SizeBytes:   int64(len(data)),
		Status:      "printing",
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	isRenderable := detected == "application/pdf" || strings.HasPrefix(detected, "image/")
	if isRenderable {
		job.Format = detected
		job.JobName = "本机打印机任务 (PDF/图像)"
		job.Status = "rendering"
	}
	m.upsertJob(job)

	pages := 1
	var err error

	if isRenderable {
		opts := NormalizeOptions(PrintOptions{
			JobName: job.JobName,
			Format:  detected,
		})
		switch p.Kind {
		case KindUSBLocal, KindWindowsShared, KindCUPS:
			job.Status = "printing"
			job.UpdatedAt = time.Now().UTC()
			m.upsertJob(job)
			pages, err = ExecuteOSPrint(ctx, p, payload, opts)
		case KindLANIPP:
			err = submitLANIPP(ctx, p, payload, opts, detected)
		case KindLANRAW:
			err = submitLANRAW(ctx, p, data)
		default:
			err = fmt.Errorf("unsupported printer kind %q", p.Kind)
		}
	} else if (detected == "unsupported/xps" || detected == "unsupported/raster") && p.Kind != KindLANRAW {
		if detected == "unsupported/xps" {
			err = errors.New("检测到客户端发送了 XPS/OpenXPS 数据，直接 RAW 输出会导致乱码。请在客户端将本机打印机改用「免驱通用模式 (Microsoft Print To PDF)」，或安装与主机一致的原厂驱动。")
		} else {
			err = errors.New("检测到客户端发送了 PWG/URF 光栅数据（常见于把 Microsoft IPP Class Driver 绑定到 RAW 端口），直接输出会导致乱码。请改用「免驱通用模式 (Microsoft Print To PDF)」或安装原厂驱动。")
		}
	} else {
		switch p.Kind {
		case KindUSBLocal, KindWindowsShared, KindCUPS:
			err = ExecuteOSRawPrint(ctx, p, payload, job.JobName)
		case KindLANRAW:
			err = submitLANRAW(ctx, p, data)
		default:
			err = fmt.Errorf("RAW mode is not supported for printer kind %q", p.Kind)
		}
	}

	job.Pages = pages
	job.UpdatedAt = time.Now().UTC()
	if err != nil {
		job.Status = "failed"
		job.Error = err.Error()
	} else {
		job.Status = "completed"
	}
	m.upsertJob(job)
	return job, err
}

func classifyRawStream(data []byte) (string, []byte) {
	if len(data) == 0 {
		return "raw", data
	}
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		return "application/pdf", data
	}

	// Handle PJL-wrapped PDF streams sometimes emitted by Windows PDF/Universal drivers.
	scanLimit := len(data)
	if scanLimit > 4096 {
		scanLimit = 4096
	}
	if idx := bytes.Index(data[:scanLimit], []byte("%PDF-")); idx > 0 {
		trimmed := data[idx:]
		if eofIdx := bytes.LastIndex(trimmed, []byte("%%EOF")); eofIdx >= 0 {
			end := eofIdx + len("%%EOF")
			for end < len(trimmed) && (trimmed[end] == '\r' || trimmed[end] == '\n') {
				end++
			}
			if bytes.Contains(trimmed[end:], []byte("\x1b%-12345X")) {
				trimmed = trimmed[:end]
			}
		}
		return "application/pdf", trimmed
	}

	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return "image/png", data
	}
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "image/jpeg", data
	}
	if bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")) {
		return "image/gif", data
	}
	if bytes.HasPrefix(data, []byte("BM")) {
		return "image/bmp", data
	}
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return "unsupported/xps", nil
	}
	if bytes.HasPrefix(data, []byte("RaS2")) || bytes.HasPrefix(data, []byte("UNIRAST")) {
		return "unsupported/raster", nil
	}
	return "raw", data
}

func submitLANIPP(ctx context.Context, p PrinterInfo, data []byte, opts PrintOptions, format string) error {
	path := p.ResourcePath
	if path == "" {
		path = "/ipp/print"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	targetURL := fmt.Sprintf("http://%s:%d%s", p.TargetHost, p.TargetPort, path)
	printerURI := fmt.Sprintf("ipp://%s:%d%s", p.TargetHost, p.TargetPort, path)

	reqMsg := goipp.NewRequest(goipp.DefaultVersion, goipp.OpPrintJob, 1)
	reqMsg.Operation.Add(goipp.MakeAttribute("attributes-charset", goipp.TagCharset, goipp.String("utf-8")))
	reqMsg.Operation.Add(goipp.MakeAttribute("attributes-natural-language", goipp.TagLanguage, goipp.String("en-us")))
	reqMsg.Operation.Add(goipp.MakeAttribute("printer-uri", goipp.TagURI, goipp.String(printerURI)))
	reqMsg.Operation.Add(goipp.MakeAttribute("job-name", goipp.TagName, goipp.String(opts.JobName)))
	reqMsg.Operation.Add(goipp.MakeAttribute("document-format", goipp.TagMimeType, goipp.String(format)))
	reqMsg.Job.Add(goipp.MakeAttribute("copies", goipp.TagInteger, goipp.Integer(opts.Copies)))
	if opts.Duplex != "" {
		reqMsg.Job.Add(goipp.MakeAttribute("sides", goipp.TagKeyword, goipp.String(opts.Duplex)))
	}
	if opts.ColorMode != "" {
		reqMsg.Job.Add(goipp.MakeAttribute("print-color-mode", goipp.TagKeyword, goipp.String(opts.ColorMode)))
	}

	var body bytes.Buffer
	if err := reqMsg.Encode(&body); err != nil {
		return fmt.Errorf("encode IPP Print-Job: %w", err)
	}
	body.Write(data)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, &body)
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", goipp.ContentType)

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("send IPP Print-Job: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("IPP HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	ippResp := &goipp.Message{}
	if err := ippResp.Decode(resp.Body); err != nil {
		return fmt.Errorf("decode IPP response: %w", err)
	}
	status := goipp.Status(ippResp.Code)
	if status >= 0x0400 {
		return fmt.Errorf("IPP error status: %s", status.String())
	}
	return nil
}

func submitLANRAW(ctx context.Context, p PrinterInfo, data []byte) error {
	d := net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(p.TargetHost, fmt.Sprint(p.TargetPort)))
	if err != nil {
		return fmt.Errorf("dial RAW printer: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	if _, err := io.Copy(conn, bytes.NewReader(data)); err != nil {
		return errors.Join(errors.New("write RAW print data"), err)
	}
	return nil
}

func newJobID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
