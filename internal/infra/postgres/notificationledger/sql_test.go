package notificationledger

import (
	"regexp"
	"strconv"
	"testing"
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
