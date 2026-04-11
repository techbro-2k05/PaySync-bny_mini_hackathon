# PaySync: Distributed Transaction Matching & Settlement
### IIT BHU Techfest Hackathon — Problem Statement

**Duration:** 2 Hours | **Team Size:** 3–4 Members | **AI Tools & Internet:** Permitted | **Language:** Free Choice

---

## Background

A financial network connects **10 banks** and **50 customers**. Every time a payment is made, it
gets recorded independently across three different systems that run in parallel:

- **CBS (Core Banking System)** — the central ledger that tracks account debits and credits
- **PGW (Payment Gateway)** — the intermediary that processes and routes payment instructions
- **ICN (Inter-bank Clearing Network)** — the network that settles transfers between banks

Because these systems are distributed and run independently, the same payment may be logged at
slightly different times in each system, and the recorded amount may differ by a small rounding
margin. Additionally, the ICN imposes real-world clearing constraints — some transactions can only
be settled after another specific transaction has already been completed.

**Your task:** Build a data pipeline that reconciles transactions across all three systems,
resolves clearing dependencies, settles verified transactions in priority order, tracks user
balances, and presents the results on a dashboard.

---

## The Dataset

You are provided with four files.

---

### `initial_balances.csv`
Opening balances for all 50 users before any settlement takes place.

| Column | Type | Description |
|--------|------|-------------|
| `user_id` | string | U001 – U050 |
| `bank_id` | string | B01 – B10 |
| `opening_balance` | float | Balance in INR at the start |

---

### `cbs_feed.csv` — Core Banking System

| Column | Type | Description |
|--------|------|-------------|
| `cbs_ref` | string | CBS's own internal reference for this transaction |
| `sender_id` | string | User sending the money |
| `sender_bank_id` | string | Bank of the sender |
| `receiver_id` | string | User receiving the money |
| `receiver_bank_id` | string | Bank of the receiver |
| `amount` | float | Amount in INR as recorded by CBS |
| `timestamp` | datetime | When CBS recorded this transaction (ISO 8601) |
| `status` | string | `SUCCESS`, `FAILED`, or `PENDING` |

---

### `pgw_feed.csv` — Payment Gateway

| Column | Type | Description |
|--------|------|-------------|
| `pgw_ref` | string | PGW's own internal reference |
| `sender_id` | string | |
| `sender_bank_id` | string | |
| `receiver_id` | string | |
| `receiver_bank_id` | string | |
| `amount` | float | Amount in INR as recorded by PGW |
| `timestamp` | datetime | When PGW recorded this transaction (ISO 8601) |
| `status` | string | `SUCCESS`, `FAILED`, or `PENDING` |

---

### `icn_feed.csv` — Inter-bank Clearing Network

| Column | Type | Description |
|--------|------|-------------|
| `icn_ref` | string | ICN's own internal reference |
| `sender_id` | string | |
| `sender_bank_id` | string | |
| `receiver_id` | string | |
| `receiver_bank_id` | string | |
| `amount` | float | Amount in INR as recorded by ICN |
| `timestamp` | datetime | When ICN recorded this transaction (ISO 8601) |
| `status` | string | `SUCCESS`, `FAILED`, or `PENDING` |
| `depends_on` | string | The `icn_ref` of a transaction that must be settled before this one. Empty if none. |

---

## Matching & Validation Rules

> These rules are **exact and must be followed as specified**.

### 1. No Shared Transaction ID
Each system uses its own reference numbering. There is no common transaction ID across the three
feeds. You must determine whether a record in CBS, a record in PGW, and a record in ICN refer to
the same real-world transaction using only the fields available.

### 2. Match Conditions
A transaction is a valid 3-way match **only if all of the following hold:**

- `sender_id`, `sender_bank_id`, `receiver_id`, and `receiver_bank_id` are **identical** across all three records
- The `amount` values across all three records differ by **no more than INR 0.50** from each other (i.e. max(amount_CBS, amount_PGW, amount_ICN) − min(amount_CBS, amount_PGW, amount_ICN) ≤ 0.50)
- The `timestamp` of the same transaction across any two systems differs by **no more than 5 minutes** (300 seconds)
- `status` is `SUCCESS` in **all three** systems

### 3. Deduplication
Before matching, remove duplicate records within each feed. A duplicate is any record where
`sender_id`, `receiver_id`, `amount`, and `timestamp` are all identical to another record in the
same feed. Keep only one copy.

### 4. Normalised Amount
For each matched transaction, compute the `normalised_amount` as the **arithmetic average** of the
three system amounts. All settlement debits and credits use this value.

