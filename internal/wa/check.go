package wa

import (
	"encoding/json"
	"math"
	"strconv"
)

type CheckStatus string

const (
	StatusOK            CheckStatus = "ok"
	StatusCooldown      CheckStatus = "cooldown"
	StatusUnregistered  CheckStatus = "unregistered"
	StatusBlocked       CheckStatus = "blocked"
	StatusNumberBlocked CheckStatus = "number_blocked"
	StatusRateLimited   CheckStatus = "rate_limited"
	StatusInvalid       CheckStatus = "invalid"
	StatusError         CheckStatus = "error"
)

type CheckResult struct {
	Status            CheckStatus    `json:"status"`
	SMSWait           *int64         `json:"sms_wait,omitempty"`
	VoiceWait         *int64         `json:"voice_wait,omitempty"`
	FlashWait         *int64         `json:"flash_wait,omitempty"`
	RetryAfter        *int64         `json:"retry_after,omitempty"`
	WaOldWait         *int64         `json:"wa_old_wait,omitempty"`
	Reason            string         `json:"reason,omitempty"`
	LikelyRateLimited bool           `json:"likely_rate_limited"`
	UniformWaits      bool           `json:"uniform_waits"`
	Authentic         bool           `json:"authentic"`
	FallbackMethods   []string       `json:"fallback_methods,omitempty"`
	NumberBlocked     bool           `json:"number_blocked"`
	CustomBlockScreen bool           `json:"custom_block_screen"`
	Raw               map[string]any `json:"-"`
}

var waitFields = []string{
	"sms_wait", "voice_wait", "flash_wait", "email_otp_wait", "send_sms_wait", "wa_old_wait",
}

func asNumber(v any) *int64 {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return &i
		}
		if f, err := n.Float64(); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			i := int64(f)
			return &i
		}
	case float64:
		if n == math.Trunc(n) {
			i := int64(n)
			return &i
		}
	case int64:
		i := n
		return &i
	case int:
		i := int64(n)
		return &i
	case string:
		if i, err := strconv.ParseInt(n, 10, 64); err == nil {
			return &i
		}
	}
	return nil
}

func hasUniformWaits(raw map[string]any) bool {
	waits := make([]int64, 0, len(waitFields))
	for _, field := range waitFields {
		if v := asNumber(raw[field]); v != nil {
			waits = append(waits, *v)
		}
	}
	if len(waits) < 3 {
		return false
	}
	for _, v := range waits[1:] {
		if v != waits[0] {
			return false
		}
	}
	return true
}

func isAuthenticResponse(raw map[string]any) bool {
	if _, ok := raw["fallback_methods"].([]any); ok {
		return true
	}
	_, ok := raw["num_visible_dbs_methods"]
	return ok
}

func isNumberBlocked(raw map[string]any) bool {
	reason, _ := raw["reason"].(string)
	if reason != "blocked" {
		return false
	}
	if v, ok := raw["violation_type"]; ok && v != nil {
		return true
	}
	if v, ok := raw["in_app_ban_appeal"].(bool); ok && v {
		return true
	}
	return false
}

// NormalizeResponse ports ../phicare/core/services/check.ts normalizeResponse.
func NormalizeResponse(raw map[string]any) *CheckResult {
	reason, _ := raw["reason"].(string)
	smsWait := asNumber(raw["sms_wait"])
	voiceWait := asNumber(raw["voice_wait"])
	flashWait := asNumber(raw["flash_wait"])
	retryAfter := asNumber(raw["retry_after"])
	waOldWait := asNumber(raw["wa_old_wait"])
	uniform := hasUniformWaits(raw)
	authentic := isAuthenticResponse(raw)
	numberBlocked := isNumberBlocked(raw)
	customBlock, _ := raw["custom_block_screen"].(bool)

	var fallback []string
	if arr, ok := raw["fallback_methods"].([]any); ok {
		for _, item := range arr {
			if s, ok := item.(string); ok {
				fallback = append(fallback, s)
			}
		}
	}

	likelyRateLimited := !authentic && (reason == "no_routes" || uniform)

	res := &CheckResult{
		SMSWait:           smsWait,
		VoiceWait:         voiceWait,
		FlashWait:         flashWait,
		RetryAfter:        retryAfter,
		WaOldWait:         waOldWait,
		Reason:            reason,
		LikelyRateLimited: likelyRateLimited,
		UniformWaits:      uniform,
		Authentic:         authentic,
		FallbackMethods:   fallback,
		NumberBlocked:     numberBlocked,
		CustomBlockScreen: customBlock,
		Raw:               raw,
	}

	switch {
	case reason == "too_recent" || reason == "too_many":
		if likelyRateLimited {
			res.Status = StatusRateLimited
			return res
		}
		hasPositive := (smsWait != nil && *smsWait > 0) ||
			(voiceWait != nil && *voiceWait > 0) ||
			(flashWait != nil && *flashWait > 0)
		if hasPositive {
			res.Status = StatusCooldown
		} else {
			res.Status = StatusOK
		}
	case reason == "incorrect":
		res.Status = StatusUnregistered
	case reason == "blocked":
		if numberBlocked {
			res.Status = StatusNumberBlocked
		} else {
			res.Status = StatusBlocked
		}
	case numberBlocked:
		res.Status = StatusNumberBlocked
	case reason == "no_routes":
		if likelyRateLimited {
			res.Status = StatusRateLimited
		} else {
			res.Status = StatusOK
		}
	case reason == "old_version" || reason == "bad_token" || reason == "temporarily_unavailable":
		res.Status = StatusError
	case smsWait != nil:
		if *smsWait > 0 {
			res.Status = StatusCooldown
		} else {
			res.Status = StatusOK
		}
	default:
		res.Status = StatusError
	}
	return res
}

func (r *CheckResult) WaitFor(method string) *int64 {
	if r == nil {
		return nil
	}
	switch method {
	case MethodSMS:
		return r.SMSWait
	case MethodVoice:
		return r.VoiceWait
	case MethodFlash:
		return r.FlashWait
	case MethodWAOld:
		return r.WaOldWait
	default:
		return nil
	}
}

func IsAuthenticResult(r *CheckResult) bool {
	return r != nil && (r.Authentic || r.Reason == "incorrect")
}

// IsConclusiveResult reports whether r is a trustworthy answer about the number.
func IsConclusiveResult(r *CheckResult) bool {
	if r == nil {
		return false
	}
	if IsAuthenticResult(r) {
		return true
	}
	if r.Status != StatusCooldown {
		return false
	}
	for _, w := range []*int64{r.SMSWait, r.VoiceWait, r.FlashWait, r.RetryAfter} {
		if w != nil && *w > 0 {
			return true
		}
	}
	return false
}
