// Package googlesheet defines the Google Sheets service and its operations.
package googlesheet

import "context"

// ValueRange contains a target A1 range and the values to write to it.
type ValueRange struct {
	Range  string
	Values [][]interface{}
}

// ISheets is the subset of Google Sheets operations used by the product writer.
type ISheets interface {
	GetValues(ctx context.Context, spreadsheetID, readRange string) ([][]interface{}, error)
	BatchUpdateValues(ctx context.Context, spreadsheetID string, data []ValueRange) error
	AppendValues(ctx context.Context, spreadsheetID, appendRange string, values [][]interface{}) error
	UpdateValues(ctx context.Context, spreadsheetID, writeRange string, values [][]interface{}) error
	ClearValues(ctx context.Context, spreadsheetID, clearRange string) error
	DeleteRows(ctx context.Context, spreadsheetID, sheetName string, rowIndices []int) error
}
