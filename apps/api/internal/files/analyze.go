package files

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"math/bits"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rwcarlsen/goexif/exif"
	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const (
	ThumbWidth = 640
	CoverWidth = 600
	MaxText    = 200_000
	maxImage   = 100 << 20
	MaxPixels  = 120_000_000
)

var errTooManyPixels = errors.New("image has too many pixels to decode")

func decodeImage(data []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, errTooManyPixels
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

type Result struct {
	Kind     string
	Width    int
	Height   int
	Pages    int
	Duration float64
	TakenAt  *time.Time
	Text     string
	Thumb    []byte
	Preview  []byte
	DHash    string
	Tags     map[string]string
}

func KindOf(mime, name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case strings.HasPrefix(mime, "image/") || ext == ".heic" || ext == ".heif" || ext == ".svg":
		return "image"
	case mime == "application/pdf" || ext == ".pdf":
		return "pdf"
	case strings.HasPrefix(mime, "video/"):
		return "video"
	case strings.HasPrefix(mime, "audio/") || ext == ".mp3" || ext == ".flac" || ext == ".ogg" || ext == ".opus" || ext == ".m4a" || ext == ".wav":
		return "audio"
	case ext == ".docx" || ext == ".pptx" || ext == ".xlsx" || ext == ".odt" || ext == ".epub":
		return "document"
	case strings.HasPrefix(mime, "text/") || ext == ".md" || ext == ".txt" || ext == ".csv" || ext == ".json" || ext == ".log":
		return "text"
	}
	return "other"
}

func Have(tool string) bool {
	_, err := exec.LookPath(tool)
	return err == nil
}

func Analyze(ctx context.Context, path, mime, name string) Result {
	r := Result{Kind: KindOf(mime, name)}
	switch r.Kind {
	case "image":
		data, err := readHead(path, maxImage+1)
		if err != nil || len(data) > maxImage {
			return r
		}
		analyzeImage(ctx, data, name, &r)
	case "pdf":
		analyzePDF(ctx, path, &r)
	case "video", "audio":
		analyzeMedia(ctx, path, &r)
	case "document":
		ext := strings.ToLower(filepath.Ext(name))
		var text string
		var err error
		if ext == ".epub" {
			text, err = epubText(path)
		} else {
			text, err = officeText(path)
		}
		if err == nil {
			r.Text = clipText(text)
		}
	case "text":
		data, _ := readHead(path, 4*MaxText)
		for i := 0; i < 3 && len(data) > 0 && !utf8.Valid(data); i++ {
			data = data[:len(data)-1]
		}
		if utf8.Valid(data) {
			r.Text = clipText(string(data))
		}
	}
	return r
}

func readHead(path string, n int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, n))
}

func toolOutput(outExt string, cmd func(out string) *exec.Cmd) ([]byte, error) {
	dir, err := os.MkdirTemp("", "arza-file-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "out"+outExt)
	if err := cmd(out).Run(); err != nil {
		return nil, err
	}
	return os.ReadFile(out)
}

func analyzeImage(ctx context.Context, data []byte, name string, r *Result) {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".svg" {
		analyzeSVG(data, r)
		return
	}
	decodable := data
	if ext == ".heic" || ext == ".heif" {
		tool := "heif-dec"
		if !Have(tool) {
			tool = "heif-convert"
		}
		jpg, err := runTool(ctx, data, ext, ".jpg", func(in, out string) *exec.Cmd {
			return command(ctx, tool, "-q", "90", in, out)
		})
		if err != nil {
			return
		}
		decodable = jpg
	}
	readEXIF(decodable, r)
	img, err := decodeImage(decodable)
	if err != nil {
		return
	}
	img = orient(img, exifOrientation(decodable))
	b := img.Bounds()
	r.Width, r.Height = b.Dx(), b.Dy()
	r.Thumb = thumbnail(img, ThumbWidth)
	r.Preview = preview(img, ext)
	r.DHash = dHash(img)
}

type RotatedImage struct {
	Data    []byte
	Mime    string
	Ext     string
	Width   int
	Height  int
	Thumb   []byte
	Preview []byte
	DHash   string
}

func RotateImage(ctx context.Context, data []byte, name string, degrees int) (*RotatedImage, error) {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".svg" {
		return nil, errors.New("SVG images cannot be rotated")
	}
	norm := ((degrees % 360) + 360) % 360
	var orientCode int
	switch norm {
	case 90:
		orientCode = 6
	case 180:
		orientCode = 3
	case 270:
		orientCode = 8
	default:
		return nil, fmt.Errorf("rotation must be 90, 180, or 270 degrees, got %d", degrees)
	}
	decodable := data
	if ext == ".heic" || ext == ".heif" {
		tool := "heif-dec"
		if !Have(tool) {
			tool = "heif-convert"
		}
		jpg, err := runTool(ctx, data, ext, ".jpg", func(in, out string) *exec.Cmd {
			return command(ctx, tool, "-q", "92", in, out)
		})
		if err != nil {
			return nil, fmt.Errorf("decode HEIC: %w", err)
		}
		decodable = jpg
	}
	img, err := decodeImage(decodable)
	if err != nil {
		return nil, err
	}
	img = orient(img, exifOrientation(decodable))
	img = orient(img, orientCode)
	b := img.Bounds()
	var buf bytes.Buffer
	outMime, outExt := "image/jpeg", ".jpg"
	if ext == ".png" {
		outMime, outExt = "image/png", ".png"
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
	} else {
		flat := image.NewRGBA(b)
		draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(flat, flat.Bounds(), img, b.Min, draw.Over)
		if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: 92}); err != nil {
			return nil, err
		}
	}
	return &RotatedImage{
		Data:    buf.Bytes(),
		Mime:    outMime,
		Ext:     outExt,
		Width:   b.Dx(),
		Height:  b.Dy(),
		Thumb:   thumbnail(img, ThumbWidth),
		Preview: preview(img, outExt),
		DHash:   dHash(img),
	}, nil
}

