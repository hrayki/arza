package files

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
)

const (
	MaxPDFRenderPages   = 5
	MaxPDFMergeFiles    = 20
	MaxArchiveEntries   = 100
	MaxArchiveBytes     = 250 << 20
	MaxMediaOutBytes    = 250 << 20
	MaxMediaDurationSec = 1800.0
)

type ArchiveEntry struct {
	Path string `json:"path"`
	Size uint64 `json:"size"`
	Dir  bool   `json:"dir,omitempty"`
}

type CropRect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type ImageTransformSpec struct {
	Format    string
	MaxWidth  int
	MaxHeight int
	Rotate    int
	Crop      *CropRect
	Quality   int
}

type MediaTransformSpec struct {
	Format   string
	Start    float64
	Duration float64
}

func ParsePageSpec(spec string, total int, maxPages int) ([]int, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		if total > 0 {
			return []int{1}, nil
		}
		return []int{1}, nil
	}
	var out []int
	for part := range strings.SplitSeq(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if a, b, ok := strings.Cut(part, "-"); ok {
			start, err1 := strconv.Atoi(strings.TrimSpace(a))
			end, err2 := strconv.Atoi(strings.TrimSpace(b))
			if err1 != nil || err2 != nil || start < 1 || end < start {
				return nil, fmt.Errorf("invalid page range %q", part)
			}
			if total > 0 && end > total {
				return nil, fmt.Errorf("page %d exceeds document length (%d)", end, total)
			}
			for p := start; p <= end; p++ {
				out = append(out, p)
				if maxPages > 0 && len(out) > maxPages {
					return nil, fmt.Errorf("at most %d pages per call", maxPages)
				}
			}
			continue
		}
		p, err := strconv.Atoi(part)
		if err != nil || p < 1 {
			return nil, fmt.Errorf("invalid page number %q", part)
		}
		if total > 0 && p > total {
			return nil, fmt.Errorf("page %d exceeds document length (%d)", p, total)
		}
		out = append(out, p)
		if maxPages > 0 && len(out) > maxPages {
			return nil, fmt.Errorf("at most %d pages per call", maxPages)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no pages specified")
	}
	return out, nil
}

func PDFPageCount(ctx context.Context, pdfPath string) (int, error) {
	if !Have("pdfinfo") {
		return 0, errors.New("pdfinfo is not installed on this server")
	}
	out, err := run(ctx, 20*time.Second, "pdfinfo", pdfPath)
	if err != nil {
		return 0, fmt.Errorf("read pdf info: %w", err)
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "Pages" {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err == nil && n >= 0 {
				return n, nil
			}
		}
	}
	return 0, errors.New("could not determine pdf page count")
}

