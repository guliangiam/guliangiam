package risk

import (
	"context"
	"testing"

	notificationproviderdomain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// AC-RISK-001 is only satisfied when a rejected login leaves durable evidence.
// Every login channel denies by returning an error, which rolls the caller's
// transaction back, so the deny evidence, audit chain and alerts have to be
// committed on the service's own unit of work.
func TestEvaluateAndRecordLoginRisk_DenyEvidenceSurvivesCallerRollback(t *testing.T) {
	root := newAlertFixture()
	caller := newAlertFixture()
	root.providers.providers = []*notificationproviderdomain.NotificationProvider{
		{ID: "provider-1", OrganizationID: testOrgID, IsEnabled: true, ProviderType: "email"},
	}
	user := root.addUser(testActorID, "alice", "alice@example.com", true)

	result, err := root.service.EvaluateAndRecordLoginRisk(context.Background(), caller.uow, loginRiskCommand(user.ID))
	require.NoError(t, err)
	require.Equal(t, "deny", result.Decision)

	require.Nil(t, caller.repo.decision, "the caller transaction is discarded by the deny, it cannot hold the evidence")
	require.NotNil(t, root.repo.decision, "the deny decision must be committed independently of the login transaction")
	assert.Equal(t, result.DecisionID, root.repo.decision.ID)
	assert.Equal(t, 1, root.uow.commits)
	require.NotEmpty(t, root.uow.records.records, "the risk audit chain must survive the rejected login")
	require.Len(t, root.notifs.created, 1, "AC-RISK-001 alert must survive the rejected login")
	assert.Empty(t, caller.notifs.created)
}

// An allow leaves the transaction intact, so its evidence stays atomic with the
// session write the caller performs in the same unit of work.
func TestEvaluateAndRecordLoginRisk_AllowStaysInCallerTransaction(t *testing.T) {
	root := newAlertFixture()
	caller := newAlertFixture()
	user := root.addUser(testActorID, "dave", "dave@example.com", false)

	cmd := loginRiskCommand(user.ID)
	cmd.Signals = map[string]any{}

	result, err := root.service.EvaluateAndRecordLoginRisk(context.Background(), caller.uow, cmd)
	require.NoError(t, err)
	require.Equal(t, "allow", result.Decision)

	require.NotNil(t, caller.repo.decision, "allow evidence must stay in the transaction that writes the session")
	assert.Zero(t, root.uow.commits)
}

// A channel without step-up maps challenge to rejection, so its evidence must
// survive the caller rollback just like deny evidence.
func TestEvaluateAndRecordLoginRisk_ChallengeEvidenceSurvivesCallerRollback(t *testing.T) {
	root := newAlertFixture()
	caller := newAlertFixture()
	user := root.addUser(testActorID, "erin", "erin@example.com", false)

	cmd := loginRiskCommand(user.ID)
	cmd.Signals = map[string]any{"is_tor": true}

	result, err := root.service.EvaluateAndRecordLoginRisk(context.Background(), caller.uow, cmd)
	require.NoError(t, err)
	require.Equal(t, "challenge", result.Decision)

	require.Nil(t, caller.repo.decision, "the caller transaction is discarded when challenge becomes rejection")
	require.NotNil(t, root.repo.decision, "challenge evidence must survive a channel without step-up")
	assert.Equal(t, result.DecisionID, root.repo.decision.ID)
	assert.Equal(t, 1, root.uow.commits)
	require.NotEmpty(t, root.uow.records.records, "challenge audit evidence must survive the rejected login")
}
