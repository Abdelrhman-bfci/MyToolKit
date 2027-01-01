package main

import (
	"encoding/json"
	"errors"
	"os"

	"mytoolkit/internal/pdf"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// SaveExportPDF asks for a file name and writes the export as a PDF: the same
// document the drawer previews, laid out on pages with selectable text.
func (a *App) SaveExportPDF(name, doc string) (string, error) {
	var parsed pdf.Doc
	if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
		return "", err
	}
	if parsed.Title == "" {
		return "", errors.New("the export is empty")
	}
	if name == "" {
		name = "export.pdf"
	}
	file, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "Save PDF", DefaultFilename: name})
	if err != nil || file == "" {
		return "", err
	}
	return file, os.WriteFile(file, pdf.Build(parsed), 0o644)
}
