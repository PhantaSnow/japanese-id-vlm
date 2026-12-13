package service

import (
	_ "embed"
	"encoding/json"
)

//go:embed document_types.json
var documentTypesJSON []byte

type documentDefinition struct {
	Title     string `json:"title"`
	Screening struct {
		FrontCues     []string `json:"front_cues"`
		BackCues      []string `json:"back_cues"`
		ExclusionCues []string `json:"exclusion_cues"`
	} `json:"screening"`
}

var documentTypes = func() map[string]documentDefinition {
	var definitions map[string]documentDefinition
	if err := json.Unmarshal(documentTypesJSON, &definitions); err != nil {
		panic("invalid embedded document definitions: " + err.Error())
	}
	for _, kind := range []string{myNumberCard, residenceCard, studentID, driversLicense} {
		d := definitions[kind]
		if d.Title == "" || len(d.Screening.FrontCues) == 0 || len(d.Screening.BackCues) == 0 ||
			len(d.Screening.ExclusionCues) == 0 {
			panic("incomplete embedded document definition: " + kind)
		}
	}
	return definitions
}()
