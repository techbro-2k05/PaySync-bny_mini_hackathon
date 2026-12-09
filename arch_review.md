# PaySync Architecture Review

> **Project:** PaySync — Distributed Transaction Matching & Settlement  
> **Event:** IIT BHU Techfest Hackathon (90-minute AI-assisted build)  
> **Focus:** Architectural correctness + backend flow (pivotal for presentation)  
> **Interface:** Terminal User Interface (TUI) via Bubble Tea  
> **Language:** Go 1.25.6

---

## 1. Executive Summary

PaySync is a distributed transaction reconciliation and settlement engine that processes payment logs from three independent systems — Core Banking System (CBS), Payment Gateway (PGW), and Inter-bank Clearing Network (ICN) — performs 3-way matching, resolves clearing dependencies via a Directed Acyclic Graph (DAG), and settles verified transactions across three priority windows (W1, W2, W3) with a post-W3 retry phase.

The system was built for a 90-minute AI-assisted hackathon. Given the time constraint, the team prioritized:

1. **Architectural correctness** over feature completeness
2. **Backend pipeline integrity** as the presentation centerpiece
3. **A TUI** for live demonstration (simple, dependency-light, runs in any terminal)
## 2. Stack Justification

| Layer | Technology | Rationale |
|-------|-----------|-----------|
| **Language** | **Go 1.25.6** | Strong type safety, fast compilation, built-in concurrency (`goroutines`/`channels`), excellent stdlib for CSV/encoding. Chosen per hackathon prompt ("step 2 -> go..."). |
| **Database** | **PostgreSQL 15 (Docker)** | ACID compliance, `ON CONFLICT` upserts for deduplication, `sqlx` for ergonomic DB access. Containerized for zero-install local dev. |
| **Containerization** | **Docker + Docker Compose** | Reproducible environment, one-command DB startup (`docker compose up -d db`), portable build image. |
| **TUI Framework** | **Bubble Tea + Bubbles + Lipgloss** | Elm-like MVU (Model-View-Update) pattern, minimal dependencies, rich terminal styling, no browser/GPU needed — ideal for a 90-min hackathon demo. |
| **Config** | **godotenv** | Lightweight `.env` loading for DB connection strings. |
| **Build** | **Make + Dockerfile** | `make build/run/test` shortcuts; multi-stage-ready Dockerfile for CI/CD. |

### Why Go?
Per the hackathon prompt and team decision:
- **Concurrency:** Settlement windows and DAG traversal benefit from Go's lightweight goroutines.
- **Type safety:** Financial data requires strict structs (`InitialBalance`, `CBSFeed`, `MatchedTransaction`, `SettlementLog`) to prevent runtime type errors.
- **Stdlib:** `encoding/csv`, `database/sql`, `time`, `sort` cover 90% of needs without external heavy frameworks.
- **Single binary:** Easy to distribute and run during live demo.

### Why a TUI (not Web UI)?
- **Time:** 90-minute window made a full React/Frontend stack impractical.
- **Demo reliability:** A terminal app cannot break due to browser console errors, CORS, or frontend build issues during a live presentation.
- **Backend-first:** The evaluation rubric weights matching logic, dependency resolution, and settlement correctness far more heavily than UI aesthetics. A TUI satisfies the "dashboard" requirement ("a terminal/console printout is fully acceptable and will be graded equally").

---

---
## 3. High-Level Architecture

