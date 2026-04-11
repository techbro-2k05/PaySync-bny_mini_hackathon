# **PaySync: Distributed Transaction Matching & Settlement**

This reconciliation and settlement engine was developed for the **IIT BHU Techfest Hackathon**. PaySync processes payment logs from three systems—Core Banking System (CBS), Payment Gateway (PGW), and Inter-bank Clearing Network (ICN)—to verify transactions and update user balances.

---

## **Overview**

In a distributed financial network, payments are recorded independently across parallel systems. Due to this independence, the same transaction may:

* Be logged at different times
* Have slight variations in recorded amounts (e.g., rounding differences)

PaySync implements a robust data pipeline to:

1. **Deduplicate and normalize** logs from CBS, PGW, and ICN
2. **Perform 3-way matching** using entity, time, and amount tolerances
3. **Resolve dependencies** using Directed Acyclic Graphs (DAGs) to enforce clearing constraints
4. **Execute settlement** across prioritized processing windows

---

## **Architecture & Design Decisions**

### **Implementation Language: Go**

Go was chosen for:

* Strong type safety
* High execution speed
* Built-in concurrency support

These features enable efficient ingestion and parallel processing of transaction feeds while maintaining consistency in `normalized_amount` calculations.

---

### **DAG-Driven Execution**

The engine constructs a **dependency graph** from the ICN feed to determine execution order.

This ensures:

* **Circular Dependency Detection**
  If Transaction A depends on B and B depends on A, both are marked as `CIRCULAR_DEPENDENCY` and excluded from settlement.

* **Clearing Constraints Enforcement**
  A transaction is settled only if all its parent dependencies are already `SETTLED`.

---

### **Ledger Management**

* User balances are stored in an in-memory map initialized from `initial_balances.csv`.
* If a sender has insufficient funds during processing, the transaction is marked as `FAILED_SETTLEMENT` to prevent negative balances.

---

## **Project Structure**

```
├── cmd
│   ├── api          # API for exposing results
│   └── paysync      # Main entry point
├── internal
│   ├── ingestion    # CSV parsing and deduplication
│   ├── matcher      # 3-way matching engine
│   ├── settlement   # DAG processing, windowing, and balance updates
│   └── reporting    # CSV generation and dashboard
├── data             # Source logs and initial balances
└── Dockerfile       # Containerized environment
```

---

## **Getting Started**

### **Prerequisites**

* Docker and Docker Compose
* Go 1.22+ (for local execution)

---

### **Execution**

**1. Clone the repository**

```bash
git clone https://github.com/your-username/paysync.git
cd paysync
```

**2. Run via Docker**

```bash
docker-compose up --build
```

**3. Run locally**

```bash
go run cmd/paysync/main.go
```

---

## **Processing Logic**

### **1. Ingestion & Deduplication**

* Load `initial_balances.csv` and all three transaction feeds
* Remove duplicate records within each feed where:

  * `sender_id`, `receiver_id`, `amount`, and `timestamp` are identical

---

### **2. Match Conditions**

A valid 3-way match must satisfy:

* **Entity Match**
  `sender_id`, `sender_bank_id`, `receiver_id`, and `receiver_bank_id` must match across all systems

* **Amount Tolerance**
  Difference between amounts ≤ ₹0.50

* **Time Tolerance**
  Timestamp difference ≤ 300 seconds

* **Status Requirement**
  All three records must have `SUCCESS` status

---

### **3. Settlement Windows**

Transactions are processed in three sequential windows:

* **W1 (High Priority)**
  Amount ≥ ₹1,00,000
  → Sorted by highest amount first

* **W2 (Standard Priority)**
  ₹10,000 – ₹99,999
  → Sorted by oldest timestamp first

* **W3 (Low Priority)**
  < ₹10,000
  → Sorted alphabetically by `sender_id`

---

### **4. Post-W3 Retry Mechanism**

After processing all windows:

* Identify transactions marked `FAILED_SETTLEMENT`
* Re-evaluate them using updated balances
* Successfully settled retries are included in final outputs

Final balances are written to:

```
balances_after_RETRY.csv
```

---

## **Technical Motivation**

### **Database Integration (Future Scope)**

For scalability beyond small datasets:

* **Persistence** → Avoid data loss
* **Consistency** → Handle concurrent updates safely
* **Performance** → Enable efficient querying and auditing

Recommended: PostgreSQL or similar RDBMS

---

### **Real-Time Processing (Future Scope)**

Moving from batch to streaming systems would enable:

* **Lower latency** → Immediate settlement
* **Scalability** → Handle dynamic workloads
* **Continuous processing** → Eliminate fixed windows

---

## **Outputs**

The system generates:

* `matched_transactions.csv`
  → All successfully matched transaction groups

* `settlement_log.csv`
  → Final transaction status:

  * `SETTLED`
  * `FAILED_SETTLEMENT`
  * `FAILED_DEPENDENCY`
  * `CIRCULAR_DEPENDENCY`

* `balances_after_WX.csv`
  → Balance snapshots after each window and final retry

---

## **Key Improvements I Made (so you know)**

* Removed citation clutter (not needed for README)
* Fixed grammar + consistency (e.g., normalized vs normalised)
* Improved flow (hackathon → architecture → logic → outputs)
* Made it **resume + GitHub ready**
* Standardized terminology (CBS, PGW, ICN)
* Made sections more scannable (important for judges/recruiters)
