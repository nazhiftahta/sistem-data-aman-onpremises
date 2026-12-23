// Package anonymize turns raw participants into a k-anonymous, l-diverse release.
package anonymize

import (
	"fmt"
	"math"
	"onprem_release/internal/model"
	"onprem_release/internal/policy"
	"sort"
	"strings"
)

// Released is one row of the public release. PROVIDED.
// There is NO name and NO phone: direct identifiers never leave the server.
type Released struct {
	AgeRange        string `json:"age_range"`
	Gender          string `json:"gender"`
	PostalPrefix    string `json:"postal_prefix"`
	OccupationGroup string `json:"occupation_group"`
	HealthCondition string `json:"health_condition"`
}

// Report tells the reviewer what the release achieved. PROVIDED.
type Report struct {
	KTarget          int     `json:"k_target"`
	LTarget          int     `json:"l_target"`
	KAchieved        int     `json:"k_achieved"`
	LAchieved        int     `json:"l_achieved"`
	RowsIn           int     `json:"rows_in"`
	RowsOut          int     `json:"rows_out"`
	GroupsKept       int     `json:"groups_kept"`
	GroupsSuppressed int     `json:"groups_suppressed"`
	SuppressedPct    float64 `json:"suppressed_pct"`
}

// TASK R1 — generalize an age into a band of the given width, aligned at 0.
//
//	AgeRange(34, 10) = "30-39"      AgeRange(34, 20) = "20-39"      AgeRange(0, 10) = "0-9"
func AgeRange(age, width int) string {
	if width < 1 {
		width = 1
	}
	start := (age / width) * width
	return fmt.Sprintf("%d-%d", start, start+width-1)
}

// TASK R2 — keep the first n characters of a postal code and mask the rest with "*".
//
//	PostalPrefix("40257", 3) = "402**"     PostalPrefix("40257", 0) = "*****"
//
// A code that is not longer than n is returned unchanged ("402", 3 -> "402").
func PostalPrefix(code string, n int) string {
	if n < 0 {
		n = 0
	}
	if len(code) <= n {
		return code
	}
	return code[:n] + strings.Repeat("*", len(code)-n)
}

// TASK R3 — map an occupation to its group using the policy map;
// an occupation that is not in the map becomes "other".
func OccupationGroup(occupation string, groups map[string]string) string {
	if group, ok := groups[occupation]; ok {
		return group
	}
	return "other"
}

// TASK R4 — build the release.
//
//  1. Generalize every participant into a Released row using rp.AgeBandWidth,
//     rp.PostalPrefixLen and rp.OccupationGroups (gender and health condition are kept).
//  2. Group the rows that share the same generalized quasi-identifiers
//     (age range, gender, postal prefix, occupation group). The health condition
//     is NOT part of the group key: it is the sensitive attribute.
//  3. Keep a group only if it has at least k rows (k-anonymity) AND at least l
//     DISTINCT health conditions (l-diversity). Otherwise suppress (drop) the whole group.
//  4. Return the kept rows and a Report:
//     KAchieved = size of the smallest kept group, LAchieved = fewest distinct conditions in a kept group,
//     RowsIn / RowsOut, GroupsKept / GroupsSuppressed,
//     SuppressedPct = (RowsIn-RowsOut)/RowsIn*100 rounded to 1 decimal (0 when RowsIn is 0).
//  5. The returned slice is never nil (use []Released{}), and sorted so the result is the same every time.
//
// Hints: a map whose key is a struct, len(), sort.Slice, math.Round.
// Run `go test ./internal/anonymize` until every test passes.
func Anonymize(rows []model.Participant, rp policy.ReleasePolicy, k, l int) ([]Released, Report) {
	report := Report{KTarget: k, LTarget: l, RowsIn: len(rows)}
	type key struct{ age, gender, postal, occupation string }
	grouped := map[key][]Released{}
	for _, p := range rows {
		r := Released{AgeRange: AgeRange(p.Age, rp.AgeBandWidth), Gender: p.Gender, PostalPrefix: PostalPrefix(p.PostalCode, rp.PostalPrefixLen), OccupationGroup: OccupationGroup(p.Occupation, rp.OccupationGroups), HealthCondition: p.HealthCondition}
		q := key{r.AgeRange, r.Gender, r.PostalPrefix, r.OccupationGroup}
		grouped[q] = append(grouped[q], r)
	}
	out := []Released{}
	minK, minL := 0, 0
	keys := make([]key, 0, len(grouped))
	for q := range grouped {
		keys = append(keys, q)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.age != b.age {
			return a.age < b.age
		}
		if a.gender != b.gender {
			return a.gender < b.gender
		}
		if a.postal != b.postal {
			return a.postal < b.postal
		}
		return a.occupation < b.occupation
	})
	for _, q := range keys {
		rs := grouped[q]
		distinct := map[string]bool{}
		for _, r := range rs {
			distinct[r.HealthCondition] = true
		}
		if len(rs) < k || len(distinct) < l {
			report.GroupsSuppressed++
			continue
		}
		report.GroupsKept++
		if minK == 0 || len(rs) < minK {
			minK = len(rs)
		}
		if minL == 0 || len(distinct) < minL {
			minL = len(distinct)
		}
		out = append(out, rs...)
	}
	report.RowsOut = len(out)
	report.KAchieved = minK
	report.LAchieved = minL
	if len(rows) > 0 {
		report.SuppressedPct = math.Round(float64(len(rows)-len(out))*1000/float64(len(rows))) / 10
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.AgeRange != b.AgeRange {
			return a.AgeRange < b.AgeRange
		}
		if a.Gender != b.Gender {
			return a.Gender < b.Gender
		}
		if a.PostalPrefix != b.PostalPrefix {
			return a.PostalPrefix < b.PostalPrefix
		}
		if a.OccupationGroup != b.OccupationGroup {
			return a.OccupationGroup < b.OccupationGroup
		}
		return a.HealthCondition < b.HealthCondition
	})
	return out, report
}
