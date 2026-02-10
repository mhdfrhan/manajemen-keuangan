package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

type TransactionType string

const (
	IncomeType  TransactionType = "income"
	ExpenseType TransactionType = "expense"
)

type AppConfig struct {
	DBUser string
	DBPass string
	DBHost string
	DBPort string
	DBName string
}

type Server struct {
	db *sql.DB
}

type Transaction struct {
	ID          int64           `json:"id"`
	Date        string          `json:"date"`
	Type        TransactionType `json:"type"`
	Category    string          `json:"category"`
	Description string          `json:"description"`
	Amount      float64         `json:"amount"`
}

type Budget struct {
	ID       int64   `json:"id"`
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

type Goal struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Target      float64 `json:"target"`
	Current     float64 `json:"current"`
	TargetDate  string  `json:"targetDate"`
	Description string  `json:"description"`
}

type OverviewResponse struct {
	TotalIncome    float64            `json:"totalIncome"`
	TotalExpense   float64            `json:"totalExpense"`
	Balance        float64            `json:"balance"`
	SavingsRate    float64            `json:"savingsRate"`
	ExpenseByCat   map[string]float64 `json:"expenseByCategory"`
	MonthlySummary []MonthlySummary   `json:"monthlySummary"`
	BudgetStatus   []BudgetStatus     `json:"budgetStatus"`
	Recent         []Transaction      `json:"recentTransactions"`
}

type MonthlySummary struct {
	Month   string  `json:"month"`
	Income  float64 `json:"income"`
	Expense float64 `json:"expense"`
	Net     float64 `json:"net"`
}

type BudgetStatus struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
	Spent    float64 `json:"spent"`
	Usage    float64 `json:"usage"`
}