func ComputeDHash(ctx context.Context, data []byte, name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".svg" {
		return ""
	}
	decodable := data
	if ext == ".heic" || ext == ".heif" {
		tool := "heif-dec"
		if !Have(tool) {
			tool = "heif-convert"
		}
		jpg, err := runTool(ctx, data, ext, ".jpg", func(in, out string) *exec.Cmd {
			return command(ctx, tool, "-q", "80", in, out)
		})
		if err != nil {
			return ""
		}
		decodable = jpg
	}
	img, err := decodeImage(decodable)
	if err != nil {
		return ""
	}
	img = orient(img, exifOrientation(decodable))
	return dHash(img)
}

func dHash(img image.Image) string {
	dst := image.NewRGBA(image.Rect(0, 0, 9, 8))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
	var h uint64
	var bit uint
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			l1 := luma(dst.RGBAAt(x, y))
			l2 := luma(dst.RGBAAt(x+1, y))
			if l1 > l2 {
				h |= 1 << bit
			}
			bit++
		}
	}
	return fmt.Sprintf("%016x", h)
}

func luma(c interface {
	RGBA() (uint32, uint32, uint32, uint32)
}) uint32 {
	r, g, b, _ := c.RGBA()
	return (299*r + 587*g + 114*b) / 1000
}

func DHashDistance(a, b string) int {
	if len(a) != 16 || len(b) != 16 {
		return 64
	}
	ua, err1 := strconv.ParseUint(a, 16, 64)
	ub, err2 := strconv.ParseUint(b, 16, 64)
	if err1 != nil || err2 != nil {
		return 64
	}
	return bits.OnesCount64(ua ^ ub)
}

func analyzeSVG(data []byte, r *Result) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	for {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "svg" {
			continue
		}
		var w, h float64
		var vb string
		for _, a := range se.Attr {
			switch a.Name.Local {
			case "width":
				w = parseSVGDim(a.Value)
			case "height":
				h = parseSVGDim(a.Value)
			case "viewBox":
				vb = a.Value
			}
		}
		if (w <= 0 || h <= 0) && vb != "" {
			parts := strings.Fields(strings.ReplaceAll(vb, ",", " "))
			if len(parts) == 4 {
				vw, _ := strconv.ParseFloat(parts[2], 64)
				vh, _ := strconv.ParseFloat(parts[3], 64)
				if w <= 0 {
					w = vw
				}
				if h <= 0 {
					h = vh
				}
			}
		}
		if w > 0 && h > 0 {
			r.Width = int(math.Round(w))
			r.Height = int(math.Round(h))
		}
		return
	}
}

