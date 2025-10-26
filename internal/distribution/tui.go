package distribution

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/distributed-fuel-management/internal/types"
)

// TUIModel represents the TUI state
type TUIModel struct {
	dc                *DistributionCenter
	currentView       ViewType
	selectedFuelType  int
	marginInput       string
	marginInputActive bool
	lastUpdate        time.Time
	errorMessage      string
	successMessage    string
	width             int
	height            int
}

type ViewType int

const (
	MainView ViewType = iota
	MarginAdjustView
	PumpStatusView
	TransactionView
)

// NewTUIModel creates a new TUI model
func NewTUIModel(dc *DistributionCenter) *TUIModel {
	return &TUIModel{
		dc:          dc,
		currentView: MainView,
		lastUpdate:  time.Now(),
	}
}

// Init initializes the TUI
func (m *TUIModel) Init() tea.Cmd {
	return tea.Batch(
		tea.EnterAltScreen,
		tickCmd(),
	)
}

// Update handles TUI updates
func (m *TUIModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		return m.handleKeyPress(msg)

	case tickMsg:
		m.lastUpdate = time.Now()
		return m, tickCmd()

	default:
		return m, nil
	}
}

// handleKeyPress handles keyboard input
func (m *TUIModel) handleKeyPress(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Clear messages on any key press
	m.errorMessage = ""
	m.successMessage = ""

	switch m.currentView {
	case MainView:
		return m.handleMainViewKeys(msg)
	case MarginAdjustView:
		return m.handleMarginAdjustKeys(msg)
	case PumpStatusView:
		return m.handlePumpStatusKeys(msg)
	case TransactionView:
		return m.handleTransactionKeys(msg)
	}

	return m, nil
}

// handleMainViewKeys handles keys in main view
func (m *TUIModel) handleMainViewKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "1":
		m.currentView = MarginAdjustView
		m.marginInput = fmt.Sprintf("%.1f", m.dc.GetProfitMargin()*100)
	case "2":
		m.currentView = PumpStatusView
	case "3":
		m.currentView = TransactionView
	case "r":
		// Refresh data
		m.lastUpdate = time.Now()
	}
	return m, nil
}

// handleMarginAdjustKeys handles keys in margin adjustment view
func (m *TUIModel) handleMarginAdjustKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.currentView = MainView
		m.marginInputActive = false
		m.marginInput = ""
	case "enter":
		if m.marginInputActive {
			return m.applyMarginChange()
		} else {
			m.marginInputActive = true
		}
	case "backspace":
		if m.marginInputActive && len(m.marginInput) > 0 {
			m.marginInput = m.marginInput[:len(m.marginInput)-1]
		}
	default:
		if m.marginInputActive && len(msg.String()) == 1 {
			char := msg.String()
			// Allow digits and decimal point
			if (char >= "0" && char <= "9") || char == "." {
				m.marginInput += char
			}
		}
	}
	return m, nil
}

// handlePumpStatusKeys handles keys in pump status view
func (m *TUIModel) handlePumpStatusKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.currentView = MainView
	}
	return m, nil
}

// handleTransactionKeys handles keys in transaction view
func (m *TUIModel) handleTransactionKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.currentView = MainView
	}
	return m, nil
}

// applyMarginChange applies the margin change
func (m *TUIModel) applyMarginChange() (tea.Model, tea.Cmd) {
	marginPercent, err := strconv.ParseFloat(m.marginInput, 64)
	if err != nil {
		m.errorMessage = "Invalid margin value"
		m.marginInputActive = false
		return m, nil
	}

	margin := marginPercent / 100.0
	if err := m.dc.SetProfitMargin(margin, "TUI", "Manual adjustment via TUI"); err != nil {
		m.errorMessage = fmt.Sprintf("Error setting margin: %v", err)
	} else {
		m.successMessage = fmt.Sprintf("Margin updated to %.1f%%", marginPercent)
	}

	m.marginInputActive = false
	m.currentView = MainView
	return m, nil
}

// View renders the TUI
func (m *TUIModel) View() string {
	switch m.currentView {
	case MainView:
		return m.renderMainView()
	case MarginAdjustView:
		return m.renderMarginAdjustView()
	case PumpStatusView:
		return m.renderPumpStatusView()
	case TransactionView:
		return m.renderTransactionView()
	}
	return ""
}

