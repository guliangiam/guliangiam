package notificationledger

import (
	"encoding/base64"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
)

var placeholderPattern = regexp.MustCompile(`\$(\d+)`)

// placeholderBinding 校验 SQL 的 $N 占位符恰好覆盖 1..args，且没有空洞。
type placeholderBinding struct {
	name  string
	query string
	args  int
}

// 与 deliveries.go 中各调用点的实参个数逐一对应：
//   - Claim: limit, owner, leaseSeconds, now
//   - ReclaimExpired: limit, now
//   - MarkSent: id, owner, revision, providerMessageID, at
//   - MarkRetry: id, owner, revision, availableAt, code, message, at
func TestDeliveryClaimSQLPlaceholdersMatchArgs(t *testing.T) {
	cases := []placeholderBinding{
		{name: "claim-due", query: queryClaimDue, args: 4},
		{name: "reclaim-expired", query: queryReclaimExpired, args: 2},
		{name: "mark-sent", query: queryMarkSent, args: 5},
		{name: "mark-retry", query: queryMarkRetry, args: 7},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			seen := make(map[int]bool, tc.args)
			for _, match := range placeholderPattern.FindAllStringSubmatch(tc.query, -1) {
				index, err := strconv.Atoi(match[1])
				if err != nil {
					t.Fatalf("parse placeholder %q: %v", match[1], err)
				}
				if index < 1 || index > tc.args {
					t.Fatalf("placeholder $%d out of range 1..%d (调用点只绑定 %d 个参数)", index, tc.args, tc.args)
				}
				seen[index] = true
			}
			if len(seen) != tc.args {
				t.Fatalf("占位符覆盖 %d 个（%v），调用点绑定 %d 个参数", len(seen), seen, tc.args)
			}
			for index := 1; index <= tc.args; index++ {
				if !seen[index] {
					t.Fatalf("缺少 $%d：占位符必须连续覆盖 1..%d", index, tc.args)
				}
			}
		})
	}
}

// F1 回归：领取语句是 `UPDATE ... FROM picked`，两边都有 id 等列。
// RETURNING 必须全部用目标表别名 d. 限定，CTE 列也要改名，否则 42702。
func TestDeliveryClaimSQLQualifiesEveryColumn(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query string
	}{
		{name: "claim-due", query: queryClaimDue},
		{name: "reclaim-expired", query: queryReclaimExpired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if strings.Contains(tc.query, "picked.id") {
				t.Fatal("CTE 仍导出 id 列：FROM picked 与目标表同名，任何未限定引用都会 42702")
			}
			if !strings.Contains(tc.query, "SELECT id AS delivery_id") {
				t.Fatal("CTE 必须把 id 改名为 delivery_id")
			}
			if !strings.Contains(tc.query, "d.id = picked.delivery_id") {
				t.Fatal("JOIN 条件必须同时限定目标表与 CTE 列名")
			}
		})
	}

	// RETURNING 列表逐项检查：每一项都必须是 d. 开头的列表达式。
	returning := queryClaimDue[strings.Index(queryClaimDue, "RETURNING ")+len("RETURNING "):]
	for _, item := range splitTopLevelComma(returning) {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if !strings.HasPrefix(trimmed, "d.") && !strings.HasPrefix(trimmed, "COALESCE(d.") {
			t.Fatalf("RETURNING 列未限定表别名：%q", trimmed)
		}
	}
	// 限定列表与未限定列表必须同序同义，防止两处漂移。
	if got := strings.ReplaceAll(deliveryColumnsD, "d.", ""); strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(deliveryColumns), " ") {
		t.Fatalf("deliveryColumnsD 与 deliveryColumns 不同序/不同义：\n%s\n---\n%s", deliveryColumnsD, deliveryColumns)
	}
}

