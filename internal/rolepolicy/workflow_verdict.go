package rolepolicy

import (
	"regexp"
	"strings"
)

const workflowVerdictValue = "(?:accepted|rejected|needs_changes)"
const workflowVerdictSHA = "[0-9a-f]{8,64}"
const workflowVerdictEmphasis = "(?:\\*{1,3}|_{1,3}|`)"
const workflowVerdictLabelName = "(?:(?:my |our |the )?(?:(?:final |review )?verdict|review (?:outcome|result))|(?:최종 )?(?:검수 (?:판정|결과)|판정)|결과)"
const workflowVerdictLabelToken = workflowVerdictEmphasis + "?" + workflowVerdictLabelName + workflowVerdictEmphasis + "?"
const workflowVerdictSeparator = "(?:[:：—–]|is\\b|was\\b|은|는)"
const workflowVerdictCommitRef = "(?:`" + workflowVerdictSHA + "`|" + workflowVerdictSHA + ")"

var (
	workflowVerdictLabel              = regexp.MustCompile("(?i)^(" + workflowVerdictEmphasis + "?)(" + workflowVerdictLabelName + ")(" + workflowVerdictEmphasis + "?)\\s*" + workflowVerdictSeparator + "(" + workflowVerdictEmphasis + "?)")
	workflowVerdictLabelOnly          = regexp.MustCompile("(?i)^(" + workflowVerdictEmphasis + "?)" + workflowVerdictLabelName + "(" + workflowVerdictEmphasis + "?)\\s*[:：]?(" + workflowVerdictEmphasis + "?)$")
	workflowVerdictValueLine          = regexp.MustCompile("^(" + workflowVerdictValue + ")(?:[.]|입니다[.]?)?$")
	workflowVerdictDecoratedValue     = regexp.MustCompile("^(" + workflowVerdictEmphasis + ")(" + workflowVerdictValue + ")(" + workflowVerdictEmphasis + ")((?:[.]|입니다[.]?)?)$")
	workflowVerdictReviewTitle        = regexp.MustCompile("^#[#]{0,5} [A-Z]+-[0-9]+ (?:[[:alpha:] ]*(?:review|Review)|[가-힣 ]*검수) [—–] (.+)$")
	workflowVerdictKorean             = regexp.MustCompile("^(?:`" + workflowVerdictSHA + "` )?검수 (?:판정|결과)(?:은|는) (.+)$")
	workflowVerdictKoreanNeedsChanges = regexp.MustCompile(`^(?:독립 )?검수 결과는 수정 필요\((needs_changes)\)입니다[.]?$`)
	workflowVerdictKoreanCommit       = regexp.MustCompile("^검수 완료\\((" + workflowVerdictValue + ")\\)[.] 대상 커밋 `?" + workflowVerdictSHA + "`?[.]?$")
	workflowVerdictNativeCommit       = regexp.MustCompile("^\\*\\*(" + workflowVerdictValue + ") [—–] `" + workflowVerdictSHA + "`의 이전 P[0-9]+ 해소를 확인했습니다[.]\\*\\*$")
	workflowVerdictEnglishCommit      = regexp.MustCompile("^(" + workflowVerdictValue + ")(?:[.] (?:Reviewed commit|Exact reviewed product commit:) | for (?:exact|fixed product/source|reviewed) commit )" +
		workflowVerdictCommitRef + "(?: [(]parent " + workflowVerdictCommitRef + "[)])?(?:[.](?: (.*))?)?$")
	workflowVerdictContextToken = regexp.MustCompile(`\b` + workflowVerdictValue + `\b`)
	workflowVerdictBold         = regexp.MustCompile("^\\*\\*(?:(?i:(?:review |final )?verdict)(?: [—–])? |(?:[A-Z]+-[0-9]+ )?(?:독립 )?(?:검수 )?(?:판정|결과)(?:은|는) )(" +
		workflowVerdictValue + "|`" + workflowVerdictValue + "`)(?:입니다)?[.]?\\*\\*(?: .*)?$")
	workflowVerdictWithContext      = regexp.MustCompile("^(" + workflowVerdictValue + ")[.] (.*)$")
	workflowVerdictWithdrawal       = `(?:I |we )?(?:withdraw|retract|revoke)\b|(?:(?:the |my |our )?(?:previous |prior )?(?:verdict|acceptance|approval)) (?:is |was )?(?:withdrawn|retracted|revoked|pending|superseded)\b|(?:판정|수용|승인)(?:을|를|은|는)? (?:철회|보류)`
	workflowVerdictControl          = regexp.MustCompile(`(?i)(?:^|[.!?;]\s+)(?:` + workflowVerdictLabelToken + `\s*` + workflowVerdictSeparator + `|(?:` + workflowVerdictEmphasis + `)?(?:` + workflowVerdictWithdrawal + `))`)
	workflowVerdictWithdrawn        = regexp.MustCompile(`(?i)^(?:` + workflowVerdictWithdrawal + `)`)
	workflowVerdictInlineWithdrawal = regexp.MustCompile(`(?i)[.!?;]\s+(?:` + workflowVerdictWithdrawal + `)`)
	workflowVerdictDecoration       = regexp.MustCompile(workflowVerdictEmphasis)

	workflowVerdictTarget = regexp.MustCompile("(?i)(?:^|[.!?;]\\s+|\\bfor )(?:target|reviewed(?: product)?(?: source)? commit|exact reviewed product commit|exact commit|fixed product/source commit)[ :]+(`?" + workflowVerdictSHA + "`?)(?:\\b|`)")
	workflowVerdictBullet = regexp.MustCompile(`^(?:#{1,6}|[-+*]|[0-9]+[.)])\s+`)
)