func RenderPDFPages(ctx context.Context, pdfPath string, pages []int, dpi int) ([][]byte, error) {
	if !Have("pdftoppm") {
		return nil, errors.New("pdftoppm is not installed on this server")
	}
	if dpi == 0 {
		dpi = 150
	}
	if dpi < 72 || dpi > 220 {
		return nil, errors.New("dpi is 72 to 220")
	}
	dir, err := os.MkdirTemp("", "arza-pdfrender-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	imgs := make([][]byte, 0, len(pages))
	for i, p := range pages {
		prefix := filepath.Join(dir, fmt.Sprintf("p%d", i))
		if _, err := run(ctx, opsLimit, "pdftoppm", "-jpeg", "-r", strconv.Itoa(dpi), "-f", strconv.Itoa(p), "-l", strconv.Itoa(p), "-singlefile", pdfPath, prefix); err != nil {
			return nil, fmt.Errorf("render page %d: %w", p, err)
		}
		raw, err := os.ReadFile(prefix + ".jpg")
		if err != nil {
			return nil, err
		}
		resized, err := PreviewJPEG(raw, 1600, 84)
		if err == nil {
			raw = resized
		}
		imgs = append(imgs, raw)
	}
	return imgs, nil
}

func ExtractPDFPages(ctx context.Context, pdfPath string, pages []int) ([]byte, error) {
	if !Have("pdfseparate") || !Have("pdfunite") {
		return nil, errors.New("poppler-utils (pdfseparate/pdfunite) are not installed on this server")
	}
	dir, err := os.MkdirTemp("", "arza-pdfextract-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	minP, maxP := slices.Min(pages), slices.Max(pages)
	pattern := filepath.Join(dir, "page-%d.pdf")
	if _, err := run(ctx, opsLimit, "pdfseparate", "-f", strconv.Itoa(minP), "-l", strconv.Itoa(maxP), pdfPath, pattern); err != nil {
		return nil, fmt.Errorf("split pdf: %w", err)
	}
	args := make([]string, 0, len(pages)+1)
	for _, p := range pages {
		pf := filepath.Join(dir, fmt.Sprintf("page-%d.pdf", p))
		if _, err := os.Stat(pf); err != nil {
			return nil, fmt.Errorf("page %d missing after split", p)
		}
		args = append(args, pf)
	}
	if len(args) == 1 {
		return os.ReadFile(args[0])
	}
	outPath := filepath.Join(dir, "extracted.pdf")
	args = append(args, outPath)
	if _, err := run(ctx, opsLimit, "pdfunite", args...); err != nil {
		return nil, fmt.Errorf("combine pdf pages: %w", err)
	}
	return os.ReadFile(outPath)
}

func MergePDFs(ctx context.Context, pdfPaths []string) ([]byte, error) {
	if !Have("pdfunite") {
		return nil, errors.New("pdfunite is not installed on this server")
	}
	if len(pdfPaths) < 2 {
		return nil, errors.New("at least two pdf files are required")
	}
	dir, err := os.MkdirTemp("", "arza-pdfmerge-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	outPath := filepath.Join(dir, "merged.pdf")
	args := append(slices.Clone(pdfPaths), outPath)
	if _, err := run(ctx, opsLimit, "pdfunite", args...); err != nil {
		return nil, fmt.Errorf("merge pdfs: %w", err)
	}
	return os.ReadFile(outPath)
}

func PreviewJPEG(raw []byte, maxEdge int, quality int) ([]byte, error) {
	img, err := decodeImage(raw)
	if err != nil {
		return nil, err
	}
	img = orient(img, exifOrientation(raw))
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if maxEdge > 0 && (w > maxEdge || h > maxEdge) {
		var nw, nh int
		if w >= h {
			nw = maxEdge
			nh = max(1, int(float64(h)*float64(maxEdge)/float64(w)))
		} else {
			nh = maxEdge
			nw = max(1, int(float64(w)*float64(maxEdge)/float64(h)))
		}
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, xdraw.Over, nil)
		img = dst
	}
	if quality <= 0 || quality > 100 {
		quality = 85
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (spec ImageTransformSpec) check(format string) error {
	switch {
	case !slices.Contains([]string{"jpeg", "png", "webp"}, format):
		return fmt.Errorf("unsupported image format %q (use jpeg, png, or webp)", format)
	case spec.MaxWidth < 0 || spec.MaxHeight < 0:
		return errors.New("max_width and max_height are at least 1 pixel")
	case spec.Quality < 0 || spec.Quality > 100:
		return errors.New("quality is 1 to 100")
	case spec.Quality > 0 && format == "png":
		return errors.New("png has no quality setting, so leave quality out or use jpeg or webp")
	}
	return nil
}

func TransformImage(ctx context.Context, data []byte, name string, spec ImageTransformSpec) ([]byte, string, string, error) {
	ext := strings.ToLower(filepath.Ext(name))
	format := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(spec.Format), "."))
	if format == "" {
		switch ext {
		case ".png":
			format = "png"
		case ".webp":
			format = "webp"
		default:
			format = "jpeg"
		}
	}
	if format == "jpg" {
		format = "jpeg"
	}
	if err := spec.check(format); err != nil {
		return nil, "", "", err
	}
	decodable, err := withoutHEIC(ctx, data, ext)
	if err != nil {
		return nil, "", "", err
	}
	img, err := decodeImage(decodable)
	if err != nil {
		return nil, "", "", err
	}
	img = orient(img, exifOrientation(decodable))

	if spec.Crop != nil {
		b := img.Bounds()
		c := spec.Crop
		if c.Width <= 0 || c.Height <= 0 || c.X < 0 || c.Y < 0 || c.X+c.Width > b.Dx() || c.Y+c.Height > b.Dy() {
			return nil, "", "", fmt.Errorf("crop rectangle (%d,%d %dx%d) out of image bounds (%dx%d)", c.X, c.Y, c.Width, c.Height, b.Dx(), b.Dy())
		}
		dst := image.NewRGBA(image.Rect(0, 0, c.Width, c.Height))
		xdraw.Copy(dst, image.Point{}, img, image.Rect(b.Min.X+c.X, b.Min.Y+c.Y, b.Min.X+c.X+c.Width, b.Min.Y+c.Y+c.Height), xdraw.Src, nil)
		img = dst
	}

	rot := ((spec.Rotate % 360) + 360) % 360
	switch rot {
	case 0:
	case 90:
		img = orient(img, 6)
	case 180:
		img = orient(img, 3)
	case 270:
		img = orient(img, 8)
	default:
		return nil, "", "", errors.New("rotate must be 0, 90, 180, or 270")
	}

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	scale := 1.0
	if spec.MaxWidth > 0 && w > spec.MaxWidth {
		scale = min(scale, float64(spec.MaxWidth)/float64(w))
	}
	if spec.MaxHeight > 0 && h > spec.MaxHeight {
		scale = min(scale, float64(spec.MaxHeight)/float64(h))
	}
	if scale < 1.0 {
		nw := max(1, int(float64(w)*scale))
		nh := max(1, int(float64(h)*scale))
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, xdraw.Over, nil)
		img = dst
	}

	quality := spec.Quality
	if quality == 0 {
		quality = 88
	}

	var buf bytes.Buffer
	switch format {
	case "jpeg":
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
			return nil, "", "", err
		}
		return buf.Bytes(), "image/jpeg", ".jpg", nil
	case "png":
		if err := png.Encode(&buf, img); err != nil {
			return nil, "", "", err
		}
		return buf.Bytes(), "image/png", ".png", nil
	default:
		if !Have("ffmpeg") {
			return nil, "", "", errors.New("ffmpeg is required to encode webp")
		}
		if err := png.Encode(&buf, img); err != nil {
			return nil, "", "", err
		}
		out, err := converted(ctx, buf.Bytes(), ".png", ".webp", "ffmpeg", func(in, out string) []string {
			return []string{"-y", "-loglevel", "error", "-i", in, "-q:v", strconv.Itoa(quality), out}
		})
		if err != nil {
			return nil, "", "", fmt.Errorf("encode webp: %w", err)
		}
		return out, "image/webp", ".webp", nil
	}
}

