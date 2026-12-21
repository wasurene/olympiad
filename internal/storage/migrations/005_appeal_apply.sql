ALTER TABLE appeal ADD COLUMN proposed_value INTEGER;
ALTER TABLE appeal ADD COLUMN base_score_version INTEGER;
ALTER TABLE appeal ADD COLUMN applied_score_version INTEGER;
ALTER TABLE appeal ADD COLUMN protocol_id INTEGER REFERENCES protocol(id);

UPDATE appeal SET proposed_value = CAST(trim(substr(request, instr(request, ':') + 1)) AS INTEGER)
WHERE proposed_value IS NULL AND request LIKE 'предложенный балл:%';