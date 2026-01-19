package kernel

import (
	"math"
)

// RiskScore multi-factor regression risk scoring
type RiskScore struct {
	Symbol       string          `json:"symbol"`
	OverallScore int             `json:"overall_score"` // 0-100, higher = lower risk
	Signal       string          `json:"signal"`        // "strong_long", "long", "neutral", "short", "strong_short"
	Confidence   int             `json:"confidence"`    // 0-100
	Factors      FactorBreakdown `json:"factors"`
}

// FactorBreakdown breakdown of individual factors
type FactorBreakdown struct {
	Technical TechnicalFactor `json:"technical"` // Weight: 35%
	Volume    VolumeFactor    `json:"volume"`    // Weight: 20%
	OI        OIFactor        `json:"oi"`        // Weight: 25%
	Sentiment SentimentFactor `json:"sentiment"` // Weight: 20%
}

// TechnicalFactor technical analysis factor
type TechnicalFactor struct {
	Score       int     `json:"score"`        // 0-100
	RSI         float64 `json:"rsi"`          // Raw RSI value
	RSISignal   string  `json:"rsi_signal"`   // "oversold"/"neutral"/"overbought"
	MACDSignal  string  `json:"macd_signal"`  // "bullish"/"neutral"/"bearish"
	EMAPosition string  `json:"ema_position"` // "above"/"at"/"below"
	ATRPercent  float64 `json:"atr_percent"`  // ATR as percentage of price
}

// VolumeFactor volume analysis factor
type VolumeFactor struct {
	Score         int     `json:"score"`
	VolumeRatio   float64 `json:"volume_ratio"`   // Current / Average volume
	TrendStrength string  `json:"trend_strength"` // "strong"/"moderate"/"weak"
}

// OIFactor open interest factor
type OIFactor struct {
	Score          int     `json:"score"`
	OIDeltaPercent float64 `json:"oi_delta_percent"` // OI change percentage
	PriceDelta     float64 `json:"price_delta"`      // Price change percentage
	Interpretation string  `json:"interpretation"`   // Quadrant interpretation
}

// SentimentFactor market sentiment factor
type SentimentFactor struct {
	Score       int     `json:"score"`
	FundingRate float64 `json:"funding_rate"`
	NetflowSign string  `json:"netflow_sign"` // "inflow"/"neutral"/"outflow"
}

// RiskScoreConfig configuration for risk score calculation
type RiskScoreConfig struct {
	Enabled           bool    `json:"enabled"`
	TechnicalWeight   float64 `json:"technical_weight"`   // Default: 0.35
	VolumeWeight      float64 `json:"volume_weight"`      // Default: 0.20
	OIWeight          float64 `json:"oi_weight"`          // Default: 0.25
	SentimentWeight   float64 `json:"sentiment_weight"`   // Default: 0.20
	MinScoreToTrade   int     `json:"min_score_to_trade"` // Default: 40
}

// DefaultRiskScoreConfig returns default configuration
func DefaultRiskScoreConfig() RiskScoreConfig {
	return RiskScoreConfig{
		Enabled:           true,
		TechnicalWeight:   0.35,
		VolumeWeight:      0.20,
		OIWeight:          0.25,
		SentimentWeight:   0.20,
		MinScoreToTrade:   40,
	}
}

// CalculateRiskScore calculates the multi-factor risk score for a symbol
func CalculateRiskScore(symbol string, quantData *QuantData, oiData *OITopData, cfg *RiskScoreConfig) *RiskScore {
	if cfg == nil {
		defaultCfg := DefaultRiskScoreConfig()
		cfg = &defaultCfg
	}

	tech := calculateTechnicalFactor(quantData)
	vol := calculateVolumeFactor(quantData)
	oi := calculateOIFactor(oiData)
	sentiment := calculateSentimentFactor(quantData)

	overallScore := int(
		float64(tech.Score)*cfg.TechnicalWeight +
			float64(vol.Score)*cfg.VolumeWeight +
			float64(oi.Score)*cfg.OIWeight +
			float64(sentiment.Score)*cfg.SentimentWeight,
	)

	overallScore = clampScore(overallScore)
	signal := determineSignal(overallScore, tech, oi)
	confidence := calculateConfidence(tech, vol, oi, sentiment)

	return &RiskScore{
		Symbol:       symbol,
		OverallScore: overallScore,
		Signal:       signal,
		Confidence:   confidence,
		Factors: FactorBreakdown{
			Technical: tech,
			Volume:    vol,
			OI:        oi,
			Sentiment: sentiment,
		},
	}
}

