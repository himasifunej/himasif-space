-- Nama jargon of a period (#132): HIMASIF names each board after the jargon
-- voted at its first big meeting ("Astra Viva, Viva Fortis!" for
-- 2025/2026), not a "kabinet". BPH fills it in Space whenever it is
-- decided; empty means not yet. Pengetahuan and the AI brief show it as
-- "HIMASIF <jargon> <label>".
alter table periods add column jargon text not null default '' check (length(jargon) <= 80);
