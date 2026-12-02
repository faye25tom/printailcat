//go:build windows

package printer

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winspool            = windows.NewLazySystemDLL("winspool.drv")
	procEnumPrintersW   = winspool.NewProc("EnumPrintersW")
	procGetDefaultPrint = winspool.NewProc("GetDefaultPrinterW")
	procOpenPrinterW    = winspool.NewProc("OpenPrinterW")
	procClosePrinter    = winspool.NewProc("ClosePrinter")
	procStartDocPrinter = winspool.NewProc("StartDocPrinterW")
	procEndDocPrinter   = winspool.NewProc("EndDocPrinter")
	procStartPagePrint  = winspool.NewProc("StartPagePrinter")
	procEndPagePrint    = winspool.NewProc("EndPagePrinter")
	procWritePrinter    = winspool.NewProc("WritePrinter")
	procDocumentPropsW  = winspool.NewProc("DocumentPropertiesW")

	gdi32             = windows.NewLazySystemDLL("gdi32.dll")
	procCreateDCW     = gdi32.NewProc("CreateDCW")
	procDeleteDC      = gdi32.NewProc("DeleteDC")
	procStartDocW     = gdi32.NewProc("StartDocW")
	procEndDoc        = gdi32.NewProc("EndDoc")
	procStartPage     = gdi32.NewProc("StartPage")
	procEndPage       = gdi32.NewProc("EndPage")
	procGetDeviceCaps = gdi32.NewProc("GetDeviceCaps")
	procSetStretchBlt = gdi32.NewProc("SetStretchBltMode")
	procStretchDIBits = gdi32.NewProc("StretchDIBits")
)

const (
	printerEnumLocal       = 0x00000002
	printerEnumConnections = 0x00000004
	printerAttrNetwork     = 0x00000010
	printerStatusOffline   = 0x00000080
	printerStatusError     = 0x00000002
	printerStatusPrinting  = 0x00000400

	dmOutBuffer = 2
	dmInBuffer  = 8

	dmFieldOrientation = 0x00000001
	dmFieldCopies      = 0x00000100
	dmFieldColor       = 0x00000800
	dmFieldDuplex      = 0x00001000

	dmOrientPortrait  = 1
	dmOrientLandscape = 2

	dmColorMonochrome = 1
	dmColorColor      = 2

	dmDupSimplex    = 1
	dmDupVertical   = 2
	dmDupHorizontal = 3

	horzRes        = 8
	vertRes        = 10
	halftone       = 4
	dibRGBColors   = 0
	srccopy        = 0x00CC0020
	biRGB          = 0
	errorInsufBuff = syscall.Errno(122)
)

type printerInfo2W struct {
	ServerName         *uint16
	PrinterName        *uint16
	ShareName          *uint16
	PortName           *uint16
	DriverName         *uint16
	Comment            *uint16
	Location           *uint16
	DevMode            uintptr
	SepFile            *uint16
	PrintProcessor     *uint16
	Datatype           *uint16
	Parameters         *uint16
	SecurityDescriptor uintptr
	Attributes         uint32
	Priority           uint32
	DefaultPriority    uint32
	StartTime          uint32
	UntilTime          uint32
	Status             uint32
	Jobs               uint32
	AveragePPM         uint32
}

type docInfo1W struct {
	DocName    *uint16
	OutputFile *uint16
	Datatype   *uint16
}

type docInfoW struct {
	Size       int32
	DocName    *uint16
	Output     *uint16
	Datatype   *uint16
	FwType     uint32
}

