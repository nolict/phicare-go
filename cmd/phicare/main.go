package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"text/tabwriter"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/abib/phicare-go/internal/bot"
	"github.com/abib/phicare-go/internal/db"
	"github.com/abib/phicare-go/internal/wa"
)

type checkFlags struct {
	file        string
	method      string
	attempts    int
	workers     int
	timeout     time.Duration
	proxy       string
	sessionBase string
	jsonOut     bool
	verbose     bool
	parallel    int
}

type numberReport struct {
	Number    string   `json:"number"`
	Status    string   `json:"status"`
	Reason    string   `json:"reason,omitempty"`
	Wait      *int64   `json:"wait"`
	SMS       *int64   `json:"sms_wait,omitempty"`
	Voice     *int64   `json:"voice_wait,omitempty"`
	Flash     *int64   `json:"flash_wait,omitempty"`
	WaOld     *int64   `json:"wa_old_wait,omitempty"`
	Retry     *int64   `json:"retry_after,omitempty"`
	Auth      bool     `json:"authentic"`
	RateLim   bool     `json:"likely_rate_limited"`
	Fallback  []string `json:"fallback_methods,omitempty"`
	Tries     int      `json:"attempts"`
	ElapsedMs int64    `json:"elapsed_ms"`
	Winner    string   `json:"winner,omitempty"`
	Error     string   `json:"error,omitempty"`
}

func main() {
	loadDotEnv(".env")
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "check":
		os.Exit(runCheck(os.Args[2:]))
	case "bot":
		os.Exit(runBot(os.Args[2:]))
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: phicare <check|bot> [flags]")
}

// loadDotEnv reads KEY=VALUE lines from path without overriding variables that
// are already set in the environment. Missing file is ignored.
func loadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') ||
				(value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
}

func runBot(args []string) int {
	fs := flag.NewFlagSet("bot", flag.ContinueOnError)
	token := fs.String("token", os.Getenv("BOT_TOKEN"), "Telegram bot token (default $BOT_TOKEN)")
	proxyURL := fs.String("proxy", os.Getenv("GHOSTPROXY_URL"), "proxy gateway URL (default $GHOSTPROXY_URL)")
	method := fs.String("method", wa.MethodWAOld, "otp method: sms|voice|flash|wa_old")
	attempts := fs.Int("attempts", 8, "max proxy sessions per number")
	workers := fs.Int("workers", 3, "parallel sessions per number")
	timeout := fs.Duration("timeout", 8*time.Second, "per-attempt timeout")
	databaseURL := fs.String("database", os.Getenv("DATABASE_URL"), "PostgreSQL URL (default $DATABASE_URL)")
	ownerRaw := fs.String("owner-id", os.Getenv("OWNER_ID"), "owner Telegram id (comma-separated)")
	allowedRaw := fs.String("allowed-chats", os.Getenv("ALLOWED_CHAT_IDS"), "comma-separated allowed Telegram chat ids (empty = all)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *token == "" {
		fmt.Fprintln(os.Stderr, "bot token required: pass --token or set BOT_TOKEN")
		return 2
	}
	if *proxyURL == "" {
		fmt.Fprintln(os.Stderr, "proxy required: pass --proxy or set GHOSTPROXY_URL")
		return 2
	}
	if *databaseURL == "" {
		fmt.Fprintln(os.Stderr, "database required: pass --database or set DATABASE_URL")
		return 2
	}
	ownerIDs, err := parseIDList(*ownerRaw)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid owner id: %v\n", err)
		return 2
	}
	if len(ownerIDs) == 0 {
		log.Printf("warning: OWNER_ID is empty; no one can access owner-only menus")
	}
	if !wa.ValidMethod(*method) {
		fmt.Fprintf(os.Stderr, "invalid method %q\n", *method)
		return 2
	}

	engine, err := wa.NewEngine(wa.CheckOptions{
		Config:      wa.DefaultConfig(),
		Method:      *method,
		MaxAttempts: *attempts,
		Workers:     *workers,
		Timeout:     *timeout,
		ProxyURL:    *proxyURL,
		SessionID:   "tg" + randomHex(4),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	allowed := make(map[int64]bool)
	for _, part := range strings.Split(*allowedRaw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid chat id %q\n", part)
			return 2
		}
		allowed[id] = true
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := db.Open(ctx, *databaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "database init failed: %v\n", err)
		return 1
	}
	defer store.Close()
	if err := store.ExpireLapsedVIP(ctx); err != nil {
		log.Printf("expire lapsed vip: %v", err)
	}

	api, err := tgbotapi.NewBotAPI(*token)
	if err != nil {
		fmt.Fprintf(os.Stderr, "telegram init failed: %v\n", err)
		return 1
	}
	log.Printf("phicare bot started as @%s", api.Self.UserName)

	b := bot.New(bot.Config{
		API:      api,
		Engine:   engine,
		Store:    store,
		Method:   *method,
		Allowed:  allowed,
		OwnerIDs: ownerIDs,
		ProxyURL: *proxyURL,
	})
	if err := b.Run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func parseIDList(raw string) ([]int64, error) {
	var out []int64
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", part, err)
		}
		out = append(out, id)
	}
	return out, nil
}

