// Package googlesheet defines the Google Sheets service and its operations.
package googlesheet

import "context"

// ValueRange contains a target A1 range and the values to write to it.
type ValueRange struct {
	Range  string
	Values [][]interface{}
}

type ReadValuesRequest struct {
	SpreadsheetID string
	Range         string
}

type BatchUpdateValuesRequest struct {
	SpreadsheetID string
	Data          []ValueRange
}

type AppendValuesRequest struct {
	SpreadsheetID string
	Range         string
	Values        [][]interface{}
}

type UpdateValuesRequest struct {
	SpreadsheetID string
	Range         string
	Values        [][]interface{}
}

type ClearValuesRequest struct {
	SpreadsheetID string
	Range         string
}

type DeleteRowsRequest struct {
	SpreadsheetID string
	SheetName     string
	RowIndices    []int
}

// ISheets is the subset of Google Sheets operations used by the product writer.
type ISheets interface {
	GetValues(ctx context.Context, request ReadValuesRequest) ([][]interface{}, error)
	BatchUpdateValues(ctx context.Context, request BatchUpdateValuesRequest) error
	AppendValues(ctx context.Context, request AppendValuesRequest) error
	UpdateValues(ctx context.Context, request UpdateValuesRequest) error
	ClearValues(ctx context.Context, request ClearValuesRequest) error
	DeleteRows(ctx context.Context, request DeleteRowsRequest) error
}
