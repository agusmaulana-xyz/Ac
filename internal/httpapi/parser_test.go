package httpapi

import (
	"reflect"
	"testing"
)

func TestParserHandlesAllRealWorldSignalFormats(t *testing.T) {
	settings := parserSettings{
		threshold: 0.75,
		mapping: map[string]string{
			"XAUUSD": "XAUUSD",
			"GOLD":   "XAUUSD",
			"XAU":    "XAUUSD",
			"EMAS":   "XAUUSD",
		},
	}

	cases := []struct {
		name          string
		raw           string
		wantAction    string
		wantOrderType string
		wantSymbol    string
		wantEntry     *float64
		wantLow       *float64
		wantHigh      *float64
		wantSL        *float64
		wantTP        []float64
	}{
		{
			name: "1_slash_zone_dot_tp_nbsp_sl_arabic",
			raw: "XAUUSD Sell 3741/3746\nبيع الذهب\nTP1. 3737\nTP2. 3733\nTP3. 3729\nTP4. 3725\nTP5. 3721\nTP6. 3717\n\nSL.\u00a0\u00a0 3759\nاستخدام إدارة الأمو\n\nUse Money Management.",
			wantAction:    "SELL",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3741),
			wantHigh:      floatPtr(3746),
			wantSL:        floatPtr(3759),
			wantTP:        []float64{3737, 3733, 3729, 3725, 3721, 3717},
		},
		{
			name: "2_emoji_gold_sell_now_slash_superscript_tp_underscore_sl",
			raw: "⭐️Gold Sell Now 3619/3623\n\nبيع الذهب الآن 3619/3623\nTP¹ 3615\nTP² 3611\nTP³ 3607\nTP⁴ 3603\nTP⁵ 3599\nTP⁶ 3595\n\nSL_ 3635",
			wantAction:    "SELL",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3619),
			wantHigh:      floatPtr(3623),
			wantSL:        floatPtr(3635),
			wantTP:        []float64{3615, 3611, 3607, 3603, 3599, 3595},
		},
		{
			name: "3_image_single_entry_emojis_tp_open_trailing_x",
			raw: "GOLD SELL ⬇️⬇️\n\nSELL XAUUSD 3721 📊📊\n\n🌑TP1: 3716\n🌑TP2: 3711\n🌑TP3: 3706\n🌑TP4: 3701\n🌑TP5: 3696\n🌑TP6: OPEN\n🔴 SL: 3731❌",
			wantAction:    "SELL",
			wantOrderType: "MARKET",
			wantSymbol:    "XAUUSD",
			wantEntry:     floatPtr(3721),
			wantSL:        floatPtr(3731),
			wantTP:        []float64{3716, 3711, 3706, 3701, 3696},
		},
		{
			name: "4_buy_reversed_zone_number_before_tp_stop_loss",
			raw: "Gold\u00a0 BUY\u00a0 3699- 3696\n\n1 TP 3702\n2 TP 3705\n3 TP 3708\n4 TP 3711\n5 TP 3714\n\nStop Loss 3687",
			wantAction:    "BUY",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3696),
			wantHigh:      floatPtr(3699),
			wantSL:        floatPtr(3687),
			wantTP:        []float64{3702, 3705, 3708, 3711, 3714},
		},
		{
			name: "5_xauusd_sell_slash_4tp_dot_sl",
			raw: "XAUUSD Sell 3717/3720\nبيع الذهب\nTP1. 3713\nTP2. 3710\nTP3. 3706\nTP4. 3667\n\nSL.\u00a0\u00a0 3731\nاستخدام إدارة الأمو\n\nUse Money Management.",
			wantAction:    "SELL",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3717),
			wantHigh:      floatPtr(3720),
			wantSL:        floatPtr(3731),
			wantTP:        []float64{3713, 3710, 3706, 3667},
		},
		{
			name: "6_emoji_gold_buy_now_reversed_slash_mixed_case_superscript",
			raw: "😎Gold Buy Now 3632/3628\n\nاشترِ الذهب الآن 3632/3628\n\nTP¹ 3636\nTP² 3640\nTP³ 3644\nTP⁴ 3648\nTP⁵ 3652\nTp⁶ 3656\n\nSL_ 3618",
			wantAction:    "BUY",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3628),
			wantHigh:      floatPtr(3632),
			wantSL:        floatPtr(3618),
			wantTP:        []float64{3636, 3640, 3644, 3648, 3652, 3656},
		},
		{
			name: "7_gold_sell_now_dash_repeated_tp_and_tp_open",
			raw: "Gold sell now 3647 - 3651\n\nSL: 3657\n\nTP: 3645\nTP: 3643\nTP: 3641\nTP: 3639\nTP: 3637\nTP: open",
			wantAction:    "SELL",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3647),
			wantHigh:      floatPtr(3651),
			wantSL:        floatPtr(3657),
			wantTP:        []float64{3645, 3643, 3641, 3639, 3637},
		},
		{
			name: "8_signal_prefix_word_not_mistaken_for_symbol",
			raw: "SIGNAL BUY GOLD 3699 - 3696\n1️⃣ TP 3702\n2️⃣ TP 3708\nStop Loss 3687",
			wantAction:    "BUY",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3696),
			wantHigh:      floatPtr(3699),
			wantSL:        floatPtr(3687),
			wantTP:        []float64{3702, 3708},
		},
		{
			name: "9_arabic_only_gold_signal",
			raw: "بيع الذهب الآن 3619/3623\nTP1 3615\nTP2 3610\nSL 3635",
			wantAction:    "SELL",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3619),
			wantHigh:      floatPtr(3623),
			wantSL:        floatPtr(3635),
			wantTP:        []float64{3615, 3610},
		},
		{
			name: "10_gold_sell_now_single_price_bilingual_no_sl_tp",
			raw: "Gold Sell Now 3778 بيع الذهب الآن 3778",
			wantAction:    "SELL",
			wantOrderType: "MARKET",
			wantSymbol:    "XAUUSD",
			wantEntry:     floatPtr(3778),
			wantTP:        []float64{},
		},
		{
			name: "11_hashtag_gold_sell_now_market",
			raw: "#GOLD SELL NOW",
			wantAction:    "SELL",
			wantOrderType: "MARKET",
			wantSymbol:    "XAUUSD",
			wantTP:        []float64{},
		},
		{
			name: "12_xauusd_sell_now_identical_slash_entry_with_superscript_tps",
			raw: "XAUUSD Sell NOW 3778/3778 بيع الذهب Take profit ¹: 3773 Take profit ²: 3768 Take profit ³: 3763 Take profit ⁴: 3758 Take profit ⁵: 3753 Take profit ⁶: 3748 SL: 3790",
			wantAction:    "SELL",
			wantOrderType: "MARKET",
			wantSymbol:    "XAUUSD",
			wantEntry:     floatPtr(3778),
			wantSL:        floatPtr(3790),
			wantTP:        []float64{3773, 3768, 3763, 3758, 3753, 3748},
		},
		{
			name: "13_xauusd_sell_now_zone_with_superscript_tps",
			raw: "XAUUSD Sell NOW 3778/3782 بيع الذهب Take profit ¹: 3773 Take profit ²: 3768 Take profit ³: 3763 Take profit ⁴: 3758 Take profit ⁵: 3753 Take profit ⁶: 3748 SL: 3793",
			wantAction:    "SELL",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3778),
			wantHigh:      floatPtr(3782),
			wantSL:        floatPtr(3793),
			wantTP:        []float64{3773, 3768, 3763, 3758, 3753, 3748},
		},
		{
			name: "14_colon_superscript_tps_and_nbsp_sl",
			raw: "XAUUSD SELL 3754 /3756\n\n\nTP:¹ 3751\nTP:² 3748\nTP:³ 3745\nTP:⁴ 3742\nTP:⁵ 3739\n\nSL:\u00a03765\n\nUse proper risk management",
			wantAction:    "SELL",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3754),
			wantHigh:      floatPtr(3756),
			wantSL:        floatPtr(3765),
			wantTP:        []float64{3751, 3748, 3745, 3742, 3739},
		},
		{
			name: "15_ascii_colon_dash_hash_paren_tp_indices",
			raw: "XAUUSD SELL 3754 /3756\nTP:1 3751\nTP: 2 - 3748\nTP-3 3745\nTP#4: 3742\nTP(5) 3739\nSL: 3765",
			wantAction:    "SELL",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3754),
			wantHigh:      floatPtr(3756),
			wantSL:        floatPtr(3765),
			wantTP:        []float64{3751, 3748, 3745, 3742, 3739},
		},
		{
			name: "16_keycap_and_circled_ordinal_tp_labels",
			raw: "XAUUSD SELL 3754/3756\nTP:1️⃣ 3751\nTP:2️⃣ 3748\nTP:① 3745\nTP② 3742\nSL: 3765",
			wantAction:    "SELL",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3754),
			wantHigh:      floatPtr(3756),
			wantSL:        floatPtr(3765),
			wantTP:        []float64{3751, 3748, 3745, 3742},
		},
		{
			name: "17_eurusd_decimal_price_not_split_as_index",
			raw: "EURUSD BUY 1.0850\nTP: 1.0900\nTP:1 1.0950\nTP2. 1.1000\nSL: 1.0800",
			wantAction:    "BUY",
			wantOrderType: "MARKET",
			wantSymbol:    "EURUSD",
			wantEntry:     floatPtr(1.0850),
			wantSL:        floatPtr(1.0800),
			wantTP:        []float64{1.0900, 1.0950, 1.1000},
		},
		{
			name: "18_green_pips_arrow_entry_bulleted_targets_arrow_sl",
			raw: "🔻 XAUUSD (SELL)\nEntry → 3778\nTargets:\n✅ 3775\n✅ 3772\n✅ 3768\n✅ 3753\n✅ 3758\n✅3748\n\nSL → 3791",
			wantAction:    "SELL",
			wantOrderType: "MARKET",
			wantSymbol:    "XAUUSD",
			wantEntry:     floatPtr(3778),
			wantSL:        floatPtr(3791),
			wantTP:        []float64{3775, 3772, 3768, 3753, 3758, 3748},
		},
		{
			name: "19_star_trading_more_buy_typo_ignored_uses_first_entry",
			raw: "GOLD BUY 3778\nMORE BUY 4775\n\nTP 3781\nTP 3784\nTP 3788\nTP 3791\nTP 3794\nTP 3797\nTP 3800\nTP 3803\nTP 3806\nTP 3809\n\nSL 3765",
			wantAction:    "BUY",
			wantOrderType: "MARKET",
			wantSymbol:    "XAUUSD",
			wantEntry:     floatPtr(3778),
			wantSL:        floatPtr(3765),
			wantTP:        []float64{3781, 3784, 3788, 3791, 3794, 3797, 3800, 3803, 3806, 3809},
		},
		{
			name: "20_forex_king_checkmark_tp_and_tp_open",
			raw: "#GOLD SELL 3772-3776\n\n✔️TP 3768\n✔️TP 3762\n✔️TP 3756\n✔️TP 3752\n✔️TP 3745\n✔️TP 3740\n✔️TP 3736\nTP OPEN\nSL 3794",
			wantAction:    "SELL",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3772),
			wantHigh:      floatPtr(3776),
			wantSL:        floatPtr(3794),
			wantTP:        []float64{3768, 3762, 3756, 3752, 3745, 3740, 3736},
		},
		{
			name: "21_xauusd_gold_master_8_tps_and_dotted_stop_loss",
			raw: "XAUUSD Sell NOW 3788/3790\nبيع الذهب\nTake profit ¹: 3785\nTake profit ²: 3783\nTake profit ³: 3779\nTake profit ⁴: 3776\nTake profit ⁵: 3773\nTake profit ⁶: 3770\nTake profit ⁷: 3767\nTake profit ⁸: 3762\n\nStop loss.... 3800\n\nUse Proper Risk Management",
			wantAction:    "SELL",
			wantOrderType: "AUTO",
			wantSymbol:    "XAUUSD",
			wantLow:       floatPtr(3788),
			wantHigh:      floatPtr(3790),
			wantSL:        floatPtr(3800),
			wantTP:        []float64{3785, 3783, 3779, 3776, 3773, 3770, 3767, 3762},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !isTelegramSignalCandidate(tc.raw, "") {
				t.Fatalf("expected isTelegramSignalCandidate=true")
			}
			c := fallbackClassification(tc.raw)
			if !parserStructuredEnough(tc.raw, c) {
				t.Fatalf("expected parserStructuredEnough=true, got %+v", c)
			}
			status, symbol, _, reason := validateParserClassification(c, settings)
			if status != "PENDING" {
				t.Fatalf("status = %s (%s), classification = %+v", status, reason, c)
			}
			if c.Action == nil || *c.Action != tc.wantAction {
				t.Fatalf("action = %v, want %s", c.Action, tc.wantAction)
			}
			if c.OrderType == nil || *c.OrderType != tc.wantOrderType {
				t.Fatalf("order_type = %v, want %s", c.OrderType, tc.wantOrderType)
			}
			if symbol == nil || *symbol != tc.wantSymbol {
				t.Fatalf("symbol = %v, want %s", symbol, tc.wantSymbol)
			}
			if !equalFloatPtr(c.Entry, tc.wantEntry) {
				t.Fatalf("entry = %v, want %v", c.Entry, tc.wantEntry)
			}
			if !equalFloatPtr(c.EntryLow, tc.wantLow) || !equalFloatPtr(c.EntryHigh, tc.wantHigh) {
				t.Fatalf("zone = [%v, %v], want [%v, %v]", c.EntryLow, c.EntryHigh, tc.wantLow, tc.wantHigh)
			}
			if !equalFloatPtr(c.SL, tc.wantSL) {
				t.Fatalf("sl = %v, want %v", c.SL, tc.wantSL)
			}
			if !reflect.DeepEqual(c.TP, tc.wantTP) {
				t.Fatalf("tp = %v, want %v", c.TP, tc.wantTP)
			}
		})
	}
}

