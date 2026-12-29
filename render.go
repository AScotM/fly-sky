package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"
)

type output struct {
	w     io.Writer
	err   error
	color bool
}

func (o *output) print(f string, a ...any) {
	if o.err == nil {
		_, o.err = fmt.Fprintf(o.w, f, a...)
	}
}
func (o *output) paint(s, c string) string {
	if !o.color {
		return s
	}
	return "\033[" + c + "m" + s + "\033[0m"
}
func (o *output) heading(s string) {
	o.print("\n%s\n%s\n", o.paint(s, "1;36"), strings.Repeat("-", 96))
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return '?'
		}
		return r
	}, s)
}

func clipped(s string, n int) string {
	s = clean(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func label(s string) string {
	if s == "" {
		return "-"
	}
	return clean(s)
}
func optional(v *float64, format string) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf(format, *v)
}
func ts(t *time.Time) string {
	if t == nil {
		return "unavailable"
	}
	return t.UTC().Format(time.RFC3339)
}

func altitudeText(a Aircraft) string {
	if a.State == "ground" {
		return "GND"
	}
	return optional(a.AltitudeFeet, "%.0f")
}

type countItem struct {
	Name  string
	Count int
}

func counts(m map[string]int, limit int) []countItem {
	out := make([]countItem, 0, len(m))
	for k, v := range m {
		out = append(out, countItem{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func render(w io.Writer, r Report, c Config) error {
	terminal := false
	if f, ok := w.(*os.File); ok {
		if info, err := f.Stat(); err == nil {
			terminal = info.Mode()&os.ModeCharDevice != 0
		}
	}
	o := output{w: w, color: terminal && !c.NoColor && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"}
	o.print("\n%s\n%s\n", o.paint("FLY SKY  /  ADS-B Aircraft Observatory  /  v"+r.Version, "1;36"), strings.Repeat("=", 96))
	o.print("Source          %s | %s | %s\n", r.Source, r.SourceLicense, r.Mode)
	o.print("Collected UTC   %s\n", r.CollectedAt.Format(time.RFC3339))
	o.print("Provider UTC    %s\n", ts(r.ProviderTime))
	o.print("Center          %.4f, %.4f  |  %.0f km / %d nm\n", r.Latitude, r.Longitude, float64(r.RadiusNM)*1.852, r.RadiusNM)
	s := r.Statistics
	o.heading("AIRSPACE SUMMARY")
	o.print("Matched aircraft    %-7d  Airborne   %-7d  Ground    %-7d  Unknown %d\n", s.Aircraft, s.Airborne, s.Ground, s.UnknownState)
	o.print("Mean altitude       %-12s  Mean speed  %-12s\n", optional(s.MeanAltitudeFeet, "%.0f ft"), optional(s.MeanSpeedKnots, "%.1f kt"))
	o.print("Nearest             %-12s  Farthest    %-12s\n", optional(s.NearestNM, "%.1f nm"), optional(s.FarthestNM, "%.1f nm"))
	o.print("Vertical movement   %d climbing / %d descending / %d level / %d unknown\n", s.Climbing, s.Descending, s.Level, s.UnknownVerticalRate)
	if r.Changes != nil {
		o.print("Since last sample   %d newly observed / %d no longer observed / %d continuing\n", r.Changes.NewlyObserved, r.Changes.NoLongerObserved, r.Changes.Continuing)
	}
	o.heading(fmt.Sprintf("AIRCRAFT  (%d of %d matched)", r.Selection.Displayed, r.Selection.Matched))
	o.print("%-8s %-10s %-7s %9s %8s %7s %8s %7s %8s %8s\n", "HEX", "CALLSIGN", "TYPE", "ALT FT", "SPD KT", "TRK °", "DIST NM", "BRG °", "SQWK", "RATE FPM")
	for _, a := range r.Aircraft {
		o.print("%-8s %-10s %-7s %9s %8s %7s %8s %7s %8s %8s\n",
			clipped(a.ICAO, 8), clipped(label(a.Callsign), 10), clipped(label(a.Type), 7),
			altitudeText(a), optional(a.SpeedKnots, "%.0f"), optional(a.TrackDegrees, "%.0f"),
			fmt.Sprintf("%.1f", a.DistanceNM), optional(a.BearingDegrees, "%.0f"),
			clipped(label(a.Squawk), 8), optional(a.VerticalRateFPM, "%+.0f"))
	}
	if len(r.Aircraft) == 0 {
		o.print("No aircraft matched the selection.\n")
	}
	o.heading("AIRCRAFT TYPES AND POSITION SOURCES")
	o.print("  Aircraft type                 Count\n")
	for _, v := range counts(s.Types, 10) {
		o.print("  %-24s %5d\n", clipped(v.Name, 24), v.Count)
	}
	o.print("\n  Reported source type          Count\n")
	for _, v := range counts(s.Sources, 10) {
		o.print("  %-24s %5d\n", clipped(v.Name, 24), v.Count)
	}
	o.heading("DATA QUALITY")
	q := r.Selection
	o.print("Received %d | missing/invalid position %d | invalid identity %d | outside radius %d\n", q.Received, q.InvalidPosition, q.InvalidIdentity, q.OutsideRadius)
	o.print("Stale position %d | duplicates %d | filtered %d | unknown position age %d\n", q.StalePosition, q.Duplicates, q.Filtered, s.UnknownPositionAge)
	for _, warning := range r.Warnings {
		o.print("%s %s\n", o.paint("[INFO]", "33"), clean(warning))
	}
	o.print("Data attribution: adsb.lol (ODbL 1.0). Not suitable for navigation or safety-critical use.\n\n")
	return o.err
}
