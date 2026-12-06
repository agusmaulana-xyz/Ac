package httpapi

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/rnpproject/algentra-backend/internal/database"
)

func TestValidateEACatalogPayload(t *testing.T) {
	pub := true
	p := eaCatalogPayload{
		Name:              "Algentra Gold Pro",
		Symbol:            "xauusd",
		Timeframe:         "m15",
		RiskLevel:         "low",
		Highlights:        []string{"  SL tetap  ", "", "Tanpa martingale"},
		BacktestNetProfit: "+140%",
		BacktestImage:     "https://example.com/backtest.png",
		IsPublished:       &pub,
	}
	highlights, isPub, err := validateEACatalogPayload(&p)
	if err != nil {
		t.Fatalf("expected valid payload, got error: %v", err)
	}
	if !isPub || p.Symbol != "XAUUSD" || p.Timeframe != "M15" || p.RiskLevel != "LOW" {
		t.Fatalf("unexpected normalized fields: %+v pub=%v", p, isPub)
	}
	if len(highlights) != 2 || highlights[0] != "SL tetap" {
		t.Fatalf("unexpected highlights: %v", highlights)
	}

	bad := eaCatalogPayload{Name: "   "}
	if _, _, err := validateEACatalogPayload(&bad); err == nil {
		t.Fatal("expected error for empty EA name")
	}

	badImg := eaCatalogPayload{Name: "Test EA", BacktestImage: "javascript:alert(1)"}
	if _, _, err := validateEACatalogPayload(&badImg); err == nil {
		t.Fatal("expected error for invalid image URL")
	}

	goodParams := eaCatalogPayload{Name: "Test EA", EADefaultParams: `{"Lots": 0.01, "MaxSpread": "30"}`}
	if _, _, err := validateEACatalogPayload(&goodParams); err != nil {
		t.Fatalf("expected valid ea_default_params, got error: %v", err)
	}
	if goodParams.EADefaultParams == "" {
		t.Fatal("expected normalized ea_default_params")
	}

	badParams := eaCatalogPayload{Name: "Test EA", EADefaultParams: `not-json`}
	if _, _, err := validateEACatalogPayload(&badParams); err == nil {
		t.Fatal("expected error for invalid ea_default_params JSON")
	}
}

func TestEACatalogTableSeededAndQuery(t *testing.T) {
	ctx := context.Background()
	dbFile := filepath.Join(t.TempDir(), "catalog.sqlite")
	pool, err := database.Open(ctx, dbFile)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer pool.Close()

	api := eaCatalogAPI{pool: pool}
	items, err := api.queryCatalog(ctx, true)
	if err != nil {
		t.Fatalf("queryCatalog: %v", err)
	}
	if len(items) < 2 {
		t.Fatalf("expected at least 2 seeded starter EAs, got %d", len(items))
	}
}
