package wa

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/abib/phicare-go/internal/proxy"
)

type AttemptRecord struct {
	Attempt   int
	SessionID string
	Result    *CheckResult
	Err       string
	Latency   time.Duration
}

type Outcome struct {
	Result   *CheckResult
	Attempts []AttemptRecord
	Winner   string
}

type CheckOptions struct {
	Config      Config
	Method      string
	MaxAttempts int
	Workers     int
	Timeout     time.Duration
	ProxyURL    string
	SessionID   string // run prefix; attempts append -<n>
}

type Engine struct {
	opts    CheckOptions
	builder *proxy.SessionBuilder
	// sessionSeq makes every attempt across all numbers use its own proxy
	// session, so concurrent checks never share an exit IP.
	sessionSeq atomic.Uint64
}

func NewEngine(opts CheckOptions) (*Engine, error) {
	if opts.Method == "" {
		opts.Method = MethodWAOld
	}
	if !ValidMethod(opts.Method) {
		return nil, fmt.Errorf("unsupported method %q", opts.Method)
	}
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = 8
	}
	if opts.Workers <= 0 {
		opts.Workers = 3
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 8 * time.Second
	}
	if opts.Config.WAVersion == "" {
		opts.Config.WAVersion = DefaultWAVersion
	}
	if opts.Config.TokenSalt == "" {
		opts.Config.TokenSalt = DefaultWATokenSalt
	}
	if opts.Config.Endpoint == "" {
		opts.Config.Endpoint = DefaultRegistrationEndpoint
	}
	e := &Engine{opts: opts}
	if opts.ProxyURL != "" {
		b, err := proxy.Parse(opts.ProxyURL)
		if err != nil {
			return nil, err
		}
		e.builder = b
	}
	return e, nil
}

// WithProxy returns a copy of the engine that uses proxyURL with a new
// session prefix. The receiver stays unchanged.
func (e *Engine) WithProxy(proxyURL, sessionPrefix string) (*Engine, error) {
	opts := e.opts
	opts.ProxyURL = proxyURL
	if sessionPrefix != "" {
		opts.SessionID = sessionPrefix
	}
	return NewEngine(opts)
}

// Check probes number across fresh proxy sessions and stops at the first
// trustworthy (conclusive) answer.
func (e *Engine) Check(ctx context.Context, number string) (*Outcome, error) {
	return e.CheckMethod(ctx, number, e.opts.Method)
}

// CheckMethod is Check with an explicit OTP method override.
func (e *Engine) CheckMethod(ctx context.Context, number, method string) (*Outcome, error) {
	if method == "" {
		method = e.opts.Method
	}
	if !ValidMethod(method) {
		return nil, fmt.Errorf("unsupported method %q", method)
	}
	parsed, err := ParsePhone(number)
	if err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	out := &Outcome{}
	var (
		mu       sync.Mutex
		next     = 0
		winner   *CheckResult
		winnerID string
		last     *CheckResult
		records  []AttemptRecord
		wg       sync.WaitGroup
	)

	workers := e.opts.Workers
	if workers > e.opts.MaxAttempts {
		workers = e.opts.MaxAttempts
	}

	runAttempt := func(idx int) {
		sessionID := fmt.Sprintf("%s-%d", e.opts.SessionID, e.sessionSeq.Add(1))
		proxyURL := ""
		if e.builder != nil {
			proxyURL = e.builder.WithSession(sessionID)
		}

		params, err := BuildRegistrationPayload(e.opts.Config.WAVersion, e.opts.Config.TokenSalt,
			parsed.CountryCode, parsed.NationalNumber, method)
		if err != nil {
			mu.Lock()
			records = append(records, AttemptRecord{Attempt: idx, SessionID: sessionID, Err: err.Error()})
			mu.Unlock()
			return
		}
		ua, _ := BuildUserAgent(e.opts.Config.WAVersion)
		started := time.Now()
		raw, reqErr := RequestCode(runCtx, params, RequestOptions{
			Proxy:     proxyURL,
			Endpoint:  e.opts.Config.Endpoint,
			Timeout:   e.opts.Timeout,
			UserAgent: ua,
		})
		latency := time.Since(started)

		rec := AttemptRecord{Attempt: idx, SessionID: sessionID, Latency: latency}
		var result *CheckResult
		if reqErr != nil {
			if errors.Is(runCtx.Err(), context.Canceled) {
				return
			}
			rec.Err = reqErr.Error()
		} else {
			result = NormalizeResponse(raw)
			rec.Result = result
		}

		mu.Lock()
		records = append(records, rec)
		if result != nil {
			last = result
			conclusive := IsConclusiveResult(result) ||
				result.Status == StatusNumberBlocked || result.CustomBlockScreen
			if conclusive && winner == nil {
				winner = result
				winnerID = sessionID
				cancel()
			}
		}
		mu.Unlock()
	}

	worker := func() {
		defer wg.Done()
		for {
			mu.Lock()
			if winner != nil || next >= e.opts.MaxAttempts || runCtx.Err() != nil {
				mu.Unlock()
				return
			}
			idx := next
			next++
			mu.Unlock()
			runAttempt(idx)
		}
	}

	for range workers {
		wg.Add(1)
		go worker()
	}
	wg.Wait()

	out.Attempts = records
	if winner != nil {
		out.Result = winner
		out.Winner = winnerID
	} else {
		out.Result = last
	}
	return out, nil
}