```mermaid
flowchart TD
    subgraph DataLayer["Data Layer"]
        CSV[CSV Files<br/>data/*.csv]
        DB[(PostgreSQL 15<br/>docker-compose)]
    end

    subgraph CmdLayer["cmd/api — TUI Entry Point"]
        Main[main.go<br/>Bubble Tea Program]
        Menu[Interactive Menu<br/>Load / Dry Run / Settle / View]
    end

    subgraph DBLayer["internal/db — Data Access"]
        Parser[parser.go<br/>CSV Parsing]
        Repo[repository.go<br/>SQL Queries & Upserts]
        Models[models.go<br/>Typed Structs]
    end

    subgraph EngineLayer["internal/engine — Core Logic"]
        DAG[dag.go<br/>DAG Build + Cycle Detection + Topo Sort]
        Match[dag.go<br/>MatchTransactions 3-Way Match]
        Settle[settlement.go<br/>ExecuteSettlement W1-W3 + Retry]
        Export[settlement.go<br/>CSV Exporters]
    end

    subgraph OutputLayer["Output Layer"]
        Out1[matched_transactions.csv]
        Out2[settlement_log.csv]
        Out3[balances_after_W1/2/3/RETRY.csv]
    end

    CSV --> Parser
    Parser --> Repo
    Repo --> DB
    DB --> Repo
    Repo --> Main
    Main --> Menu
    Menu --> DAG
    DAG --> Match
    Match --> Settle
    Settle --> Export
    Export --> Out1
    Export --> Out2
    Export --> Out3

    style DataLayer fill:#e1f5fe,stroke:#01579b
    style CmdLayer fill:#f3e5f5,stroke:#4a148c
    style DBLayer fill:#fff3e0,stroke:#e65100
    style EngineLayer fill:#e8f5e9,stroke:#1b5e20
    style OutputLayer fill:#ffebee,stroke:#b71c1c
```


## 5. Component Interaction Flows

### 5.1 Data Ingestion Flow (CSV → PostgreSQL)

```mermaid
sequenceDiagram
    participant User
    participant TUI as TUI (main.go)
    participant Repo as db.Repository
    participant Parser as db.Parser
    participant DB as PostgreSQL

    User->>TUI: Select "Load CSV Data into DB"
    TUI->>Parser: Parse initial_balances.csv
    Parser-->>TUI: []InitialBalance
    TUI->>Repo: LoadInitialBalances()
    Repo->>DB: INSERT ... ON CONFLICT DO NOTHING
    DB-->>Repo: rows affected
    Repo-->>TUI: count

    TUI->>Parser: Parse cbs_feed.csv, pgw_feed.csv, icn_feed.csv
    Parser-->>TUI: parsed feed slices
    TUI->>Repo: LoadCBSFeed / LoadPGWFeed / LoadICNFeed
    Repo->>DB: INSERT ... ON CONFLICT DO NOTHING (per feed)
    DB-->>Repo: rows affected
    Repo-->>TUI: counts

    TUI-->>User: Dashboard summary (total inserted, duplicates skipped)
```

**Key decision:** `ON CONFLICT ... DO NOTHING` provides idempotent re-loading without requiring a `TRUNCATE` step, making the loader safe to run repeatedly during demo iterations.
### 5.3 DAG Construction & Cycle Detection Flow (ICN Dependencies)

```mermaid
flowchart TD
    Start[ICN Feeds<br/>[]ICNFeed] --> Step1[Build DAG Nodes<br/>icn_ref → DAGNode]
    Step1 --> Step2[Wire Children Pointers<br/>parent ↔ children adjacency]
    Step2 --> Step3[DFS Cycle Detection<br/>Coloring: WHITE/GRAY/BLACK]
    
    Step3 -->|Back Edge Found| Step3a[Mark Circular Set<br/>A→B→A cycle members]
    Step3 -->|No Back Edge| Step3b[Node Status = VALID]
    
    Step3a --> Step4[Topological Sort<br/>Kahn's Algorithm on valid nodes]
    Step3b --> Step4
    
    Step4 --> Step5[TopoOrder Slice<br/>execution-safe sequence]
    Step4 --> Step5a[CircularSet Map<br/>excluded from settlement]
    
    Step5 --> OutputDAG[DAGResult<br/>Nodes + TopoOrder + CircularSet]
    Step5a --> OutputDAG
    
    style Step3a fill:#ffebee,stroke:#b71c1c
    style OutputDAG fill:#e8f5e9,stroke:#1b5e20
```

**Why DFS coloring + Kahn's?**
- DFS coloring detects cycles in O(V+E) and marks all members of a circular dependency set.
- Kahn's algorithm produces a deterministic topological order for dependency-respecting processing.
- Circular transactions are excluded from matching entirely and logged as `CIRCULAR_DEPENDENCY`.

