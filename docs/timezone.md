# Time and timezone

Console timestamps follow the signed-in user's timezone. Fixed wall-clock values do not: a date or datetime is stored and shown as written. Tell the two apart by how the value is stored, not by whether the field name ends in `_at`, and not by whether the text includes a clock time.

Supported display and filter zones are `UTC` and `Asia/Shanghai`. The UI catalog in `resources/js/lib/timezone.ts` must match `clocktz.Supported`; `go test ./tests/lint` checks that. A user preference wins; otherwise the workspace `default_timezone` from Settings is used.

## Instants and fixed wall-clock values

| Kind | Typical storage | Stored as | Shown as | Range filter |
|------|-----------------|-----------|----------|--------------|
| Instant | `timestamp` column, `time.Time` | UTC moment, JSON like `2026-12-19T02:00:00Z` | `formatDateTime` / `useFormatDateTime` in the user's zone | Wall times plus `tz`; server uses `clocktz.WhereRange` |
| Fixed wall clock | `string`, value `YYYY-MM-DD` or `YYYY-MM-DD HH:mm:ss` (minutes are fine too) | The date or datetime as given, no UTC conversion | The same text | Compare the stored text; do not send it through `WhereRange` or the user's `tz` |

Examples of instants: `created_at`, `paid_at`, `published_at`, `expires_at`.

Examples of fixed wall-clock values:

- Date only: dashboard and API-usage `day` (UTC calendar day), payment-statement `day` (Beijing-time bill day)
- With a clock time: trade and finish times on a channel statement, kept as the bill's own `YYYY-MM-DD HH:mm:ss` text

A clock time does not by itself mean the value follows the user's timezone. An offset-free datetime string stays the same when the user switches zones.

`due_at` on tasks is named like an instant and stored in a `timestamp` column. The form still picks a `YYYY-MM-DD` date; the server writes that date at `00:00:00` UTC. Treat the column type as the source of truth.

Plan deadlines (`trial_ends_at`, `plan_expires_at`) are instants. The form sends a calendar day plus `tz`; the server stores the UTC instant when that local day ends.

## Display

Pages that show an instant call `useFormatDateTime()`. Switching timezone reformats those values.

Pages that show a fixed wall-clock value print the stored string. Do not pass `YYYY-MM-DD` or `YYYY-MM-DD HH:mm:ss` through `formatDateTime`: that helper treats offset-free text as an instant.

CSV downloads of operation and security logs write instants as UTC RFC 3339. API JSON uses the same UTC timestamps the models already return.

## List range filters

`DateRangePicker` writes `YYYY-MM-DD`. `DateTimeRangePicker` writes `YYYY-MM-DDTHH:mm`. Neither control embeds a timezone: the values are wall-clock text.

When the filtered column is an instant, the list request also sends the current timezone as a fixed `tz` query value:

```ts
useListQuery(path, { from, to, … }, { fixed: { tz: timezone } });
```

The server reads `from` / `to` in that zone with `clocktz.DateRange` and narrows a timestamp column with `clocktz.WhereRange`. Date-only bounds include the whole local day. Minute bounds include that minute. Unknown `tz` values fall back to UTC. `DateRange` can also read `YYYY-MM-DD HH:mm:ss`; that is a bound for an instant column, and it does not make a fixed wall-clock column follow the user's zone.

One list may filter several instant columns. Give each range its own query keys (`from`/`to`, `paid_from`/`paid_to`, …), bind one picker per pair, and call `WhereRange` once per column with the same `tz`. The ranges combine with AND.

A fixed wall-clock column is compared as stored. Use the same format on the filter: a date against a date, or `YYYY-MM-DD HH:mm:ss` against the same shape of string.

## Adding a field

1. Decide whether the value is a moment or a fixed wall-clock value.
2. Store a moment as UTC `timestamp` / `time.Time`. Store a fixed wall-clock value as `YYYY-MM-DD` or `YYYY-MM-DD HH:mm:ss` text, exactly as given.
3. Show a moment with `formatDateTime`. Show a fixed wall-clock value as the stored string.
4. For a moment range on a list, reuse `DateTimeRangePicker` (or `DateRangePicker`), send `tz`, and filter with `WhereRange`.
5. Leave fixed wall-clock values, external bill days, bank days, and statement clock times on their own calendar and clock.
