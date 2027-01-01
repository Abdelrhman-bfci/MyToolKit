package logs

import (
	"regexp"
	"strings"
)

// The settings and observed context Flowline reads out of a log record. Only
// named settings are collected: adjacent amounts, counters and identifiers
// describe the transaction, not its configuration.
type contextField struct {
	rx   *regexp.Regexp
	name string
}

var contextFields = []contextField{
	{regexp.MustCompile(`(?i)Source Retrieve for BTC:\s*([A-Za-z0-9_.-]+)`), "BTC (source retrieval)"},
	{regexp.MustCompile(`(?i)Source Retrieve for BTC:.*?AccountType:\s*([A-Za-z0-9_.-]+)`), "AccountType (source retrieval)"},
	{regexp.MustCompile(`(?i)Source Retrieve for BTC:.*?Bank SOF Code:\s*([A-Za-z0-9_.-]+)`), "Bank SOF Code"},
	{regexp.MustCompile(`(?i)\bbankAccountTypeCode\s*=\s*([A-Za-z0-9_.-]+)`), "Bank account type code"},
	{regexp.MustCompile(`(?i)VelocityControlInputData.*?ChannelCode:\s*([A-Za-z0-9_.-]+)`), "Channel code"},
	{regexp.MustCompile(`(?i)VelocityControlInputData.*?AccountTypeCode:\s*([A-Za-z0-9_.-]+)`), "AccountTypeCode (velocity)"},
	{regexp.MustCompile(`(?i)VelocityControlInputData.*?BillTypeCode:\s*([A-Za-z0-9_.-]+)`), "BillTypeCode (velocity)"},
}

type settingPattern struct {
	marker      *regexp.Regexp
	description string
	value       *regexp.Regexp
}

var settingPatterns = []settingPattern{
	{regexp.MustCompile(`(?i)\b(?:timeouts?|CONN_TIMEOUT|READ_TIMEOUT)\b`), "Connection timeouts",
		regexp.MustCompile(`(?i)\b(CONN_TIMEOUT|READ_TIMEOUT)\s*[:=]\s*(\d+(?:\s*(?:ms|s))?)\b`)},
	{regexp.MustCompile(`(?i)\bmaxRetrials\b`), "Retry policy",
		regexp.MustCompile(`(?i)\b(maxRetrials)\s*[:=]\s*(\d+)\b`)},
	{regexp.MustCompile(`(?i)\bAmount Configured\b`), "Amount validation",
		regexp.MustCompile(`(?i)\b(fixedMinAmount|fixedMaxAmount|variable(?:Minimum|Maximum)(?:Percent|Fixed)Amount)\s*[:=]\s*(-?\d+(?:\.\d+)?|null)\b`)},
	{regexp.MustCompile(`(?i)\bFound Tier\s*\[`), "Fee tier",
		regexp.MustCompile(`(?i)\b(lower|upper|fixed|percentage|minimumAmount|maximumAmount)\s*[:=]\s*(-?\d+(?:\.\d+)?)\b`)},
	{regexp.MustCompile(`(?i)\bcheckFraud\b`), "Velocity control",
		regexp.MustCompile(`(?i)\b(limit)\s*[:=]\s*(-?\d+(?:\.\d+)?)\b`)},
	{regexp.MustCompile(`(?i)\bbillTypeAcctTypeConfiguration\b`), "Bill type and account type",
		regexp.MustCompile(`(?i)\b(ID|BTC_ID|CHANNEL_ID)\s*###\s*(\d+)\b`)},
	{regexp.MustCompile(`(?i)\bgetSecondAdviseConfiguration\b`), "Second advise",
		regexp.MustCompile(`(?i)\b(billTypeId|CSP_ID|channel_Id)\s*[:=]\s*([\w.-]+)`)},
	{regexp.MustCompile(`(?i)\b(?:true|false|Y|N|null)\b`), "Feature flags",
		regexp.MustCompile(`(?i)\b(Enable Channel Configuration|enableCorpValidation|corporateTypeRequiresValidation|isAsync|isWebService|EnableGWPK)\s*[:=]\s*(true|false|Y|N|null)\b`)},
}

var (
	credentialRx      = regexp.MustCompile(`(?i)password|passwd|secret|token|credential|api.?key|private.?key|access.?key|auth|cookie|\bpin\b`)
	privateRx         = regexp.MustCompile(`(?i)account|card|phone|email|uid|cif|customer|billAmount|transactionValue`)
	urlPropertyRx     = regexp.MustCompile(`(?i)\bUrl from properties\s+([\w.$-]{1,150})`)
	urlValueRx        = regexp.MustCompile(`(?i)\b(fileUrl|dbUrl|resolved)\s*[:=]\s*(https?://[^\s,\]]+|null\b)`)
	errCodeRx         = regexp.MustCompile(`(?i)\bError Code is not configured for notification\b`)
	syncRx            = regexp.MustCompile(`(?i)\bSynchronization (enabled|disabled)\b`)
	configHeadingRx   = regexp.MustCompile(`(?i)\b(?:config(?:uration)?|[\w.$]{1,80}Config(?:uration)?)`)
	configDescRx      = regexp.MustCompile(`(?i)(?:execute FraudEngine Configuration|Case BillType with AcctType [A-Za-z]{2,8} configuration|check the second advise configuration)`)
	configPairRx      = regexp.MustCompile(`(?i)(?:^|[\s,;[{])["']?([a-z][\w .-]{0,60}?)["']?\s*[:=]\s*("[^"\r\n]{0,120}"|'[^'\r\n]{0,120}'|-?\d{1,12}(?:\.\d{1,9})?(?:\s*(?:ms|s|min|%))?|[a-z][\w.-]{0,63})`)
	nestedValueRx     = regexp.MustCompile(`[:=]\s*[\[{]`)
	skipSettingNameRx = regexp.MustCompile(`(?i)^(?:url|endpoint|fileUrl|dbUrl|resolved)$`)
	riskLevelsRx      = regexp.MustCompile(`(?i)^(?:,\s*(?:LOW|MEDIUM|HIGH|CRITICAL|VERY_HIGH)\b)`)
	riskAssignRx      = regexp.MustCompile(`^\s*[:=]`)
	fraudEndpointRx   = regexp.MustCompile(`(?i)\bURL=(https?://[A-Za-z0-9.:-]+/fraud/predict)`)
	shortNameRx       = regexp.MustCompile(`\.[^.]*$`)
)

