package bootstrap

import (
	"github.com/google/uuid"
	"github.com/guliangiam/guliangiam/internal/platform/config"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
)

// softwareKEKAuditRecord 构造生产软件 KEK 逃生姿态的启动审计记录
// （docs/design/infrastructure/encryption.md §4.4）。复用 ADR-036 的组合根启动
// 审计机制（auditWriter.Append），仅在逃生姿态启用时 emit；记录只含姿态元数据，
// 绝不携带密钥材料。未逃生时返回 false，避免启动审计噪声。
func softwareKEKAuditRecord(posture config.SoftwareKEKPosture, builtInOrg uuid.UUID) (scopeauthorizer.AuditRecord, bool) {
	if !posture.Escaped {
		return scopeauthorizer.AuditRecord{}, false
	}
	return scopeauthorizer.AuditRecord{
		ActorID:      uuid.Nil,
		ActorType:    scopeauthorizer.PrincipalSystem,
		SourceTenant: builtInOrg,
		TargetTenant: builtInOrg,
		ResourceType: "security",
		Action:       "security.software_kek.allowed",
		RiskLevel:    scopeauthorizer.RiskHigh,
		Decision:     "allow",
		Reason:       "allow_software_kek_in_prod_explicit_opt_in",
	}, true
}
