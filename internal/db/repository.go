package db

import (
	"github.com/jmoiron/sqlx"
)

type Repository struct {
	DB *sqlx.DB
}

func NewRepository(db *sqlx.DB) *Repository {
	return &Repository{DB: db}
}

// --- Data loading (CSV -> DB) ---

func (r *Repository) LoadInitialBalances(filepath string) (int, error) {
	records, err := ParseInitialBalances(filepath)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, bal := range records {
		res, err := r.DB.NamedExec(`
			INSERT INTO initial_balances (user_id, bank_id, opening_balance)
			VALUES (:user_id, :bank_id, :opening_balance)
			ON CONFLICT (user_id) DO NOTHING
		`, &bal)
		if err == nil {
			rowsAffected, _ := res.RowsAffected()
			count += int(rowsAffected)
		}
	}
	return count, nil
}

func (r *Repository) LoadCBSFeed(filepath string) (int, error) {
	records, err := ParseCBSFeed(filepath)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, feed := range records {
		res, err := r.DB.NamedExec(`
			INSERT INTO cbs_feed (cbs_ref, sender_id, sender_bank_id, receiver_id, receiver_bank_id, amount, timestamp, status)
			VALUES (:cbs_ref, :sender_id, :sender_bank_id, :receiver_id, :receiver_bank_id, :amount, :timestamp, :status)
			ON CONFLICT (sender_id, receiver_id, amount, timestamp) DO NOTHING
		`, &feed)
		if err == nil {
			rowsAffected, _ := res.RowsAffected()
			count += int(rowsAffected)
		}
	}
	return count, nil
}

func (r *Repository) LoadPGWFeed(filepath string) (int, error) {
	records, err := ParsePGWFeed(filepath)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, feed := range records {
		res, err := r.DB.NamedExec(`
			INSERT INTO pgw_feed (pgw_ref, sender_id, sender_bank_id, receiver_id, receiver_bank_id, amount, timestamp, status)
			VALUES (:pgw_ref, :sender_id, :sender_bank_id, :receiver_id, :receiver_bank_id, :amount, :timestamp, :status)
			ON CONFLICT (sender_id, receiver_id, amount, timestamp) DO NOTHING
		`, &feed)
		if err == nil {
			rowsAffected, _ := res.RowsAffected()
			count += int(rowsAffected)
		}
	}
	return count, nil
}

func (r *Repository) LoadICNFeed(filepath string) (int, error) {
	records, err := ParseICNFeed(filepath)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, feed := range records {
		res, err := r.DB.NamedExec(`
			INSERT INTO icn_feed (icn_ref, sender_id, sender_bank_id, receiver_id, receiver_bank_id, amount, timestamp, status, depends_on)
			VALUES (:icn_ref, :sender_id, :sender_bank_id, :receiver_id, :receiver_bank_id, :amount, :timestamp, :status, :depends_on)
			ON CONFLICT (sender_id, receiver_id, amount, timestamp) DO NOTHING
		`, &feed)
		if err == nil {
			rowsAffected, _ := res.RowsAffected()
			count += int(rowsAffected)
		}
	}
	return count, nil
}

// --- Query helpers (used by DAG and settlement logic) ---

func (r *Repository) FetchAllICN() ([]ICNFeed, error) {
	var rows []ICNFeed
	err := r.DB.Select(&rows, `SELECT * FROM icn_feed WHERE status = 'SUCCESS'`)
	return rows, err
}

func (r *Repository) FetchAllCBS() ([]CBSFeed, error) {
	var rows []CBSFeed
	err := r.DB.Select(&rows, `SELECT * FROM cbs_feed WHERE status = 'SUCCESS'`)
	return rows, err
}

func (r *Repository) FetchAllPGW() ([]PGWFeed, error) {
	var rows []PGWFeed
	err := r.DB.Select(&rows, `SELECT * FROM pgw_feed WHERE status = 'SUCCESS'`)
	return rows, err
}

func (r *Repository) FetchBalances() ([]InitialBalance, error) {
	var rows []InitialBalance
	err := r.DB.Select(&rows, `SELECT * FROM initial_balances`)
	return rows, err
}