// readSettings reads configuration, feature flags and business rules out of one
// log record.
func readSettings(p *Parser, rec *record, text string, line int) {
	seen := map[string]bool{}
	add := func(name, value, description, component, endpoint string) {
		key := strings.ToLower(name)
		if seen[key] || credentialRx.MatchString(name) || privateRx.MatchString(name) ||
			strings.EqualFold(value, "undefined") || strings.EqualFold(value, "none") {
			return
		}
		seen[key] = true
		p.setting(&Event{Kind: "config", Name: name, Value: value, Component: component, Description: description, Endpoint: endpoint})
	}
	if property := firstSub(urlPropertyRx, text); property != "" {
		if credentialRx.MatchString(property) {
			return
		}
		description := property
		if privateRx.MatchString(property) {
			description = "Service URL"
		}
		for _, m := range urlValueRx.FindAllStringSubmatch(text, -1) {
			value := m[2]
			if !strings.EqualFold(value, "null") {
				value = clientEndpoint(value)
			}
			if value != "" {
				add(m[1], value, description, rec.component, "")
			}
		}
		return
	}
	for _, sp := range settingPatterns {
		if !sp.marker.MatchString(text) {
			continue
		}
		for _, m := range sp.value.FindAllStringSubmatch(text, -1) {
			add(m[1], m[2], sp.description, rec.component, "")
		}
	}
	if errCodeRx.MatchString(text) {
		add("Error code notification", "Not configured", "Notification rules", rec.component, "")
	}
	if m := syncRx.FindStringSubmatch(text); m != nil {
		add("Synchronization", m[1], "Feature flags", rec.component, "")
	}

	var headingAt, headingLen int = -1, 0
	if strings.Contains(strings.ToLower(text), "config") {
		if loc := configHeadingRx.FindStringIndex(text); loc != nil {
			// The second alternative of the heading needs a map or list after it.
			head := text[loc[0]:loc[1]]
			if strings.EqualFold(head, "config") || strings.EqualFold(head, "configuration") || mapFollows(text[loc[1]:]) {
				headingAt, headingLen = loc[0], loc[1]-loc[0]
			}
		}
	}
	if headingAt < 0 && rec.configBlock == nil {
		return
	}
	context := rec.configBlock
	if headingAt >= 0 {
		description := ""
		if m := configDescRx.FindString(text); m != "" {
			description = m
		}
		context = &configBlock{description: description, component: rec.component}
		if strings.Contains(strings.ToLower(description), "fraudengine configuration") {
			context.component = "FraudEngine"
		}
		rest := text[headingAt+headingLen:]
		rest = strings.TrimLeft(rest, " \t")
		rest = strings.TrimLeft(rest, ":=")
		text = strings.TrimLeft(rest, " \t")
	}
	if context == nil {
		context = &configBlock{component: rec.component}
	}
	// Stop at nested values rather than attributing their children to the
	// parent. A credential object could otherwise expose unrelated keys.
	if i := nestedValueRx.FindStringIndex(text); i != nil {
		text = text[:i[0]] + "}"
	}
	pairs := configPairRx.FindAllStringSubmatchIndex(text, -1)
	continued := text == "" || strings.HasPrefix(text, "[") || strings.HasPrefix(text, "{") || headingAt < 0 && len(pairs) > 0
	if continued && !strings.ContainsAny(text, "]}") {
		rec.configBlock = context
	} else {
		rec.configBlock = nil
	}
	if context.component == "FraudEngine" {
		if loc := fraudEndpointRx.FindStringSubmatchIndex(text); loc != nil {
			context.endpoint = text[loc[2]:loc[3]]
			if rec.thread != "" && rec.time != nil {
				p.endpoints[rec.thread] = endpoint{traceID: rec.trace.TraceID, peer: "fraudengine", time: rec.time, line: line, url: context.endpoint}
			}
		}
	}
	for _, pair := range pairs {
		name := strings.TrimSpace(text[pair[2]:pair[3]])
		value := text[pair[4]:pair[5]]
		if skipSettingNameRx.MatchString(name) || strings.Contains(value, "://") {
			continue
		}
		if strings.EqualFold(name, "riskLevels") {
			value += riskTail(text[pair[1]:])
		}
		add(name, value, context.description, context.component, context.endpoint)
	}
}

// mapFollows reports whether a heading is followed by a map or a list.
func mapFollows(rest string) bool {
	rest = strings.TrimLeft(rest, " \t")
	for len(rest) > 0 && (rest[0] == ':' || rest[0] == '=') {
		rest = strings.TrimLeft(rest[1:], " \t")
	}
	return strings.HasPrefix(rest, "[") || strings.HasPrefix(rest, "{")
}

// riskTail keeps a written risk level list attached to its setting.
func riskTail(text string) string {
	out := ""
	for {
		m := riskLevelsRx.FindString(text[len(out):])
		if m == "" {
			return out
		}
		next := text[len(out)+len(m):]
		if riskAssignRx.MatchString(next) {
			return out
		}
		out += m
	}
}
