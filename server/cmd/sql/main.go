// Command sql runs each SQL statement from stdin (separated by lines of ---) against SUPABASE_DB_URL and prints the
// rows, or the error, with the password masked. The test-site checks in test/staging use it; see run.sh there.
package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
)

func main() {
	ctx := context.Background()
	c, err := pgx.Connect(ctx, os.Getenv("SUPABASE_DB_URL"))
	if err != nil {
		fmt.Println("connect:", strings.ReplaceAll(err.Error(), os.Getenv("SUPABASE_DB_PASSWORD"), "***"))
		os.Exit(1)
	}
	defer c.Close(ctx)
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	var b strings.Builder
	run := func() {
		q := strings.TrimSpace(b.String())
		b.Reset()
		if q == "" {
			return
		}
		if strings.HasPrefix(q, "begin") { // several statements: simple protocol
			tag, err := c.Exec(ctx, q)
			fmt.Printf("exec %v %v\n", tag, err)
			return
		}
		rows, err := c.Query(ctx, q)
		if err == nil {
			for rows.Next() {
				v, _ := rows.Values()
				fmt.Println("  ", v)
			}
			rows.Close()
			err = rows.Err()
		}
		first := strings.SplitN(q, "\n", 2)[0]
		if err != nil {
			fmt.Printf("ERR %s: %v\n", first, err)
		} else {
			fmt.Printf("ok  %s (%s)\n", first, rows.CommandTag())
		}
	}
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "---" {
			run()
			continue
		}
		b.WriteString(sc.Text() + "\n")
	}
	run()
}