func splitTopLevelComma(list string) []string {
	parts := make([]string, 0, 40)
	depth, start := 0, 0
	for i, r := range list {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, list[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, list[start:])
	return parts
}

// 抑制查询必须返回真实 reason（而不是 EXISTS），并按「最严格原因」排序：
// 同一地址同时登记 user_optout 与渠道反馈时，必达类别也不能被误放行。
func TestSuppressionQueryReturnsReasonWithPrecedence(t *testing.T) {
	if !strings.Contains(queryIsSuppressed, "SELECT reason") {
		t.Fatal("抑制查询必须返回 reason：发布器需要区分 user_optout 与渠道反馈")
	}
	if strings.Contains(strings.ToUpper(queryIsSuppressed), "EXISTS") {
		t.Fatal("抑制查询不能只返回 EXISTS：bool 无法区分必达是否可跳过")
	}
	precedence := []string{"'admin_block'", "'complaint'", "'bounce'", "'provider_unsubscribe'", "'user_optout'"}
	previous := -1
	for _, reason := range precedence {
		index := strings.Index(queryIsSuppressed, reason)
		if index < 0 {
			t.Fatalf("抑制查询缺少原因 %s 的排序", reason)
		}
		if index < previous {
			t.Fatalf("抑制原因排序错误：%s 必须排在更严格原因之后", reason)
		}
		previous = index
	}

	seen := map[int]bool{}
	for _, match := range placeholderPattern.FindAllStringSubmatch(queryIsSuppressed, -1) {
		index, err := strconv.Atoi(match[1])
		if err != nil {
			t.Fatalf("parse placeholder %q: %v", match[1], err)
		}
		seen[index] = true
	}
	if len(seen) != 4 {
		t.Fatalf("抑制查询占位符 %v，调用点绑定 org/channel/hash/now 共 4 个参数", seen)
	}
}

// F2 回归：站内信在事务内直接落 status='sent'，INSERT 必须一并写 sent_at，
// 否则 ck_notification_deliveries_sent_at 拒绝整条台账。
func TestDeliveryInsertCarriesSentAt(t *testing.T) {
	t.Setenv("ENCRYPTION_KEY_CURRENT", base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	now := time.Date(2026, 12, 21, 9, 30, 0, 0, time.UTC)
	sentAt := now
	delivery := &domain.Delivery{
		ID:             "0193f7c2-0000-7000-8000-000000000001",
		OrganizationID: "11111111-1111-1111-1111-111111111111",
		EventID:        "0193f7c2-0000-7000-8000-000000000002",
		EventType:      "notifications.broadcast.sent",
		Channel:        domain.ChannelInApp,
		Status:         domain.DeliverySent,
		MaxAttempts:    6,
		Attempts:       1,
		AvailableAt:    now,
		CreatedAt:      now,
		UpdatedAt:      now,
		SentAt:         &sentAt,
	}
	args, err := deliveryInsertArgs(delivery)
	if err != nil {
		t.Fatalf("deliveryInsertArgs: %v", err)
	}

	placeholders := map[int]bool{}
	for _, match := range placeholderPattern.FindAllStringSubmatch(queryInsertDelivery, -1) {
		index, convErr := strconv.Atoi(match[1])
		if convErr != nil {
			t.Fatalf("parse placeholder %q: %v", match[1], convErr)
		}
		placeholders[index] = true
	}
	if len(placeholders) != len(args) {
		t.Fatalf("INSERT 占位符 %d 个，实参 %d 个：少绑定的列会静默丢失", len(placeholders), len(args))
	}
	if !strings.Contains(queryInsertDelivery, "sent_at") {
		t.Fatal("INSERT 列表缺少 sent_at：status='sent' 会被 ck_notification_deliveries_sent_at 拒绝")
	}
	if last, ok := args[len(args)-1].(*time.Time); !ok || last == nil || !last.Equal(sentAt) {
		t.Fatalf("最后一个实参应为 sent_at，实际 %#v", args[len(args)-1])
	}
}
