package runners

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ZapHighCount counts the high-risk alerts of a ZAP JSON report.
func ZapHighCount(report []byte) (int, error) {
	var doc struct {
		Site []struct {
			Alerts []struct {
				RiskCode string `json:"riskcode"`
			} `json:"alerts"`
		} `json:"site"`
	}
	if err := json.Unmarshal(report, &doc); err != nil {
		return 0, fmt.Errorf("runners: zap report: %w", err)
	}
	n := 0
	for _, s := range doc.Site {
		for _, a := range s.Alerts {
			if strings.TrimSpace(a.RiskCode) == "3" {
				n++
			}
		}
	}
	return n, nil
}

// AxeSeriousCount counts the serious and critical violations of an axe JSON
// report, which is either one result object or an array of them.
func AxeSeriousCount(report []byte) (int, error) {
	type result struct {
		Violations []struct {
			Impact string `json:"impact"`
		} `json:"violations"`
	}
	var many []result
	if err := json.Unmarshal(report, &many); err != nil {
		var one result
		if err2 := json.Unmarshal(report, &one); err2 != nil {
			return 0, fmt.Errorf("runners: axe report: %w", err)
		}
		many = []result{one}
	}
	n := 0
	for _, r := range many {
		for _, v := range r.Violations {
			if v.Impact == "serious" || v.Impact == "critical" {
				n++
			}
		}
	}
	return n, nil
}
