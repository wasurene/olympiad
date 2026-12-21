UPDATE score SET created_at = replace(created_at,' ','T')||'+00:00'
WHERE instr(created_at,'+')=0 AND instr(created_at,'T')=0;

UPDATE protocol SET published_at = replace(published_at,' ','T')||'+00:00'
WHERE published_at IS NOT NULL AND instr(published_at,'+')=0 AND instr(published_at,'T')=0;

UPDATE appeal SET created_at = replace(created_at,' ','T')||'+00:00'
WHERE instr(created_at,'+')=0 AND instr(created_at,'T')=0;
UPDATE appeal SET decided_at = replace(decided_at,' ','T')||'+00:00'
WHERE decided_at IS NOT NULL AND instr(decided_at,'+')=0 AND instr(decided_at,'T')=0;

UPDATE operation_history SET moment = replace(moment,' ','T')||'+00:00'
WHERE instr(moment,'+')=0 AND instr(moment,'T')=0;

UPDATE appeal_revision SET saved_at = replace(saved_at,' ','T')||'+00:00'
WHERE instr(saved_at,'+')=0 AND instr(saved_at,'T')=0;

UPDATE command_log SET created_at = replace(created_at,' ','T')||'+00:00'
WHERE instr(created_at,'+')=0 AND instr(created_at,'T')=0;

UPDATE schema_migrations SET applied_at = replace(applied_at,' ','T')||'+00:00'
WHERE instr(applied_at,'+')=0 AND instr(applied_at,'T')=0;

UPDATE import_log SET created_at = replace(created_at,' ','T')||'+00:00'
WHERE instr(created_at,'+')=0 AND instr(created_at,'T')=0;

UPDATE failure_log SET moment = replace(moment,' ','T')||'+00:00'
WHERE instr(moment,'+')=0 AND instr(moment,'T')=0;

UPDATE finalist_set SET created_at = replace(created_at,' ','T')||'+00:00'
WHERE instr(created_at,'+')=0 AND instr(created_at,'T')=0;

UPDATE saved_filter SET created_at = replace(created_at,' ','T')||'+00:00'
WHERE instr(created_at,'+')=0 AND instr(created_at,'T')=0;

CREATE TRIGGER IF NOT EXISTS trg_score_ts AFTER INSERT ON score
WHEN instr(NEW.created_at,'+')=0 AND instr(NEW.created_at,'T')=0
BEGIN UPDATE score SET created_at = replace(NEW.created_at,' ','T')||'+00:00' WHERE id = NEW.id; END;

CREATE TRIGGER IF NOT EXISTS trg_appeal_created_ts AFTER INSERT ON appeal
WHEN instr(NEW.created_at,'+')=0 AND instr(NEW.created_at,'T')=0
BEGIN UPDATE appeal SET created_at = replace(NEW.created_at,' ','T')||'+00:00' WHERE id = NEW.id; END;

CREATE TRIGGER IF NOT EXISTS trg_history_ts AFTER INSERT ON operation_history
WHEN instr(NEW.moment,'+')=0 AND instr(NEW.moment,'T')=0
BEGIN UPDATE operation_history SET moment = replace(NEW.moment,' ','T')||'+00:00' WHERE id = NEW.id; END;

CREATE TRIGGER IF NOT EXISTS trg_revision_ts AFTER INSERT ON appeal_revision
WHEN instr(NEW.saved_at,'+')=0 AND instr(NEW.saved_at,'T')=0
BEGIN UPDATE appeal_revision SET saved_at = replace(NEW.saved_at,' ','T')||'+00:00' WHERE id = NEW.id; END;

CREATE TRIGGER IF NOT EXISTS trg_command_log_ts AFTER INSERT ON command_log
WHEN instr(NEW.created_at,'+')=0 AND instr(NEW.created_at,'T')=0
BEGIN UPDATE command_log SET created_at = replace(NEW.created_at,' ','T')||'+00:00' WHERE command_id = NEW.command_id; END;

CREATE TRIGGER IF NOT EXISTS trg_schema_migrations_ts AFTER INSERT ON schema_migrations
WHEN instr(NEW.applied_at,'+')=0 AND instr(NEW.applied_at,'T')=0
BEGIN UPDATE schema_migrations SET applied_at = replace(NEW.applied_at,' ','T')||'+00:00' WHERE version = NEW.version; END;

CREATE TRIGGER IF NOT EXISTS trg_import_log_ts AFTER INSERT ON import_log
WHEN instr(NEW.created_at,'+')=0 AND instr(NEW.created_at,'T')=0
BEGIN UPDATE import_log SET created_at = replace(NEW.created_at,' ','T')||'+00:00' WHERE id = NEW.id; END;

CREATE TRIGGER IF NOT EXISTS trg_failure_log_ts AFTER INSERT ON failure_log
WHEN instr(NEW.moment,'+')=0 AND instr(NEW.moment,'T')=0
BEGIN UPDATE failure_log SET moment = replace(NEW.moment,' ','T')||'+00:00' WHERE id = NEW.id; END;

CREATE TRIGGER IF NOT EXISTS trg_finalist_set_ts AFTER INSERT ON finalist_set
WHEN instr(NEW.created_at,'+')=0 AND instr(NEW.created_at,'T')=0
BEGIN UPDATE finalist_set SET created_at = replace(NEW.created_at,' ','T')||'+00:00' WHERE id = NEW.id; END;

CREATE TRIGGER IF NOT EXISTS trg_saved_filter_ts AFTER INSERT ON saved_filter
WHEN instr(NEW.created_at,'+')=0 AND instr(NEW.created_at,'T')=0
BEGIN UPDATE saved_filter SET created_at = replace(NEW.created_at,' ','T')||'+00:00' WHERE code = NEW.code; END;