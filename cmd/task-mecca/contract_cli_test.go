package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeContractFixture(t *testing.T, value string)string{
	t.Helper()
	path:=filepath.Join(t.TempDir(),"manifest.json")
	if err:=os.WriteFile(path,[]byte(value),0600);err!=nil{t.Fatal(err)}
	return path
}

func runContractTest(t *testing.T,action,body string)(contractResult,int,string){
	t.Helper()
	path:=writeContractFixture(t,body)
	var out,errs bytes.Buffer
	code:=runContractCLI([]string{action,"--input",path,"--json"},&out,&errs)
	var result contractResult
	if err:=json.Unmarshal(out.Bytes(),&result);err!=nil{t.Fatalf("parse output: %v; stderr=%s; stdout=%s",err,errs.String(),out.String())}
	return result,code,errs.String()
}

func TestContractPreviewPreservesSourceAndCanonicalHeadings(t *testing.T){
	manifest:=`{"schema_version":1,"tasks":[{"key":"Linear:AID-1","title":"원천 보존 검증","kind":"defined","goal":"대상 파일을 검사한다","acceptance_criteria":["파일을 유지한다","변경 이력을 기록한다"],"requirements":"원문을 보존한다","source_label":"AID-1","source_url":"https://linear.app/aiden7/issue/AID-1","source_text":"원문 첫줄\n### 목표\n## 작업 정의\n- [ ] 검토\n\n마지막 줄","tags":["area:backend"]}]}`
	result,code,stderr:=runContractTest(t,"preview",manifest)
	if code!=0||!result.OK||result.Written||len(result.Documents)!=1{t.Fatalf("code=%d result=%+v stderr=%s",code,result,stderr)}
	doc:=result.Documents[0]
	for _,piece:=range []string{"## 요건 정의서","### 목표","### 수용 기준","- [ ] 파일을 유지한다","- [ ] 변경 이력을 기록한다","[AID-1](<https://linear.app/aiden7/issue/AID-1>)","## 원천 전문 (변경 금지)","> ### 목표","> ## 작업 정의","> - [ ] 검토","> ","> 마지막 줄"}{
		if !strings.Contains(doc.Markdown,piece){t.Errorf("missing %q in %s",piece,doc.Markdown)}
	}
	if len(doc.SourceSHA256)!=64{t.Errorf("invalid source hash %q",doc.SourceSHA256)}
	// Reconstruct source byte-for-byte by dropping the block-quote prefix.
	source:=strings.Split(strings.TrimSpace(strings.Split(doc.Markdown,"## 원천 전문 (변경 금지)\n\n")[1]),"\n\n")[0]
	_ = source // full source correctness is checked below without Markdown re-parsing.
	if !strings.Contains(doc.Markdown,"> 원문 첫줄\n> ### 목표\n> ## 작업 정의\n> - [ ] 검토\n> \n> 마지막 줄"){t.Fatal("source was changed")}
}

func TestContractValidationRejectsBadInputBeforeWrites(t *testing.T){
	manifest:=`{"schema_version":1,"tasks":[{"key":"A","title":"One","kind":"simple","goal":"### 수용 기준\n재정의","acceptance_criteria":["test"],"depends_on":["B"],"source_url":"file:///etc/passwd"},{"key":"B","title":"Two","kind":"simple","goal":"test","acceptance_criteria":[],"depends_on":["A"]},{"key":"A","title":"Third","kind":"simple","goal":"test","acceptance_criteria":["pass"]}]}`
	result,code,_:=runContractTest(t,"validate",manifest)
	if code!=2||result.OK||result.Written||len(result.Findings)<4{t.Fatalf("unexpected result: %+v exit=%d",result,code)}
	seen:=map[string]bool{}
	for _,finding:=range result.Findings{seen[finding.Code]=true}
	for _,code:=range []string{"REQUIRED_FIELD","HEADING_COLLISION","INVALID_SOURCE_URL","DUPLICATE_KEY","DEPENDENCY_CYCLE"}{
		if !seen[code]{t.Errorf("missing expected finding %s",code)}
	}
}

func TestContractValidationSimpleAndNoMutation(t *testing.T){
	dir:=t.TempDir()
	path:=filepath.Join(dir,"input.json")
	raw:=`{"schema_version":1,"tasks":[{"key":"user:42","title":"단순 작업","kind":"simple","goal":"텍스트 확인","acceptance_criteria":["확인"]}]}`
	if err:=os.WriteFile(path,[]byte(raw),0600);err!=nil{t.Fatal(err)}
	var out,errs bytes.Buffer
	exit:=runContractCLI([]string{"validate","--input",path,"--json"},&out,&errs)
	var result contractResult
	if err:=json.Unmarshal(out.Bytes(),&result);err!=nil{t.Fatal(err)}
	if exit!=0||!result.OK||result.Written||len(result.Documents)!=0{t.Fatalf("unexpected result %+v exit=%d stderr=%s",result,exit,errs.String())}
	entries,err:=os.ReadDir(dir)
	if err!=nil{t.Fatal(err)}
	if len(entries)!=1||entries[0].Name()!="input.json"{t.Fatalf("read-only command created files: %+v",entries)}
	got,err:=os.ReadFile(path)
	if err!=nil||string(got)!=raw{t.Fatal("input was changed")}
}

func TestContractUnknownFieldsAndTrailingJSONRejected(t *testing.T){
	for _,manifest:=range []string{
		`{"schema_version":1,"tasks":[],"surprise":true}`,
		`{"schema_version":1,"tasks":[]} {"schema_version":1}`,
	}{
		result,code,_:=runContractTest(t,"validate",manifest)
		if code==0||result.OK||result.Written||len(result.Findings)==0{t.Fatalf("expected failure %+v",result)}
	}
}