func main() {
	cfg := loadConfig()
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&charset=utf8mb4", cfg.DBUser, cfg.DBPass, cfg.DBHost, cfg.DBPort, cfg.DBName)

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatalf("gagal buka koneksi DB: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		log.Fatalf("gagal konek ke MySQL (ubah kredensial di environment): %v", err)
	}

	s := &Server{db: db}
	if err := s.initSchema(); err != nil {
		log.Fatalf("gagal init schema: %v", err)
	}
	if err := s.seedIfEmpty(); err != nil {
		log.Fatalf("gagal seed data awal: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir("./static")))
	mux.HandleFunc("/api/overview", s.handleOverview)
	mux.HandleFunc("/api/transactions", s.handleTransactions)
	mux.HandleFunc("/api/transactions/", s.handleTransactionByID)
	mux.HandleFunc("/api/budgets", s.handleBudgets)
	mux.HandleFunc("/api/goals", s.handleGoals)
	mux.HandleFunc("/api/goals/", s.handleGoalByID)
	mux.HandleFunc("/api/reset", s.handleReset)

	log.Println("Server berjalan di http://localhost:8080")
	if err := http.ListenAndServe(":8080", loggingMiddleware(mux)); err != nil {
		log.Fatal(err)
	}
}

func loadConfig() AppConfig {
	// Ganti credential ini via env saat deploy.
	return AppConfig{
		DBUser: getEnv("DB_USER", "finance_user"),
		DBPass: getEnv("DB_PASS", "finance_password"),
		DBHost: getEnv("DB_HOST", "127.0.0.1"),
		DBPort: getEnv("DB_PORT", "3306"),
		DBName: getEnv("DB_NAME", "finance_app"),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s (%s)", r.Method, r.URL.Path, time.Since(start))
	})
}

func (s *Server) initSchema() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS transactions (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			tx_date DATE NOT NULL,
			type ENUM('income', 'expense') NOT NULL,
			category VARCHAR(100) NOT NULL,
			description VARCHAR(255) NOT NULL,
			amount DECIMAL(18,2) NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS budgets (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			category VARCHAR(100) NOT NULL UNIQUE,
			limit_amount DECIMAL(18,2) NOT NULL,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS goals (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(120) NOT NULL,
			target DECIMAL(18,2) NOT NULL,
			current DECIMAL(18,2) NOT NULL DEFAULT 0,
			target_date DATE NOT NULL,
			description VARCHAR(255) NOT NULL DEFAULT ''
		)`,
	}
	for _, q := range queries {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) seedIfEmpty() error {
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM transactions").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	now := time.Now()
	currMonth := now.Format("2006-01")
	prevMonth := now.AddDate(0, -1, 0).Format("2006-01")

	transactions := []Transaction{
		{Date: currMonth + "-01", Type: IncomeType, Category: "Gaji", Description: "Gaji bulanan", Amount: 12000000},
		{Date: currMonth + "-03", Type: ExpenseType, Category: "Makan", Description: "Belanja mingguan", Amount: 600000},
		{Date: currMonth + "-05", Type: ExpenseType, Category: "Transport", Description: "BBM dan tol", Amount: 450000},
		{Date: currMonth + "-06", Type: ExpenseType, Category: "Hiburan", Description: "Nonton film", Amount: 180000},
		{Date: prevMonth + "-20", Type: IncomeType, Category: "Freelance", Description: "Project UI", Amount: 2500000},
		{Date: prevMonth + "-22", Type: ExpenseType, Category: "Tagihan", Description: "Internet + listrik", Amount: 1100000},
	}
	for _, t := range transactions {
		if _, err := s.db.Exec(`INSERT INTO transactions (tx_date, type, category, description, amount) VALUES (?, ?, ?, ?, ?)`, t.Date, t.Type, t.Category, t.Description, t.Amount); err != nil {
			return err
		}
	}

	budgets := []Budget{{Category: "Makan", Limit: 2000000}, {Category: "Transport", Limit: 1000000}, {Category: "Hiburan", Limit: 700000}, {Category: "Tagihan", Limit: 1500000}}
	for _, b := range budgets {
		if _, err := s.db.Exec(`INSERT INTO budgets (category, limit_amount) VALUES (?, ?)`, b.Category, b.Limit); err != nil {
			return err
		}
	}

	goals := []Goal{{Name: "Dana Darurat", Target: 50000000, Current: 16000000, TargetDate: now.AddDate(1, 0, 0).Format("2006-01-02"), Description: "Target 12 bulan"}, {Name: "Liburan Jepang", Target: 25000000, Current: 9000000, TargetDate: now.AddDate(0, 8, 0).Format("2006-01-02"), Description: "Trip akhir tahun"}}
	for _, g := range goals {
		if _, err := s.db.Exec(`INSERT INTO goals (name, target, current, target_date, description) VALUES (?, ?, ?, ?, ?)`, g.Name, g.Target, g.Current, g.TargetDate, g.Description); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}
	transactions, err := s.listTransactions()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	budgets, err := s.listBudgets()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	respondJSON(w, http.StatusOK, buildOverview(transactions, budgets))
}

func buildOverview(transactions []Transaction, budgets []Budget) OverviewResponse {
	totalIncome, totalExpense := 0.0, 0.0
	expByCat := map[string]float64{}
	monthly := map[string]*MonthlySummary{}

	for _, tx := range transactions {
		monthKey := tx.Date[:7]
		if _, ok := monthly[monthKey]; !ok {
			monthly[monthKey] = &MonthlySummary{Month: monthKey}
		}
		if tx.Type == IncomeType {
			totalIncome += tx.Amount
			monthly[monthKey].Income += tx.Amount
		} else {
			totalExpense += tx.Amount
			expByCat[tx.Category] += tx.Amount
			monthly[monthKey].Expense += tx.Amount
		}
	}
	monthlyList := make([]MonthlySummary, 0, len(monthly))
	for _, item := range monthly {
		item.Net = item.Income - item.Expense
		monthlyList = append(monthlyList, *item)
	}
	sort.Slice(monthlyList, func(i, j int) bool { return monthlyList[i].Month < monthlyList[j].Month })
	if len(monthlyList) > 6 {
		monthlyList = monthlyList[len(monthlyList)-6:]
	}

	budgetStatus := make([]BudgetStatus, 0, len(budgets))
	for _, b := range budgets {
		spent := expByCat[b.Category]
		usage := 0.0
		if b.Limit > 0 {
			usage = (spent / b.Limit) * 100
		}
		budgetStatus = append(budgetStatus, BudgetStatus{Category: b.Category, Limit: b.Limit, Spent: spent, Usage: round2(usage)})
	}

	recent := append([]Transaction{}, transactions...)
	sort.Slice(recent, func(i, j int) bool { return recent[i].Date > recent[j].Date || recent[i].ID > recent[j].ID })
	if len(recent) > 8 {
		recent = recent[:8]
	}
	savingsRate := 0.0
	if totalIncome > 0 {
		savingsRate = ((totalIncome - totalExpense) / totalIncome) * 100
	}
	return OverviewResponse{TotalIncome: round2(totalIncome), TotalExpense: round2(totalExpense), Balance: round2(totalIncome - totalExpense), SavingsRate: round2(savingsRate), ExpenseByCat: expByCat, MonthlySummary: monthlyList, BudgetStatus: budgetStatus, Recent: recent}
}

func (s *Server) handleTransactions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rows, err := s.listTransactions()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		respondJSON(w, http.StatusOK, rows)
	case http.MethodPost:
		var payload Transaction
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "payload tidak valid", http.StatusBadRequest)
			return
		}
		if err := validateTransaction(payload); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := s.db.Exec(`INSERT INTO transactions (tx_date, type, category, description, amount) VALUES (?, ?, ?, ?, ?)`, payload.Date, payload.Type, payload.Category, payload.Description, payload.Amount)
		if err != nil {
			http.Error(w, "gagal simpan transaksi", http.StatusInternalServerError)
			return
		}
		id, _ := res.LastInsertId()
		payload.ID = id
		respondJSON(w, http.StatusCreated, payload)
	default:
		http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleTransactionByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}
	id, err := parseID(r.URL.Path, "/api/transactions/")
	if err != nil {
		http.Error(w, "id tidak valid", http.StatusBadRequest)
		return
	}
	result, err := s.db.Exec(`DELETE FROM transactions WHERE id = ?`, id)
	if err != nil {
		http.Error(w, "gagal hapus data", http.StatusInternalServerError)
		return
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		http.Error(w, "data tidak ditemukan", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleBudgets(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rows, err := s.listBudgets()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		respondJSON(w, http.StatusOK, rows)
	case http.MethodPost:
		var payload Budget
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "payload tidak valid", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(payload.Category) == "" || payload.Limit <= 0 {
			http.Error(w, "kategori dan limit wajib diisi", http.StatusBadRequest)
			return
		}
		_, err := s.db.Exec(`INSERT INTO budgets (category, limit_amount) VALUES (?, ?) ON DUPLICATE KEY UPDATE limit_amount = VALUES(limit_amount)`, payload.Category, payload.Limit)
		if err != nil {
			http.Error(w, "gagal simpan budget", http.StatusInternalServerError)
			return
		}
		respondJSON(w, http.StatusOK, payload)
	default:
		http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleGoals(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rows, err := s.listGoals()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		respondJSON(w, http.StatusOK, rows)
	case http.MethodPost:
		var payload Goal
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "payload tidak valid", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(payload.Name) == "" || payload.Target <= 0 {
			http.Error(w, "nama dan target wajib diisi", http.StatusBadRequest)
			return
		}
		res, err := s.db.Exec(`INSERT INTO goals (name, target, current, target_date, description) VALUES (?, ?, ?, ?, ?)`, payload.Name, payload.Target, payload.Current, payload.TargetDate, payload.Description)
		if err != nil {
			http.Error(w, "gagal simpan goal", http.StatusInternalServerError)
			return
		}
		payload.ID, _ = res.LastInsertId()
		respondJSON(w, http.StatusCreated, payload)
	default:
		http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleGoalByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}
	id, err := parseID(r.URL.Path, "/api/goals/")
	if err != nil {
		http.Error(w, "id tidak valid", http.StatusBadRequest)
		return
	}
	var payload struct {
		Current float64 `json:"current"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "payload tidak valid", http.StatusBadRequest)
		return
	}
	result, err := s.db.Exec(`UPDATE goals SET current = ? WHERE id = ?`, payload.Current, id)
	if err != nil {
		http.Error(w, "gagal update goal", http.StatusInternalServerError)
		return
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		http.Error(w, "goal tidak ditemukan", http.StatusNotFound)
		return
	}
	respondJSON(w, http.StatusOK, map[string]string{"message": "goal updated"})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}
	for _, table := range []string{"transactions", "budgets", "goals"} {
		if _, err := s.db.Exec("DELETE FROM " + table); err != nil {
			http.Error(w, "gagal reset data", http.StatusInternalServerError)
			return
		}
	}
	if err := s.seedIfEmpty(); err != nil {
		http.Error(w, "gagal isi data awal", http.StatusInternalServerError)
		return
	}
	respondJSON(w, http.StatusOK, map[string]string{"message": "data berhasil direset"})
}

