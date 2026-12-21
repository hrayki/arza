package testtools

import (
	"os/exec"
	"testing"
)

var packages = map[string]string{
	"ffmpeg":       "ffmpeg",
	"ffprobe":      "ffmpeg",
	"pdfinfo":      "poppler-utils",
	"pdftoppm":     "poppler-utils",
	"pdfseparate":  "poppler-utils",
	"pdfunite":     "poppler-utils",
	"heif-convert": "libheif-examples",
}

func Need(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("this test runs %s and it isn't installed: install the package %s (docs/development.md lists what the tests need)", tool, packages[tool])
		}
	}
}
