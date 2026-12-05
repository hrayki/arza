package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/files"
	"github.com/hrayki/arza/apps/api/internal/mcpserver"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func buildMinimalPDF(pages []string) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, 0, 2+len(pages)*2+1)
	addObj := func(body string) int {
		id := len(offsets) + 1
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", id, body)
		return id
	}
	fontID := addObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	kids := make([]int, 0, len(pages))
	pagesObjNum := 2 + len(pages)*2
	for _, txt := range pages {
		stream := fmt.Sprintf("BT /F1 18 Tf 72 720 Td (%s) Tj ET\n", txt)
		contentID := addObj(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream))
		pageID := addObj(fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>", pagesObjNum, fontID, contentID))
		kids = append(kids, pageID)
	}
	var kidsRef bytes.Buffer
	for i, k := range kids {
		if i > 0 {
			kidsRef.WriteByte(' ')
		}
		fmt.Fprintf(&kidsRef, "%d 0 R", k)
	}
	pagesID := addObj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kidsRef.String(), len(kids)))
	catalogID := addObj(fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pagesID))
	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, catalogID, xrefPos)
	return buf.Bytes()
}

func buildTestWAV(seconds float64) []byte {
	const rate = 8000
	samples := int(seconds * rate)
	dataSize := uint32(samples * 2)
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVEfmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(rate))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(rate*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, dataSize)
	for i := range samples {
		v := int16(math.Sin(2*math.Pi*440*float64(i)/rate) * 6000)
		_ = binary.Write(&buf, binary.LittleEndian, v)
	}
	return buf.Bytes()
}

