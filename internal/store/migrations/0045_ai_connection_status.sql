-- Buat token, alur A (canvas 5bfe8399a67b, desain 9 dan 10): which AI a
-- connection is for, so the list shows its logo and the right help, and the
-- last time Space refused it and why, so the member sees "Ditolak: izin
-- kurang" next to it instead of only the AI knowing. Additive: older
-- servers ignore the columns and their inserts take the defaults.
alter table ai_connections
    add column agent text not null default '' check (agent in ('', 'muse', 'claude', 'chatgpt', 'gemini', 'other')),
    add column last_refused_at timestamptz,
    add column last_refused_reason text not null default '' check (length(last_refused_reason) <= 40),
    add column last_refused_detail text not null default '' check (length(last_refused_detail) <= 80);