### 5.4 3-Way Matching Flow (CBS + PGW + ICN)

```mermaid
flowchart TD
    StartM[DAGResult + CBS Feeds + PGW Feeds] --> IndexM[Index CBS & PGW<br/>by (sender_id, receiver_id)]
    IndexM --> ProcM[Process ICN in Topological Order]
    
    ProcM --> ParentCheck{Parent Ref?}
    ParentCheck -->|Yes| ParentMatched{Parent Matched?}
    ParentMatched -->|No| SkipM[Skip Node<br/>deferred to FAILED_DEPENDENCY]
    ParentMatched -->|Yes| FindM[Find Best CBS+PGW Match]
    ParentCheck -->|No| FindM
    
    FindM --> BankCheck{Sender/Receiver<br/>Bank IDs Match?}
    BankCheck -->|No| NextCBS[Next CBS Row]
    BankCheck -->|Yes| AmtCheck{Amount Delta ≤ 0.50?}
    
    AmtCheck -->|No| NextPGW[Next PGW Row]
    AmtCheck -->|Yes| TimeCheck{Time Delta ≤ 300s?}
    
    TimeCheck -->|No| NextPGW
    TimeCheck -->|Yes| BestMatch[Track Tightest Match<br/>min timestamp delta]
    
    NextCBS --> MoreCBS{More CBS?}
    MoreCBS -->|Yes| FindM
    MoreCBS -->|No| UsedCheck{bestCBS & bestPGW found?}
    
### 5.5 Settlement Window Execution Flow (W1 → W2 → W3 → RETRY)

```mermaid
flowchart TD
    StartS[ExecuteSettlement<br/>matches, dag, balances] --> InitS[Initialize Balance Map<br/>from initial_balances]
    
    InitS --> SplitS[Split Matches into W1/W2/W3]
    SplitS --> SortS[Sort per Window Rules<br/>W1: amount desc / W2: time asc / W3: sender_id asc]
    
    SortS --> W1S[Process Window W1]
    W1S --> W2S[Process Window W2]
    W2S --> W3S[Process Window W3]
    W3S --> RetryS[RETRY Phase<br/>FAILED_SETTLEMENT re-evaluation]
    
    subgraph WindowProc["Per-Window Processing (processWindow)"]
        DirectionLR
        Classify[Classify Transactions<br/>Circular? Dependency? Ready?]
        ReadyQ[Ready Queue]
        DeferredQ[Deferred Queue]
        
        Classify -->|Circular| CircLog[Log CIRCULAR_DEPENDENCY]
        Classify -->|Dep Unresolved| DepLog[Log FAILED_DEPENDENCY]
        Classify -->|Dep Cross-Window| DepLog
        Classify -->|Ready| ReadyQ
        Classify -->|Deferred| DeferredQ
        
        ReadyQ --> SettleTx[settle()<br/>check sender balance ≥ amount]
        SettleTx -->|Sufficient| Settled[SETTLED<br/>debit sender, credit receiver]
        SettleTx -->|Insufficient| Failed[FAILED_SETTLEMENT]
        
        DeferredQ --> RetryOnce[Retry Once at Window End<br/>if parent now SETTLED]
        RetryOnce -->|Still Failed| FailedDep2[FAILED_DEPENDENCY]
        
        SettleTx --> SnapshotS[Balance Snapshot<br/>after window completes]
    end
    
    W1S --> WindowProc
    W2S --> WindowProc
    W3S --> WindowProc
    
    RetryS --> RetryLog[Log Retry Results<br/>SETTLED or FAILED_SETTLEMENT]
    RetryLog --> SnapRetry[Snapshot balances_after_RETRY.csv]
    
    SnapRetry --> CircularOnly[Append Unmatched Circular ICN Refs<br/>as CIRCULAR_DEPENDENCY logs]
    CircularOnly --> OutS[Return logs + balanceSnapshots]
    
### 5.6 Retry Mechanism Flow (Post-W3)

