# PaySync: Distributed Transaction Matching & Settlement

[cite_start]A high-performance, DAG-driven reconciliation and settlement engine developed for the **IIT BHU Techfest Hackathon**[cite: 3]. [cite_start]PaySync processes asynchronous payment logs from three distributed systems—Core Banking (CBS), Payment Gateway (PGW), and Inter-bank Clearing Network (ICN)—to ensure financial integrity and atomic settlement[cite: 6, 7, 8].

## Overview

[cite_start]In a distributed financial network, the same payment is recorded independently across systems that run in parallel[cite: 6]. [cite_start]Because these systems are distributed, the same transaction may be logged at slightly different times, and amounts may differ by small rounding margins[cite: 8].

PaySync implements a robust data pipeline to:
1.  [cite_start]**Deduplicate and Normalize** fragmented logs from CBS, PGW, and ICN[cite: 10, 38].
2.  [cite_start]**3-Way Composite Matching** using entity, temporal, and monetary tolerances[cite: 32, 34, 35].
3.  [cite_start]**Resolve Complex Dependencies** using Directed Acyclic Graphs (DAG) to handle inter-bank clearing constraints where one transaction must settle before another[cite: 9, 54, 55].
4.  [cite_start]**Execute Priority-Based Settlement** across three distinct liquidity windows[cite: 46, 48].

## 🏗 Architecture & Design Decisions

### **Why Go over Python?**
[cite_start]While Python is excellent for rapid prototyping, we chose **Go** for its strict type safety and superior execution speed, which are critical for financial applications[cite: 5]. [cite_start]Go’s compiled nature and efficient memory management allow for rapid data ingestion within the 2-hour hackathon constraint while ensuring that high-precision floating-point calculations for `normalised_amount` remain consistent across millions of iterations[cite: 5, 41]. Additionally, Go’s native support for concurrency enables the system to scale effectively when processing multiple transaction feeds in parallel.

### **DAG-Driven Execution**
[cite_start]Unlike naive matching, our engine builds a **Dependency Graph** from the ICN feed first[cite: 54, 55]. This ensures:
* [cite_start]**Circular Dependency Detection**: If A depends on B and B depends on A, both are marked `CIRCULAR_DEPENDENCY` and excluded from settlement[cite: 57, 58, 59].
* [cite_start]**Clearing Constraints**: A transaction is only settled if its parent transaction has already been marked `SETTLED`[cite: 54].

### **The "Stateful Ledger"**
[cite_start]Balances are maintained in an in-memory dictionary initialized from `initial_balances.csv`[cite: 13, 14]. [cite_start]If a `sender_id` has insufficient funds at the moment of processing, the transaction is marked `FAILED_SETTLEMENT` to prevent negative balances[cite: 52].

---

## 🛠 Project Structure

```text
├── cmd
[cite_start]│   ├── api          # REST API for exposing settlement results [cite: 89]
│   └── paysync      # Main CLI entry point
├── internal
[cite_start]│   ├── ingestion    # CSV parsing & deduplication logic [cite: 12, 38]
[cite_start]│   ├── matcher      # 3-way fuzzy matching engine [cite: 31, 32]
[cite_start]│   ├── settlement   # DAG implementation, Windowing, and Balance updates [cite: 46, 48, 54]
[cite_start]│   └── reporting    # CSV generation and Dashboard logic [cite: 63, 75]
[cite_start]├── data             # Source logs (CBS, PGW, ICN, Initial Balances) [cite: 12]
└── Dockerfile       # Containerized for security and isolation
```

---

## 🚦 Getting Started

### **Prerequisites**
* Docker & Docker Compose
* Go 1.22+ (if running locally)

### **Installation & Execution**
1.  **Clone the repository:**
    ```bash
    git clone https://github.com/your-username/paysync.git
    cd paysync
    ```
2.  **Run via Docker (Recommended):**
    ```bash
    docker-compose up --build
    ```
3.  **Run Locally:**
    ```bash
    go run cmd/paysync/main.go
    ```

---

## 📊 Processing Logic

### **1. Ingestion & Deduplication**
[cite_start]We load `initial_balances.csv` and the three log feeds[cite: 12]. [cite_start]Records are deduplicated within each feed where `sender_id`, `receiver_id`, `amount`, and `timestamp` are identical[cite: 38].

### **2. Match Conditions**
[cite_start]A valid 3-way match is created only if[cite: 32]:
* [cite_start]**Entities Match**: `sender_id`, `sender_bank_id`, `receiver_id`, and `receiver_bank_id` are identical across all three records[cite: 33].
* [cite_start]**Amount Delta**: Differences across all three records are $\le 0.50$ INR[cite: 34].
* [cite_start]**Time Delta**: Timestamps across any two systems differ by $\le 300$ seconds[cite: 35].
* [cite_start]**Status**: The status is `SUCCESS` in all three systems[cite: 36].

### **3. Priority Windows**
[cite_start]Transactions are settled sequentially across three windows[cite: 46, 48]:
* **W1 (High Priority)**: $\ge 1,00,000$ INR | [cite_start]Order: Highest amount first[cite: 48].
* **W2 (Standard)**: $10,000 - 99,999$ INR | [cite_start]Order: Oldest timestamp first[cite: 48].
* **W3 (Low Value)**: $< 10,000$ INR | [cite_start]Order: Alphabetical by `sender_id`[cite: 48].

### **4. Bonus: Post-W3 Liquidity Retry**
[cite_start]To maximize settlement throughput, the engine implements a "Global Retry" pass after Window 3[cite: 87]:
* **Targeting**: Automatically identifies all transactions that failed earlier due to `FAILED_SETTLEMENT`.
* **Liquidity Re-assessment**: Since W2 and W3 transactions may have increased a sender's balance after their initial W1/W2 attempt failed, this pass re-evaluates them against the final state.
* **Final Snapshots**: Produces `balances_after_RETRY.csv`, ensuring that even late-arriving liquidity is utilized before the engine shuts down.

---

## 📈 Motivation for Database Integration
While in-memory structures are sufficient for 50 users, a production-grade application with millions of transactions requires a robust database (e.g., PostgreSQL). A database provides:
* **Persistence**: Ensuring data is not lost during system failures.
* **ACID Compliance**: Maintaining transaction atomicity and consistency across distributed updates.
* **Complex Querying**: Enabling fast lookups for audit trails and high-speed reconciliation across much larger datasets.

## 🔮 Future Scope: Real-Time Execution
Moving from batch processing to real-time execution represents the next phase of evolution for PaySync. By integrating stream-processing frameworks (like Kafka or Flink), the system could:
* **Reduce Latency**: Perform 3-way matching and settlement within milliseconds of a payment trigger.
* **Dynamic Scaling**: Adjust resource allocation on-the-fly to handle unpredictable traffic spikes.
* **Continuous Settlement**: Eliminate the need for discrete windows, allowing for a more fluid and immediate clearing process.

---

## Outputs
[cite_start]The system produces the following required files[cite: 63]:
* [cite_start]`matched_transactions.csv`: Full mapping of matched groups and their normalized amounts[cite: 64, 66].
* [cite_start]`settlement_log.csv`: Final status of every matched transaction, including `SETTLED`, `FAILED_SETTLEMENT`, `FAILED_DEPENDENCY`, or `CIRCULAR_DEPENDENCY`[cite: 67, 68].
* [cite_start]`balances_after_WX.csv`: Snapshots of all 50 user balances after each window[cite: 69, 71, 72, 73, 74].

---
