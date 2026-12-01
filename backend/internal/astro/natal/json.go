package natal

import (
	"encoding/json"
	"math"
)

// Contract shape of Chart (api/openapi.yaml, components.schemas.Chart).
type (
	chartJSON struct {
		Version   string        `json:"version"`
		Mode      Mode          `json:"mode"`
		TimeBasis timeBasisJSON `json:"time_basis"`
		Bodies    []bodyJSON    `json:"bodies"`
		Aspects   []aspectJSON  `json:"aspects"`
		Houses    []houseJSON   `json:"houses,omitempty"`
		Angles    *anglesJSON   `json:"angles,omitempty"`
		Warnings  []warningJSON `json:"warnings"`
	}
	timeBasisJSON struct {
		ReferenceMoment    string `json:"reference_moment"`
		UncertaintyMinutes int    `json:"uncertainty_minutes,omitempty"`
	}
	bodyJSON struct {
		ID                 string     `json:"id"`
		ReferenceLongitude float64    `json:"reference_longitude"`
		Sign               string     `json:"sign"`
		PossibleSigns      []string   `json:"possible_signs"`
		Retrograde         *bool      `json:"retrograde"`
		LongitudeRange     *rangeJSON `json:"longitude_range,omitempty"`
	}
	rangeJSON struct {
		From float64 `json:"from"`
		To   float64 `json:"to"`
	}
	aspectJSON struct {
		A      string   `json:"a"`
		B      string   `json:"b"`
		Kind   string   `json:"kind"`
		OrbDeg *float64 `json:"orb_deg,omitempty"`
	}
	houseJSON struct {
		Number    int     `json:"number"`
		Longitude float64 `json:"longitude"`
	}
	anglesJSON struct {
		ASC float64 `json:"asc"`
		MC  float64 `json:"mc"`
		DSC float64 `json:"dsc"`
		IC  float64 `json:"ic"`
	}
	warningJSON struct {
		Code string `json:"code"`
		Body string `json:"body,omitempty"`
	}
)

var referenceMoments = map[Mode]string{
	Known:   "birth_moment",
	Range:   "interval_midpoint",
	Unknown: "local_noon",
}

// MarshalJSON renders the contract Chart. This is the only place where
// values are rounded: longitudes to 0.0001° in [0, 360) with the sign taken
// from the rounded longitude, ranges outward, orbs to 0.01° (ASTRO-01 §8
// п. 3, decision 37).
func (c Chart) MarshalJSON() ([]byte, error) {
	out := chartJSON{
		Version:   c.Version,
		Mode:      c.Mode,
		TimeBasis: timeBasisJSON{ReferenceMoment: referenceMoments[c.Mode]},
		Bodies:    make([]bodyJSON, 0, BodyCount),
		Aspects:   make([]aspectJSON, 0, len(c.Aspects)),
		Warnings:  make([]warningJSON, 0, len(c.Warnings)),
	}
	if c.Mode == Range {
		out.TimeBasis.UncertaintyMinutes = int(c.Uncertainty.Minutes())
	}
	for _, b := range c.Bodies {
		lon := RoundLongitude(b.Longitude)
		bj := bodyJSON{
			ID:                 b.Body.ID(),
			ReferenceLongitude: lon,
			Sign:               SignOf(lon).ID(),
			PossibleSigns:      make([]string, len(b.PossibleSigns)),
		}
		for i, s := range b.PossibleSigns {
			bj.PossibleSigns[i] = s.ID()
		}
		if b.Retrograde != Undetermined {
			r := b.Retrograde == RetrogradeMotion
			bj.Retrograde = &r
		}
		if b.Span != nil {
			r := b.Span.rounded()
			bj.LongitudeRange = &rangeJSON{From: r.From, To: r.To}
		}
		out.Bodies = append(out.Bodies, bj)
	}
	for _, a := range c.Aspects {
		aj := aspectJSON{A: a.A.ID(), B: a.B.ID(), Kind: a.Kind.ID()}
		if c.Mode == Known {
			orb := math.Round(a.Orb*100) / 100
			aj.OrbDeg = &orb
		}
		out.Aspects = append(out.Aspects, aj)
	}
	for i, h := range c.Houses {
		out.Houses = append(out.Houses, houseJSON{Number: i + 1, Longitude: RoundLongitude(h)})
	}
	if a := c.Angles; a != nil {
		out.Angles = &anglesJSON{
			ASC: RoundLongitude(a.ASC), MC: RoundLongitude(a.MC),
			DSC: RoundLongitude(a.DSC), IC: RoundLongitude(a.IC),
		}
	}
	for _, w := range c.Warnings {
		wj := warningJSON{Code: string(w.Code)}
		if w.Body != NoBody {
			wj.Body = w.Body.ID()
		}
		out.Warnings = append(out.Warnings, wj)
	}
	return json.Marshal(out)
}
