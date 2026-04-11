package engine

import (
	"fmt"
	"math"
	"paysync/internal/db"
)

// DAGNode represents one ICN transaction inside the dependency graph.
type DAGNode struct {
	ICN       db.ICNFeed
	ParentRef string // icn_ref this depends on (empty = root)
	Children  []string // icn_refs that depend on this node
	Status    string // "VALID", "CIRCULAR"
}

// DAGResult is the output of BuildDAG.
type DAGResult struct {
	Nodes       map[string]*DAGNode          // icn_ref -> node
	TopoOrder   []string                     // topologically sorted icn_refs (valid ones)
	CircularSet map[string]bool              // icn_refs caught in cycles
}

// BuildDAG constructs a dependency graph from ICN feeds,
// detects circular dependencies, and returns a topological execution order.
func BuildDAG(icnFeeds []db.ICNFeed) *DAGResult {
	nodes := make(map[string]*DAGNode)

	// Step 1: Build adjacency (parent -> children)
	for _, icn := range icnFeeds {
		parentRef := ""
		if icn.DependsOn.Valid {
			parentRef = icn.DependsOn.String
		}
		nodes[icn.ICNRef] = &DAGNode{
			ICN:       icn,
			ParentRef: parentRef,
			Status:    "VALID",
		}
	}

	// Wire children pointers
	for ref, node := range nodes {
		if node.ParentRef != "" {
			if parent, ok := nodes[node.ParentRef]; ok {
				parent.Children = append(parent.Children, ref)
			}
		}
	}

	// Step 2: Detect circular dependencies using DFS coloring
	// WHITE=0 (unvisited), GRAY=1 (in-stack), BLACK=2 (done)
	color := make(map[string]int)
	circularSet := make(map[string]bool)

	var dfs func(ref string) bool
	dfs = func(ref string) bool {
		color[ref] = 1 // GRAY
		node, exists := nodes[ref]
		if !exists {
			color[ref] = 2
			return false
		}
		// Walk UP the dependency chain (follow ParentRef)
		if node.ParentRef != "" {
			parentColor, visited := color[node.ParentRef]
			if visited && parentColor == 1 {
				// Back edge — cycle detected!
				// Walk up from here marking everything in the cycle
				cur := node.ParentRef
				circularSet[ref] = true
				for cur != ref {
					circularSet[cur] = true
					if p, ok := nodes[cur]; ok && p.ParentRef != "" {
						cur = p.ParentRef
					} else {
						break
					}
				}
				return true
			}
			if !visited {
				dfs(node.ParentRef)
			}
		}
		color[ref] = 2 // BLACK
		return false
	}

	for ref := range nodes {
		if color[ref] == 0 {
			dfs(ref)
		}
	}

	// Mark circular nodes
	for ref := range circularSet {
		if n, ok := nodes[ref]; ok {
			n.Status = "CIRCULAR"
		}
	}

	// Step 3: Topological sort (Kahn's algorithm on valid nodes only)
	inDegree := make(map[string]int)
	for ref, node := range nodes {
		if circularSet[ref] {
			continue
		}
		if _, ok := inDegree[ref]; !ok {
			inDegree[ref] = 0
		}
		if node.ParentRef != "" && !circularSet[node.ParentRef] {
			if _, ok := nodes[node.ParentRef]; ok {
				inDegree[ref]++
			}
		}
	}

	var queue []string
	for ref, deg := range inDegree {
		if deg == 0 {
			queue = append(queue, ref)
		}
	}

	var topoOrder []string
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		topoOrder = append(topoOrder, curr)

		if node, ok := nodes[curr]; ok {
			for _, child := range node.Children {
				if circularSet[child] {
					continue
				}
				inDegree[child]--
				if inDegree[child] == 0 {
					queue = append(queue, child)
				}
			}
		}
	}

	return &DAGResult{
		Nodes:       nodes,
		TopoOrder:   topoOrder,
		CircularSet: circularSet,
	}
}

