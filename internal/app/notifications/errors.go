package notifications

import (
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// errUnknownEvent 是「事件键未登记」的统一错误：发布前直接拒绝（422），
// 避免「写了但没人知道该发什么」的静默漏发（DES-010 §3.2 约束 2）。
func errUnknownEvent(eventKey string) error {
	return apperrors.NewInvalidArgumentf("notification event %q is not registered", eventKey)
}
