package engine

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"sort"
	"time"

	"paysync/internal/db"
)

// ExecuteSettlement runs the full settlement across W1, W2, W3.
// It takes matched transactions, the DAG result (for circular refs),
// and initial balances.
// Returns settlement logs and balance snapshots per window.
func ExecuteSettlement(
	matches []db.MatchedTransaction,
	dag *DAGResult,
	rawBalances []db.InitialBalance,
) ([]db.SettlementLog, map[string]map[string]float64) {

	// Build balance map
	balances := make(map[string]float64)
	for _, b := range rawBalances {
		balances[b.UserID] = b.OpeningBalance
	}

	// Index: icn_ref -> match_id, match_id -> match
	icnToMatchID := make(map[string]string)
	matchByID := make(map[string]db.MatchedTransaction)
	for _, m := range matches {
		icnToMatchID[m.ICNRef] = m.MatchID
		matchByID[m.MatchID] = m
	}

	// Separate into windows
	var w1, w2, w3 []db.MatchedTransaction
	for _, m := range matches {
		switch m.Window {
		case "W1":
			w1 = append(w1, m)
		case "W2":
			w2 = append(w2, m)
		case "W3":
			w3 = append(w3, m)
		}
	}

	// Sort per window rules
	sort.Slice(w1, func(i, j int) bool {
		return w1[i].NormalisedAmount > w1[j].NormalisedAmount
	})
	sort.Slice(w2, func(i, j int) bool {
		return w2[i].TimestampCBS.Before(w2[j].TimestampCBS)
	})
	sort.Slice(w3, func(i, j int) bool {
		return w3[i].SenderID < w3[j].SenderID
	})

	var logs []db.SettlementLog
	statusMap := make(map[string]string)
	balanceSnapshots := make(map[string]map[string]float64)

	// Mark circular ICN refs (from DAG) into circular match IDs
	circularMatchIDs := make(map[string]bool)
	for icnRef := range dag.CircularSet {
		if mid, ok := icnToMatchID[icnRef]; ok {
			circularMatchIDs[mid] = true
		}
	}

	// Also handle unmatched ICN with circular deps -> log them
	// (they won't be in matches, so we create log entries for them separately below)

	processWindow := func(window string, txns []db.MatchedTransaction) {
		var ready, deferred []db.MatchedTransaction

		// First pass: classify
		for _, tx := range txns {
			// Circular check
			if circularMatchIDs[tx.MatchID] {
				statusMap[tx.MatchID] = "CIRCULAR_DEPENDENCY"
				logs = append(logs, db.SettlementLog{
					MatchID: tx.MatchID, Window: window, ProcessingOrder: 0,
					NormalisedAmount: tx.NormalisedAmount,
					SenderID: tx.SenderID, ReceiverID: tx.ReceiverID,
					DependsOnMatchID: tx.DependsOnMatchID, Status: "CIRCULAR_DEPENDENCY",
				})
				continue
			}

			// Dependency check
			if tx.DependsOnMatchID != "" {
				depStatus, exists := statusMap[tx.DependsOnMatchID]
				if !exists {
					// Parent not yet processed in this or earlier window
					// Check if parent is in a DIFFERENT window (means cross-window dep)
					depMatch, depExists := matchByID[tx.DependsOnMatchID]
					if depExists && depMatch.Window != window {
						// Parent is in a different window that hasn't run yet -> FAILED_DEPENDENCY
						statusMap[tx.MatchID] = "FAILED_DEPENDENCY"
						logs = append(logs, db.SettlementLog{
							MatchID: tx.MatchID, Window: window, ProcessingOrder: 0,
							NormalisedAmount: tx.NormalisedAmount,
							SenderID: tx.SenderID, ReceiverID: tx.ReceiverID,
							DependsOnMatchID: tx.DependsOnMatchID, Status: "FAILED_DEPENDENCY",
						})
						continue
					}
					// Same window, parent not processed yet -> defer
					deferred = append(deferred, tx)
					continue
				}
				if depStatus != "SETTLED" {
					statusMap[tx.MatchID] = "FAILED_DEPENDENCY"
					logs = append(logs, db.SettlementLog{
						MatchID: tx.MatchID, Window: window, ProcessingOrder: 0,
						NormalisedAmount: tx.NormalisedAmount,
						SenderID: tx.SenderID, ReceiverID: tx.ReceiverID,
						DependsOnMatchID: tx.DependsOnMatchID, Status: "FAILED_DEPENDENCY",
					})
					continue
				}
			}
			ready = append(ready, tx)
		}

		// Execute ready transactions
		order := 1
		for _, tx := range ready {
			settle(&tx, window, order, balances, statusMap, &logs)
			order++
		}

		// Retry deferred (once, at end of window)
		for _, tx := range deferred {
			depStatus := statusMap[tx.DependsOnMatchID]
			if depStatus == "SETTLED" {
				settle(&tx, window, order, balances, statusMap, &logs)
			} else {
				statusMap[tx.MatchID] = "FAILED_DEPENDENCY"
				logs = append(logs, db.SettlementLog{
					MatchID: tx.MatchID, Window: window, ProcessingOrder: order,
					NormalisedAmount: tx.NormalisedAmount,
					SenderID: tx.SenderID, ReceiverID: tx.ReceiverID,
					DependsOnMatchID: tx.DependsOnMatchID, Status: "FAILED_DEPENDENCY",
				})
			}
			order++
		}

		// Snapshot balances after this window
		snap := make(map[string]float64)
		for k, v := range balances {
			snap[k] = v
		}
		balanceSnapshots[window] = snap
	}

	processWindow("W1", w1)
	processWindow("W2", w2)
	processWindow("W3", w3)

	// --- RETRY PHASE ---
	// Fetch directly from our log outputs.
	var retries []db.MatchedTransaction
	for _, l := range logs {
		if l.Status == "FAILED_SETTLEMENT" && l.Window != "RETRY" {
			tx, exists := matchByID[l.MatchID]
			if exists {
				retries = append(retries, tx)
			}
		}
	}

	order := 1
	for _, tx := range retries {
		settle(&tx, "RETRY", order, balances, statusMap, &logs)
		order++
	}

	snap := make(map[string]float64)
	for k, v := range balances {
		snap[k] = v
	}
	balanceSnapshots["RETRY"] = snap
	// -------------------

	// Append circular-only ICN refs that were never matched (no match_id)
	for icnRef := range dag.CircularSet {
		if _, matched := icnToMatchID[icnRef]; !matched {
			node := dag.Nodes[icnRef]
			logs = append(logs, db.SettlementLog{
				MatchID: icnRef, Window: "N/A", ProcessingOrder: 0,
				NormalisedAmount: node.ICN.Amount,
				SenderID: node.ICN.SenderID, ReceiverID: node.ICN.ReceiverID,
				DependsOnMatchID: node.ParentRef, Status: "CIRCULAR_DEPENDENCY",
			})
		}
	}

	return logs, balanceSnapshots
}