// calculateTechnicalFactor computes technical analysis score
func calculateTechnicalFactor(quantData *QuantData) TechnicalFactor {
	if quantData == nil {
		return TechnicalFactor{Score: 50, RSISignal: "neutral", MACDSignal: "neutral", EMAPosition: "at"}
	}

	score := 50
	rsiSignal := "neutral"
	macdSignal := "neutral"
	emaPosition := "at"
	var rsi, atrPercent float64
	rsi = 50.0 // Default to neutral RSI

	// Price change analysis for trend detection
	if quantData.PriceChange != nil {
		if pc1h, ok := quantData.PriceChange["1h"]; ok {
			if pc1h > 2 {
				score += 15
				emaPosition = "above"
			} else if pc1h < -2 {
				score -= 15
				emaPosition = "below"
			}
		}
		if pc4h, ok := quantData.PriceChange["4h"]; ok {
			if pc4h > 5 {
				score += 10
				macdSignal = "bullish"
			} else if pc4h < -5 {
				score -= 10
				macdSignal = "bearish"
			}
		}
	}

	// OI data for momentum confirmation
	if quantData.OI != nil {
		for _, oiData := range quantData.OI {
			if oiData != nil && oiData.Delta != nil {
				if d1h, ok := oiData.Delta["1h"]; ok && d1h != nil {
					if d1h.OIDeltaPercent > 3 {
						rsi = 30 // Simulated RSI based on OI surge
						rsiSignal = "oversold"
						score += 10
					} else if d1h.OIDeltaPercent < -3 {
						rsi = 70
						rsiSignal = "overbought"
						score -= 10
					} else {
						rsi = 50
					}
				}
			}
		}
	}

	// ATR estimation from price volatility
	if quantData.PriceChange != nil {
		if pc1h, ok := quantData.PriceChange["1h"]; ok {
			atrPercent = math.Abs(pc1h) * 0.5
		}
	}

	return TechnicalFactor{
		Score:       clampScore(score),
		RSI:         rsi,
		RSISignal:   rsiSignal,
		MACDSignal:  macdSignal,
		EMAPosition: emaPosition,
		ATRPercent:  atrPercent,
	}
}

// calculateVolumeFactor computes volume analysis score
func calculateVolumeFactor(quantData *QuantData) VolumeFactor {
	if quantData == nil {
		return VolumeFactor{Score: 50, VolumeRatio: 1.0, TrendStrength: "moderate"}
	}

	score := 50
	volumeRatio := 1.0
	trendStrength := "moderate"

	// Use netflow data as volume proxy
	if quantData.Netflow != nil {
		totalFlow := 0.0
		flowCount := 0

		if quantData.Netflow.Institution != nil {
			if quantData.Netflow.Institution.Future != nil {
				for _, v := range quantData.Netflow.Institution.Future {
					totalFlow += v
					flowCount++
				}
			}
		}
		if quantData.Netflow.Personal != nil {
			if quantData.Netflow.Personal.Future != nil {
				for _, v := range quantData.Netflow.Personal.Future {
					totalFlow += v
					flowCount++
				}
			}
		}

		if flowCount > 0 {
			avgFlow := totalFlow / float64(flowCount)
			if avgFlow > 0 {
				volumeRatio = 1.0 + avgFlow/100000000 // Normalize to ratio
				score += int(math.Min(avgFlow/10000000, 25))
				trendStrength = "strong"
			} else if avgFlow < 0 {
				volumeRatio = 1.0 + avgFlow/100000000
				score -= int(math.Min(math.Abs(avgFlow)/10000000, 25))
				trendStrength = "weak"
			}
		}
	}

	return VolumeFactor{
		Score:         clampScore(score),
		VolumeRatio:   volumeRatio,
		TrendStrength: trendStrength,
	}
}

