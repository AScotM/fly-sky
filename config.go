package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"time"
)

const version = "1.0.0"
const apiBase = "https://api.adsb.lol"

type Config struct {
	Latitude       float64
	Longitude      float64
	Radius         int
	Timeout        time.Duration
	Interval       time.Duration
	MaxAge         time.Duration
	Watch          bool
	MaxSamples     int
	JSON           bool
	NoColor        bool
	Limit          int
	Sort           string
	Flight         string
	AircraftType   string
	Airborne       bool
	Ground         bool
	MinAltitude    float64
	MaxAltitude    float64
	MinAltitudeSet bool
	MaxAltitudeSet bool
	Input          string
	APIKey         string
	Help           bool
	Version        bool
}

func parseConfig(args []string, out io.Writer) (Config, error) {
	var c Config
	f := flag.NewFlagSet("flysky", flag.ContinueOnError)
	f.SetOutput(out)
	f.Float64Var(&c.Latitude, "lat", 54.6872, "Center latitude (default Vilnius)")
	f.Float64Var(&c.Longitude, "lon", 25.2797, "Center longitude (default Vilnius)")
	f.IntVar(&c.Radius, "radius", 100, "Search radius in nautical miles, 1–250")
	f.DurationVar(&c.Timeout, "timeout", 15*time.Second, "HTTP request timeout")
	f.DurationVar(&c.Interval, "interval", 5*time.Minute, "Delay between watch requests")
	f.DurationVar(&c.MaxAge, "max-age", 2*time.Minute, "Maximum reported position age; 0 disables")
	f.BoolVar(&c.Watch, "watch", false, "Repeat observations until interrupted")
	f.IntVar(&c.MaxSamples, "samples", 0, "Maximum watch requests, 0 means unlimited")
	f.BoolVar(&c.JSON, "json", false, "JSON report; NDJSON in watch mode")
	f.BoolVar(&c.NoColor, "no-color", false, "Disable terminal colors")
	f.IntVar(&c.Limit, "limit", 0, "Limit displayed aircraft, 0 means all")
	f.StringVar(&c.Sort, "sort", "distance", "Sort by distance, altitude, speed, callsign or ICAO")
	f.StringVar(&c.Flight, "callsign", "", "Case-insensitive callsign prefix")
	f.StringVar(&c.AircraftType, "type", "", "Case-insensitive aircraft type prefix")
	f.BoolVar(&c.Airborne, "airborne", false, "Only aircraft known to be airborne")
	f.BoolVar(&c.Ground, "ground", false, "Only aircraft reported on ground")
	f.Float64Var(&c.MinAltitude, "min-alt", -2000, "Minimum known barometric altitude in feet")
	f.Float64Var(&c.MaxAltitude, "max-alt", 100000, "Maximum known barometric altitude in feet")
	f.StringVar(&c.Input, "input", "", "Read an offline API response JSON file")
	f.BoolVar(&c.Version, "version", false, "Print version")
	f.Usage = func() {
		fmt.Fprintln(out, "Fly Sky - ADS-B aircraft observatory")
		fmt.Fprintln(out, "Usage: flysky [options]")
		f.PrintDefaults()
	}
	c.APIKey = strings.TrimSpace(os.Getenv("FLYSKY_API_KEY"))
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			c.Help = true
			return c, nil
		}
		return c, err
	}
	if c.Version {
		return c, nil
	}
	f.Visit(func(fl *flag.Flag) {
		switch fl.Name {
		case "min-alt":
			c.MinAltitudeSet = true
		case "max-alt":
			c.MaxAltitudeSet = true
		}
	})
	if f.NArg() != 0 {
		return c, errors.New("unexpected positional arguments")
	}
	if !finite(c.Latitude) || c.Latitude < -90 || c.Latitude > 90 {
		return c, errors.New("latitude must be between -90 and 90")
	}
	if !finite(c.Longitude) || c.Longitude < -180 || c.Longitude > 180 {
		return c, errors.New("longitude must be between -180 and 180")
	}
	if c.Radius < 1 || c.Radius > 250 {
		return c, errors.New("radius must be between 1 and 250 nm")
	}
	if c.Timeout < time.Second || c.Timeout > 2*time.Minute {
		return c, errors.New("timeout must be between 1s and 2m")
	}
	if c.MaxAge < 0 || c.MaxAge > 24*time.Hour {
		return c, errors.New("max-age must be between 0 and 24h")
	}
	if c.Interval < time.Minute || c.Interval > 24*time.Hour {
		return c, errors.New("interval must be between 1m and 24h")
	}
	if c.Watch && c.APIKey == "" && c.Interval < 3*time.Minute {
		return c, errors.New("keyless watch interval must be at least 3m to respect the daily API quota")
	}
	if c.MaxSamples < 0 || (!c.Watch && c.MaxSamples != 0) {
		return c, errors.New("samples must be nonnegative and requires --watch")
	}
	if c.Watch && c.Input != "" {
		return c, errors.New("--input cannot be used with --watch")
	}
	if c.Limit < 0 || c.Limit > 100000 {
		return c, errors.New("limit must be between 0 and 100000")
	}
	c.Sort = strings.ToLower(c.Sort)
	switch c.Sort {
	case "distance", "altitude", "speed", "callsign", "icao":
	default:
		return c, errors.New("invalid sort order")
	}
	if c.Airborne && c.Ground {
		return c, errors.New("--airborne and --ground are mutually exclusive")
	}
	if c.Ground && (c.MinAltitudeSet || c.MaxAltitudeSet) {
		return c, errors.New("altitude filters cannot be combined with --ground")
	}
	if !finite(c.MinAltitude) || !finite(c.MaxAltitude) || c.MinAltitude > c.MaxAltitude {
		return c, errors.New("altitude bounds must be finite and ordered")
	}
	c.Flight = strings.ToUpper(strings.TrimSpace(c.Flight))
	c.AircraftType = strings.ToUpper(strings.TrimSpace(c.AircraftType))
	return c, nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