func parseSVGDim(s string) float64 {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "%") {
		return 0
	}
	s = strings.TrimRight(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ ")
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func preview(img image.Image, ext string) []byte {
	b := img.Bounds()
	need := ext == ".heic" || ext == ".heif" || ext == ".bmp" || ext == ".tif" || ext == ".tiff" || max(b.Dx(), b.Dy()) > 2400
	if !need {
		return nil
	}
	return thumbnail(img, 2400)
}

func readEXIF(data []byte, r *Result) {
	x, err := exif.Decode(bytes.NewReader(data))
	if err != nil {
		return
	}
	if t, err := x.DateTime(); err == nil && t.Year() > 1900 {
		r.TakenAt = &t
	}
}

func exifOrientation(data []byte) int {
	x, err := exif.Decode(bytes.NewReader(data))
	if err != nil {
		return 1
	}
	tag, err := x.Get(exif.Orientation)
	if err != nil {
		return 1
	}
	v, err := tag.Int(0)
	if err != nil {
		return 1
	}
	return v
}

func orient(img image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	swap := o >= 5
	dw, dh := w, h
	if swap {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var nx, ny int
			switch o {
			case 2:
				nx, ny = w-1-x, y
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				nx, ny = x, h-1-y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			case 8:
				nx, ny = y, w-1-x
			}
			dst.Set(nx, ny, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func scaled(img image.Image, width int) image.Image {
	b := img.Bounds()
	if b.Dx() <= width {
		return img
	}
	height := max(1, b.Dy()*width/b.Dx())
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	return dst
}

func thumbnail(img image.Image, width int) []byte {
	var buf bytes.Buffer
	s := scaled(img, width)
	flat := image.NewRGBA(s.Bounds())
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), s, s.Bounds().Min, draw.Over)
	if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: 80}); err != nil {
		return nil
	}
	return buf.Bytes()
}

func analyzePDF(ctx context.Context, path string, r *Result) {
	if Have("pdfinfo") {
		if out, err := command(ctx, "pdfinfo", path).Output(); err == nil {
			if m := regexp.MustCompile(`(?m)^Pages:\s+(\d+)`).FindSubmatch(out); m != nil {
				r.Pages, _ = strconv.Atoi(string(m[1]))
			}
		}
	}
	if Have("pdftotext") {
		if out, err := command(ctx, "pdftotext", "-layout", "-enc", "UTF-8", path, "-").Output(); err == nil {
			r.Text = clipText(strings.TrimSpace(string(out)))
		}
	}
	if Have("pdftoppm") {
		if png, err := toolOutput(".png", func(out string) *exec.Cmd {
			return command(ctx, "pdftoppm", "-png", "-f", "1", "-l", "1", "-scale-to", strconv.Itoa(ThumbWidth*2), "-singlefile",
				path, strings.TrimSuffix(out, ".png"))
		}); err == nil {
			if img, err := decodeImage(png); err == nil {
				r.Thumb = thumbnail(img, ThumbWidth)
			}
		}
	}
}

func analyzeMedia(ctx context.Context, path string, r *Result) {
	if Have("ffprobe") {
		if out, err := command(ctx, "ffprobe", "-v", "error", "-show_entries",
			"format=duration:format_tags:stream=codec_type,width,height:stream_tags", "-of", "json", path).Output(); err == nil {
			var probe struct {
				Format struct {
					Duration string            `json:"duration"`
					Tags     map[string]string `json:"tags"`
				} `json:"format"`
				Streams []struct {
					CodecType string            `json:"codec_type"`
					Width     int               `json:"width"`
					Height    int               `json:"height"`
					Tags      map[string]string `json:"tags"`
				} `json:"streams"`
			}
			if json.Unmarshal(out, &probe) == nil {
				r.Duration, _ = strconv.ParseFloat(probe.Format.Duration, 64)
				for _, st := range probe.Streams {
					if st.Width > 0 && r.Width == 0 && st.CodecType == "video" {
						r.Width, r.Height = st.Width, st.Height
					}
				}
				if r.Kind == "audio" {
					addTags(r, probe.Format.Tags)
					for _, st := range probe.Streams {
						if st.CodecType == "audio" {
							addTags(r, st.Tags)
						}
					}
				}
			}
		}
	}
	if r.Kind == "audio" {
		if Have("ffmpeg") {
			if jpg, err := toolOutput(".jpg", func(out string) *exec.Cmd {
				return command(ctx, "ffmpeg", "-v", "error", "-i", path, "-an", "-map", "0:v:0", "-frames:v", "1", "-vf",
					"scale="+strconv.Itoa(CoverWidth)+":-2", "-y", out)
			}); err == nil {
				if img, err := decodeImage(jpg); err == nil {
					r.Thumb = thumbnail(img, CoverWidth)
				}
			}
		}
		return
	}
	if r.Kind != "video" || !Have("ffmpeg") {
		return
	}
	at := "1"
	if r.Duration > 0 && r.Duration < 2 {
		at = "0"
	}
	if jpg, err := toolOutput(".jpg", func(out string) *exec.Cmd {
		return command(ctx, "ffmpeg", "-v", "error", "-ss", at, "-i", path, "-frames:v", "1", "-vf",
			"scale="+strconv.Itoa(ThumbWidth)+":-2", "-y", out)
	}); err == nil {
		if img, err := decodeImage(jpg); err == nil {
			r.Thumb = thumbnail(img, ThumbWidth)
		}
	}
}

