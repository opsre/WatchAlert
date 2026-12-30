package services

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"watchAlert/internal/models"
)

const (
	webhookMappingConfigMaxBytes = 64 * 1024
	webhookMappingPathMaxLength  = 256
	webhookMappingMaxPathDepth   = 16
	webhookJSONMaxDepth          = 32
	webhookMappingMaxValueMaps   = 50
)

type webhookMappingResult struct {
	alert normalizedWebhookAlert
	err   error
}

func validateWebhookMappingConfig(config models.WebhookMappingConfig) error {
	encoded, err := json.Marshal(config)
	if err != nil {
		return fmt.Errorf("映射配置序列化失败: %v", err)
	}
	if len(encoded) == 0 || len(encoded) > webhookMappingConfigMaxBytes {
		return fmt.Errorf("映射配置大小不能超过 %d 字节", webhookMappingConfigMaxBytes)
	}
	if err := validateWebhookMappingPath(config.AlertListPath, false); err != nil {
		return fmt.Errorf("alertListPath 配置错误: %v", err)
	}
	if config.FieldMappings.Name == "" && config.NameFallback != models.WebhookNameFallbackIntegration {
		return fmt.Errorf("必须配置告警名称路径或 webhook 名称回退")
	}
	if config.NameFallback != "" && config.NameFallback != models.WebhookNameFallbackIntegration {
		return fmt.Errorf("nameFallback 仅支持 webhook")
	}
	if config.FieldMappings.Status == "" {
		return fmt.Errorf("必须配置告警状态路径")
	}
	if config.FieldMappings.Fingerprint == "" && len(config.FingerprintFields) == 0 {
		return fmt.Errorf("必须配置 fingerprint 路径或 fingerprintFields")
	}
	if config.FieldMappings.Fingerprint != "" && len(config.FingerprintFields) > 0 {
		return fmt.Errorf("fingerprint 路径和 fingerprintFields 不能同时配置")
	}

	paths := []struct {
		name  string
		value string
	}{
		{"name", config.FieldMappings.Name},
		{"status", config.FieldMappings.Status},
		{"fingerprint", config.FieldMappings.Fingerprint},
		{"severity", config.FieldMappings.Severity},
		{"labels", config.FieldMappings.Labels},
		{"annotations", config.FieldMappings.Annotations},
		{"startsAt", config.FieldMappings.StartsAt},
		{"endsAt", config.FieldMappings.EndsAt},
	}
	for _, item := range paths {
		if err := validateWebhookMappingPath(item.value, item.value != ""); err != nil {
			return fmt.Errorf("字段 %s 路径错误: %v", item.name, err)
		}
	}
	if len(config.RequiredValues) > 16 {
		return fmt.Errorf("requiredValues 不能超过 16 项")
	}
	for path := range config.RequiredValues {
		if err := validateWebhookMappingPath(path, true); err != nil {
			return fmt.Errorf("requiredValues 路径错误: %v", err)
		}
	}
	if len(config.FingerprintFields) > 16 {
		return fmt.Errorf("fingerprintFields 不能超过 16 项")
	}
	for _, path := range config.FingerprintFields {
		if err := validateWebhookMappingPath(path, true); err != nil {
			return fmt.Errorf("fingerprintFields 路径错误: %v", err)
		}
		if path == config.FieldMappings.Status || path == config.FieldMappings.StartsAt ||
			path == config.FieldMappings.EndsAt || path == config.FieldMappings.Annotations {
			return fmt.Errorf("fingerprintFields 不能包含状态、时间或通知内容字段: %s", path)
		}
	}
	if err := validateWebhookMappingValues(config.StatusMapping, true); err != nil {
		return fmt.Errorf("statusMapping 配置错误: %v", err)
	}
	if err := validateWebhookMappingValues(config.SeverityMapping, false); err != nil {
		return fmt.Errorf("severityMapping 配置错误: %v", err)
	}
	var hasFiring, hasResolved bool
	for _, value := range config.StatusMapping {
		switch normalizeWebhookTargetStatus(value) {
		case "firing":
			hasFiring = true
		case "resolved":
			hasResolved = true
		}
	}
	if !hasFiring || !hasResolved {
		return fmt.Errorf("statusMapping 必须同时包含 alerting（告警中）和 recovered（已恢复）目标状态")
	}
	if len(config.TimeFormats) == 0 || len(config.TimeFormats) > 3 {
		return fmt.Errorf("timeFormats 必须配置 1～3 种时间格式")
	}
	seenFormats := make(map[string]struct{}, len(config.TimeFormats))
	for _, format := range config.TimeFormats {
		switch format {
		case models.WebhookTimeFormatRFC3339, models.WebhookTimeFormatUnix, models.WebhookTimeFormatUnixMilli:
		default:
			return fmt.Errorf("不支持的时间格式: %s", format)
		}
		if _, exists := seenFormats[format]; exists {
			return fmt.Errorf("时间格式不能重复: %s", format)
		}
		seenFormats[format] = struct{}{}
	}
	_, hasUnix := seenFormats[models.WebhookTimeFormatUnix]
	_, hasUnixMilli := seenFormats[models.WebhookTimeFormatUnixMilli]
	if hasUnix && hasUnixMilli {
		return fmt.Errorf("unix 和 unixMilli 不能同时配置，避免数字时间单位歧义")
	}
	if err := validateWebhookExtraMappings(config.LabelMappings, 50); err != nil {
		return fmt.Errorf("labelMappings 配置错误: %v", err)
	}
	if err := validateWebhookExtraMappings(config.AnnotationMappings, 20); err != nil {
		return fmt.Errorf("annotationMappings 配置错误: %v", err)
	}
	return nil
}

