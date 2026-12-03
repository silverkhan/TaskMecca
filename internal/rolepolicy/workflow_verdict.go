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
	workflowVerdictLabel              = regexp.MustCompile("(?i)^(?:verdict|review verdict|검수 판정|검수 결과|판정|결과)\\s*[:：]")
	workflowVerdictValueLine          = regexp.MustCompile("^(" + workflowVerdictFormatted + ")(?:[.]|입니다[.]?)?$")
	workflowVerdictReviewTitle        = regexp.MustCompile("^#[#]{0,5} [A-Z]+-[0-9]+ (?:[[:alpha:] ]*(?:review|Review)|[가-힣 ]*검수) [—–] (.+)$")
	workflowVerdictKorean             = regexp.MustCompile("^(?:`" + workflowVerdictSHA + "` )?검수 (?:판정|결과)(?:은|는) (.+)$")
	workflowVerdictKoreanNeedsChanges = regexp.MustCompile(`^(?:독립 )?검수 결과는 수정 필요\((needs_changes)\)입니다[.]?$`)
	workflowVerdictKoreanCommit       = regexp.MustCompile("^검수 완료\\((" + workflowVerdictValue + ")\\)[.] 대상 커밋 `?" + workflowVerdictSHA + "`?[.]?$")
	workflowVerdictNativeCommit       = regexp.MustCompile("^\\*\\*(" + workflowVerdictValue + ") [—–] `" + workflowVerdictSHA + "`의 이전 P[0-9]+ 해소를 확인했습니다[.]\\*\\*$")
	workflowVerdictEnglishCommit      = regexp.MustCompile("^(" + workflowVerdictFormatted + ")(?:[.] (?:Reviewed commit|Exact reviewed product commit:) | for (?:exact|fixed product/source|reviewed) commit )" +
		workflowVerdictCommitRef + "(?: [(]parent " + workflowVerdictCommitRef + "[)])?(?:[.](?: (.*))?)?$")
	workflowVerdictContextToken = regexp.MustCompile(`\b` + workflowVerdictValue + `\b`)
)

// WorkflowVerdictMatches recognizes explicit verdict declarations in a report
// preamble or a native final answer. A verdict token in prose is not evidence.
func WorkflowVerdictMatches(preamble, expected string) bool {
	found := false
	for _, line := range strings.Split(preamble, "\n") {
		value, declaration := workflowVerdictLine(strings.TrimSpace(line))
		if !declaration {
			continue
		}
		if value == "" || value != expected {
			return false
		}
		found = true
	}
	return found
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
		if match := workflowVerdictEnglishCommit.FindStringSubmatch(value); match != nil {
			if workflowVerdictContextToken.MatchString(match[2]) {
				return "", true
			}
			value = match[1]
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
	if match := workflowVerdictValueLine.FindStringSubmatch(line); match != nil {
		return strings.Trim(match[1], "*`")
	}
	return ""
}
