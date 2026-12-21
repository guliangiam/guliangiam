package notifications

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
)

// 种子一致性回归：db/seeds/V1__guliangiam_seed_init.sql 里的通知平台模板必须与
// contracts/registries/notification-events.yaml 的规范文案一致，且 checksum 必须等于
// 运行期 templateChecksum 的重算结果——否则审校/回滚比对的指纹失去意义。
//
// 这里只解析种子 SQL（引号感知的分号切分 + VALUES 元组切分），不连数据库：
// 真实重放需要隔离 PostgreSQL，属于 scripts/dev/validate_schema_replay.sh 的职责。

const (
	seedNotificationsSQLPath = "../../../db/seeds/V1__guliangiam_seed_init.sql"
	seedPlatformScopeUUID    = "00000000-0000-0000-0000-000000000000"
	seedTemplateLocale       = "zh-CN"
	seedTemplateFormat       = "text"

	seedTemplateColumns = 9
	seedVersionColumns  = 18
)

var seedValuesKeyword = regexp.MustCompile(`(?i)\bVALUES\b`)

// seedTemplateRow 是一条平台模板行（organization_id 仅取值空串，代表 SQL NULL）。
type seedTemplateRow struct {
	ID             string
	OrganizationID string
	Scope          string
	EventType      string
	Channel        string
	Locale         string
}

// seedVersionRow 是模板版本行的字段投影（只保留与目录/checksum 相关的列）。
type seedVersionRow struct {
	ID          string
	TemplateID  string
	Status      string
	Subject     string
	Body        string
	Format      string
	Variables   []domain.TemplateVariable
	SMSCode     string
	LinkPattern string
	Checksum    string
	PublishedAt string
}

func TestSeedNotificationTemplatesMatchCatalog(t *testing.T) {
	templates, versions := parseSeedNotificationTemplates(t)

	platformRows := make([]seedTemplateRow, 0, len(templates))
	for _, row := range templates {
		if row.OrganizationID != "" {
			t.Errorf("种子通知模板必须都是平台行：event_type=%s channel=%s organization_id=%s",
				row.EventType, row.Channel, row.OrganizationID)
			continue
		}
		platformRows = append(platformRows, row)
	}

	versionsByTemplate := make(map[string][]seedVersionRow, len(versions))
	for _, row := range versions {
		versionsByTemplate[row.TemplateID] = append(versionsByTemplate[row.TemplateID], row)
	}

	expectedCount := 0
	for _, eventKey := range RegisteredEvents() {
		entry, ok := LookupEvent(eventKey)
		if !ok {
			t.Fatalf("目录事件 %q 无法反查", eventKey)
		}
		for _, channel := range []Channel{ChannelInApp, ChannelEmail, ChannelSMS} {
			if !seedContainsChannel(entry.DefaultChannels, channel) {
				continue
			}
			expectedCount++
			name := eventKey + "/" + string(channel)

			matched := make([]seedTemplateRow, 0, 1)
			for _, row := range platformRows {
				if row.EventType == TemplateKey(eventKey) &&
					row.Channel == string(channel) &&
					row.Locale == seedTemplateLocale {
					matched = append(matched, row)
				}
			}
			if len(matched) != 1 {
				t.Errorf("%s: 种子平台模板行数 = %d（期望恰好 1）", name, len(matched))
				continue
			}
			template := matched[0]
			if template.Scope != seedPlatformScopeUUID {
				t.Errorf("%s: scope_organization_id = %q（期望平台零 UUID）", name, template.Scope)
			}

			published := make([]seedVersionRow, 0, 1)
			for _, row := range versionsByTemplate[template.ID] {
				if row.Status == "published" {
					published = append(published, row)
				}
			}
			if len(published) != 1 {
				t.Errorf("%s: published 版本行数 = %d（期望恰好 1）", name, len(published))
				continue
			}
			version := published[0]
			if strings.TrimSpace(version.PublishedAt) == "" {
				t.Errorf("%s: published 版本缺少 published_at", name)
			}

			wantSubject := entry.TitleTemplate
			if channel == ChannelSMS {
				wantSubject = ""
			}
			if version.Subject != wantSubject {
				t.Errorf("%s: subject_template = %q（目录 %q）", name, version.Subject, wantSubject)
			}
			if version.Body != entry.ContentTemplate {
				t.Errorf("%s: body_template = %q（目录 %q）", name, version.Body, entry.ContentTemplate)
			}
			if version.Format != seedTemplateFormat {
				t.Errorf("%s: format = %q（期望 %q）", name, version.Format, seedTemplateFormat)
			}
			if version.LinkPattern != "" || version.SMSCode != "" {
				t.Errorf("%s: link_pattern/sms_provider_template_code 必须留空（实际 %q/%q）",
					name, version.LinkPattern, version.SMSCode)
			}

			wantVariables := CatalogCanonicalVariables(eventKey)
			gotVariables := templateVariableNames(version.Variables)
			if strings.Join(gotVariables, ",") != strings.Join(wantVariables, ",") {
				t.Errorf("%s: variables_schema 变量名 = %v（CatalogCanonicalVariables = %v）",
					name, gotVariables, wantVariables)
			}

			wantChecksum := templateChecksum(&domain.TemplateVersion{
				SubjectTemplate: wantSubject,
				BodyTemplate:    version.Body,
				Format:          version.Format,
				Variables:       version.Variables,
				LinkPattern:     version.LinkPattern,
				SMSTemplateCode: version.SMSCode,
			})
			if version.Checksum != wantChecksum {
				t.Errorf("%s: checksum = %q（运行期 templateChecksum 重算 %q）",
					name, version.Checksum, wantChecksum)
			}
		}
	}

	if len(platformRows) != expectedCount {
		t.Errorf("种子平台模板行数 = %d（目录期望 %d）——多余或重复的平台模板会让渲染命中错误文案",
			len(platformRows), expectedCount)
	}
}

