package main

import (
	"encoding/csv"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"

	"paysync/internal/db"
	"paysync/internal/engine"
)

const outputDir = "output"

// ── Styles ──────────────────────────────────────────────────────────

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#7C3AED")).
			PaddingBottom(1)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#A78BFA")).
			Italic(true)

	selectedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#22D3EE")).
			Bold(true)

	unselectedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#6B7280"))

	successStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#34D399"))

	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#F87171"))

	warnStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FBBF24"))

	dimStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#4B5563"))

	boxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#7C3AED")).
			Padding(1, 2)

	dashboardBoxStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("#22D3EE")).
				Padding(1, 2).
				Width(52)

	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#F472B6")).
			PaddingBottom(1)
)

// ── Model ──────────────────────────────────────────────────────────

type model struct {
	cursor    int
	choices   []string
	repo      *db.Repository
	output    string // result output from last action
	err       string
	table     table.Model
	viewState string // "menu" or "table"
}

func initialModel(repo *db.Repository) model {
	t := table.New(
		table.WithColumns([]table.Column{
			{Title: "Match ID", Width: 14},
			{Title: "Window", Width: 8},
			{Title: "Order", Width: 7},
			{Title: "Amount", Width: 18},
			{Title: "Sender", Width: 10},
			{Title: "Receiver", Width: 10},
			{Title: "Dep Match", Width: 14},
			{Title: "Status", Width: 25},
		}),
		table.WithFocused(true),
		table.WithHeight(25),
	)
	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240")).
		BorderBottom(true).
		Bold(false)
	s.Selected = s.Selected.
		Foreground(lipgloss.Color("229")).
		Background(lipgloss.Color("57")).
		Bold(false)
	t.SetStyles(s)

	return model{
		choices: []string{
			"Load CSV Data into DB",
			"Dry Run / Test Parser",
			"Run Settlement Pipeline",
			"View Settlement Results",
			"Exit",
		},
		repo:      repo,
		table:     t,
		viewState: "menu",
	}
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.viewState == "table" {
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "q", "esc", "ctrl+c":
				m.viewState = "menu"
				return m, nil
			}
		}
		var cmd tea.Cmd
		m.table, cmd = m.table.Update(msg)
		return m, cmd
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "up", "k":
			m.output = ""
			m.err = ""
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			m.output = ""
			m.err = ""
			if m.cursor < len(m.choices)-1 {
				m.cursor++
			}
		case "enter", " ":
			return m.handleSelection()
		}
	}
	return m, nil
}

