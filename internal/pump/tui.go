package pump

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/distributed-fuel-management/internal/types"
)

// PumpTUI represents the terminal user interface for the fuel pump
type PumpTUI struct {
	fuelPump         *FuelPump
	progress         progress.Model
	width            int
	height           int
	transactionLog   []types.Transaction
	maxLogEntries    int
	lastUpdate       time.Time
	showHelp         bool
}

// NewPumpTUI creates a new TUI instance
func NewPumpTUI(fuelPump *FuelPump) *PumpTUI {
	prog := progress.New(progress.WithDefaultGradient())
	prog.ShowPercentage = true
	
	return &PumpTUI{
		fuelPump:      fuelPump,
		progress:      prog,
		maxLogEntries: 10,
		lastUpdate:    time.Now(),
		showHelp:      false,
	}
}

// Init initializes the TUI
func (m *PumpTUI) Init() tea.Cmd {
	return tea.Batch(
		tea.EnterAltScreen,
		m.tickCmd(),
	)
}

// Update handles TUI updates
func (m *PumpTUI) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.progress.Width = msg.Width - 4
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "h", "?":
			m.showHelp = !m.showHelp
			return m, nil
		case "r":
			// Restart simulator
			if m.fuelPump.GetSalesSimulator().IsActive() {
				m.fuelPump.GetSalesSimulator().Stop()
			} else {
				m.fuelPump.GetSalesSimulator().Start()
			}
			return m, nil
		case "c":
			// Clear transaction log
			m.transactionLog = m.transactionLog[:0]
			return m, nil
		}

	case tickMsg:
		m.updateData()
		cmds = append(cmds, m.tickCmd())

	case progressMsg:
		cmd = m.progress.SetPercent(float64(msg))
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

// View renders the TUI
func (m *PumpTUI) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	if m.showHelp {
		return m.renderHelp()
	}

	var sections []string

	// Header
	sections = append(sections, m.renderHeader())

	// Status section
	sections = append(sections, m.renderStatus())

	// Current prices section
	sections = append(sections, m.renderPrices())

	// Inventory section
	sections = append(sections, m.renderInventory())

	// Active transaction section
	sections = append(sections, m.renderActiveTransaction())

	// Transaction log section
	sections = append(sections, m.renderTransactionLog())

	// Footer
	sections = append(sections, m.renderFooter())

	return strings.Join(sections, "\n\n")
}

// renderHeader renders the header section
func (m *PumpTUI) renderHeader() string {
	title := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("205")).
		Render("🚗 Fuel Pump System")

	pumpID := lipgloss.NewStyle().
		Foreground(lipgloss.Color("241")).
		Render(fmt.Sprintf("Pump ID: %s", m.fuelPump.GetID()))

	timestamp := lipgloss.NewStyle().
		Foreground(lipgloss.Color("241")).
		Render(fmt.Sprintf("Last Update: %s", m.lastUpdate.Format("15:04:05")))

	headerStyle := lipgloss.NewStyle().
		Width(m.width).
		Align(lipgloss.Center).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62"))

	content := fmt.Sprintf("%s\n%s\n%s", title, pumpID, timestamp)
	return headerStyle.Render(content)
}

// renderStatus renders the status section
func (m *PumpTUI) renderStatus() string {
	status := m.fuelPump.GetStatus()
	
	connectionColor := lipgloss.Color("196") // Red
	if status["connection_status"] == "connected" {
		connectionColor = lipgloss.Color("46") // Green
	}

	simulatorColor := lipgloss.Color("196") // Red
	if status["simulator_active"].(bool) {
		simulatorColor = lipgloss.Color("46") // Green
	}

	statusItems := []string{
		fmt.Sprintf("Connection: %s", 
			lipgloss.NewStyle().Foreground(connectionColor).Render(status["connection_status"].(string))),
		fmt.Sprintf("Simulator: %s", 
			lipgloss.NewStyle().Foreground(simulatorColor).Render(getSimulatorStatus(status["simulator_active"].(bool)))),
		fmt.Sprintf("Dispensing: %s", 
			lipgloss.NewStyle().Foreground(getDispensingColor(status["is_dispensing"].(bool))).Render(getDispensingStatus(status["is_dispensing"].(bool)))),
		fmt.Sprintf("Pending Transactions: %d", status["pending_transactions"]),
	}

	statusStyle := lipgloss.NewStyle().
		Width(m.width).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Padding(1)

	return statusStyle.Render(strings.Join(statusItems, " | "))
}

