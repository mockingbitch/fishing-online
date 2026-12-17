// Command ptreport turns the playtest record of the server
// (PLAYTEST_RECORD_DIR) and the facilitator's marks (cmd/ptmark) into the
// markdown tables of docs/playtests/*-script.md, section 6.
//
//	go run ./cmd/ptreport -dir=$PT/record -db="$PT_DB" [-tables=summary,casts,...] [-out=report.md]
//
// The database is read once, read-only, to map the logins of the p marks to
// account ids (SELECT id, username FROM users WHERE username = ANY($1)).
// The report names players by their code (P1, N2) only: never an account
// id or a login. Without -db every part is reported as having no account.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ufj/server/internal/playtest"
)

// lookupFunc maps logins to account ids; logins it does not know are left
// out.
type lookupFunc func(ctx context.Context, logins []string) (map[string]string, error)

func main() {
	o := defaultOptions()
	dir := flag.String("dir", "", "the playtest record directory (PLAYTEST_RECORD_DIR of the server)")
	db := flag.String("db", "", "PostgreSQL URL of the playtest server's database (read-only use: logins to account ids)")
	tables := flag.String("tables", strings.Join(allTables, ","), "tables to print, comma-separated: "+strings.Join(allTables, ","))
	out := flag.String("out", "", "write the report here instead of stdout")
	flag.Float64Var(&o.signSmallS, "sign-small-s", o.signSmallS, "part C: how long a small ring (dimples) shows, s (signField.ts)")
	flag.Float64Var(&o.signWideS, "sign-wide-s", o.signWideS, "part C: how long a wide ring (swirl) shows, s (signField.ts)")
	flag.Float64Var(&o.markLagS, "mark-lag-s", o.markLagS, "part C: the f marks are typed this many seconds after the player spoke")
	flag.StringVar(&o.snakehead, "snakehead", o.snakehead, "species id of the snakehead tables")
	t12d := flag.String("t12d-periods", strings.Join(o.t12dPeriods, ","), "periods of the T12d table")
	t12dRegions := flag.String("t12d-regions", strings.Join(o.t12dRegions, ","), "habitat regions (where the float landed) of the T12d table")
	flag.Float64Var(&o.guessSignalS, "guess-signal-s", o.guessSignalS, "a g mark fits the bites that started at most this many seconds before it")
	flag.Float64Var(&o.guessFightS, "guess-fight-s", o.guessFightS, "a G mark fits the results at most this many seconds before it")
	flag.Float64Var(&o.p1LearnS, "p1-learn-s", o.p1LearnS, "3S D: the first seconds of the part are for learning and not counted in P1")
	flag.Float64Var(&o.crowdLimitS, "crowd-limit-s", o.crowdLimitS, "CROWD: a chain wait longer than this counts against criterion 2")
	flag.Float64Var(&o.crowdGapS, "crowd-gap-s", o.crowdGapS, "CROWD: chains with a gap longer than this (s) with no float in the water are counted apart (assumed value)")
	t12dArc := flag.String("t12d-arc", "", "T12d: also keep only casts made standing on this arc around the lake center, degrees from,to (CL part 3: 200,219); empty = no standing filter")
	t12dCenter := flag.String("t12d-arc-center", "0,60", "T12d: center x,z of -t12d-arc (the lake center)")
	parts := flag.String("parts", "", "report only these parts (names of the p marks, comma-separated)")
	configs := flag.String("configs", "", "report only parts with these configurations (comma-separated)")
	names := flag.String("names", "", "part names of the script tables, key=name comma-separated (keys 3s-a…3s-g, cl-1, cl-2, cl-3, dn-q2 with + between names, dn-c, crowd); defaults follow the playtest pack: B1-A…B1-G, B2-1…B2-3, B3-A+B3-B+B3-D, B3-C, B4-G1")
	utc := flag.Bool("utc", false, "print times in UTC instead of local time")
	flag.Parse()
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "ptreport: -dir is required")
		os.Exit(2)
	}
	o.tables = nil
	for _, t := range strings.Split(*tables, ",") {
		t = strings.TrimSpace(t)
		if !slices.Contains(allTables, t) {
			fmt.Fprintf(os.Stderr, "ptreport: unknown table %q (%s)\n", t, strings.Join(allTables, ","))
			os.Exit(2)
		}
		o.tables = append(o.tables, t)
	}
	o.t12dPeriods = strings.Split(*t12d, ",")
	o.t12dRegions = strings.Split(*t12dRegions, ",")
	if *t12dArc != "" {
		a, err := parseArc(*t12dArc, *t12dCenter)
		if err != nil {
			fmt.Fprintln(os.Stderr, "ptreport:", err)
			os.Exit(2)
		}
		o.t12dArc = &a
	}
	o.parts, o.configs = list(*parts), list(*configs)
	for _, kv := range list(*names) {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			fmt.Fprintf(os.Stderr, "ptreport: -names: %q is not key=name\n", kv)
			os.Exit(2)
		}
		if err := o.names.set(k, v); err != nil {
			fmt.Fprintln(os.Stderr, "ptreport: -names:", err)
			os.Exit(2)
		}
	}
	if *utc {
		o.loc = time.UTC
	}
	var lookup lookupFunc
	if *db != "" {
		lookup = func(ctx context.Context, logins []string) (map[string]string, error) {
			return dbLookup(ctx, *db, logins)
		}
	} else {
		fmt.Fprintln(os.Stderr, "ptreport: no -db: parts cannot be matched to accounts")
	}
	text, err := run(context.Background(), *dir, lookup, o)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ptreport:", err)
		os.Exit(1)
	}
	if *out == "" {
		fmt.Print(text)
		return
	}
	if err := os.WriteFile(*out, []byte(text), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "ptreport:", err)
		os.Exit(1)
	}
}

