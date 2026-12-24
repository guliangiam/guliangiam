package messages

import "github.com/guliangiam/guliangiam/internal/transport/http/route"

func Routes() []route.Definition {
	// GAP-N-04：以下三个端点是冻结的遗留消息发送面（旧 /messages/* 路径与
	// messages.* 点分权限键），不得直接删除、改名或迁移契约；统一通知中心
	// （/api/v1/notifications）是官方替代方向。在 JD-14 完成 PEP 回退核对与
	// 正式弃用裁决前，仅在 Summary 显式标注 frozen-legacy，保留全部运行期行为。
	return []route.Definition{
		{
			Method:      "POST",
			Pattern:     "/api/v1/messages/email",
			OperationID: "SendEmail",
			Summary:     "Frozen legacy - send email message (prefer the notifications API)",
			Permission:  "messages.email",
			Surface:     route.SurfaceManagement,
		},
		{
			Method:      "POST",
			Pattern:     "/api/v1/messages/sms",
			OperationID: "SendSms",
			Summary:     "Frozen legacy - send SMS message (prefer the notifications API)",
			Permission:  "messages.sms",
			Surface:     route.SurfaceManagement,
		},
		{
			Method:      "POST",
			Pattern:     "/api/v1/messages/notification",
			OperationID: "SendNotification",
			Summary:     "Frozen legacy - send push notification (prefer the notifications API)",
			Permission:  "messages.notification",
			Surface:     route.SurfaceManagement,
		},
	}
}