// MatchTransactions takes the DAG result plus CBS and PGW feeds,
// and performs 3-way matching in DAG topological order.
// Only ICN nodes whose parent is already matched (or has no parent) are eligible.
func MatchTransactions(dag *DAGResult, cbsFeeds []db.CBSFeed, pgwFeeds []db.PGWFeed) []db.MatchedTransaction {
	// Index CBS and PGW by (sender_id, receiver_id) for fast lookups
	type feedKey struct {
		SenderID   string
		ReceiverID string
	}

	cbsIndex := make(map[feedKey][]db.CBSFeed)
	for _, c := range cbsFeeds {
		k := feedKey{c.SenderID, c.ReceiverID}
		cbsIndex[k] = append(cbsIndex[k], c)
	}

	pgwIndex := make(map[feedKey][]db.PGWFeed)
	for _, p := range pgwFeeds {
		k := feedKey{p.SenderID, p.ReceiverID}
		pgwIndex[k] = append(pgwIndex[k], p)
	}

	matchedICNRefs := make(map[string]bool)    // track which icn_refs got matched
	icnRefToMatchID := make(map[string]string) // icn_ref -> match_id
	usedCBS := make(map[string]bool)           // prevent double-using a CBS row
	usedPGW := make(map[string]bool)           // prevent double-using a PGW row

	var matches []db.MatchedTransaction
	matchCounter := 0

	// Process ICN in topological order
	for _, icnRef := range dag.TopoOrder {
		node := dag.Nodes[icnRef]
		icn := node.ICN

		// If this ICN has a parent, the parent must have been matched already
		if node.ParentRef != "" {
			if !matchedICNRefs[node.ParentRef] {
				// Parent was not matched -> skip this node (will become FAILED_DEPENDENCY)
				continue
			}
		}

		// Try to find matching CBS and PGW
		k := feedKey{icn.SenderID, icn.ReceiverID}

		bestCBS := (*db.CBSFeed)(nil)
		bestPGW := (*db.PGWFeed)(nil)
		var bestDelta float64 = math.MaxFloat64

		for ci := range cbsIndex[k] {
			c := &cbsIndex[k][ci]
			if usedCBS[c.CBSRef] {
				continue
			}
			// Check sender_bank_id and receiver_bank_id match
			if c.SenderBankID != icn.SenderBankID || c.ReceiverBankID != icn.ReceiverBankID {
				continue
			}

			for pi := range pgwIndex[k] {
				p := &pgwIndex[k][pi]
				if usedPGW[p.PGWRef] {
					continue
				}
				if p.SenderBankID != icn.SenderBankID || p.ReceiverBankID != icn.ReceiverBankID {
					continue
				}

				// Condition 1: max amount diff <= 0.50
				maxAmt := math.Max(math.Max(icn.Amount, c.Amount), p.Amount)
				minAmt := math.Min(math.Min(icn.Amount, c.Amount), p.Amount)
				if maxAmt-minAmt > 0.50 {
					continue
				}

				// Condition 2: max timestamp diff <= 300 seconds
				d1 := math.Abs(icn.Timestamp.Sub(c.Timestamp).Seconds())
				d2 := math.Abs(icn.Timestamp.Sub(p.Timestamp).Seconds())
				d3 := math.Abs(c.Timestamp.Sub(p.Timestamp).Seconds())
				maxDelta := math.Max(math.Max(d1, d2), d3)
				if maxDelta > 300 {
					continue
				}

				// Pick the tightest match (smallest timestamp delta)
				if maxDelta < bestDelta {
					bestDelta = maxDelta
					bestCBS = c
					bestPGW = p
				}
			}
		}

		if bestCBS == nil || bestPGW == nil {
			continue // no valid 3-way match for this ICN
		}

		// Mark as used
		usedCBS[bestCBS.CBSRef] = true
		usedPGW[bestPGW.PGWRef] = true
		matchedICNRefs[icnRef] = true

		matchCounter++
		matchID := fmt.Sprintf("MATCH-%05d", matchCounter)
		icnRefToMatchID[icnRef] = matchID

		normAmt := (icn.Amount + bestCBS.Amount + bestPGW.Amount) / 3.0

		// Compute max timestamp delta
		d1 := math.Abs(icn.Timestamp.Sub(bestCBS.Timestamp).Seconds())
		d2 := math.Abs(icn.Timestamp.Sub(bestPGW.Timestamp).Seconds())
		d3 := math.Abs(bestCBS.Timestamp.Sub(bestPGW.Timestamp).Seconds())
		maxDelta := math.Max(math.Max(d1, d2), d3)

		depICN := ""
		depMatchID := ""
		if node.ParentRef != "" {
			depICN = node.ParentRef
			depMatchID = icnRefToMatchID[node.ParentRef]
		}

		// Assign window
		window := "W3"
		if normAmt >= 100000 {
			window = "W1"
		} else if normAmt >= 10000 {
			window = "W2"
		}

		matches = append(matches, db.MatchedTransaction{
			MatchID:               matchID,
			CBSRef:                bestCBS.CBSRef,
			PGWRef:                bestPGW.PGWRef,
			ICNRef:                icnRef,
			SenderID:              icn.SenderID,
			SenderBankID:          icn.SenderBankID,
			ReceiverID:            icn.ReceiverID,
			ReceiverBankID:        icn.ReceiverBankID,
			NormalisedAmount:      math.Round(normAmt*100) / 100,
			TimestampCBS:          bestCBS.Timestamp,
			TimestampPGW:          bestPGW.Timestamp,
			TimestampICN:          icn.Timestamp,
			MaxTimestampDeltaSecs: maxDelta,
			DependsOnICNRef:       depICN,
			DependsOnMatchID:      depMatchID,
			Window:                window,
		})
	}

	return matches
}