// run loads dir, maps the logins and renders the report.
func run(ctx context.Context, dir string, lookup lookupFunc, o options) (string, error) {
	in, err := load(dir)
	if err != nil {
		return "", err
	}
	var logins []string
	for _, mk := range in.marks {
		if mk.Kind == playtest.MarkPart && !slices.Contains(logins, mk.Login) {
			logins = append(logins, mk.Login)
		}
	}
	uids := map[string]string{}
	if lookup != nil && len(logins) > 0 {
		uids, err = lookup(ctx, logins)
		if err != nil {
			return "", fmt.Errorf("look up the accounts: %w", err)
		}
	}
	return report(build(in, uids, o), o), nil
}

// list splits a comma-separated flag; empty gives none.
func list(s string) []string {
	var out []string
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// dbLookup reads the account ids of logins, in a read-only transaction.
func dbLookup(ctx context.Context, url string, logins []string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.RuntimeParams["default_transaction_read_only"] = "on"
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer conn.Close(context.Background())
	rows, err := conn.Query(ctx, "SELECT id::text, username FROM users WHERE username = ANY($1)", logins)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[name] = id
	}
	return out, rows.Err()
}

// parseArc reads "from,to" degrees and the "x,z" center of an arc filter.
func parseArc(arc, center string) (arcFilter, error) {
	pair := func(s, what string) (float64, float64, error) {
		a, b, ok := strings.Cut(s, ",")
		if !ok {
			return 0, 0, fmt.Errorf("%s %q: want two numbers separated by a comma", what, s)
		}
		x, err1 := strconv.ParseFloat(strings.TrimSpace(a), 64)
		y, err2 := strconv.ParseFloat(strings.TrimSpace(b), 64)
		if err1 != nil || err2 != nil {
			return 0, 0, fmt.Errorf("%s %q: want two numbers separated by a comma", what, s)
		}
		return x, y, nil
	}
	from, to, err := pair(arc, "-t12d-arc")
	if err != nil {
		return arcFilter{}, err
	}
	if from < 0 || from >= 360 || to < 0 || to >= 360 {
		return arcFilter{}, fmt.Errorf("-t12d-arc %q: degrees must be in [0, 360)", arc)
	}
	cx, cz, err := pair(center, "-t12d-arc-center")
	if err != nil {
		return arcFilter{}, err
	}
	return arcFilter{from: from, to: to, cx: cx, cz: cz}, nil
}
