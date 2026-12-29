package main

import "math"

const earthRadiusNM = 3440.065

func radians(v float64) float64 { return v * math.Pi / 180 }
func degrees(v float64) float64 { return v * 180 / math.Pi }

func distanceBearing(lat1, lon1, lat2, lon2 float64) (float64, *float64) {
	p1, p2 := radians(lat1), radians(lat2)
	dp, dl := p2-p1, radians(lon2-lon1)
	a := math.Pow(math.Sin(dp/2), 2) + math.Cos(p1)*math.Cos(p2)*math.Pow(math.Sin(dl/2), 2)
	a = math.Max(0, math.Min(1, a))
	d := earthRadiusNM * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	if d < 1e-8 || math.Abs(math.Pi-d/earthRadiusNM) < 1e-10 {
		return d, nil
	}
	y := math.Sin(dl) * math.Cos(p2)
	x := math.Cos(p1)*math.Sin(p2) - math.Sin(p1)*math.Cos(p2)*math.Cos(dl)
	b := math.Mod(degrees(math.Atan2(y, x))+360, 360)
	return d, &b
}
