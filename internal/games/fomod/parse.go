// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package fomod

import (
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"strings"
	"unicode/utf16"
)

type xmlConfig struct {
	ModuleName           string                 `xml:"moduleName"`
	ModuleImage          xmlImage               `xml:"moduleImage"`
	RequiredInstallFiles xmlRequiredFiles       `xml:"requiredInstallFiles"`
	InstallSteps         xmlInstallSteps        `xml:"installSteps"`
	Conditional          xmlConditionalInstalls `xml:"conditionalFileInstalls"`
}

type xmlImage struct {
	Path string `xml:"path,attr"`
}

type xmlRequiredFiles struct {
	Files xmlFiles `xml:"files"`
}

type xmlFiles struct {
	Files   []xmlFile   `xml:"file"`
	Folders []xmlFolder `xml:"folder"`
}

type xmlFolder struct {
	Source      string `xml:"source,attr"`
	Destination string `xml:"destination,attr"`
}

type xmlFile struct {
	Source      string `xml:"source,attr"`
	Destination string `xml:"destination,attr"`
	Priority    int    `xml:"priority,attr"`
}

type xmlInstallSteps struct {
	Steps []xmlStep `xml:"installStep"`
}

type xmlStep struct {
	Name   string    `xml:"name,attr"`
	Groups xmlGroups `xml:"optionalFileGroups"`
}

type xmlGroups struct {
	Groups []xmlGroup `xml:"group"`
}

type xmlGroup struct {
	Name    string     `xml:"name,attr"`
	Type    string     `xml:"type,attr"`
	Plugins xmlPlugins `xml:"plugins"`
}

type xmlPlugins struct {
	Plugins []xmlPlugin `xml:"plugin"`
}

type xmlPlugin struct {
	Name        string            `xml:"name,attr"`
	Description string            `xml:"description"`
	Image       xmlImage          `xml:"image"`
	Files       xmlFiles          `xml:"files"`
	Type        xmlTypeDescriptor `xml:"typeDescriptor"`
	Condition   xmlConditionFlags `xml:"conditionFlags"`
}

type xmlTypeDescriptor struct {
	DefaultType string  `xml:"defaultType,attr"`
	Type        xmlType `xml:"type"`
}

type xmlType struct {
	Name        string `xml:"name,attr"`
	DefaultType string `xml:"defaultType,attr"`
}

type xmlConditionFlags struct {
	Flags []xmlFlag `xml:"flag"`
}

type xmlFlag struct {
	Name  string `xml:"name,attr"`
	Value string `xml:",chardata"`
}

type xmlConditionalInstalls struct {
	Patterns []xmlPattern `xml:"patterns>pattern"`
}

type xmlPattern struct {
	Dependencies xmlDependencies `xml:"dependencies"`
	Files        xmlFiles        `xml:"files"`
}

type xmlDependencies struct {
	Operator string              `xml:"operator,attr"`
	Flags    []xmlFlagDependency `xml:"flagDependency"`
	Files    []xmlFileDependency `xml:"fileDependency"`
}

type xmlFlagDependency struct {
	Flag  string `xml:"flag,attr"`
	Value string `xml:"value,attr"`
}

type xmlFileDependency struct {
	File  string `xml:"file,attr"`
	State string `xml:"state,attr"`
}