func settle(tx *db.MatchedTransaction, window string, order int, balances map[string]float64, statusMap map[string]string, logs *[]db.SettlementLog) {
	if balances[tx.SenderID] >= tx.NormalisedAmount {
		balances[tx.SenderID] -= tx.NormalisedAmount
		balances[tx.ReceiverID] += tx.NormalisedAmount
		statusMap[tx.MatchID] = "SETTLED"
		*logs = append(*logs, db.SettlementLog{
			MatchID: tx.MatchID, Window: window, ProcessingOrder: order,
			NormalisedAmount: tx.NormalisedAmount,
			SenderID: tx.SenderID, ReceiverID: tx.ReceiverID,
			DependsOnMatchID: tx.DependsOnMatchID, Status: "SETTLED",
		})
	} else {
		statusMap[tx.MatchID] = "FAILED_SETTLEMENT"
		*logs = append(*logs, db.SettlementLog{
			MatchID: tx.MatchID, Window: window, ProcessingOrder: order,
			NormalisedAmount: tx.NormalisedAmount,
			SenderID: tx.SenderID, ReceiverID: tx.ReceiverID,
			DependsOnMatchID: tx.DependsOnMatchID, Status: "FAILED_SETTLEMENT",
		})
	}
}

// --- CSV Exporters ---

func ExportMatches(matches []db.MatchedTransaction, filepath string) error {
	file, err := os.Create(filepath)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	writer.Write([]string{
		"match_id", "cbs_ref", "pgw_ref", "icn_ref", "sender_id",
		"receiver_id", "normalised_amount", "timestamp_cbs",
		"timestamp_pgw", "timestamp_icn", "max_timestamp_delta_seconds", "depends_on_icn_ref",
	})

	for _, m := range matches {
		writer.Write([]string{
			m.MatchID, m.CBSRef, m.PGWRef, m.ICNRef, m.SenderID, m.ReceiverID,
			fmt.Sprintf("%.2f", m.NormalisedAmount),
			m.TimestampCBS.Format(time.RFC3339),
			m.TimestampPGW.Format(time.RFC3339),
			m.TimestampICN.Format(time.RFC3339),
			fmt.Sprintf("%.0f", math.Round(m.MaxTimestampDeltaSecs)),
			m.DependsOnICNRef,
		})
	}
	return nil
}

func ExportSettlementLog(logs []db.SettlementLog, filepath string) error {
	file, err := os.Create(filepath)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	writer.Write([]string{
		"match_id", "window", "processing_order", "normalised_amount",
		"sender_id", "receiver_id", "depends_on_match_id", "status",
	})
	for _, l := range logs {
		writer.Write([]string{
			l.MatchID, l.Window, fmt.Sprintf("%d", l.ProcessingOrder),
			fmt.Sprintf("%.2f", l.NormalisedAmount), l.SenderID, l.ReceiverID,
			l.DependsOnMatchID, l.Status,
		})
	}
	return nil
}

func ExportBalances(rawBalances []db.InitialBalance, finalBalances map[string]float64, filepath string) error {
	file, err := os.Create(filepath)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	writer.Write([]string{"user_id", "bank_id", "balance"})
	for _, b := range rawBalances {
		writer.Write([]string{
			b.UserID, b.BankID, fmt.Sprintf("%.2f", finalBalances[b.UserID]),
		})
	}
	return nil
}