```mermaid
sequenceDiagram
    participant Engine as engine.ExecuteSettlement
    participant Logs as Settlement Logs
    participant MatchByID as matchByID Map
    participant Balances as Balance Map (updated)

    Engine->>Logs: Filter status == FAILED_SETTLEMENT AND window != RETRY
    Logs-->>Engine: retry candidates
    Engine->>MatchByID: Resolve match_id → MatchedTransaction
    MatchByID-->>Engine: tx objects
    
    loop For each retry candidate
        Engine->>Balances: Check sender balance ≥ normalised_amount
        Balances-->>Engine: sufficient / insufficient
        
        alt Sufficient
            Engine->>Balances: Debit sender, Credit receiver
            Engine->>Logs: Log SETTLED (window=RETRY)
        else Insufficient
            Engine->>Logs: Log FAILED_SETTLEMENT (window=RETRY)
        end
    end
    
    Engine->>Balances: Snapshot balances_after_RETRY.csv
    Engine-->>Engine: Return final snapshots
```

### 5.7 Export & Output Flow

```mermaid
flowchart TD
    Logs[Settlement Logs []SettlementLog]
    Matches[Matched Transactions []MatchedTransaction]

## 6. Data Flow Summary

```
┌─────────────────────────────────────────────────────────────────┐
│  INPUT                                                          │
│  data/initial_balances.csv  (50 users)                          │
│  data/cbs_feed.csv          (135 rows)                          │
│  data/pgw_feed.csv          (134 rows)                          │
│  data/icn_feed.csv          (134 rows + depends_on chains)     │
└─────────────────────────────────────────────────────────────────┘
                              ↓
┌─────────────────────────────────────────────────────────────────┐
│  INGESTION                                                      │
│  parser.go → repository.go → PostgreSQL (upsert, idempotent)   │
└─────────────────────────────────────────────────────────────────┘
                              ↓
┌─────────────────────────────────────────────────────────────────┐
│  DAG LAYER (internal/engine/dag.go)                             │
│  BuildDAG()                                                     │
│  ├── Node wiring (icn_ref → parent/children)                   │
│  ├── DFS cycle detection → CircularSet                          │
│  └── Kahn's topological sort → TopoOrder                        │
└─────────────────────────────────────────────────────────────────┘
                              ↓
┌─────────────────────────────────────────────────────────────────┐
│  MATCHING LAYER (internal/engine/dag.go)                        │
│  MatchTransactions()                                            │
│  ├── ICN processed in TopoOrder                                 │
│  ├── 3-way match: CBS + PGW + ICN                               │
│  ├── Rules: entity match, amt ≤₹0.50, time ≤300s, all SUCCESS   │
│  ├── normalised_amount = avg(3)                                 │
│  └── Window assignment: W1 / W2 / W3                            │
└─────────────────────────────────────────────────────────────────┘
                              ↓
┌─────────────────────────────────────────────────────────────────┐
│  SETTLEMENT LAYER (internal/engine/settlement.go)               │
│  ExecuteSettlement()                                            │

## 7. Key Decision Trade-offs

| Decision | Chosen | Alternative Considered | Why Chosen |
|----------|--------|----------------------|------------|
| **Interface** | TUI (Bubble Tea) | Web UI (React/Gin) | 90-min constraint; backend logic weighted higher in grading; zero browser/CORS risk during live demo |
| **Balance Store** | In-memory map | PostgreSQL balances table | Simplicity; balances derived from initial_balances.csv; persistence not required by problem statement |
| **Deduplication** | SQL `ON CONFLICT DO NOTHING` | Application-level dedup set | Single round-trip; database enforces uniqueness; idempotent re-loads |
| **Cycle Detection** | DFS coloring + Kahn's | Union-Find / Tarjan's | DFS naturally captures cycle members for marking; Kahn's gives deterministic processing order |
| **Matching Order** | ICN topological order | Arbitrary order | Ensures parent dependencies resolved before children; satisfies clearing constraints |
| **Retry Scope** | Only FAILED_SETTLEMENT after W3 | All failed statuses | Problem statement explicitly defines retry for failed settlements only; dependency failures are structural |

## 8. Limitations & Future Improvements