// TestSeedNotificationTemplateChecksumMatchesRuntime 独立校验每条版本行的 checksum
// 都由运行期算法（含 format/variables/link/sms 字段）重算得出，不依赖目录映射。
func TestSeedNotificationTemplateChecksumMatchesRuntime(t *testing.T) {
	_, versions := parseSeedNotificationTemplates(t)
	if len(versions) == 0 {
		t.Fatal("种子中未解析到任何通知模板版本行")
	}
	for _, row := range versions {
		got := templateChecksum(&domain.TemplateVersion{
			SubjectTemplate: row.Subject,
			BodyTemplate:    row.Body,
			Format:          row.Format,
			Variables:       row.Variables,
			LinkPattern:     row.LinkPattern,
			SMSTemplateCode: row.SMSCode,
		})
		if got != row.Checksum {
			t.Errorf("版本 %s（模板 %s）checksum = %q，运行期重算 %q", row.ID, row.TemplateID, row.Checksum, got)
		}
	}
}

func seedContainsChannel(channels []Channel, want Channel) bool {
	for _, channel := range channels {
		if channel == want {
			return true
		}
	}
	return false
}

func templateVariableNames(variables []domain.TemplateVariable) []string {
	names := make([]string, 0, len(variables))
	for _, variable := range variables {
		names = append(names, variable.Name)
	}
	return names
}

// parseSeedNotificationTemplates 从种子文件抽取通知模板两张表的行。
func parseSeedNotificationTemplates(t *testing.T) ([]seedTemplateRow, []seedVersionRow) {
	t.Helper()
	raw, err := os.ReadFile(seedNotificationsSQLPath)
	if err != nil {
		t.Fatalf("读取种子 %s 失败：%v", seedNotificationsSQLPath, err)
	}

	var templates []seedTemplateRow
	var versions []seedVersionRow
	for _, statement := range splitSeedStatements(string(raw)) {
		compact := strings.Join(strings.Fields(statement), " ")
		switch {
		case strings.HasPrefix(compact, "INSERT INTO guliangiam.notification_templates ("):
			for _, values := range seedValueTuples(t, statement) {
				if len(values) != seedTemplateColumns {
					t.Fatalf("notification_templates 元组字段数 = %d（期望 %d）：%.80s",
						len(values), seedTemplateColumns, compact)
				}
				templates = append(templates, seedTemplateRow{
					ID:             seedScalar(values[0]),
					OrganizationID: seedScalar(values[1]),
					Scope:          seedScalar(values[2]),
					EventType:      seedScalar(values[3]),
					Channel:        seedScalar(values[4]),
					Locale:         seedScalar(values[5]),
				})
			}
		case strings.HasPrefix(compact, "INSERT INTO guliangiam.notification_template_versions ("):
			for _, values := range seedValueTuples(t, statement) {
				if len(values) != seedVersionColumns {
					t.Fatalf("notification_template_versions 元组字段数 = %d（期望 %d）：%.80s",
						len(values), seedVersionColumns, compact)
				}
				var variables []domain.TemplateVariable
				if encoded := seedScalar(values[9]); encoded != "" {
					if err := json.Unmarshal([]byte(encoded), &variables); err != nil {
						t.Fatalf("variables_schema 不是合法 JSON：%.120s（%v）", encoded, err)
					}
				}
				versions = append(versions, seedVersionRow{
					ID:          seedScalar(values[0]),
					TemplateID:  seedScalar(values[1]),
					Status:      seedScalar(values[5]),
					Subject:     seedScalar(values[6]),
					Body:        seedScalar(values[7]),
					Format:      seedScalar(values[8]),
					Variables:   variables,
					SMSCode:     seedScalar(values[10]),
					LinkPattern: seedScalar(values[11]),
					Checksum:    seedScalar(values[12]),
					PublishedAt: seedScalar(values[14]),
				})
			}
		}
	}
	return templates, versions
}

