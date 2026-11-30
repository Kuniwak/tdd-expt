package main

import "testing"

func TestFiles_shouldKeepTheSensitivityAnalysisApartFromThePrimaryRows(t *testing.T) {
	// execute
	primary, sensitivity := tool{}, tool{precondition: true}

	// assert: the primary rows and errors stay as they are (DR-128)
	if primary.rowsName() != "testability.jsonl" || primary.errorName() != errorFile {
		t.Errorf("want the primary files, got %s, %s", primary.rowsName(), primary.errorName())
	}
	if sensitivity.rowsName() != "testability-precondition.jsonl" || sensitivity.errorName() != "testability-precondition-error.txt" {
		t.Errorf("want the sensitivity analysis's files, got %s, %s", sensitivity.rowsName(), sensitivity.errorName())
	}
}
