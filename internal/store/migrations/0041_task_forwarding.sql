-- Meneruskan tugas ke periode baru (PRD PER-06, AC-11): a manager of the
-- new period forwards an unfinished task explicitly, with a new PJ. The
-- new task records where it came from (task and period); the origin row is
-- not changed, so its PJ and progress stay as they were, and it reads as
-- forwarded through this link. A task is forwarded at most once (the unique
-- index). Additive: older servers never write these columns.
alter table tasks add column forwarded_from_task_id uuid;
alter table tasks add column forwarded_from_period_id uuid;
alter table tasks add constraint tasks_forwarded_from
    foreign key (forwarded_from_task_id, forwarded_from_period_id) references tasks(id, period_id);
alter table tasks add constraint tasks_forwarded_from_both
    check ((forwarded_from_task_id is null) = (forwarded_from_period_id is null));
alter table tasks add constraint tasks_forwarded_other_period
    check (forwarded_from_period_id is null or forwarded_from_period_id <> period_id);
create unique index tasks_forwarded_once on tasks(forwarded_from_task_id) where forwarded_from_task_id is not null;
