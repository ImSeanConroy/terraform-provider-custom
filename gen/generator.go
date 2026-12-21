// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"fmt"
	"go/format"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"

	"gopkg.in/yaml.v3"
)

const (
	definitionsPath = "./gen/definitions/"
)

type t struct {
	path   string
	prefix string
	suffix string
}

var templates = []t{
	{
		path:   "./gen/templates/model.go.tmpl",
		prefix: "./internal/provider/model_custom_",
		suffix: ".go",
	},
	{
		path:   "./gen/templates/data_source.go.tmpl",
		prefix: "./internal/provider/data_source_custom_",
		suffix: ".go",
	},
	{
		path:   "./gen/templates/data_source_test.go.tmpl",
		prefix: "./internal/provider/data_source_custom_",
		suffix: "_test.go",
	},
	{
		path:   "./gen/templates/resource.go.tmpl",
		prefix: "./internal/provider/resource_custom_",
		suffix: ".go",
	},
	{
		path:   "./gen/templates/resource_test.go.tmpl",
		prefix: "./internal/provider/resource_custom_",
		suffix: "_test.go",
	},
	{
		path:   "./gen/templates/data-source.tf.tmpl",
		prefix: "./examples/data-sources/custom_",
		suffix: "/data-source.tf",
	},
	{
		path:   "./gen/templates/resource.tf.tmpl",
		prefix: "./examples/resources/custom_",
		suffix: "/resource.tf",
	},
	{
		path:   "./gen/templates/import.sh.tmpl",
		prefix: "./examples/resources/custom_",
		suffix: "/import.sh",
	},
}

// YamlConfig is a single definition file. Keep in sync with gen/schema/schema.yaml.
type YamlConfig struct {
	Name              string                `yaml:"name"`
	RestEndpoint      string                `yaml:"rest_endpoint"`
	ResponseKey       string                `yaml:"response_key"`
	IdAttribute       string                `yaml:"id_attribute"`
	DsDescription     string                `yaml:"ds_description"`
	ResDescription    string                `yaml:"res_description"`
	Attributes        []YamlConfigAttribute `yaml:"attributes"`
	TestPrerequisites string                `yaml:"test_prerequisites"`
}

type YamlConfigAttribute struct {
	ModelName     string `yaml:"model_name"`
	TfName        string `yaml:"tf_name"`
	Type          string `yaml:"type"`
	Mandatory     bool   `yaml:"mandatory"`
	Computed      bool   `yaml:"computed"`
	Description   string `yaml:"description"`
	Example       string `yaml:"example"`
	TestReference string `yaml:"test_reference"`
}

// gjsonMethods maps each supported attribute type to the gjson method that reads it.
var gjsonMethods = map[string]string{
	"String": "String",
	"Int64":  "Int",
	"Bool":   "Bool",
}

// toSnakeCase converts "Task Group" to "task_group".
func toSnakeCase(str string) string {
	return strings.ToLower(strings.ReplaceAll(str, " ", "_"))
}

