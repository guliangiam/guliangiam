package usernotifications

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

// 批量已读在进入事务前就应拒绝空集合与超大集合，避免把请求压力
// 直接打到数据库。
func TestBatchMarkReadRejectsInvalidInput(t *testing.T) {
	service := Service{}

	_, err := service.BatchMarkRead(context.Background(), BatchMarkReadCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
	})
	assert.Error(t, err, "空 id 集合必须拒绝")

	ids := make([]string, 501)
	for index := range ids {
		ids[index] = "id"
	}
	_, err = service.BatchMarkRead(context.Background(), BatchMarkReadCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		IDs:            ids,
	})
	assert.Error(t, err, "超过 500 条必须拒绝")
}
