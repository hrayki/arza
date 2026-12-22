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
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"github.com/hrayki/arza/apps/api/internal/domain"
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
	Kind     domain.FileKind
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

func KindOf(mime, name string) domain.FileKind {
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case strings.HasPrefix(mime, "image/") || ext == ".heic" || ext == ".heif" || ext == ".svg":
		return domain.FileImage
	case mime == "application/pdf" || ext == ".pdf":
		return domain.FilePDF
	case strings.HasPrefix(mime, "video/"):
		return domain.FileVideo
	case strings.HasPrefix(mime, "audio/") || ext == ".mp3" || ext == ".flac" || ext == ".ogg" || ext == ".opus" || ext == ".m4a" || ext == ".wav":
		return domain.FileAudio
	case ext == ".docx" || ext == ".pptx" || ext == ".xlsx" || ext == ".odt" || ext == ".epub":
		return domain.FileDocument
	case strings.HasPrefix(mime, "text/") || ext == ".md" || ext == ".txt" || ext == ".csv" || ext == ".json" || ext == ".log":
		return domain.FileText
	}
	return domain.FileOther
}

func Analyze(ctx context.Context, path, mime, name string, ownersZone *time.Location) (Result, error) {
	r := Result{Kind: KindOf(mime, name)}
	var err error
	switch r.Kind {
	case domain.FileImage:
		var data []byte
		if data, err = readHead(path, maxImage+1); err == nil && len(data) <= maxImage {
			err = analyzeImage(ctx, data, name, ownersZone, &r)
		}
	case domain.FilePDF:
		err = analyzePDF(ctx, path, &r)
	case domain.FileVideo, domain.FileAudio:
		err = analyzeMedia(ctx, path, &r)
	case domain.FileDocument:
		var text string
		if strings.EqualFold(filepath.Ext(name), ".epub") {
			text, err = epubText(path)
		} else {
			text, err = officeText(path)
		}
		if err == nil {
			r.Text = clipText(text)
		}
	case domain.FileText:
		var data []byte
		data, err = readHead(path, 4*MaxText)
		for i := 0; i < 3 && len(data) > 0 && !utf8.Valid(data); i++ {
			data = data[:len(data)-1]
		}
		if utf8.Valid(data) {
			r.Text = clipText(string(data))
		}
	}
	return r, err
}

func readHead(path string, n int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, n))
}

func analyzeImage(ctx context.Context, data []byte, name string, ownersZone *time.Location, r *Result) error {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".svg" {
		analyzeSVG(data, r)
		return nil
	}
	decodable, err := withoutHEIC(ctx, data, ext)
	if err != nil {
		return err
	}
	r.TakenAt = takenAt(decodable, ownersZone)
	img, err := decodeImage(decodable)
	if err != nil {
		return err
	}
	img = orient(img, exifOrientation(decodable))
	b := img.Bounds()
	r.Width, r.Height = b.Dx(), b.Dy()
	r.Thumb = thumbnail(img, ThumbWidth)
	r.Preview = preview(img, ext)
	r.DHash = dHash(img)
	return nil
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
	var orientCode int
	switch degrees {
	case 0:
		orientCode = 1
	case 90:
		orientCode = 6
	case 180:
		orientCode = 3
	case 270:
		orientCode = 8
	default:
		return nil, fmt.Errorf("rotation must be 0, 90, 180, or 270 degrees, got %d", degrees)
	}
	decodable, err := withoutHEIC(ctx, data, ext)
	if err != nil {
		return nil, err
	}
	img, err := decodeImage(decodable)
	if err != nil {
		return nil, err
	}
	img = orient(img, exifOrientation(decodable))
	img = orient(img, orientCode)
	turned := &RotatedImage{Data: data, Ext: ext, Width: img.Bounds().Dx(), Height: img.Bounds().Dy(), Thumb: thumbnail(img, ThumbWidth), DHash: dHash(img)}
	if degrees != 0 {
		if turned.Data, turned.Mime, turned.Ext, err = encode(img, ext); err != nil {
			return nil, err
		}
	}
	turned.Preview = preview(img, turned.Ext)
	return turned, nil
}