func validateWebhookMappingPath(path string, required bool) error {
	if path != strings.TrimSpace(path) {
		return fmt.Errorf("路径不能包含首尾空格")
	}
	path = strings.TrimSpace(path)
	if path == "" {
		if required {
			return fmt.Errorf("路径不能为空")
		}
		return nil
	}
	if len(path) > webhookMappingPathMaxLength {
		return fmt.Errorf("路径长度不能超过 %d", webhookMappingPathMaxLength)
	}
	parts := strings.Split(path, ".")
	if len(parts) > webhookMappingMaxPathDepth {
		return fmt.Errorf("路径嵌套不能超过 %d 层", webhookMappingMaxPathDepth)
	}
	for _, part := range parts {
		if part == "" {
			return fmt.Errorf("路径不能包含空字段")
		}
	}
	return nil
}

func validateWebhookMappingValues(values map[string]string, status bool) error {
	if len(values) == 0 && !status {
		return nil
	}
	if len(values) == 0 || len(values) > webhookMappingMaxValueMaps {
		return fmt.Errorf("映射数量必须为 1～%d", webhookMappingMaxValueMaps)
	}
	seen := make(map[string]struct{}, len(values))
	for source, target := range values {
		key := strings.ToLower(strings.TrimSpace(source))
		if key == "" || len(key) > 128 {
			return fmt.Errorf("来源值长度必须为 1～128 个字符")
		}
		if _, exists := seen[key]; exists {
			return fmt.Errorf("来源值忽略大小写后不能重复: %s", source)
		}
		seen[key] = struct{}{}
		target = strings.TrimSpace(target)
		if status {
			switch target {
			case "alerting", "recovered", "firing", "resolved":
			default:
				return fmt.Errorf("目标状态仅支持 alerting（告警中）或 recovered（已恢复）")
			}
			continue
		}
		switch strings.ToUpper(target) {
		case "P0", "P1", "P2":
		default:
			return fmt.Errorf("目标等级仅支持 P0、P1 或 P2")
		}
	}
	return nil
}

func validateWebhookExtraMappings(values map[string]string, maxEntries int) error {
	if len(values) > maxEntries {
		return fmt.Errorf("映射数量不能超过 %d", maxEntries)
	}
	for target, path := range values {
		if strings.TrimSpace(target) == "" || len(target) > 128 || target != strings.TrimSpace(target) {
			return fmt.Errorf("目标字段名长度必须为 1～128 个字符且不能包含首尾空格")
		}
		if err := validateWebhookMappingPath(path, true); err != nil {
			return err
		}
	}
	return nil
}

