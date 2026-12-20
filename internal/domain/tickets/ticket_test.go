package tickets

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestValidate：空 type/status 落到注册表默认值，未知值必须 422 而不是静默接受。
func TestValidate(t *testing.T) {
	ticket := &Ticket{}
	require.NoError(t, ticket.Validate())
	assert.Equal(t, TypeOrgRequest, ticket.Type, "空 type 默认 org_request")
	assert.Equal(t, StatusOpen, ticket.Status, "空 status 默认 open")

	ticket = &Ticket{Type: TypeVendorFeedback, Status: StatusPending}
	require.NoError(t, ticket.Validate())
	assert.Equal(t, TypeVendorFeedback, ticket.Type, "合法值不得被改写")

	ticket = &Ticket{Type: "legacy-free-text"}
	assert.Error(t, ticket.Validate(), "新写入的未知 type 必须拒绝")

	ticket = &Ticket{Status: "unknown"}
	assert.Error(t, ticket.Validate(), "未知状态必须拒绝")
}

// TestCanTransitionTo：终态 closed 没有出边，其余边严格按注册表 §1.5。
func TestCanTransitionTo(t *testing.T) {
	tests := []struct {
		from string
		to   string
		want bool
	}{
		{StatusOpen, StatusPending, true},
		{StatusOpen, StatusResolved, true},
		{StatusOpen, StatusClosed, true},
		{StatusPending, StatusOpen, true},
		{StatusPending, StatusResolved, true},
		{StatusPending, StatusClosed, true},
		{StatusResolved, StatusPending, true},
		{StatusResolved, StatusClosed, true},
		{StatusResolved, StatusOpen, false},
		{StatusClosed, StatusOpen, false},
		{StatusClosed, StatusPending, false},
		{StatusClosed, StatusResolved, false},
		{"unknown", StatusOpen, false},
	}
	for _, tc := range tests {
		t.Run(tc.from+"->"+tc.to, func(t *testing.T) {
			ticket := &Ticket{Status: tc.from}
			assert.Equal(t, tc.want, ticket.CanTransitionTo(tc.to))
		})
	}
}

// TestTransitionTo：重复提交当前状态是 no-op（控制台回显），非法边与未知状态报错且不改状态。
func TestTransitionTo(t *testing.T) {
	ticket := &Ticket{Status: StatusOpen}

	require.NoError(t, ticket.TransitionTo(StatusOpen))
	assert.Equal(t, StatusOpen, ticket.Status, "同状态提交必须 no-op")

	require.NoError(t, ticket.TransitionTo(StatusResolved))
	assert.Equal(t, StatusResolved, ticket.Status)

	assert.Error(t, ticket.TransitionTo(StatusOpen), "resolved → open 不在迁移图内")
	assert.Equal(t, StatusResolved, ticket.Status, "非法迁移不得修改状态")

	assert.Error(t, ticket.TransitionTo("bogus"))
	assert.Equal(t, StatusResolved, ticket.Status)

	require.NoError(t, ticket.TransitionTo(StatusClosed))
	assert.Error(t, ticket.TransitionTo(StatusPending), "closed 是终态，不得重开")
	assert.Equal(t, StatusClosed, ticket.Status)
}

// TestStatusHelpers：终态与「记录解决时间」的判定必须与迁移图一致。
func TestStatusHelpers(t *testing.T) {
	assert.True(t, IsKnownStatus(StatusOpen))
	assert.False(t, IsKnownStatus(""))

	assert.True(t, IsTerminal(StatusClosed))
	assert.False(t, IsTerminal(StatusResolved))

	assert.True(t, ResolvesWork(StatusResolved))
	assert.True(t, ResolvesWork(StatusClosed))
	assert.False(t, ResolvesWork(StatusOpen))
	assert.False(t, ResolvesWork(StatusPending))

	assert.True(t, IsKnownType(TypeOrgRequest))
	assert.True(t, IsKnownType(TypeVendorFeedback))
	assert.False(t, IsKnownType("legacy"))

	// 生成的枚举集合与业务常量保持同一事实源。
	assert.True(t, IsValid(string(AllTicketsState[0])))
	assert.False(t, IsValid("bogus"))
	assert.True(t, CanTransitionTo(TicketsStateOpen_State, TicketsStateClosed_State))
	assert.False(t, CanTransitionTo(TicketsStateClosed_State, TicketsStateOpen_State))
}
