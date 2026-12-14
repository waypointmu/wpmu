; relaymode.tf -- example config for wpmu's public relay mode.
;
; Run it with:
;   wpmu --headless -f relaymode.tf
;
; It turns wpmu into the public relay used by play.waypointmu.net: a raw
; telnet-over-WebSocket bridge for browser clients plus the admin API, on one
; server. It is a mode of wpmu, not a separate program. Every value below is an
; ordinary tf variable; plain `/set x y` in a startup file is enough.
;
; See waypointmu docs/design/31-web-client.md and wpmu/internal/relay.

; --- the server itself (the existing squatter variables) ---
/set squatter on
/set squatter_bind 0.0.0.0
/set squatter_port 10328
/set squatter_name waypointmu-relay
/set squatter_tls on
/set squatter_cert /etc/wpmu/relay/fullchain.pem
/set squatter_key  /etc/wpmu/relay/privkey.pem

; --- the browser bridge ---
/set relay on
/set relay_bridge on
/set relay_bridge_path /telnet
/set relay_subprotocols telnet.mudstandards.org,telnet

; --- anonymous players (no pairing, no account) ---
/set relay_anonymous on
/set relay_hold_time 600
/set relay_session_ttl 3600
/set relay_max_clients 128
/set relay_max_per_ip 8

; --- which games may be dialed (the SSRF guard still applies) ---
; relay_allow any            (any host:port; private/loopback/metadata are refused)
; or an explicit list:
; /set relay_allow startrekkin.net:1701,mud.example.org:4201
/set relay_allow any
/set relay_allowlist_file /etc/wpmu/relay/allowlist.json

; --- admin ---
/set relay_admin_path /admin
/set relay_auth_file /etc/wpmu/relay/auth.json
; auth.json: {"users":[{"name":"ops","role":"admin","passwordHash":"$2y$10$..."}]}
; Passwords are bcrypt hashes (plaintext is accepted only with relay_allow_local on). Make one with:
;   htpasswd -nBC 10 "" | tr -d ':\n'

; --- player accounts (created and changed by the admin API: /admin/users) ---
/set relay_users_file /var/lib/wpmu/relay/users.json
; how long POST /auth tokens last
/set relay_token_ttl 86400

; --- session caps (also settable at run time by PUT /admin/limits) ---
; /set relay_max_sessions 256
; /set relay_max_per_device 3

; --- state, origins, logging ---
; Behind a reverse proxy, name it so the per-address limits see the player, not the proxy.
; /set relay_trusted_proxies 127.0.0.1/32
/set relay_origin_allow https://play.waypointmu.net
/set relay_log_level info
