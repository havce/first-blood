# first-blood

Relays CTFd First Blood webhooks to Discord (without creating CTFd awards).

## Config

- `WEBHOOK_SECRET` — CTFd webhook shared secret
- `CTFD_BASE_URL` — CTFd URL
- `CTFD_API_TOKEN` — CTFd API token
- `DISCORD_WEBHOOK_URL` — Discord webhook URL

## Helm

```bash
helm install first-blood oci://ghcr.io/havce/charts/first-blood \
  --set config.ctfdBaseUrl=https://ctf.example.com \
  --set secrets.webhookSecret=... \
  --set secrets.ctfdApiToken=... \
  --set secrets.discordWebhookUrl=...
```
