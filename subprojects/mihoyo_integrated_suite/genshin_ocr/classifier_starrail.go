package main

import (
	"strings"
)

const (
	interfaceUnknown      = "\u672a\u77e5\u754c\u9762"
	interfaceLoginSuccess = "\u767b\u5f55\u6210\u529f\u754c\u9762"
	interfaceLoginAccount = "\u8d26\u53f7\u767b\u5f55\u754c\u9762"
	interfaceConsent      = "\u540c\u610f\u6846"
	interfacePhoneCode    = "+86\u754c\u9762"
)

func classifyScreenByGame(gameID string, items []OCRItem) ScreenDecision {
	switch strings.TrimSpace(gameID) {
	case "StarRailCN", "StarRailOS":
		return classifyStarRailScreen(items)
	default:
		return classifyScreen(items)
	}
}

func classifyStarRailScreen(items []OCRItem) ScreenDecision {
	texts := make([]string, 0, len(items))
	allText := strings.Builder{}
	for _, item := range items {
		texts = append(texts, item.Text)
		allText.WriteString(item.Text)
		allText.WriteString(" ")
	}
	norm := normalizeText(allText.String())
	evidence := make([]string, 0, 16)

	hasStartGame := keywordMatched(norm, "\u5f00\u59cb\u6e38\u620f")
	hasStarRailName := keywordMatched(norm, "\u661f\u7a79\u94c1\u9053")
	successByComboA := hasStartGame && hasStarRailName

	hasClickEnter := keywordMatched(norm, "\u70b9\u51fb\u8fdb\u5165")
	hasLogout := keywordMatched(norm, "\u767b\u51fa")
	hasUpdate := keywordMatched(norm, "\u66f4\u65b0")
	successByComboB := hasClickEnter && hasLogout && hasUpdate

	successScore := boolToInt(hasStartGame) + boolToInt(hasStarRailName) + boolToInt(hasClickEnter) + boolToInt(hasLogout) + boolToInt(hasUpdate)
	if hasClickEnter {
		successScore += 3
		if strings.Contains(norm, "\u70b9\u51fb\u8fdb\u5165") {
			evidence = append(evidence, "\u547d\u4e2d\u767b\u5f55\u6210\u529f\u5f3a\u89c4\u5219: \u70b9\u51fb\u8fdb\u5165")
		} else {
			evidence = append(evidence, "\u547d\u4e2d\u767b\u5f55\u6210\u529f\u5f3a\u89c4\u5219: \u70b9\u51fb\u8fdb\u5165(4\u4e2d3)")
		}
	}
	if successByComboA {
		successScore += 2
		evidence = append(evidence, "\u547d\u4e2d\u767b\u5f55\u6210\u529f\u7ec4\u5408A: \u5f00\u59cb\u6e38\u620f + \u661f\u7a79\u94c1\u9053")
	}
	if successByComboB {
		successScore += 2
		evidence = append(evidence, "\u547d\u4e2d\u767b\u5f55\u6210\u529f\u7ec4\u5408B: \u70b9\u51fb\u8fdb\u5165 + \u767b\u51fa + \u66f4\u65b0")
	}
	successAll := hasClickEnter

	hasVerifyCode := keywordMatched(norm, "\u9a8c\u8bc1\u7801")
	hasTapTap := keywordMatched(norm, "taptap")
	hasPlus86 := keywordMatchedStrict(norm, "+86") || keywordMatchedStrict(norm, "\uff0b86")
	if !hasPlus86 {
		// OCR occasionally loses '+'; only allow bare "86" when other anchors already exist.
		hasPlus86 = keywordMatchedStrict(norm, "86") && hasVerifyCode && hasTapTap
	}
	phoneCodeScore := boolToInt(hasPlus86) + boolToInt(hasVerifyCode) + boolToInt(hasTapTap)
	phoneCodeAll := hasPlus86 && hasVerifyCode && hasTapTap
	if phoneCodeAll {
		phoneCodeScore += 2
		evidence = append(evidence, "\u547d\u4e2d+86\u754c\u9762: +86 + \u9a8c\u8bc1\u7801 + taptap")
	}

	hasInputPassword := keywordMatched(norm, "\u8f93\u5165\u5bc6\u7801")
	hasForgotPassword := keywordMatched(norm, "\u5fd8\u8bb0\u5bc6\u7801")
	loginScore := boolToInt(hasInputPassword) + boolToInt(hasForgotPassword)
	loginAll := hasInputPassword && hasForgotPassword
	successAll = successAll && !loginAll
	if loginAll {
		loginScore += 2
		evidence = append(evidence, "\u547d\u4e2d\u8d26\u53f7\u767b\u5f55\u754c\u9762: \u8f93\u5165\u5bc6\u7801 + \u5fd8\u8bb0\u5bc6\u7801")
	}

	hasCareful := keywordMatched(norm, "\u4ed4\u7ec6")
	hasText := keywordMatched(norm, "\u6587\u672c")
	hasDisagree := keywordMatchedStrict(norm, "\u4e0d\u540c\u610f")
	hasAgree := keywordMatched(norm, "\u540c\u610f")
	consentScore := boolToInt(hasCareful) + boolToInt(hasText) + boolToInt(hasDisagree) + boolToInt(hasAgree)
	consentAll := hasCareful && hasText && hasDisagree && hasAgree
	if consentAll {
		consentScore += 2
		evidence = append(evidence, "\u547d\u4e2d\u540c\u610f\u6846: \u4ed4\u7ec6 + \u6587\u672c + \u4e0d\u540c\u610f + \u540c\u610f")
	}

	decision := ScreenDecision{
		Interface:      interfaceUnknown,
		Score:          0,
		SuccessScore:   successScore,
		LoginScore:     loginScore,
		ConsentScore:   consentScore,
		PhoneCodeScore: phoneCodeScore,
		Evidence:       evidence,
		Texts:          texts,
	}

	if loginAll {
		decision.Interface = interfaceLoginAccount
		decision.Score = loginScore
		return decision
	}
	if phoneCodeAll {
		decision.Interface = interfacePhoneCode
		decision.Score = phoneCodeScore
		return decision
	}
	if consentAll {
		decision.Interface = interfaceConsent
		decision.Score = consentScore
		return decision
	}
	if successAll {
		decision.Interface = interfaceLoginSuccess
		decision.Score = successScore
		return decision
	}

	decision.Score = max3(phoneCodeScore, loginScore, consentScore)
	return decision
}

func max3(a, b, c int) int {
	if a < b {
		a = b
	}
	if a < c {
		a = c
	}
	return a
}
