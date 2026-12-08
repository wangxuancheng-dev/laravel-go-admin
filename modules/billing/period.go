package billing

import (
	"strconv"
	"time"

	"app/models"
)

const (
	defaultPayDays  = 30
	metaPeriodUnit  = "period_unit"
	metaPeriodCount = "period_count"
	metaPeriodDays  = "period_days" // legacy day-only renewals
)

func planPeriod(plan models.Plan) (unit string, count int) {
	return plan.PayPeriod()
}

func periodMeta(plan models.Plan) map[string]string {
	unit, count := planPeriod(plan)
	meta := map[string]string{
		metaPeriodUnit:  unit,
		metaPeriodCount: strconv.Itoa(count),
	}
	// Keep period_days for older renew paths and day-based plans.
	if unit == models.PayPeriodDay {
		meta[metaPeriodDays] = strconv.Itoa(count)
	}
	return meta
}

func periodFromMeta(meta map[string]string) (unit string, count int) {
	unit = models.NormalizePayPeriodUnit(meta[metaPeriodUnit])
	if raw := meta[metaPeriodCount]; raw != "" {
		count, _ = strconv.Atoi(raw)
	}
	if count <= 0 {
		count, _ = strconv.Atoi(meta[metaPeriodDays])
		if meta[metaPeriodUnit] == "" {
			unit = models.PayPeriodDay
		}
	}
	if count <= 0 {
		if unit == models.PayPeriodDay {
			return unit, defaultPayDays
		}
		return unit, 1
	}
	return unit, count
}

func extendFromMeta(start time.Time, meta map[string]string) time.Time {
	unit, count := periodFromMeta(meta)
	return models.ExtendPayPeriod(start, unit, count)
}
