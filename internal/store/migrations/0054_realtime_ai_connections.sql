-- An AI connected or disconnected outside Space (OAuth from ChatGPT or
-- Claude, a revoke on another device, a refresh token reused) wakes the
-- member's own streams, so Pengaturan → Integrasi and Ace say it at once
-- (#133). The payload names the member ("ai:<user id>"); it stays on the
-- server, which sends that member's streams an "ai" event with no content.
-- Only a new connection and an end count: last_used_at changes on every
-- request of an AI and must not wake anyone.
create function space_ai_connection_changed() returns trigger language plpgsql as $$
begin
 perform pg_notify('space_changes','ai:'||new.user_id::text);
 return null;
end;
$$;
create trigger ai_connections_realtime_insert after insert on ai_connections
 for each row execute function space_ai_connection_changed();
create trigger ai_connections_realtime_update after update on ai_connections
 for each row when (old.revoked_at is distinct from new.revoked_at
  or old.expires_at is distinct from new.expires_at
  or old.name is distinct from new.name
  or old.scopes is distinct from new.scopes)
 execute function space_ai_connection_changed();
