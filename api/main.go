package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
)

// Transaction represents internal transaction data for API response
type Transaction struct {
	ID                 int64  `json:"id"`
	BlockNumber        int64  `json:"block_number"`
	Timestamp          int64  `json:"timestamp"`
	TransactionHash    string `json:"transaction_hash"`
	FromAddress        string `json:"from_address"`
	ToAddress          string `json:"to_address"`
	Value              string `json:"value"`
	ContractAddress    string `json:"contract_address"`
	Input              string `json:"input"`
	TransactionType    string `json:"transaction_type"`
	Gas                int64  `json:"gas"`
	GasUsed            int64  `json:"gas_used"`
	TraceID            string `json:"trace_id"`
	IsError            bool   `json:"is_error"`
	ErrCode            string `json:"err_code"`
	CreatedAt          string `json:"created_at"`
}

// ListResponse represents paginated list response
type ListResponse struct {
	Data       []Transaction `json:"data"`
	Total      int64         `json:"total"`
	Page       int           `json:"page"`
	PageSize   int           `json:"page_size"`
	TotalPages int           `json:"total_pages"`
}

var db *sql.DB

func main() {
	// Database connection
	dbURL := "postgres://postgres:postgres@localhost:5432/bsc_trans_filter?sslmode=disable"
	var err error
	db, err = sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}

	log.Println("Connected to database successfully")

	// Setup Gin router
	router := gin.Default()

	// CORS middleware
	router.Use(cors.New(cors.Config{
		AllowOrigins: []string{
			"http://localhost:10101",   // Local development
			"http://api.local:10101",   // LAN access
			"http://127.0.0.1:10101",   // Localhost IP
		},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// API routes
	api := router.Group("/api")
	{
		api.GET("/transactions", getTransactions)
		api.GET("/transactions/:hash", getTransactionByHash)
		api.GET("/stats", getStats)
	}

	// Health check
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	log.Println("Starting API server on :11100")
	if err := router.Run(":11100"); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

// getTransactions handles GET /api/transactions
func getTransactions(c *gin.Context) {
	// Parse query parameters
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	sortBy := c.DefaultQuery("sort", "block_number")
	order := c.DefaultQuery("order", "desc")

	// New filter parameters
	startBlock := c.Query("start_block")
	endBlock := c.Query("end_block")
	minTxCount := c.Query("min_tx_count")

	if page < 1 {
		page = 1
	}
	// Increase max page size to support 200, 500, 1000
	if pageSize < 1 || pageSize > 1000 {
		pageSize = 20
	}

	// Calculate offset
	offset := (page - 1) * pageSize

	// Build WHERE clause for filters
	var whereConditions []string
	var args []interface{}
	argIndex := 1

	if startBlock != "" {
		whereConditions = append(whereConditions, fmt.Sprintf("block_number >= $%d", argIndex))
		args = append(args, startBlock)
		argIndex++
	}

	if endBlock != "" {
		whereConditions = append(whereConditions, fmt.Sprintf("block_number <= $%d", argIndex))
		args = append(args, endBlock)
		argIndex++
	}

	// Build base query with WHERE clause
	whereClause := ""
	if len(whereConditions) > 0 {
		whereClause = "WHERE " + fmt.Sprintf("%s", whereConditions[0])
		for i := 1; i < len(whereConditions); i++ {
			whereClause += " AND " + whereConditions[i]
		}
	}

	// If min_tx_count filter is specified, we need to filter by blocks with minimum transaction count
	var query string
	if minTxCount != "" {
		minCount, _ := strconv.Atoi(minTxCount)
		query = fmt.Sprintf(`
			SELECT id, block_number, timestamp, transaction_hash, from_address, to_address,
			       value, contract_address, input, transaction_type, gas, gas_used,
			       trace_id, is_error, err_code, created_at
			FROM bsc_internal_transactions
			WHERE block_number IN (
				SELECT block_number
				FROM bsc_internal_transactions
				%s
				GROUP BY block_number
				HAVING COUNT(*) >= %d
			)
			ORDER BY %s %s
			LIMIT $%d OFFSET $%d
		`, whereClause, minCount, sortBy, order, argIndex, argIndex+1)
	} else {
		query = fmt.Sprintf(`
			SELECT id, block_number, timestamp, transaction_hash, from_address, to_address,
			       value, contract_address, input, transaction_type, gas, gas_used,
			       trace_id, is_error, err_code, created_at
			FROM bsc_internal_transactions
			%s
			ORDER BY %s %s
			LIMIT $%d OFFSET $%d
		`, whereClause, sortBy, order, argIndex, argIndex+1)
	}

	// Add LIMIT and OFFSET to args
	args = append(args, pageSize, offset)

	// Execute query
	rows, err := db.Query(query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	// Parse results
	var transactions []Transaction
	for rows.Next() {
		var tx Transaction
		var createdAt time.Time
		err := rows.Scan(
			&tx.ID, &tx.BlockNumber, &tx.Timestamp, &tx.TransactionHash,
			&tx.FromAddress, &tx.ToAddress, &tx.Value, &tx.ContractAddress,
			&tx.Input, &tx.TransactionType, &tx.Gas, &tx.GasUsed,
			&tx.TraceID, &tx.IsError, &tx.ErrCode, &createdAt,
		)
		if err != nil {
			log.Printf("Failed to scan row: %v", err)
			continue
		}
		tx.CreatedAt = createdAt.Format(time.RFC3339)
		transactions = append(transactions, tx)
	}

	// Build count query with same filters
	var countQuery string
	var countArgs []interface{}
	if minTxCount != "" {
		minCount, _ := strconv.Atoi(minTxCount)
		countQuery = fmt.Sprintf(`
			SELECT COUNT(*)
			FROM bsc_internal_transactions
			WHERE block_number IN (
				SELECT block_number
				FROM bsc_internal_transactions
				%s
				GROUP BY block_number
				HAVING COUNT(*) >= %d
			)
		`, whereClause, minCount)
		countArgs = args[:len(args)-2] // Remove LIMIT and OFFSET
	} else {
		countQuery = fmt.Sprintf("SELECT COUNT(*) FROM bsc_internal_transactions %s", whereClause)
		countArgs = args[:len(args)-2] // Remove LIMIT and OFFSET
	}

	// Get total count
	var total int64
	err = db.QueryRow(countQuery, countArgs...).Scan(&total)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Calculate total pages
	totalPages := int(total) / pageSize
	if int(total)%pageSize > 0 {
		totalPages++
	}

	// Return response
	c.JSON(http.StatusOK, ListResponse{
		Data:       transactions,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	})
}

// getTransactionByHash handles GET /api/transactions/:hash
func getTransactionByHash(c *gin.Context) {
	hash := c.Param("hash")

	var tx Transaction
	var createdAt time.Time
	err := db.QueryRow(`
		SELECT id, block_number, timestamp, transaction_hash, from_address, to_address,
		       value, contract_address, input, transaction_type, gas, gas_used,
		       trace_id, is_error, err_code, created_at
		FROM bsc_internal_transactions
		WHERE transaction_hash = $1
		LIMIT 1
	`, hash).Scan(
		&tx.ID, &tx.BlockNumber, &tx.Timestamp, &tx.TransactionHash,
		&tx.FromAddress, &tx.ToAddress, &tx.Value, &tx.ContractAddress,
		&tx.Input, &tx.TransactionType, &tx.Gas, &tx.GasUsed,
		&tx.TraceID, &tx.IsError, &tx.ErrCode, &createdAt,
	)

	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Transaction not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	tx.CreatedAt = createdAt.Format(time.RFC3339)
	c.JSON(http.StatusOK, tx)
}

// getStats handles GET /api/stats
func getStats(c *gin.Context) {
	var stats struct {
		TotalTransactions int64  `json:"total_transactions"`
		LatestBlock       int64  `json:"latest_block"`
		EarliestBlock     int64  `json:"earliest_block"`
		LastUpdated       string `json:"last_updated"`
	}

	// Get total transactions
	db.QueryRow("SELECT COUNT(*) FROM bsc_internal_transactions").Scan(&stats.TotalTransactions)

	// Get latest block
	db.QueryRow("SELECT MAX(block_number) FROM bsc_internal_transactions").Scan(&stats.LatestBlock)

	// Get earliest block
	db.QueryRow("SELECT MIN(block_number) FROM bsc_internal_transactions").Scan(&stats.EarliestBlock)

	// Get last updated
	var lastUpdated time.Time
	db.QueryRow("SELECT MAX(created_at) FROM bsc_internal_transactions").Scan(&lastUpdated)
	stats.LastUpdated = lastUpdated.Format(time.RFC3339)

	c.JSON(http.StatusOK, stats)
}
