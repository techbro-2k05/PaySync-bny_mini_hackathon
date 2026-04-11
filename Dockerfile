FROM golang:1.25-alpine
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download || true

COPY . .

RUN go build -o paysync ./cmd/api/main.go

CMD ["./paysync"]
