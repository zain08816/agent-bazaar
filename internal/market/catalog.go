package market

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// ReadConfig reads a merchant configuration file.
func ReadConfig(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, err
	}
	defer f.Close()
	var c Config
	if err := Decode(f, &c); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return c, c.Validate()
}

// Decode reads a single JSON value and rejects unknown fields.
func Decode(r io.Reader, dst any) error {
	b, err := readLimited(r)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("unexpected data after JSON value")
	}
	return nil
}

// ParseProducts reads a JSON array of products or a CSV catalog.
// CSV columns use the same names as the JSON fields.
func ParseProducts(data []byte) ([]Product, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 {
		return nil, invalid("catalog is empty")
	}
	if trimmed[0] == '[' {
		var products []Product
		if err := Decode(bytes.NewReader(trimmed), &products); err != nil {
			return nil, invalid("invalid catalog: %v", err)
		}
		return products, nil
	}
	r := csv.NewReader(bytes.NewReader(trimmed))
	r.TrimLeadingSpace = true
	header, err := r.Read()
	if err != nil {
		return nil, invalid("invalid CSV catalog: %v", err)
	}
	allowed := map[string]string{
		"sku": "string", "title": "string", "currency": "string", "category": "string",
		"listUnitPriceCents": "int", "floorUnitPriceCents": "int",
		"defaultWarrantyMonths": "int", "defaultShippingDays": "int",
		"defaultReturnsDays": "int", "maxWarrantyMonths": "int", "minShippingDays": "int",
		"stock": "int", "concessionCents": "int", "tags": "tags",
		"maxReturnsDays": "int", "warrantyMonthPriceCents": "int",
		"expediteDayPriceCents": "int", "returnsDayPriceCents": "int",
	}
	seen := map[string]bool{}
	for i, h := range header {
		h = strings.TrimSpace(h)
		header[i] = h
		if _, ok := allowed[h]; !ok {
			return nil, invalid("unknown CSV column %q", h)
		}
		if seen[h] {
			return nil, invalid("duplicate CSV column %q", h)
		}
		seen[h] = true
	}
	for _, required := range []string{"sku", "listUnitPriceCents", "floorUnitPriceCents"} {
		if !seen[required] {
			return nil, invalid("CSV catalog requires column %s", required)
		}
	}
	products := []Product{}
	for line := 2; ; line++ {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, invalid("invalid CSV catalog: %v", err)
		}
		obj := map[string]any{}
		for i, value := range row {
			value = strings.TrimSpace(value)
			if value == "" {
				continue
			}
			key := header[i]
			switch allowed[key] {
			case "int":
				n, err := strconv.Atoi(value)
				if err != nil {
					return nil, invalid("CSV row %d: %s must be an integer", line, key)
				}
				obj[key] = n
			case "tags":
				obj[key] = strings.Split(value, "|")
			default:
				obj[key] = value
			}
		}
		b, _ := json.Marshal(obj)
		var p Product
		if err := json.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	return products, nil
}

// CatalogSource is an external file or HTTP endpoint containing a merchant catalog.
type CatalogSource struct {
	Source   string        `json:"source"`
	TokenEnv string        `json:"tokenEnv,omitempty"`
	Interval time.Duration `json:"-"`
}

func (src CatalogSource) Fetch(ctx context.Context, client *http.Client) ([]Product, error) {
	var data []byte
	var err error
	if strings.HasPrefix(src.Source, "http://") || strings.HasPrefix(src.Source, "https://") {
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, src.Source, nil)
		if e != nil {
			return nil, e
		}
		if src.TokenEnv != "" {
			token := os.Getenv(src.TokenEnv)
			if token == "" {
				return nil, fmt.Errorf("environment variable %s is empty", src.TokenEnv)
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, e := client.Do(req)
		if e != nil {
			return nil, e
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("catalog source returned HTTP %d", resp.StatusCode)
		}
		data, err = readLimited(resp.Body)
	} else {
		var f *os.File
		f, err = os.Open(src.Source)
		if err == nil {
			data, err = readLimited(f)
			f.Close()
		}
	}
	if err != nil {
		return nil, err
	}
	return ParseProducts(data)
}

// SyncCatalog replaces the merchant's catalog with the contents of its source.
func (m *Merchant) SyncCatalog(ctx context.Context, src CatalogSource, client *http.Client) error {
	products, err := src.Fetch(ctx, client)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.config
	c.Products = products
	if err := c.Validate(); err != nil {
		return err
	}
	if err := m.saveConfig(c); err != nil {
		return err
	}
	m.config = c
	return nil
}