// toPascalCase converts "Task Group" or "task_group" to "TaskGroup".
func toPascalCase(str string) string {
	words := strings.Split(toSnakeCase(str), "_")
	for i, word := range words {
		if word != "" {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	return strings.Join(words, "")
}

// toCamelCase converts "Task Group" or "task_group" to "taskGroup".
func toCamelCase(str string) string {
	pascal := toPascalCase(str)
	if pascal == "" {
		return ""
	}
	return strings.ToLower(pascal[:1]) + pascal[1:]
}

// testLiteral returns the example value, changed if it is for the update step.
func testLiteral(attr YamlConfigAttribute, update bool) string {
	if update {
		switch attr.Type {
		case "String":
			return attr.Example + " updated"
		case "Bool":
			return strconv.FormatBool(attr.Example != "true")
		}
	}
	return attr.Example
}

// testValue returns the HCL expression for an attribute in an acceptance test.
func testValue(attr YamlConfigAttribute, update bool) string {
	if ref := attr.TestReference; ref != "" {
		return ref
	}
	if attr.Type == "String" {
		return strconv.Quote(testLiteral(attr, update))
	}
	return testLiteral(attr, update)
}

// testCheck returns the Go check matching the value returned by testValue.
func testCheck(address string, attr YamlConfigAttribute, update bool) string {
	if ref := attr.TestReference; ref != "" {
		i := strings.LastIndex(ref, ".")
		return fmt.Sprintf("resource.TestCheckResourceAttrPair(%q, %q, %q, %q)", address, attr.TfName, ref[:i], ref[i+1:])
	}
	return fmt.Sprintf("resource.TestCheckResourceAttr(%q, %q, %q)", address, attr.TfName, testLiteral(attr, update))
}

// hasRemovable reports whether any attribute becomes null when removed from the configuration.
func hasRemovable(attrs []YamlConfigAttribute) bool {
	for _, attr := range attrs {
		if !attr.Mandatory && !attr.Computed {
			return true
		}
	}
	return false
}

var functions = template.FuncMap{
	"hasRemovable": hasRemovable,
	"snakeCase":    toSnakeCase,
	"camelCase":    toCamelCase,
	"pascalCase":   toPascalCase,
	"lower":        strings.ToLower,
	"testValue":    testValue,
	"testCheck":    testCheck,
	"gjsonMethod":  func(attrType string) string { return gjsonMethods[attrType] },
}

// loadConfig reads a definition file, applies defaults and validates it.
func loadConfig(file string) (YamlConfig, error) {
	config := YamlConfig{IdAttribute: "id"}

	content, err := os.ReadFile(file)
	if err != nil {
		return config, err
	}

	// Reject unknown fields so that typos are not silently ignored.
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err := decoder.Decode(&config); err != nil {
		return config, err
	}

	if config.Name == "" || config.RestEndpoint == "" {
		return config, fmt.Errorf("name and rest_endpoint are required")
	}

	for i := range config.Attributes {
		attr := &config.Attributes[i]
		if attr.ModelName == "" {
			return config, fmt.Errorf("attribute %d: model_name is required", i)
		}
		if attr.TfName == "" {
			attr.TfName = toSnakeCase(attr.ModelName)
		}
		if attr.TfName == "id" {
			return config, fmt.Errorf("attribute %q: id is always generated and must not be listed", attr.ModelName)
		}
		if _, ok := gjsonMethods[attr.Type]; !ok {
			return config, fmt.Errorf("attribute %q: unsupported type %q", attr.ModelName, attr.Type)
		}
		if ref := attr.TestReference; ref != "" && strings.Count(ref, ".") < 2 {
			return config, fmt.Errorf("attribute %q: invalid test_reference %q", attr.ModelName, ref)
		}
	}

	return config, nil
}

// render executes a template and writes the result, formatting Go files.
func render(tmplInfo t, config YamlConfig) error {
	tmpl, err := template.New(filepath.Base(tmplInfo.path)).Funcs(functions).ParseFiles(tmplInfo.path)
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, config); err != nil {
		return err
	}

	output := buf.Bytes()
	outputFile := tmplInfo.prefix + toSnakeCase(config.Name) + tmplInfo.suffix
	if filepath.Ext(outputFile) == ".go" {
		if output, err = format.Source(output); err != nil {
			return fmt.Errorf("formatting %s: %w", outputFile, err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(outputFile), 0755); err != nil {
		return err
	}
	return os.WriteFile(outputFile, output, 0644)
}

func main() {
	files, err := filepath.Glob(filepath.Join(definitionsPath, "*.yaml"))
	if err != nil {
		log.Fatalf("Error listing definitions: %v", err)
	}

	for _, file := range files {
		config, err := loadConfig(file)
		if err != nil {
			log.Fatalf("Error loading definition %s: %v", file, err)
		}

		for _, tmplInfo := range templates {
			if err := render(tmplInfo, config); err != nil {
				log.Fatalf("Error rendering template %s for %s: %v", tmplInfo.path, file, err)
			}
		}

		fmt.Printf("Generated %s from %s\n", config.Name, file)
	}
}
