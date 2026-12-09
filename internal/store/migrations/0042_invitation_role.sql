-- Peran di undangan (Space 1.0.4, canvas 41d6f8ca44ca desain #2 A): an
-- invitation carries the role its holder gets on accepting it, member or
-- kadiv, and in BPH a jabatan (ketua_umum, sekretaris, bendahara) that is
-- given as the BPH custom role of that name. The defaults mean "as before":
-- every invitation made before this migration, pending ones included,
-- still makes an Anggota. A Ketua Umum invitation is always a kadiv one.
-- Additive: 1.0.3 servers never write these columns and keep working on
-- top of them (their invitations are member ones).
--
-- Rollback (by hand, after going back to a 1.0.3 server; pending kadiv or
-- jabatan invitations then become plain member ones):
--   alter table invitations drop column jabatan;
--   alter table invitations drop column role;
--   delete from schema_migrations where name = '0042_invitation_role';
alter table invitations add column role text not null default 'member'
    check (role in ('member', 'kadiv'));
alter table invitations add column jabatan text not null default ''
    check (jabatan in ('', 'ketua_umum', 'sekretaris', 'bendahara'));
alter table invitations add constraint invitations_ketua_umum_kadiv
    check (jabatan <> 'ketua_umum' or role = 'kadiv');
