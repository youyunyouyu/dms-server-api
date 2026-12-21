// Package main implements a lightweight MySQL CLI tool for DBA and AI agent use.
//
// Usage:
//
//	mysqlcli -h host -P port -u user -p password -d database [-e "SQL"]
//
// Without -e flag, enters interactive mode (readline).
package main

import (
	"bufio"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

type config struct {
	host     string
	port     int
	user     string
	password string
	database string
	execute  string
	dsn      string
}

func parseFlags() *config {
	cfg := &config{}
	flag.StringVar(&cfg.host, "h", "127.0.0.1", "MySQL host")
	flag.IntVar(&cfg.port, "P", 3306, "MySQL port")
	flag.StringVar(&cfg.user, "u", "root", "MySQL user")
	flag.StringVar(&cfg.password, "p", "", "MySQL password")
	flag.StringVar(&cfg.database, "d", "", "MySQL database")
	flag.StringVar(&cfg.execute, "e", "", "Execute SQL statement and exit")
	flag.StringVar(&cfg.dsn, "dsn", "", "Direct DSN (overrides other flags)")
	flag.Parse()
	return cfg
}

func (c *config) buildDSN() string {
	if c.dsn != "" {
		return c.dsn
	}
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local&multiStatements=true",
		c.user, c.password, c.host, c.port, c.database)
}

func connect(cfg *config) (*sql.DB, error) {
	db, err := sql.Open("mysql", cfg.buildDSN())
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}
	db.SetMaxOpenConns(2)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return db, nil
}

// queryAndPrint executes queries and prints results in a readable format.
// Supports multi-statement with multiple result sets.
func queryAndPrint(db *sql.DB, sqlText string) error {
	sqlText = strings.TrimSpace(sqlText)
	if sqlText == "" {
		return nil
	}

	// Try Query first (handles both SELECT and multi-statement)
	rows, err := db.Query(sqlText)
	if err != nil {
		// Try Exec for non-SELECT statements
		result, execErr := db.Exec(sqlText)
		if execErr != nil {
			return fmt.Errorf("query: %w", err)
		}
		affected, _ := result.RowsAffected()
		fmt.Printf("OK, affected %d row(s)\n", affected)
		return nil
	}
	defer rows.Close()

	resultSetIdx := 0
	for {
		if resultSetIdx > 0 {
			fmt.Println() // separator between result sets
		}

		columns, err := rows.Columns()
		if err != nil {
			return fmt.Errorf("columns: %w", err)
		}

		// Collect all rows
		var data [][]string
		for rows.Next() {
			values := make([]sql.NullString, len(columns))
			scanArgs := make([]interface{}, len(columns))
			for i := range values {
				scanArgs[i] = &values[i]
			}
			if err := rows.Scan(scanArgs...); err != nil {
				return fmt.Errorf("scan: %w", err)
			}
			row := make([]string, len(columns))
			for i, v := range values {
				if v.Valid {
					row[i] = v.String
				} else {
					row[i] = "NULL"
				}
			}
			data = append(data, row)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("rows: %w", err)
		}

		printTable(columns, data)
		fmt.Printf("\n%d row(s) in set\n", len(data))

		// Move to next result set
		if !rows.NextResultSet() {
			break
		}
		resultSetIdx++
	}
	return nil
}

func printTable(columns []string, data [][]string) {
	// Calculate column widths
	widths := make([]int, len(columns))
	for i, c := range columns {
		widths[i] = len(c)
	}
	for _, row := range data {
		for i, v := range row {
			if len(v) > widths[i] {
				widths[i] = len(v)
			}
		}
	}

	// Cap width
	for i := range widths {
		if widths[i] > 60 {
			widths[i] = 60
		}
	}

	// Print header
	printRow(columns, widths)
	printSeparator(widths)
	for _, row := range data {
		printRow(row, widths)
	}
}

func printRow(values []string, widths []int) {
	parts := make([]string, len(values))
	for i, v := range values {
		v = truncate(v, widths[i])
		parts[i] = fmt.Sprintf(" %-*s ", widths[i], v)
	}
	fmt.Println("|" + strings.Join(parts, "|") + "|")
}

func printSeparator(widths []int) {
	parts := make([]string, len(widths))
	for i, w := range widths {
		parts[i] = strings.Repeat("-", w+2)
	}
	fmt.Println("+" + strings.Join(parts, "+") + "+")
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

// interactive starts a simple REPL reading SQL statements line by line.
func interactive(db *sql.DB, dbName string) {
	reader := bufio.NewReader(os.Stdin)
	fmt.Printf("mysqlcli (%s)> ", dbName)

	var sb strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")

		// Commands
		switch strings.TrimSpace(line) {
		case "exit", "quit", "\\q":
			fmt.Println("Bye.")
			return
		case "":
			continue
		}

		sb.WriteString(line)
		sb.WriteString(" ")
		text := sb.String()

		// Execute if ends with ;
		if strings.HasSuffix(strings.TrimSpace(text), ";") {
			sqlText := strings.TrimSpace(text)
			sqlText = sqlText[:len(sqlText)-1] // remove trailing ;
			if err := queryAndPrint(db, sqlText); err != nil {
				fmt.Fprintln(os.Stderr, "ERROR:", err)
			}
			sb.Reset()
			fmt.Printf("mysqlcli (%s)> ", dbName)
		} else {
			fmt.Print("    -> ")
		}
	}
}

func main() {
	cfg := parseFlags()

	db, err := connect(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "连接失败:", err)
		os.Exit(1)
	}
	defer db.Close()

	// Show connection info
	var version, currentDB string
	db.QueryRow("SELECT VERSION()").Scan(&version)
	db.QueryRow("SELECT DATABASE()").Scan(&currentDB)
	fmt.Printf("已连接 MySQL %s, 数据库: %s\n\n", version, currentDB)

	if cfg.execute != "" {
		// Single-shot mode
		if err := queryAndPrint(db, cfg.execute); err != nil {
			fmt.Fprintln(os.Stderr, "ERROR:", err)
			os.Exit(1)
		}
		return
	}

	interactive(db, currentDB)
}