func runCheck(args []string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	var f checkFlags
	fs.StringVar(&f.file, "file", "", "file with one phone number per line")
	fs.StringVar(&f.method, "method", wa.MethodWAOld, "otp method: sms|voice|flash|wa_old")
	fs.IntVar(&f.attempts, "attempts", 8, "max proxy sessions per number")
	fs.IntVar(&f.workers, "workers", 3, "parallel sessions per number")
	fs.DurationVar(&f.timeout, "timeout", 8*time.Second, "per-attempt timeout")
	fs.StringVar(&f.proxy, "proxy", os.Getenv("GHOSTPROXY_URL"), "proxy gateway URL (default $GHOSTPROXY_URL)")
	fs.StringVar(&f.sessionBase, "session-prefix", "", "session id prefix (default random)")
	fs.BoolVar(&f.jsonOut, "json", false, "emit JSON")
	fs.BoolVar(&f.verbose, "verbose", false, "print per-attempt details to stderr")
	fs.IntVar(&f.parallel, "parallel", 24, "numbers checked concurrently")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !wa.ValidMethod(f.method) {
		fmt.Fprintf(os.Stderr, "invalid method %q\n", f.method)
		return 2
	}
	if f.proxy == "" {
		fmt.Fprintln(os.Stderr, "proxy required: pass --proxy or set GHOSTPROXY_URL")
		return 2
	}

	numbers := append([]string{}, fs.Args()...)
	if f.file != "" {
		fileNumbers, err := readNumbers(f.file)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		numbers = append(numbers, fileNumbers...)
	}
	if len(numbers) == 0 {
		fmt.Fprintln(os.Stderr, "no numbers given")
		return 2
	}

	prefix := f.sessionBase
	if prefix == "" {
		prefix = "pc" + randomHex(4)
	}
	cfg := wa.DefaultConfig()
	engine, err := wa.NewEngine(wa.CheckOptions{
		Config:      cfg,
		Method:      f.method,
		MaxAttempts: f.attempts,
		Workers:     f.workers,
		Timeout:     f.timeout,
		ProxyURL:    f.proxy,
		SessionID:   prefix,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}

	parallel := f.parallel
	if parallel < 1 {
		parallel = 1
	}
	reports := make([]numberReport, len(numbers))
	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	started := time.Now()
	for i, number := range numbers {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, number string) {
			defer wg.Done()
			defer func() { <-sem }()
			reports[i] = checkOne(engine, number, f.method, f.verbose)
		}(i, number)
	}
	wg.Wait()
	elapsed := time.Since(started)

	if f.jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"method":     f.method,
			"elapsed_ms": elapsed.Milliseconds(),
			"mode":       "walk",
			"results":    reports,
		})
		return 0
	}

	printTable(reports, f.method)
	fmt.Printf("\n%d numbers in %s (method=%s)\n", len(reports), elapsed.Round(100*time.Millisecond), f.method)
	return 0
}

func checkOne(engine *wa.Engine, number, method string, verbose bool) numberReport {
	rep := numberReport{Number: wa.NormalizeNumber(number)}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	started := time.Now()
	out, err := engine.Check(ctx, number)
	rep.ElapsedMs = time.Since(started).Milliseconds()
	if err != nil {
		rep.Status = "error"
		rep.Error = err.Error()
		return rep
	}
	rep.Tries = len(out.Attempts)
	rep.Winner = out.Winner
	if out.Result == nil {
		rep.Status = "error"
		if len(out.Attempts) > 0 {
			rep.Error = out.Attempts[len(out.Attempts)-1].Err
		}
		if rep.Error == "" {
			rep.Error = "no usable response"
		}
		return rep
	}
	r := out.Result
	rep.Status = string(r.Status)
	rep.Reason = r.Reason
	rep.Auth = wa.IsAuthenticResult(r) || r.Status == wa.StatusNumberBlocked
	rep.RateLim = r.LikelyRateLimited
	rep.Fallback = r.FallbackMethods
	rep.Wait = r.WaitFor(method)
	rep.SMS = r.SMSWait
	rep.Voice = r.VoiceWait
	rep.Flash = r.FlashWait
	rep.WaOld = r.WaOldWait
	rep.Retry = r.RetryAfter
	if verbose {
		for _, a := range out.Attempts {
			status := "no-result"
			raw := ""
			if a.Result != nil {
				status = string(a.Result.Status)
				if b, err := json.Marshal(a.Result.Raw); err == nil {
					raw = " raw=" + string(b)
				}
			}
			fmt.Fprintf(os.Stderr, "[%s] try=%d session=%s latency=%dms status=%s err=%s%s\n",
				rep.Number, a.Attempt+1, a.SessionID, a.Latency.Milliseconds(), status, a.Err, raw)
		}
	}
	return rep
}

func printTable(reports []numberReport, method string) {
	w := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NUMBER\tSTATUS\tAUTH\tWAIT\tSMS\tVOICE\tFLASH\tWA_OLD\tTRY\tTIME")
	for _, r := range reports {
		auth := "placeholder"
		if r.Auth {
			auth = "authentic"
		}
		if r.Status == "error" {
			auth = "-"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\t%.1fs\n",
			r.Number, r.Status, auth, fmtWait(r.Wait),
			fmtWait(r.SMS), fmtWait(r.Voice), fmtWait(r.Flash), fmtWait(r.WaOld), r.Tries,
			float64(r.ElapsedMs)/1000)
	}
	_ = w.Flush()
}

func fmtWait(v *int64) string {
	if v == nil {
		return "-"
	}
	s := *v
	if s < 0 {
		return fmt.Sprintf("%ds", s)
	}
	switch {
	case s >= 3600:
		return fmt.Sprintf("%dh%dm", s/3600, (s%3600)/60)
	case s >= 60:
		return fmt.Sprintf("%dm%ds", s/60, s%60)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

func readNumbers(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out, sc.Err()
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "0000"
	}
	return hex.EncodeToString(b)
}