// renderPrices renders the current prices section
func (m *PumpTUI) renderPrices() string {
	prices := m.fuelPump.GetMemoryStore().GetAllPrices()
	
	var priceItems []string
	fuelTypes := []types.FuelType{types.Fuel93, types.Fuel95, types.Fuel97, types.FuelDiesel, types.FuelKerosene}
	
	for _, fuelType := range fuelTypes {
		price, exists := prices[fuelType]
		priceStr := "N/A"
		if exists && price > 0 {
			priceStr = fmt.Sprintf("$%.2f/L", price)
		}
		
		priceItems = append(priceItems, fmt.Sprintf("%s: %s", string(fuelType), priceStr))
	}

	pricesStyle := lipgloss.NewStyle().
		Width(m.width).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Padding(1)

	title := lipgloss.NewStyle().Bold(true).Render("Current Prices")
	content := fmt.Sprintf("%s\n%s", title, strings.Join(priceItems, " | "))
	
	return pricesStyle.Render(content)
}

// renderInventory renders the inventory section
func (m *PumpTUI) renderInventory() string {
	inventory := m.fuelPump.GetMemoryStore().GetAllInventory()
	
	var inventoryItems []string
	fuelTypes := []types.FuelType{types.Fuel93, types.Fuel95, types.Fuel97, types.FuelDiesel, types.FuelKerosene}
	
	for _, fuelType := range fuelTypes {
		amount, exists := inventory[fuelType]
		amountStr := "0L"
		if exists {
			amountStr = fmt.Sprintf("%.1fL", amount)
		}
		
		// Color code based on inventory level
		color := lipgloss.Color("46") // Green
		if amount < 100 {
			color = lipgloss.Color("226") // Yellow
		}
		if amount < 50 {
			color = lipgloss.Color("196") // Red
		}
		
		inventoryItems = append(inventoryItems, fmt.Sprintf("%s: %s", 
			string(fuelType), 
			lipgloss.NewStyle().Foreground(color).Render(amountStr)))
	}

	inventoryStyle := lipgloss.NewStyle().
		Width(m.width).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Padding(1)

	title := lipgloss.NewStyle().Bold(true).Render("Inventory Levels")
	content := fmt.Sprintf("%s\n%s", title, strings.Join(inventoryItems, " | "))
	
	return inventoryStyle.Render(content)
}

// renderActiveTransaction renders the active transaction section
func (m *PumpTUI) renderActiveTransaction() string {
	activeTransaction := m.fuelPump.GetTransactionManager().GetActiveTransaction()
	
	transactionStyle := lipgloss.NewStyle().
		Width(m.width).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Padding(1)

	title := lipgloss.NewStyle().Bold(true).Render("Active Transaction")
	
	if activeTransaction == nil {
		content := fmt.Sprintf("%s\n%s", title, "No active transaction")
		return transactionStyle.Render(content)
	}

	// Calculate progress
	progress := 0.0
	if activeTransaction.RequestedL > 0 {
		progress = activeTransaction.DispensedL / activeTransaction.RequestedL
	}

	// Update progress bar
	m.progress.SetPercent(progress)

	transactionInfo := []string{
		fmt.Sprintf("ID: %s", activeTransaction.ID),
		fmt.Sprintf("Fuel: %s", activeTransaction.FuelType),
		fmt.Sprintf("Requested: %.1fL", activeTransaction.RequestedL),
		fmt.Sprintf("Dispensed: %.1fL", activeTransaction.DispensedL),
		fmt.Sprintf("Price: $%.2f/L", activeTransaction.PricePerL),
		fmt.Sprintf("Total: $%.2f", activeTransaction.TotalCost),
	}

	progressBar := m.progress.View()
	progressText := fmt.Sprintf("Progress: %.1f%% (%.1fL / %.1fL)", 
		progress*100, activeTransaction.DispensedL, activeTransaction.RequestedL)

	content := fmt.Sprintf("%s\n%s\n\n%s\n%s", 
		title, 
		strings.Join(transactionInfo, " | "),
		progressBar,
		progressText)
	
	return transactionStyle.Render(content)
}