// Parse decodes and validates a ModuleConfig.xml document. FOMOD Creation Tool
// emits UTF-16LE with a BOM; modern hand-written configs are UTF-8.
func Parse(data []byte) (*Config, error) {
	data, err := decodeXML(data)
	if err != nil {
		return nil, err
	}
	var x xmlConfig
	if err := xml.Unmarshal(data, &x); err != nil {
		return nil, fmt.Errorf("fomod: parse ModuleConfig.xml: %w", err)
	}
	if strings.TrimSpace(x.ModuleName) == "" {
		return nil, fmt.Errorf("fomod: missing moduleName")
	}
	if len(x.InstallSteps.Steps) == 0 {
		return nil, errNoSteps
	}
	cfg := &Config{
		ModuleName:    strings.TrimSpace(x.ModuleName),
		ModuleImage:   strings.TrimSpace(x.ModuleImage.Path),
		RequiredFiles: convertFiles(x.RequiredInstallFiles.Files),
	}
	for si, xs := range x.InstallSteps.Steps {
		if strings.TrimSpace(xs.Name) == "" {
			return nil, fmt.Errorf("fomod: step %d has no name", si+1)
		}
		step := Step{Name: strings.TrimSpace(xs.Name)}
		if len(xs.Groups.Groups) == 0 {
			return nil, fmt.Errorf("fomod: step %q has no groups", step.Name)
		}
		for gi, xg := range xs.Groups.Groups {
			// Empty group names occur in the wild (the DependencyOnFiles
			// fixture has a name="" group); give the wizard a stable label.
			name := strings.TrimSpace(xg.Name)
			if name == "" {
				name = fmt.Sprintf("Group %d", gi+1)
			}
			group := Group{
				Name: name,
				Type: parseGroupType(xg.Type),
			}
			if len(xg.Plugins.Plugins) == 0 {
				return nil, fmt.Errorf("fomod: step %q group %q has no options", step.Name, group.Name)
			}
			for oi, xp := range xg.Plugins.Plugins {
				if strings.TrimSpace(xp.Name) == "" {
					return nil, fmt.Errorf("fomod: step %q group %q option %d has no name", step.Name, group.Name, oi+1)
				}
				group.Options = append(group.Options, Option{
					Name:        strings.TrimSpace(xp.Name),
					Description: strings.TrimSpace(xp.Description),
					Image:       strings.TrimSpace(xp.Image.Path),
					Type:        parseOptionType(xp.Type),
					Files:       convertFiles(xp.Files),
					Flags:       convertFlags(xp.Condition.Flags),
				})
			}
			step.Groups = append(step.Groups, group)
		}
		cfg.Steps = append(cfg.Steps, step)
	}
	for _, xp := range x.Conditional.Patterns {
		ci := ConditionalInstall{
			Operator: xp.Dependencies.Operator,
			Files:    convertFiles(xp.Files),
		}
		for _, f := range xp.Dependencies.Flags {
			ci.Dependencies = append(ci.Dependencies, Dependency{Kind: "flag", Flag: f.Flag, Value: f.Value})
		}
		for _, f := range xp.Dependencies.Files {
			ci.Dependencies = append(ci.Dependencies, Dependency{Kind: "file", File: f.File, State: f.State})
		}
		cfg.ConditionalInstalls = append(cfg.ConditionalInstalls, ci)
	}
	return cfg, nil
}

func decodeXML(data []byte) ([]byte, error) {
	switch {
	case len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE:
		return decodeUTF16(data[2:], binary.LittleEndian)
	case len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF:
		return decodeUTF16(data[2:], binary.BigEndian)
	case len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF:
		return data[3:], nil
	default:
		return data, nil
	}
}

func decodeUTF16(data []byte, order binary.ByteOrder) ([]byte, error) {
	if len(data)%2 != 0 {
		return nil, fmt.Errorf("fomod: malformed UTF-16 ModuleConfig.xml")
	}
	u := make([]uint16, len(data)/2)
	for i := range u {
		u[i] = order.Uint16(data[i*2:])
	}
	return []byte(string(utf16.Decode(u))), nil
}

func convertFiles(x xmlFiles) []InstallFile {
	out := make([]InstallFile, 0, len(x.Files)+len(x.Folders))
	for _, f := range x.Files {
		out = append(out, InstallFile{
			Source:      strings.TrimSpace(f.Source),
			Destination: strings.TrimSpace(f.Destination),
		})
	}
	for _, f := range x.Folders {
		out = append(out, InstallFile{
			Source:      strings.TrimSpace(f.Source),
			Destination: strings.TrimSpace(f.Destination),
			IsFolder:    true,
		})
	}
	return out
}

func convertFlags(xs []xmlFlag) []Flag {
	out := make([]Flag, 0, len(xs))
	for _, f := range xs {
		out = append(out, Flag{Name: strings.TrimSpace(f.Name), Value: strings.TrimSpace(f.Value)})
	}
	return out
}

func parseGroupType(s string) GroupType {
	switch GroupType(s) {
	case SelectAll, SelectExactlyOne, SelectAtLeastOne, SelectAtMostOne:
		return GroupType(s)
	default:
		return SelectAny
	}
}

func parseOptionType(x xmlTypeDescriptor) OptionType {
	name := x.Type.Name
	if name == "" {
		name = x.Type.DefaultType
	}
	if name == "" {
		name = x.DefaultType
	}
	switch OptionType(name) {
	case TypeRequired, TypeRecommended, TypePreSelected, TypeNotUsable:
		return OptionType(name)
	default:
		return TypeOptional
	}
}
