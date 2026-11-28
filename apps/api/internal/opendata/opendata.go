package opendata

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	ecbHistory  = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-hist.zip"
	RatesSource = "European Central Bank reference rates"
)

var client = &http.Client{Timeout: 10 * time.Minute}

func get(ctx context.Context, url, agent string, max int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", agent)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, max))
}

type Rate struct {
	Day      time.Time
	Currency string
	PerEUR   float64
}

func Rates(ctx context.Context, agent string, since *time.Time) ([]Rate, error) {
	raw, err := get(ctx, ecbHistory, agent, 20<<20)
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || len(zr.File) == 0 {
		return nil, fmt.Errorf("ECB: not a zip")
	}
	f, err := zr.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) < 2 {
		return nil, fmt.Errorf("ECB: unreadable CSV")
	}
	head := rows[0]
	var out []Rate
	for _, row := range rows[1:] {
		day, err := time.Parse("2006-01-02", strings.TrimSpace(row[0]))
		if err != nil || (since != nil && !day.After(*since)) {
			continue
		}
		for i := 1; i < len(row) && i < len(head); i++ {
			cur := strings.TrimSpace(head[i])
			v, err := strconv.ParseFloat(strings.TrimSpace(row[i]), 64)
			if cur == "" || err != nil || v <= 0 {
				continue
			}
			out = append(out, Rate{Day: day, Currency: cur, PerEUR: v})
		}
	}
	return out, nil
}
