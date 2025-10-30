package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	_ "github.com/lib/pq"
)

// InternalTransaction represents the structure of internal transaction data from Etherscan API
type InternalTransaction struct {
	BlockNumber     string `json:"blockNumber"`
	TimeStamp       string `json:"timeStamp"`
	Hash            string `json:"hash"`
	From            string `json:"from"`
	To              string `json:"to"`
	Value           string `json:"value"`
	ContractAddress string `json:"contractAddress"`
	Input           string `json:"input"`
	Type            string `json:"type"`
	Gas             string `json:"gas"`
	GasUsed         string `json:"gasUsed"`
	TraceID         string `json:"traceId"`
	IsError         string `json:"isError"`
	ErrCode         string `json:"errCode"`
}

// EtherscanResponse represents the API response structure
type EtherscanResponse struct {
	Status  string                `json:"status"`
	Message string                `json:"message"`
	Result  []InternalTransaction `json:"result"`
}

// Database represents database operations
type Database struct {
	conn *sql.DB
}

// NewDatabase creates a new database connection
func NewDatabase(databaseURL string) (*Database, error) {
	conn, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	if err := conn.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return &Database{conn: conn}, nil
}

// Close closes the database connection
func (db *Database) Close() error {
	return db.conn.Close()
}

// GetMaxBlockNumber returns the maximum block number from database
func (db *Database) GetMaxBlockNumber() (int64, error) {
	var maxBlock sql.NullInt64
	err := db.conn.QueryRow("SELECT MAX(block_number) FROM bsc_internal_transactions").Scan(&maxBlock)
	if err != nil {
		return 0, fmt.Errorf("failed to query max block number: %w", err)
	}

	if !maxBlock.Valid {
		return 0, nil // No data in database
	}

	return maxBlock.Int64, nil
}