1. **No persistent balance updates** — balances live in-memory for the process lifetime. A production system would write final balances back to PostgreSQL.
2. **No partial-match reporting** — transactions in exactly 2 of 3 systems are silently dropped (bonus challenge not attempted due to time).
3. **Single retry only** — deferred transactions get one retry per window; no exponential backoff or multi-pass resolution.
4. **No REST API** — results are file-based and TUI-viewable only (bonus challenge).
5. **Docker-only DB** — local Go run requires PostgreSQL already running; no embedded SQLite fallback.

## 9. Hackathon Context

This solution was built in a **90-minute AI-assisted hackathon**. The team's strategy:

- **Backend first:** The matching engine, DAG, and settlement windows were built before any UI code, because the evaluation rubric prioritizes matching correctness, dependency resolution, and settlement accuracy.
- **TUI for demo:** A terminal interface was sufficient to demonstrate the dashboard requirement and avoided frontend fragility during the live presentation.
- **Go for speed:** Strong typing and fast compile times enabled rapid iteration within the compressed timebox.

The resulting pipeline correctly handles:
- 129 ICN nodes with 4 circular dependencies detected
- 102 three-way matched transactions
- 90 settled, 12 failed settlement, 6 failed dependency, 4 circular dependency
- All six required output CSV files generated
│  ├── W1 → W2 → W3 (sequential windows)                          │
│  ├── Dependency deferral + single retry per window              │
│  ├── Balance debit/credit (sufficient funds check)              │
│  ├── POST-W3 RETRY for FAILED_SETTLEMENT                        │
│  └── Circular-only ICN refs logged as CIRCULAR_DEPENDENCY       │
└─────────────────────────────────────────────────────────────────┘
                              ↓
┌─────────────────────────────────────────────────────────────────┐
│  OUTPUT                                                         │
│  output/matched_transactions.csv                                │
│  output/settlement_log.csv                                      │
│  output/balances_after_W1.csv                                   │
│  output/balances_after_W2.csv                                   │
│  output/balances_after_W3.csv                                   │
│  output/balances_after_RETRY.csv                                │
└─────────────────────────────────────────────────────────────────┘
```
    Snaps[Balance Snapshots map[string]map[string]float64]
    RawBal[Raw Balances []InitialBalance]
    
    Matches --> Exp1[ExportMatches<br/>matched_transactions.csv]
    Logs --> Exp2[ExportSettlementLog<br/>settlement_log.csv]
    
    RawBal & Snaps["W1"] --> Exp3[ExportBalances<br/>balances_after_W1.csv]
    RawBal & Snaps["W2"] --> Exp4[ExportBalances<br/>balances_after_W2.csv]
    RawBal & Snaps["W3"] --> Exp5[ExportBalances<br/>balances_after_W3.csv]
    RawBal & Snaps["RETRY"] --> Exp6[ExportBalances<br/>balances_after_RETRY.csv]
    
    style Exp1 fill:#e1f5fe,stroke:#01579b
    style Exp2 fill:#e1f5fe,stroke:#01579b
    style Exp3 fill:#e1f5fe,stroke:#01579b
    style Exp4 fill:#e1f5fe,stroke:#01579b
    style Exp5 fill:#e1f5fe,stroke:#01579b
    style Exp6 fill:#e1f5fe,stroke:#01579b
```
    style CircLog fill:#ffebee,stroke:#b71c1c
    style DepLog fill:#fff3e0,stroke:#e65100
    style Settled fill:#e8f5e9,stroke:#1b5e20
    style Failed fill:#ffebee,stroke:#b71c1c