// splitSeedStatements 去掉 SQL 注释后按顶层分号切分语句（引号内的分号不切分）。
func splitSeedStatements(sql string) []string {
	var statements []string
	var builder strings.Builder
	inQuote := false
	runes := []rune(sql)
	for index := 0; index < len(runes); index++ {
		char := runes[index]
		if inQuote {
			builder.WriteRune(char)
			if char == '\'' {
				if index+1 < len(runes) && runes[index+1] == '\'' {
					builder.WriteRune(runes[index+1])
					index++
					continue
				}
				inQuote = false
			}
			continue
		}
		switch {
		case char == '\'':
			inQuote = true
			builder.WriteRune(char)
		case char == '-' && index+1 < len(runes) && runes[index+1] == '-':
			for index < len(runes) && runes[index] != '\n' {
				index++
			}
			builder.WriteRune('\n')
		case char == '/' && index+1 < len(runes) && runes[index+1] == '*':
			for index+1 < len(runes) && !(runes[index] == '*' && runes[index+1] == '/') {
				index++
			}
			index++
		case char == ';':
			if statement := strings.TrimSpace(builder.String()); statement != "" {
				statements = append(statements, statement)
			}
			builder.Reset()
		default:
			builder.WriteRune(char)
		}
	}
	if statement := strings.TrimSpace(builder.String()); statement != "" {
		statements = append(statements, statement)
	}
	return statements
}

// seedValueTuples 取出 INSERT 语句 VALUES 之后的顶层括号元组。
func seedValueTuples(t *testing.T, statement string) [][]string {
	t.Helper()
	location := seedValuesKeyword.FindStringIndex(statement)
	if location == nil {
		t.Fatalf("INSERT 语句缺少 VALUES：%.120s", statement)
	}
	runes := []rune(statement[location[1]:])
	var tuples [][]string
	for index := 0; index < len(runes); {
		if runes[index] != '(' {
			index++
			continue
		}
		fields, next := seedTupleFields(runes, index+1)
		tuples = append(tuples, fields)
		index = next
	}
	return tuples
}

// seedTupleFields 从 '(' 之后解析一个元组，返回字段与下一个待扫描位置。
func seedTupleFields(runes []rune, index int) ([]string, int) {
	depth := 0
	inQuote := false
	var fields []string
	var current strings.Builder
	for index < len(runes) {
		char := runes[index]
		switch {
		case inQuote:
			if char == '\'' {
				if index+1 < len(runes) && runes[index+1] == '\'' {
					current.WriteRune(char)
					current.WriteRune(runes[index+1])
					index += 2
					continue
				}
				inQuote = false
			}
			current.WriteRune(char)
		case char == '\'':
			inQuote = true
			current.WriteRune(char)
		case char == '(':
			depth++
			current.WriteRune(char)
		case char == ')':
			if depth == 0 {
				return append(fields, current.String()), index + 1
			}
			depth--
			current.WriteRune(char)
		case char == ',' && depth == 0:
			fields = append(fields, current.String())
			current.Reset()
		default:
			current.WriteRune(char)
		}
		index++
	}
	return fields, index
}

// seedScalar 把 SQL 字面量归一为字符串：去掉类型标注与引号，NULL 归为空串。
func seedScalar(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	if cast := strings.LastIndex(text, "::"); cast > 0 && !strings.Contains(text[cast:], "'") {
		text = strings.TrimSpace(text[:cast])
	}
	if strings.EqualFold(text, "NULL") {
		return ""
	}
	if len(text) >= 2 && strings.HasPrefix(text, "'") && strings.HasSuffix(text, "'") {
		return strings.ReplaceAll(text[1:len(text)-1], "''", "'")
	}
	return text
}
