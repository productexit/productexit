-- Admin audit search (launch-readiness F-7).
-- actor_id and action are the filters that would otherwise read the whole log.
-- (entity, entity_id) already has audit_log_entity_idx. Newest-first pages
-- follow the primary key, which is also enough for a created_at bound because
-- ids are assigned in time order.
CREATE INDEX audit_log_actor_idx ON audit_log (actor_id, id DESC) WHERE actor_id IS NOT NULL;

CREATE INDEX audit_log_action_idx ON audit_log (action, id DESC);
