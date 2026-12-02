package googlesheet

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"golang-rest-api/internal/entities"

	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

// Writer writes product data to a Google Sheet using smart upsert logic:
// update existing rows, insert new ones, and delete rows for soft-deleted items.
type Writer struct {
	service       *sheets.Service
	spreadsheetID string
	sheetName     string
}

// NewWriter creates a new Google Sheets writer using a service account credentials file.
func NewWriter(ctx context.Context, credentialsFile, spreadsheetID, sheetName string) (*Writer, error) {
	srv, err := sheets.NewService(ctx, option.WithCredentialsFile(credentialsFile))
	if err != nil {
		return nil, fmt.Errorf("googlesheet: failed to create service: %w", err)
	}

	return &Writer{
		service:       srv,
		spreadsheetID: spreadsheetID,
		sheetName:     sheetName,
	}, nil
}

// headerRow returns the header row for the product sheet.
func headerRow() []interface{} {
	return []interface{}{
		"Item ID",
		"Name",
		"Cost Price",
		"Unit Price",
		"Category",
		"Description",
		"Stock Qty",
	}
}

// productToRow converts a Product entity to a sheet row.
// CostPrice and UnitPrice are rounded to plain integers (without sen) so Google Sheets formatting can be applied directly.
func productToRow(p entities.Product) []interface{} {
	return []interface{}{
		p.ItemID,
		p.Name,
		int64(math.Round(p.CostPrice)),
		int64(math.Round(p.UnitPrice)),
		p.Category,
		p.Description,
		math.Round(p.Quantity*100) / 100,
	}
}

// cellString normalizes a cell value to a string without scientific notation for numbers.
func cellString(v interface{}) string {
	switch val := v.(type) {
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(val, 10)
	case int:
		return strconv.Itoa(val)
	case string:
		return val
	default:
		return fmt.Sprintf("%v", val)
	}
}

// rowsEqual compares two sheet rows field-by-field.
func rowsEqual(a, b []interface{}) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if cellString(a[i]) != cellString(b[i]) {
			return false
		}
	}
	return true
}

// readExistingRows reads the current sheet and returns a map of item_id → (row index, row data),
// plus a boolean indicating whether the sheet is completely empty.
// Row index is 0-based (row 0 = header, row 1 = first data row).
func (w *Writer) readExistingRows(ctx context.Context) (map[int]existingRow, bool, error) {
	resp, err := w.service.Spreadsheets.Values.Get(
		w.spreadsheetID,
		w.sheetRange(""),
	).ValueRenderOption("UNFORMATTED_VALUE").Context(ctx).Do()
	if err != nil {
		return nil, false, fmt.Errorf("googlesheet: failed to read sheet: %w", err)
	}

	if len(resp.Values) == 0 {
		return nil, true, nil
	}

	result := make(map[int]existingRow)
	for i, row := range resp.Values {
		if i == 0 {
			continue // skip header
		}
		if len(row) == 0 {
			continue
		}
		itemID, err := toInt(row[0])
		if err != nil {
			continue // skip rows with non-numeric item_id
		}
		result[itemID] = existingRow{
			rowIndex: i, // 0-based index in the sheet
			data:     row,
		}
	}
	return result, false, nil
}

type existingRow struct {
	rowIndex int
	data     []interface{}
}

// toInt converts an interface{} value to int (handles string and float64 from Sheets API).
func toInt(v interface{}) (int, error) {
	switch val := v.(type) {
	case float64:
		return int(val), nil
	case string:
		return strconv.Atoi(val)
	case int:
		return val, nil
	default:
		return 0, fmt.Errorf("cannot convert %T to int", v)
	}
}

// WriteProducts performs a smart upsert:
// 1. Read the current sheet to get existing rows by item_id.
// 2. For each DB product: update if changed, or mark as "to insert" if new.
// 3. Delete rows for items that are soft-deleted (present in DB with deleted=1) or no longer in DB.
// 4. Append new rows at the end.
func (w *Writer) WriteProducts(ctx context.Context, products []entities.Product) error {
	// Ensure header exists — read current sheet
	existing, isEmpty, err := w.readExistingRows(ctx)
	if err != nil {
		return err
	}
	if isEmpty {
		// On first run, write the header and all rows.
		return w.fullWrite(ctx, products)
	}

	// Collect batch update data and rows to delete
	var updateData []*sheets.ValueRange
	var newRows [][]interface{}
	rowsToDelete := []int{} // 0-based row indices to delete

	for _, p := range products {
		newRow := productToRow(p)
		if ex, found := existing[p.ItemID]; found {
			// Existing row — check if data changed
			if !rowsEqual(newRow, ex.data) {
				// Update this row in place
				rowNum := ex.rowIndex + 1 // Sheets API uses 1-based row numbers
				cellRange := w.sheetRange(fmt.Sprintf("A%d", rowNum))
				updateData = append(updateData, &sheets.ValueRange{
					Range:  cellRange,
					Values: [][]interface{}{newRow},
				})
			}
			// Remove from existing map — what remains are rows to delete
			delete(existing, p.ItemID)
		} else {
			// New row — will append
			newRows = append(newRows, newRow)
		}
	}

	// Whatever remains in `existing` is no longer in the active DB set → delete
	for _, ex := range existing {
		rowsToDelete = append(rowsToDelete, ex.rowIndex)
	}

	// Execute batch update for changed rows
	if len(updateData) > 0 {
		batchReq := &sheets.BatchUpdateValuesRequest{
			ValueInputOption: "RAW",
			Data:             updateData,
		}
		_, err := w.service.Spreadsheets.Values.BatchUpdate(
			w.spreadsheetID, batchReq,
		).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("googlesheet: batch update failed: %w", err)
		}
	}

	// Delete rows (from bottom to top so indices don't shift)
	if len(rowsToDelete) > 0 {
		if err := w.deleteRows(ctx, rowsToDelete); err != nil {
			return fmt.Errorf("googlesheet: delete rows failed: %w", err)
		}
	}

	// Append new rows
	if len(newRows) > 0 {
		appendRange := w.sheetRange("A1")
		valueRange := &sheets.ValueRange{
			Values: newRows,
		}
		_, err := w.service.Spreadsheets.Values.Append(
			w.spreadsheetID, appendRange, valueRange,
		).ValueInputOption("RAW").InsertDataOption("INSERT_ROWS").Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("googlesheet: append failed: %w", err)
		}
	}

	return w.updateLastSynced(ctx)
}

