package career

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

const MaxPDFBytes = 2 * 1024 * 1024
const maxResumeText = 20000

func pdfAvailable() bool {
	_, err := exec.LookPath("pdftotext")
	return err == nil && os.Getenv("CAREER_PDF_ENABLED") == "true"
}

type limitedOutput struct{ buffer bytes.Buffer }

func (w *limitedOutput) Write(p []byte) (int, error) {
	if w.buffer.Len()+len(p) > maxResumeText {
		return 0, errors.New("resume text too large")
	}
	return w.buffer.Write(p)
}

func ParsePDF(ctx context.Context, data []byte) (string, error) {
	if len(data) > MaxPDFBytes || !bytes.HasPrefix(data, []byte("%PDF-")) {
		return "", ErrInvalid
	}
	if !pdfAvailable() {
		return "", ErrUnavailable
	}
	path, err := exec.LookPath("pdftotext")
	if err != nil {
		return "", ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-f", "1", "-l", "10", "-enc", "UTF-8", "-", "-")
	cmd.Stdin = bytes.NewReader(data)
	var output limitedOutput
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return "", ErrInvalid
	}
	value := strings.TrimSpace(output.buffer.String())
	if value == "" || strings.ContainsRune(value, 0) {
		return "", ErrInvalid
	}
	return value, nil
}
