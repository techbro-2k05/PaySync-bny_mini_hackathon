# PaySync: Distributed Transaction Matching & Settlement

[cite_start][cite: 3] [cite_start]This reconciliation and settlement engine was developed for the **IIT BHU Techfest Hackathon**. [cite: 6, 7, 8] PaySync processes payment logs from three systems—Core Banking (CBS), Payment Gateway (PGW), and Inter-bank Clearing Network (ICN)—to verify transactions and update user balances.

## Overview

[cite_start][cite: 6] [cite_start]In a distributed network, payments are recorded independently across parallel systems. [cite: 8] Because these systems operate independently, the same transaction may be logged at different times, and recorded amounts may vary by small rounding margins.

PaySync implements a data pipeline to:
[cite_start]1.  [cite: 10, 38] **Deduplicate and Normalize** logs from CBS, PGW, and ICN.
[cite_start]2.  [cite: 32, 34, 35] **3-Way Matching** using entity, time, and amount tolerances.
[cite_start]3.  [cite: 9, 54, 55] **Resolve Dependencies** using Directed Acyclic Graphs (DAG) to handle clearing constraints where one transaction must finish before another.
[cite_start]4.  [cite: 46, 48] **Execute Settlement** across three sequential windows.

## Architecture & Design Decisions

### **Implementation Language: Go**
[cite_start][cite: 5] [cite_start]**Go** was selected for its type safety and execution speed. [cite: 5, 41] These characteristics allow for data ingestion within the 2-hour hackathon limit while maintaining consistency in `normalised_amount` calculations across iterations. Go's concurrency support also allows the system to process multiple transaction feeds simultaneously.

### **DAG-Driven Execution**
[cite_start][cite: 54, 55] The engine builds a **Dependency Graph** from the ICN feed to determine execution order. This ensures:
[cite_start]* [cite: 57, 58, 59] **Circular Dependency Detection**: If A depends on B and B depends on A, both are marked `CIRCULAR_DEPENDENCY` and excluded from settlement.
[cite_start]* [cite: 54] **Clearing Constraints**: A transaction is only settled if its parent transaction is already `SETTLED`.

### **Ledger Management**
[cite_start][cite: 13, 14] [cite_start]Balances are stored in an in-memory dictionary initialized from `initial_balances.csv`. [cite: 52] If a `sender_id` has insufficient funds at the time of processing, the transaction is marked `FAILED_SETTLEMENT` to prevent negative balances.

---

## Project Structure

```text
├── cmd
[cite_start]│   ├── api          # [cite: 89] API for exposing results
│   └── paysync      # Main entry point
├── internal
[cite_start]│   ├── ingestion    # [cite: 12, 38] CSV parsing and deduplication
[cite_start]│   ├── matcher      # [cite: 31, 32] 3-way matching engine
[cite_start]│   ├── settlement   # [cite: 46, 48, 54] DAG, Windowing, and Balance updates
[cite_start]│   └── reporting    # [cite: 63, 75] CSV generation and Dashboard
[cite_start]├── data             # [cite: 12] Source logs and initial balances
└── Dockerfile       # Containerized environment
```

---

## Getting Started

### **Prerequisites**
* Docker and Docker Compose
* Go 1.22+ (for local execution)

### **Execution**
1.  **Clone the repository:**
    ```bash
    git clone https://github.com/your-username/paysync.git
    cd paysync
    ```
2.  **Run via Docker:**
    ```bash
    docker-compose up --build
    ```
3.  **Run Locally:**
    ```bash
    go run cmd/paysync/main.go
    ```

---

## Processing Logic

### **1. Ingestion & Deduplication**
[cite_start][cite: 12] [cite_start]The system loads `initial_balances.csv` and the three log feeds. [cite: 38] Records are deduplicated within each feed if the `sender_id`, `receiver_id`, `amount`, and `timestamp` are identical.

### **2. Match Conditions**
[cite_start][cite: 32] A valid 3-way match requires:
[cite_start]* [cite: 33] **Identical Entities**: `sender_id`, `sender_bank_id`, `receiver_id`, and `receiver_bank_id` must match across all three records.
[cite_start]* [cite: 34] **Amount Tolerance**: Differences between the three records must be $\le 0.50$ INR.
[cite_start]* [cite: 35] **Time Tolerance**: Timestamps between any two systems must be within $\le 300$ seconds.
[cite_start]* [cite: 36] **Status**: All three systems must show a `SUCCESS` status.

### **3. Settlement Windows**
[cite_start][cite: 46, 48] Transactions are processed sequentially in three windows:
* [cite_start]**W1 (High Priority)**: $\ge 1,00,000$ INR | [cite: 48] Sorted by highest amount first.
* [cite_start]**W2 (Standard)**: $10,000 - 99,999$ INR | [cite: 48] Sorted by oldest timestamp first.
* [cite_start]**W3 (Low Value)**: $< 10,000$ INR | [cite: 48] Sorted alphabetically by `sender_id`.

### **4. Post-W3 Retry**
The engine performs a retry pass after Window 3:
* **Targeting**: Identifies transactions that previously failed as `FAILED_SETTLEMENT`.
* **Re-assessment**: Checks these transactions against the final balances, as W2 and W3 credits may have provided the necessary funds.
* **Final Snapshots**: Generates `balances_after_RETRY.csv` to include these late-settled transactions.

---

## Technical Motivation

### **Database Integration**
While in-memory storage works for 50 users, larger datasets require a persistent database (such as PostgreSQL) for:
* **Data Persistence**: Preventing data loss during system failures.
* **Consistency**: Maintaining accurate records during concurrent updates.
* **Query Performance**: Supporting fast lookups and audits for high transaction volumes.

### **Real-Time Processing**
Future iterations could move from batch processing to real-time execution using stream-processing tools to:
* **Lower Latency**: Perform matching and settlement immediately upon receiving logs.
* **Scale with Demand**: Manage fluctuating transaction volumes.
* **Continuous Updates**: Remove the need for discrete windows to allow immediate clearing.

---

## Outputs
[cite_start][cite: 63] The system generates the following files:
[cite_start]* [cite: 64, 66] `matched_transactions.csv`: Records of all validated transaction groups.
[cite_start]* [cite: 67, 68] `settlement_log.csv`: Final status for each match (`SETTLED`, `FAILED_SETTLEMENT`, `FAILED_DEPENDENCY`, or `CIRCULAR_DEPENDENCY`).
[cite_start]* [cite: 69, 71, 72, 73, 74] `balances_after_WX.csv`: User balance snapshots after each window and the final retry.

---