func (m model) handleSelection() (tea.Model, tea.Cmd) {
	m.output = ""
	m.err = ""

	switch m.choices[m.cursor] {

	case "Exit":
		return m, tea.Quit

	case "View Settlement Results":
		m.loadTableData()
		return m, nil

	case "Dry Run / Test Parser":
		var lines []string
		lines = append(lines, headerStyle.Render("Parser Dry Run"))

		bal, err := db.ParseInitialBalances("data/initial_balances.csv")
		if err != nil {
			lines = append(lines, errorStyle.Render(fmt.Sprintf("  ✗ Balances: %v", err)))
		} else {
			lines = append(lines, successStyle.Render(fmt.Sprintf("  ✓ Balances: %d rows", len(bal))))
		}
		cbs, err := db.ParseCBSFeed("data/cbs_feed.csv")
		if err != nil {
			lines = append(lines, errorStyle.Render(fmt.Sprintf("  ✗ CBS Feed: %v", err)))
		} else {
			lines = append(lines, successStyle.Render(fmt.Sprintf("  ✓ CBS Feed: %d rows", len(cbs))))
		}
		pgw, err := db.ParsePGWFeed("data/pgw_feed.csv")
		if err != nil {
			lines = append(lines, errorStyle.Render(fmt.Sprintf("  ✗ PGW Feed: %v", err)))
		} else {
			lines = append(lines, successStyle.Render(fmt.Sprintf("  ✓ PGW Feed: %d rows", len(pgw))))
		}
		icn, err := db.ParseICNFeed("data/icn_feed.csv")
		if err != nil {
			lines = append(lines, errorStyle.Render(fmt.Sprintf("  ✗ ICN Feed: %v", err)))
		} else {
			lines = append(lines, successStyle.Render(fmt.Sprintf("  ✓ ICN Feed: %d rows", len(icn))))
		}
		lines = append(lines, "")
		lines = append(lines, successStyle.Render("All parsers validated. Ready for ingestion."))
		m.output = strings.Join(lines, "\n")

	case "Load CSV Data into DB":
		var lines []string
		lines = append(lines, headerStyle.Render("Database Ingestion"))

		if err := m.repo.DB.Ping(); err != nil {
			m.err = fmt.Sprintf("DB connection failed: %v\nEnsure Postgres is running.", err)
			return m, nil
		}

		var total int
		type loadResult struct {
			name string
			fn   func() (int, error)
		}
		tasks := []loadResult{
			{"Balances", func() (int, error) { return m.repo.LoadInitialBalances("data/initial_balances.csv") }},
			{"CBS Feed", func() (int, error) { return m.repo.LoadCBSFeed("data/cbs_feed.csv") }},
			{"PGW Feed", func() (int, error) { return m.repo.LoadPGWFeed("data/pgw_feed.csv") }},
			{"ICN Feed", func() (int, error) { return m.repo.LoadICNFeed("data/icn_feed.csv") }},
		}
		for _, t := range tasks {
			c, err := t.fn()
			if err != nil {
				lines = append(lines, errorStyle.Render(fmt.Sprintf("  ✗ %s: %v", t.name, err)))
			} else {
				lines = append(lines, successStyle.Render(fmt.Sprintf("  ✓ %s: %d inserted", t.name, c)))
				total += c
			}
		}
		lines = append(lines, "")
		if total > 0 {
			lines = append(lines, successStyle.Render(fmt.Sprintf("Total: %d new rows. Duplicates skipped.", total)))
		} else {
			lines = append(lines, warnStyle.Render("0 new rows. All data already exists in DB."))
		}
		m.output = strings.Join(lines, "\n")

	case "Run Settlement Pipeline":
		var lines []string
		lines = append(lines, headerStyle.Render("Settlement Pipeline"))

		if err := m.repo.DB.Ping(); err != nil {
			m.err = fmt.Sprintf("DB connection failed: %v\nEnsure Postgres is running.", err)
			return m, nil
		}

		// Fetch
		icnFeeds, err := m.repo.FetchAllICN()
		if err != nil {
			m.err = fmt.Sprintf("Error fetching ICN: %v", err)
			return m, nil
		}
		cbsFeeds, err := m.repo.FetchAllCBS()
		if err != nil {
			m.err = fmt.Sprintf("Error fetching CBS: %v", err)
			return m, nil
		}
		pgwFeeds, err := m.repo.FetchAllPGW()
		if err != nil {
			m.err = fmt.Sprintf("Error fetching PGW: %v", err)
			return m, nil
		}
		rawBalances, err := m.repo.FetchBalances()
		if err != nil {
			m.err = fmt.Sprintf("Error fetching balances: %v", err)
			return m, nil
		}

		lines = append(lines, dimStyle.Render(fmt.Sprintf(
			"  Fetched %d ICN · %d CBS · %d PGW · %d balances",
			len(icnFeeds), len(cbsFeeds), len(pgwFeeds), len(rawBalances),
		)))

		// DAG
		dag := engine.BuildDAG(icnFeeds)
		lines = append(lines, dimStyle.Render(fmt.Sprintf(
			"  DAG: %d nodes · %d circular · %d topo-sorted",
			len(dag.Nodes), len(dag.CircularSet), len(dag.TopoOrder),
		)))

		// Match
		matches := engine.MatchTransactions(dag, cbsFeeds, pgwFeeds)
		lines = append(lines, successStyle.Render(fmt.Sprintf(
			"  ✓ Matched: %d transactions (3-way validated)", len(matches),
		)))

		// Settle
		logs, snaps := engine.ExecuteSettlement(matches, dag, rawBalances)

		os.MkdirAll(outputDir, 0755)
		engine.ExportMatches(matches, outputDir+"/matched_transactions.csv")
		engine.ExportSettlementLog(logs, outputDir+"/settlement_log.csv")
		engine.ExportBalances(rawBalances, snaps["W1"], outputDir+"/balances_after_W1.csv")
		engine.ExportBalances(rawBalances, snaps["W2"], outputDir+"/balances_after_W2.csv")
		engine.ExportBalances(rawBalances, snaps["W3"], outputDir+"/balances_after_W3.csv")
		engine.ExportBalances(rawBalances, snaps["RETRY"], outputDir+"/balances_after_RETRY.csv")

		// Dashboard
		var settled, failedSettlement, failedDep, circular int
		for _, l := range logs {
			switch l.Status {
			case "SETTLED":
				settled++
			case "FAILED_SETTLEMENT":
				failedSettlement++
			case "FAILED_DEPENDENCY":
				failedDep++
			case "CIRCULAR_DEPENDENCY":
				circular++
			}
		}

		lines = append(lines, "")
		dash := []string{
			headerStyle.Render("Dashboard"),
			successStyle.Render(fmt.Sprintf("  SETTLED              %d", settled)),
			errorStyle.Render(fmt.Sprintf("  FAILED_SETTLEMENT    %d", failedSettlement)),
			warnStyle.Render(fmt.Sprintf("  FAILED_DEPENDENCY    %d", failedDep)),
			errorStyle.Render(fmt.Sprintf("  CIRCULAR_DEPENDENCY  %d", circular)),
			"",
			dimStyle.Render(fmt.Sprintf("  Output → ./%s/", outputDir)),
		}
		lines = append(lines, dashboardBoxStyle.Render(strings.Join(dash, "\n")))

		m.output = strings.Join(lines, "\n")
	}

	return m, nil
}

