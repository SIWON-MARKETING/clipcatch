# ClipCatch Fleet - standalone deployment packet

Status: SOURCE PREPARED ONLY. No shell access to the company's server, Cloudflare account or GitHub secret-write settings is available through the linked GitHub tools. The live host, DNS and existing owned.siwonai.ai containers have not been altered. Do not treat this as a successful server connection.

## Steps required on the authorized host

1. Place reviewed app.py at /opt/clipcatch-fleet/app.py (root-owned, read-only), and install the dedicated systemd unit from clipcatch-fleet.service. Use a dedicated non-login clipcatch-fleet Unix account.
2. Generate two distinct strong random tokens using the company's approved secret-management method and install /etc/clipcatch-fleet/fleet.env as root-owned mode 0600 using the included example. Keep CLIPCATCH_FLEET_STABLE_ENABLED=0.
3. Give /var/lib/clipcatch-fleet owner clipcatch-fleet and mode 0700. Only after approval: systemctl daemon-reload and systemctl enable --now clipcatch-fleet.
4. Verify the hub listens on LOOPBACK 127.0.0.1:18991 only; an unauthenticated GET /v1/events and POST /v1/commands MUST return HTTP 401.
5. Add an isolated Cloudflare Tunnel public HTTPS hostname (proposed, not provisioned: updates.siwonai.ai). Forward HTTPS to the service's HTTP 127.0.0.1:18991. The existing owned.siwonai.ai and its Cloudflare Access and production Docker stack must stay separate.
6. In the organization's GitHub Actions secrets, configure CLIPCATCH_FLEET_HUB_URL (HTTPS URL ending /v1/commands) and CLIPCATCH_FLEET_ADMIN_TOKEN. Do not store either in code or chat.
7. On the first approved test PC, provision CLIPCATCH_FLEET_EVENTS_URL (HTTPS ending /v1/events) and CLIPCATCH_FLEET_AGENT_TOKEN securely for the Preview process. It will not connect at all unless both exist.
8. Publish a NEXT VERSION of the Preview verified release, then explicitly approve a fleet command on the main branch. Test one PC first, then several PCs: running downloads must not be interrupted, release/channel/checksum/executable identity must match, app must relaunch, old files must survive.
9. Implement per-device receipts, credential rotation and rollback verification before enabling the stable channel on any PC.

## Current limitations

GitHub source edits and automated CI are possible, but the linked GitHub connector cannot deploy an always-on server, set organization Actions secrets, change Cloudflare DNS or Tunnel settings, or install Windows enrollment on company PCs. Admin access is essential for those external steps. No fictitious hostname, API token or connection success may be assumed.

The hub is a Python standard-library service. Run offline QA:
python3 -m unittest discover -s tools/fleet-hub -p test_*.py -v

This service is deliberately separate from the production owned.siwonai.ai stack, which uses an Access-protected deployment with distinct operator approvals. No edits to that repository or its servers are required for Preview testing.