// calculateOIFactor computes open interest factor score
func calculateOIFactor(oiData *OITopData) OIFactor {
	if oiData == nil {
		return OIFactor{Score: 50, Interpretation: "no_data"}
	}

	score := 50
	interpretation := "neutral"

	oiDelta := oiData.OIDeltaPercent
	priceDelta := oiData.PriceDeltaPercent

	// OI-Price quadrant analysis
	if oiDelta > 0 && priceDelta > 0 {
		// OI up, Price up: New longs entering, bullish
		score = 70 + int(math.Min(oiDelta*2, 20))
		interpretation = "new_longs_bullish"
	} else if oiDelta > 0 && priceDelta < 0 {
		// OI up, Price down: New shorts entering, bearish
		score = 30 - int(math.Min(oiDelta*2, 20))
		interpretation = "new_shorts_bearish"
	} else if oiDelta < 0 && priceDelta > 0 {
		// OI down, Price up: Short squeeze, bullish momentum
		score = 65 + int(math.Min(math.Abs(oiDelta)*1.5, 15))
		interpretation = "short_squeeze_bullish"
	} else if oiDelta < 0 && priceDelta < 0 {
		// OI down, Price down: Long liquidation, bearish
		score = 35 - int(math.Min(math.Abs(oiDelta)*1.5, 15))
		interpretation = "long_liquidation_bearish"
	}

	return OIFactor{
		Score:          clampScore(score),
		OIDeltaPercent: oiDelta,
		PriceDelta:     priceDelta,
		Interpretation: interpretation,
	}
}

// calculateSentimentFactor computes market sentiment score
func calculateSentimentFactor(quantData *QuantData) SentimentFactor {
	if quantData == nil {
		return SentimentFactor{Score: 50, NetflowSign: "neutral"}
	}

	score := 50
	fundingRate := 0.0
	netflowSign := "neutral"

	// Analyze netflow for sentiment
	if quantData.Netflow != nil {
		totalInflow := 0.0

		if quantData.Netflow.Institution != nil {
			if quantData.Netflow.Institution.Future != nil {
				for _, v := range quantData.Netflow.Institution.Future {
					totalInflow += v
				}
			}
			if quantData.Netflow.Institution.Spot != nil {
				for _, v := range quantData.Netflow.Institution.Spot {
					totalInflow += v
				}
			}
		}

		if totalInflow > 10000000 {
			netflowSign = "inflow"
			score += int(math.Min(totalInflow/50000000, 30))
		} else if totalInflow < -10000000 {
			netflowSign = "outflow"
			score -= int(math.Min(math.Abs(totalInflow)/50000000, 30))
		}
	}

	return SentimentFactor{
		Score:       clampScore(score),
		FundingRate: fundingRate,
		NetflowSign: netflowSign,
	}
}

// determineSignal determines the trading signal from scores
func determineSignal(overallScore int, tech TechnicalFactor, oi OIFactor) string {
	if overallScore >= 75 {
		return "strong_long"
	} else if overallScore >= 60 {
		return "long"
	} else if overallScore >= 40 {
		return "neutral"
	} else if overallScore >= 25 {
		return "short"
	}
	return "strong_short"
}

// calculateConfidence calculates overall confidence level
func calculateConfidence(tech TechnicalFactor, vol VolumeFactor, oi OIFactor, sentiment SentimentFactor) int {
	// Higher confidence when factors agree
	scores := []int{tech.Score, vol.Score, oi.Score, sentiment.Score}

	avg := 0
	for _, s := range scores {
		avg += s
	}
	avg /= len(scores)

	variance := 0.0
	for _, s := range scores {
		diff := float64(s - avg)
		variance += diff * diff
	}
	variance /= float64(len(scores))

	// Lower variance = higher confidence (factors agree)
	// Variance of 0 = 100% confidence, variance of 2500 = 0% confidence
	confidence := int(math.Max(0, 100-math.Sqrt(variance)*2))

	return clampScore(confidence)
}

// clampScore ensures score is within 0-100 range
func clampScore(score int) int {
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}
