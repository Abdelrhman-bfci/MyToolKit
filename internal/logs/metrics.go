package logs

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// The dashboard counts inbound requests. An internal call can share the code of
// its parent and still be a separate interval.
var inboundCallers = map[string]bool{"Client": true, "MCC": true}

// Latency is the shape of a set of measured requests.
type Latency struct {
	Samples int      `json:"samples"`
	Average *int64   `json:"average"`
	Median  *int64   `json:"median"`
	P95     *int64   `json:"p95"`
	Slowest *int64   `json:"slowest"`
	Fastest *int64   `json:"fastest"`
	Known   int      `json:"known"`
	Errors  int      `json:"errors"`
	Records []sample `json:"records,omitempty"`
}

type sample struct {
	Index    int    `json:"index"`
	Label    string `json:"label"`
	Time     *int64 `json:"time,omitempty"`
	Duration int64  `json:"duration"`
	Status   string `json:"status,omitempty"`
}

// Row is one request code and the measurements seen for it.
type Row struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Calls int    `json:"calls"`
	Latency
	// Records is what the window lists when a code is selected.
	Records []sample `json:"records,omitempty"`

	samples []sample
}

// Bucket is one interval of the latency chart. A gap in the log stays a gap.
type Bucket struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
	Latency
	// Records is what the window lists when an interval is selected.
	Records []sample `json:"records,omitempty"`
}

// Totals summarises every measured request in the session.
type Totals struct {
	Latency
	Peak             *int64 `json:"peak"`
	Slowest          *Row   `json:"slowest"`
	Calls            int    `json:"calls"`
	Measured         int    `json:"measured"`
	Unmeasured       int    `json:"unmeasured"`
	Groups           int    `json:"groups"`
	UnmeasuredGroups int    `json:"unmeasuredGroups"`
}

// Metrics is what the response time dashboard shows.
type Metrics struct {
	Rows   []Row    `json:"rows"`
	Trend  []Bucket `json:"trend"`
	Totals Totals   `json:"totals"`
}

