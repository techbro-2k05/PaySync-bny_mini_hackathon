# PaySync Architecture Review

> **Project:** PaySync — Distributed Transaction Matching & Settlement  
> **Event:** IIT BHU CDP BNY Hackathon (90-minute AI-assisted build)  
> **Focus:** Architectural correctness + backend flow (pivotal for presentation)  
> **Interface:** Terminal User Interface (TUI)  
> **Language:** Go 1.25.6

---

## 1. Executive Summary

PaySync is a distributed transaction reconciliation and settlement engine that processes payment logs from three independent systems — Core Banking System (CBS), Payment Gateway (PGW), and Inter-bank Clearing Network (ICN) — performs 3-way matching, resolves clearing dependencies via a Directed Acyclic Graph (DAG), and settles verified transactions across three priority windows (W1, W2, W3) with a post-W3 retry phase.

Built during a 90-minute AI-assisted hackathon, the system prioritized:

1. **Architectural correctness** over feature completeness.
2. **Backend pipeline integrity** as the presentation centerpiece.
3. **A TUI** for reliable, dependency-light live demonstration in any terminal.

---

## 2. Stack Justification

| Layer | Technology | Rationale |
|-------|-----------|-----------|
| **Language** | **Go 1.25.6** | Strong type safety, fast compilation, built-in concurrency (`goroutines` and channels), and a capable standard library for CSV and data handling. |
| **Database** | **PostgreSQL 15 (Docker)** | ACID compliance, idempotent `ON CONFLICT` upserts, and `sqlx` query helpers in a containerized local setup. |
| **Containerization** | **Docker + Docker Compose** | Reproducible database startup (`docker compose up -d db`) and portable builds. |
| **TUI Framework** | **Bubble Tea + Bubbles + Lipgloss** | Elm-like Model-View-Update (MVU) architecture with minimal dependencies and terminal styling without browser or GPU overhead. |
| **Config** | **godotenv** | Lightweight `.env` loading for database connection parameters. |
| **Build** | **Make + Dockerfile** | `make build/run/test` targets and a container build definition. |

### Why Go?
- **Concurrency:** Supports clean separation of window execution, graph traversal, and state tracking.
- **Type safety:** Dedicated structs (`InitialBalance`, `CBSFeed`, `PGWFeed`, `ICNFeed`, `MatchedTransaction`, `SettlementLog`) catch schema mismatches at compile time.
- **Stdlib & single binary:** `encoding/csv`, `database/sql`, `time`, and `sort` handle core parsing and ordering cleanly and compile to a single executable.

### Why a TUI (not Web UI)?
- **Time budget:** A 90-minute build window made a full intensive web frontend impractical.
- **Demo stability:** A terminal interface avoids browser console issues, CORS errors, or frontend build failures during live judging.
- **Rubric alignment:** Grading emphasizes matching accuracy, dependency resolution, and settlement correctness over visual UI polish.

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
        Menu[Interactive Menu<br/>Load / Dry Run / Settle / View / Exit]
    end

    subgraph DBLayer["internal/db — Data Access"]
        Parser[parser.go<br/>CSV Parsing]
        Repo[repository.go<br/>SQL Queries & Upserts]
        Models[models.go<br/>Typed Structs]
    end

    subgraph EngineLayer["internal/engine — Core Logic"]
        DAG[dag.go<br/>BuildDAG + Cycle Detection + Topo Sort]
        Match[dag.go<br/>MatchTransactions 3-Way Match]
        Settle[settlement.go<br/>ExecuteSettlement W1-W3 + Retry]
        Export[settlement.go<br/>CSV Exporters]
    end

    subgraph OutputLayer["Output Layer"]
        Out1[matched_transactions.csv]
        Out2[settlement_log.csv]
        Out3[balances_after_W1 / W2 / W3 / RETRY.csv]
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

---

## 4. Module Breakdown