func ListZip(zipPath string) ([]ArchiveEntry, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	out := make([]ArchiveEntry, 0, len(zr.File))
	for _, f := range zr.File {
		out = append(out, ArchiveEntry{
			Path: f.Name,
			Size: f.UncompressedSize64,
			Dir:  f.FileInfo().IsDir(),
		})
	}
	return out, nil
}

func SafeArchivePath(raw string) (string, bool) {
	p := strings.ReplaceAll(raw, "\\", "/")
	p = strings.TrimPrefix(p, "./")
	if p == "" || strings.HasPrefix(p, "/") {
		return "", false
	}
	cleaned := path.Clean(p)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", false
	}
	for seg := range strings.SplitSeq(cleaned, "/") {
		if seg == "" || seg == "." || seg == ".." || seg == "__MACOSX" {
			return "", false
		}
	}
	return cleaned, true
}

type Unzipped struct {
	Files   map[string][]byte
	Skipped []string
}

func ReadZipBounded(zipPath string, only []string) (*Unzipped, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	found := make(map[string]bool, len(only))
	wanted := func(entry string) bool {
		if len(only) == 0 {
			return true
		}
		any := false
		for _, raw := range only {
			asked, ok := SafeArchivePath(raw)
			if ok && (entry == asked || strings.HasPrefix(entry, asked+"/")) {
				found[raw], any = true, true
			}
		}
		return any
	}

	out := &Unzipped{Files: map[string][]byte{}}
	var totalBytes int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		clean, ok := SafeArchivePath(f.Name)
		if !ok || f.Mode()&os.ModeSymlink != 0 {
			if len(only) == 0 && !strings.HasPrefix(f.Name, "__MACOSX/") {
				out.Skipped = append(out.Skipped, f.Name)
			}
			continue
		}
		if !wanted(clean) {
			continue
		}
		if f.UncompressedSize64 == 0 {
			out.Skipped = append(out.Skipped, f.Name)
			continue
		}
		if len(out.Files) >= MaxArchiveEntries {
			return nil, fmt.Errorf("more than %d files to extract; name some of them in paths", MaxArchiveEntries)
		}
		if f.UncompressedSize64 > uint64(MaxArchiveBytes) || totalBytes+int64(f.UncompressedSize64) > MaxArchiveBytes {
			return nil, fmt.Errorf("the files unpack to more than %d MB", MaxArchiveBytes>>20)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		remaining := MaxArchiveBytes - totalBytes
		data, err := io.ReadAll(io.LimitReader(rc, remaining+1))
		rc.Close()
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > remaining {
			return nil, fmt.Errorf("the files unpack to more than %d MB", MaxArchiveBytes>>20)
		}
		totalBytes += int64(len(data))
		out.Files[clean] = data
	}
	var missing []string
	for _, raw := range only {
		if !found[raw] {
			missing = append(missing, strconv.Quote(raw))
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("not in the archive: %s", strings.Join(missing, ", "))
	}
	return out, nil
}

func playtime(ctx context.Context, path string) float64 {
	out, err := run(ctx, opsLimit, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path)
	if err != nil {
		return 0
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0
	}
	return seconds
}

func TransformMedia(ctx context.Context, inPath string, spec MediaTransformSpec) (string, string, string, func(), error) {
	if !Have("ffmpeg") {
		return "", "", "", nil, errors.New("ffmpeg is not installed on this server")
	}
	format := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(spec.Format), "."))
	var ext, mimeType string
	var codecArgs []string
	switch format {
	case "mp3":
		ext, mimeType = ".mp3", "audio/mpeg"
		codecArgs = []string{"-vn", "-c:a", "libmp3lame", "-q:a", "2"}
	case "m4a", "aac":
		ext, mimeType = ".m4a", "audio/mp4"
		codecArgs = []string{"-vn", "-c:a", "aac", "-b:a", "192k"}
	case "wav":
		ext, mimeType = ".wav", "audio/wav"
		codecArgs = []string{"-vn", "-c:a", "pcm_s16le"}
	case "ogg", "opus":
		ext, mimeType = ".ogg", "audio/ogg"
		codecArgs = []string{"-vn", "-c:a", "libopus", "-b:a", "128k"}
	case "mp4":
		ext, mimeType = ".mp4", "video/mp4"
		codecArgs = []string{"-c:v", "libx264", "-preset", "fast", "-crf", "23", "-c:a", "aac", "-movflags", "+faststart"}
	case "webm":
		ext, mimeType = ".webm", "video/webm"
		codecArgs = []string{"-c:v", "libvpx-vp9", "-crf", "32", "-b:v", "0", "-c:a", "libopus"}
	case "gif":
		ext, mimeType = ".gif", "image/gif"
		codecArgs = []string{"-vf", "fps=12,scale=640:-1:flags=lanczos"}
	default:
		return "", "", "", nil, fmt.Errorf("unsupported media format %q (use mp3, m4a, wav, ogg, mp4, webm, or gif)", format)
	}

	if spec.Start < 0 {
		return "", "", "", nil, errors.New("start must be >= 0")
	}
	if spec.Duration < 0 || spec.Duration > MaxMediaDurationSec {
		return "", "", "", nil, fmt.Errorf("duration must be between 0 and %.0f seconds", MaxMediaDurationSec)
	}

	if spec.Start > 0 {
		if length := playtime(ctx, inPath); length > 0 && spec.Start >= length {
			return "", "", "", nil, fmt.Errorf("start is past the end: the file is %.1f seconds long", length)
		}
	}

	dir, err := os.MkdirTemp("", "arza-media-")
	if err != nil {
		return "", "", "", nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }

	outPath := filepath.Join(dir, "out"+ext)
	args := []string{"-y", "-loglevel", "error"}
	if spec.Start > 0 {
		args = append(args, "-ss", strconv.FormatFloat(spec.Start, 'f', 3, 64))
	}
	args = append(args, "-i", inPath)
	if spec.Duration > 0 {
		args = append(args, "-t", strconv.FormatFloat(spec.Duration, 'f', 3, 64))
	}
	args = append(args, codecArgs...)
	args = append(args, "-fs", strconv.Itoa(MaxMediaOutBytes), outPath)

	if _, err := run(ctx, mediaLimit, "ffmpeg", args...); err != nil {
		cleanup()
		return "", "", "", nil, err
	}
	info, err := os.Stat(outPath)
	if err != nil || info.Size() == 0 {
		cleanup()
		return "", "", "", nil, errors.New("ffmpeg produced an empty file")
	}
	if info.Size() >= MaxMediaOutBytes {
		cleanup()
		return "", "", "", nil, fmt.Errorf("the result is larger than %d MB; ask for a shorter duration or another format", MaxMediaOutBytes>>20)
	}
	return outPath, mimeType, ext, cleanup, nil
}