func addTags(r *Result, tags map[string]string) {
	for k, v := range tags {
		k, v = strings.ToLower(k), strings.TrimSpace(v)
		if v == "" || len(v) >= 500 {
			continue
		}
		if r.Tags == nil {
			r.Tags = map[string]string{}
		}
		if _, seen := r.Tags[k]; !seen && len(r.Tags) < 40 {
			r.Tags[k] = v
		}
	}
}

func epubText(path string) (string, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	var b strings.Builder
	for _, f := range zr.File {
		ext := strings.ToLower(filepath.Ext(f.Name))
		if ext != ".xhtml" && ext != ".html" && ext != ".htm" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		htmlText(io.LimitReader(rc, 5<<20), &b)
		rc.Close()
		b.WriteString("\n")
		if b.Len() > MaxText {
			break
		}
	}
	if b.Len() == 0 {
		return "", errors.New("no text")
	}
	return b.String(), nil
}

func htmlText(r io.Reader, b *strings.Builder) {
	dec := xml.NewDecoder(r)
	dec.Strict = false
	skip := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if name == "script" || name == "style" || name == "head" {
				skip++
			}
		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			if (name == "script" || name == "style" || name == "head") && skip > 0 {
				skip--
			}
			if skip == 0 {
				switch name {
				case "p", "div", "br", "li", "h1", "h2", "h3", "h4", "h5", "h6", "tr":
					b.WriteString("\n")
				}
			}
		case xml.CharData:
			if skip == 0 {
				if s := strings.TrimSpace(string(t)); s != "" {
					b.WriteString(s)
					b.WriteByte(' ')
				}
			}
		}
	}
}

func officeText(path string) (string, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	var b strings.Builder
	for _, f := range zr.File {
		n := f.Name
		if !(n == "word/document.xml" || strings.HasPrefix(n, "ppt/slides/slide") || n == "xl/sharedStrings.xml" || n == "content.xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		xmlText(io.LimitReader(rc, 20<<20), &b)
		rc.Close()
		b.WriteString("\n")
		if b.Len() > MaxText {
			break
		}
	}
	if b.Len() == 0 {
		return "", errors.New("no text")
	}
	return b.String(), nil
}

func xmlText(r io.Reader, b *strings.Builder) {
	dec := xml.NewDecoder(r)
	for {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.EndElement:
			switch t.Name.Local {
			case "p", "si", "tr":
				b.WriteString("\n")
			case "t":
				b.WriteString(" ")
			}
		}
	}
}

func clipText(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = regexp.MustCompile(`[ \t]+\n`).ReplaceAllString(s, "\n")
	s = regexp.MustCompile(`\n{3,}`).ReplaceAllString(s, "\n\n")
	if len(s) > MaxText {
		cut := MaxText
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut]
	}
	return strings.TrimSpace(s)
}

func runTool(_ context.Context, data []byte, inExt, outExt string, cmd func(in, out string) *exec.Cmd) ([]byte, error) {
	dir, err := os.MkdirTemp("", "arza-file-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "in"+inExt), filepath.Join(dir, "out"+outExt)
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, err
	}
	c := cmd(in, out)
	if msg, err := c.CombinedOutput(); err != nil {
		return nil, err
	} else {
		_ = msg
	}
	return os.ReadFile(out)
}

var safeEnv = func() []string {
	keep := map[string]bool{"PATH": true, "HOME": true, "TMPDIR": true, "TMP": true, "TEMP": true, "LANG": true,
		"LC_ALL": true, "SYSTEMROOT": true, "WINDIR": true, "PATHEXT": true}
	var out []string
	for _, kv := range os.Environ() {
		if k, _, ok := strings.Cut(kv, "="); ok && keep[strings.ToUpper(k)] {
			out = append(out, kv)
		}
	}
	return out
}()

func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, args...)
	c.Env = safeEnv
	return c
}
