package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/silverkhan/TaskMecca/internal/orchestration"
)

const evidenceManifestLimit = 1 << 20

func runOrchestrationEvidenceCLI(args []string, out, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: task-mecca orchestration evidence page|manifest|compare")
		return 2
	}
	action := args[0]
	flags := flag.NewFlagSet("orchestration evidence "+action, flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", "", "directory containing only the explicitly selected sanitized evidence")
	sanitized := flags.Bool("sanitized", false, "attest that all selected input artifacts are sanitized")
	file := flags.String("file", "", "relative path to sanitized UTF-8 evidence")
	expectedHash := flags.String("sha256", "", "expected raw SHA-256 from an earlier page")
	offset := flags.Int64("offset", 0, "UTF-8 boundary measured in original bytes")
	limit := flags.Int("max-bytes", 4096, "maximum UTF-8 bytes returned")
	declaration := flags.String("declaration", "", "relative path to sanitized manifest declaration")
	first := flags.String("first", "", "relative path to retained first manifest")
	current := flags.String("current", "", "relative path to final manifest; current files will be rehashed")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if flags.NArg() != 0 || *root == "" || !*sanitized {
		fmt.Fprintln(stderr, "explicit --root and --sanitized required for selected evidence inputs")
		return 2
	}

	fail := func(err error) int {
		fmt.Fprintln(stderr, err)
		return 1
	}
	dir, err := orchestration.OpenEvidenceRoot(*root)
	if err != nil {
		return fail(err)
	}
	defer dir.Close()
	var result any
	switch action {
	case "page":
		input, err := dir.Open(*file)
		if err != nil {
			return fail(err)
		}
		defer input.Close()
		page, err := orchestration.ReadEvidencePage(input, *offset, *limit)
		if err != nil {
			return fail(err)
		}
		if *expectedHash != "" && *expectedHash != page.SHA256 {
			return fail(errors.New("original evidence changed since the expected SHA-256"))
		}
		result = page
	case "manifest":
		declared, err := readEvidenceManifest(dir, *declaration)
		if err != nil {
			return fail(err)
		}
		result, err = dir.BuildManifest(declared.Scope, declared.Files)
		if err != nil {
			return fail(err)
		}
	case "compare":
		retained, err := readEvidenceManifest(dir, *first)
		if err != nil {
			return fail(err)
		}
		final, err := readEvidenceManifest(dir, *current)
		if err != nil {
			return fail(err)
		}
		comparison, err := orchestration.CompareEvidenceManifests(retained, final)
		if err != nil {
			return fail(err)
		}
		if _, err := dir.BuildManifest(final.Scope, final.Files); err != nil {
			return fail(err)
		}
		result = comparison
	default:
		fmt.Fprintln(stderr, "usage: task-mecca orchestration evidence page|manifest|compare")
		return 2
	}
	if err := json.NewEncoder(out).Encode(result); err != nil {
		return fail(err)
	}
	return 0
}

func readEvidenceManifest(root *orchestration.EvidenceRoot, path string) (orchestration.EvidenceManifest, error) {
	var result orchestration.EvidenceManifest
	file, err := root.Open(path)
	if err != nil {
		return result, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, evidenceManifestLimit+1))
	if err != nil {
		return result, err
	}
	if len(raw) > evidenceManifestLimit {
		return result, errors.New("evidence manifest exceeds 1 MiB")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&result); err != nil {
		return result, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return result, errors.New("expected exactly one JSON manifest")
	}
	if result.Version != 1 {
		return result, errors.New("evidence manifest version 1 required")
	}
	return result, nil
}
