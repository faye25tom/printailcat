package ipp

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/OpenPrinting/goipp"
	"github.com/faye25tom/printailcat/internal/config"
	"github.com/faye25tom/printailcat/internal/printer"
)

func TestVirtualIPPServerLifecycle(t *testing.T) {
	store, err := config.LoadOrCreateAt(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatalf("LoadOrCreateAt: %v", err)
	}
	mgr := printer.NewManager(store)

	// Start a dummy TCP RAW printer so SubmitJob succeeds cross-platform without physical hardware.
	rawLn, err := netListenLocalhost()
	if err != nil {
		t.Fatalf("listen dummy printer: %v", err)
	}
	defer rawLn.Close()
	received := make(chan []byte, 1)
	go func() {
		conn, err := rawLn.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(conn)
		received <- buf.Bytes()
	}()

	host, port := splitAddr(rawLn.Addr().String())
	if err := store.Update(func(c *config.Config) error {
		c.ManualPrinters = append(c.ManualPrinters, config.ManualPrinter{
			ID:       "test-printer-1",
			Name:     "Test Virtual Printer",
			Host:     host,
			Port:     port,
			Protocol: "raw",
		})
		return nil
	}); err != nil {
		t.Fatalf("add manual printer: %v", err)
	}

	srv := NewVirtualServer("test-printer-1", mgr, nil)
	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 1. Get-Printer-Attributes
	reqAttrs := goipp.NewRequest(goipp.DefaultVersion, goipp.OpGetPrinterAttributes, 100)
	reqAttrs.Operation.Add(goipp.MakeAttribute("attributes-charset", goipp.TagCharset, goipp.String("utf-8")))
	reqAttrs.Operation.Add(goipp.MakeAttribute("attributes-natural-language", goipp.TagLanguage, goipp.String("en-us")))
	reqAttrs.Operation.Add(goipp.MakeAttribute("printer-uri", goipp.TagURI, goipp.String(ts.URL+"/ipp/print")))

	respAttrs := doIPP(t, ts.URL+"/ipp/print", reqAttrs, nil)
	if goipp.Status(respAttrs.Code) != goipp.StatusOk {
		t.Fatalf("Get-Printer-Attributes failed: %s", goipp.Status(respAttrs.Code))
	}
	if name := firstStringAttr(respAttrs.Printer, "printer-name", ""); name != "Test Virtual Printer" {
		t.Fatalf("unexpected printer-name: %q", name)
	}

	// 2. Validate-Job
	reqVal := goipp.NewRequest(goipp.DefaultVersion, goipp.OpValidateJob, 101)
	reqVal.Operation.Add(goipp.MakeAttribute("attributes-charset", goipp.TagCharset, goipp.String("utf-8")))
	reqVal.Operation.Add(goipp.MakeAttribute("attributes-natural-language", goipp.TagLanguage, goipp.String("en-us")))
	reqVal.Operation.Add(goipp.MakeAttribute("printer-uri", goipp.TagURI, goipp.String(ts.URL+"/ipp/print")))
	respVal := doIPP(t, ts.URL+"/ipp/print", reqVal, nil)
	if goipp.Status(respVal.Code) != goipp.StatusOk {
		t.Fatalf("Validate-Job failed: %s", goipp.Status(respVal.Code))
	}

	// 3. Create-Job + Send-Document
	reqCreate := goipp.NewRequest(goipp.DefaultVersion, goipp.OpCreateJob, 102)
	reqCreate.Operation.Add(goipp.MakeAttribute("attributes-charset", goipp.TagCharset, goipp.String("utf-8")))
	reqCreate.Operation.Add(goipp.MakeAttribute("attributes-natural-language", goipp.TagLanguage, goipp.String("en-us")))
	reqCreate.Operation.Add(goipp.MakeAttribute("printer-uri", goipp.TagURI, goipp.String(ts.URL+"/ipp/print")))
	reqCreate.Operation.Add(goipp.MakeAttribute("job-name", goipp.TagName, goipp.String("TwoStepDoc")))
	respCreate := doIPP(t, ts.URL+"/ipp/print", reqCreate, nil)
	if goipp.Status(respCreate.Code) != goipp.StatusOk {
		t.Fatalf("Create-Job failed: %s", goipp.Status(respCreate.Code))
	}
	jobID := firstIntAttr(respCreate.Job, "job-id", 0)
	if jobID <= 0 {
		t.Fatalf("expected positive job-id, got %d", jobID)
	}

	reqSend := goipp.NewRequest(goipp.DefaultVersion, goipp.OpSendDocument, 103)
	reqSend.Operation.Add(goipp.MakeAttribute("attributes-charset", goipp.TagCharset, goipp.String("utf-8")))
	reqSend.Operation.Add(goipp.MakeAttribute("attributes-natural-language", goipp.TagLanguage, goipp.String("en-us")))
	reqSend.Operation.Add(goipp.MakeAttribute("printer-uri", goipp.TagURI, goipp.String(ts.URL+"/ipp/print")))
	reqSend.Operation.Add(goipp.MakeAttribute("job-id", goipp.TagInteger, goipp.Integer(jobID)))
	reqSend.Operation.Add(goipp.MakeAttribute("last-document", goipp.TagBoolean, goipp.Boolean(true)))
	payload := []byte("HELLO_IPP_PAYLOAD")
	respSend := doIPP(t, ts.URL+"/ipp/print", reqSend, payload)
	if goipp.Status(respSend.Code) != goipp.StatusOk {
		t.Fatalf("Send-Document failed: %s", goipp.Status(respSend.Code))
	}

	got := <-received
	if !bytes.Equal(got, payload) {
		t.Fatalf("RAW printer received %q, want %q", got, payload)
	}

	// 4. Get-Job-Attributes
	reqJob := goipp.NewRequest(goipp.DefaultVersion, goipp.OpGetJobAttributes, 104)
	reqJob.Operation.Add(goipp.MakeAttribute("attributes-charset", goipp.TagCharset, goipp.String("utf-8")))
	reqJob.Operation.Add(goipp.MakeAttribute("attributes-natural-language", goipp.TagLanguage, goipp.String("en-us")))
	reqJob.Operation.Add(goipp.MakeAttribute("printer-uri", goipp.TagURI, goipp.String(ts.URL+"/ipp/print")))
	reqJob.Operation.Add(goipp.MakeAttribute("job-id", goipp.TagInteger, goipp.Integer(jobID)))
	respJob := doIPP(t, ts.URL+"/ipp/print", reqJob, nil)
	if goipp.Status(respJob.Code) != goipp.StatusOk {
		t.Fatalf("Get-Job-Attributes failed: %s", goipp.Status(respJob.Code))
	}
	if st := firstIntAttr(respJob.Job, "job-state", 0); st != 9 {
		t.Fatalf("expected completed job-state=9, got %d", st)
	}
}

func doIPP(t *testing.T, url string, msg *goipp.Message, payload []byte) *goipp.Message {
	t.Helper()
	var buf bytes.Buffer
	if err := msg.Encode(&buf); err != nil {
		t.Fatalf("Encode IPP: %v", err)
	}
	buf.Write(payload)
	resp, err := http.Post(url, goipp.ContentType, &buf)
	if err != nil {
		t.Fatalf("HTTP Post IPP: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected HTTP status: %d", resp.StatusCode)
	}
	out := &goipp.Message{}
	if err := out.Decode(resp.Body); err != nil {
		t.Fatalf("Decode IPP response: %v", err)
	}
	return out
}

func netListenLocalhost() (net.Listener, error) {
	return net.Listen("tcp", "127.0.0.1:0")
}

func splitAddr(addr string) (string, int) {
	h, pStr, _ := net.SplitHostPort(addr)
	p, _ := strconv.Atoi(pStr)
	return h, p
}
