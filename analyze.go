package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

func validPosition(a RawAircraft) bool {
	return a.Latitude != nil && a.Longitude != nil && finite(*a.Latitude) && finite(*a.Longitude) &&
		*a.Latitude >= -90 && *a.Latitude <= 90 && *a.Longitude >= -180 && *a.Longitude <= 180
}

func validIdentity(s string) bool {
	s = strings.TrimPrefix(s, "~")
	if len(s) != 6 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func number(v *float64) *float64 {
	if v == nil || !finite(*v) {
		return nil
	}
	return v
}

func nonnegative(v *float64) *float64 {
	if v == nil || !finite(*v) || *v < 0 {
		return nil
	}
	return v
}

func angle(v *float64) *float64 {
	if v == nil || !finite(*v) || *v < 0 || *v > 360 {
		return nil
	}
	n := math.Mod(*v, 360)
	return &n
}

func status(a RawAircraft) string {
	if a.Altitude.Ground {
		return "ground"
	}
	if number(a.Altitude.Feet) != nil {
		return "airborne"
	}
	return "unknown"
}

func providerTime(v *float64) *time.Time {
	if v == nil || !finite(*v) || *v <= 0 || *v > 253402300799000 {
		return nil
	}
	n := int64(*v)
	if n < 100000000000 {
		n *= 1000
	}
	t := time.UnixMilli(n).UTC()
	return &t
}

func normalize(raw RawAircraft, c Config) (Aircraft, string) {
	hex := strings.ToLower(strings.TrimSpace(raw.Hex))
	if !validIdentity(hex) {
		return Aircraft{}, "identity"
	}
	if !validPosition(raw) {
		return Aircraft{}, "position"
	}
	d, b := distanceBearing(c.Latitude, c.Longitude, *raw.Latitude, *raw.Longitude)
	if d > float64(c.Radius)+.001 {
		return Aircraft{}, "radius"
	}
	age := nonnegative(raw.PositionAge)
	if c.MaxAge > 0 && age != nil && *age > c.MaxAge.Seconds() {
		return Aircraft{}, "stale"
	}
	return Aircraft{
		ICAO: hex, Callsign: strings.ToUpper(strings.TrimSpace(raw.Flight)),
		Registration: strings.TrimSpace(raw.Registration), Type: strings.ToUpper(strings.TrimSpace(raw.AircraftType)),
		Description: strings.TrimSpace(raw.Description), Latitude: *raw.Latitude, Longitude: *raw.Longitude,
		DistanceNM: d, BearingDegrees: b, State: status(raw), AltitudeFeet: number(raw.Altitude.Feet),
		GeometricAltitudeFeet: number(raw.GeometricAltitude), SpeedKnots: nonnegative(raw.GroundSpeed),
		TrackDegrees: angle(raw.Track), VerticalRateFPM: number(raw.VerticalRate),
		Squawk: strings.TrimSpace(raw.Squawk), Category: strings.TrimSpace(raw.Category),
		PositionAgeSeconds: age, MessageAgeSeconds: nonnegative(raw.MessageAge),
		SourceType: strings.TrimSpace(raw.SourceType), Messages: raw.Messages, RSSI: number(raw.RSSI),
	}, ""
}

func newer(a, b Aircraft) bool {
	if a.PositionAgeSeconds == nil {
		return false
	}
	if b.PositionAgeSeconds == nil {
		return true
	}
	return *a.PositionAgeSeconds < *b.PositionAgeSeconds
}

func matches(a Aircraft, c Config) bool {
	if c.Airborne && a.State != "airborne" {
		return false
	}
	if c.Ground && a.State != "ground" {
		return false
	}
	if c.Flight != "" && !strings.HasPrefix(a.Callsign, c.Flight) {
		return false
	}
	if c.AircraftType != "" && !strings.HasPrefix(a.Type, c.AircraftType) {
		return false
	}
	if c.MinAltitudeSet && (a.AltitudeFeet == nil || *a.AltitudeFeet < c.MinAltitude) {
		return false
	}
	if c.MaxAltitudeSet && (a.AltitudeFeet == nil || *a.AltitudeFeet > c.MaxAltitude) {
		return false
	}
	return true
}

func orderAircraft(rows []Aircraft, by string) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		var order int
		switch by {
		case "altitude":
			order = compareOptional(a.AltitudeFeet, b.AltitudeFeet)
		case "speed":
			order = compareOptional(a.SpeedKnots, b.SpeedKnots)
		case "callsign":
			if a.Callsign == "" && b.Callsign != "" {
				order = 1
			} else if b.Callsign == "" && a.Callsign != "" {
				order = -1
			} else {
				order = strings.Compare(a.Callsign, b.Callsign)
			}
		case "icao":
			order = strings.Compare(a.ICAO, b.ICAO)
		default:
			if a.DistanceNM < b.DistanceNM {
				order = -1
			} else if a.DistanceNM > b.DistanceNM {
				order = 1
			}
		}
		if order != 0 {
			return order < 0
		}
		return a.ICAO < b.ICAO
	})
}

func compareOptional(a, b *float64) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return 1
	}
	if b == nil {
		return -1
	}
	if *a > *b {
		return -1
	}
	if *a < *b {
		return 1
	}
	return 0
}