func TestContractHelp(t *testing.T){
	var out,stderr bytes.Buffer
	if exit:=runContractCLI([]string{"help"},&out,&stderr);exit!=0{t.Fatalf("exit=%d",exit)}
	if !strings.Contains(out.String(),"validate")||!strings.Contains(out.String(),"preview"){t.Fatal("missing discoverable usage")}
}

func TestContractDetectsLossInRenderedFields(t *testing.T) {
	for _, kind := range []string{"simple", "defined"} {
		t.Run(kind, func(t *testing.T) {
			task := contractTask{
				Title: "등록 — 검증", Kind: kind, Goal: "목표\n\n- 두 번째 줄",
				AcceptanceCriteria: []string{"첫 번째", "두 번째 **강조**"},
				Constraints:        "원본 보존\n> 인용\n- 제약",
				SourceText:         "## 제목\r\n> 인용\n- 목록\n\n끝\n",
			}
			markdown := renderContract(task)
			if err := verifyRenderedContract(task, markdown); err != nil {
				t.Fatalf("valid rendering: %v", err)
			}
			for _, change := range []struct{ name, old, replacement string }{
				{"constraints", "### 제약 및 보존 조건\n\n" + task.Constraints + "\n\n", ""},
				{"constraints", task.Constraints, "다른 제약"},
				{"goal", task.Goal, "다른 목표"},
				{"acceptance_criteria", "- [ ] 첫 번째\n", ""},
				{"source_text", "> > 인용", "> 인용"},
				{"source_text", "> ## 제목\r\n", "> ## 제목\n"},
				{"source_text", contractSourceDigest(task.SourceText), strings.Repeat("a", 64)},
			} {
				broken := strings.Replace(markdown, change.old, change.replacement, 1)
				if err := verifyRenderedContract(task, broken); err == nil || !strings.Contains(err.Error(), change.name) {
					t.Errorf("expected %s failure, got %v", change.name, err)
				}
			}
		})
	}
}

func TestContractPreservesVerifiedLegacyRegistrationEvidence(t *testing.T) {
	task := contractTask{
		Key: "fixture:old", Title: "과거 계약", Kind: "simple", Goal: "목표",
		AcceptanceCriteria: []string{"기존 판단"}, Constraints: "예전 렌더러에서 누락",
	}
	legacy := renderLegacyRegisteredContract(task, "B-1", nil)
	item := batchTask{Key: task.Key, ID: "B-1", ContentSHA256: hashBatchBytes([]byte(legacy))}
	manifest := contractManifest{Tasks: []contractTask{task}}
	if current := renderRegisteredContract(task, item.ID, nil); current == legacy ||
		strings.Contains(legacy, task.Constraints) {
		t.Fatal("fixture must represent the historical omission")
	}
	if got := originalBatchDocument(&manifest, item, 0); string(got) != legacy {
		t.Fatal("the original applied bytes must still be identifiable")
	}
	item.ContentSHA256 = contractSourceDigest("different original")
	if got := originalBatchDocument(&manifest, item, 0); got != nil {
		t.Fatal("unverified historical bytes must not be accepted")
	}
}

func TestContractRejectsInvalidUTF8(t *testing.T) {
	result, code, _ := runContractTest(t, "preview", "{\"schema_version\":1,\"tasks\":[{\"source_text\":\"\xff\"}]}")
	if code != 2 || result.OK || len(result.Findings) != 1 ||
		result.Findings[0].Code != "INPUT_ERROR" || !strings.Contains(result.Findings[0].Message, "UTF-8") {
		t.Fatalf("invalid bytes should fail before JSON replacement: code=%d result=%+v", code, result)
	}
}

func TestContractMarkdownHeadingBoundary(t *testing.T) {
	for _, heading := range []string{"### 사용자가 쓴 제목", "### 수용 기준", "## 실행 정보", "#### 포함"} {
		t.Run(heading, func(t *testing.T) {
			task := contractTask{
				Key: "fixture:heading", Kind: "simple", Title: "제목 경계", Goal: "목표",
				AcceptanceCriteria: []string{"경계 보존"},
				Constraints:        "첫 줄\n\n" + heading + "\n\n- 목록",
			}
			preview := func() (contractResult, int) {
				t.Helper()
				raw, err := json.Marshal(contractManifest{SchemaVersion: 1, Tasks: []contractTask{task}})
				if err != nil {
					t.Fatal(err)
				}
				result, code, _ := runContractTest(t, "preview", string(raw))
				return result, code
			}
			result, code := preview()
			if code != 2 || len(result.Findings) != 1 ||
				result.Findings[0].Code != "HEADING_COLLISION" || result.Findings[0].Path != "tasks[0].constraints" {
				t.Fatalf("expected field-specific heading rejection: code=%d result=%+v", code, result)
			}

			task.SourceText = task.Constraints + "\n> 기존 인용\n"
			task.Constraints = "첫 줄\n\n- 목록\n> 자체 인용 🎯"
			result, code = preview()
			if code != 0 || len(result.Documents) != 1 {
				t.Fatalf("supported Markdown was rejected: code=%d result=%+v", code, result)
			}
			doc := result.Documents[0]
			if doc.SourceSHA256 != contractSourceDigest(task.SourceText) ||
				!strings.Contains(doc.Markdown, "\n> "+heading+"\n") ||
				!strings.Contains(doc.Markdown, "\n### 제약 및 보존 조건\n\n"+task.Constraints+"\n\n") {
				t.Fatal("quoted source heading or multiline constraints changed")
			}
		})
	}
}
