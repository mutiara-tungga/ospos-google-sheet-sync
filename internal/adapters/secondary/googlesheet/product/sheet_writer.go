package product

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"golang-rest-api/internal/entities"
	"golang-rest-api/internal/infrastructure/googlesheet"
	pkgErr "golang-rest-api/pkg/error"
)

// Writer synchronizes active product data with a Google Sheet.
type Writer struct {
	service       googlesheet.ISheets
	spreadsheetID string
	sheetName     string
}

type WriterConfig struct {
	Service       googlesheet.ISheets
	SpreadsheetID string
	SheetName     string
}

// NewWriterWithService creates a writer using an injected Sheets service.
// It can be used to provide a mock implementation in tests.
func NewWriterWithService(config WriterConfig) (*Writer, error) {
	if config.Service == nil {
		return nil, fmt.Errorf("googlesheet: sheets service must not be nil")
	}
	return &Writer{
		service:       config.Service,
		spreadsheetID: config.SpreadsheetID,
		sheetName:     config.SheetName,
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

// readExistingRows returns existing products and whether the sheet needs a full initialization.
// Row index is 0-based (row 0 = header, row 1 = first data row).
func (w *Writer) readExistingRows(ctx context.Context) (map[int]existingRow, bool, error) {
	values, err := w.service.GetValues(ctx, googlesheet.ReadValuesRequest{
		SpreadsheetID: w.spreadsheetID,
		Range:         w.sheetRange(""),
	})
	if err != nil {
		return nil, false, pkgErr.WrapAndLog(ctx, pkgErr.WrapAndLogParams{
			CustomError:   pkgErr.NewInternalError("googlesheet: failed to read sheet", "GOOGLE_SHEET_READ_FAILED"),
			OriginalError: err,
		})
	}

	if len(values) == 0 || !hasHeader(values[0]) {
		return nil, true, nil
	}

	result := make(map[int]existingRow)
	for i, row := range values {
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

func hasHeader(row []interface{}) bool {
	expected := headerRow()
	if len(row) < len(expected) {
		return false
	}
	return rowsEqual(expected, row[:len(expected)])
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

// WriteProducts updates changed rows, removes rows no longer in the active
// product set, appends new products, and records the sync time.
func (w *Writer) WriteProducts(ctx context.Context, products []entities.Product) error {
	existing, needsFullWrite, err := w.readExistingRows(ctx)
	if err != nil {
		return err
	}
	if needsFullWrite {
		return w.fullWrite(ctx, products)
	}

	plan := planChanges(products, existing)
	if err := w.updateRows(ctx, plan.updates); err != nil {
		return err
	}
	if err := w.deleteRows(ctx, plan.rowsToDelete); err != nil {
		return err
	}
	if err := w.appendRows(ctx, plan.newRows); err != nil {
		return err
	}

	return w.updateLastSynced(ctx)
}

type changePlan struct {
	updates      []rowUpdate
	rowsToDelete []int
	newRows      [][]interface{}
}

type rowUpdate struct {
	rowNumber int
	values    []interface{}
}

func planChanges(products []entities.Product, existing map[int]existingRow) changePlan {
	var plan changePlan
	for _, product := range products {
		newRow := productToRow(product)
		if row, found := existing[product.ItemID]; found {
			if !rowsEqual(newRow, row.data) {
				rowNumber := row.rowIndex + 1 // Sheets API row numbers are 1-based.
				plan.updates = append(plan.updates, rowUpdate{
					rowNumber: rowNumber,
					values:    newRow,
				})
			}
			delete(existing, product.ItemID)
			continue
		}
		plan.newRows = append(plan.newRows, newRow)
	}

	for _, row := range existing {
		plan.rowsToDelete = append(plan.rowsToDelete, row.rowIndex)
	}
	return plan
}

func (w *Writer) updateRows(ctx context.Context, rows []rowUpdate) error {
	if len(rows) == 0 {
		return nil
	}
	values := make([]googlesheet.ValueRange, 0, len(rows))
	for _, row := range rows {
		values = append(values, googlesheet.ValueRange{
			Range:  w.sheetRange(fmt.Sprintf("A%d", row.rowNumber)),
			Values: [][]interface{}{row.values},
		})
	}
	err := w.service.BatchUpdateValues(ctx, googlesheet.BatchUpdateValuesRequest{
		SpreadsheetID: w.spreadsheetID,
		Data:          values,
	})
	if err != nil {
		return pkgErr.WrapAndLog(ctx, pkgErr.WrapAndLogParams{
			CustomError:   pkgErr.NewInternalError("googlesheet: batch update failed", "GOOGLE_SHEET_WRITE_FAILED"),
			OriginalError: err,
		})
	}
	return nil
}

func (w *Writer) appendRows(ctx context.Context, rows [][]interface{}) error {
	if len(rows) == 0 {
		return nil
	}
	err := w.service.AppendValues(ctx, googlesheet.AppendValuesRequest{
		SpreadsheetID: w.spreadsheetID,
		Range:         w.sheetRange("A1"),
		Values:        rows,
	})
	if err != nil {
		return pkgErr.WrapAndLog(ctx, pkgErr.WrapAndLogParams{
			CustomError:   pkgErr.NewInternalError("googlesheet: append failed", "GOOGLE_SHEET_WRITE_FAILED"),
			OriginalError: err,
		})
	}
	return nil
}

// updateLastSynced writes the last sync timestamp to cells I1:J1.
func (w *Writer) updateLastSynced(ctx context.Context) error {
	cellRange := w.sheetRange("I1:J1")
	values := [][]interface{}{
		{"Last Synced", time.Now().Format("02-01-2006 15:04:05 MST")},
	}

	err := w.service.UpdateValues(ctx, googlesheet.UpdateValuesRequest{
		SpreadsheetID: w.spreadsheetID,
		Range:         cellRange,
		Values:        values,
	})
	if err != nil {
		return pkgErr.WrapAndLog(ctx, pkgErr.WrapAndLogParams{
			CustomError:   pkgErr.NewInternalError("googlesheet: failed to update last synced timestamp", "GOOGLE_SHEET_WRITE_FAILED"),
			OriginalError: err,
		})
	}

	return nil
}

// Rows are deleted from bottom to top to avoid index shifting.
func (w *Writer) deleteRows(ctx context.Context, rowIndices []int) error {
	err := w.service.DeleteRows(ctx, googlesheet.DeleteRowsRequest{
		SpreadsheetID: w.spreadsheetID,
		SheetName:     w.sheetName,
		RowIndices:    rowIndices,
	})
	if err != nil {
		return pkgErr.WrapAndLog(ctx, pkgErr.WrapAndLogParams{
			CustomError:   pkgErr.NewInternalError("googlesheet: delete rows failed", "GOOGLE_SHEET_WRITE_FAILED"),
			OriginalError: err,
		})
	}
	return nil
}

// fullWrite clears and rewrites the sheet when it is empty or lacks the expected header.
func (w *Writer) fullWrite(ctx context.Context, products []entities.Product) error {
	sheetRange := w.sheetRange("")

	// Clear
	err := w.service.ClearValues(ctx, googlesheet.ClearValuesRequest{
		SpreadsheetID: w.spreadsheetID,
		Range:         sheetRange,
	})
	if err != nil {
		return pkgErr.WrapAndLog(ctx, pkgErr.WrapAndLogParams{
			CustomError:   pkgErr.NewInternalError("googlesheet: failed to clear sheet", "GOOGLE_SHEET_WRITE_FAILED"),
			OriginalError: err,
		})
	}

	// Build rows: header + data
	rows := make([][]interface{}, 0, len(products)+1)
	rows = append(rows, headerRow())
	for _, p := range products {
		rows = append(rows, productToRow(p))
	}

	// Write
	err = w.service.UpdateValues(ctx, googlesheet.UpdateValuesRequest{
		SpreadsheetID: w.spreadsheetID,
		Range:         w.sheetRange("A1"),
		Values:        rows,
	})
	if err != nil {
		return pkgErr.WrapAndLog(ctx, pkgErr.WrapAndLogParams{
			CustomError:   pkgErr.NewInternalError("googlesheet: failed to write sheet", "GOOGLE_SHEET_WRITE_FAILED"),
			OriginalError: err,
		})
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
