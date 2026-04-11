package db

import (
	"database/sql"
	"time"
)

// --- Raw feed structs (DB rows) ---

type InitialBalance struct {
	UserID         string  `db:"user_id"`
	BankID         string  `db:"bank_id"`
	OpeningBalance float64 `db:"opening_balance"`
}

type CBSFeed struct {
	CBSRef         string    `db:"cbs_ref"`
	SenderID       string    `db:"sender_id"`
	SenderBankID   string    `db:"sender_bank_id"`
	ReceiverID     string    `db:"receiver_id"`
	ReceiverBankID string    `db:"receiver_bank_id"`
	Amount         float64   `db:"amount"`
	Timestamp      time.Time `db:"timestamp"`
	Status         string    `db:"status"`
}

type PGWFeed struct {
	PGWRef         string    `db:"pgw_ref"`
	SenderID       string    `db:"sender_id"`
	SenderBankID   string    `db:"sender_bank_id"`
	ReceiverID     string    `db:"receiver_id"`
	ReceiverBankID string    `db:"receiver_bank_id"`
	Amount         float64   `db:"amount"`
	Timestamp      time.Time `db:"timestamp"`
	Status         string    `db:"status"`
}

type ICNFeed struct {
	ICNRef         string         `db:"icn_ref"`
	SenderID       string         `db:"sender_id"`
	SenderBankID   string         `db:"sender_bank_id"`
	ReceiverID     string         `db:"receiver_id"`
	ReceiverBankID string         `db:"receiver_bank_id"`
	Amount         float64        `db:"amount"`
	Timestamp      time.Time      `db:"timestamp"`
	Status         string         `db:"status"`
	DependsOn      sql.NullString `db:"depends_on"`
}

// --- Matched transaction (output of 3-way matching) ---

type MatchedTransaction struct {
	MatchID               string
	CBSRef                string
	PGWRef                string
	ICNRef                string
	SenderID              string
	SenderBankID          string
	ReceiverID            string
	ReceiverBankID        string
	NormalisedAmount      float64
	TimestampCBS          time.Time
	TimestampPGW          time.Time
	TimestampICN          time.Time
	MaxTimestampDeltaSecs float64
	DependsOnICNRef       string
	DependsOnMatchID      string // resolved after matching
	Window                string // W1, W2, W3
}

// --- Settlement log entry ---

type SettlementLog struct {
	MatchID          string
	Window           string
	ProcessingOrder  int
	NormalisedAmount float64
	SenderID         string
	ReceiverID       string
	DependsOnMatchID string
	Status           string // SETTLED, FAILED_SETTLEMENT, FAILED_DEPENDENCY, CIRCULAR_DEPENDENCY
}