func latencyStats(records []sample) Latency {
	times := make([]int64, 0, len(records))
	for _, r := range records {
		times = append(times, r.Duration)
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	n := len(times)
	out := Latency{Samples: n}
	if n > 0 {
		var sum int64
		for _, t := range times {
			sum += t
		}
		average := int64(math.Round(float64(sum) / float64(n)))
		out.Average = &average
		middle := n / 2
		var median int64
		if n%2 == 1 {
			median = times[middle]
		} else {
			median = int64(math.Round(float64(times[middle-1]+times[middle]) / 2))
		}
		out.Median = &median
		p95 := times[int(math.Ceil(float64(n)*0.95))-1]
		out.P95 = &p95
		slowest := times[n-1]
		out.Slowest = &slowest
		fastest := times[0]
		out.Fastest = &fastest
	}
	for _, r := range records {
		if r.Status == "" {
			continue
		}
		out.Known++
		if r.Status != "200" {
			out.Errors++
		}
	}
	return out
}

// latencyTrend buckets requests into aligned wall-clock intervals, keeping the
// gaps in the log.
func latencyTrend(records []sample) []Bucket {
	var dated []sample
	var first, last int64
	for _, r := range records {
		if r.Time == nil {
			continue
		}
		if len(dated) == 0 {
			first, last = *r.Time, *r.Time
		}
		dated = append(dated, r)
		if *r.Time < first {
			first = *r.Time
		}
		if *r.Time > last {
			last = *r.Time
		}
	}
	if len(dated) == 0 {
		return nil
	}
	steps := []int64{1, 2, 5, 10, 20, 50, 100, 250, 500, 1000, 2000, 5000, 10000,
		15000, 30000, 60000, 120000, 300000, 600000, 900000, 1800000, 3600000, 7200000, 21600000, 43200000}
	const day = int64(86400000)
	span := last - first
	step := int64(0)
	for _, s := range steps {
		if s >= span/14 {
			step = s
			break
		}
	}
	if step == 0 {
		step = int64(math.Ceil(float64(span/14)/float64(day))) * day
	}
	start := first / step * step
	count := int((last-start)/step) + 1
	buckets := make([]Bucket, count)
	groups := make([][]sample, count)
	for i := 0; i < count; i++ {
		buckets[i] = Bucket{Start: start + int64(i)*step, End: start + int64(i+1)*step}
	}
	for _, r := range dated {
		index := int((*r.Time - start) / step)
		groups[index] = append(groups[index], r)
	}
	for i := range buckets {
		buckets[i].Latency = latencyStats(groups[i])
		buckets[i].Records = groups[i]
	}
	return buckets
}

// RequestMetrics measures the inbound requests of the loaded flows.
func RequestMetrics(flows []*Flow) Metrics {
	groups := map[string]*Row{}
	var order []string
	var records []sample
	calls := 0
	for index, flow := range flows {
		for _, call := range flow.Integrations {
			var request *Event
			for _, m := range call.Messages {
				if m.Kind == "request" {
					request = m
					break
				}
			}
			if request == nil {
				continue
			}
			caller := call.Caller
			if caller == "" {
				caller = request.Caller
			}
			if !inboundCallers[caller] {
				continue
			}
			label := request.Code
			if label == "" {
				continue
			}
			key := strings.ToLower(label)
			row, ok := groups[key]
			if !ok {
				row = &Row{Key: key, Label: label}
				groups[key] = row
				order = append(order, key)
			}
			row.Calls++
			calls++
			if call.Duration == nil || *call.Duration < 0 {
				continue
			}
			item := sample{Index: index, Label: label, Time: request.Time, Duration: *call.Duration, Status: call.Status}
			row.samples = append(row.samples, item)
			records = append(records, item)
		}
	}
	var rows []Row
	for _, key := range order {
		row := groups[key]
		if len(row.samples) == 0 {
			continue
		}
		row.Latency = latencyStats(row.samples)
		row.Records = row.samples
		rows = append(rows, *row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if *rows[i].Average != *rows[j].Average {
			return *rows[i].Average > *rows[j].Average
		}
		if rows[i].Samples != rows[j].Samples {
			return rows[i].Samples > rows[j].Samples
		}
		return rows[i].Label < rows[j].Label
	})
	stats := latencyStats(records)
	totals := Totals{Latency: stats, Peak: stats.Slowest, Calls: calls, Measured: len(records),
		Unmeasured: calls - len(records), Groups: len(rows), UnmeasuredGroups: len(groups) - len(rows)}
	if len(rows) > 0 {
		totals.Slowest = &rows[0]
	}
	trend := latencyTrend(records)
	if rows == nil {
		rows = []Row{}
	}
	if trend == nil {
		trend = []Bucket{}
	}
	return Metrics{Rows: rows, Trend: trend, Totals: totals}
}

// FormatLatency writes a duration the way a person reads it.
func FormatLatency(value *int64) string {
	if value == nil || *value < 0 {
		return "—"
	}
	v := *value
	switch {
	case v < 1000:
		return strconv.FormatInt(int64(math.Round(float64(v))), 10) + " ms"
	case v < 10000:
		return strconv.FormatFloat(float64(v)/1000, 'f', 2, 64) + " s"
	case v < 60000:
		return strconv.FormatFloat(float64(v)/1000, 'f', 1, 64) + " s"
	}
	rounded := int64(math.Round(float64(v) / 1000))
	minutes := rounded / 60
	seconds := rounded % 60
	if seconds == 0 {
		return strconv.FormatInt(minutes, 10) + " min"
	}
	return strconv.FormatInt(minutes, 10) + " min " + strconv.FormatInt(seconds, 10) + " s"
}

// FormatTick writes an axis label.
func FormatTick(value int64) string {
	if value == 0 {
		return "0"
	}
	if value < 1000 {
		return strconv.FormatInt(value, 10) + " ms"
	}
	seconds := float64(value) / 1000
	if seconds == math.Trunc(seconds) {
		return strconv.FormatInt(int64(seconds), 10) + " s"
	}
	return strconv.FormatFloat(math.Round(seconds*10)/10, 'f', 1, 64) + " s"
}

// AxisScale rounds a chart axis up to a readable step.
func AxisScale(maximum int64) (int64, []int64) {
	if maximum <= 0 {
		return 1, []int64{0, 1}
	}
	rough := float64(maximum) / 5
	magnitude := math.Pow(10, math.Floor(math.Log10(rough)))
	normalized := rough / magnitude
	step := math.Max(1, pick(normalized)*magnitude)
	top := int64(math.Ceil(float64(maximum)/step) * step)
	var ticks []int64
	for value := int64(0); float64(value) <= float64(top)+step/2; value += int64(step) {
		ticks = append(ticks, value)
	}
	return top, ticks
}

func pick(normalized float64) float64 {
	switch {
	case normalized <= 1:
		return 1
	case normalized <= 2:
		return 2
	case normalized <= 5:
		return 5
	}
	return 10
}