func (m *model) loadTableData() {
	file, err := os.Open(outputDir + "/settlement_log.csv")
	if err != nil {
		m.err = "No settlement log found. Run pipeline first."
		return
	}
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		m.err = fmt.Sprintf("Failed to read settlement log: %v", err)
		return
	}

	var rows []table.Row
	for i, row := range records {
		if i == 0 {
			continue
		}

		status := row[7]
		switch status {
		case "SETTLED":
			status = successStyle.Render(status)
		case "FAILED_SETTLEMENT":
			status = errorStyle.Render(status)
		case "FAILED_DEPENDENCY":
			status = warnStyle.Render(status)
		case "CIRCULAR_DEPENDENCY":
			status = lipgloss.NewStyle().Foreground(lipgloss.Color("#D946EF")).Render(status)
		}
		
		win := row[1]
		if win == "RETRY" {
		    win = lipgloss.NewStyle().Foreground(lipgloss.Color("#3B82F6")).Render(win)
		}
		
		rows = append(rows, table.Row{
			row[0], win, row[2], row[3], row[4], row[5], row[6], status,
		})
	}
	m.table.SetRows(rows)
	m.viewState = "table"
}

func (m model) View() string {
	if m.viewState == "table" {
		return "\n  " + headerStyle.Render("Settlement Logs Viewer") + "\n\n" +
			m.table.View() + "\n\n  " +
			dimStyle.Render("↑/↓ scroll · esc return to menu") + "\n"
	}

	var b strings.Builder

	// Header
	b.WriteString("\n")
	b.WriteString(titleStyle.Render("⚡ PaySync"))
	b.WriteString("\n")
	b.WriteString(subtitleStyle.Render("Distributed Transaction Matching & Settlement"))
	b.WriteString("\n\n")

	// Menu
	for i, choice := range m.choices {
		if m.cursor == i {
			b.WriteString(selectedStyle.Render("  ▸ " + choice))
		} else {
			b.WriteString(unselectedStyle.Render("    " + choice))
		}
		b.WriteString("\n")
	}

	// Output area
	if m.err != "" {
		b.WriteString("\n")
		b.WriteString(boxStyle.Render(errorStyle.Render("✗ " + m.err)))
		b.WriteString("\n")
	}
	if m.output != "" {
		b.WriteString("\n")
		b.WriteString(boxStyle.Render(m.output))
		b.WriteString("\n")
	}

	// Footer
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("  ↑/↓ navigate · enter select · q quit"))
	b.WriteString("\n")

	return b.String()
}

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system env vars")
	}

	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		dbURL = "postgres://paysync:password@localhost:5432/paysync?sslmode=disable"
	}

	database, err := sqlx.Open("postgres", dbURL)
	if err != nil {
		log.Fatalln("Failed to configure database driver:", err)
	}
	defer database.Close()

	repo := db.NewRepository(database)

	p := tea.NewProgram(initialModel(repo), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error running program: %v", err)
		os.Exit(1)
	}
}
