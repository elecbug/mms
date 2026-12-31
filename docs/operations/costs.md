# Diagnosing Cloud Run costs with few players

[Deployment](../cloud-run.md) · **English** · [한국어](costs.kr.md) · [Serving revisions](rollout.md) · [Notification checks](../api/notifications.md) · [Connection exercise](connections.md)

A single visitor can keep a request open. Under [request-based billing](https://docs.cloud.google.com/run/docs/configuring/billing-settings), a minimum of zero lets the service scale down when work ends. An instance handling a request is still active throughout that request. A low player count alone says little about the duration.

## Identify the charged work

1. Choose a project, region, service, time zone and a completed interval. Compare the same hours across days. Check [Billing reports](https://docs.cloud.google.com/billing/docs/how-to/reports) by service and SKU. Separate Cloud Run compute and requests from builds, images, networking and Firestore. Check credits, discounts, free usage and taxes before reconciling a bill.
2. Inspect all [revisions receiving traffic](rollout.md). Check their CPU billing mode, minimums, CPU, memory, concurrency and timeout. A full [helper deployment](commands.md#full-deployment) requests `--cpu-throttling`, one CPU, 512 MiB, minimum zero, maximum three, concurrency 80 and a 3,600-second timeout. Source-only and image updates preserve the existing mode.
3. In Metrics Explorer, filter `cloud_run_revision` by service and location. Sum delta values across time and revisions for the interval. Use [Cloud Run metrics](https://docs.cloud.google.com/monitoring/api/metrics_gcp_p_z) and keep the units below. A rate chart needs integration over time before comparison.
4. Inspect [request logs](https://docs.cloud.google.com/run/docs/logging) for the same service. Allow for in-flight requests, ingestion delay and logging exclusions. Include requests starting up to 65 minutes before the interval, then clip their durations to the interval. Avoid exporting raw logs or sharing URLs, identifiers, cookies or message contents.

| Metric under `run.googleapis.com/` | What to compare |
| --- | --- |
| `container/billable_instance_time` | Billable instance seconds. Divide by 3,600 for instance hours. Concurrent instances can exceed elapsed wall time. |
| `container/cpu/allocation_time` | Allocated vCPU seconds. CPU utilization alone misses waiting time. |
| `container/memory/allocation_time` | Allocated GiB seconds. Use the measured series even if all revisions have the same memory setting. |
| `request_count` | Requests by revision and response class. Read alongside duration. |

For a gross estimate multiply the CPU and memory totals by their respective regional unit prices for that billing mode, date and currency. Add them and divide by the number of days. [Cloud Run pricing](https://cloud.google.com/run/pricing) and the [SKU catalog](https://docs.cloud.google.com/billing/docs/reference/rest/v1/services.skus/list) explain the rates. This calculation covers only allocated CPU and memory.

## Find long requests

In Logs Explorer select the time range and replace the two resource labels if needed. This filter selects the previous browser's notification subscriptions.

```text
resource.type="cloud_run_revision"
resource.labels.service_name="multiminesweeper"
resource.labels.location="asia-northeast3"
log_id("run.googleapis.com/requests")
httpRequest.requestUrl=~"^https?://[^/]+/api/(inbox|announcements|restrictions)/events([?]|$)"
```

- Look for `httpRequest.latency` clustering around the service timeout. Repeat with the last line matching `/ws`, `/api/notifications` and `/api/presence` separately. Lobby checks and game connections serve different purposes.
- For each instance use `timestamp` as the request start and add latency for the end. Merge overlapping intervals **on that instance** before summing across instances. Two 60-minute requests on one instance starting 10 minutes apart cover 70 minutes. On separate instances they cover 120 instance minutes.
- Intersect the merged notification windows with game windows before attributing time. As a second check, exclude all periods with a game connection anywhere in the service or a [presence request](../architecture/presence.md) in the previous 90 seconds. A remaining long interval suggests work outlasting the visible page. Missing presence alone cannot establish a disconnect.
- Compare coverage with the billable metric. Startup, billing rounding, incomplete logs and unrelated traffic cause differences. Overlap measures exposure. It cannot establish the exact savings from a change.

## What changed

[Cloud Run documents](https://docs.cloud.google.com/run/docs/troubleshooting) that an HTTP/1.1 disconnect can go unreported to the container. The previous client closed its stream when hidden, while the application could continue sending heartbeat lines until timeout. The server now stops all three legacy subscriptions after **30 seconds** in Cloud Run mode. Old tabs may still reconnect repeatedly. Reload them from the lobby.

The current browser sends one short JSON request after each interval. A visible page checks every four seconds, then every 15 seconds after two minutes without pointer or keyboard input. Hiding the page stops checks. Resuming starts a fresh visit. [Game WebSockets](https://docs.cloud.google.com/run/docs/triggering/websockets), chat and reconnects keep their own schedules. A [presence refresh](../architecture/presence.md) can use the next notification request if it falls within four seconds of the 30-second heartbeat. A separate timer covers missed requests.

| Steady conditions, one visible tab | Approximate checks per hour | Quiet member document reads per hour |
| --- | ---: | ---: |
| Active throughout | 900 | 4,500 |
| Already idle throughout | 240 | 1,200 |
| Hidden throughout | 0 | 0 |

These estimates ignore latency, retries, first reads and extra actions. A [quiet member check](../architecture/notifications.md#visible-checks) reads five documents. A server needs two storage calls to discover and read them, then one while the paths are known. Visitor and guest checks usually read one and two documents respectively. Compare [Firestore read charges](https://firebase.google.com/docs/firestore/pricing), request counts and latency as well as compute time.

**Delivery trade-off.** A banner or access change can appear only after the next successful check. A page that leaves before checking again may miss a live post for current visitors. For maintenance, allow time for several checks with a [timed announcement](../architecture/notifications.md#a-timed-maintenance-example). Use a standard announcement to reach offline members. Server-side enforcement continues on requests.

## Verify a release

- First check the serving revision and browser asset version. A new client contacting an old revision can get a 404 for `POST /api/notifications`. Check traffic splits and use the [release guide](rollout.md) before interpreting results.
- In browser network tools, verify completed JSON requests, a pause when hidden and an immediate check on return. A game can keep `/ws` open. Test a gift, an announcement withdrawal and a restriction change.
- After older requests have drained, compare equivalent windows for long subscriptions, billable instance seconds, allocations, request errors and Firestore reads. If the long intervals remain, identify the actual route and receiving revision before changing resource limits or game timeouts.
