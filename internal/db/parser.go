package db

import (
	"encoding/csv"
	"os"
	"strconv"
	"time"
)

func ParseInitialBalances(filepath string) ([]InitialBalance, error) {
	file, err := os.Open(filepath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	var results []InitialBalance
	for i, row := range records {
		if i == 0 {
			continue // skip header
		}
		balance, _ := strconv.ParseFloat(row[2], 64)
		results = append(results, InitialBalance{
			UserID:         row[0],
			BankID:         row[1],
			OpeningBalance: balance,
		})
	}
	return results, nil
}

func ParseCBSFeed(filepath string) ([]CBSFeed, error) {
	file, err := os.Open(filepath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	var results []CBSFeed
	for i, row := range records {
		if i == 0 {
			continue
		}
		amount, _ := strconv.ParseFloat(row[5], 64)
		parsedTime, err := time.Parse("2006-01-02T15:04:05.999999", row[6])
		if err != nil {
			continue
		}

		results = append(results, CBSFeed{
			CBSRef:         row[0],
			SenderID:       row[1],
			SenderBankID:   row[2],
			ReceiverID:     row[3],
			ReceiverBankID: row[4],
			Amount:         amount,
			Timestamp:      parsedTime,
			Status:         row[7],
		})
	}
	return results, nil
}

func ParsePGWFeed(filepath string) ([]PGWFeed, error) {
	file, err := os.Open(filepath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	var results []PGWFeed
	for i, row := range records {
		if i == 0 {
			continue
		}
		amount, _ := strconv.ParseFloat(row[5], 64)
		parsedTime, err := time.Parse("2006-01-02T15:04:05.999999", row[6])
		if err != nil {
			continue
		}

		results = append(results, PGWFeed{
			PGWRef:         row[0],
			SenderID:       row[1],
			SenderBankID:   row[2],
			ReceiverID:     row[3],
			ReceiverBankID: row[4],
			Amount:         amount,
			Timestamp:      parsedTime,
			Status:         row[7],
		})
	}
	return results, nil
}

func ParseICNFeed(filepath string) ([]ICNFeed, error) {
	file, err := os.Open(filepath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	var results []ICNFeed
	for i, row := range records {
		if i == 0 {
			continue
		}
		
		feed := ICNFeed{
			ICNRef:         row[0],
			SenderID:       row[1],
			SenderBankID:   row[2],
			ReceiverID:     row[3],
			ReceiverBankID: row[4],
			Status:         row[7],
		}
		feed.Amount, _ = strconv.ParseFloat(row[5], 64)
		parsedTime, err := time.Parse("2006-01-02T15:04:05.999999", row[6])
		if err != nil {
			continue
		}
		feed.Timestamp = parsedTime

		if len(row) > 8 && row[8] != "" {
			feed.DependsOn.String = row[8]
			feed.DependsOn.Valid = true
		}

		results = append(results, feed)
	}
	return results, nil
}
