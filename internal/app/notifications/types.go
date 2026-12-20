package notifications

import (
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
)

// 渠道与状态在本包内以别名复用 domain 类型，避免调用方在两个包之间来回转换。
type (
	Channel        = domain.Channel
	DeliveryStatus = domain.DeliveryStatus
	ErrorClass     = domain.ErrorClass
	RenderSource   = domain.RenderSource
)

const (
	ChannelInApp = domain.ChannelInApp
	ChannelEmail = domain.ChannelEmail
	ChannelSMS   = domain.ChannelSMS

	DeliveryPending    = domain.DeliveryPending
	DeliveryProcessing = domain.DeliveryProcessing
	DeliverySent       = domain.DeliverySent
	DeliveryRetryWait  = domain.DeliveryRetryWait
	DeliveryUnknown    = domain.DeliveryUnknown
	DeliveryFailed     = domain.DeliveryFailed
	DeliveryDead       = domain.DeliveryDead
	DeliverySuppressed = domain.DeliverySuppressed

	ErrorClassPermanent   = domain.ErrorClassPermanent
	ErrorClassTransient   = domain.ErrorClassTransient
	ErrorClassRateLimited = domain.ErrorClassRateLimited
	ErrorClassUnknown     = domain.ErrorClassUnknown
)