func TestMCPFileOperationsTier1And2(t *testing.T) {
	ctx := context.Background()
	h, _ := newOwnerServer(t)
	uCtx := userCtx("dev")

	note, err := h.svc.CreateEntity(uCtx, service.CreateEntityInput{Type: "note", Title: "Lab Notes"})
	if err != nil {
		t.Fatal(err)
	}
	lockedFolder, err := h.svc.CreateEntity(uCtx, service.CreateEntityInput{Type: "file_folder", Title: "Private"})
	if err != nil {
		t.Fatal(err)
	}
	lockTrue := true
	if _, err := h.svc.UpdateEntity(uCtx, lockedFolder.ID, service.UpdateEntityInput{Locked: &lockTrue}); err != nil {
		t.Fatal(err)
	}
	lockedFile, _, err := h.svc.UploadFile(uCtx, "secret.txt", "text/plain", bytes.NewReader([]byte("top secret")), 10, &lockedFolder.ID)
	if err != nil {
		t.Fatal(err)
	}

	mcpHandler := mcpserver.NewHandler(h.svc, "test")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := domain.Principal{Username: "dev", CanWrite: true, Actor: domain.Actor{Kind: domain.ActorClient, Label: "test-ai"}}
		mcpHandler.ServeHTTP(w, r.WithContext(domain.WithPrincipal(r.Context(), p)))
	}))
	defer ts.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: ts.URL}, nil)
	if err != nil {
		t.Fatalf("connect mcp: %v", err)
	}
	defer session.Close()

	callText := func(res *mcp.CallToolResult) string {
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				return tc.Text
			}
		}
		return ""
	}
	callRaw := func(name string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("call %s: %v", name, err)
		}
		if res.IsError {
			t.Fatalf("tool %s error: %s", name, callText(res))
		}
		return res
	}
	countImages := func(res *mcp.CallToolResult) int {
		n := 0
		for _, c := range res.Content {
			if ic, ok := c.(*mcp.ImageContent); ok && len(ic.Data) > 0 {
				n++
			}
		}
		return n
	}

	csvRes := callRaw("create_file", map[string]any{
		"name":    "metrics.csv",
		"content": "day,steps\n2026-12-01,8400\n",
		"link_to": note.ID.String(),
		"label":   "steps export",
	})
	var createdCSV struct {
		File domain.Entity `json:"file"`
	}
	if err := json.Unmarshal([]byte(callText(csvRes)), &createdCSV); err != nil {
		t.Fatalf("parse create_file: %v", err)
	}
	links, err := h.svc.EntityLinks(uCtx, note.ID)
	if err != nil || len(links.Relations) != 1 || links.Relations[0].Item.ID != createdCSV.File.ID {
		t.Fatalf("expected csv linked to note, got %+v (err=%v)", links, err)
	}

	if res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_file",
		Arguments: map[string]any{
			"name":      "blocked.txt",
			"content":   "nope",
			"folder_id": lockedFolder.ID.String(),
		},
	}); err == nil && !res.IsError {
		t.Fatal("expected create_file into locked folder to fail")
	}

	if res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "inspect_file",
		Arguments: map[string]any{"id": lockedFile.ID.String()},
	}); err == nil && !res.IsError {
		t.Fatal("expected inspect_file on locked file to fail")
	}

	img := image.NewRGBA(image.Rect(0, 0, 100, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 100; x++ {
			img.Set(x, y, color.RGBA{R: 180, G: uint8(x * 2), B: uint8(y * 3), A: 255})
		}
	}
	var imgBuf bytes.Buffer
	_ = png.Encode(&imgBuf, img)

	imgCreate := callRaw("create_file", map[string]any{
		"name":     "diagram.png",
		"encoding": "base64",
		"content":  base64.StdEncoding.EncodeToString(imgBuf.Bytes()),
	})
	var createdImg struct {
		File domain.Entity `json:"file"`
	}
	_ = json.Unmarshal([]byte(callText(imgCreate)), &createdImg)

	insp := callRaw("inspect_file", map[string]any{"id": createdImg.File.ID.String()})
	if countImages(insp) != 1 {
		t.Fatalf("expected 1 vision ImageContent preview from inspect_file, got %d", countImages(insp))
	}

	txRes := callRaw("image_transform", map[string]any{
		"id":        createdImg.File.ID.String(),
		"format":    "jpeg",
		"rotate":    90,
		"max_width": 30,
		"name":      "diagram-small.jpg",
	})
	var transformed domain.Entity
	_ = json.Unmarshal([]byte(callText(txRes)), &transformed)
	if transformed.ID == uuid.Nil || transformed.ID == createdImg.File.ID || transformed.Title != "diagram-small.jpg" {
		t.Fatalf("unexpected transformed image: %+v", transformed)
	}

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	for k, v := range map[string]string{
		"../evil.txt":   "blocked",
		"sub/alpha.txt": "alpha body",
		"beta.txt":      "beta body",
	} {
		w, _ := zw.Create(k)
		_, _ = w.Write([]byte(v))
	}
	_ = zw.Close()

	zipEntity, _, err := h.svc.UploadFile(uCtx, "bundle.zip", "application/zip", bytes.NewReader(zipBuf.Bytes()), int64(zipBuf.Len()), nil)
	if err != nil {
		t.Fatal(err)
	}
	zipInsp := callRaw("inspect_file", map[string]any{"id": zipEntity.ID.String()})
	var zipInfo service.FileInspection
	_ = json.Unmarshal([]byte(callText(zipInsp)), &zipInfo)
	if zipInfo.ArchiveTotal != 3 {
		t.Fatalf("expected 3 zip entries listed, got %d", zipInfo.ArchiveTotal)
	}

	extRes := callRaw("archive_extract", map[string]any{
		"id":        zipEntity.ID.String(),
		"subfolder": "Unpacked",
	})
	var extOut service.ArchiveExtractResult
	_ = json.Unmarshal([]byte(callText(extRes)), &extOut)
	if extOut.Count != 2 {
		t.Fatalf("expected 2 safe files extracted (skipping traversal), got %d", extOut.Count)
	}

	if files.Have("pdfinfo") && files.Have("pdftoppm") && files.Have("pdfseparate") && files.Have("pdfunite") {
		pdf1Bytes := buildMinimalPDF([]string{"Page One", "Page Two"})
		pdf2Bytes := buildMinimalPDF([]string{"Appendix"})
		pdf1, _, err := h.svc.UploadFile(uCtx, "doc1.pdf", "application/pdf", bytes.NewReader(pdf1Bytes), int64(len(pdf1Bytes)), nil)
		if err != nil {
			t.Fatal(err)
		}
		pdf2, _, err := h.svc.UploadFile(uCtx, "doc2.pdf", "application/pdf", bytes.NewReader(pdf2Bytes), int64(len(pdf2Bytes)), nil)
		if err != nil {
			t.Fatal(err)
		}

		renderRes := callRaw("pdf_render_pages", map[string]any{
			"id":    pdf1.ID.String(),
			"pages": "1-2",
			"dpi":   96,
		})
		if countImages(renderRes) != 2 {
			t.Fatalf("expected 2 rendered PDF page images, got %d", countImages(renderRes))
		}

		extractRes := callRaw("pdf_extract_pages", map[string]any{
			"id":    pdf1.ID.String(),
			"pages": "2",
			"name":  "only-page-2.pdf",
		})
		var extractedPDF domain.Entity
		_ = json.Unmarshal([]byte(callText(extractRes)), &extractedPDF)
		if extractedPDF.Title != "only-page-2.pdf" {
			t.Fatalf("unexpected extracted PDF: %+v", extractedPDF)
		}

		mergeRes := callRaw("pdf_merge", map[string]any{
			"ids":  []string{pdf1.ID.String(), pdf2.ID.String()},
			"name": "combined.pdf",
		})
		var mergedPDF domain.Entity
		_ = json.Unmarshal([]byte(callText(mergeRes)), &mergedPDF)
		mergedInsp := callRaw("inspect_file", map[string]any{"id": mergedPDF.ID.String()})
		var mergedInfo service.FileInspection
		_ = json.Unmarshal([]byte(callText(mergedInsp)), &mergedInfo)
		if mergedInfo.Pages != 3 {
			t.Fatalf("expected merged PDF to have 3 pages, got %d", mergedInfo.Pages)
		}
	}

	if files.Have("ffmpeg") {
		wavBytes := buildTestWAV(2.0)
		wav, _, err := h.svc.UploadFile(uCtx, "tone.wav", "audio/wav", bytes.NewReader(wavBytes), int64(len(wavBytes)), nil)
		if err != nil {
			t.Fatal(err)
		}
		mediaRes := callRaw("media_transform", map[string]any{
			"id":       wav.ID.String(),
			"format":   "mp3",
			"start":    0.25,
			"duration": 1.0,
			"name":     "tone-clip.mp3",
		})
		var mp3File struct {
			Title string `json:"title"`
			Mime  string `json:"mime"`
		}
		_ = json.Unmarshal([]byte(callText(mediaRes)), &mp3File)
		if mp3File.Title != "tone-clip.mp3" || mp3File.Mime != "audio/mpeg" {
			t.Fatalf("unexpected transformed audio: %+v", mp3File)
		}
	}
}
