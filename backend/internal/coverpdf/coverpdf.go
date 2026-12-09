// Package coverpdf draws the examiner's half of the PUST answer-script cover
// page as a one-page PDF, and puts it in front of a registered script's scan.
//
// The printed cover is an A4 sheet in two halves. The right half (the
// counterfoil, with the student's identity) is torn off before scanning; the
// left half stays on the script and carries only the cover-sheet code and the
// signature lines. That left half is what this package draws, on an A4 page
// whose right side is left empty, so that the script PDF every examiner opens
// starts with the coded cover and never with a name.
//
// The layout follows frontend/src/pages/CoverSheet.jsx (the printable form).
package coverpdf

import (
	"bytes"
	"compress/zlib"
	"context"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"sync"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/font"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

//go:embed pust-logo.png
var logoPNG []byte

const (
	pageW = 595.28 // A4 in points
	pageH = 841.89
	mm    = 72 / 25.4
	halfW = 105 * mm // the examiner's half
)

// Config is the pdfcpu configuration used here: stateless, so nothing is read
// from or written to a config directory, and relaxed, so the odd PDF a
// scanner writes still opens.
func Config() *model.Configuration {
	c := model.NewStatelessConfiguration()
	c.ValidationMode = model.ValidationRelaxed
	return c
}

// PageCount returns the real number of pages of a PDF.
func PageCount(ctx context.Context, pdf []byte) (int, error) {
	return api.PageCount(ctx, bytes.NewReader(pdf), Config())
}

// Prepend returns the cover page for code followed by every page of scan.
func Prepend(ctx context.Context, code string, scan []byte) ([]byte, error) {
	cover, err := Page(code)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := api.MergeRaw(ctx, []io.ReadSeeker{bytes.NewReader(cover), bytes.NewReader(scan)}, &out, false, Config()); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Page draws the examiner's half of the cover page for one script code.
func Page(code string) ([]byte, error) {
	logo, err := logoImage()
	if err != nil {
		return nil, err
	}
	var c canvas
	c.draw(code)

	var b pdfWriter
	b.header()
	b.object(1, "<< /Type /Catalog /Pages 2 0 R >>")
	b.object(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.object(3, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] "+
		"/Resources << /Font << /F1 4 0 R /F2 5 0 R /F3 6 0 R /F4 7 0 R >> /XObject << /Im1 9 0 R >> >> "+
		"/Contents 8 0 R >>", pageW, pageH))
	b.object(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	b.object(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	b.object(6, "<< /Type /Font /Subtype /Type1 /BaseFont /Times-Italic /Encoding /WinAnsiEncoding >>")
	b.object(7, "<< /Type /Font /Subtype /Type1 /BaseFont /Courier-Bold /Encoding /WinAnsiEncoding >>")
	b.stream(8, "", deflate(c.buf.Bytes()))
	b.stream(9, fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8",
		logo.w, logo.h), logo.data)
	return b.finish(1), nil
}

// ---------- drawing ----------

// canvas writes a content stream. Coordinates passed in are millimetres from
// the top-left corner of the page, as in the CSS of the printed form.
type canvas struct{ buf bytes.Buffer }

func (c *canvas) f(format string, a ...any) { fmt.Fprintf(&c.buf, format+"\n", a...) }

func x(v float64) float64 { return v * mm }
func y(v float64) float64 { return pageH - v*mm }

var fonts = map[string]string{"F1": "Helvetica", "F2": "Helvetica-Bold", "F3": "Times-Italic", "F4": "Courier-Bold"}

func width(text, res string, size float64) float64 {
	w, err := font.TextWidthFloat(context.Background(), text, fonts[res], size)
	if err != nil {
		return float64(len(text)) * size * 0.55
	}
	return w
}

// text draws a line of text; align is 'l', 'c' (centred on at) or 'r'.
func (c *canvas) text(res string, size float64, at, base float64, align byte, s string) float64 {
	px := x(at)
	w := width(s, res, size)
	switch align {
	case 'c':
		px -= w / 2
	case 'r':
		px -= w
	}
	c.f("BT /%s %.2f Tf %.2f %.2f Td (%s) Tj ET", res, size, px, y(base), pdfString(s))
	return w
}

// line draws a horizontal rule; style is "dash", "dot" or "" (solid).
func (c *canvas) line(x0, x1, at float64, style string) {
	c.f("q 0.15 g 0.15 G %.2f w", 1.0)
	switch style {
	case "dash":
		c.f("[3 2] 0 d")
	case "dot":
		c.f("[0.9 1.6] 0 d 1 J")
	}
	c.f("%.2f %.2f m %.2f %.2f l S Q", x(x0), y(at), x(x1), y(at))
}

func (c *canvas) draw(code string) {
	const mid = 105.0 / 2 // centre of the examiner's half

	// Crest and the official-seal circle.
	logoH := 25.0
	logoW := logoH * float64(logoAspect.w) / float64(logoAspect.h)
	c.f("q %.2f 0 0 %.2f %.2f %.2f cm /Im1 Do Q", x(logoW), logoH*mm, x(14), y(13+logoH))
	cx, cy, r := 79.0, 19.5, 7.5
	k := 0.5523 * r
	c.f("q 0.07 G 1.1 w")
	c.f("%.2f %.2f m", x(cx+r), y(cy))
	c.f("%.2f %.2f %.2f %.2f %.2f %.2f c", x(cx+r), y(cy-k), x(cx+k), y(cy-r), x(cx), y(cy-r))
	c.f("%.2f %.2f %.2f %.2f %.2f %.2f c", x(cx-k), y(cy-r), x(cx-r), y(cy-k), x(cx-r), y(cy))
	c.f("%.2f %.2f %.2f %.2f %.2f %.2f c", x(cx-r), y(cy+k), x(cx-k), y(cy+r), x(cx), y(cy+r))
	c.f("%.2f %.2f %.2f %.2f %.2f %.2f c S Q", x(cx+k), y(cy+r), x(cx+r), y(cy+k), x(cx+r), y(cy))
	c.f("0.07 g")
	c.text("F1", 7.5, cx, cy-0.6, 'c', "Official")
	c.text("F1", 7.5, cx, cy+2.6, 'c', "Seal")

	// Heading.
	c.text("F2", 8.6, mid, 43, 'c', "PABNA UNIVERSITY OF SCIENCE AND TECHNOLOGY")
	c.text("F2", 8.5, mid, 47.5, 'c', "PABNA")
	w := c.text("F2", 10, mid, 53, 'c', "Answer Script")
	c.f("q 0.07 G 0.7 w %.2f %.2f m %.2f %.2f l S Q", x(mid)-w/2, y(53.8), x(mid)+w/2, y(53.8))

	// Cover-sheet code on a dotted line.
	c.text("F1", 8.5, 29.5, 65, 'l', "Code")
	c.line(37, 75.5, 65.8, "dot")
	c.text("F4", 9, (37+75.5)/2, 64.6, 'c', code)

	// Invigilator's signature.
	c.line(10, 52, 78, "dash")
	c.text("F2", 7.5, 31, 81.5, 'c', "Invigilator's Signature")

	// Additional answer scripts.
	c.text("F1", 8.5, mid-6, 120, 'c', "No. of Additional Answer Script(s)")
	c.text("F1", 8.5, 25, 128, 'l', "Serial No.")
	c.line(39, 72, 128.8, "dot")
	for i := 1; i <= 3; i++ {
		at := 128.8 + float64(i)*7.3
		c.line(43, 72, at, "dot")
	}

	// Examiners' signatures.
	c.line(9, 96, 235, "dash")
	c.text("F1", 8.5, mid, 238.8, 'c', "Examiner's Signature with Date (Internal)")
	c.line(9, 96, 267, "dash")
	c.text("F1", 8.5, mid, 270.8, 'c', "Examiner's Signature with Date (External)")
	c.text("F3", 8, mid, 285, 'c', "Please consult the next page for the relevant instructions.")

	// The perforation, and a note where the counterfoil was.
	c.f("q 0.45 G 1.1 w [0.9 2] 0 d 1 J %.2f %.2f m %.2f %.2f l S Q", halfW, y(4), halfW, y(293))
	c.f("0.55 g")
	c.text("F1", 8, 105+105.0/2, 145, 'c', "Student's counterfoil detached at the perforation")
	c.text("F1", 8, 105+105.0/2, 149.5, 'c', "and held by the Controller of Examinations.")
	c.f("0.07 g")
}

// pdfString escapes text for a PDF literal string in WinAnsi encoding.
func pdfString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`, "\r", " ", "\n", " ")
	return r.Replace(s)
}

func deflate(b []byte) []byte {
	var out bytes.Buffer
	zw := zlib.NewWriter(&out)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return out.Bytes()
}

// ---------- the crest ----------

type grayImage struct {
	w, h int
	data []byte // zlib-compressed 8-bit gray rows
}

var (
	logoOnce   sync.Once
	logoImg    *grayImage
	logoErr    error
	logoAspect struct{ w, h int }
)

// logoImage decodes the crest once, flattens it onto white, turns it grey
// (as the printed form does) and shrinks it to about 300 dpi at 25 mm.
func logoImage() (*grayImage, error) {
	logoOnce.Do(func() {
		src, err := png.Decode(bytes.NewReader(logoPNG))
		if err != nil {
			logoErr = fmt.Errorf("cover crest: %w", err)
			return
		}
		b := src.Bounds()
		logoAspect.w, logoAspect.h = b.Dx(), b.Dy()
		const targetH = 300
		scale := float64(b.Dy()) / targetH
		if scale < 1 {
			scale = 1
		}
		w, h := int(float64(b.Dx())/scale), int(float64(b.Dy())/scale)
		raw := make([]byte, 0, w*h)
		for py := 0; py < h; py++ {
			for px := 0; px < w; px++ {
				raw = append(raw, boxGray(src, b, float64(px)*scale, float64(py)*scale, scale))
			}
		}
		logoImg = &grayImage{w: w, h: h, data: deflate(raw)}
	})
	return logoImg, logoErr
}

// boxGray averages the source pixels under one target pixel, composited on
// white, as a contrast-boosted grey level.
func boxGray(src image.Image, b image.Rectangle, x0, y0, scale float64) byte {
	var sum, n float64
	step := 1
	if scale > 4 {
		step = int(scale / 4)
	}
	for sy := int(y0); sy < int(y0+scale) && sy < b.Dy(); sy += step {
		for sx := int(x0); sx < int(x0+scale) && sx < b.Dx(); sx += step {
			c := color.NRGBAModel.Convert(src.At(b.Min.X+sx, b.Min.Y+sy)).(color.NRGBA)
			a := float64(c.A) / 255
			g := (0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B))
			sum += g*a + 255*(1-a)
			n++
		}
	}
	if n == 0 {
		return 255
	}
	v := sum / n
	// contrast(1.6) brightness(.9), as on the printed form
	v = ((v/255-0.5)*1.6 + 0.5) * 0.9 * 255
	if v < 0 {
		v = 0
	}
	if v > 255 {
		v = 255
	}
	return byte(v)
}

// ---------- a minimal PDF writer ----------

type pdfWriter struct {
	buf     bytes.Buffer
	offsets map[int]int
	max     int
}

func (p *pdfWriter) header() {
	p.offsets = map[int]int{}
	p.buf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
}

func (p *pdfWriter) object(n int, body string) {
	p.offsets[n] = p.buf.Len()
	if n > p.max {
		p.max = n
	}
	fmt.Fprintf(&p.buf, "%d 0 obj\n%s\nendobj\n", n, body)
}

func (p *pdfWriter) stream(n int, dict string, data []byte) {
	p.offsets[n] = p.buf.Len()
	if n > p.max {
		p.max = n
	}
	fmt.Fprintf(&p.buf, "%d 0 obj\n<< %s /Length %d /Filter /FlateDecode >>\nstream\n", n, dict, len(data))
	p.buf.Write(data)
	p.buf.WriteString("\nendstream\nendobj\n")
}

func (p *pdfWriter) finish(root int) []byte {
	xref := p.buf.Len()
	fmt.Fprintf(&p.buf, "xref\n0 %d\n0000000000 65535 f \n", p.max+1)
	for i := 1; i <= p.max; i++ {
		fmt.Fprintf(&p.buf, "%010d 00000 n \n", p.offsets[i])
	}
	fmt.Fprintf(&p.buf, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", p.max+1, root, xref)
	return p.buf.Bytes()
}