func ptr(v float64) *float64 { return &v }

func summarize(rows []Aircraft) Statistics {
	s := Statistics{Aircraft: len(rows), Types: map[string]int{}, Sources: map[string]int{}}
	var altitude, speed float64
	for _, a := range rows {
		switch a.State {
		case "airborne":
			s.Airborne++
			if a.AltitudeFeet != nil {
				altitude += *a.AltitudeFeet
				s.AltitudeSamples++
			}
		case "ground":
			s.Ground++
		default:
			s.UnknownState++
		}
		if a.PositionAgeSeconds == nil {
			s.UnknownPositionAge++
		}
		if a.SpeedKnots != nil {
			speed += *a.SpeedKnots
			s.SpeedSamples++
		}
		if s.NearestNM == nil || a.DistanceNM < *s.NearestNM {
			s.NearestNM = ptr(a.DistanceNM)
		}
		if s.FarthestNM == nil || a.DistanceNM > *s.FarthestNM {
			s.FarthestNM = ptr(a.DistanceNM)
		}
		switch {
		case a.VerticalRateFPM == nil:
			s.UnknownVerticalRate++
		case *a.VerticalRateFPM > 250:
			s.Climbing++
		case *a.VerticalRateFPM < -250:
			s.Descending++
		default:
			s.Level++
		}
		t := a.Type
		if t == "" {
			t = "unknown"
		}
		s.Types[t]++
		source := a.SourceType
		if source == "" {
			source = "unknown"
		}
		s.Sources[source]++
	}
	if s.AltitudeSamples > 0 {
		s.MeanAltitudeFeet = ptr(altitude / float64(s.AltitudeSamples))
	}
	if s.SpeedSamples > 0 {
		s.MeanSpeedKnots = ptr(speed / float64(s.SpeedSamples))
	}
	return s
}

func compareSets(current, previous map[string]struct{}) *Changes {
	if previous == nil {
		return nil
	}
	c := &Changes{}
	for key := range current {
		if _, ok := previous[key]; ok {
			c.Continuing++
		} else {
			c.NewlyObserved++
		}
	}
	for key := range previous {
		if _, ok := current[key]; !ok {
			c.NoLongerObserved++
		}
	}
	return c
}

func analyze(e Envelope, c Config, now time.Time, previous map[string]struct{}) (Report, map[string]struct{}) {
	r := Report{Version: version, Source: "adsb.lol", SourceLicense: "ODbL-1.0",
		Mode: "live", CollectedAt: now.UTC(), ProviderTime: providerTime(e.Now), ProviderCacheTime: providerTime(e.CacheTime),
		Latitude: c.Latitude, Longitude: c.Longitude, RadiusNM: c.Radius,
		Aircraft: []Aircraft{}, Warnings: []string{},
		Selection: Selection{Received: len(e.Aircraft), ReportedTotal: e.Total}}
	if c.Input != "" {
		r.Mode = "offline"
		r.Warnings = append(r.Warnings, "Offline response; not a current observation.")
	}
	if e.Total != nil && *e.Total != len(e.Aircraft) {
		r.Warnings = append(r.Warnings, fmt.Sprintf("Provider reports %d aircraft but returned %d rows.", *e.Total, len(e.Aircraft)))
	}
	if r.ProviderTime == nil {
		r.Warnings = append(r.Warnings, "Provider timestamp unavailable.")
	} else if c.Input == "" && now.Sub(*r.ProviderTime) > 2*time.Minute {
		r.Warnings = append(r.Warnings, "Provider timestamp is more than two minutes old.")
	}
	unique := make(map[string]Aircraft, len(e.Aircraft))
	for _, raw := range e.Aircraft {
		a, reason := normalize(raw, c)
		switch reason {
		case "identity":
			r.Selection.InvalidIdentity++
			continue
		case "position":
			r.Selection.InvalidPosition++
			continue
		case "radius":
			r.Selection.OutsideRadius++
			continue
		case "stale":
			r.Selection.StalePosition++
			continue
		}
		if b, ok := unique[a.ICAO]; ok {
			r.Selection.Duplicates++
			if !newer(a, b) {
				continue
			}
		}
		unique[a.ICAO] = a
	}
	current := make(map[string]struct{}, len(unique))
	rows := make([]Aircraft, 0, len(unique))
	for _, a := range unique {
		if !matches(a, c) {
			r.Selection.Filtered++
			continue
		}
		rows = append(rows, a)
		current[a.ICAO] = struct{}{}
	}
	r.Selection.Matched = len(rows)
	r.Statistics = summarize(rows)
	r.Changes = compareSets(current, previous)
	orderAircraft(rows, c.Sort)
	if c.Limit > 0 && len(rows) > c.Limit {
		rows = rows[:c.Limit]
	}
	r.Aircraft = rows
	r.Selection.Displayed = len(rows)
	if r.Statistics.UnknownPositionAge > 0 {
		r.Warnings = append(r.Warnings, "Some positions have unknown age; freshness cannot be established.")
	}
	if r.Selection.Matched == 0 {
		r.Warnings = append(r.Warnings, "No matching aircraft; this does not establish that the airspace is empty.")
	}
	return r, current
}
