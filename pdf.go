package main

import (
	"bytes"
	"fmt"
	"time"

	"github.com/jung-kurt/gofpdf"
)

// buildReportPDF генерирует PDF-отчет по батчам.
func buildReportPDF(batches []*Batch) ([]byte, error) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetTitle("Links Status Report", false)
	pdf.SetAuthor("links-checker", false)

	for i, batch := range batches {
		pdf.AddPage()

		pdf.SetFont("Arial", "B", 16)
		pdf.Cell(0, 10, fmt.Sprintf("Report for batch #%d", batch.ID))
		pdf.Ln(10)

		pdf.SetFont("Arial", "", 12)
		pdf.Cell(0, 8, fmt.Sprintf("Created at: %s", batch.CreatedAt.Format(time.RFC3339)))
		pdf.Ln(6)

		pdf.Cell(0, 8, fmt.Sprintf("Number of links: %d", len(batch.Links)))
		pdf.Ln(10)

		// Табличка.
		pdf.SetFont("Arial", "B", 11)
		pdf.CellFormat(90, 8, "URL", "1", 0, "", false, 0, "")
		pdf.CellFormat(30, 8, "Status", "1", 0, "", false, 0, "")
		pdf.CellFormat(60, 8, "Last checked", "1", 0, "", false, 0, "")
		pdf.Ln(-1)

		pdf.SetFont("Arial", "", 10)
		for _, link := range batch.Links {
			pdf.CellFormat(90, 6, truncate(link.URL, 70), "1", 0, "", false, 0, "")
			pdf.CellFormat(30, 6, string(link.Status), "1", 0, "", false, 0, "")
			pdf.CellFormat(60, 6, link.LastCheckedAt.Format(time.RFC3339), "1", 0, "", false, 0, "")
			pdf.Ln(-1)
		}

		// Простенький футер.
		if i == len(batches)-1 {
			pdf.Ln(10)
			pdf.SetFont("Arial", "I", 8)
			pdf.Cell(0, 5, fmt.Sprintf("Generated at: %s", time.Now().Format(time.RFC3339)))
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}
