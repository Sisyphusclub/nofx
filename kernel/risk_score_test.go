package kernel

import (
	"testing"
)

func TestCalculateRiskScore(t *testing.T) {
	tests := []struct {
		name       string
		symbol     string
		quantData  *QuantData
		oiData     *OITopData
		wantSignal string
	}{
		{
			name:       "Nil data returns neutral",
			symbol:     "BTCUSDT",
			quantData:  nil,
			oiData:     nil,
			wantSignal: "neutral",
		},
		{
			name:   "Bullish OI pattern",
			symbol: "BTCUSDT",
			quantData: &QuantData{
				Symbol: "BTCUSDT",
				Price:  50000,
				PriceChange: map[string]float64{
					"1h": 3.0,
					"4h": 6.0,
				},
			},
			oiData: &OITopData{
				Rank:              1,
				OIDeltaPercent:    5.0,
				OIDeltaValue:      10000000,
				PriceDeltaPercent: 2.0,
			},
			wantSignal: "long",
		},
		{
			name:   "Bearish OI pattern",
			symbol: "ETHUSDT",
			quantData: &QuantData{
				Symbol: "ETHUSDT",
				Price:  3000,
				PriceChange: map[string]float64{
					"1h": -3.0,
					"4h": -6.0,
				},
			},
			oiData: &OITopData{
				Rank:              2,
				OIDeltaPercent:    5.0,
				OIDeltaValue:      5000000,
				PriceDeltaPercent: -3.0,
			},
			wantSignal: "short",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultRiskScoreConfig()
			score := CalculateRiskScore(tt.symbol, tt.quantData, tt.oiData, &cfg)

			if score == nil {
				t.Fatal("CalculateRiskScore returned nil")
			}

			if score.Symbol != tt.symbol {
				t.Errorf("Symbol = %v, want %v", score.Symbol, tt.symbol)
			}

			if score.OverallScore < 0 || score.OverallScore > 100 {
				t.Errorf("OverallScore %d out of range [0, 100]", score.OverallScore)
			}

			if score.Confidence < 0 || score.Confidence > 100 {
				t.Errorf("Confidence %d out of range [0, 100]", score.Confidence)
			}

			// Check signal is valid
			validSignals := map[string]bool{
				"strong_long": true, "long": true, "neutral": true,
				"short": true, "strong_short": true,
			}
			if !validSignals[score.Signal] {
				t.Errorf("Invalid signal: %s", score.Signal)
			}

			// Check factor scores are in range
			if score.Factors.Technical.Score < 0 || score.Factors.Technical.Score > 100 {
				t.Errorf("Technical score %d out of range", score.Factors.Technical.Score)
			}
			if score.Factors.Volume.Score < 0 || score.Factors.Volume.Score > 100 {
				t.Errorf("Volume score %d out of range", score.Factors.Volume.Score)
			}
			if score.Factors.OI.Score < 0 || score.Factors.OI.Score > 100 {
				t.Errorf("OI score %d out of range", score.Factors.OI.Score)
			}
			if score.Factors.Sentiment.Score < 0 || score.Factors.Sentiment.Score > 100 {
				t.Errorf("Sentiment score %d out of range", score.Factors.Sentiment.Score)
			}
		})
	}
}

func TestOIFactorQuadrants(t *testing.T) {
	tests := []struct {
		name           string
		oiDelta        float64
		priceDelta     float64
		wantInterpret  string
		wantScoreRange [2]int // [min, max]
	}{
		{
			name:           "OI up + Price up = New longs bullish",
			oiDelta:        5.0,
			priceDelta:     2.0,
			wantInterpret:  "new_longs_bullish",
			wantScoreRange: [2]int{70, 100},
		},
		{
			name:           "OI up + Price down = New shorts bearish",
			oiDelta:        5.0,
			priceDelta:     -2.0,
			wantInterpret:  "new_shorts_bearish",
			wantScoreRange: [2]int{0, 30},
		},
		{
			name:           "OI down + Price up = Short squeeze",
			oiDelta:        -3.0,
			priceDelta:     2.0,
			wantInterpret:  "short_squeeze_bullish",
			wantScoreRange: [2]int{65, 85},
		},
		{
			name:           "OI down + Price down = Long liquidation",
			oiDelta:        -3.0,
			priceDelta:     -2.0,
			wantInterpret:  "long_liquidation_bearish",
			wantScoreRange: [2]int{20, 40},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oiData := &OITopData{
				Rank:              1,
				OIDeltaPercent:    tt.oiDelta,
				PriceDeltaPercent: tt.priceDelta,
			}

			factor := calculateOIFactor(oiData)

			if factor.Interpretation != tt.wantInterpret {
				t.Errorf("Interpretation = %v, want %v", factor.Interpretation, tt.wantInterpret)
			}

			if factor.Score < tt.wantScoreRange[0] || factor.Score > tt.wantScoreRange[1] {
				t.Errorf("Score %d not in range [%d, %d]", factor.Score, tt.wantScoreRange[0], tt.wantScoreRange[1])
			}
		})
	}
}

func TestClampScore(t *testing.T) {
	tests := []struct {
		input int
		want  int
	}{
		{-50, 0},
		{0, 0},
		{50, 50},
		{100, 100},
		{150, 100},
	}

	for _, tt := range tests {
		got := clampScore(tt.input)
		if got != tt.want {
			t.Errorf("clampScore(%d) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

func TestDefaultRiskScoreConfig(t *testing.T) {
	cfg := DefaultRiskScoreConfig()

	if !cfg.Enabled {
		t.Error("Default config should have Enabled=true")
	}

	totalWeight := cfg.TechnicalWeight + cfg.VolumeWeight + cfg.OIWeight + cfg.SentimentWeight
	if totalWeight < 0.99 || totalWeight > 1.01 {
		t.Errorf("Weight sum = %v, want 1.0", totalWeight)
	}

	if cfg.MinScoreToTrade < 0 || cfg.MinScoreToTrade > 100 {
		t.Errorf("MinScoreToTrade %d out of valid range", cfg.MinScoreToTrade)
	}
}

func TestDetermineSignal(t *testing.T) {
	tests := []struct {
		score      int
		wantSignal string
	}{
		{85, "strong_long"},
		{75, "strong_long"},
		{65, "long"},
		{50, "neutral"},
		{40, "neutral"},
		{30, "short"},
		{20, "strong_short"},
		{10, "strong_short"},
	}

	tech := TechnicalFactor{Score: 50}
	oi := OIFactor{Score: 50}

	for _, tt := range tests {
		got := determineSignal(tt.score, tech, oi)
		if got != tt.wantSignal {
			t.Errorf("determineSignal(%d) = %v, want %v", tt.score, got, tt.wantSignal)
		}
	}
}
