package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type Altitude struct {
	Feet   *float64
	Ground bool
}

func (a *Altitude) UnmarshalJSON(b []byte) error {
	*a = Altitude{}
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var value string
		if err := json.Unmarshal(b, &value); err != nil {
			return err
		}
		if strings.EqualFold(value, "ground") {
			a.Ground = true
		}
		return nil
	}
	var v float64
	if err := json.Unmarshal(b, &v); err != nil {
		return fmt.Errorf("invalid barometric altitude: %w", err)
	}
	if finite(v) {
		a.Feet = &v
	}
	return nil
}

type RawAircraft struct {
	Hex               string   `json:"hex"`
	Flight            string   `json:"flight"`
	Registration      string   `json:"r"`
	AircraftType      string   `json:"t"`
	Description       string   `json:"desc"`
	Latitude          *float64 `json:"lat"`
	Longitude         *float64 `json:"lon"`
	Altitude          Altitude `json:"alt_baro"`
	GeometricAltitude *float64 `json:"alt_geom"`
	GroundSpeed       *float64 `json:"gs"`
	Track             *float64 `json:"track"`
	VerticalRate      *float64 `json:"baro_rate"`
	Squawk            string   `json:"squawk"`
	Category          string   `json:"category"`
	PositionAge       *float64 `json:"seen_pos"`
	MessageAge        *float64 `json:"seen"`
	SourceType        string   `json:"type"`
	Messages          *uint64  `json:"messages"`
	RSSI              *float64 `json:"rssi"`
}

type Envelope struct {
	Aircraft  []RawAircraft `json:"ac"`
	Now       *float64      `json:"now"`
	CacheTime *float64      `json:"ctime"`
	Total     *int          `json:"total"`
	Message   string        `json:"msg"`
}

type Aircraft struct {
	ICAO                  string   `json:"icao"`
	Callsign              string   `json:"callsign,omitempty"`
	Registration          string   `json:"registration,omitempty"`
	Type                  string   `json:"aircraft_type,omitempty"`
	Description           string   `json:"description,omitempty"`
	Latitude              float64  `json:"latitude"`
	Longitude             float64  `json:"longitude"`
	DistanceNM            float64  `json:"distance_nm"`
	BearingDegrees        *float64 `json:"bearing_deg"`
	State                 string   `json:"state"`
	AltitudeFeet          *float64 `json:"barometric_altitude_ft"`
	GeometricAltitudeFeet *float64 `json:"geometric_altitude_ft"`
	SpeedKnots            *float64 `json:"ground_speed_kt"`
	TrackDegrees          *float64 `json:"track_deg"`
	VerticalRateFPM       *float64 `json:"vertical_rate_fpm"`
	Squawk                string   `json:"squawk,omitempty"`
	Category              string   `json:"category,omitempty"`
	PositionAgeSeconds    *float64 `json:"position_age_s"`
	MessageAgeSeconds     *float64 `json:"message_age_s"`
	SourceType            string   `json:"source_type,omitempty"`
	Messages              *uint64  `json:"messages,omitempty"`
	RSSI                  *float64 `json:"rssi_dbfs"`
}

type Statistics struct {
	Aircraft            int            `json:"aircraft"`
	Airborne            int            `json:"airborne"`
	Ground              int            `json:"ground"`
	UnknownState        int            `json:"unknown_state"`
	UnknownPositionAge  int            `json:"unknown_position_age"`
	MeanAltitudeFeet    *float64       `json:"mean_airborne_altitude_ft"`
	AltitudeSamples     int            `json:"altitude_samples"`
	MeanSpeedKnots      *float64       `json:"mean_ground_speed_kt"`
	SpeedSamples        int            `json:"speed_samples"`
	NearestNM           *float64       `json:"nearest_nm"`
	FarthestNM          *float64       `json:"farthest_nm"`
	Climbing            int            `json:"climbing"`
	Descending          int            `json:"descending"`
	Level               int            `json:"level"`
	UnknownVerticalRate int            `json:"unknown_vertical_rate"`
	Types               map[string]int `json:"aircraft_types"`
	Sources             map[string]int `json:"position_sources"`
}

type Selection struct {
	Received        int  `json:"received"`
	ReportedTotal   *int `json:"provider_total"`
	InvalidPosition int  `json:"invalid_position"`
	InvalidIdentity int  `json:"invalid_identity"`
	OutsideRadius   int  `json:"outside_radius"`
	StalePosition   int  `json:"stale_position"`
	Duplicates      int  `json:"duplicate_rows"`
	Filtered        int  `json:"filtered"`
	Matched         int  `json:"matched"`
	Displayed       int  `json:"displayed"`
}

type Changes struct {
	NewlyObserved    int `json:"newly_observed"`
	NoLongerObserved int `json:"no_longer_observed"`
	Continuing       int `json:"continuing"`
}

type Report struct {
	Version           string     `json:"fly_sky_version"`
	Source            string     `json:"source"`
	SourceLicense     string     `json:"source_license"`
	Mode              string     `json:"mode"`
	CollectedAt       time.Time  `json:"collected_at"`
	ProviderTime      *time.Time `json:"provider_time"`
	ProviderCacheTime *time.Time `json:"provider_cache_time"`
	Latitude          float64    `json:"center_latitude"`
	Longitude         float64    `json:"center_longitude"`
	RadiusNM          int        `json:"radius_nm"`
	Selection         Selection  `json:"selection"`
	Statistics        Statistics `json:"statistics"`
	Changes           *Changes   `json:"changes"`
	Aircraft          []Aircraft `json:"aircraft"`
	Warnings          []string   `json:"warnings"`
}