// renderMainView renders the main dashboard view
func (m *TUIModel) renderMainView() string {
	var b strings.Builder

	// Header
	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("15")).
		Background(lipgloss.Color("4")).
		Padding(0, 1)

	b.WriteString(headerStyle.Render(fmt.Sprintf("Distribution Center: %s", m.dc.id)))
	b.WriteString("\n\n")

	// Current prices section
	pricesStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("6")).
		Padding(1, 2).
		Width(50)

	currentPrices := m.dc.GetCurrentPrices()
	basePrices := m.dc.GetBasePrices()
	margin := m.dc.GetProfitMargin()

	pricesContent := fmt.Sprintf("Current Fuel Prices (Margin: %.1f%%)\n\n", margin*100)

	fuelTypes := []types.FuelType{types.Fuel93, types.Fuel95, types.Fuel97, types.FuelDiesel, types.FuelKerosene}
	for _, fuelType := range fuelTypes {
		basePrice := basePrices[fuelType]
		finalPrice := currentPrices[fuelType]
		pricesContent += fmt.Sprintf("%-10s: $%.2f -> $%.2f\n", fuelType, basePrice, finalPrice)
	}

	b.WriteString(pricesStyle.Render(pricesContent))
	b.WriteString("\n\n")

	// Network status section
	statusStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("2")).
		Padding(1, 2).
		Width(50)

	statusContent := "Network Status\n\n"
	statusContent += fmt.Sprintf("Headquarters: %s\n", m.getHQConnectionStatus())
	statusContent += fmt.Sprintf("Connected Pumps: %d\n", m.getConnectedPumpsCount())
	statusContent += fmt.Sprintf("Last Update: %s\n", m.lastUpdate.Format("15:04:05"))

	b.WriteString(statusStyle.Render(statusContent))
	b.WriteString("\n\n")

	// Menu options
	menuStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("3"))

	b.WriteString(menuStyle.Render("Options:"))
	b.WriteString("\n")
	b.WriteString("1. Adjust Profit Margin\n")
	b.WriteString("2. View Pump Status\n")
	b.WriteString("3. View Recent Transactions\n")
	b.WriteString("r. Refresh\n")
	b.WriteString("q. Quit\n")

	// Messages
	if m.errorMessage != "" {
		errorStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("1")).
			Bold(true)
		b.WriteString("\n")
		b.WriteString(errorStyle.Render("Error: " + m.errorMessage))
	}

	if m.successMessage != "" {
		successStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("2")).
			Bold(true)
		b.WriteString("\n")
		b.WriteString(successStyle.Render("Success: " + m.successMessage))
	}

	return b.String()
}

// renderMarginAdjustView renders the margin adjustment view
func (m *TUIModel) renderMarginAdjustView() string {
	var b strings.Builder

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("15")).
		Background(lipgloss.Color("5")).
		Padding(0, 1)

	b.WriteString(headerStyle.Render("Adjust Profit Margin"))
	b.WriteString("\n\n")

	// Current margin
	currentMargin := m.dc.GetProfitMargin() * 100
	b.WriteString(fmt.Sprintf("Current Margin: %.1f%%\n\n", currentMargin))

	// Price impact preview
	if m.marginInput != "" {
		if newMarginPercent, err := strconv.ParseFloat(m.marginInput, 64); err == nil {
			newMargin := newMarginPercent / 100.0
			impact := m.dc.GetMarginManager().CalculatePriceImpact(newMargin)

			impactStyle := lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("3")).
				Padding(1, 2).
				Width(60)

			impactContent := "Price Impact Preview:\n\n"
			for _, fuelType := range []types.FuelType{types.Fuel93, types.Fuel95, types.Fuel97, types.FuelDiesel, types.FuelKerosene} {
				if imp, exists := impact[fuelType]; exists {
					impactContent += fmt.Sprintf("%-10s: $%.2f -> $%.2f (%+.2f)\n",
						fuelType, imp.CurrentFinalPrice, imp.NewFinalPrice, imp.PriceDifference)
				}
			}

			b.WriteString(impactStyle.Render(impactContent))
			b.WriteString("\n\n")
		}
	}

	// Input field
	inputStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("6")).
		Padding(0, 1)

	if m.marginInputActive {
		inputStyle = inputStyle.BorderForeground(lipgloss.Color("2"))
	}

	inputContent := fmt.Sprintf("New Margin (%%): %s", m.marginInput)
	if m.marginInputActive {
		inputContent += "█" // Cursor
	}

	b.WriteString(inputStyle.Render(inputContent))
	b.WriteString("\n\n")

	// Instructions
	instructionStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("8"))

	if m.marginInputActive {
		b.WriteString(instructionStyle.Render("Enter new margin percentage, then press Enter to apply"))
	} else {
		b.WriteString(instructionStyle.Render("Press Enter to edit margin, Esc to go back"))
	}

	return b.String()
}

