package main

import (
	"compress/gzip"
	"os"
	"runtime"
	"testing"
)

// ---- helpers --------------------------------------------------------

func makeUser(i int) User {
	return User{
		ID:    i + 1,
		Name:  "User " + itoa(i),
		Email: "user" + itoa(i) + "@example.com",
		Address: Address{
			Street: itoa(i) + " Main St",
			City:   "Bangkok",
			Zip:    zeroPad(i%99999, 5),
		},
		Orders: []Order{
			{ID: i*10 + 1, Item: "Widget A", Amount: float64(i) * 1.5},
			{ID: i*10 + 2, Item: "Widget B", Amount: float64(i) * 2.5},
		},
	}
}

// itoa / zeroPad avoid fmt.Sprintf allocations in the hot path
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	buf := [20]byte{}
	pos := len(buf)
	for n > 0 {
		pos--
		buf[pos] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[pos:])
}

func zeroPad(n, width int) string {
	s := itoa(n)
	for len(s) < width {
		s = "0" + s
	}
	return s
}

func tempFile(t testing.TB) string {
	t.Helper()
	f, err := os.CreateTemp("", "bench_*.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	t.Cleanup(func() { os.Remove(f.Name()) })
	return f.Name()
}

// ---- benchmarks -----------------------------------------------------

// BenchmarkEncode measures throughput and allocs of the write pipeline.
//
//	go test -bench=BenchmarkEncode -benchmem -count=3
func BenchmarkEncode(b *testing.B) {
	path := tempFile(b)

	b.ResetTimer()
	b.ReportAllocs()

	for range b.N {
		enc, err := NewJSONGzipEncoder(path, gzip.BestSpeed, 32)
		if err != nil {
			b.Fatal(err)
		}
		for i := range 10_000 {
			if err := enc.Add(itoa(i+1), makeUser(i)); err != nil {
				b.Fatal(err)
			}
		}
		if err := enc.Close(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkDecode measures throughput and allocs of the read pipeline.
//
//	go test -bench=BenchmarkDecode -benchmem -count=3
func BenchmarkDecode(b *testing.B) {
	// prepare fixture file once
	path := tempFile(b)
	enc, _ := NewJSONGzipEncoder(path, gzip.BestSpeed, 32)
	for i := range 10_000 {
		enc.Add(itoa(i+1), makeUser(i))
	}
	enc.Close()

	b.ResetTimer()
	b.ReportAllocs()

	for range b.N {
		if err := StreamDecode(path, func(string, User) error { return nil }); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkGzipLevels compares compression levels side-by-side.
//
//	go test -bench=BenchmarkGzipLevel -benchmem
func BenchmarkGzipLevel(b *testing.B) {
	levels := []struct {
		name  string
		level int
	}{
		{"BestSpeed(1)", gzip.BestSpeed},
		{"Default(6)", gzip.DefaultCompression},
		{"BestCompression(9)", gzip.BestCompression},
	}

	for _, l := range levels {
		b.Run(l.name, func(b *testing.B) {
			path := tempFile(b)
			b.ReportAllocs()
			b.ResetTimer()

			for range b.N {
				enc, _ := NewJSONGzipEncoder(path, l.level, 32)
				for i := range 10_000 {
					enc.Add(itoa(i+1), makeUser(i))
				}
				enc.Close()
			}

			// report compressed file size once
			stat, _ := os.Stat(path)
			b.ReportMetric(float64(stat.Size())/1024/1024, "MB/file")
		})
	}
}

// BenchmarkBufferSize compares bufio buffer sizes.
//
//	go test -bench=BenchmarkBufferSize -benchmem
func BenchmarkBufferSize(b *testing.B) {
	sizes := []struct {
		name string
		mb   int
	}{
		{"1MB", 1},
		{"8MB", 8},
		{"32MB", 32},
		{"64MB", 64},
	}

	for _, s := range sizes {
		b.Run(s.name, func(b *testing.B) {
			path := tempFile(b)
			b.ReportAllocs()
			b.ResetTimer()

			for range b.N {
				enc, _ := NewJSONGzipEncoder(path, gzip.BestSpeed, s.mb)
				for i := range 10_000 {
					enc.Add(itoa(i+1), makeUser(i))
				}
				enc.Close()
			}
		})
	}
}

// TestMemoryProfile measures heap usage manually — run with -v to see output.
//
//	go test -run=TestMemoryProfile -v
func TestMemoryProfile(t *testing.T) {
	const records = 1_000_000

	path := tempFile(t)

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)

	enc, err := NewJSONGzipEncoder(path, gzip.BestSpeed, 32)
	if err != nil {
		t.Fatal(err)
	}
	for i := range records {
		enc.Add(itoa(i+1), makeUser(i))
	}
	enc.Close()

	runtime.GC()
	runtime.ReadMemStats(&after)

	heapDelta := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	totalAlloc := after.TotalAlloc - before.TotalAlloc

	t.Logf("Records written  : %d", records)
	t.Logf("Heap delta        : %+.1f MB  (live heap change after GC)", float64(heapDelta)/1024/1024)
	t.Logf("Total allocated   : %.1f MB  (sum of all allocs, including freed)", float64(totalAlloc)/1024/1024)
	t.Logf("Mallocs           : %d", after.Mallocs-before.Mallocs)
	t.Logf("Frees             : %d", after.Frees-before.Frees)

	stat, _ := os.Stat(path)
	t.Logf("Output file size  : %.2f MB", float64(stat.Size())/1024/1024)
}