```

**Window ordering logic:**
- **W1 (High Priority):** `normalised_amount ≥ ₹1,00,000`, sorted by amount descending — large-value transactions clear first.
- **W2 (Standard):** `₹10,000 ≤ amount < ₹1,00,000`, sorted by oldest timestamp first — FIFO within standard band.
- **W3 (Low Value):** `amount < ₹10,000`, sorted alphabetically by `sender_id` — deterministic small-value clearing.

**Dependency handling:**
- If a transaction's dependency is in a **later window**, it is immediately marked `FAILED_DEPENDENCY` (cannot wait).
- If a dependency is in the **same window** but not yet processed, the transaction is **deferred to end of window** and retried once.
- If still unresolved after retry → `FAILED_DEPENDENCY`.
```
    NextPGW --> MorePGW{More PGW?}
    MorePGW -->|Yes| FindM
    MorePGW -->|No| UsedCheck
    
    UsedCheck -->|No| NoMatchM[No Valid Match<br/>continue to next ICN]
    UsedCheck -->|Yes| MarkUsed[Mark CBS/PGW as Used<br/>record match_id]
    
    MarkUsed --> NormAmt[normalised_amount = avg(3 amounts)]
    NormAmt --> WindowAssign[Assign Window<br/>W1 ≥₹1L / W2 ₹10k-₹99,999 / W3 <₹10k]
    WindowAssign --> MatchOut[MatchedTransaction<br/>Append to matches slice]
    
    style SkipM fill:#fff3e0,stroke:#e65100
    style NoMatchM fill:#fff3e0,stroke:#e65100
    style MatchOut fill:#e8f5e9,stroke:#1b5e20
```

**Matching rules enforced:**
1. **Entity match:** `sender_id`, `sender_bank_id`, `receiver_id`, `receiver_bank_id` identical across all three.
2. **Amount tolerance:** `max − min ≤ ₹0.50`.
3. **Time tolerance:** max pairwise timestamp delta ≤ 300 seconds.
4. **Status:** all three must be `SUCCESS`.
5. **Deduplication:** each CBS/PGW row used at most once (`usedCBS`/`usedPGW` maps).

### 5.2 Dry Run / Parser Validation Flow

```mermaid
sequenceDiagram
    participant User
    participant TUI as TUI (main.go)
    participant Parser as db.Parser

    User->>TUI: Select "Dry Run / Test Parser"
    TUI->>Parser: ParseInitialBalances(data/initial_balances.csv)
    Parser-->>TUI: 50 rows
    TUI->>Parser: ParseCBSFeed(data/cbs_feed.csv)
    Parser-->>TUI: 135 rows
    TUI->>Parser: ParsePGWFeed(data/pgw_feed.csv)
    Parser-->>TUI: 134 rows
    TUI->>Parser: ParseICNFeed(data/icn_feed.csv)
    Parser-->>TUI: 134 rows
    TUI-->>User: "All parsers validated. Ready for ingestion."
```
## 4. Module Breakdown

### `cmd/api/main.go` — TUI Presentation Layer
- Bubble Tea `tea.Program` with 5-menu-state interaction
- Choices: **Load CSV Data into DB**, **Dry Run / Test Parser**, **Run Settlement Pipeline**, **View Settlement Results**, **Exit**
- Coordinates between `db.Repository` and `engine` packages
- Triggers CSV export to `./output/`
- Renders a dashboard with SETTLED / FAILED_SETTLEMENT / FAILED_DEPENDENCY / CIRCULAR_DEPENDENCY counts

### `internal/db/` — Data Access Layer
| File | Responsibility |
|------|----------------|
| `models.go` | Typed structs: `InitialBalance`, `CBSFeed`, `PGWFeed`, `ICNFeed`, `MatchedTransaction`, `SettlementLog` |
| `parser.go` | CSV parsing for all 4 feeds with timestamp parsing, amount conversion, null handling for `depends_on` |
| `repository.go` | `sqlx.Repository` wrapping `*sqlx.DB`; upsert loaders (`ON CONFLICT ... DO NOTHING`), fetch helpers for settlement |

### `internal/engine/` — Core Business Logic
| File | Responsibility |
|------|----------------|
| `dag.go` | `BuildDAG()` — node wiring, DFS cycle detection (coloring), Kahn's topological sort; `MatchTransactions()` — 3-way matching in topo order |
| `settlement.go` | `ExecuteSettlement()` — window processing (W1→W2→W3), dependency deferral/retry, balance updates, `FAILED_SETTLEMENT` retry phase, CSV exporters |

---