func transformWebhookPayload(sourceType, integrationName, defaultSeverity string, config models.WebhookMappingConfig, raw []byte, now time.Time) ([]webhookMappingResult, error) {
	if err := validateWebhookMappingConfig(config); err != nil {
		return nil, err
	}
	root, err := decodeWebhookPayload(raw)
	if err != nil {
		return nil, err
	}
	rootObject, ok := root.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("webhook JSON 根节点必须是对象")
	}
	for path, expected := range config.RequiredValues {
		value, exists := lookupWebhookJSONPath(rootObject, path)
		if !exists {
			return nil, fmt.Errorf("缺少必填字段 %s", path)
		}
		actual, err := webhookJSONScalarString(value)
		if err != nil || actual != expected {
			return nil, fmt.Errorf("字段 %s 的值必须为 %s", path, expected)
		}
	}
	if value, exists := lookupWebhookJSONPath(rootObject, "truncatedAlerts"); exists {
		text, err := webhookJSONScalarString(value)
		if err != nil {
			return nil, fmt.Errorf("truncatedAlerts 必须是非负整数")
		}
		truncated, err := strconv.ParseInt(text, 10, 64)
		if err != nil || truncated < 0 {
			return nil, fmt.Errorf("truncatedAlerts 必须是非负整数")
		}
	}

	items := []interface{}{rootObject}
	if config.AlertListPath != "" {
		value, exists := lookupWebhookJSONPath(rootObject, config.AlertListPath)
		if !exists {
			return nil, fmt.Errorf("告警列表路径 %s 不存在", config.AlertListPath)
		}
		var ok bool
		items, ok = value.([]interface{})
		if !ok {
			return nil, fmt.Errorf("告警列表路径 %s 必须指向数组", config.AlertListPath)
		}
	}
	if len(items) == 0 || len(items) > webhookMaxAlertsPerRequest {
		return nil, fmt.Errorf("alerts 数量必须为 1～100")
	}

	results := make([]webhookMappingResult, 0, len(items))
	for _, value := range items {
		item, ok := value.(map[string]interface{})
		if !ok {
			results = append(results, webhookMappingResult{err: fmt.Errorf("告警必须是 JSON 对象")})
			continue
		}
		alert, err := normalizeWebhookMappedAlert(item, sourceType, integrationName, defaultSeverity, config, now)
		results = append(results, webhookMappingResult{alert: alert, err: err})
	}
	return results, nil
}