func encode(img image.Image, ext string) (data []byte, mime, newExt string, err error) {
	var out bytes.Buffer
	if ext == ".png" {
		err = png.Encode(&out, img)
		return out.Bytes(), "image/png", ".png", err
	}
	flat := image.NewRGBA(img.Bounds())
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), img, img.Bounds().Min, draw.Over)
	err = jpeg.Encode(&out, flat, &jpeg.Options{Quality: 92})
	return out.Bytes(), "image/jpeg", ".jpg", err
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

func analyzePDF(ctx context.Context, path string, r *Result) error {
	var failed []error
	if Have("pdfinfo") {
		out, err := run(ctx, analyzeLimit, "pdfinfo", path)
		if m := pdfPages.FindSubmatch(out); err == nil && m != nil {
			r.Pages, err = strconv.Atoi(string(m[1]))
		}
		failed = append(failed, err)
	}
	if Have("pdftotext") {
		out, err := run(ctx, analyzeLimit, "pdftotext", "-layout", "-enc", "UTF-8", path, "-")
		if err == nil {
			r.Text = clipText(strings.TrimSpace(string(out)))
		}
		failed = append(failed, err)
	}
	if Have("pdftoppm") {
		var err error
		r.Thumb, err = drawn(ctx, ".png", ThumbWidth, "pdftoppm", func(out string) []string {
			return []string{"-png", "-f", "1", "-l", "1", "-scale-to", strconv.Itoa(ThumbWidth * 2), "-singlefile", path, strings.TrimSuffix(out, ".png")}
		})
		failed = append(failed, err)
	}
	return errors.Join(failed...)
}

var pdfPages = regexp.MustCompile(`(?m)^Pages:\s+(\d+)`)

func drawn(ctx context.Context, ext string, width int, program string, args func(out string) []string) ([]byte, error) {
	picture, err := made(ctx, analyzeLimit, ext, program, args)
	if err != nil {
		return nil, err
	}
	img, err := decodeImage(picture)
	if err != nil {
		return nil, err
	}
	return thumbnail(img, width), nil
}

func analyzeMedia(ctx context.Context, path string, r *Result) error {
	var failed []error
	if Have("ffprobe") {
		failed = append(failed, probeMedia(ctx, path, r))
	}
	if !Have("ffmpeg") {
		return errors.Join(failed...)
	}
	width, args := CoverWidth, []string{"-v", "error", "-i", path, "-an", "-map", "0:v:0", "-frames:v", "1"}
	if r.Kind == domain.FileVideo {
		at := "1"
		if r.Duration > 0 && r.Duration < 2 {
			at = "0"
		}
		width, args = ThumbWidth, []string{"-v", "error", "-ss", at, "-i", path, "-frames:v", "1"}
	}
	thumb, err := drawn(ctx, ".jpg", width, "ffmpeg", func(out string) []string {
		return append(args, "-vf", "scale="+strconv.Itoa(width)+":-2", "-y", out)
	})
	r.Thumb = thumb
	if r.Kind == domain.FileAudio && !MayPass(err) {
		err = nil
	}
	return errors.Join(append(failed, err)...)
}

func probeMedia(ctx context.Context, path string, r *Result) error {
	out, err := run(ctx, analyzeLimit, "ffprobe", "-v", "error", "-show_entries",
		"format=duration:format_tags:stream=codec_type,width,height:stream_tags", "-of", "json", path)
	if err != nil {
		return err
	}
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
	if err := json.Unmarshal(out, &probe); err != nil {
		return err
	}
	if seconds, err := strconv.ParseFloat(probe.Format.Duration, 64); err == nil && seconds > 0 && !math.IsInf(seconds, 0) {
		r.Duration = seconds
	}
	for _, st := range probe.Streams {
		if st.Width > 0 && r.Width == 0 && st.CodecType == "video" {
			r.Width, r.Height = st.Width, st.Height
		}
	}
	if r.Kind != domain.FileAudio {
		return nil
	}
	addTags(r, probe.Format.Tags)
	for _, st := range probe.Streams {
		if st.CodecType == "audio" {
			addTags(r, st.Tags)
		}
	}
	return nil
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