// renderTransactionLog renders the transaction log section
func (m *PumpTUI) renderTransactionLog() string {
	logStyle := lipgloss.NewStyle().
		Width(m.width).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Padding(1)

	title := lipgloss.NewStyle().Bold(true).Render("Recent Transactions")
	
	if len(m.transactionLog) == 0 {
		content := fmt.Sprintf("%s\n%s", title, "No recent transactions")
		return logStyle.Render(content)
	}

	var logEntries []string
	// Show most recent transactions first
	start := 0
	if len(m.transactionLog) > m.maxLogEntries {
		start = len(m.transactionLog) - m.maxLogEntries
	}

	for i := len(m.transactionLog) - 1; i >= start; i-- {
		tx := m.transactionLog[i]
		duration := tx.EndTime.Sub(tx.StartTime)
		
		entry := fmt.Sprintf("[%s] %s: %.1fL @ $%.2f/L = $%.2f (%s)",
			tx.EndTime.Format("15:04:05"),
			tx.FuelType,
			tx.DispensedL,
			tx.PricePerL,
			tx.TotalCost,
			duration.Round(time.Second))
		
		logEntries = append(logEntries, entry)
	}

	content := fmt.Sprintf("%s\n%s", title, strings.Join(logEntries, "\n"))
	return logStyle.Render(content)
}

// renderFooter renders the footer section
func (m *PumpTUI) renderFooter() string {
	footerStyle := lipgloss.NewStyle().
		Width(m.width).
		Align(lipgloss.Center).
		Foreground(lipgloss.Color("241"))

	return footerStyle.Render("Press 'h' for help, 'r' to toggle simulator, 'c' to clear log, 'q' to quit")
}

// renderHelp renders the help screen
func (m *PumpTUI) renderHelp() string {
	helpStyle := lipgloss.NewStyle().
		Width(m.width).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Padding(2)

	title := lipgloss.NewStyle().Bold(true).Render("Help - Fuel Pump TUI")
	
	helpText := `
Keyboard Shortcuts:
  h, ?    - Toggle this help screen
  r       - Start/stop the sales simulator
  c       - Clear transaction log
  q       - Quit the application
  Ctrl+C  - Force quit

Display Sections:
  Status      - Connection status, simulator status, dispensing status
  Prices      - Current fuel prices per liter
  Inventory   - Available fuel amounts (color coded: green > 100L, yellow > 50L, red < 50L)
  Transaction - Active dispensing transaction with real-time progress bar
  Log         - Recent completed transactions (up to 10 entries)

The progress bar shows real-time dispensing progress during automated transactions.
Transactions are automatically generated when the simulator is active.
`

	content := fmt.Sprintf("%s\n%s\n\nPress 'h' again to return to main view", title, helpText)
	return helpStyle.Render(content)
}

// updateData updates the TUI data from the fuel pump
func (m *PumpTUI) updateData() {
	m.lastUpdate = time.Now()
	
	// Update transaction log with completed transactions
	pendingTx := m.fuelPump.GetMemoryStore().GetPendingTransactions()
	for _, tx := range pendingTx {
		if tx.Status == types.TxStatusCompleted {
			// Check if this transaction is already in the log
			found := false
			for _, logTx := range m.transactionLog {
				if logTx.ID == tx.ID {
					found = true
					break
				}
			}
			
			if !found {
				m.transactionLog = append(m.transactionLog, tx)
				
				// Keep only the most recent entries
				if len(m.transactionLog) > m.maxLogEntries*2 {
					m.transactionLog = m.transactionLog[m.maxLogEntries:]
				}
			}
		}
	}
}

// Message types for TUI updates
type tickMsg time.Time
type progressMsg float64

// tickCmd returns a command that sends a tick message
func (m *PumpTUI) tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// Helper functions
func getSimulatorStatus(active bool) string {
	if active {
		return "ACTIVE"
	}
	return "STOPPED"
}

func getDispensingStatus(dispensing bool) string {
	if dispensing {
		return "DISPENSING"
	}
	return "IDLE"
}

func getDispensingColor(dispensing bool) lipgloss.Color {
	if dispensing {
		return lipgloss.Color("226") // Yellow
	}
	return lipgloss.Color("46") // Green
}

// RunTUI starts the TUI application
func RunTUI(fuelPump *FuelPump) error {
	tui := NewPumpTUI(fuelPump)
	
	p := tea.NewProgram(tui, tea.WithAltScreen())
	_, err := p.Run()
	
	return err
}