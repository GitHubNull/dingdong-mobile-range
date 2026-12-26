package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// toolEntry binds one MCP tool definition to a bridge command name.
type toolEntry struct {
	ToolName    string
	CommandName string
	Category    string
	Definition  map[string]any
}

func sanitizeToolName(name string) string {
	return strings.ReplaceAll(strings.TrimSpace(name), "-", "_")
}

func inferType(value any) string {
	switch value.(type) {
	case bool:
		return "boolean"
	case float64, int, int64, json.Number:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	default:
		return "string"
	}
}

func fallbackSchema() map[string]any {
	return map[string]any{"type": "object", "additionalProperties": true}
}

// deriveInputSchema builds a permissive inputSchema from an argsExample JSON string.
func deriveInputSchema(argsExample string) map[string]any {
	trimmed := strings.TrimSpace(argsExample)
	if trimmed == "" {
		return fallbackSchema()
	}
	var example map[string]any
	if err := json.Unmarshal([]byte(trimmed), &example); err != nil {
		return fallbackSchema()
	}
	properties := map[string]any{}
	for key, value := range example {
		properties[key] = map[string]any{"type": inferType(value)}
	}
	return map[string]any{
		"type":                 "object",
		"properties":           properties,
		"required":             []string{},
		"additionalProperties": true,
	}
}

func buildTool(command map[string]any) *toolEntry {
	name, _ := command["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	summary, _ := command["summary"].(string)
	category, _ := command["category"].(string)
	example, _ := command["argsExample"].(string)
	localOnly, _ := command["localOnly"].(bool)
	var description strings.Builder
	if localOnly {
		description.WriteString("[仅本机回环可调] ")
	}
	description.WriteString(strings.TrimSpace(summary))
	if category = strings.TrimSpace(category); category != "" {
		description.WriteString(" [" + category + "]")
	}
	if trimmed := strings.TrimSpace(example); trimmed != "" {
		description.WriteString(" 参数示例: " + trimmed)
	}
	inputSchema := deriveInputSchema(example)
	if raw, ok := command["argsRequired"].([]any); ok && len(raw) > 0 {
		required := make([]string, 0, len(raw))
		for _, item := range raw {
			if name, ok := item.(string); ok {
				required = append(required, name)
			}
		}
		if len(required) > 0 {
			inputSchema["required"] = required
		}
	}
	toolName := sanitizeToolName(name)
	return &toolEntry{
		ToolName:    toolName,
		CommandName: name,
		Category:    strings.TrimSpace(category),
		Definition: map[string]any{
			"name":        toolName,
			"description": description.String(),
			"inputSchema": inputSchema,
		},
	}
}

// buildTools converts a /capabilities catalog into filtered, sorted tool entries.
func buildTools(catalog map[string]any, categories, exclude []string) []toolEntry {
	entries := make([]toolEntry, 0)
	commands, _ := catalog["commands"].([]any)
	for _, raw := range commands {
		command, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if entry := buildTool(command); entry != nil {
			entries = append(entries, *entry)
		}
	}
	if len(categories) > 0 {
		keep := make([]toolEntry, 0, len(entries))
		for _, entry := range entries {
			for _, category := range categories {
				if entry.Category == category {
					keep = append(keep, entry)
					break
				}
			}
		}
		entries = keep
	}
	if len(exclude) > 0 {
		keep := make([]toolEntry, 0, len(entries))
	outer:
		for _, entry := range entries {
			for _, name := range exclude {
				if entry.CommandName == name || entry.ToolName == name {
					continue outer
				}
			}
			keep = append(keep, entry)
		}
		entries = keep
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ToolName < entries[j].ToolName })
	return entries
}

func truncateText(text string, maxBytes int) string {
	if len(text) <= maxBytes {
		return text
	}
	end := maxBytes
	for end > 0 && (text[end]&0xC0) == 0x80 { // don't split a UTF-8 sequence
		end--
	}
	return fmt.Sprintf("%s\n[truncated, total=%d bytes]", text[:end], len(text))
}