// renderPumpStatusView renders the pump status view
func (m *TUIModel) renderPumpStatusView() string {
	var b strings.Builder

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("15")).
		Background(lipgloss.Color("2")).
		Padding(0, 1)

	b.WriteString(headerStyle.Render("Connected Pumps Status"))
	b.WriteString("\n\n")

	// Get pump status from pump manager
	pumps := m.getPumpStatuses()

	if len(pumps) == 0 {
		b.WriteString("No pumps connected\n")
	} else {
		statusStyle := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("6")).
			Padding(1, 2).
			Width(70)

		statusContent := fmt.Sprintf("%-15s %-20s %-10s %-15s\n", "Pump ID", "Address", "Status", "Last Heartbeat")
		statusContent += strings.Repeat("-", 65) + "\n"

		for _, pump := range pumps {
			address := fmt.Sprintf("%s:%d", pump.IPAddress, pump.Port)
			statusContent += fmt.Sprintf("%-15s %-20s %-10s %-15s\n",
				pump.ID, address, pump.Status, pump.LastHeartbeat.Format("15:04:05"))
		}

		b.WriteString(statusStyle.Render(statusContent))
	}

	b.WriteString("\n\n")
	b.WriteString("Press Esc to go back")

	return b.String()
}

// renderTransactionView renders the recent transactions view
func (m *TUIModel) renderTransactionView() string {
	var b strings.Builder

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("15")).
		Background(lipgloss.Color("3")).
		Padding(0, 1)

	b.WriteString(headerStyle.Render("Recent Transactions"))
	b.WriteString("\n\n")

	// Get recent transactions
	transactions := m.getRecentTransactions(10)

	if len(transactions) == 0 {
		b.WriteString("No recent transactions\n")
	} else {
		transactionStyle := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("6")).
			Padding(1, 2).
			Width(80)

		transactionContent := fmt.Sprintf("%-12s %-10s %-8s %-8s %-8s %-15s\n",
			"Pump ID", "Fuel", "Liters", "Price/L", "Total", "Time")
		transactionContent += strings.Repeat("-", 75) + "\n"

		for _, tx := range transactions {
			t := tx.EndTime
			if t.IsZero() {
				t = tx.StartTime
			}
			transactionContent += fmt.Sprintf("%-12s %-10s %8.1f $%7.2f $%7.2f %-15s\n",
				tx.PumpID, tx.FuelType, tx.DispensedL, tx.PricePerL, tx.TotalCost,
				t.Format("15:04:05"))
		}

		b.WriteString(transactionStyle.Render(transactionContent))
	}

	b.WriteString("\n\n")
	b.WriteString("Press Esc to go back")

	return b.String()
}

// Helper functions

func (m *TUIModel) getHQConnectionStatus() string {
	// This would check the actual connection status
	return "Connected" // Placeholder
}

func (m *TUIModel) getConnectedPumpsCount() int {
	pumps := m.getPumpStatuses()
	count := 0
	for _, pump := range pumps {
		if pump.Status == "online" {
			count++
		}
	}
	return count
}

// PumpRow is a lightweight view model for displaying pump status in the TUI.
type PumpRow struct {
	ID            string
	IPAddress     string
	Port          int
	Status        string
	LastHeartbeat time.Time
}

func (m *TUIModel) getPumpStatuses() []PumpRow {
	connectedPumps := m.dc.pumpManager.GetConnectedPumps()
	var rows []PumpRow

	for _, pump := range connectedPumps {
		row := PumpRow{
			ID:            pump.ID,
			IPAddress:     pump.IPAddress,
			Port:          pump.Port,
			Status:        string(pump.Status),
			LastHeartbeat: pump.LastHeartbeat,
		}
		rows = append(rows, row)
	}

	return rows
}

func (m *TUIModel) getRecentTransactions(limit int) []types.Transaction {
	transactions, err := m.dc.pumpManager.GetRecentTransactions(limit)
	if err != nil {
		log.Printf("Error getting recent transactions: %v", err)
		return []types.Transaction{}
	}
	return transactions
}

// Tick command for periodic updates
type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second*2, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}