// WorkflowVerdictMatches requires an explicit affirmative declaration and
// agreement across the complete legacy publication.
func WorkflowVerdictMatches(publication, expected string) bool {
	found, agrees := WorkflowVerdictAgreement(publication, expected)
	return found && agrees
}

// WorkflowVerdictAgreement permits an official structured result to supply
// the verdict when prose makes no declaration. Explicit conflicting or
// withdrawn declarations still require resolution.
func WorkflowVerdictAgreement(publication, expected string) (found, agrees bool) {
	lines := strings.Split(publication, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, ReviewMarker) {
			continue
		}
		plain := workflowVerdictBullet.ReplaceAllString(line, "")
		// Withdrawal evidence is semantic. Markdown can decorate any
		// part of the sentence, including the verb itself. Ignore that
		// decoration for disqualification, never to establish acceptance.
		control := workflowVerdictDecoration.ReplaceAllString(plain, "")
		if workflowVerdictWithdrawn.MatchString(control) || workflowVerdictInlineWithdrawal.MatchString(control) {
			return true, false
		}
		if label := workflowVerdictLabelOnly.FindStringSubmatch(plain); label != nil {
			if (label[2] != "" && label[3] != "") || label[1] != label[2]+label[3] {
				return true, false
			}
			for i+1 < len(lines) && strings.TrimSpace(lines[i+1]) == "" {
				i++
			}
			if i+1 == len(lines) || workflowVerdictValueOf(strings.TrimSpace(lines[i+1])) != expected {
				return true, false
			}
			i++
			found = true
			continue
		}
		for _, sentence := range workflowVerdictSentences(line) {
			value, declaration := workflowVerdictLine(sentence)
			if !declaration {
				sentence = workflowVerdictBullet.ReplaceAllString(sentence, "")
				value, declaration = workflowVerdictLine(sentence)
			}
			control := workflowVerdictDecoration.ReplaceAllString(sentence, "")
			if workflowVerdictWithdrawn.MatchString(control) {
				return true, false
			}
			if !declaration && !workflowVerdictControl.MatchString(control) {
				continue
			}
			if value != expected {
				return true, false
			}
			found = true
		}
	}
	return found, true
}

