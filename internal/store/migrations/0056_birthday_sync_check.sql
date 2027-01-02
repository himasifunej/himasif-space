alter table birthday_settings
  add column if not exists sync_check jsonb;
