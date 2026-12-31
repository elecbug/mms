"""Measure overlapping request intervals in a local Cloud Run request log export."""

import argparse
from collections import Counter, defaultdict
from datetime import datetime, timezone
import json
import re
import sys
from urllib.parse import urlsplit


NS = 1_000_000_000
EPOCH = datetime(1970, 1, 1, tzinfo=timezone.utc)
ROUTES = {
    "/ws": "game",
    "/api/notifications": "notifications",
    "/api/presence": "presence",
    "/api/inbox/events": "streams",
    "/api/restrictions/events": "streams",
    "/api/announcements/events": "streams",
}


def fraction(digits):
    return int((digits or "").ljust(9, "0"))


def timestamp(value):
    match = re.fullmatch(r"(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.(\d{1,9}))?(Z|[+-]\d\d:[0-5]\d)", value)
    if not match:
        raise ValueError("Expected a timestamp with a time zone")
    base, digits, zone = match.groups()
    elapsed = datetime.fromisoformat(base + zone.replace("Z", "+00:00")) - EPOCH
    return (elapsed.days * 86400 + elapsed.seconds) * NS + fraction(digits)


def interval(row):
    node = row["labels"]["instanceId"]
    request = row["httpRequest"]
    url = request["requestUrl"]
    if not isinstance(node, str) or not node.strip() or not isinstance(url, str):
        raise ValueError("Missing instance or URL")
    parsed = urlsplit(url)
    if parsed.scheme and (parsed.scheme not in ("http", "https") or not parsed.netloc):
        raise ValueError("Expected an HTTP request")
    path = parsed.path or ("/" if parsed.netloc else "")
    duration = re.fullmatch(r"(\d{1,12})(?:\.(\d{1,9}))?s", request["latency"])
    if not path.startswith("/") or not duration:
        raise ValueError("Invalid URL or duration")
    start = timestamp(row["timestamp"])
    end = start + int(duration[1]) * NS + fraction(duration[2])
    return node, ROUTES.get(path, "other"), start, end


def measure(rows, start=None, end=None):
    events = defaultdict(list)
    counts, latency, coverage, exclusive = Counter(), Counter(), Counter(), Counter()
    skipped = outside = total = 0
    for row in rows:
        try:
            node, route, left, right = interval(row)
        except (KeyError, TypeError, ValueError):
            skipped += 1
            continue
        if start is not None:
            # Preserve a zero-duration request at the inclusive start.
            if left >= end or (left < start and right <= start):
                outside += 1
                continue
            left, right = max(start, left), min(end, right)
        counts[route] += 1
        latency[route] += right - left
        timeline = events[node]
        if right > left:
            timeline.extend(((left, route, 1), (right, route, -1)))

    # Between neighboring boundaries each active route covers the time
    # once, even if several tabs have requests on the same instance.
    for timeline in events.values():
        active = Counter()
        previous = None
        for at, route, change in sorted(timeline):
            if active and at != previous:
                duration = at - previous
                total += duration
                for name in active:
                    coverage[name] += duration
                if len(active) == 1:
                    exclusive[next(iter(active))] += duration
            active[route] += change
            if not active[route]:
                del active[route]
            previous = at

    return {
        "requests": sum(counts.values()), "instances": len(events),
        "skipped": skipped, "outside": outside, "instance_seconds": total / NS,
        "routes": {
            key: {
                "requests": counts[key], "request_seconds": latency[key] / NS,
                "instance_seconds": coverage[key] / NS, "exclusive_seconds": exclusive[key] / NS,
            } for key in sorted(counts)
        },
    }


def entries(stream):
    first = next((line for line in stream if line.strip()), "")
    if first.lstrip().startswith("["):
        yield from json.loads(first + stream.read())
    else:
        if first:
            yield json.loads(first)
        for line in stream:
            if line.strip():
                yield json.loads(line)


def main():
    parser = argparse.ArgumentParser(description=__doc__ + " Read a JSON array or JSON Lines from standard input.")
    parser.add_argument("--start", help="Inclusive RFC 3339 time with zone")
    parser.add_argument("--end", help="Exclusive RFC 3339 time with zone")
    args = parser.parse_args()
    start = end = None
    if args.start is not None or args.end is not None:
        try:
            start, end = timestamp(args.start), timestamp(args.end)
        except (TypeError, ValueError):
            parser.error("Provide both --start and --end as timestamps with time zones")
        if start >= end:
            parser.error("--end must be later than --start")
    try:
        report = measure(entries(sys.stdin), start, end)
    except (ValueError, RecursionError):
        # An error message from the input parser could include private data.
        parser.error("Invalid input. Use a JSON array or one JSON object per line")
    print(json.dumps(report, indent=2))
    if report["skipped"] or not report["requests"]:
        print("Incomplete coverage. Check skipped rows, filters and the time range.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
