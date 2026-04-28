package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"
)

// ---- your data types ------------------------------------------------

type Address struct {
	Street string `json:"street"`
	City   string `json:"city"`
	Zip    string `json:"zip"`
}

type Order struct {
	ID     int     `json:"id"`
	Item   string  `json:"item"`
	Amount float64 `json:"amount"`
}

type User struct {
	ID      int     `json:"id"`
	Name    string  `json:"name"`
	Email   string  `json:"email"`
	Address Address `json:"address"`
	Orders  []Order `json:"orders"`
}

// ---- streaming encoder ----------------------------------------------

// JSONGzipEncoder writes a JSON array incrementally into a .gz file.
// Memory usage is bounded by bufSize — NOT by the number of records.
type JSONGzipEncoder struct {
	file    *os.File
	buf     *bufio.Writer
	gz      *gzip.Writer
	enc     *json.Encoder
	count   int
	written int64
}

func NewJSONGzipEncoder(path string, gzLevel, bufSizeMB int) (*JSONGzipEncoder, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("create file: %w", err)
	}

	// layer: file ← bufio (32MB) ← gzip ← json.Encoder
	buf := bufio.NewWriterSize(f, bufSizeMB*1024*1024)

	gz, err := gzip.NewWriterLevel(buf, gzLevel)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("gzip writer: %w", err)
	}

	enc := json.NewEncoder(gz)
	enc.SetIndent("", "") // compact — saves ~10–15% vs pretty-print

	e := &JSONGzipEncoder{file: f, buf: buf, gz: gz, enc: enc}

	// open the JSON array
	if _, err := gz.Write([]byte("{\n")); err != nil {
		return nil, err
	}

	return e, nil
}

// Add encodes one record into the stream.
// Call this in a loop — memory stays flat.
func (e *JSONGzipEncoder) Add(key string, v any) error {
	if e.count > 0 {
		if _, err := e.gz.Write([]byte(",")); err != nil {
			return err
		}
	}

	// write "key":
	keyBytes, err := json.Marshal(key)
	if err != nil {
		return fmt.Errorf("marshal key %q: %w", key, err)
	}
	if _, err := e.gz.Write(keyBytes); err != nil {
		return err
	}
	if _, err := e.gz.Write([]byte(":")); err != nil {
		return err
	}

	// write value
	if err := e.enc.Encode(v); err != nil {
		return fmt.Errorf("encode record %d: %w", e.count, err)
	}
	e.count++
	return nil
}

// Close flushes and closes all layers in order.
func (e *JSONGzipEncoder) Close() error {
	// close JSON array
	if _, err := e.gz.Write([]byte("}\n")); err != nil {
		return err
	}
	if err := e.gz.Close(); err != nil { // flush + write gzip footer
		return fmt.Errorf("close gzip: %w", err)
	}
	if err := e.buf.Flush(); err != nil { // flush bufio to file
		return fmt.Errorf("flush buf: %w", err)
	}
	return e.file.Close()
}

func (e *JSONGzipEncoder) Count() int { return e.count }

// ---- streaming decoder ----------------------------------------------

// StreamDecode reads the .gz file one record at a time — no full load.
// func StreamDecode(path string, fn func(User) error) error {
// 	f, err := os.Open(path)
// 	if err != nil {
// 		return err
// 	}
// 	defer f.Close()

// 	gz, err := gzip.NewReader(f)
// 	if err != nil {
// 		return err
// 	}
// 	defer gz.Close()

// 	dec := json.NewDecoder(gz)

// 	// consume opening '['
// 	if _, err := dec.Token(); err != nil {
// 		return fmt.Errorf("read opening bracket: %w", err)
// 	}

//		var count int
//		for dec.More() {
//			var u User
//			if err := dec.Decode(&u); err != nil {
//				return fmt.Errorf("decode record %d: %w", count, err)
//			}
//			if err := fn(u); err != nil {
//				return err
//			}
//			count++
//		}
//		return nil
//	}
func StreamDecode(path string, fn func(key string, u User) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	dec := json.NewDecoder(gz)

	// consume opening '{'
	if _, err := dec.Token(); err != nil {
		return fmt.Errorf("read opening brace: %w", err)
	}

	var count int
	for dec.More() {
		// 1. read key token
		keyToken, err := dec.Token()
		if err != nil {
			return fmt.Errorf("read key %d: %w", count, err)
		}
		key, ok := keyToken.(string)
		if !ok {
			return fmt.Errorf("expected string key at record %d, got %T", count, keyToken)
		}

		// 2. read value
		var u User
		if err := dec.Decode(&u); err != nil {
			return fmt.Errorf("decode value %d: %w", count, err)
		}

		if err := fn(key, u); err != nil {
			return err
		}
		count++
	}
	return nil
}

// ---- main -----------------------------------------------------------

func main() {
	const (
		outputPath = "users.json.gz"
		totalUsers = 200_000 // simulate large dataset
		bufSizeMB  = 64
		gzLevel    = gzip.BestCompression
	)

	// --- WRITE ---
	fmt.Printf("Writing %d users → %s\n", totalUsers, outputPath)
	start := time.Now()

	enc, err := NewJSONGzipEncoder(outputPath, gzLevel, bufSizeMB)
	if err != nil {
		panic(err)
	}

	for i := range totalUsers {
		id := i + 1
		user := User{
			ID:    id,
			Name:  fmt.Sprintf("User %d", i),
			Email: fmt.Sprintf("user%d@example.com", i),
			Address: Address{
				Street: fmt.Sprintf("%d Main St", i),
				City:   "Bangkok",
				Zip:    fmt.Sprintf("%05d", i%99999),
			},
			Orders: []Order{
				{ID: i*10 + 1, Item: "Widget A", Amount: float64(i) * 1.5},
				{ID: i*10 + 2, Item: "Widget B", Amount: float64(i) * 2.5},
			},
		}

		if err := enc.Add(strconv.Itoa(id), user); err != nil {
			panic(err)
		}
	}

	if err := enc.Close(); err != nil {
		panic(err)
	}

	writeDur := time.Since(start)
	stat, _ := os.Stat(outputPath)
	fmt.Printf("✓ Wrote %d records in %s → %.1f MB\n\n",
		enc.Count(), writeDur.Round(time.Millisecond), float64(stat.Size())/1024/1024)

	// --- READ BACK ---
	fmt.Printf("Reading back %s...\n", outputPath)
	start = time.Now()

	var readCount int
	err = StreamDecode(outputPath, func(k string, u User) error {
		readCount++
		return nil
	})
	if err != nil {
		panic(err)
	}

	fmt.Printf("✓ Read %d records in %s\n", readCount, time.Since(start).Round(time.Millisecond))
}