func decodeWebhookPayload(raw []byte) (interface{}, error) {
	if len(raw) == 0 || len(raw) > webhookMaxRequestBodyBytes {
		return nil, fmt.Errorf("JSON 请求体大小必须为 1～%d 字节", webhookMaxRequestBodyBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var root interface{}
	if err := decoder.Decode(&root); err != nil {
		return nil, fmt.Errorf("JSON 解析失败: %v", err)
	}
	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("JSON 请求体只能包含一个根对象")
	}
	if err := validateWebhookJSONDepth(root, 1); err != nil {
		return nil, err
	}
	return root, nil
}

func validateWebhookJSONDepth(value interface{}, depth int) error {
	if depth > webhookJSONMaxDepth {
		return fmt.Errorf("JSON 嵌套不能超过 %d 层", webhookJSONMaxDepth)
	}
	switch typed := value.(type) {
	case map[string]interface{}:
		for _, child := range typed {
			if err := validateWebhookJSONDepth(child, depth+1); err != nil {
				return err
			}
		}
	case []interface{}:
		for _, child := range typed {
			if err := validateWebhookJSONDepth(child, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func lookupWebhookJSONPath(root map[string]interface{}, path string) (interface{}, bool) {
	if path == "" {
		return root, true
	}
	var current interface{} = root
	for _, part := range strings.Split(path, ".") {
		object, ok := current.(map[string]interface{})
		if !ok {
			return nil, false
		}
		current, ok = object[part]
		if !ok || current == nil {
			return nil, false
		}
	}
	return current, true
}

func normalizeWebhookMappedAlert(item map[string]interface{}, sourceType, integrationName, defaultSeverity string, config models.WebhookMappingConfig, now time.Time) (normalizedWebhookAlert, error) {
	var result normalizedWebhookAlert
	result.sourceType = sourceType
	result.name = webhookMappedString(item, config.FieldMappings.Name)
	if result.name == "" && config.NameFallback == models.WebhookNameFallbackIntegration {
		result.name = strings.TrimSpace(integrationName)
	}
	if result.name == "" || len(result.name) > 256 {
		return result, fmt.Errorf("告警名称长度必须为 1～256 个字符")
	}

	rawStatus := webhookMappedString(item, config.FieldMappings.Status)
	if rawStatus == "" {
		return result, fmt.Errorf("告警 %s 缺少状态", result.name)
	}
	result.status = normalizeWebhookTargetStatus(webhookMappedValue(rawStatus, config.StatusMapping))
	if result.status != "firing" && result.status != "resolved" {
		return result, fmt.Errorf("告警 %s 包含未知状态: %s", result.name, rawStatus)
	}

	if config.FieldMappings.Fingerprint != "" {
		result.fingerprint = webhookMappedString(item, config.FieldMappings.Fingerprint)
	} else {
		fingerprint, err := buildWebhookSourceFingerprint(item, config.FingerprintFields)
		if err != nil {
			return result, err
		}
		result.fingerprint = fingerprint
	}
	if result.fingerprint == "" || len(result.fingerprint) > 256 {
		return result, fmt.Errorf("fingerprint 长度必须为 1～256 个字符")
	}

	rawSeverity := webhookMappedString(item, config.FieldMappings.Severity)
	mappedSeverity := webhookMappedValue(rawSeverity, config.SeverityMapping)
	severity, err := normalizeWebhookSeverity(mappedSeverity, defaultSeverity)
	if err != nil {
		return result, err
	}
	result.severity = severity

	labels, err := webhookMappedStringMap(item, config.FieldMappings.Labels)
	if err != nil {
		return result, fmt.Errorf("labels 校验失败: %v", err)
	}
	annotations, err := webhookMappedStringMap(item, config.FieldMappings.Annotations)
	if err != nil {
		return result, fmt.Errorf("annotations 校验失败: %v", err)
	}
	if err := applyWebhookExtraMappings(item, config.LabelMappings, labels); err != nil {
		return result, fmt.Errorf("labels 校验失败: %v", err)
	}
	if err := applyWebhookExtraMappings(item, config.AnnotationMappings, annotations); err != nil {
		return result, fmt.Errorf("annotations 校验失败: %v", err)
	}
	if err := validateWebhookStringMap(labels, 50, 1024); err != nil {
		return result, fmt.Errorf("labels 校验失败: %v", err)
	}
	if err := validateWebhookStringMap(annotations, 20, 4096); err != nil {
		return result, fmt.Errorf("annotations 校验失败: %v", err)
	}
	result.labels = labels
	result.annotationMap = annotations
	result.annotations = formatWebhookAnnotations(annotations)

	result.startsAt, err = webhookMappedTimestamp(item, config.FieldMappings.StartsAt, config.TimeFormats, now)
	if err != nil {
		return result, fmt.Errorf("startsAt 格式错误: %v", err)
	}
	result.endsAt, err = webhookMappedTimestamp(item, config.FieldMappings.EndsAt, config.TimeFormats, now)
	if err != nil {
		return result, fmt.Errorf("endsAt 格式错误: %v", err)
	}
	if result.startsAt > 0 && result.endsAt > 0 && result.endsAt < result.startsAt {
		return result, fmt.Errorf("endsAt 不能早于 startsAt")
	}
	return result, nil
}

func webhookMappedString(item map[string]interface{}, path string) string {
	if path == "" {
		return ""
	}
	value, exists := lookupWebhookJSONPath(item, path)
	if !exists {
		return ""
	}
	result, err := webhookJSONScalarString(value)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(result)
}

// normalizeWebhookTargetStatus 将映射目标状态归一化为内部 firing/resolved。
// 支持后端事件状态 alerting（告警中）/ recovered（已恢复），并兼容旧的 firing/resolved 配置。
func normalizeWebhookTargetStatus(target string) string {
	switch strings.TrimSpace(target) {
	case "alerting", "firing":
		return "firing"
	case "recovered", "resolved":
		return "resolved"
	}
	return ""
}

func webhookMappedValue(value string, mappings map[string]string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if mapped, exists := mappings[value]; exists {
		return strings.TrimSpace(mapped)
	}
	for source, target := range mappings {
		if strings.EqualFold(strings.TrimSpace(source), value) {
			return strings.TrimSpace(target)
		}
	}
	return value
}

func webhookJSONScalarString(value interface{}) (string, error) {
	switch typed := value.(type) {
	case string:
		return typed, nil
	case json.Number:
		return typed.String(), nil
	case bool:
		return strconv.FormatBool(typed), nil
	default:
		return "", fmt.Errorf("字段必须是字符串、数字或布尔值")
	}
}

func buildWebhookSourceFingerprint(item map[string]interface{}, paths []string) (string, error) {
	parts := make([]string, 0, len(paths))
	for _, path := range paths {
		value, exists := lookupWebhookJSONPath(item, path)
		if !exists {
			return "", fmt.Errorf("指纹字段 %s 不存在", path)
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return "", fmt.Errorf("指纹字段 %s 序列化失败: %v", path, err)
		}
		if len(encoded) == 0 || string(encoded) == `""` || len(encoded) > 4096 {
			return "", fmt.Errorf("指纹字段 %s 不能为空且序列化后不能超过 4096 字节", path)
		}
		parts = append(parts, path+"="+string(encoded))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:]), nil
}

func webhookMappedStringMap(item map[string]interface{}, path string) (map[string]string, error) {
	result := make(map[string]string)
	if path == "" {
		return result, nil
	}
	value, exists := lookupWebhookJSONPath(item, path)
	if !exists {
		return result, nil
	}
	object, ok := value.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("字段 %s 必须是对象", path)
	}
	for key, child := range object {
		encoded, err := webhookJSONValueString(child)
		if err != nil {
			return nil, fmt.Errorf("字段 %s 值无效: %v", key, err)
		}
		result[key] = encoded
	}
	return result, nil
}

func applyWebhookExtraMappings(item map[string]interface{}, mappings map[string]string, target map[string]string) error {
	for name, path := range mappings {
		value, exists := lookupWebhookJSONPath(item, path)
		if !exists {
			continue
		}
		encoded, err := webhookJSONValueString(value)
		if err != nil {
			return fmt.Errorf("字段 %s 值无效: %v", path, err)
		}
		if encoded != "" {
			target[name] = encoded
		}
	}
	return nil
}

func webhookJSONValueString(value interface{}) (string, error) {
	if scalar, err := webhookJSONScalarString(value); err == nil {
		return scalar, nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func webhookMappedTimestamp(item map[string]interface{}, path string, formats []string, now time.Time) (int64, error) {
	if path == "" {
		return 0, nil
	}
	value, exists := lookupWebhookJSONPath(item, path)
	if !exists {
		return 0, nil
	}
	if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
		return 0, nil
	}
	for _, format := range formats {
		parsed, err := parseWebhookTimestampValue(value, format)
		if err != nil {
			continue
		}
		if parsed.IsZero() {
			return 0, nil
		}
		if parsed.After(now.Add(webhookMaxFutureSkew)) {
			return 0, fmt.Errorf("时间不能晚于当前时间 5 分钟以上")
		}
		return parsed.Unix(), nil
	}
	return 0, fmt.Errorf("无法按配置的时间格式解析")
}

func parseWebhookTimestampValue(value interface{}, format string) (time.Time, error) {
	if format == models.WebhookTimeFormatRFC3339 {
		text, ok := value.(string)
		if !ok {
			return time.Time{}, fmt.Errorf("RFC3339 时间必须是字符串")
		}
		return time.Parse(time.RFC3339, strings.TrimSpace(text))
	}
	text, err := webhookJSONScalarString(value)
	if err != nil {
		return time.Time{}, err
	}
	timestamp, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	if format == models.WebhookTimeFormatUnixMilli {
		return time.UnixMilli(timestamp), nil
	}
	return time.Unix(timestamp, 0), nil
}

func webhookMappingResultsError(results []webhookMappingResult) error {
	for index, result := range results {
		if result.err != nil {
			return fmt.Errorf("第 %d 条告警转换失败: %v", index+1, result.err)
		}
	}
	return nil
}
