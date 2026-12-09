-- Siapkan divisi (1.0.4): the kadiv's test message to the division's
-- WhatsApp group, and alerts when a division's bot drops out.
--
-- test_message_sent_at is when the kadiv last queued the fixed test text
-- to the mapped group (POST /api/whatsapp/{id}/test-message), with the
-- outbox row that carries it so its delivery can be shown. Mapping another
-- group clears both: the test belongs to the group it reached.
--
-- wa_alerts records a connection that went from connected to needing a new
-- scan (logged out, banned, replaced) or to a failure, while its division
-- still wanted it on. One open alert per connection; it is resolved when
-- the connection is connected again. The kadiv(s) are told in the app.
--
-- Additive and reversible:
--   drop table wa_alerts;
--   alter table wa_groups drop column test_message_outbox_id, drop column test_message_sent_at;
alter table wa_groups add column test_message_sent_at timestamptz;
alter table wa_groups add column test_message_outbox_id uuid references wa_outbox(id);

create table wa_alerts (
 id uuid primary key,
 connection_id uuid not null references wa_connections(id),
 period_id uuid not null,
 division_id uuid not null,
 status text not null,
 reason text not null default '',
 raised_at timestamptz not null,
 resolved_at timestamptz,
 foreign key(period_id,division_id) references period_divisions(period_id,division_id)
);
create unique index wa_alerts_open on wa_alerts(connection_id) where resolved_at is null;
create index wa_alerts_period on wa_alerts(period_id, raised_at desc);
