-- An offer that starts a negotiation is its own thread. Services set thread_id
-- explicitly; this keeps a row inserted any other way (tests, scripts, seeds)
-- valid instead of failing the NOT NULL from 028.

CREATE FUNCTION offers_default_thread() RETURNS trigger AS $$
BEGIN
    IF NEW.thread_id IS NULL THEN
        NEW.thread_id := NEW.id;
    END IF;
    IF NEW.expires_at IS NULL AND NEW.status = 'pending' THEN
        NEW.expires_at := now() + interval '7 days';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER offers_default_thread BEFORE INSERT ON offers
    FOR EACH ROW EXECUTE FUNCTION offers_default_thread();