// InsertTransactions inserts multiple transactions into the database
func (db *Database) InsertTransactions(transactions []InternalTransaction) error {
	if len(transactions) == 0 {
		return nil
	}

	stmt, err := db.conn.Prepare(`
		INSERT INTO bsc_internal_transactions
		(block_number, timestamp, transaction_hash, from_address, to_address, value,
		 contract_address, input, transaction_type, gas, gas_used, trace_id, is_error, err_code)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT DO NOTHING
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare insert statement: %w", err)
	}
	defer stmt.Close()

	for _, tx := range transactions {
		blockNum, _ := strconv.ParseInt(tx.BlockNumber, 10, 64)
		timeStamp, _ := strconv.ParseInt(tx.TimeStamp, 10, 64)
		gas, _ := strconv.ParseInt(tx.Gas, 10, 64)
		gasUsed, _ := strconv.ParseInt(tx.GasUsed, 10, 64)
		isError := tx.IsError == "1"

		_, err := stmt.Exec(
			blockNum, timeStamp, tx.Hash, tx.From, tx.To, tx.Value,
			tx.ContractAddress, tx.Input, tx.Type, gas, gasUsed, tx.TraceID, isError, tx.ErrCode,
		)
		if err != nil {
			log.Printf("Failed to insert transaction %s: %v", tx.Hash, err)
			continue
		}
	}

	return nil
}

// FetchTransactions fetches transactions from Etherscan API with timeout
func FetchTransactions(baseURL string, address string, apiKey string, chainID int, startBlock int64, endBlock int64, page int, offset int, timeoutSeconds int) ([]InternalTransaction, error) {
	url := fmt.Sprintf("%s?chainid=%d&module=account&action=txlistinternal&address=%s&startblock=%d&endblock=%d&page=%d&offset=%d&sort=desc&apikey=%s",
		baseURL, chainID, address, startBlock, endBlock, page, offset, apiKey)

	// Create HTTP client with timeout
	client := &http.Client{
		Timeout: time.Duration(timeoutSeconds) * time.Second,
	}

	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch transactions: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var etherscanResp EtherscanResponse
	if err := json.Unmarshal(body, &etherscanResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	// Status "0" with "No transactions found" is not an error, just no data
	if etherscanResp.Status == "0" && etherscanResp.Message == "No transactions found" {
		return []InternalTransaction{}, nil // Return empty array
	}

	if etherscanResp.Status != "1" {
		return nil, fmt.Errorf("API returned error: %s", etherscanResp.Message)
	}

	return etherscanResp.Result, nil
}

func main() {
	// Load configuration
	config, err := LoadConfig("config.json")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Get API key
	apiKey := config.GetAPIKey()
	if apiKey == "" {
		log.Fatal("ETHERSCAN_API_KEY environment variable is required")
	}

	// Build database URL
	dbURL := config.BuildDatabaseURL()

	// Initialize database
	db, err := NewDatabase(dbURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Main sync loop
	for {
		log.Println("=== Starting new sync cycle ===")

		// Get max block number from database to implement smart starting point
		dbMaxBlock, err := db.GetMaxBlockNumber()
		if err != nil {
			log.Printf("Warning: Failed to get max block from database: %v", err)
			dbMaxBlock = 0
		}

		// Determine starting block number based on database and configuration
		var startBlock int64
		switch {
		case dbMaxBlock == 0:
			// Database is empty, use config start_block
			startBlock = config.Etherscan.StartBlock
			log.Printf("Database empty, starting from config block %d", startBlock)

		case config.Etherscan.StartBlock > dbMaxBlock + 1:
			// Config wants to skip blocks, respect configuration
			startBlock = config.Etherscan.StartBlock
			log.Printf("Skipping blocks %d-%d, starting from config block %d",
				dbMaxBlock+1, config.Etherscan.StartBlock-1, startBlock)

		default:
			// Database has more data, continue from database
			startBlock = dbMaxBlock + 1
			log.Printf("Continuing from database max block %d", dbMaxBlock)
		}

		// Fetch initial batch with retry logic
		var transactions []InternalTransaction
		for retry := 1; retry <= config.App.MaxRetries; retry++ {
			var err error
			transactions, err = FetchTransactions(
				config.Etherscan.BaseURL,
				config.Etherscan.TargetAddress,
				apiKey,
				config.Etherscan.ChainID,
				startBlock,
				config.Etherscan.EndBlock,
				1,
				config.App.PageSize,
				config.App.RequestTimeoutSeconds,
			)
			if err == nil {
				break // Success
			}

			log.Printf("Attempt %d/%d failed: %v", retry, config.App.MaxRetries, err)
			if retry < config.App.MaxRetries {
				log.Printf("Retrying in %d seconds...", config.App.RateLimitSeconds)
				time.Sleep(time.Duration(config.App.RateLimitSeconds) * time.Second)
			} else {
				log.Fatalf("Failed to fetch transactions after %d attempts", config.App.MaxRetries)
			}
		}

		log.Printf("Fetched %d transactions", len(transactions))

		// Insert into database
		if err := db.InsertTransactions(transactions); err != nil {
			log.Fatalf("Failed to insert transactions: %v", err)
		}

		log.Printf("Successfully processed %d transactions", len(transactions))

		// Check if first page already has less than page_size
		if len(transactions) < config.App.PageSize {
			log.Printf("Got %d transactions (< %d) in first page, cycle completed", len(transactions), config.App.PageSize)
			log.Println("=== Sync cycle completed ===")
			log.Printf("Waiting %d minutes before next cycle...", config.App.CycleWaitMinutes)
			time.Sleep(time.Duration(config.App.CycleWaitMinutes) * time.Minute)
			continue // Start new cycle
		}

		// Fetch more pages if needed
		page := 2
		cycleCompleted := false
		for {
			time.Sleep(time.Duration(config.App.RateLimitSeconds) * time.Second) // Rate limiting between requests

			moreTxs, err := FetchTransactions(
				config.Etherscan.BaseURL,
				config.Etherscan.TargetAddress,
				apiKey,
				config.Etherscan.ChainID,
				startBlock,
				config.Etherscan.EndBlock,
				page,
				config.App.PageSize,
				config.App.RequestTimeoutSeconds,
			)
			if err != nil {
				log.Printf("Error fetching page %d: %v", page, err)
				// On error, wait error_retry_minutes before retrying
				log.Printf("Waiting %d minutes before retrying...", config.App.ErrorRetryMinutes)
				time.Sleep(time.Duration(config.App.ErrorRetryMinutes) * time.Minute)
				continue // Retry the same page after waiting
			}

			if len(moreTxs) < config.App.PageSize {
				log.Printf("Got %d transactions (< %d), cycle completed", len(moreTxs), config.App.PageSize)

				// Insert the remaining transactions
				if len(moreTxs) > 0 {
					if err := db.InsertTransactions(moreTxs); err != nil {
						log.Printf("Error inserting final page %d: %v", page, err)
						break
					}
					log.Printf("Successfully saved final page %d with %d transactions", page, len(moreTxs))
				}

				cycleCompleted = true
				break
			}

			log.Printf("Fetched %d more transactions from page %d", len(moreTxs), page)

			// Insert into database first before proceeding to next page
			if err := db.InsertTransactions(moreTxs); err != nil {
				log.Printf("Error inserting page %d: %v", page, err)
				break
			}

			// Only proceed to next page after successful save
			log.Printf("Successfully saved page %d to database", page)
			page++
		}

		if cycleCompleted {
			log.Println("=== Sync cycle completed ===")
			log.Printf("Waiting %d minutes before next cycle...", config.App.CycleWaitMinutes)
			time.Sleep(time.Duration(config.App.CycleWaitMinutes) * time.Minute)
			continue // Start new cycle
		} else {
			log.Println("=== Sync cycle interrupted by error ===")
			break
		}
	}

	log.Println("Transaction fetching completed!")
}