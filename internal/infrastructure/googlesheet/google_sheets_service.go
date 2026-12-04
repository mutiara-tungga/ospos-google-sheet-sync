package googlesheet

import (
	"context"
	"fmt"
	"sort"

	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

var _ ISheets = (*GoogleSheets)(nil)

// GoogleSheets embeds the generated API client and adds the operations used by adapters.
type GoogleSheets struct {
	*sheets.Service
}

func newGoogleSheetsService(ctx context.Context, credentialsFile string) (*GoogleSheets, error) {
	service, err := sheets.NewService(ctx, option.WithCredentialsFile(credentialsFile))
	if err != nil {
		return nil, fmt.Errorf("googlesheet: failed to create service: %w", err)
	}
	return &GoogleSheets{Service: service}, nil
}

// NewGoogleSheetsService creates the Google Sheets API implementation.
func NewGoogleSheetsService(ctx context.Context, credentialsFile string) (*GoogleSheets, error) {
	return newGoogleSheetsService(ctx, credentialsFile)
}

func (s *GoogleSheets) GetValues(ctx context.Context, request ReadValuesRequest) ([][]interface{}, error) {
	response, err := s.Spreadsheets.Values.Get(request.SpreadsheetID, request.Range).
		ValueRenderOption("UNFORMATTED_VALUE").Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	return response.Values, nil
}

func (s *GoogleSheets) BatchUpdateValues(ctx context.Context, request BatchUpdateValuesRequest) error {
	apiData := make([]*sheets.ValueRange, 0, len(request.Data))
	for _, valueRange := range request.Data {
		apiData = append(apiData, &sheets.ValueRange{
			Range:  valueRange.Range,
			Values: valueRange.Values,
		})
	}
	_, err := s.Spreadsheets.Values.BatchUpdate(
		request.SpreadsheetID,
		&sheets.BatchUpdateValuesRequest{ValueInputOption: "RAW", Data: apiData},
	).Context(ctx).Do()
	return err
}

func (s *GoogleSheets) AppendValues(ctx context.Context, request AppendValuesRequest) error {
	_, err := s.Spreadsheets.Values.Append(
		request.SpreadsheetID,
		request.Range,
		&sheets.ValueRange{Values: request.Values},
	).ValueInputOption("RAW").InsertDataOption("INSERT_ROWS").Context(ctx).Do()
	return err
}

func (s *GoogleSheets) UpdateValues(ctx context.Context, request UpdateValuesRequest) error {
	_, err := s.Spreadsheets.Values.Update(
		request.SpreadsheetID,
		request.Range,
		&sheets.ValueRange{Values: request.Values},
	).ValueInputOption("RAW").Context(ctx).Do()
	return err
}

func (s *GoogleSheets) ClearValues(ctx context.Context, request ClearValuesRequest) error {
	_, err := s.Spreadsheets.Values.Clear(
		request.SpreadsheetID,
		request.Range,
		&sheets.ClearValuesRequest{},
	).Context(ctx).Do()
	return err
}

func (s *GoogleSheets) DeleteRows(ctx context.Context, request DeleteRowsRequest) error {
	if len(request.RowIndices) == 0 {
		return nil
	}

	sheetID, err := s.getSheetID(ctx, request.SpreadsheetID, request.SheetName)
	if err != nil {
		return err
	}

	sort.Sort(sort.Reverse(sort.IntSlice(request.RowIndices)))
	requests := make([]*sheets.Request, 0, len(request.RowIndices))
	for _, index := range request.RowIndices {
		requests = append(requests, &sheets.Request{
			DeleteDimension: &sheets.DeleteDimensionRequest{
				Range: &sheets.DimensionRange{
					SheetId:    sheetID,
					Dimension:  "ROWS",
					StartIndex: int64(index),
					EndIndex:   int64(index + 1),
				},
			},
		})
	}

	_, err = s.Spreadsheets.BatchUpdate(
		request.SpreadsheetID,
		&sheets.BatchUpdateSpreadsheetRequest{Requests: requests},
	).Context(ctx).Do()
	return err
}

func (s *GoogleSheets) getSheetID(ctx context.Context, spreadsheetID, sheetName string) (int64, error) {
	spreadsheet, err := s.Spreadsheets.Get(spreadsheetID).Context(ctx).Do()
	if err != nil {
		return 0, fmt.Errorf("googlesheet: failed to get spreadsheet metadata: %w", err)
	}

	for _, sheet := range spreadsheet.Sheets {
		if sheet.Properties.Title == sheetName {
			return sheet.Properties.SheetId, nil
		}
	}
	return 0, fmt.Errorf("googlesheet: sheet %q not found", sheetName)
}
