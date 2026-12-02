package googlesheet

import (
	"context"
	"fmt"
	"sort"

	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

var _ ISheets = (*googleSheetsService)(nil)

type googleSheetsService struct {
	service *sheets.Service
}

func newGoogleSheetsService(ctx context.Context, credentialsFile string) (*googleSheetsService, error) {
	service, err := sheets.NewService(ctx, option.WithCredentialsFile(credentialsFile))
	if err != nil {
		return nil, fmt.Errorf("googlesheet: failed to create service: %w", err)
	}
	return &googleSheetsService{service: service}, nil
}

// NewGoogleSheetsService creates the Google Sheets API implementation.
func NewGoogleSheetsService(ctx context.Context, credentialsFile string) (ISheets, error) {
	return newGoogleSheetsService(ctx, credentialsFile)
}

func (s *googleSheetsService) GetValues(ctx context.Context, spreadsheetID, readRange string) ([][]interface{}, error) {
	response, err := s.service.Spreadsheets.Values.Get(spreadsheetID, readRange).
		ValueRenderOption("UNFORMATTED_VALUE").Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	return response.Values, nil
}

func (s *googleSheetsService) BatchUpdateValues(ctx context.Context, spreadsheetID string, data []ValueRange) error {
	apiData := make([]*sheets.ValueRange, 0, len(data))
	for _, valueRange := range data {
		apiData = append(apiData, &sheets.ValueRange{
			Range:  valueRange.Range,
			Values: valueRange.Values,
		})
	}
	_, err := s.service.Spreadsheets.Values.BatchUpdate(
		spreadsheetID,
		&sheets.BatchUpdateValuesRequest{ValueInputOption: "RAW", Data: apiData},
	).Context(ctx).Do()
	return err
}

func (s *googleSheetsService) AppendValues(ctx context.Context, spreadsheetID, appendRange string, values [][]interface{}) error {
	_, err := s.service.Spreadsheets.Values.Append(
		spreadsheetID,
		appendRange,
		&sheets.ValueRange{Values: values},
	).ValueInputOption("RAW").InsertDataOption("INSERT_ROWS").Context(ctx).Do()
	return err
}

func (s *googleSheetsService) UpdateValues(ctx context.Context, spreadsheetID, writeRange string, values [][]interface{}) error {
	_, err := s.service.Spreadsheets.Values.Update(
		spreadsheetID,
		writeRange,
		&sheets.ValueRange{Values: values},
	).ValueInputOption("RAW").Context(ctx).Do()
	return err
}

func (s *googleSheetsService) ClearValues(ctx context.Context, spreadsheetID, clearRange string) error {
	_, err := s.service.Spreadsheets.Values.Clear(
		spreadsheetID,
		clearRange,
		&sheets.ClearValuesRequest{},
	).Context(ctx).Do()
	return err
}

func (s *googleSheetsService) DeleteRows(ctx context.Context, spreadsheetID, sheetName string, rowIndices []int) error {
	if len(rowIndices) == 0 {
		return nil
	}

	sheetID, err := s.getSheetID(ctx, spreadsheetID, sheetName)
	if err != nil {
		return err
	}

	sort.Sort(sort.Reverse(sort.IntSlice(rowIndices)))
	requests := make([]*sheets.Request, 0, len(rowIndices))
	for _, index := range rowIndices {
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

	_, err = s.service.Spreadsheets.BatchUpdate(
		spreadsheetID,
		&sheets.BatchUpdateSpreadsheetRequest{Requests: requests},
	).Context(ctx).Do()
	return err
}

func (s *googleSheetsService) getSheetID(ctx context.Context, spreadsheetID, sheetName string) (int64, error) {
	spreadsheet, err := s.service.Spreadsheets.Get(spreadsheetID).Context(ctx).Do()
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
