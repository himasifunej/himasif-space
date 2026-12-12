-- Gemini's custom connectors register with Dynamic Client Registration as
-- client_name "Google" and come back to oauth-redirect.googleusercontent.com
-- (#134). Space now calls such a client Gemini (oauthClientName); the
-- connections made before are renamed the same way, so Pengaturan →
-- Integrasi and Riwayat show Gemini and its mark, and what they do next is
-- recorded "lewat Gemini". Entries already in the audit log keep the name
-- they were written with.
update ai_connections c
set name = 'Gemini', agent = 'gemini'
from oauth_clients o
where c.client_id = o.client_id
  and c.kind = 'oauth'
  and position('gemini' in lower(o.client_name)) = 0
  and (exists (select 1 from unnest(o.redirect_uris) ru
               where lower(ru) like 'https://oauth-redirect.googleusercontent.com/%')
       or lower(o.client_uri) like 'https://gemini.google.com/%'
       or lower(o.client_uri) = 'https://gemini.google.com');