### 5. Unmatched Transactions
Any transaction that appears in only 1 or 2 systems, or fails the match conditions above, is
**not eligible for settlement**.

---

## Settlement Rules

> Settlement happens in **three sequential windows**. A window must fully complete before the next begins.

### Window Definitions

| Window | Which Transactions | Processing Order Within Window |
|--------|--------------------|-------------------------------|
| **W1 — High Priority** | `normalised_amount` ≥ INR 1,00,000 | Highest amount first (descending) |
| **W2 — Standard** | INR 10,000 ≤ `normalised_amount` < INR 1,00,000 | Oldest timestamp first (ascending) |
| **W3 — Low Value** | `normalised_amount` < INR 10,000 | Ascending by `sender_id` (alphabetical) |

### Per-Transaction Settlement
- **Debit** `sender_id` by `normalised_amount`
- **Credit** `receiver_id` by `normalised_amount`
- If `sender_id` does not have sufficient balance at the time of processing, **do not settle** — mark the transaction `FAILED_SETTLEMENT`

### Dependency Rules
- A transaction whose ICN record has a non-empty `depends_on` field **cannot be settled** until the transaction it depends on has been marked `SETTLED`
- Dependencies can be **chained** (A depends on B, B depends on C — C must settle first)
- If a transaction's dependency failed (any non-`SETTLED` status), the dependent transaction must be marked `FAILED_DEPENDENCY`
- If a **circular dependency** is detected (e.g. A depends on B and B depends on A), **neither transaction** may be settled — mark both `CIRCULAR_DEPENDENCY`
- At the start of each window, transactions with unresolved dependencies are **deferred to the end of the window** and retried once after all other transactions in that window have been processed. If still unresolved after the retry, mark `FAILED_DEPENDENCY`

---

## Expected Output Files

Your solution must produce all of the following:

### `matched_transactions.csv`
| Column | Description |
|--------|-------------|
| `match_id` | A unique ID you assign to each matched group |
| `cbs_ref` | CBS reference of the matched record |
| `pgw_ref` | PGW reference of the matched record |
| `icn_ref` | ICN reference of the matched record |
| `sender_id` | |
| `receiver_id` | |
| `normalised_amount` | Average of the three amounts |
| `timestamp_cbs` | |
| `timestamp_pgw` | |
| `timestamp_icn` | |
| `max_timestamp_delta_seconds` | Largest timestamp gap between any two systems, in seconds |
| `depends_on_icn_ref` | Copied from ICN feed (empty if none) |

### `settlement_log.csv`
| Column | Description |
|--------|-------------|
| `match_id` | |
| `window` | W1, W2, or W3 |
| `processing_order` | Position within the window (1, 2, 3, …) |
| `normalised_amount` | |
| `sender_id` | |
| `receiver_id` | |
| `depends_on_match_id` | The `match_id` of the dependency, if any |
| `status` | `SETTLED` / `FAILED_SETTLEMENT` / `FAILED_DEPENDENCY` / `CIRCULAR_DEPENDENCY` |

### Balance Snapshots
After each window completes, produce:
- `balances_after_W1.csv`
- `balances_after_W2.csv`
- `balances_after_W3.csv`

Each with columns: `user_id`, `bank_id`, `balance`

### Dashboard
A post-run dashboard displaying the following. **A terminal/console printout is fully acceptable and will be graded equally — a web UI earns bonus marks under the Bonus Challenges section.**

- Balance table for all 50 users, grouped by bank, for each window
- Per-window count and total value of: `SETTLED`, `FAILED_SETTLEMENT`, `FAILED_DEPENDENCY`, `CIRCULAR_DEPENDENCY`
- List of any circular dependency pairs detected

### `README.md`
Instructions to set up and run your solution from scratch.

---

## Bonus Challenges

If your team completes all the above, consider:

- Identifying transactions present in exactly 2 of 3 systems and reporting them separately as `PARTIAL_MATCH`
- Flagging transactions where the same sender-receiver pair appears multiple times within a 5-minute window with conflicting amounts as `SUSPICIOUS`
- Retrying all `FAILED_SETTLEMENT` transactions once after W3 completes
- Building a web UI dashboard instead of (or in addition to) the terminal output
- Exposing results through a REST API

---

## Evaluation Summary

| Area | What We Look At |
|------|----------------|
| Matching | Correctness of composite matching, tolerance enforcement, deduplication |
| Dependencies | Chain resolution, circular detection, cross-window handling |
| Settlement | Correct window assignment, ordering, balance tracking |
| Dashboard | Clarity, completeness, usability |
| Code | Readability, modularity, edge case handling |
| Bonus | Any stretch goals attempted |