func TestUnmarshalGeminiClassificationHandlesOpenTargetsAndFences(t *testing.T) {
	raw := "```json\n{\"is_signal\":true,\"type\":\"new_signal\",\"action\":\"sell\",\"order_type\":null,\"symbol\":\"XAUUSD\",\"entry\":\"3721\",\"entry_low\":null,\"entry_high\":null,\"tp\":[3716,\"3711\",\"OPEN\",null],\"sl\":\"3731\",\"confidence\":0.92,\"reason\":\"ok\"}\n```"
	c, err := unmarshalGeminiClassification(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !c.IsSignal || c.Type != "NEW_SIGNAL" || c.Action == nil || *c.Action != "SELL" {
		t.Fatalf("unexpected classification: %+v", c)
	}
	if c.OrderType == nil || *c.OrderType != "MARKET" {
		t.Fatalf("expected inferred MARKET order type, got %v", c.OrderType)
	}
	if !equalFloatPtr(c.Entry, floatPtr(3721)) || !equalFloatPtr(c.SL, floatPtr(3731)) {
		t.Fatalf("unexpected entry/sl: %+v", c)
	}
	if !reflect.DeepEqual(c.TP, []float64{3716, 3711}) {
		t.Fatalf("tp = %v, want [3716 3711]", c.TP)
	}
}

func TestNonSignalsAreIgnored(t *testing.T) {
	nonSignals := []string{
		"TP1 hit +45 pips! Alhamdulillah",
		"(#XAUUSD_SELL 🔝🔝 🔽🔽TP/3 HIT🔽🔽 150 PIP'S MARKET MOVED 💥💥🎉🎉",
		"Join VIP sekarang untuk promo signal harian",
		"Selamat pagi semuanya, bersiap sesi London",
	}
	for _, msg := range nonSignals {
		if isTelegramSignalCandidate(msg, "") {
			c := fallbackClassification(msg)
			if c.IsSignal {
				t.Fatalf("expected non-signal for %q, got %+v", msg, c)
			}
		}
	}
}

func TestRRModeShapesParserOutput(t *testing.T) {
	rawBuy := "Gold Buy Now: 3755 - 3750 SL: 3745 TP1: 3760 TP2: 3765"
	base := fallbackClassification(rawBuy)

	// 1. TP_MAX -> only max TP (3765) + SL (3745)
	tpMaxSettings := parserSettings{
		threshold: 0.75,
		mapping:   map[string]string{"GOLD": "XAUUSD", "XAUUSD": "XAUUSD"},
		rrMode:    "TP_MAX",
	}
	cMax := applyRRModeToClassification(base, tpMaxSettings)
	status, _, norm, reason := validateParserClassification(cMax, tpMaxSettings)
	if status != "PENDING" {
		t.Fatalf("TP_MAX status=%s reason=%s", status, reason)
	}
	if !reflect.DeepEqual(cMax.TP, []float64{3765}) {
		t.Fatalf("TP_MAX tp=%v, want [3765]", cMax.TP)
	}
	if !equalFloatPtr(cMax.SL, floatPtr(3745)) {
		t.Fatalf("TP_MAX sl=%v, want 3745", cMax.SL)
	}
	wantMaxNorm := "BUY : ENTRY ZONE : 3750–3755 | TP : 3765 | SL : 3745"
	if norm == nil || *norm != wantMaxNorm {
		t.Fatalf("TP_MAX normalized=%v, want %q", norm, wantMaxNorm)
	}

	// 2. PARTIAL -> all TPs (3760, 3765) + entry count indicator
	partialSettings := parserSettings{
		threshold: 0.75,
		mapping:   map[string]string{"GOLD": "XAUUSD", "XAUUSD": "XAUUSD"},
		rrMode:    "PARTIAL",
	}
	cPartial := applyRRModeToClassification(base, partialSettings)
	status, _, norm, reason = validateParserClassification(cPartial, partialSettings)
	if status != "PENDING" {
		t.Fatalf("PARTIAL status=%s reason=%s", status, reason)
	}
	if !reflect.DeepEqual(cPartial.TP, []float64{3760, 3765}) {
		t.Fatalf("PARTIAL tp=%v, want [3760 3765]", cPartial.TP)
	}
	wantPartialNorm := "BUY : ENTRY ZONE : 3750–3755 | TP : 3760, 3765 (2 entries) | SL : 3745"
	if norm == nil || *norm != wantPartialNorm {
		t.Fatalf("PARTIAL normalized=%v, want %q", norm, wantPartialNorm)
	}

	// 3. FIXED_PIPS -> single MARKET entry picking nearest bound + fixed pips
	fixedSettings := parserSettings{
		threshold: 0.75,
		mapping:   map[string]string{"GOLD": "XAUUSD", "XAUUSD": "XAUUSD"},
		rrMode:    "FIXED_PIPS",
		rrTPPips:  100,
		rrSLPips:  50,
	}
	cFixed := applyRRModeToClassificationWithPrice(base, fixedSettings, 3756)
	status, _, norm, reason = validateParserClassification(cFixed, fixedSettings)
	if status != "PENDING" {
		t.Fatalf("FIXED_PIPS status=%s reason=%s", status, reason)
	}
	if len(cFixed.TP) != 0 || cFixed.SL != nil {
		t.Fatalf("FIXED_PIPS expected empty raw TP/SL, got tp=%v sl=%v", cFixed.TP, cFixed.SL)
	}
	if cFixed.Entry == nil || *cFixed.Entry != 3755 || cFixed.EntryLow != nil || cFixed.EntryHigh != nil {
		t.Fatalf("FIXED_PIPS expected single nearest entry 3755, got entry=%v zone=[%v,%v]", cFixed.Entry, cFixed.EntryLow, cFixed.EntryHigh)
	}
	if cFixed.OrderType == nil || *cFixed.OrderType != "MARKET" {
		t.Fatalf("FIXED_PIPS expected MARKET order type, got %v", cFixed.OrderType)
	}
	wantFixedNorm := "BUY : 3755 | TP : 100 pips | SL : 50 pips (FIXED)"
	if norm == nil || *norm != wantFixedNorm {
		t.Fatalf("FIXED_PIPS normalized=%v, want %q", norm, wantFixedNorm)
	}

	// 4. SELL in TP_MAX -> picks lowest TP (3748)
	rawSell := "XAUUSD Sell NOW 3778 - 3782 SL: 3793 TP1: 3773 TP2: 3760 TP3: 3748"
	cSell := applyRRModeToClassification(fallbackClassification(rawSell), tpMaxSettings)
	if !reflect.DeepEqual(cSell.TP, []float64{3748}) {
		t.Fatalf("SELL TP_MAX tp=%v, want [3748]", cSell.TP)
	}

	// 5. Colon-superscript SELL in TP_MAX -> picks 3739, never 1
	rawColonSup := "XAUUSD SELL 3754 /3756\n\n\nTP:¹ 3751\nTP:² 3748\nTP:³ 3745\nTP:⁴ 3742\nTP:⁵ 3739\n\nSL:\u00a03765\n\nUse proper risk management"
	cColonSup := applyRRModeToClassification(fallbackClassification(rawColonSup), tpMaxSettings)
	status, _, norm, reason = validateParserClassification(cColonSup, tpMaxSettings)
	if status != "PENDING" {
		t.Fatalf("colon-superscript TP_MAX status=%s reason=%s", status, reason)
	}
	wantColonSupNorm := "SELL : ENTRY ZONE : 3754–3756 | TP : 3739 | SL : 3765"
	if norm == nil || *norm != wantColonSupNorm {
		t.Fatalf("colon-superscript TP_MAX normalized=%v, want %q", norm, wantColonSupNorm)
	}
}

func TestOutOfScaleTPOrSLIsRejected(t *testing.T) {
	c := signalClassification{
		IsSignal:   true,
		Type:       "NEW_SIGNAL",
		Action:     strPtr("SELL"),
		OrderType:  strPtr("AUTO"),
		Symbol:     strPtr("XAUUSD"),
		EntryLow:   floatPtr(3754),
		EntryHigh:  floatPtr(3756),
		TP:         []float64{1},
		SL:         floatPtr(3765),
		Confidence: 0.95,
	}
	if hasValidDirectionalLevels(c) {
		t.Fatalf("expected hasValidDirectionalLevels=false for absurd TP=1 on entry 3754-3756")
	}
	settings := parserSettings{threshold: 0.75, mapping: map[string]string{"XAUUSD": "XAUUSD"}}
	status, _, _, _ := validateParserClassification(c, settings)
	if status != "REJECTED" {
		t.Fatalf("expected REJECTED for absurd TP=1, got %s", status)
	}
}

func TestTradingViewTypoSLInFixedPipsAndGeminiTypeNormalization(t *testing.T) {
	rawTV := "GOLD SELL 3781\nMORE SELL 3784\n\nTP¹ 3778\nTP² 3775\nTP³ 3772\nTP⁴ 3769\nTP⁵ 3766\nTP⁶ 3763\nTP⁷ 3760\nTP⁸ 3757\n\nSL_379"
	fixedSettings := parserSettings{
		threshold: 0.75,
		mapping:   map[string]string{"GOLD": "XAUUSD", "XAUUSD": "XAUUSD"},
		rrMode:    "FIXED_PIPS",
		rrTPPips:  200,
		rrSLPips:  100,
	}
	c := fallbackClassification(rawTV)
	if !parserStructuredEnoughForSettings(rawTV, c, fixedSettings) {
		t.Fatalf("expected parserStructuredEnoughForSettings=true in FIXED_PIPS mode, got %+v", c)
	}
	c = applyRRModeToClassification(c, fixedSettings)
	status, symbol, norm, reason := validateParserClassification(c, fixedSettings)
	if status != "PENDING" {
		t.Fatalf("expected PENDING for Trading View in FIXED_PIPS mode, got %s (%s)", status, reason)
	}
	if symbol == nil || *symbol != "XAUUSD" {
		t.Fatalf("symbol=%v, want XAUUSD", symbol)
	}
	wantNorm := "SELL : 3781 | TP : 200 pips | SL : 100 pips (FIXED)"
	if norm == nil || *norm != wantNorm {
		t.Fatalf("normalized=%v, want %q", norm, wantNorm)
	}

	// User exact example: XAUUSD BUY 3749/3746 with live price 3751 -> 3749; with live price 3745 -> 3746.
	rawBuyZone := "XAUUSD BUY 3749/3746\nشراء الذهب\nTP1. 3753\nTP2. 3756\nTP3. 3760\nTP4. 3779\n\nSL.\u00a0\u00a0 3736\nاستخدام إدارة الأموال\n\nUse Money Management"
	cNearHigh := applyRRModeToClassificationWithPrice(fallbackClassification(rawBuyZone), fixedSettings, 3751)
	status, _, norm, reason = validateParserClassification(cNearHigh, fixedSettings)
	if status != "PENDING" || norm == nil || *norm != "BUY : 3749 | TP : 200 pips | SL : 100 pips (FIXED)" {
		t.Fatalf("near high failed: status=%s reason=%s norm=%v", status, reason, norm)
	}
	cNearLow := applyRRModeToClassificationWithPrice(fallbackClassification(rawBuyZone), fixedSettings, 3745)
	status, _, norm, reason = validateParserClassification(cNearLow, fixedSettings)
	if status != "PENDING" || norm == nil || *norm != "BUY : 3746 | TP : 200 pips | SL : 100 pips (FIXED)" {
		t.Fatalf("near low failed: status=%s reason=%s norm=%v", status, reason, norm)
	}

	// Gemini returning any non-UPDATE signal type (e.g. "NEW", "BUY", "SCALP") must normalize cleanly.
	for _, rawType := range []string{"NEW", "BUY", "SCALP", ""} {
		geminiJSON := `{"is_signal":true,"type":"` + rawType + `","action":"SELL","order_type":"MARKET","symbol":"GOLD","entry":3781,"tp":[3778],"sl":3790,"confidence":1,"reason":"ok"}`
		parsed, err := unmarshalGeminiClassification(geminiJSON)
		if err != nil {
			t.Fatalf("unmarshalGeminiClassification(%q) failed: %v", rawType, err)
		}
		if parsed.Type != "NEW_SIGNAL" {
			t.Fatalf("expected normalized Type=NEW_SIGNAL for %q, got %q", rawType, parsed.Type)
		}
	}
}

func equalFloatPtr(a, b *float64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
