CREATE TABLE IF NOT EXISTS model_multipliers (
    provider         TEXT NOT NULL,
    model            TEXT NOT NULL,
    multiplier_micros BIGINT NOT NULL DEFAULT 1000000,
    updated_at       TEXT NOT NULL,
    PRIMARY KEY (provider, model)
);

ALTER TABLE usage_records ADD COLUMN billed_tokens BIGINT NOT NULL DEFAULT 0;

UPDATE usage_records
SET billed_tokens = prompt_tokens + completion_tokens
WHERE billed_tokens = 0;