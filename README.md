# AlertOnDown Go SDK (`github.com/dubeychandan996/alertondown-go`)

Zero-dependency Go SDK for [AlertOnDown.com](https://alertondown.com) — dead-man's-switch cron heartbeats, REST v1 monitors/deploys, and free HTTP/SSL/DNS/RBL/Headers diagnostics.

## Install

```bash
go get github.com/dubeychandan996/alertondown-go@v1.0.0
```

## Dead-Man's-Switch Cron / Kubernetes Job Wrapper (No API Key Required)

```go
hb := alertondown.NewHeartbeat("hb_your_monitor_token")
err := hb.Wrap(ctx, func(ctx context.Context) error {
    // Automatically pings /start, records runtime durationMs on success,
    // or opens an instant /fail incident if an error is returned.
    return runBatchSync(ctx)
})
```

## REST v1 & Free Edge Diagnostics

```go
client := alertondown.NewClient("") // reads ALERTONDOWN_API_KEY
_, _ = client.RecordDeploy(ctx, "Release v3.2.0", "v3.2.0", "production")

// Zero-signup free tools (no API key needed):
headers, _ := client.CheckTool(ctx, "headers", "https://alertondown.com")
```

## Links

- Free Plan (25 Monitors): [alertondown.com](https://alertondown.com)
- Docs: [alertondown.com/docs/api](https://alertondown.com/docs/api)
- Terraform & OpenTofu Provider: [dubeychandan996/terraform-provider-alertondown](https://github.com/dubeychandan996/terraform-provider-alertondown)
