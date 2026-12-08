package coupons

import (
	"context"
	"testing"

	audituow "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	"github.com/guliangiam/guliangiam/internal/domain/coupons"
	couponsmock "github.com/guliangiam/guliangiam/internal/domain/coupons/mock"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestNewService_coupons(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	uowMock := audituow.NewAuditUnitOfWork(ctrl)
	svc := NewService(clock.SystemClock{}, platformuuid.V7Generator{}, uowMock)
	assert.NotNil(t, svc)
	assert.NotNil(t, svc.UOW)
}

func TestListCoupons_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	uowMock := audituow.NewCommerceAuditUnitOfWork(ctrl)
	repo := couponsmock.NewMockRepository(ctrl)
	svc := Service{Clock: clock.SystemClock{}, UUID: platformuuid.V7Generator{}, UOW: uowMock}

	uowMock.EXPECT().Coupons().Return(repo)
	repo.EXPECT().List(gomock.Any(), gomock.Any()).Return([]*coupons.Coupon{}, int64(0), nil)

	items, total, err := svc.ListCoupons(context.Background(), ListCouponsQuery{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Empty(t, items)
	assert.Equal(t, int64(0), total)
}

func TestListCoupons_Error(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	uowMock := audituow.NewCommerceAuditUnitOfWork(ctrl)
	repo := couponsmock.NewMockRepository(ctrl)
	svc := Service{Clock: clock.SystemClock{}, UUID: platformuuid.V7Generator{}, UOW: uowMock}

	uowMock.EXPECT().Coupons().Return(repo)
	repo.EXPECT().List(gomock.Any(), gomock.Any()).Return(nil, int64(0), assert.AnError)

	_, _, err := svc.ListCoupons(context.Background(), ListCouponsQuery{Page: 1, PageSize: 10})
	assert.Error(t, err)
}