type devModeW struct {
	DeviceName       [32]uint16
	SpecVersion      uint16
	DriverVersion    uint16
	Size             uint16
	DriverExtra      uint16
	Fields           uint32
	Orientation      int16
	PaperSize        int16
	PaperLength      int16
	PaperWidth       int16
	Scale            int16
	Copies           int16
	DefaultSource    int16
	PrintQuality     int16
	Color            int16
	Duplex           int16
	YResolution      int16
	TTOption         int16
	Collate          int16
	FormName         [32]uint16
	LogPixels        uint16
	BitsPerPel       uint32
	PelsWidth        uint32
	PelsHeight       uint32
	DisplayFlags     uint32
	DisplayFrequency uint32
	ICMMethod        uint32
	ICMIntent        uint32
	MediaType        uint32
	DitherType       uint32
	Reserved1        uint32
	Reserved2        uint32
	PanningWidth     uint32
	PanningHeight    uint32
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// EnumOSPrinters enumerates local USB, virtual, and SMB shared printers on Windows (Win7+).
func EnumOSPrinters() ([]PrinterInfo, error) {
	defaultName := getDefaultPrinterName()

	flags := uint32(printerEnumLocal | printerEnumConnections)
	var needed, returned uint32
	r1, _, err := procEnumPrintersW.Call(
		uintptr(flags),
		0,
		2,
		0,
		0,
		uintptr(unsafe.Pointer(&needed)),
		uintptr(unsafe.Pointer(&returned)),
	)
	if r1 == 0 && !errors.Is(err, errorInsufBuff) && needed == 0 {
		return nil, fmt.Errorf("EnumPrintersW size query: %w", err)
	}
	if needed == 0 {
		return nil, nil
	}

	buf := make([]byte, needed)
	r1, _, err = procEnumPrintersW.Call(
		uintptr(flags),
		0,
		2,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(needed),
		uintptr(unsafe.Pointer(&needed)),
		uintptr(unsafe.Pointer(&returned)),
	)
	if r1 == 0 {
		return nil, fmt.Errorf("EnumPrintersW: %w", err)
	}

	infos := unsafe.Slice((*printerInfo2W)(unsafe.Pointer(&buf[0])), int(returned))
	out := make([]PrinterInfo, 0, len(infos))
	for _, pi := range infos {
		name := utf16PtrToString(pi.PrinterName)
		if name == "" {
			continue
		}
		driver := utf16PtrToString(pi.DriverName)
		location := utf16PtrToString(pi.Location)
		portName := utf16PtrToString(pi.PortName)
		if IsPrintailcatPort(portName) {
			continue
		}

		kind := KindUSBLocal
		if (pi.Attributes&printerAttrNetwork) != 0 || strings.HasPrefix(name, `\\`) || strings.HasPrefix(portName, `\\`) {
			kind = KindWindowsShared
		}

		status := "idle"
		if (pi.Status & (printerStatusOffline | printerStatusError)) != 0 {
			status = "offline"
		} else if (pi.Status&printerStatusPrinting) != 0 || pi.Jobs > 0 {
			status = "printing"
		}

		out = append(out, PrinterInfo{
			ID:              DeterministicID(kind, name),
			Name:            name,
			Driver:          driver,
			Location:        location,
			Kind:            kind,
			Status:          status,
			IsDefault:       strings.EqualFold(name, defaultName),
			Enabled:         true,
			Protocols:       []string{"ipp"},
			Formats:         []string{"application/pdf", "image/jpeg", "image/png", "text/plain"},
			ColorSupported:  true,
			DuplexSupported: true,
		})
	}
	return out, nil
}

// ExecuteOSPrint renders PDF/images/text in pure Go/Wasm and prints through Win32 GDI
// (compatible with Windows 7–11 USB & SMB shared printers without vendor drivers on clients).
func ExecuteOSPrint(ctx context.Context, p PrinterInfo, data []byte, opts PrintOptions) (int, error) {
	opts = NormalizeOptions(opts)
	format := DetectFormat(opts.Format, data)

	// Allow raw PCL/PostScript pass-through when explicitly requested.
	if format == "application/vnd.hp-pcl" || format == "application/postscript" {
		if err := printRawSpooler(p.Name, opts.JobName, data); err != nil {
			return 0, err
		}
		return 1, nil
	}

	pages, err := DecodeDocumentToImages(ctx, data, format, defaultRenderDPI)
	if err != nil {
		return 0, err
	}
	if err := printImagesGDI(p.Name, opts.JobName, pages, opts); err != nil {
		return len(pages), err
	}
	return len(pages), nil
}

// ExecuteOSRawPrint sends pre-rendered vendor driver output (RAW PCL/PS/ESC-P)
// straight to the Windows print spooler without re-rendering.
func ExecuteOSRawPrint(_ context.Context, p PrinterInfo, data []byte, jobName string) error {
	if strings.TrimSpace(jobName) == "" {
		jobName = "Printailcat RAW Job"
	}
	return printRawSpooler(p.Name, jobName, data)
}

func printRawSpooler(printerName, docName string, data []byte) error {
	pNameW, err := windows.UTF16PtrFromString(printerName)
	if err != nil {
		return err
	}
	var hPrinter windows.Handle
	r1, _, callErr := procOpenPrinterW.Call(
		uintptr(unsafe.Pointer(pNameW)),
		uintptr(unsafe.Pointer(&hPrinter)),
		0,
	)
	if r1 == 0 {
		return fmt.Errorf("OpenPrinterW(%q): %w", printerName, callErr)
	}
	defer procClosePrinter.Call(uintptr(hPrinter))

	docW, _ := windows.UTF16PtrFromString(docName)
	rawW, _ := windows.UTF16PtrFromString("RAW")
	di := docInfo1W{
		DocName:  docW,
		Datatype: rawW,
	}
	r1, _, callErr = procStartDocPrinterW(hPrinter, &di)
	if r1 == 0 {
		return fmt.Errorf("StartDocPrinterW: %w", callErr)
	}
	defer procEndDocPrinter.Call(uintptr(hPrinter))

	r1, _, callErr = procStartPagePrint.Call(uintptr(hPrinter))
	if r1 == 0 {
		return fmt.Errorf("StartPagePrinter: %w", callErr)
	}
	defer procEndPagePrint.Call(uintptr(hPrinter))

	var written uint32
	if len(data) > 0 {
		r1, _, callErr = procWritePrinter.Call(
			uintptr(hPrinter),
			uintptr(unsafe.Pointer(&data[0])),
			uintptr(len(data)),
			uintptr(unsafe.Pointer(&written)),
		)
		if r1 == 0 {
			return fmt.Errorf("WritePrinter: %w", callErr)
		}
	}
	return nil
}

func procStartDocPrinterW(h windows.Handle, di *docInfo1W) (uintptr, uintptr, error) {
	return procStartDocPrinter.Call(uintptr(h), 1, uintptr(unsafe.Pointer(di)))
}

func printImagesGDI(printerName, docName string, pages []image.Image, opts PrintOptions) error {
	if len(pages) == 0 {
		return errors.New("no pages to print")
	}
	pNameW, err := windows.UTF16PtrFromString(printerName)
	if err != nil {
		return err
	}
	driverW, _ := windows.UTF16PtrFromString("WINSPOOL")
	docW, _ := windows.UTF16PtrFromString(docName)

	devmodeBuf := buildConfiguredDevMode(printerName, pNameW, opts)
	var devmodePtr uintptr
	if len(devmodeBuf) > 0 {
		devmodePtr = uintptr(unsafe.Pointer(&devmodeBuf[0]))
	}

	hdc, _, callErr := procCreateDCW.Call(
		uintptr(unsafe.Pointer(driverW)),
		uintptr(unsafe.Pointer(pNameW)),
		0,
		devmodePtr,
	)
	if hdc == 0 {
		return fmt.Errorf("CreateDCW(%q): %w", printerName, callErr)
	}
	defer procDeleteDC.Call(hdc)

	di := docInfoW{
		Size:    int32(unsafe.Sizeof(docInfoW{})),
		DocName: docW,
	}
	jobID, _, callErr := procStartDocW.Call(hdc, uintptr(unsafe.Pointer(&di)))
	if int32(jobID) <= 0 {
		return fmt.Errorf("StartDocW: %w", callErr)
	}
	defer procEndDoc.Call(hdc)

	pageW, _, _ := procGetDeviceCaps.Call(hdc, uintptr(horzRes))
	pageH, _, _ := procGetDeviceCaps.Call(hdc, uintptr(vertRes))
	destW := int32(pageW)
	destH := int32(pageH)
	if destW <= 0 || destH <= 0 {
		destW = 2480
		destH = 3508
	}

	_, _, _ = procSetStretchBlt.Call(hdc, halftone)

	for idx, page := range pages {
		r1, _, callErr := procStartPage.Call(hdc)
		if int32(r1) <= 0 {
			return fmt.Errorf("StartPage %d: %w", idx+1, callErr)
		}

		bgra, srcW, srcH := imageToBottomUpBGRA(page, opts.ColorMode == "monochrome")
		if srcW > 0 && srcH > 0 && len(bgra) > 0 {
			drawW, drawH, offX, offY := fitAspectRect(srcW, srcH, destW, destH)
			bmi := bitmapInfoHeader{
				Size:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
				Width:       srcW,
				Height:      srcH, // positive = bottom-up DIB
				Planes:      1,
				BitCount:    32,
				Compression: biRGB,
			}
			_, _, _ = procStretchDIBits.Call(
				hdc,
				uintptr(offX),
				uintptr(offY),
				uintptr(drawW),
				uintptr(drawH),
				0,
				0,
				uintptr(srcW),
				uintptr(srcH),
				uintptr(unsafe.Pointer(&bgra[0])),
				uintptr(unsafe.Pointer(&bmi)),
				dibRGBColors,
				srccopy,
			)
		}

		r1, _, callErr = procEndPage.Call(hdc)
		if int32(r1) <= 0 {
			return fmt.Errorf("EndPage %d: %w", idx+1, callErr)
		}
	}
	return nil
}

func buildConfiguredDevMode(printerName string, pNameW *uint16, opts PrintOptions) []byte {
	var hPrinter windows.Handle
	r1, _, _ := procOpenPrinterW.Call(uintptr(unsafe.Pointer(pNameW)), uintptr(unsafe.Pointer(&hPrinter)), 0)
	if r1 == 0 {
		return nil
	}
	defer procClosePrinter.Call(uintptr(hPrinter))

	sz, _, _ := procDocumentPropsW.Call(0, uintptr(hPrinter), uintptr(unsafe.Pointer(pNameW)), 0, 0, 0)
	if int32(sz) < int32(unsafe.Sizeof(devModeW{})) {
		return nil
	}
	buf := make([]byte, int(sz))
	res, _, _ := procDocumentPropsW.Call(
		0,
		uintptr(hPrinter),
		uintptr(unsafe.Pointer(pNameW)),
		uintptr(unsafe.Pointer(&buf[0])),
		0,
		dmOutBuffer,
	)
	if int32(res) <= 0 {
		return nil
	}

	dm := (*devModeW)(unsafe.Pointer(&buf[0]))
	if opts.Copies > 1 {
		dm.Copies = int16(opts.Copies)
		dm.Fields |= dmFieldCopies
	}
	switch opts.Duplex {
	case "two-sided-long-edge":
		dm.Duplex = dmDupVertical
		dm.Fields |= dmFieldDuplex
	case "two-sided-short-edge":
		dm.Duplex = dmDupHorizontal
		dm.Fields |= dmFieldDuplex
	case "one-sided":
		dm.Duplex = dmDupSimplex
		dm.Fields |= dmFieldDuplex
	}
	if opts.ColorMode == "monochrome" {
		dm.Color = dmColorMonochrome
		dm.Fields |= dmFieldColor
	} else if opts.ColorMode == "color" {
		dm.Color = dmColorColor
		dm.Fields |= dmFieldColor
	}
	if opts.Orientation == "landscape" {
		dm.Orientation = dmOrientLandscape
		dm.Fields |= dmFieldOrientation
	}

	_, _, _ = procDocumentPropsW.Call(
		0,
		uintptr(hPrinter),
		uintptr(unsafe.Pointer(pNameW)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&buf[0])),
		dmInBuffer|dmOutBuffer,
	)
	_ = printerName
	return buf
}