// deleteRows removes rows at the given 0-based indices using batchUpdate.

// updateLastSynced writes the last sync timestamp to cells I1:J1.
func (w *Writer) updateLastSynced(ctx context.Context) error {
	cellRange := w.sheetRange("I1:J1")
	valueRange := &sheets.ValueRange{
		Values: [][]interface{}{
			{"Last Synced", time.Now().Format("02-01-2006 15:04:05 MST")},
		},
	}

	_, err := w.service.Spreadsheets.Values.Update(
		w.spreadsheetID,
		cellRange,
		valueRange,
	).ValueInputOption("RAW").Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("googlesheet: failed to update last synced timestamp: %w", err)
	}

	return nil
}

// Rows are deleted from bottom to top to avoid index shifting.
func (w *Writer) deleteRows(ctx context.Context, rowIndices []int) error {
	// Get the sheet ID (not the spreadsheet ID, but the individual sheet/tab ID)
	sheetID, err := w.getSheetID(ctx)
	if err != nil {
		return err
	}

	// Sort descending so we delete from bottom to top
	sortDescending(rowIndices)

	var requests []*sheets.Request
	for _, idx := range rowIndices {
		requests = append(requests, &sheets.Request{
			DeleteDimension: &sheets.DeleteDimensionRequest{
				Range: &sheets.DimensionRange{
					SheetId:    sheetID,
					Dimension:  "ROWS",
					StartIndex: int64(idx),
					EndIndex:   int64(idx + 1),
				},
			},
		})
	}

	_, err = w.service.Spreadsheets.BatchUpdate(
		w.spreadsheetID,
		&sheets.BatchUpdateSpreadsheetRequest{Requests: requests},
	).Context(ctx).Do()
	return err
}

// getSheetID returns the numeric sheet ID for the configured sheet name.
func (w *Writer) getSheetID(ctx context.Context) (int64, error) {
	spreadsheet, err := w.service.Spreadsheets.Get(w.spreadsheetID).Context(ctx).Do()
	if err != nil {
		return 0, fmt.Errorf("googlesheet: failed to get spreadsheet metadata: %w", err)
	}

	for _, s := range spreadsheet.Sheets {
		if s.Properties.Title == w.sheetName {
			return s.Properties.SheetId, nil
		}
	}

	return 0, fmt.Errorf("googlesheet: sheet %q not found", w.sheetName)
}

// sortDescending sorts an int slice in descending order (simple insertion sort for small slices).
func sortDescending(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] > a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// fullWrite clears and rewrites the entire sheet (used on first run when the sheet is empty).
func (w *Writer) fullWrite(ctx context.Context, products []entities.Product) error {
	sheetRange := w.sheetRange("")

	// Clear
	_, err := w.service.Spreadsheets.Values.Clear(
		w.spreadsheetID, sheetRange,
		&sheets.ClearValuesRequest{},
	).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("googlesheet: failed to clear sheet: %w", err)
	}

	// Build rows: header + data
	rows := make([][]interface{}, 0, len(products)+1)
	rows = append(rows, headerRow())
	for _, p := range products {
		rows = append(rows, productToRow(p))
	}

	// Write
	_, err = w.service.Spreadsheets.Values.Update(
		w.spreadsheetID, sheetRange,
		&sheets.ValueRange{Values: rows},
	).ValueInputOption("RAW").Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("googlesheet: failed to write sheet: %w", err)
	}

	return w.updateLastSynced(ctx)
}

// sheetRange quotes the tab name so names containing spaces or apostrophes work.
func (w *Writer) sheetRange(cells string) string {
	title := strings.ReplaceAll(w.sheetName, "'", "''")
	if cells == "" {
		return "'" + title + "'"
	}
	return "'" + title + "'!" + cells
}
