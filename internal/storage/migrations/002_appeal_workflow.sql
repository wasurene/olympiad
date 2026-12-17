ALTER TABLE appeal ADD COLUMN case_id TEXT;
ALTER TABLE appeal ADD COLUMN version INTEGER NOT NULL DEFAULT 1;
ALTER TABLE appeal ADD COLUMN workflow_status TEXT NOT NULL DEFAULT 'new';
ALTER TABLE appeal ADD COLUMN return_reason TEXT;

UPDATE appeal SET case_id = 'CASE-' || id WHERE case_id IS NULL;
UPDATE appeal SET workflow_status = 'decided' WHERE decision != 'pending';