// Split before an explicit declaration in a later sentence. Narrative
// punctuation alone doesn't delimit evidence such as a reviewed Git target.
func workflowVerdictSentences(line string) []string {
	var sentences []string
	start := 0
	for _, match := range workflowVerdictControl.FindAllStringIndex(line, -1) {
		if match[0] == 0 {
			continue
		}
		end := match[0] + 1
		sentences = append(sentences, strings.TrimSpace(line[start:end]))
		start = end
	}
	return append(sentences, strings.TrimSpace(line[start:]))
}

// WorkflowVerdictTargetAgrees rejects an explicit different reviewed commit
// even when other prose or the Controller link contains the expected commit.
func WorkflowVerdictTargetAgrees(publication, commit string) bool {
	for _, line := range strings.Split(publication, "\n") {
		for _, match := range workflowVerdictTarget.FindAllStringSubmatch(line, -1) {
			if !strings.HasPrefix(commit, strings.Trim(match[1], "`")) {
				return false
			}
		}
	}
	return true
}

func workflowVerdictLine(line string) (string, bool) {
	// Archived declarations may close emphasis immediately after the
	// verdict and then continue with an unformatted explanatory sentence.
	if match := workflowVerdictBold.FindStringSubmatch(line); match != nil {
		return workflowVerdictValueOf(match[1]), true
	}
	if match := workflowVerdictLabel.FindStringSubmatchIndex(line); match != nil {
		open, close, after := line[match[2]:match[3]], line[match[6]:match[7]], line[match[8]:match[9]]
		value := strings.TrimSpace(line[match[1]:])
		switch {
		case open == "" && close != "":
			return "", true
		case open == "":
			value = after + value
		case close == open:
			value = after + value
		case close == "" && after == open:
			// The label's emphasis includes the separator.
		case close == "" && after == "" && strings.HasSuffix(value, open):
			// The entire declaration shares one pair of delimiters.
			value = strings.TrimSpace(strings.TrimSuffix(value, open))
		default:
			return "", true
		}
		value = workflowUnwrapVerdict(value)
		context := workflowVerdictEnglishCommit.FindStringSubmatch(value)
		if context == nil {
			context = workflowVerdictWithContext.FindStringSubmatch(value)
		}
		if context != nil {
			if workflowVerdictContextToken.MatchString(context[2]) || workflowVerdictControl.MatchString(context[2]) {
				return "", true
			}
			value = context[1]
		}
		return workflowVerdictValueOf(value), true
	}
	for _, pattern := range []*regexp.Regexp{
		workflowVerdictReviewTitle, workflowVerdictKoreanNeedsChanges, workflowVerdictKorean,
		workflowVerdictKoreanCommit, workflowVerdictNativeCommit,
	} {
		if match := pattern.FindStringSubmatch(line); match != nil {
			return workflowVerdictValueOf(match[1]), true
		}
	}
	value := workflowVerdictValueOf(line)
	return value, value != ""
}

func workflowVerdictValueOf(line string) string {
	if match := workflowVerdictValueLine.FindStringSubmatch(workflowUnwrapVerdict(line)); match != nil {
		return match[1]
	}
	return ""
}

func workflowUnwrapVerdict(value string) string {
	if match := workflowVerdictDecoratedValue.FindStringSubmatch(value); match != nil && match[1] == match[3] {
		return match[2] + match[4]
	}
	// An emphasized value may be followed by an exact reviewed-commit
	// declaration or a contextual sentence. Unwrap only a full value token.
	for _, delim := range []string{"***", "___", "**", "__", "*", "_", "`"} {
		if rest, ok := strings.CutPrefix(value, delim); ok {
			word, tail, closed := strings.Cut(rest, delim)
			if closed && (word == "accepted" || word == "rejected" || word == "needs_changes") {
				return word + tail
			}
			break
		}
	}
	return value
}