func imageToBottomUpBGRA(img image.Image, monochrome bool) ([]byte, int32, int32) {
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w <= 0 || h <= 0 {
		return nil, 0, 0
	}
	buf := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		srcY := b.Min.Y + y
		// Bottom-up DIB stores row 0 at the bottom.
		dstRow := (h - 1 - y) * w * 4
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, srcY)).(color.NRGBA)
			// Blend over white paper background.
			a := uint32(c.A)
			invA := 255 - a
			r := uint8((uint32(c.R)*a + 255*invA) / 255)
			g := uint8((uint32(c.G)*a + 255*invA) / 255)
			bl := uint8((uint32(c.B)*a + 255*invA) / 255)
			if monochrome {
				luma := uint8((uint32(r)*299 + uint32(g)*587 + uint32(bl)*114) / 1000)
				r, g, bl = luma, luma, luma
			}
			off := dstRow + x*4
			buf[off+0] = bl
			buf[off+1] = g
			buf[off+2] = r
			buf[off+3] = 255
		}
	}
	return buf, int32(w), int32(h)
}

func fitAspectRect(srcW, srcH, dstW, dstH int32) (drawW, drawH, offX, offY int32) {
	scaleX := float64(dstW) / float64(srcW)
	scaleY := float64(dstH) / float64(srcH)
	scale := scaleX
	if scaleY < scale {
		scale = scaleY
	}
	drawW = int32(float64(srcW) * scale)
	drawH = int32(float64(srcH) * scale)
	offX = (dstW - drawW) / 2
	offY = (dstH - drawH) / 2
	return
}

func getDefaultPrinterName() string {
	var needed uint32
	_, _, _ = procGetDefaultPrint.Call(0, uintptr(unsafe.Pointer(&needed)))
	if needed == 0 {
		return ""
	}
	buf := make([]uint16, needed)
	r1, _, _ := procGetDefaultPrint.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&needed)))
	if r1 == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	return windows.UTF16PtrToString(p)
}
