CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE initial_balances (
    user_id VARCHAR(50) NOT NULL,
    bank_id VARCHAR(50) NOT NULL,
    opening_balance DECIMAL(15,2) NOT NULL,
    PRIMARY KEY(user_id)
);

CREATE TABLE cbs_feed (
    cbs_ref VARCHAR(100) PRIMARY KEY,
    sender_id VARCHAR(50) NOT NULL,
    sender_bank_id VARCHAR(50) NOT NULL,
    receiver_id VARCHAR(50) NOT NULL,
    receiver_bank_id VARCHAR(50) NOT NULL,
    amount DECIMAL(15,2) NOT NULL,
    timestamp TIMESTAMP WITH TIME ZONE NOT NULL,
    status VARCHAR(20) NOT NULL,
    UNIQUE (sender_id, receiver_id, amount, timestamp)
);
CREATE INDEX idx_cbs_timestamp ON cbs_feed(timestamp);
CREATE INDEX idx_cbs_status ON cbs_feed(status);

CREATE TABLE pgw_feed (
    pgw_ref VARCHAR(100) PRIMARY KEY,
    sender_id VARCHAR(50) NOT NULL,
    sender_bank_id VARCHAR(50) NOT NULL,
    receiver_id VARCHAR(50) NOT NULL,
    receiver_bank_id VARCHAR(50) NOT NULL,
    amount DECIMAL(15,2) NOT NULL,
    timestamp TIMESTAMP WITH TIME ZONE NOT NULL,
    status VARCHAR(20) NOT NULL,
    UNIQUE (sender_id, receiver_id, amount, timestamp)
);
CREATE INDEX idx_pgw_timestamp ON pgw_feed(timestamp);
CREATE INDEX idx_pgw_status ON pgw_feed(status);

CREATE TABLE icn_feed (
    icn_ref VARCHAR(100) PRIMARY KEY,
    sender_id VARCHAR(50) NOT NULL,
    sender_bank_id VARCHAR(50) NOT NULL,
    receiver_id VARCHAR(50) NOT NULL,
    receiver_bank_id VARCHAR(50) NOT NULL,
    amount DECIMAL(15,2) NOT NULL,
    timestamp TIMESTAMP WITH TIME ZONE NOT NULL,
    status VARCHAR(20) NOT NULL,
    depends_on VARCHAR(100),
    UNIQUE (sender_id, receiver_id, amount, timestamp)
);
CREATE INDEX idx_icn_timestamp ON icn_feed(timestamp);
CREATE INDEX idx_icn_status ON icn_feed(status);
CREATE INDEX idx_icn_depends ON icn_feed(depends_on);