func (s *Server) listTransactions() ([]Transaction, error) {
	rows, err := s.db.Query(`SELECT id, DATE_FORMAT(tx_date, '%Y-%m-%d'), type, category, description, amount FROM transactions ORDER BY tx_date DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Transaction{}
	for rows.Next() {
		var t Transaction
		if err := rows.Scan(&t.ID, &t.Date, &t.Type, &t.Category, &t.Description, &t.Amount); err != nil {
			return nil, err
		}
		t.Amount = round2(t.Amount)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Server) listBudgets() ([]Budget, error) {
	rows, err := s.db.Query(`SELECT id, category, limit_amount FROM budgets ORDER BY category ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Budget{}
	for rows.Next() {
		var b Budget
		if err := rows.Scan(&b.ID, &b.Category, &b.Limit); err != nil {
			return nil, err
		}
		b.Limit = round2(b.Limit)
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Server) listGoals() ([]Goal, error) {
	rows, err := s.db.Query(`SELECT id, name, target, current, DATE_FORMAT(target_date, '%Y-%m-%d'), description FROM goals ORDER BY target_date ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Goal{}
	for rows.Next() {
		var g Goal
		if err := rows.Scan(&g.ID, &g.Name, &g.Target, &g.Current, &g.TargetDate, &g.Description); err != nil {
			return nil, err
		}
		g.Target, g.Current = round2(g.Target), round2(g.Current)
		out = append(out, g)
	}
	return out, rows.Err()
}

func validateTransaction(tx Transaction) error {
	if tx.Type != IncomeType && tx.Type != ExpenseType {
		return errors.New("tipe transaksi harus income/expense")
	}
	if strings.TrimSpace(tx.Category) == "" {
		return errors.New("kategori wajib diisi")
	}
	if tx.Amount <= 0 {
		return errors.New("jumlah harus lebih dari 0")
	}
	if strings.TrimSpace(tx.Date) == "" {
		return errors.New("tanggal wajib diisi")
	}
	return nil
}

func parseID(path, prefix string) (int64, error) {
	raw := strings.TrimPrefix(path, prefix)
	if raw == "" || strings.Contains(raw, "/") {
		return 0, errors.New("invalid")
	}
	return strconv.ParseInt(raw, 10, 64)
}

func respondJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
