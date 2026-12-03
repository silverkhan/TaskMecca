package rolepolicy

import (
	"regexp"
	"strings"
)

const workflowVerdictValue = "(?:accepted|rejected|needs_changes)"
const workflowVerdictSHA = "[0-9a-f]{8,64}"
const workflowVerdictFormatted = "(?:" + workflowVerdictValue + "|\\*\\*" + workflowVerdictValue + "\\*\\*|`" + workflowVerdictValue + "`)"
const workflowVerdictCommitRef = "(?:`" + workflowVerdictSHA + "`|" + workflowVerdictSHA + ")"

var (
	workflowVerdictLabel              = regexp.MustCompile("(?i)^(?:(?:final |review )?verdict|(?:최종 )?검수 판정|(?:최종 )?검수 결과|(?:최종 )?판정|결과)\\s*[:：]")
	workflowVerdictValueLine          = regexp.MustCompile("^(" + workflowVerdictFormatted + ")(?:[.]|입니다[.]?)?$")
	workflowVerdictReviewTitle        = regexp.MustCompile("^#[#]{0,5} [A-Z]+-[0-9]+ (?:[[:alpha:] ]*(?:review|Review)|[가-힣 ]*검수) [—–] (.+)$")
	workflowVerdictKorean             = regexp.MustCompile("^(?:`" + workflowVerdictSHA + "` )?검수 (?:판정|결과)(?:은|는) (.+)$")
	workflowVerdictKoreanNeedsChanges = regexp.MustCompile(`^(?:독립 )?검수 결과는 수정 필요\((needs_changes)\)입니다[.]?$`)
	workflowVerdictKoreanCommit       = regexp.MustCompile("^검수 완료\\((" + workflowVerdictValue + ")\\)[.] 대상 커밋 `?" + workflowVerdictSHA + "`?[.]?$")
	workflowVerdictNativeCommit       = regexp.MustCompile("^\\*\\*(" + workflowVerdictValue + ") [—–] `" + workflowVerdictSHA + "`의 이전 P[0-9]+ 해소를 확인했습니다[.]\\*\\*$")
	workflowVerdictEnglishCommit      = regexp.MustCompile("^(" + workflowVerdictFormatted + ")(?:[.] (?:Reviewed commit|Exact reviewed product commit:) | for (?:exact|fixed product/source|reviewed) commit )" +
		workflowVerdictCommitRef + "(?: [(]parent " + workflowVerdictCommitRef + "[)])?(?:[.](?: (.*))?)?$")
	workflowVerdictContextToken = regexp.MustCompile(`\b` + workflowVerdictValue + `\b`)
	workflowVerdictBold         = regexp.MustCompile("^\\*\\*(?:(?i:(?:review |final )?verdict)(?: [—–])? |(?:[A-Z]+-[0-9]+ )?(?:독립 )?(?:검수 )?(?:판정|결과)(?:은|는) )(" +
		workflowVerdictFormatted + ")(?:입니다)?[.]?\\*\\*(?: .*)?$")
	workflowVerdictWithContext = regexp.MustCompile("^(" + workflowVerdictFormatted + ")[.] (.*)$")
	workflowVerdictControl     = regexp.MustCompile(`(?i)(?:^|[.!?;]\s+)(?:\*\*)?(?:(?:(?:final |review )?verdict|review (?:outcome|result)|(?:최종 )?검수 (?:판정|결과)|(?:최종 )?판정)\s*(?:[:：—–]|is\b|was\b|은|는)|(?:I |we )(?:withdraw|retract|revoke)\b|(?:the )?(?:previous |prior )?(?:verdict|acceptance|approval) (?:is |was )?(?:withdrawn|retracted|revoked|pending|superseded)\b|(?:판정|수용|승인)(?:을|를|은|는)? (?:철회|보류))`)
	workflowVerdictTarget      = regexp.MustCompile("(?i)(?:^|[.!?;]\\s+|\\bfor )(?:target|reviewed(?: product)?(?: source)? commit|exact reviewed product commit|exact commit|fixed product/source commit)[ :]+(`?" + workflowVerdictSHA + "`?)(?:\\b|`)")
	workflowVerdictBullet      = regexp.MustCompile(`^(?:#{1,6}|[-+*]|[0-9]+[.)])\s+`)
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
	for _, line := range strings.Split(publication, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, ReviewMarker) {
			continue
		}
		for _, sentence := range workflowVerdictSentences(line) {
			value, declaration := workflowVerdictLine(sentence)
			if !declaration {
				sentence = workflowVerdictBullet.ReplaceAllString(sentence, "")
				value, declaration = workflowVerdictLine(sentence)
			}
			if !declaration && !workflowVerdictControl.MatchString(sentence) {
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
	label := strings.TrimPrefix(line, "**")
	if prefix := workflowVerdictLabel.FindStringIndex(label); prefix != nil {
		value := label[prefix[1]:]
		if strings.HasPrefix(line, "**") {
			if strings.HasPrefix(value, "**") {
				value = strings.TrimPrefix(value, "**")
			} else if strings.HasSuffix(value, "**") {
				value = strings.TrimSuffix(value, "**")
			} else {
				return "", true
			}
		}
		value = strings.TrimSpace(value)
		match := workflowVerdictEnglishCommit.FindStringSubmatch(value)
		if match == nil {
			match = workflowVerdictWithContext.FindStringSubmatch(value)
		}
		if match != nil {
			if workflowVerdictContextToken.MatchString(match[2]) || workflowVerdictControl.MatchString(match[2]) {
				return "", true
			}
			value = match[1]
		}
		return workflowVerdictValueOf(value), true
	}
	for _, pattern := range []*regexp.Regexp{
		workflowVerdictReviewTitle, workflowVerdictBold, workflowVerdictKoreanNeedsChanges, workflowVerdictKorean,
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
	if match := workflowVerdictValueLine.FindStringSubmatch(line); match != nil {
		return strings.Trim(match[1], "*`")
	}
	return ""
}
