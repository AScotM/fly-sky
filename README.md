# Fly Sky

Fly Sky is a Linux CLI aircraft observatory written in Go 1.27. It uses
real ADS-B-derived position data from adsb.lol, defaults to a 100 nautical
mile radius around Vilnius, Lithuania, and can query any geographic center.

## Features

- ICAO/hex identifiers, callsigns, aircraft types, registrations and squawk codes.
- Coordinates, barometric and geometric altitude, ground speed, reported ground track, vertical rate, receiver position age and signal level.
- Local great-circle distance and initial bearing calculations in nautical miles.
- Geographic, callsign, aircraft type, altitude, ground and airborne filters.
- Aircraft type and source summaries, movement counts and traffic statistics.
- Deterministic sorting, deduplication and missing/stale position detection.
- One-shot, watch, JSON and NDJSON output; offline JSON input for testing.
- Graceful interruption, bounded HTTP responses, timeouts and quota backoff.
- Standard library only, no account required for basic API access.

## Build and installation

```bash
make check
make
./flysky --version
sudo make install
```

Or build directly:

```bash
go build -trimpath -o flysky .
```

## Usage

```bash
./flysky
./flysky --radius 50 --sort altitude
./flysky --lat 54.6872 --lon 25.2797 --radius 100 --airborne
./flysky --min-alt 10000 --sort speed --limit 15
./flysky --callsign LOT --type B
./flysky --ground
./flysky --json
./flysky --watch --interval 5m
./flysky --watch --interval 5m --samples 5 --json > observations.ndjson
```

Use `./flysky --help` for all options. Coordinates are geographic degrees
and radius is in nautical miles; all default queries use a Vilnius
city-center reference point, not your personal location.
The search circle may extend across international borders.
The maximum API radius is 250 nautical miles.

## Rate limits and network

The public adsb.lol API currently allows 500 daily requests per IP without
a key. Fly Sky uses one request per sample, defaults to 5-minute
watch intervals (288 per 24 hours), and enforces a 3-minute minimum
interval without a key. Other apps or parallel instances sharing the IP
can consume the same quota; avoid running multiple pollers.

An API key, if available, may be supplied in the FLYSKY_API_KEY environment
variable. Keyed watch intervals can be as short as one minute, but use
an interval consistent with the actual daily quota associated with the key.
The key is sent only in the HTTPS request header and never printed in reports.
HTTP redirects are not followed. Fly Sky honors valid Retry-After headers
on rate-limited or temporarily unavailable responses and backs off on
repeated failures. Ctrl+C or SIGTERM interrupts waiting and fetching.

The API response is bounded to 16 MiB. No account data, keys or aircraft
history are stored by Fly Sky. Redirect output only when you want to keep it.

API and license documentation:
- https://www.adsb.lol/docs/open-data/api
- https://api.adsb.lol/docs
- https://www.adsb.lol/docs/open-data/free-adsb-api

## Reading the report

The query covers observed aircraft only. Receiver coverage, telemetry
quality and API data availability vary. An empty response does not imply
empty airspace. Aircraft reported outside the requested radius, without
valid coordinates or identity, or with a reported position age exceeding
two minutes are excluded by default. Unknown position age is retained
and flagged separately.

A leading tilde on a hex identifier denotes a non-ICAO identifier from the
feed; it is not converted into an ICAO address.
A barometric altitude of "ground" is treated as ground status, not zero
feet. Missing information is displayed as "-" and preserved as null in JSON.
The reported track is direction of travel, not necessarily aircraft heading.
Distances and bearings are relative to the configured center, using a
spherical Earth model. Altitude and speed use feet and knots; vertical rate
is feet per minute. Climbing and descending are defined as reported vertical
rates above +250 and below -250 ft/min; all other reported rates are level.
Mean altitude uses aircraft reported airborne with known barometric altitude.
Mean speed includes all matching aircraft with a known ground speed.
All summary statistics are computed before the display row limit.

Watch changes mean observed IDs entering or leaving the filtered results
relative to the previous successful snapshot; they do not prove takeoff,
landing, or flight completion. A failed request never becomes an empty sample.
The terminal output appends reports instead of clearing the terminal.

Fly Sky is an informational software tool, not suitable for flight navigation,
air traffic control or any safety-critical decision.

## Offline validation

The repository includes a synthetic fixture rather than a captured live
aircraft dataset. It uses the same JSON shape as the API:

```bash
./flysky --input testdata/sample.json
./flysky --input testdata/sample.json --json
go test -cover ./...
go vet ./...
```

The 1.0.0 release was compiled with Go 1.27, tested with a synthetic
fixture and successfully queried the live adsb.lol Vilnius endpoint.
Long-running watch behavior has not been tested against the live service.

## License

Fly Sky source code: GNU General Public License, version 3 (GPLv3).

Aircraft data: adsb.lol, Open Database License (ODbL) 1.0. The source code
license does not replace the data license. Keep attribution to adsb.lol
and comply with applicable ODbL terms when publishing derived datasets.
