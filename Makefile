.PHONY: all build run test clean

APP_NAME = paysync
BUILD_DIR = .
CMD_DIR = ./cmd/api

all: build

build:
	@echo "Building $(APP_NAME)..."
	@go build -o $(APP_NAME) $(CMD_DIR)/main.go
	@echo "Build complete. Run with ./$(APP_NAME)"

run: build
	@echo "Running $(APP_NAME)..."
	@./$(APP_NAME)

test:
	@echo "Running tests..."
	@go test -v ./...

vet:
	@echo "Vetting code..."
	@go vet ./...

clean:
	@echo "Cleaning up..."
	@rm -f $(APP_NAME)
	@rm -rf output/
	@echo "Clean complete."
