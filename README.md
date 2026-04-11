# PaySync

## Overview
PaySync is a pipeline for ingesting, matching, settling, and reporting on financial transactions. It is designed for hackathon evaluation and processes CSV data end-to-end.

## Structure
- `cmd/paysync/main.go`: Entry point, orchestrates pipeline steps
- `internal/models/types.go`: Shared structs (Transaction, User, Match)
- `internal/ingestion/csv_parser.go`: Reads input, enforces deduplication
- `internal/matcher/engine.go`: 3-way matching logic
- `internal/settlement/graph.go`: Dependency resolution, cycle detection
- `internal/settlement/windows.go`: Sorts matches into W1, W2, W3
- `internal/settlement/executor.go`: Handles debits, credits, balance checks
- `internal/reporting/csv_writer.go`: Generates 5 output CSVs
- `internal/reporting/dashboard.go`: Terminal UI
- `data/`: Place hackathon CSVs here

## Setup
1. Place your input CSVs in the `data/` directory.
2. Run the pipeline:
   ```sh
   go run ./cmd/paysync
   ```
3. Outputs will be generated in the project directory.

## Requirements
- Go 1.21+

## Notes
- This is a hackathon template. Implement the logic in each file as needed.