### `cmd/api/main.go` — TUI Presentation Layer
- Runs a Bubble Tea `tea.Program` with a 5-option menu: **Load CSV Data into DB**, **Dry Run / Test Parser**, **Run Settlement Pipeline**, **View Settlement Results**, and **Exit**.
- Coordinates `db.Repository` and `internal/engine` calls.
- Writes CSV exports to `./output/` and renders status counts (`SETTLED`, `FAILED_SETTLEMENT`, `FAILED_DEPENDENCY`, `CIRCULAR_DEPENDENCY`).

### `internal/db/` — Data Access Layer

| File | Responsibility |
|------|----------------|
| `models.go` | Defines typed structs: `InitialBalance`, `CBSFeed`, `PGWFeed`, `ICNFeed`, `MatchedTransaction`, and `SettlementLog`. |
| `parser.go` | Parses CSV feeds with timestamp parsing, numeric amount conversion, and nullable `depends_on` handling. |
| `repository.go` | Wraps `*sqlx.DB` with idempotent `ON CONFLICT DO NOTHING` loaders and query helpers for pipeline execution. |

### `internal/engine/` — Core Business Logic

| File | Responsibility |
|------|----------------|
| `dag.go` | Implements `BuildDAG()` (node wiring, DFS coloring cycle detection, Kahn's topological sort) and `MatchTransactions()` (3-way matching in topological order). |
| `settlement.go` | Implements `ExecuteSettlement()` across `W1`, `W2`, `W3`, and post-W3 `RETRY`, including dependency deferral/retry, balance checks, snapshots, and CSV export helpers. |

---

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

    TUI-->>User: Dashboard summary (inserted vs. skipped duplicates)
```

Using `ON CONFLICT DO NOTHING` makes repeated loads idempotent without manual table truncation during live demos.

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

### 5.3 DAG Construction & Cycle Detection Flow (ICN Dependencies)

```mermaid
flowchart TD
    Start["ICN Feeds<br/>([]ICNFeed)"] --> Step1["Build DAG Nodes<br/>icn_ref -> DAGNode"]
    Step1 --> Step2["Wire Parent/Children Pointers<br/>from depends_on"]
    Step2 --> Step3["DFS Cycle Detection<br/>WHITE / GRAY / BLACK coloring"]

    Step3 -->|Back Edge Found| Step3a["Mark Circular Set<br/>cycle members excluded"]
    Step3 -->|No Back Edge| Step3b["Node Status = VALID"]

    Step3a --> Step4["Kahn's Topological Sort<br/>on valid nodes"]
    Step3b --> Step4

    Step4 --> Step5["TopoOrder Slice<br/>execution sequence"]
    Step4 --> Step5a["CircularSet Map<br/>logged as CIRCULAR_DEPENDENCY"]

    Step5 --> OutputDAG["DAGResult<br/>Nodes + TopoOrder + CircularSet"]
    Step5a --> OutputDAG

    style Step3a fill:#ffebee,stroke:#b71c1c
    style OutputDAG fill:#e8f5e9,stroke:#1b5e20
```

- DFS coloring runs in $O(V + E)$ to isolate nodes participating in cycles.
- Kahn's algorithm produces a deterministic topological ordering over acyclic nodes.
- Circular nodes are excluded from 3-way matching and recorded as `CIRCULAR_DEPENDENCY`.

### 5.4 3-Way Matching Flow (CBS + PGW + ICN)

```mermaid
flowchart TD
    StartM[DAGResult + CBS Feeds + PGW Feeds] --> IndexM[Index CBS & PGW<br/>by sender_id / receiver_id]
    IndexM --> ProcM[Process ICN in Topological Order]

    ProcM --> ParentCheck{Has Parent Ref?}
    ParentCheck -->|Yes| ParentMatched{Parent Matched?}
    ParentMatched -->|No| SkipM[Skip Node<br/>unresolved parent]
    ParentMatched -->|Yes| FindM[Find Candidate CBS + PGW Match]
    ParentCheck -->|No| FindM

    FindM --> RuleCheck{Entities Match?<br/>Amount Delta <= 0.50?<br/>Time Delta <= 300s?<br/>All Status == SUCCESS?}
    RuleCheck -->|No| NextCand[Next Candidate Pair]
    RuleCheck -->|Yes| TrackBest[Track Tightest Match<br/>minimum timestamp delta]

    NextCand --> MoreCand{More Candidates?}
    MoreCand -->|Yes| FindM
    MoreCand -->|No| FoundCheck{Best CBS & PGW Found?}

    FoundCheck -->|No| NoMatchM[No Valid Match<br/>continue to next ICN]
    FoundCheck -->|Yes| MarkUsed[Mark CBS & PGW as Used<br/>assign match_id]
    MarkUsed --> NormAmt[normalised_amount = avg of 3 amounts]
    NormAmt --> WinAssign[Assign Window:<br/>W1 >= 1,00,000<br/>W2: 10,000 to less than 1,00,000<br/>W3: less than 10,000]
    WinAssign --> MatchOut[Append to MatchedTransaction slice]

    style SkipM fill:#fff3e0,stroke:#e65100
    style NoMatchM fill:#fff3e0,stroke:#e65100
    style MatchOut fill:#e8f5e9,stroke:#1b5e20
```

**Matching rules enforced:**
1. **Entity match:** `sender_id`, `sender_bank_id`, `receiver_id`, and `receiver_bank_id` match across CBS, PGW, and ICN.
2. **Amount tolerance:** $|\max - \min| \le ₹0.50$.
3. **Time tolerance:** Maximum pairwise timestamp difference $\le 300\text{s}$.
4. **Status:** All three records have `SUCCESS` status.
5. **Single use:** Each CBS and PGW row can be matched at most once (`usedCBS` and `usedPGW` tracking maps).

### 5.5 Settlement Window Execution Flow (W1 → W2 → W3 → RETRY)

```mermaid
flowchart TD
    StartS[ExecuteSettlement<br/>matches, dag, balances] --> InitS[Initialize In-Memory Balance Map<br/>from initial_balances]
    InitS --> SplitS[Partition Matches into W1, W2, W3]
    SplitS --> SortS[Sort per Window:<br/>W1: amount desc<br/>W2: timestamp asc<br/>W3: sender_id asc]

    SortS --> W1S[Run Window W1]
    W1S --> Snap1[Save Snapshot: balances_after_W1.csv]
    Snap1 --> W2S[Run Window W2]
    W2S --> Snap2[Save Snapshot: balances_after_W2.csv]
    Snap2 --> W3S[Run Window W3]
    W3S --> Snap3[Save Snapshot: balances_after_W3.csv]
    Snap3 --> RetryS[Post-W3 RETRY Phase<br/>re-check FAILED_SETTLEMENT]
    RetryS --> SnapR[Save Snapshot: balances_after_RETRY.csv]
    SnapR --> CircApp[Append Circular ICN Refs<br/>as CIRCULAR_DEPENDENCY]
    CircApp --> OutS[Return Settlement Logs & Snapshots]

    subgraph WinLogic["Per-Window Execution"]
        ClassTx[Classify Ready vs.<br/>Dependency-Blocked vs. Deferred]
        ClassTx -->|Dep in Later Window or Unresolved| DepFail[Log FAILED_DEPENDENCY]
        ClassTx -->|Same-Window Dep Pending| DefQ[Deferred Queue<br/>retry once at end of window]
        ClassTx -->|Ready| BalChk{Sender Balance >= Amount?}

        BalChk -->|Yes| DebitCred[Debit Sender, Credit Receiver<br/>Log SETTLED]
        BalChk -->|No| SettleFail[Log FAILED_SETTLEMENT]

        DefQ --> EndRetry{Parent Now SETTLED?}
        EndRetry -->|Yes| BalChk
        EndRetry -->|No| DepFail2[Log FAILED_DEPENDENCY]
    end

    style DepFail fill:#fff3e0,stroke:#e65100
    style DepFail2 fill:#fff3e0,stroke:#e65100
    style SettleFail fill:#ffebee,stroke:#b71c1c
    style DebitCred fill:#e8f5e9,stroke:#1b5e20
```

**Window ordering and dependency rules:**
- **W1 (High Priority):** `normalised_amount >= ₹1,00,000`, sorted by amount descending.
- **W2 (Standard):** `₹10,000 <= normalised_amount < ₹1,00,000`, sorted by oldest timestamp first.
- **W3 (Low Value):** `normalised_amount < ₹10,000`, sorted alphabetically by `sender_id`.
- **Cross-window or unresolved dependencies:** Immediately logged as `FAILED_DEPENDENCY`.
- **Same-window pending dependencies:** Deferred once until the end of that window; if still unmet, logged as `FAILED_DEPENDENCY`.

### 5.6 Retry Mechanism Flow (Post-W3)

```mermaid
sequenceDiagram
    participant Engine as engine.ExecuteSettlement
    participant Logs as Settlement Logs
    participant MatchByID as matchByID Map
    participant Balances as Balance Map

    Engine->>Logs: Select records with status == FAILED_SETTLEMENT and window != RETRY
    Logs-->>Engine: retry candidates
    Engine->>MatchByID: Resolve match_id -> MatchedTransaction
    MatchByID-->>Engine: matched transactions

    loop For each candidate
        Engine->>Balances: Check sender balance >= normalised_amount
        Balances-->>Engine: sufficient / insufficient
        alt Sufficient
            Engine->>Balances: Debit sender, credit receiver
            Engine->>Logs: Append SETTLED (window=RETRY)
        else Insufficient
            Engine->>Logs: Append FAILED_SETTLEMENT (window=RETRY)
        end
    end

    Engine->>Balances: Snapshot balances_after_RETRY.csv
```

### 5.7 Export & Output Flow

```mermaid
flowchart LR
    Matches[[]MatchedTransaction] --> Exp1[ExportMatches<br/>output/matched_transactions.csv]
    Logs[[]SettlementLog] --> Exp2[ExportSettlementLog<br/>output/settlement_log.csv]
    Snaps[Balance Snapshots] --> Exp3[ExportBalances<br/>balances_after_W1.csv<br/>balances_after_W2.csv<br/>balances_after_W3.csv<br/>balances_after_RETRY.csv]

    style Exp1 fill:#e1f5fe,stroke:#01579b
    style Exp2 fill:#e1f5fe,stroke:#01579b
    style Exp3 fill:#e1f5fe,stroke:#01579b
```

---

## 6. Data Flow Summary

```text
┌─────────────────────────────────────────────────────────────────┐
│  INPUT                                                          │
│  data/initial_balances.csv  (50 accounts)                       │
│  data/cbs_feed.csv          (135 rows)                          │
│  data/pgw_feed.csv          (134 rows)                          │
│  data/icn_feed.csv          (134 rows; 129 DAG nodes)           │
└─────────────────────────────────────────────────────────────────┘
                                │
                                ▼
┌─────────────────────────────────────────────────────────────────┐
│  INGESTION                                                      │
│  parser.go -> repository.go -> PostgreSQL (ON CONFLICT DO NOTHING)│
└─────────────────────────────────────────────────────────────────┘
                                │
                                ▼
┌─────────────────────────────────────────────────────────────────┐
│  DAG LAYER (internal/engine/dag.go — BuildDAG)                  │
│  ├── Wire parent/child pointers on icn_ref                      │
│  ├── Detect cycles via DFS coloring -> CircularSet              │
│  └── Compute topological order via Kahn's algorithm -> TopoOrder │
└─────────────────────────────────────────────────────────────────┘
                                │
                                ▼
┌─────────────────────────────────────────────────────────────────┐
│  MATCHING LAYER (internal/engine/dag.go — MatchTransactions)    │
│  ├── Traverse valid ICN nodes in TopoOrder                      │
│  ├── Match CBS + PGW + ICN (entities, <= ₹0.50, <= 300s, SUCCESS)│
│  ├── Compute normalised_amount = avg(3 amounts)                 │
│  └── Assign window (W1 / W2 / W3)                               │
└─────────────────────────────────────────────────────────────────┘
                                │
                                ▼
┌─────────────────────────────────────────────────────────────────┐
│  SETTLEMENT LAYER (internal/engine/settlement.go)               │
│  ├── Execute W1 -> W2 -> W3 with balance checks & snapshots     │
│  ├── Handle dependency deferral (1 retry/window) & failures     │
│  ├── Run post-W3 RETRY pass on FAILED_SETTLEMENT items          │
│  └── Record CIRCULAR_DEPENDENCY entries for cycle nodes         │
└─────────────────────────────────────────────────────────────────┘
                                │
                                ▼
┌─────────────────────────────────────────────────────────────────┐
│  OUTPUT (./output/)                                             │
│  ├── matched_transactions.csv                                   │
│  ├── settlement_log.csv                                         │
│  ├── balances_after_W1.csv                                      │
│  ├── balances_after_W2.csv                                      │
│  ├── balances_after_W3.csv                                      │
│  └── balances_after_RETRY.csv                                   │
└─────────────────────────────────────────────────────────────────┘
```

---

## 7. Key Decision Trade-offs

| Decision | Chosen | Alternative Considered | Why Chosen |
|----------|--------|----------------------|------------|
| **Interface** | TUI (Bubble Tea) | Web UI (React / Gin) | Fits a 90-minute build, avoids browser/CORS risk in a live demo, and matches backend-weighted grading criteria. |
| **Balance Store** | In-memory map | Persistent DB balance table | Keeps execution fast and self-contained from `initial_balances.csv` without extra migration complexity. |
| **Deduplication** | `ON CONFLICT DO NOTHING` | In-memory deduplication set | Enforces uniqueness at the database layer and supports safe re-runs. |
| **Cycle Detection** | DFS coloring + Kahn's | Tarjan's SCC / Union-Find | DFS coloring directly marks cyclic nodes while Kahn's orders acyclic dependencies cleanly. |
| **Matching Order** | ICN topological order | Unordered feed scan | Resolves upstream clearing links before downstream dependents where possible. |
| **Retry Scope** | `FAILED_SETTLEMENT` after W3 | Retrying all failure types | Isolates liquidity/balance retries from structural dependency or cycle failures. |

---

## 8. Limitations & Future Improvements

1. **In-memory balances only:** Final balances are exported to CSV rather than written back to a persistent ledger table in PostgreSQL.
2. **No partial-match reporting:** Two-of-three feed matches are not surfaced as separate reconciliation exceptions.
3. **Single end-of-window deferral retry:** Deferred same-window dependencies get one retry pass without backoff or multi-pass resolution.
4. **No HTTP/REST API:** Results are inspected via TUI and generated CSV files rather than an external API.
5. **PostgreSQL dependency:** Requires a running PostgreSQL instance (via Docker or local install) with no embedded SQLite fallback.

---

## 9. Hackathon Context

Built in a 90-minute AI-assisted hackathon, PaySync focused first on deterministic matching, cycle/dependency handling, and window settlement rules, using a TUI for live demonstration.

On the hackathon dataset, the pipeline processed:
- **129 ICN DAG nodes** with **4 circular dependencies** detected
- **102 three-way matched transactions**
- Settlement outcomes comprising **90 `SETTLED`**, **12 initial `FAILED_SETTLEMENT`**, **6 `FAILED_DEPENDENCY`**, and **4 `CIRCULAR_DEPENDENCY`** entries, exporting all six CSV outputs cleanly
